package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	g "code.gitea.io/sdk/gitea"
	"sigs.k8s.io/controller-runtime/pkg/log"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// syncRepoSettings applies the settings the spec sets and Gitea has
// differently. Unset settings are left alone.
func syncRepoSettings(ctx context.Context, api repoAPI, owner, name string, settings *hyperv1.RepoSettings) error {
	if settings == nil {
		return nil
	}
	current, err := api.RepoJSON(ctx, owner, name)
	if err != nil {
		return fmt.Errorf("getting settings of %s/%s: %w", owner, name, err)
	}
	patch, err := settingsPatch(current, settings)
	if err != nil || len(patch) == 0 {
		return err
	}
	log.FromContext(ctx).Info("updating repository settings", "org", owner, "repo", name, "settings", sortedKeys(patch))
	if err := api.PatchRepo(ctx, owner, name, patch); err != nil {
		return fmt.Errorf("updating settings of %s/%s: %w", owner, name, err)
	}
	return nil
}

// settingsPatch returns the settings that differ between the spec and the
// repository as Gitea reports it. The spec's field names are Gitea's, so its
// JSON is the patch.
func settingsPatch(current map[string]any, settings *hyperv1.RepoSettings) (map[string]any, error) {
	want, err := toJSONMap(settings)
	if err != nil {
		return nil, err
	}
	patch := map[string]any{}
	for key, value := range want {
		if !reflect.DeepEqual(current[key], value) {
			patch[key] = value
		}
	}
	return patch, nil
}

// syncRepoTeams gives exactly the listed teams access to the repository. Teams
// that include all repositories, and Owners, are not touched. Unset leaves
// team access alone.
func syncRepoTeams(ctx context.Context, api repoAPI, owner, name string, teams *[]string) error {
	if teams == nil {
		return nil
	}
	current, _, err := api.GetRepoTeams(owner, name)
	if err != nil {
		return fmt.Errorf("listing teams of %s/%s: %w", owner, name, err)
	}
	add, remove := repoTeamChanges(current, *teams)
	logger := log.FromContext(ctx)
	for _, team := range add {
		logger.Info("giving team access to repository", "org", owner, "repo", name, "team", team)
		if _, err := api.AddRepoTeam(owner, name, team); err != nil {
			return fmt.Errorf("adding team %s to %s/%s: %w", team, owner, name, err)
		}
	}
	for _, team := range remove {
		logger.Info("removing team access to repository", "org", owner, "repo", name, "team", team)
		if _, err := api.RemoveRepoTeam(owner, name, team); err != nil {
			return fmt.Errorf("removing team %s from %s/%s: %w", team, owner, name, err)
		}
	}
	return nil
}

// repoTeamChanges returns the listed teams that lack access, and the teams
// with explicit access that are not listed. Gitea team names are compared
// regardless of case.
func repoTeamChanges(current []*g.Team, want []string) (add, remove []string) {
	for _, name := range want {
		if !slicesContainsFold(teamNames(current), name) {
			add = append(add, name)
		}
	}
	for _, team := range current {
		if hasImplicitAccess(team) {
			continue
		}
		if !slicesContainsFold(want, team.Name) {
			remove = append(remove, team.Name)
		}
	}
	return add, remove
}

// hasImplicitAccess reports whether the team reaches every repository of its
// org without being added to them.
func hasImplicitAccess(team *g.Team) bool {
	return team.IncludesAllRepositories || team.Permission == g.AccessModeOwner
}

func teamNames(teams []*g.Team) []string {
	names := make([]string, len(teams))
	for i, team := range teams {
		names[i] = team.Name
	}
	return names
}

func slicesContainsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

// toJSONMap returns v as the map its JSON encoding decodes to.
func toJSONMap(v any) (map[string]any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	return out, json.Unmarshal(data, &out)
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
