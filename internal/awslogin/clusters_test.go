package awslogin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestArnAccountID(t *testing.T) {
	cases := map[string]string{
		"arn:aws:eks:us-east-1:111111111111:cluster/prod":         "111111111111",
		"arn:aws-us-gov:eks:us-gov-west-1:222222222222:cluster/x": "222222222222",
		"not-an-arn":  "",
		"arn:aws:eks": "",
		"":            "",
	}
	for arn, want := range cases {
		if got := arnAccountID(arn); got != want {
			t.Errorf("arnAccountID(%q) = %q, want %q", arn, got, want)
		}
	}
}

// writeJSON writes v as the response body with the given status.
func writeJSON(t *testing.T, w http.ResponseWriter, status int, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}

// writeAWSError writes a smithy restjson1 error response of the given exception type.
func writeAWSError(t *testing.T, w http.ResponseWriter, status int, errType, message string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Amzn-Errortype", errType)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{"message": message}); err != nil {
		t.Fatalf("encode error response: %v", err)
	}
}

// staticCreds is a fixed aws.CredentialsProvider for exercising the
// credentials-source-agnostic discovery/connect helpers without needing a
// real login of any kind.
func staticCreds() aws.CredentialsProvider {
	return aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "ASIAEXAMPLE", SecretAccessKey: "secret", SessionToken: "session", CanExpire: false}, nil
	})
}

// eksClusterFixture is one cluster's canned DescribeCluster response.
type eksClusterFixture struct {
	name, arn, endpoint, status, caData string
}

// eksServer builds a fake EKS regional endpoint over clusterNames (for
// ListClusters) and the given per-cluster DescribeCluster fixtures.
func eksServer(t *testing.T, clusterNames []string, clusters map[string]eksClusterFixture) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/clusters":
			writeJSON(t, w, 200, map[string]any{"clusters": clusterNames})
		case strings.HasPrefix(r.URL.Path, "/clusters/"):
			name := path.Base(r.URL.Path)
			c, ok := clusters[name]
			if !ok {
				writeAWSError(t, w, 404, "ResourceNotFoundException", "no such cluster")
				return
			}
			writeJSON(t, w, 200, map[string]any{"cluster": map[string]any{
				"name":     c.name,
				"arn":      c.arn,
				"endpoint": c.endpoint,
				"status":   c.status,
				"certificateAuthority": map[string]any{
					"data": c.caData,
				},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestDiscoverClustersAcrossRegions(t *testing.T) {
	east := eksServer(t, []string{"east-cluster"}, map[string]eksClusterFixture{
		"east-cluster": {name: "east-cluster", arn: "arn:aws:eks:us-east-1:111111111111:cluster/east-cluster", endpoint: "https://east.example.com", status: "ACTIVE", caData: base64.StdEncoding.EncodeToString([]byte("east-ca"))},
	})
	defer east.Close()
	west := eksServer(t, []string{"west-cluster"}, map[string]eksClusterFixture{
		"west-cluster": {name: "west-cluster", arn: "arn:aws:eks:us-west-2:111111111111:cluster/west-cluster", endpoint: "https://west.example.com", status: "ACTIVE", caData: base64.StdEncoding.EncodeToString([]byte("west-ca"))},
	})
	defer west.Close()

	prev := newTestEKSEndpoint
	newTestEKSEndpoint = map[string]string{"us-east-1": east.URL, "us-west-2": west.URL}
	t.Cleanup(func() { newTestEKSEndpoint = prev })

	clusters, errs := discoverClustersWithCreds(context.Background(), staticCreds(), []string{"us-east-1", "us-west-2"})
	if len(errs) != 0 {
		t.Fatalf("unexpected region errors: %+v", errs)
	}
	if len(clusters) != 2 {
		t.Fatalf("got %d clusters, want 2: %+v", len(clusters), clusters)
	}
	if clusters[0].Region != "us-east-1" || clusters[0].Name != "east-cluster" {
		t.Fatalf("unexpected first cluster: %+v", clusters[0])
	}
	if clusters[1].Region != "us-west-2" || clusters[1].Name != "west-cluster" {
		t.Fatalf("unexpected second cluster: %+v", clusters[1])
	}
}

func TestDiscoverClustersReportsPerRegionError(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeAWSError(t, w, 500, "InternalServerErrorException", "boom")
	}))
	defer broken.Close()
	good := eksServer(t, []string{"good-cluster"}, map[string]eksClusterFixture{
		"good-cluster": {name: "good-cluster", arn: "arn:aws:eks:us-east-1:111111111111:cluster/good-cluster", endpoint: "https://good.example.com", status: "ACTIVE", caData: base64.StdEncoding.EncodeToString([]byte("ca"))},
	})
	defer good.Close()

	prev := newTestEKSEndpoint
	newTestEKSEndpoint = map[string]string{"us-east-1": good.URL, "eu-west-1": broken.URL}
	t.Cleanup(func() { newTestEKSEndpoint = prev })

	clusters, errs := discoverClustersWithCreds(context.Background(), staticCreds(), []string{"us-east-1", "eu-west-1"})
	if len(clusters) != 1 || clusters[0].Name != "good-cluster" {
		t.Fatalf("unexpected clusters: %+v", clusters)
	}
	if len(errs) != 1 || errs[0].Region != "eu-west-1" {
		t.Fatalf("unexpected region errors: %+v", errs)
	}
}

func TestBuildRestConfigConnectsToDiscoveredCluster(t *testing.T) {
	var gotAuth string
	k8sAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"kind": "APIVersions", "versions": []string{"v1"}})
	}))
	defer k8sAPI.Close()

	eks := eksServer(t, nil, map[string]eksClusterFixture{
		"my-cluster": {name: "my-cluster", arn: "arn:aws:eks:us-east-1:111111111111:cluster/my-cluster", endpoint: k8sAPI.URL, status: "ACTIVE", caData: base64.StdEncoding.EncodeToString([]byte("ca"))},
	})
	defer eks.Close()

	prev := newTestEKSEndpoint
	newTestEKSEndpoint = map[string]string{"us-east-1": eks.URL}
	t.Cleanup(func() { newTestEKSEndpoint = prev })

	cfg, err := buildRestConfigWithCreds(context.Background(), staticCreds(), "us-east-1", "my-cluster")
	if err != nil {
		t.Fatalf("buildRestConfigWithCreds: %v", err)
	}
	if cfg.Host != k8sAPI.URL {
		t.Fatalf("Host = %q, want %q", cfg.Host, k8sAPI.URL)
	}

	transport := cfg.WrapTransport(http.DefaultTransport)
	client := &http.Client{Transport: transport}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, k8sAPI.URL+"/api", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if !strings.HasPrefix(gotAuth, "Bearer "+tokenPrefix) {
		t.Fatalf("Authorization = %q, want a Bearer k8s-aws-v1 token", gotAuth)
	}
}

func TestBuildRestConfigRejectsInactiveCluster(t *testing.T) {
	eks := eksServer(t, nil, map[string]eksClusterFixture{
		"creating-cluster": {name: "creating-cluster", status: "CREATING", caData: base64.StdEncoding.EncodeToString([]byte("ca")), endpoint: "https://example.com"},
	})
	defer eks.Close()

	prev := newTestEKSEndpoint
	newTestEKSEndpoint = map[string]string{"us-east-1": eks.URL}
	t.Cleanup(func() { newTestEKSEndpoint = prev })

	if _, err := buildRestConfigWithCreds(context.Background(), staticCreds(), "us-east-1", "creating-cluster"); err == nil {
		t.Fatal("expected an error connecting to a non-active cluster")
	}
}
