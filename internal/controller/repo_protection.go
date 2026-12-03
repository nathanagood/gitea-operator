package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/log"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// protectionPlan is what it takes to bring a repository's branch protection
// rules in line with the spec.
type protectionPlan struct {
	create []map[string]any
	edit   map[string]map[string]any // by rule name
	delete []string
}

// syncBranchProtections makes the repository's rules exactly the listed ones,
// in the listed priority order. Unset leaves the rules alone.
func syncBranchProtections(ctx context.Context, api repoAPI, owner, name string, rules *[]hyperv1.BranchProtection) error {
	if rules == nil {
		return nil
	}
	current, err := api.BranchProtectionsJSON(ctx, owner, name)
	if err != nil {
		return fmt.Errorf("listing branch protections of %s/%s: %w", owner, name, err)
	}
	plan, err := protectionChanges(current, *rules)
	if err != nil {
		return err
	}
	return applyProtectionPlan(ctx, api, owner, name, plan)
}

func applyProtectionPlan(ctx context.Context, api repoAPI, owner, name string, plan protectionPlan) error {
	logger := log.FromContext(ctx)
	for _, rule := range plan.delete {
		logger.Info("deleting branch protection", "org", owner, "repo", name, "rule", rule)
		if err := api.DeleteBranchProtectionJSON(ctx, owner, name, rule); err != nil {
			return fmt.Errorf("deleting branch protection %s of %s/%s: %w", rule, owner, name, err)
		}
	}
	for rule, fields := range plan.edit {
		logger.Info("updating branch protection", "org", owner, "repo", name, "rule", rule)
		if err := api.EditBranchProtectionJSON(ctx, owner, name, rule, fields); err != nil {
			return fmt.Errorf("updating branch protection %s of %s/%s: %w", rule, owner, name, err)
		}
	}
	for _, fields := range plan.create {
		logger.Info("creating branch protection", "org", owner, "repo", name, "rule", fields["rule_name"])
		if err := api.CreateBranchProtectionJSON(ctx, owner, name, fields); err != nil {
			return fmt.Errorf("creating branch protection %v of %s/%s: %w", fields["rule_name"], owner, name, err)
		}
	}
	return nil
}

// protectionChanges compares Gitea's rules with the spec's. A listed rule
// is matched by name; its priority is its 1-based position in the list.
func protectionChanges(current []map[string]any, rules []hyperv1.BranchProtection) (protectionPlan, error) {
	plan := protectionPlan{edit: map[string]map[string]any{}}
	existing := map[string]map[string]any{}
	for _, rule := range current {
		existing[ruleName(rule)] = rule
	}
	listed := map[string]bool{}
	for i := range rules {
		want, err := desiredProtection(&rules[i], i+1)
		if err != nil {
			return plan, err
		}
		listed[rules[i].RuleName] = true
		have, found := existing[rules[i].RuleName]
		if !found {
			plan.create = append(plan.create, want)
			continue
		}
		if !protectionMatches(have, want) {
			edit := maps.Clone(want)
			delete(edit, "rule_name")
			plan.edit[rules[i].RuleName] = edit
		}
	}
	for _, rule := range current {
		if !listed[ruleName(rule)] {
			plan.delete = append(plan.delete, ruleName(rule))
		}
	}
	return plan, nil
}

// desiredProtection is the full request body for a rule: every field Gitea
// knows, with the zero value for those the spec leaves out, so an update also
// turns off what the spec does not set.
func desiredProtection(rule *hyperv1.BranchProtection, priority int) (map[string]any, error) {
	want := protectionZeroValues()
	set, err := toJSONMap(rule)
	if err != nil {
		return nil, err
	}
	for key, value := range set {
		want[key] = value
	}
	want["priority"] = float64(priority)
	return want, nil
}

// protectionZeroValues returns every BranchProtection field, by its JSON name,
// with its zero value as JSON decodes it.
func protectionZeroValues() map[string]any {
	zero := map[string]any{}
	t := reflect.TypeOf(hyperv1.BranchProtection{})
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		switch field.Type.Kind() {
		case reflect.Bool:
			zero[name] = false
		case reflect.String:
			zero[name] = ""
		case reflect.Slice:
			zero[name] = []any{}
		default:
			zero[name] = float64(0)
		}
	}
	return zero
}

// protectionMatches reports whether Gitea's rule has every value of want.
// Gitea reports an empty list as null or [].
func protectionMatches(have, want map[string]any) bool {
	for key, value := range want {
		got := have[key]
		if got == nil {
			if _, isList := value.([]any); isList {
				got = []any{}
			}
		}
		if !reflect.DeepEqual(normalizeJSON(got), normalizeJSON(value)) {
			return false
		}
	}
	return true
}

// normalizeJSON makes values that came from Go and from decoded JSON compare
// equal.
func normalizeJSON(v any) any {
	data, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return v
	}
	return out
}

func ruleName(rule map[string]any) string {
	if name, ok := rule["rule_name"].(string); ok && name != "" {
		return name
	}
	name, _ := rule["branch_name"].(string)
	return name
}
