package controller

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

const externalNamespace = "techzone-gitea"

// fakeExternalGiteaAPI answers /api/v1/version for the token "s3cret".
func fakeExternalGiteaAPI(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "token s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.27.3"}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// newExternalGitea returns a Gitea shaped like the Helm-installed instance:
// a Deployment named "gitea" whose pods carry the chart's labels.
func newExternalGitea(url string) *hyperv1.Gitea {
	return &hyperv1.Gitea{
		ObjectMeta: metav1.ObjectMeta{Name: "git-techzone", Namespace: externalNamespace, Generation: 1},
		Spec: hyperv1.GiteaSpec{External: &hyperv1.ExternalSpec{
			URL:            url,
			AdminSecretRef: hyperv1.SecretKeyRef{Name: "gitea-operator-token", Key: "token"},
			PodSelector:    map[string]string{"app.kubernetes.io/name": "gitea", "app.kubernetes.io/instance": "gitea"},
			Workload:       &hyperv1.WorkloadRef{Kind: "Deployment", Name: "gitea"},
		}},
	}
}

func newExternalFakeClient(t *testing.T, objects ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := hyperv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
		WithStatusSubresource(&hyperv1.Gitea{}, &hyperv1.Auth{}).Build()
}

func adminTokenSecret() *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "gitea-operator-token", Namespace: externalNamespace},
		Data:       map[string][]byte{"token": []byte("s3cret")},
	}
}

func reconcileExternalGitea(t *testing.T, kube client.Client) (ctrl.Result, *hyperv1.Gitea) {
	t.Helper()
	r := &GiteaReconciler{Client: kube, Scheme: kube.Scheme()}
	key := types.NamespacedName{Name: "git-techzone", Namespace: externalNamespace}
	result, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key})
	if err != nil {
		t.Fatal(err)
	}
	gitea := &hyperv1.Gitea{}
	if err := kube.Get(context.Background(), key, gitea); err != nil {
		t.Fatal(err)
	}
	return result, gitea
}

func readyCondition(gitea *hyperv1.Gitea) *metav1.Condition {
	for i := range gitea.Status.Conditions {
		if gitea.Status.Conditions[i].Type == "Ready" {
			return &gitea.Status.Conditions[i]
		}
	}
	return nil
}

func TestReconcileExternalGiteaMarksReadyAndCreatesNothing(t *testing.T) {
	server := fakeExternalGiteaAPI(t)
	kube := newExternalFakeClient(t, newExternalGitea(server.URL), adminTokenSecret())

	result, gitea := reconcileExternalGitea(t, kube)

	if !gitea.Status.Ready {
		t.Fatal("status.ready = false, want true")
	}
	if cond := readyCondition(gitea); cond == nil || cond.Status != metav1.ConditionTrue || cond.Reason != "ApiUp" {
		t.Fatalf("Ready condition = %+v, want True/ApiUp", cond)
	}
	if result.RequeueAfter != externalResync {
		t.Fatalf("RequeueAfter = %v, want %v", result.RequeueAfter, externalResync)
	}
	assertNothingCreated(t, kube)
}

// assertNothingCreated checks that reconciling an external instance left the
// namespace as it was: no workloads, Services or Secrets besides the token.
func assertNothingCreated(t *testing.T, kube client.Client) {
	t.Helper()
	ctx := context.Background()
	in := client.InNamespace(externalNamespace)
	statefulSets, deployments, services, secrets := &appsv1.StatefulSetList{}, &appsv1.DeploymentList{}, &corev1.ServiceList{}, &corev1.SecretList{}
	for _, list := range []client.ObjectList{statefulSets, deployments, services, secrets} {
		if err := kube.List(ctx, list, in); err != nil {
			t.Fatal(err)
		}
	}
	if len(statefulSets.Items)+len(deployments.Items)+len(services.Items) != 0 || len(secrets.Items) != 1 {
		t.Fatalf("external reconcile created objects: statefulsets=%d deployments=%d services=%d secrets=%d",
			len(statefulSets.Items), len(deployments.Items), len(services.Items), len(secrets.Items))
	}
}

