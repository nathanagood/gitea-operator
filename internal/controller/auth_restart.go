package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// authAnnotationPrefix marks the Gitea pod template with the config hash of
// each applied Auth.
//
// `gitea admin auth add-oauth|update-oauth|delete` only changes the database:
// the CLI process registers the OAuth2 provider in its own memory and exits,
// and the running server keeps the providers it loaded at startup. Changing the
// annotation rolls the StatefulSet so the server reloads them. Writing the same
// hash again is a no-op, so re-applying an unchanged config never restarts.
const authAnnotationPrefix = "auth.hyperspike.io/"

// authAnnotationKey is the pod template annotation for one Auth. The name part
// of an annotation key is limited to 63 characters.
func authAnnotationKey(auth *hyperv1.Auth) string {
	name := auth.Namespace + "." + auth.Name
	if len(name) > 63 {
		name = strings.TrimRight(name[:63], "-.")
	}
	return authAnnotationPrefix + name
}

// restartGiteaForAuth sets the Auth's pod template annotation to hash, or
// removes it when hash is empty, on the workload that runs the instance's
// Gitea pods: the operator's StatefulSet, or spec.external.workload. The
// workload rolls only if the value changed.
func (r *AuthReconciler) restartGiteaForAuth(ctx context.Context, gitea *hyperv1.Gitea, auth *hyperv1.Auth, hash string) error {
	workload, err := giteaWorkload(gitea)
	if err != nil {
		return err
	}
	kind := workload.GetObjectKind().GroupVersionKind().Kind
	if err := r.workloadReader().Get(ctx, client.ObjectKeyFromObject(workload), workload); err != nil {
		return fmt.Errorf("getting gitea %s %s: %w", kind, workload.GetName(), err)
	}
	key := authAnnotationKey(auth)
	current, present := podTemplateAnnotations(workload)[key]
	if current == hash && (present || hash == "") {
		return nil
	}

	var value any = hash // a null value removes the annotation in a merge patch
	if hash == "" {
		value = nil
	}
	patch, err := json.Marshal(map[string]any{
		"spec": map[string]any{"template": map[string]any{"metadata": map[string]any{
			"annotations": map[string]any{key: value},
		}}},
	})
	if err != nil {
		return err
	}
	log.FromContext(ctx).Info("restarting gitea to load authentication sources", "kind", kind, "name", workload.GetName(), "annotation", key)
	if err := r.Patch(ctx, workload, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return fmt.Errorf("restarting gitea %s %s: %w", kind, workload.GetName(), err)
	}
	return nil
}

// workloadReader returns the reader for the Gitea workload: the uncached
// APIReader, or Client when none is set.
func (r *AuthReconciler) workloadReader() client.Reader {
	if r.APIReader != nil {
		return r.APIReader
	}
	return r.Client
}

// giteaWorkload returns an empty object, with its kind, name and namespace
// set, for the workload that runs the instance's Gitea pods.
func giteaWorkload(gitea *hyperv1.Gitea) (client.Object, error) {
	kind, name := "StatefulSet", gitea.Name
	if gitea.IsExternal() {
		if gitea.Spec.External.Workload == nil {
			return nil, fmt.Errorf("gitea %s/%s has no spec.external.workload", gitea.Namespace, gitea.Name)
		}
		kind, name = gitea.Spec.External.Workload.Kind, gitea.Spec.External.Workload.Name
	}
	meta := metav1.ObjectMeta{Name: name, Namespace: gitea.Namespace}
	switch kind {
	case "StatefulSet":
		return &appsv1.StatefulSet{TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: kind}, ObjectMeta: meta}, nil
	case "Deployment":
		return &appsv1.Deployment{TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: kind}, ObjectMeta: meta}, nil
	default:
		return nil, fmt.Errorf("gitea %s/%s: unsupported workload kind %q", gitea.Namespace, gitea.Name, kind)
	}
}

// podTemplateAnnotations returns the pod template annotations of a workload
// from giteaWorkload.
func podTemplateAnnotations(workload client.Object) map[string]string {
	switch w := workload.(type) {
	case *appsv1.StatefulSet:
		return w.Spec.Template.Annotations
	case *appsv1.Deployment:
		return w.Spec.Template.Annotations
	default:
		return nil
	}
}
