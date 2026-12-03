package controller

import (
	"context"
	"fmt"
	"net/http"

	"sigs.k8s.io/controller-runtime/pkg/log"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// jsonAPI sends a JSON request to the Gitea API (hclient.Client.JSON).
type jsonAPI interface {
	JSON(ctx context.Context, method, path string, body, out any) error
}

// syncTeamVisibility sets the team's visibility when the spec sets one and
// Gitea has another. The Gitea SDK does not know the field, so this uses the
// API directly.
func syncTeamVisibility(ctx context.Context, api jsonAPI, id int64, team *hyperv1.Team) error {
	if team.Visibility == "" {
		return nil
	}
	path := fmt.Sprintf("teams/%d", id)
	var current struct {
		Visibility string `json:"visibility"`
	}
	if err := api.JSON(ctx, http.MethodGet, path, nil, &current); err != nil {
		return fmt.Errorf("getting visibility of team %s: %w", team.Name, err)
	}
	if current.Visibility == team.Visibility {
		return nil
	}
	log.FromContext(ctx).Info("updating team visibility", "team", team.Name, "from", current.Visibility, "to", team.Visibility)
	body := map[string]any{"name": team.Name, "visibility": team.Visibility}
	if err := api.JSON(ctx, http.MethodPatch, path, body, nil); err != nil {
		return fmt.Errorf("updating visibility of team %s: %w", team.Name, err)
	}
	return nil
}