func TestReconcileExternalGiteaReportsUnreachableAPI(t *testing.T) {
	server := fakeExternalGiteaAPI(t)
	gitea := newExternalGitea(server.URL)
	gitea.Status.Ready = true // it was reachable before
	kube := newExternalFakeClient(t, gitea, adminTokenSecret())
	server.Close()

	result, got := reconcileExternalGitea(t, kube)

	if got.Status.Ready {
		t.Fatal("status.ready = true, want false once the API stops answering")
	}
	if cond := readyCondition(got); cond == nil || cond.Status != metav1.ConditionFalse || cond.Reason != "ApiUnreachable" {
		t.Fatalf("Ready condition = %+v, want False/ApiUnreachable", cond)
	}
	if result.RequeueAfter != externalRetry {
		t.Fatalf("RequeueAfter = %v, want %v", result.RequeueAfter, externalRetry)
	}
}

func TestExternalAuthProblem(t *testing.T) {
	managed := &hyperv1.Gitea{ObjectMeta: metav1.ObjectMeta{Name: "git"}}
	if problem := externalAuthProblem(managed); problem != "" {
		t.Fatalf("managed instance: problem = %q, want none", problem)
	}
	complete := newExternalGitea("http://gitea-http:3000")
	if problem := externalAuthProblem(complete); problem != "" {
		t.Fatalf("complete external instance: problem = %q, want none", problem)
	}

	noSelector := newExternalGitea("http://gitea-http:3000")
	noSelector.Spec.External.PodSelector = nil
	if problem := externalAuthProblem(noSelector); !strings.Contains(problem, "spec.external.podSelector") {
		t.Fatalf("problem = %q, want it to name spec.external.podSelector", problem)
	}
	noWorkload := newExternalGitea("http://gitea-http:3000")
	noWorkload.Spec.External.Workload = nil
	if problem := externalAuthProblem(noWorkload); !strings.Contains(problem, "spec.external.workload") {
		t.Fatalf("problem = %q, want it to name spec.external.workload", problem)
	}
}

func TestGiteaPodLabels(t *testing.T) {
	external := newExternalGitea("http://gitea-http:3000")
	if got := giteaPodLabels(external); got["app.kubernetes.io/instance"] != "gitea" || len(got) != 2 {
		t.Fatalf("external labels = %v, want spec.external.podSelector", got)
	}
	managed := &hyperv1.Gitea{ObjectMeta: metav1.ObjectMeta{Name: "git"}}
	if got := giteaPodLabels(managed); got["app.kubernetes.io/instance"] != "git" || got["app.kubernetes.io/component"] != "deployment" {
		t.Fatalf("managed labels = %v, want the operator's StatefulSet pod labels", got)
	}
}

func helmDeployment() *appsv1.Deployment {
	labels := map[string]string{"app.kubernetes.io/name": "gitea", "app.kubernetes.io/instance": "gitea"}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "gitea", Namespace: externalNamespace},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels, Annotations: map[string]string{"checksum/config": "abc"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "gitea", Image: "gitea/gitea:1.27-rootless"}}},
			},
		},
	}
}

func deploymentTemplateAnnotations(t *testing.T, kube client.Client) map[string]string {
	t.Helper()
	deployment := &appsv1.Deployment{}
	if err := kube.Get(context.Background(), types.NamespacedName{Name: "gitea", Namespace: externalNamespace}, deployment); err != nil {
		t.Fatal(err)
	}
	return deployment.Spec.Template.Annotations
}

