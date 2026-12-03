package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"code.gitea.io/sdk/gitea"
	"k8s.io/apimachinery/pkg/types"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	certv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	cmetav1 "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	hyperv1 "hyperspike.io/gitea-operator/api/v1"
	corev1 "k8s.io/api/core/v1"
)

type Client struct {
	*gitea.Client
	Instance *hyperv1.Gitea
	// URL is the base URL the client talks to.
	URL        string
	httpClient *http.Client
	CA         []byte
	token      string
}

func BuildFromOrg(ctx context.Context, r rclient.Client, instance *hyperv1.OrgRef, ns string) (*Client, *hyperv1.Gitea, error) {
	logger := log.FromContext(ctx)
	orgName := instance.Name
	orgNamespace := instance.Namespace
	if orgNamespace == "" {
		orgNamespace = ns
	}
	org := &hyperv1.Org{}
	if err := r.Get(ctx, types.NamespacedName{Name: orgName, Namespace: orgNamespace}, org); err != nil {
		logger.Error(err, "failed to get gitea org "+orgName)
		return nil, nil, err
	}
	if org.Spec.Instance.Namespace == "" {
		org.Spec.Instance.Namespace = org.Namespace
	}
	return Build(ctx, r, &org.Spec.Instance, "")
}

// Build returns an API client for the Gitea instance that instance refers to,
// and the instance itself. It returns nil, nil, nil while the instance is not
// ready yet, so callers can requeue.
func Build(ctx context.Context, r rclient.Client, instance *hyperv1.InstanceType, ns string) (*Client, *hyperv1.Gitea, error) {
	logger := log.FromContext(ctx)

	name := instance.Name
	namespace := instance.Namespace
	if namespace == "" {
		namespace = ns
	}
	git := &hyperv1.Gitea{}
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, git); err != nil {
		logger.Error(err, "failed to get gitea instance "+name+" in namespace "+namespace)
		return nil, nil, err
	}
	if !git.Status.Ready {
		return nil, nil, nil
	}
	c, err := Connect(ctx, r, git)
	if err != nil {
		return nil, nil, err
	}
	return c, git, nil
}

// Connect returns an API client for git and checks that its API answers. It
// does not look at git's status, so the Gitea controller can use it to decide
// whether an external instance is ready.
func Connect(ctx context.Context, r rclient.Client, git *hyperv1.Gitea) (*Client, error) {
	logger := log.FromContext(ctx)

	ep, err := resolveEndpoint(ctx, r, git)
	if err != nil {
		return nil, err
	}
	g, err := gitea.NewClient(ep.url, gitea.SetContext(ctx), gitea.SetToken(ep.token), gitea.SetHTTPClient(ep.httpClient))
	if err != nil {
		logger.Error(err, "failed to create client for "+ep.url)
		return nil, err
	}
	if _, _, err := g.ServerVersion(); err != nil {
		logger.Error(err, "failed to get server version "+ep.url)
		return nil, err
	}
	return &Client{Client: g, Instance: git, URL: ep.url, httpClient: ep.httpClient, CA: ep.ca, token: ep.token}, nil
}

// endpoint is where and how the operator reaches a Gitea API.
type endpoint struct {
	url        string
	token      string
	ca         []byte
	httpClient *http.Client
}

func resolveEndpoint(ctx context.Context, r rclient.Client, git *hyperv1.Gitea) (endpoint, error) {
	if git.IsExternal() {
		return externalEndpoint(ctx, r, git)
	}
	return managedEndpoint(ctx, r, git)
}

// externalEndpoint reads the URL and admin token of an instance the operator
// does not run from spec.external.
func externalEndpoint(ctx context.Context, r rclient.Client, git *hyperv1.Gitea) (endpoint, error) {
	ref := git.Spec.External.AdminSecretRef
	key := ref.Key
	if key == "" {
		key = "token"
	}
	secret := &corev1.Secret{}
	if err := r.Get(ctx, types.NamespacedName{Name: ref.Name, Namespace: git.Namespace}, secret); err != nil {
		return endpoint{}, fmt.Errorf("getting admin token secret %s/%s: %w", git.Namespace, ref.Name, err)
	}
	token := string(secret.Data[key])
	if token == "" {
		return endpoint{}, fmt.Errorf("admin token secret %s/%s has no value for key %q", git.Namespace, ref.Name, key)
	}
	return endpoint{
		url:        strings.TrimSuffix(git.Spec.External.URL, "/"),
		token:      token,
		httpClient: httpClient(ctx, nil),
	}, nil
}

