/*
Copyright 2024.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// EDIT THIS FILE!  THIS IS SCAFFOLDING FOR YOU TO OWN!
// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// RepoSpec defines the desired state of Repo
type RepoSpec struct {
	// Name of the repository in Gitea. Defaults to metadata.name. Set it when
	// the Gitea name is not a valid Kubernetes name, or when repositories with
	// the same name exist in more than one org; by convention metadata.name is
	// then "<org>-<name>" in lowercase. Only its letter case can be changed after
	// creation (Gitea names are case-insensitive).
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_.-]+$`
	// +kubebuilder:validation:MaxLength=100
	// +optional
	Name string `json:"name,omitempty"`

	// Archived makes the repository read-only in Gitea while keeping its data.
	// Setting it back to false unarchives it. Deleting the Repo resource
	// instead deletes the repository and everything in it.
	// +optional
	Archived bool `json:"archived,omitempty"`

	// a brief explanation of the repo
	Description string `json:"description,omitempty"`
	// Whether the repository is private
	Private bool `json:"private,omitempty"`
	// Issue Label set to use
	IssueLabels string `json:"issue_labels,omitempty"`
	// Whether the repository should be auto-intialized?
	AutoInit bool `json:"auto_init,omitempty"`
	// Whether the repository is template
	Template bool `json:"template,omitempty"`
	// Gitignores to use
	Gitignores string `json:"gitignores,omitempty"`
	// License to use
	License string `json:"license,omitempty"`
	// Readme of the repository to create
	Readme string `json:"readme,omitempty"`
	// DefaultBranch of the repository. It is set on creation and kept in line
	// afterwards. On a repository with commits, Gitea rejects a branch that
	// does not exist.
	DefaultBranch string `json:"default_branch,omitempty"`
	// TrustModel of the repository
	TrustModel string `json:"trust_model,omitempty"`
	// Mirror settings
	Mirror *MirrorSpec `json:"push_mirror,omitempty"`

	User *UserRef `json:"user,omitempty"`
	Org  *OrgRef  `json:"org,omitempty"`

	// Teams of the owning org that have access to this repository, by Gitea
	// team name. Teams that include all repositories, and the Owners team,
	// have access anyway and are ignored here. When set (even to []), teams
	// not listed lose access; when unset, team access is left alone.
	// +optional
	Teams *[]string `json:"teams,omitempty"`

	// BranchProtections are the repository's branch protection rules, in
	// priority order (the first matches first). When set (even to []), rules
	// not listed are deleted; when unset, rules are left alone. A field left
	// out has Gitea's default (off, empty or zero).
	// +optional
	BranchProtections *[]BranchProtection `json:"branch_protections,omitempty"`

	// Settings are repository settings (Settings > Repository and Advanced
	// Settings in the web UI). Each field is applied only when set; unset
	// fields are left as they are in Gitea.
	// +optional
	Settings *RepoSettings `json:"settings,omitempty"`
}

// BranchProtection is a Gitea branch protection rule. Field names are those of
// Gitea's API.
type BranchProtection struct {
	// RuleName is the branch name or glob pattern the rule protects.
	// +kubebuilder:validation:MinLength=1
	RuleName string `json:"rule_name"`

	EnablePush              bool     `json:"enable_push,omitempty"`
	EnablePushWhitelist     bool     `json:"enable_push_whitelist,omitempty"`
	PushWhitelistUsernames  []string `json:"push_whitelist_usernames,omitempty"`
	PushWhitelistTeams      []string `json:"push_whitelist_teams,omitempty"`
	PushWhitelistDeployKeys bool     `json:"push_whitelist_deploy_keys,omitempty"`

	EnableForcePush              bool     `json:"enable_force_push,omitempty"`
	EnableForcePushAllowlist     bool     `json:"enable_force_push_allowlist,omitempty"`
	ForcePushAllowlistUsernames  []string `json:"force_push_allowlist_usernames,omitempty"`
	ForcePushAllowlistTeams      []string `json:"force_push_allowlist_teams,omitempty"`
	ForcePushAllowlistDeployKeys bool     `json:"force_push_allowlist_deploy_keys,omitempty"`

	EnableMergeWhitelist    bool     `json:"enable_merge_whitelist,omitempty"`
	MergeWhitelistUsernames []string `json:"merge_whitelist_usernames,omitempty"`
	MergeWhitelistTeams     []string `json:"merge_whitelist_teams,omitempty"`

	EnableBypassAllowlist    bool     `json:"enable_bypass_allowlist,omitempty"`
	BypassAllowlistUsernames []string `json:"bypass_allowlist_usernames,omitempty"`
	BypassAllowlistTeams     []string `json:"bypass_allowlist_teams,omitempty"`

	EnableStatusCheck   bool     `json:"enable_status_check,omitempty"`
	StatusCheckContexts []string `json:"status_check_contexts,omitempty"`

	// +kubebuilder:validation:Minimum=0
	RequiredApprovals          int64    `json:"required_approvals,omitempty"`
	EnableApprovalsWhitelist   bool     `json:"enable_approvals_whitelist,omitempty"`
	ApprovalsWhitelistUsername []string `json:"approvals_whitelist_username,omitempty"`
	ApprovalsWhitelistTeams    []string `json:"approvals_whitelist_teams,omitempty"`

	BlockOnRejectedReviews        bool `json:"block_on_rejected_reviews,omitempty"`
	BlockOnOfficialReviewRequests bool `json:"block_on_official_review_requests,omitempty"`
	BlockOnOutdatedBranch         bool `json:"block_on_outdated_branch,omitempty"`
	DismissStaleApprovals         bool `json:"dismiss_stale_approvals,omitempty"`
	IgnoreStaleApprovals          bool `json:"ignore_stale_approvals,omitempty"`
	RequireSignedCommits          bool `json:"require_signed_commits,omitempty"`
	BlockAdminMergeOverride       bool `json:"block_admin_merge_override,omitempty"`

	ProtectedFilePatterns   string `json:"protected_file_patterns,omitempty"`
	UnprotectedFilePatterns string `json:"unprotected_file_patterns,omitempty"`
}

// RepoSettings are repository settings Gitea's API can both read and change.
// Field names are those of Gitea's API.
type RepoSettings struct {
	HasCode         *bool `json:"has_code,omitempty"`
	HasIssues       *bool `json:"has_issues,omitempty"`
	HasWiki         *bool `json:"has_wiki,omitempty"`
	HasPullRequests *bool `json:"has_pull_requests,omitempty"`
	HasProjects     *bool `json:"has_projects,omitempty"`
	HasReleases     *bool `json:"has_releases,omitempty"`
	HasPackages     *bool `json:"has_packages,omitempty"`
	HasActions      *bool `json:"has_actions,omitempty"`

	// +kubebuilder:validation:Enum=all;repo;owner
	ProjectsMode *string `json:"projects_mode,omitempty"`

	AllowMergeCommits         *bool `json:"allow_merge_commits,omitempty"`
	AllowRebase               *bool `json:"allow_rebase,omitempty"`
	AllowRebaseExplicit       *bool `json:"allow_rebase_explicit,omitempty"`
	AllowSquashMerge          *bool `json:"allow_squash_merge,omitempty"`
	AllowFastForwardOnlyMerge *bool `json:"allow_fast_forward_only_merge,omitempty"`
	AllowManualMerge          *bool `json:"allow_manual_merge,omitempty"`
	AutodetectManualMerge     *bool `json:"autodetect_manual_merge,omitempty"`
	AllowRebaseUpdate         *bool `json:"allow_rebase_update,omitempty"`
	AllowMergeUpdate          *bool `json:"allow_merge_update,omitempty"`

	// +kubebuilder:validation:Enum=merge;rebase;rebase-merge;squash;fast-forward-only;manually-merged
	DefaultMergeStyle *string `json:"default_merge_style,omitempty"`
	// +kubebuilder:validation:Enum=merge;rebase
	DefaultUpdateStyle *string `json:"default_update_style,omitempty"`

	DefaultDeleteBranchAfterMerge *bool `json:"default_delete_branch_after_merge,omitempty"`
	DefaultAllowMaintainerEdit    *bool `json:"default_allow_maintainer_edit,omitempty"`
	IgnoreWhitespaceConflicts     *bool `json:"ignore_whitespace_conflicts,omitempty"`
}

type MirrorSpec struct {
	// Whether to mirror the repository
	Enable bool `json:"enable,omitempty"`
	// Interval for mirroring the repository
	Interval string `json:"interval,omitempty"`
	// Remote URL for the mirror
	RemoteURL string `json:"remote_url,omitempty"`
	// SyncOnCommit indicates whether to sync on every commit
	SyncOnCommit bool `json:"sync_on_commit,omitempty"`
	// UserName for authentication
	UserName string `json:"user_name,omitempty"`
	// Password for authentication
	Password string `json:"password,omitempty"`
}

// RepoStatus defines the observed state of Repo
type RepoStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	Provisioned bool `json:"provisioned"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// Repo is the Schema for the repoes API
// +kubebuilder:validation:XValidation:rule="(has(self.spec) && has(self.spec.name) ? self.spec.name : self.metadata.name).lowerAscii() == (has(oldSelf.spec) && has(oldSelf.spec.name) ? oldSelf.spec.name : oldSelf.metadata.name).lowerAscii()",message="the Gitea repository name (spec.name, or metadata.name when unset) cannot be changed, except for its letter case"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.spec) || !has(oldSelf.spec.org) || (has(self.spec) && has(self.spec.org) && self.spec.org.name == oldSelf.spec.org.name)",message="spec.org.name cannot be changed"
// +kubebuilder:printcolumn:name="Org",type="string",JSONPath=`.spec.org.name`
// +kubebuilder:printcolumn:name="Gitea Name",type="string",JSONPath=`.spec.name`
// +kubebuilder:printcolumn:name="Archived",type="boolean",JSONPath=`.spec.archived`
// +kubebuilder:printcolumn:name="Ready",type="boolean",JSONPath=`.status.provisioned`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
type Repo struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RepoSpec   `json:"spec,omitempty"`
	Status RepoStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// RepoList contains a list of Repo
type RepoList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Repo `json:"items"`
}

// GiteaName returns the repository's name in Gitea: spec.name, or
// metadata.name when that is unset.
func (r *Repo) GiteaName() string {
	if r.Spec.Name != "" {
		return r.Spec.Name
	}
	return r.Name
}