func TestRestartGiteaForAuthPatchesExternalDeployment(t *testing.T) {
	kube := newExternalFakeClient(t, helmDeployment())
	r := &AuthReconciler{Client: kube, Scheme: kube.Scheme()}
	auth := &hyperv1.Auth{ObjectMeta: metav1.ObjectMeta{Name: "ibm-security-verify", Namespace: externalNamespace}}
	gitea := newExternalGitea("http://gitea-http:3000")
	key := authAnnotationKey(auth)

	if err := r.restartGiteaForAuth(context.Background(), gitea, auth, "hash-1"); err != nil {
		t.Fatal(err)
	}
	annotations := deploymentTemplateAnnotations(t, kube)
	if annotations[key] != "hash-1" || annotations["checksum/config"] != "abc" {
		t.Fatalf("annotations = %v, want %s=hash-1 and the chart's own annotations kept", annotations, key)
	}

	if err := r.restartGiteaForAuth(context.Background(), gitea, auth, ""); err != nil {
		t.Fatal(err)
	}
	if _, present := deploymentTemplateAnnotations(t, kube)[key]; present {
		t.Fatalf("annotation %s still present after removing it", key)
	}
}

// fakePodExecutor answers `gitea admin auth list` with listOutput and records
// every command.
type fakePodExecutor struct {
	listOutput string
	pods       []string
	commands   [][]string
}

func (f *fakePodExecutor) Exec(_ context.Context, _, pod, _ string, command []string, stdin io.Reader) (string, error) {
	_, _ = io.ReadAll(stdin)
	f.pods = append(f.pods, pod)
	args := command[4:] // after /bin/sh -c <script> gitea
	f.commands = append(f.commands, args)
	if slices.Equal(args, []string{"admin", "auth", "list"}) {
		return f.listOutput, nil
	}
	return "", nil
}

func readyHelmPod(name string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: externalNamespace,
			Labels: map[string]string{"app.kubernetes.io/name": "gitea", "app.kubernetes.io/instance": "gitea"}},
		Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}},
	}
}

func TestAuthAdoptsExistingSourceOnExternalInstance(t *testing.T) {
	gitea := newExternalGitea("http://gitea-http:3000")
	gitea.Status.Ready = true
	auth := &hyperv1.Auth{
		ObjectMeta: metav1.ObjectMeta{Name: "ibm-security-verify", Namespace: externalNamespace},
		Spec: hyperv1.AuthSpec{
			Name:         "IBM Security Verify",
			Provider:     "openidConnect",
			Instance:     hyperv1.InstanceType{Name: "git-techzone"},
			ClientID:     corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "oidc"}, Key: "client-id"},
			ClientSecret: corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "oidc"}, Key: "client-secret"},
		},
	}
	oidc := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "oidc", Namespace: externalNamespace},
		Data: map[string][]byte{"client-id": []byte("id"), "client-secret": []byte("secret")}}
	kube := newExternalFakeClient(t, gitea, auth, oidc, helmDeployment(), readyHelmPod("gitea-abc"))
	executor := &fakePodExecutor{listOutput: "ID\tName\tType\tEnabled\n3\tIBMid\tOAuth2\tfalse\n7\tIBM Security Verify\tOAuth2\ttrue\n"}
	r := &AuthReconciler{Client: kube, Scheme: kube.Scheme(), Executor: executor}

	key := types.NamespacedName{Name: "ibm-security-verify", Namespace: externalNamespace}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}

	update := executor.commands[len(executor.commands)-1]
	if !slices.Equal(update[:5], []string{"admin", "auth", "update-oauth", "--id", "7"}) {
		t.Fatalf("last command = %v, want update-oauth --id 7 (adopt the source by name, leave IBMid alone)", update)
	}
	for _, args := range executor.commands {
		if slices.Contains(args, "add-oauth") || slices.Contains(args, "delete") {
			t.Fatalf("unexpected command %v", args)
		}
	}
	if !slices.Equal(slices.Compact(executor.pods), []string{"gitea-abc"}) {
		t.Fatalf("commands ran in pods %v, want only the Helm pod gitea-abc", executor.pods)
	}
	if deploymentTemplateAnnotations(t, kube)[authAnnotationKey(auth)] == "" {
		t.Fatal("the Helm Deployment was not restarted to load the source")
	}
	got := &hyperv1.Auth{}
	if err := kube.Get(context.Background(), key, got); err != nil {
		t.Fatal(err)
	}
	if got.Status.SourceID != 7 {
		t.Fatalf("status.sourceID = %d, want 7", got.Status.SourceID)
	}
}

