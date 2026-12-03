package controller

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	g "code.gitea.io/sdk/gitea"
)

// fakeOrgRenamer records the renames it is asked for.
type fakeOrgRenamer struct {
	renames []string
	err     error
}

func (f *fakeOrgRenamer) RenameOrg(org string, opt g.RenameOrgOption) (*g.Response, error) {
	f.renames = append(f.renames, org+"->"+opt.NewName)
	return response(http.StatusNoContent), f.err
}

func TestFixOrgNameCaseRenamesWhenOnlyCaseDiffers(t *testing.T) {
	api := &fakeOrgRenamer{}

	if err := fixOrgNameCase(context.Background(), api, "itz", "ITZ"); err != nil {
		t.Fatal(err)
	}
	if len(api.renames) != 1 || api.renames[0] != "itz->ITZ" {
		t.Fatalf("renames = %v, want [itz->ITZ]", api.renames)
	}
}

func TestFixOrgNameCaseLeavesOtherNamesAlone(t *testing.T) {
	for _, tc := range []struct{ current, want string }{
		{"ITZ", "ITZ"},     // already right
		{"itz", "itz-aap"}, // a different name, not a case fix
	} {
		api := &fakeOrgRenamer{}
		if err := fixOrgNameCase(context.Background(), api, tc.current, tc.want); err != nil {
			t.Fatal(err)
		}
		if len(api.renames) != 0 {
			t.Fatalf("%s -> %s: renames = %v, want none", tc.current, tc.want, api.renames)
		}
	}
}

func TestFixOrgNameCaseReturnsRenameError(t *testing.T) {
	api := &fakeOrgRenamer{err: errors.New("403 Forbidden")}

	err := fixOrgNameCase(context.Background(), api, "itz", "ITZ")
	if err == nil || !strings.Contains(err.Error(), "renaming organization itz to ITZ") {
		t.Fatalf("err = %v, want the rename error with context", err)
	}
}
