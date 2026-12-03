package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

type fakeJSONAPI struct {
	visibility string
	calls      []string
}

func (f *fakeJSONAPI) JSON(_ context.Context, method, path string, body, out any) error {
	f.calls = append(f.calls, method+" "+path)
	if method == http.MethodGet {
		data, _ := json.Marshal(map[string]string{"visibility": f.visibility})
		return json.Unmarshal(data, out)
	}
	f.visibility = body.(map[string]any)["visibility"].(string)
	return nil
}

func TestSyncTeamVisibility(t *testing.T) {
	for _, tc := range []struct {
		name, have, want string
		calls            int
	}{
		{"unset leaves it alone", "public", "", 0},
		{"matching reads only", "limited", "limited", 1},
		{"different is patched", "private", "public", 2},
	} {
		api := &fakeJSONAPI{visibility: tc.have}
		team := &hyperv1.Team{Name: "Development", Visibility: tc.want}
		if err := syncTeamVisibility(context.Background(), api, 7, team); err != nil {
			t.Fatal(err)
		}
		if len(api.calls) != tc.calls {
			t.Errorf("%s: calls = %v", tc.name, api.calls)
		}
		if tc.want != "" && api.visibility != tc.want {
			t.Errorf("%s: visibility = %q", tc.name, api.visibility)
		}
	}
}