func TestAuthOnIncompleteExternalInstanceChangesNothing(t *testing.T) {
	gitea := newExternalGitea("http://gitea-http:3000")
	gitea.Status.Ready = true
	gitea.Spec.External.Workload = nil
	auth := &hyperv1.Auth{
		ObjectMeta: metav1.ObjectMeta{Name: "ibm-security-verify", Namespace: externalNamespace},
		Spec:       hyperv1.AuthSpec{Provider: "openidConnect", Instance: hyperv1.InstanceType{Name: "git-techzone"}},
	}
	kube := newExternalFakeClient(t, gitea, auth, readyHelmPod("gitea-abc"))
	executor := &fakePodExecutor{}
	r := &AuthReconciler{Client: kube, Scheme: kube.Scheme(), Executor: executor}

	key := types.NamespacedName{Name: "ibm-security-verify", Namespace: externalNamespace}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if len(executor.commands) != 0 {
		t.Fatalf("ran %v in Gitea, want nothing", executor.commands)
	}
	got := &hyperv1.Auth{}
	if err := kube.Get(context.Background(), key, got); err != nil {
		t.Fatal(err)
	}
	if len(got.Status.Conditions) == 0 || got.Status.Conditions[0].Reason != "ExternalInstanceIncomplete" {
		t.Fatalf("conditions = %+v, want ExternalInstanceIncomplete", got.Status.Conditions)
	}
}

// The operator may get and patch the Gitea workload but not list or watch it,
// so the manager's cached client cannot read it (its first read starts an
// informer the API server refuses, and blocks). The restart must read the
// workload through APIReader.
func TestAuthReadsExternalWorkloadWithoutTheCache(t *testing.T) {
	gitea := newExternalGitea("http://gitea-http:3000")
	gitea.Status.Ready = true
	auth := &hyperv1.Auth{
		ObjectMeta: metav1.ObjectMeta{Name: "ibm-security-verify", Namespace: externalNamespace},
		Spec: hyperv1.AuthSpec{
			Name:         "IBM Security Verify",
			Provider:     "openidConnect",
			Instance:     hyperv1.InstanceType{Name: "git-techzone"},
			ClientID:     corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "oidc"}, Key: "client-id"},
			ClientSecret: corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "oidc"}, Key: "client-secret"},
		},
	}
	oidc := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "oidc", Namespace: externalNamespace},
		Data: map[string][]byte{"client-id": []byte("id"), "client-secret": []byte("secret")}}
	kube := newExternalFakeClient(t, gitea, auth, oidc, helmDeployment(), readyHelmPod("gitea-abc"))
	cached := interceptor.NewClient(kube.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*appsv1.Deployment); ok {
				return errors.New("deployments.apps is forbidden: cannot list resource \"deployments\"")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
	executor := &fakePodExecutor{listOutput: "ID\tName\tType\tEnabled\n7\tIBM Security Verify\tOAuth2\ttrue\n"}
	r := &AuthReconciler{Client: cached, Scheme: kube.Scheme(), Executor: executor, APIReader: kube}

	key := types.NamespacedName{Name: "ibm-security-verify", Namespace: externalNamespace}
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	if deploymentTemplateAnnotations(t, kube)[authAnnotationKey(auth)] == "" {
		t.Fatal("the Helm Deployment was not restarted to load the source")
	}
}