// managedEndpoint returns the in-cluster Service URL and the admin token the
// operator created for an instance it runs.
func managedEndpoint(ctx context.Context, r rclient.Client, git *hyperv1.Gitea) (endpoint, error) {
	logger := log.FromContext(ctx)

	ep := endpoint{url: "http://" + git.Name + "." + git.Namespace + ".svc"}
	if git.Spec.TLS {
		ep.url = "https://" + git.Name + "." + git.Namespace + ".svc"
		ca, err := getCACertificate(ctx, r, git)
		if err != nil {
			logger.Error(err, "failed to get ca certificate")
			return endpoint{}, err
		}
		ep.ca = ca
	}
	ep.httpClient = httpClient(ctx, ep.ca)

	secret := &corev1.Secret{}
	if err := r.Get(ctx, types.NamespacedName{Name: git.Name + "-admin", Namespace: git.Namespace}, secret); err != nil {
		logger.Error(err, "failed getting admin secret "+git.Name+"-admin ")
		return endpoint{}, err
	}
	ep.token = string(secret.Data["token"])
	return ep, nil
}

func httpClient(ctx context.Context, CA []byte) *http.Client {
	logger := log.FromContext(ctx)
	httpClient := http.Client{
		Timeout: time.Second * 10,
	}
	if CA != nil {
		certpool, _ := x509.SystemCertPool()
		if certpool == nil {
			logger.Info("system cert pool is nil, creating new")
			certpool = x509.NewCertPool()
		}
		certpool.AppendCertsFromPEM(CA)
		httpClient.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:    certpool,
				MinVersion: tls.VersionTLS12,
			},
		}
	}
	return &httpClient
}

func getCACertificate(ctx context.Context, r rclient.Client, gitea *hyperv1.Gitea) ([]byte, error) {
	logger := log.FromContext(ctx)

	cert := &certv1.Certificate{}
	if err := r.Get(ctx, types.NamespacedName{Namespace: gitea.Namespace, Name: gitea.Name}, cert); err != nil {
		logger.Error(err, "failed to get ca certificate")
		return []byte{}, err
	}
	if cert.Status.Conditions == nil {
		return []byte{}, nil
	}
	good := false
	for _, cond := range cert.Status.Conditions {
		if cond.Type == certv1.CertificateConditionReady {
			if cond.Status == cmetav1.ConditionTrue {
				good = true
				break
			}
		}
	}
	if !good {
		return []byte{}, nil
	}
	tls := &corev1.Secret{}
	err := r.Get(ctx, types.NamespacedName{Namespace: gitea.Namespace, Name: cert.Spec.SecretName}, tls)
	if err != nil {
		logger.Error(err, "failed to get tls secret")
		return []byte{}, err
	}
	return tls.Data["ca.crt"], nil
}

func (c *Client) Get(url string) (resp *http.Response, err error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "gitea-operator/0.1.0")
	req.Header.Set("Authorization", c.token)

	return c.httpClient.Do(req)

}
func (c *Client) GetJSON(url string) (resp *http.Response, err error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "gitea-operator/0.1.0")
	req.Header.Set("Authorization", "token "+c.token)
	req.Header.Set("Accept", "application/json")

	return c.httpClient.Do(req)

}

func (c *Client) Post(url, contentType string, body io.Reader) (resp *http.Response, err error) {
	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return nil, err

	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "gitea-operator/0.1.0")
	req.Header.Set("Authorization", "token "+c.token)

	return c.httpClient.Do(req)

}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", "gitea-operator/0.1.0")
	req.Header.Set("Authorization", "token "+c.token)
	return c.httpClient.Do(req) // #nosec G704

}
