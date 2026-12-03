package controller

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

func TestPostgresOwnedTypes(t *testing.T) {
	for _, tc := range []struct {
		cnpg, zalando bool
		owned         int
		found         bool
	}{
		{false, false, 0, false},
		{true, false, 1, true},
		{false, true, 1, true},
		{true, true, 2, true},
	} {
		owned, found := postgresOwnedTypes(tc.cnpg, tc.zalando)
		if len(owned) != tc.owned || found != tc.found {
			t.Errorf("cnpg=%v zalando=%v: owned=%d found=%v", tc.cnpg, tc.zalando, len(owned), found)
		}
	}
}

func reconcileWithoutPostgres(t *testing.T, gitea *hyperv1.Gitea) *hyperv1.Gitea {
	t.Helper()
	kube := newExternalFakeClient(t, gitea)
	r := &GiteaReconciler{Client: kube, Scheme: kube.Scheme(), externalOnly: true}
	key := types.NamespacedName{Name: gitea.Name, Namespace: gitea.Namespace}
	for range 2 { // a second pass must not fail or change anything
		if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
			t.Fatal(err)
		}
	}
	var got hyperv1.Gitea
	if err := kube.Get(context.Background(), key, &got); err != nil {
		t.Fatal(err)
	}
	in := client.InNamespace(gitea.Namespace)
	for _, list := range []client.ObjectList{&appsv1.StatefulSetList{}, &corev1.ServiceList{}, &corev1.SecretList{}, &corev1.ServiceAccountList{}} {
		if err := kube.List(context.Background(), list, in); err != nil {
			t.Fatal(err)
		}
		if n := meta.LenList(list); n != 0 {
			t.Fatalf("created %d %T", n, list)
		}
	}
	return &got
}

func TestManagedGiteaWithoutPostgresOperatorIsRefused(t *testing.T) {
	gitea := &hyperv1.Gitea{ObjectMeta: metav1.ObjectMeta{Name: "git", Namespace: externalNamespace}}

	got := reconcileWithoutPostgres(t, gitea)

	cond := readyCondition(got)
	if got.Status.Ready || cond == nil || cond.Status != metav1.ConditionFalse || cond.Reason != "NoPostgresOperator" {
		t.Fatalf("status = ready %v, condition %+v; want not ready, NoPostgresOperator", got.Status.Ready, cond)
	}
}

func TestExternalGiteaWithoutPostgresOperatorIsServed(t *testing.T) {
	server := fakeExternalGiteaAPI(t)
	kube := newExternalFakeClient(t, newExternalGitea(server.URL), adminTokenSecret())
	r := &GiteaReconciler{Client: kube, Scheme: kube.Scheme(), externalOnly: true}
	g := newExternalGitea(server.URL)
	key := types.NamespacedName{Name: g.Name, Namespace: g.Namespace}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: key}); err != nil {
		t.Fatal(err)
	}
	var got hyperv1.Gitea
	if err := kube.Get(context.Background(), key, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Status.Ready {
		t.Fatal("external Gitea not ready in external-only mode")
	}
}
