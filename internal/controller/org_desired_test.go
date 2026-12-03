package controller

import (
	"testing"

	g "code.gitea.io/sdk/gitea"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// An Org that sets nothing matches a live org with empty fields that is
// private, so the operator leaves it alone.
func TestDesiredOrgMatchesBareLiveOrg(t *testing.T) {
	org := &hyperv1.Org{Spec: hyperv1.OrgSpec{Name: "ITZ"}}
	live := &g.Organization{Name: "ITZ", Visibility: "private"}

	want, vis := desiredOrg(org)

	if vis != g.VisibleTypePrivate {
		t.Fatalf("visibility = %q, want private", vis)
	}
	if !compare(want, live) {
		t.Fatalf("desired %+v differs from live %+v", want, live)
	}
}

func TestDesiredOrgCopiesSpec(t *testing.T) {
	org := &hyperv1.Org{Spec: hyperv1.OrgSpec{Name: "itz-content", FullName: "Content", Website: "https://example.com", Visibility: "limited"}}

	want, vis := desiredOrg(org)

	if vis != g.VisibleTypeLimited || want.Visibility != "limited" || want.Website != "https://example.com" || want.FullName != "Content" {
		t.Fatalf("desired = %+v, %q", want, vis)
	}
}
