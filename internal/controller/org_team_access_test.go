package controller

import (
	"slices"
	"testing"

	g "code.gitea.io/sdk/gitea"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

func TestTeamAccessFor(t *testing.T) {
	cases := []struct {
		name     string
		team     hyperv1.Team
		perm     g.AccessMode
		units    []g.RepoUnitType
		unitsMap map[string]string
	}{
		{"owner", hyperv1.Team{Permission: "owner", Units: []string{"repo.code"}}, g.AccessModeOwner, allTeamUnits, nil},
		{"admin ignores map", hyperv1.Team{Permission: "admin", UnitsMap: map[string]hyperv1.TeamUnitAccess{"repo.code": "read"}}, g.AccessModeAdmin, allTeamUnits, nil},
		{"unset is read on all units", hyperv1.Team{}, g.AccessModeRead, allTeamUnits, nil},
		{"none is read", hyperv1.Team{Permission: "none", Units: []string{"repo.code"}}, g.AccessModeRead, []g.RepoUnitType{g.RepoUnitCode}, nil},
		{"write on listed units", hyperv1.Team{Permission: "write", Units: []string{"repo.code", "repo.wiki"}}, g.AccessModeWrite, []g.RepoUnitType{g.RepoUnitCode, g.RepoUnitWiki}, nil},
		{
			"units map wins", hyperv1.Team{Permission: "write", Units: []string{"repo.actions"}, UnitsMap: map[string]hyperv1.TeamUnitAccess{"repo.wiki": "read", "repo.code": "write"}},
			g.AccessModeRead, []g.RepoUnitType{g.RepoUnitCode, g.RepoUnitWiki}, map[string]string{"repo.code": "write", "repo.wiki": "read"},
		},
	}
	for _, c := range cases {
		got := teamAccessFor(&c.team)
		if got.Permission != c.perm || !slices.Equal(got.Units, c.units) || len(got.UnitsMap) != len(c.unitsMap) {
			t.Errorf("%s: got %+v", c.name, got)
			continue
		}
		for k, v := range c.unitsMap {
			if got.UnitsMap[k] != v {
				t.Errorf("%s: unitsMap[%s] = %q, want %q", c.name, k, got.UnitsMap[k], v)
			}
		}
	}
}

// Teams as Gitea 1.27 reports them on the live instance.
func liveOwnersTeam() *g.Team {
	return &g.Team{Name: "Owners", Permission: g.AccessModeOwner, CanCreateOrgRepo: true, IncludesAllRepositories: true,
		UnitsMap: map[string]string{"repo.code": "owner", "repo.issues": "owner"}}
}

func liveDevelopmentTeam() *g.Team {
	return &g.Team{Name: "Development", Description: "Development", Permission: g.AccessModeNone, CanCreateOrgRepo: true,
		UnitsMap: map[string]string{"repo.code": "write", "repo.issues": "write", "repo.pulls": "write", "repo.wiki": "write",
			"repo.releases": "write", "repo.projects": "write", "repo.packages": "write", "repo.actions": "write",
			"repo.ext_issues": "none", "repo.ext_wiki": "none"}}
}

func TestTeamNeedsEditIsFalseForMatchingLiveTeams(t *testing.T) {
	owners := &hyperv1.Team{Name: "Owners", Permission: "owner", CreateOrgRepo: true, IncludeAllRepos: true}
	if teamNeedsEdit(liveOwnersTeam(), owners, teamAccessFor(owners)) {
		t.Fatal("Owners matches but would be edited")
	}
	development := &hyperv1.Team{Name: "Development", Description: "Development", CreateOrgRepo: true,
		UnitsMap: map[string]hyperv1.TeamUnitAccess{"repo.code": "write", "repo.issues": "write", "repo.pulls": "write",
			"repo.wiki": "write", "repo.releases": "write", "repo.projects": "write", "repo.packages": "write", "repo.actions": "write"}}
	if teamNeedsEdit(liveDevelopmentTeam(), development, teamAccessFor(development)) {
		t.Fatal("Development matches (units it leaves out are none) but would be edited")
	}
}

func TestTeamNeedsEditDetectsDrift(t *testing.T) {
	base := func() *hyperv1.Team {
		return &hyperv1.Team{Name: "Development", Description: "Development", CreateOrgRepo: true,
			UnitsMap: map[string]hyperv1.TeamUnitAccess{"repo.code": "write", "repo.issues": "write", "repo.pulls": "write",
				"repo.wiki": "write", "repo.releases": "write", "repo.projects": "write", "repo.packages": "write", "repo.actions": "write"}}
	}
	for name, change := range map[string]func(*hyperv1.Team){
		"description":     func(t *hyperv1.Team) { t.Description = "" },
		"createOrgRepo":   func(t *hyperv1.Team) { t.CreateOrgRepo = false },
		"includeAllRepos": func(t *hyperv1.Team) { t.IncludeAllRepos = true },
		"unit level":      func(t *hyperv1.Team) { t.UnitsMap["repo.wiki"] = "read" },
		"extra unit":      func(t *hyperv1.Team) { t.UnitsMap["repo.ext_wiki"] = "read" },
		"to admin":        func(t *hyperv1.Team) { t.Permission = "admin"; t.UnitsMap = nil },
	} {
		team := base()
		change(team)
		if !teamNeedsEdit(liveDevelopmentTeam(), team, teamAccessFor(team)) {
			t.Errorf("%s: drift not detected", name)
		}
	}
}
