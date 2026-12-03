package controller

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	g "code.gitea.io/sdk/gitea"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

func boolPtr(b bool) *bool           { return &b }
func strPtr(s string) *string        { return &s }
func teamsPtr(t ...string) *[]string { return &t }

// syncTwice runs syncRepo twice and returns the writes of each pass.
func syncTwice(t *testing.T, api *fakeRepoAPI, repo *hyperv1.Repo) (first, second []string) {
	t.Helper()
	if err := syncRepo(context.Background(), api, "ITZ", repo); err != nil {
		t.Fatal(err)
	}
	first, api.writes = api.writes, nil
	edits := len(api.edits)
	if err := syncRepo(context.Background(), api, "ITZ", repo); err != nil {
		t.Fatal(err)
	}
	if len(api.edits) != edits {
		t.Fatalf("second pass edited the repository again: %+v", api.edits[edits:])
	}
	return first, api.writes
}

func TestSyncRepoKeepsDefaultBranchInLine(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools", DefaultBranch: "main"})
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools", DefaultBranch: "develop"})

	syncTwice(t, api, repo)

	if got := api.repos["itz/tools"].DefaultBranch; got != "develop" {
		t.Fatalf("default branch = %q, want develop", got)
	}
	if len(api.edits) != 1 || api.edits[0].DefaultBranch == nil {
		t.Fatalf("edits = %+v, want one default branch edit", api.edits)
	}
}

func TestSyncRepoAppliesOnlySetAndDifferingSettings(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools"})
	api.settings["itz/tools"] = map[string]any{"has_actions": true, "has_wiki": true, "default_merge_style": "merge"}
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools", Settings: &hyperv1.RepoSettings{
		HasActions: boolPtr(false), HasWiki: boolPtr(true), DefaultMergeStyle: strPtr("fast-forward-only"),
	}})

	first, second := syncTwice(t, api, repo)

	if !slices.Equal(first, []string{"patch default_merge_style,has_actions"}) {
		t.Fatalf("first pass writes = %v, want only the two differing settings", first)
	}
	if len(second) != 0 {
		t.Fatalf("second pass writes = %v, want none", second)
	}
}

func TestSyncRepoLeavesUnsetListsAlone(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools"})
	api.teams["itz/tools"] = []*g.Team{{Name: "Development"}}
	api.protections["itz/tools"] = []map[string]any{{"rule_name": "main"}}
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools"})

	first, _ := syncTwice(t, api, repo)

	if len(first) != 0 {
		t.Fatalf("writes = %v, want none when teams, branch_protections and settings are unset", first)
	}
}

func TestSyncRepoTeamsMatchesListExactly(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools"})
	api.teams["itz/tools"] = []*g.Team{
		{Name: "Owners", Permission: g.AccessModeOwner},
		{Name: "Platform-Engineering", IncludesAllRepositories: true},
		{Name: "Development"},
		{Name: "Legacy"},
	}
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools", Teams: teamsPtr("development", "Architecture")})

	first, second := syncTwice(t, api, repo)

	if !slices.Equal(first, []string{"add-team Architecture", "remove-team Legacy"}) {
		t.Fatalf("first pass writes = %v, want Architecture added and Legacy removed (Owners and all-repo teams untouched, names case-insensitive)", first)
	}
	if len(second) != 0 {
		t.Fatalf("second pass writes = %v, want none", second)
	}
}

// liveRule is a rule as Gitea 1.27's API returns it (see a live snapshot).
func liveRule(name string, priority float64) map[string]any {
	var rule map[string]any
	_ = json.Unmarshal([]byte(`{"branch_name":"`+name+`","rule_name":"`+name+`","priority":1,
		"enable_push":false,"enable_push_whitelist":false,"push_whitelist_usernames":[],"push_whitelist_teams":[],
		"push_whitelist_deploy_keys":false,"enable_force_push":false,"enable_force_push_allowlist":false,
		"force_push_allowlist_usernames":[],"force_push_allowlist_teams":[],"force_push_allowlist_deploy_keys":false,
		"enable_merge_whitelist":false,"merge_whitelist_usernames":[],"merge_whitelist_teams":[],
		"enable_bypass_allowlist":false,"bypass_allowlist_usernames":[],"bypass_allowlist_teams":[],
		"enable_status_check":false,"status_check_contexts":null,"required_approvals":0,
		"enable_approvals_whitelist":false,"approvals_whitelist_username":[],"approvals_whitelist_teams":[],
		"block_on_rejected_reviews":true,"block_on_official_review_requests":false,"block_on_outdated_branch":false,
		"dismiss_stale_approvals":false,"ignore_stale_approvals":false,"require_signed_commits":false,
		"protected_file_patterns":"","unprotected_file_patterns":"","block_admin_merge_override":false,
		"created_at":"2026-11-24T03:17:12Z","updated_at":"2026-11-24T03:17:12Z"}`), &rule)
	rule["priority"] = priority
	return rule
}

func TestSyncBranchProtectionsMatchesLiveRuleWithoutWrites(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools"})
	api.protections["itz/tools"] = []map[string]any{liveRule("main", 1), liveRule("master", 2)}
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools", BranchProtections: &[]hyperv1.BranchProtection{
		{RuleName: "main", BlockOnRejectedReviews: true},
		{RuleName: "master", BlockOnRejectedReviews: true},
	}})

	first, _ := syncTwice(t, api, repo)

	if len(first) != 0 {
		t.Fatalf("writes = %v, want none: the spec matches the live rules", first)
	}
}

func TestSyncBranchProtectionsCreatesEditsAndDeletes(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools"})
	api.protections["itz/tools"] = []map[string]any{liveRule("main", 1), liveRule("old", 2)}
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools", BranchProtections: &[]hyperv1.BranchProtection{
		{RuleName: "main", BlockOnRejectedReviews: true, RequiredApprovals: 1, DismissStaleApprovals: true},
		{RuleName: "release/*", EnableStatusCheck: true, StatusCheckContexts: []string{"ci/build"}},
	}})

	first, second := syncTwice(t, api, repo)

	if !slices.Equal(first, []string{"delete-rule old", "edit-rule main", "create-rule release/*"}) {
		t.Fatalf("first pass writes = %v", first)
	}
	if len(second) != 0 {
		t.Fatalf("second pass writes = %v, want none", second)
	}
	rules := api.protections["itz/tools"]
	if rules[0]["required_approvals"] != float64(1) || rules[0]["priority"] != float64(1) {
		t.Fatalf("main = %v, want required_approvals 1 at priority 1", rules[0])
	}
	if rules[1]["rule_name"] != "release/*" || rules[1]["priority"] != float64(2) || rules[1]["enable_push"] != false {
		t.Fatalf("release/* = %v, want priority 2 with every unset field sent as off", rules[1])
	}
}

func TestSyncBranchProtectionsEmptyListDeletesAll(t *testing.T) {
	api := newFakeRepoAPI(&g.Repository{FullName: "ITZ/tools"})
	api.protections["itz/tools"] = []map[string]any{liveRule("main", 1)}
	repo := newRepo("itz-tools", hyperv1.RepoSpec{Name: "tools", BranchProtections: &[]hyperv1.BranchProtection{}})

	first, _ := syncTwice(t, api, repo)

	if !slices.Equal(first, []string{"delete-rule main"}) {
		t.Fatalf("writes = %v, want main deleted", first)
	}
}
