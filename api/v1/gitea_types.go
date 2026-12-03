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

// GiteaSpec defines the desired state of Gitea
type GiteaSpec struct {
	// Important: Run "make" to regenerate code after modifying this file

	// Ingress for external access
	Ingress IngressSpec `json:"ingress,omitempty"`

	// Object Storage for Gitea
	ObjectStorage *ObjectSpec `json:"objectStorage,omitempty"`

	// Create a loadbalancer for ssh access
	ExternalSSH bool `json:"externalSSH,omitempty"`

	// if different from Hostname
	SSHHostname string `json:"sshHostname,omitempty"`

	// Rootless runs Gitea without root or added capabilities, so on OpenShift
	// the pod runs under the default restricted-v2 SCC with no extra grants.
	// Requires a rootless Gitea image (for example gitea/gitea:1.27.3-rootless).
	// The UID comes from the platform; on plain Kubernetes the data volume must
	// be writable by the image's user (1000).
	// +kubebuilder:default:=false
	Rootless bool `json:"rootless,omitempty"`

	// enable prometheus integrations
	// +kubebuilder:default:=false
	Prometheus bool `json:"prometheus,omitempty"`

	// Additional Prometheus Labels
	PrometheusLabels map[string]string `json:"prometheusLabels,omitempty"`

	// Override the operator set image
	// +kubebuilder:default:="gitea/gitea:1.26.2"
	Image string `json:"image,omitempty"`

	// Use Valkey
	// +kubebuilder:default:=false
	Valkey bool `json:"valkey,omitempty"`

	// Use TLS
	// +kubebuilder:default:=false
	TLS bool `json:"tls,omitempty"`

	// TLS Cert-manager Issuer
	CertIssuer string `json:"certIssuer,omitempty"`

	// Cert-Manger Cluster Issuer Kind
	// +kubebuilder:default:="ClusterIssuer"
	// +kubebuilder:validation:Enum=ClusterIssuer;Issuer
	CertIssuerType string `json:"certIssuerType,omitempty"`

	// ClusterDomain is the cluster's DNS domain, used in the TLS certificate's
	// DNS names. It is detected when unset, and the detected value is not
	// written back here.
	// +optional
	ClusterDomain string `json:"clusterDomain,omitempty"`

	// Postgres Configuration
	Postgres PostgresSpec `json:"postgres,omitempty"`

	// External points the operator at a Gitea that something else installed
	// and runs, such as a Helm release. The operator then creates nothing for
	// the instance (no StatefulSet, database, Service or Ingress) and every
	// other field except ingress.host is ignored. It only checks that the API
	// answers, and Orgs, Repos and Users on the instance are managed through
	// that API. Auth resources need podSelector and workload as well.
	// ingress.host, if set, is the public host name, used for Org websites.
	// It cannot be added to or removed from an existing Gitea.
	// +optional
	External *ExternalSpec `json:"external,omitempty"`
}

// ExternalSpec is how the operator reaches a Gitea it does not run.
type ExternalSpec struct {
	// URL is the Gitea base URL as the operator reaches it, for example the
	// in-cluster Service: http://gitea-http.techzone-gitea.svc:3000. HTTPS
	// URLs must have a certificate the operator's system trust store accepts.
	// +kubebuilder:validation:Pattern=`^https?://[^/\s]+(/[^\s]*)?$`
	URL string `json:"url"`

	// AdminSecretRef is the Secret, in the Gitea resource's namespace, that
	// holds an API token of a Gitea site administrator.
	AdminSecretRef SecretKeyRef `json:"adminSecretRef"`

	// PodSelector selects the instance's Gitea pods, in the Gitea resource's
	// namespace. Auth resources run `gitea admin auth` in a ready one, in its
	// container named "gitea". Required for Auth resources on this instance.
	// +optional
	PodSelector map[string]string `json:"podSelector,omitempty"`

	// Workload is the Deployment or StatefulSet that runs those pods. Gitea
	// loads authentication sources only at startup, so after an Auth change
	// the operator restarts it by setting an annotation on its pod template,
	// as `kubectl rollout restart` does. Required for Auth resources on this
	// instance.
	// +optional
	Workload *WorkloadRef `json:"workload,omitempty"`
}

// WorkloadRef names a Deployment or StatefulSet in the referring resource's
// namespace.
type WorkloadRef struct {
	// Kind of the workload.
	// +kubebuilder:validation:Enum=Deployment;StatefulSet
	Kind string `json:"kind"`

	// Name of the workload.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// SecretKeyRef selects a key of a Secret in the referring resource's
// namespace.
type SecretKeyRef struct {
	// Name of the Secret.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Key in the Secret's data. Defaults to "token".
	// +kubebuilder:default:=token
	// +optional
	Key string `json:"key,omitempty"`
}

// IsExternal reports whether the operator only connects to this instance
// instead of running it.
func (g *Gitea) IsExternal() bool {
	return g.Spec.External != nil
}

type PostgresSpec struct {
	// Postgres Provider
	// +kubebuilder:default:="zalando"
	// +kubebuilder:validation:Enum=zalando;cnpg
	Provider string `json:"provider,omitempty"`
}

type ObjectSpec struct {
	// Object Storage Type
	// +kubebuilder:default:="minio"
	// +kubebuilder:validation:Enum=minio;gcs;s3
	Type string `json:"type,omitempty"`

	// Object Storage Endpoint
	Endpoint string `json:"endpoint,omitempty"`

	// Object Cloud Provider Region
	Region string `json:"region,omitempty"`
}

type IngressSpec struct {
	// External Hostname of the instance
	// +kubebuilder:example:=git.local
	Host string `json:"host,omitempty"`

	// Ingress Annotations
	Annotations map[string]string `json:"annotations,omitempty"`

	// IngressClassName of the Ingress. Defaults to "nginx", which serves TLS
	// from the Secret "<gitea>-ingress-tls". On OpenShift use
	// "openshift-default": the router turns the Ingress into a Route that
	// serves TLS with the router's default certificate.
	// +optional
	ClassName string `json:"className,omitempty"`
}

// GiteaStatus defines the observed state of Gitea
type GiteaStatus struct {
	// INSERT ADDITIONAL STATUS FIELD - define observed state of cluster
	// Important: Run "make" to regenerate code after modifying this file
	Conditions []metav1.Condition `json:"conditions,omitempty" patchStrategy:"merge" patchMergeKey:"type" protobuf:"bytes,1,rep,name=conditions"`
	Ready      bool               `json:"ready"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status

// Gitea is the Schema for the gitea API
// +kubebuilder:validation:XValidation:rule="has(self.spec.external) == has(oldSelf.spec.external)",message="spec.external cannot be added to or removed from an existing Gitea"
// +kubebuilder:printcolumn:name="Ready",type="boolean",JSONPath=`.status.ready`
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"
// +kubebuilder:printcolumn:name="Hostname",type="string",priority=1,JSONPath=".spec.hostname"
// +kubebuilder:printcolumn:name="Rootless",type="boolean",priority=1,JSONPath=".spec.rootless"
// +kubebuilder:printcolumn:name="Image",type="string",priority=1,JSONPath=".spec.image"
type Gitea struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   GiteaSpec   `json:"spec,omitempty"`
	Status GiteaStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// GiteaList contains a list of Gitea
type GiteaList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Gitea `json:"items"`
}
