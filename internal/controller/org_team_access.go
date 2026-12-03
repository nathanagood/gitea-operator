package controller

import (
	"maps"
	"slices"

	g "code.gitea.io/sdk/gitea"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// allTeamUnits is every repository unit a team can be given.
var allTeamUnits = []g.RepoUnitType{
	g.RepoUnitCode,
	g.RepoUnitIssues,
	g.RepoUnitPulls,
	g.RepoUnitExtIssues,
	g.RepoUnitWiki,
	g.RepoUnitExtWiki,
	g.RepoUnitReleases,
	g.RepoUnitProjects,
	g.RepoUnitPackages,
	g.RepoUnitActions,
}

// teamAccess is the permission part of a Gitea create/edit team request.
type teamAccess struct {
	Permission g.AccessMode
	Units      []g.RepoUnitType
	UnitsMap   map[string]string
}

// teamAccessFor turns a Team spec into the request Gitea expects. Gitea gives
// admin and owner teams admin access to every unit. For other teams it uses
// units_map when present, otherwise applies `permission` (read or write) to
// `units`; it rejects a team with neither. The SDK also rejects permission
// "none", so per-unit teams send read, which Gitea ignores in favour of the map.
func teamAccessFor(team *hyperv1.Team) teamAccess {
	switch g.AccessMode(team.Permission) {
	case g.AccessModeOwner:
		return teamAccess{Permission: g.AccessModeOwner, Units: allTeamUnits}
	case g.AccessModeAdmin:
		return teamAccess{Permission: g.AccessModeAdmin, Units: allTeamUnits}
	}

	if len(team.UnitsMap) > 0 {
		keys := slices.Sorted(maps.Keys(team.UnitsMap))
		units := make([]g.RepoUnitType, len(keys))
		for i, k := range keys {
			units[i] = g.RepoUnitType(k)
		}
		unitsMap := make(map[string]string, len(team.UnitsMap))
		for k, v := range team.UnitsMap {
			unitsMap[k] = string(v)
		}
		return teamAccess{Permission: g.AccessModeRead, Units: units, UnitsMap: unitsMap}
	}

	perm := g.AccessModeRead
	if g.AccessMode(team.Permission) == g.AccessModeWrite {
		perm = g.AccessModeWrite
	}
	units := allTeamUnits
	if len(team.Units) > 0 {
		units = make([]g.RepoUnitType, len(team.Units))
		for i, u := range team.Units {
			units[i] = g.RepoUnitType(u)
		}
	}
	return teamAccess{Permission: perm, Units: units}
}

// teamNeedsEdit reports whether Gitea's team differs from the spec in anything
// EditTeam would set: the description, the org-wide flags, or the access
// that access (from teamAccessFor) grants.
func teamNeedsEdit(fetched *g.Team, team *hyperv1.Team, access teamAccess) bool {
	if fetched.Description != team.Description ||
		fetched.CanCreateOrgRepo != team.CreateOrgRepo ||
		fetched.IncludesAllRepositories != team.IncludeAllRepos {
		return true
	}
	if access.Permission == g.AccessModeOwner || access.Permission == g.AccessModeAdmin ||
		fetched.Permission == g.AccessModeOwner || fetched.Permission == g.AccessModeAdmin {
		return fetched.Permission != access.Permission
	}
	return !maps.Equal(unitAccess(fetched.UnitsMap), unitAccess(wantedUnitsMap(access)))
}

// wantedUnitsMap is the access per unit that access grants.
func wantedUnitsMap(access teamAccess) map[string]string {
	if len(access.UnitsMap) > 0 {
		return access.UnitsMap
	}
	units := make(map[string]string, len(access.Units))
	for _, unit := range access.Units {
		units[string(unit)] = string(access.Permission)
	}
	return units
}

// unitAccess returns the access to every team unit, "none" where m has none.
func unitAccess(m map[string]string) map[string]string {
	out := make(map[string]string, len(allTeamUnits))
	for _, unit := range allTeamUnits {
		level := m[string(unit)]
		if level == "" {
			level = string(g.AccessModeNone)
		}
		out[string(unit)] = level
	}
	return out
}
