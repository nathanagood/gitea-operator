package controller

import (
	"context"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/log"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
	hclient "hyperspike.io/gitea-operator/internal/client"
)

const (
	// externalRetry is how soon an unreachable external instance is checked
	// again.
	externalRetry = 30 * time.Second
	// externalResync is how often a reachable external instance is checked.
	externalResync = 5 * time.Minute
)

// reconcileExternal handles a Gitea the operator does not run: it creates
// nothing and only records in status whether the API answers with the
// configured token. Orgs, Repos, Users and Auths wait for status.ready.
func (r *GiteaReconciler) reconcileExternal(ctx context.Context, gitea *hyperv1.Gitea) (ctrl.Result, error) {
	_, connectErr := hclient.Connect(ctx, r.Client, gitea)
	if connectErr != nil {
		log.FromContext(ctx).Info("external gitea is not reachable", "url", gitea.Spec.External.URL, "error", connectErr.Error())
	}
	if err := r.setExternalStatus(ctx, gitea, connectErr); err != nil {
		return ctrl.Result{}, err
	}
	if connectErr != nil {
		return ctrl.Result{RequeueAfter: externalRetry}, nil
	}
	return ctrl.Result{RequeueAfter: externalResync}, nil
}

// setExternalStatus sets status.ready and the Ready condition from the result
// of connecting, writing only when something changed.
func (r *GiteaReconciler) setExternalStatus(ctx context.Context, gitea *hyperv1.Gitea, connectErr error) error {
	condition := externalReadyCondition(gitea.Generation, connectErr)
	ready := connectErr == nil
	changed := meta.SetStatusCondition(&gitea.Status.Conditions, condition)
	if gitea.Status.Ready != ready {
		gitea.Status.Ready = ready
		changed = true
	}
	if !changed {
		return nil
	}
	return r.Status().Update(ctx, gitea)
}

// externalReadyCondition describes whether an external instance's API answered.
func externalReadyCondition(generation int64, connectErr error) metav1.Condition {
	if connectErr != nil {
		return metav1.Condition{
			Type: "Ready", Status: metav1.ConditionFalse, Reason: "ApiUnreachable",
			Message: connectErr.Error(), ObservedGeneration: generation,
		}
	}
	return metav1.Condition{
		Type: "Ready", Status: metav1.ConditionTrue, Reason: "ApiUp",
		Message: "external Gitea API answers with the admin token", ObservedGeneration: generation,
	}
}
