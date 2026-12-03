package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

var _ = Describe("Gitea spec.external", func() {
	ctx := context.Background()

	create := func(name string, external *hyperv1.ExternalSpec) *hyperv1.Gitea {
		gitea := &hyperv1.Gitea{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: DEFAULT},
			Spec:       hyperv1.GiteaSpec{External: external},
		}
		Expect(k8sClient.Create(ctx, gitea)).To(Succeed())
		DeferCleanup(func() { Expect(k8sClient.Delete(ctx, gitea)).To(Succeed()) })
		return gitea
	}
	external := func() *hyperv1.ExternalSpec {
		return &hyperv1.ExternalSpec{
			URL:            "http://gitea-http.techzone-gitea.svc:3000",
			AdminSecretRef: hyperv1.SecretKeyRef{Name: "gitea-operator-token"},
		}
	}

	It("defaults the admin secret key to token", func() {
		gitea := create("ext-default-key", external())
		Expect(gitea.Spec.External.AdminSecretRef.Key).To(Equal("token"))
	})

	It("rejects removing spec.external", func() {
		gitea := create("ext-remove", external())
		gitea.Spec.External = nil
		Expect(k8sClient.Update(ctx, gitea)).To(MatchError(ContainSubstring("cannot be added to or removed")))
	})

	It("rejects adding spec.external to a Gitea the operator runs", func() {
		gitea := create("ext-add", nil)
		gitea.Spec.External = external()
		Expect(k8sClient.Update(ctx, gitea)).To(MatchError(ContainSubstring("cannot be added to or removed")))
	})

	It("allows changing the external settings", func() {
		gitea := create("ext-change", external())
		gitea.Spec.External.URL = "https://git.techzone.ibm.com"
		gitea.Spec.External.Workload = &hyperv1.WorkloadRef{Kind: "Deployment", Name: "gitea"}
		Expect(k8sClient.Update(ctx, gitea)).To(Succeed())
	})

	It("rejects a URL without a scheme and an unknown workload kind", func() {
		bad := external()
		bad.URL = "gitea-http:3000"
		Expect(k8sClient.Create(ctx, &hyperv1.Gitea{
			ObjectMeta: metav1.ObjectMeta{Name: "ext-bad-url", Namespace: DEFAULT},
			Spec:       hyperv1.GiteaSpec{External: bad},
		})).NotTo(Succeed())

		bad = external()
		bad.Workload = &hyperv1.WorkloadRef{Kind: "DaemonSet", Name: "gitea"}
		Expect(k8sClient.Create(ctx, &hyperv1.Gitea{
			ObjectMeta: metav1.ObjectMeta{Name: "ext-bad-kind", Namespace: DEFAULT},
			Spec:       hyperv1.GiteaSpec{External: bad},
		})).NotTo(Succeed())
	})
})
