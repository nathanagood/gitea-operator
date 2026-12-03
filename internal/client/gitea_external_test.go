package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	hyperv1 "hyperspike.io/gitea-operator/api/v1"
)

// fakeGiteaAPI answers /api/v1/version for requests carrying wantToken and
// returns 401 otherwise.
func fakeGiteaAPI(t *testing.T, wantToken string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") != "token "+wantToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"1.27.3"}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func externalGitea(url, secretName, key string) *hyperv1.Gitea {
	return &hyperv1.Gitea{
		ObjectMeta: metav1.ObjectMeta{Name: "git-techzone", Namespace: "techzone-gitea"},
		Spec: hyperv1.GiteaSpec{External: &hyperv1.ExternalSpec{
			URL:            url,
			AdminSecretRef: hyperv1.SecretKeyRef{Name: secretName, Key: key},
		}},
	}
}

func tokenSecret(name string, data map[string]string) *corev1.Secret {
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "techzone-gitea"}, Data: map[string][]byte{}}
	for k, v := range data {
		secret.Data[k] = []byte(v)
	}
	return secret
}

func newFakeKube(t *testing.T, objects ...runtime.Object) *fake.ClientBuilder {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := hyperv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(objects...)
}

func TestConnectExternalUsesURLAndTokenFromSecret(t *testing.T) {
	server := fakeGiteaAPI(t, "s3cret")
	kube := newFakeKube(t, tokenSecret("gitea-operator-token", map[string]string{"token": "s3cret"})).Build()

	c, err := Connect(context.Background(), kube, externalGitea(server.URL+"/", "gitea-operator-token", ""))
	if err != nil {
		t.Fatal(err)
	}
	if c.URL != server.URL {
		t.Fatalf("URL = %q, want %q (trailing slash trimmed)", c.URL, server.URL)
	}
}

func TestConnectExternalUsesConfiguredKey(t *testing.T) {
	server := fakeGiteaAPI(t, "s3cret")
	kube := newFakeKube(t, tokenSecret("creds", map[string]string{"token": "wrong", "admin-token": "s3cret"})).Build()

	if _, err := Connect(context.Background(), kube, externalGitea(server.URL, "creds", "admin-token")); err != nil {
		t.Fatal(err)
	}
}

func TestConnectExternalFailsWithWrongToken(t *testing.T) {
	server := fakeGiteaAPI(t, "s3cret")
	kube := newFakeKube(t, tokenSecret("creds", map[string]string{"token": "wrong"})).Build()

	if _, err := Connect(context.Background(), kube, externalGitea(server.URL, "creds", "")); err == nil {
		t.Fatal("expected an error for a token Gitea rejects")
	}
}

func TestConnectExternalReportsMissingSecretAndKey(t *testing.T) {
	kube := newFakeKube(t, tokenSecret("creds", map[string]string{"other": "x"})).Build()

	for _, tc := range []struct{ secret, want string }{
		{"absent", "getting admin token secret techzone-gitea/absent"},
		{"creds", `has no value for key "token"`},
	} {
		_, err := Connect(context.Background(), kube, externalGitea("http://unused.invalid", tc.secret, ""))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("secret %s: err = %v, want it to contain %q", tc.secret, err, tc.want)
		}
	}
}
