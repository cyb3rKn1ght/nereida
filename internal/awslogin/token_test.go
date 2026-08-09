package awslogin

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// staticSTSClient builds an sts.Client good enough to presign requests
// offline — no network call happens, so no fixture server is needed.
func staticSTSClient() *sts.Client {
	return sts.New(sts.Options{
		Region:      "us-west-2",
		Credentials: credentials.NewStaticCredentialsProvider("AKIAEXAMPLE", "secretsecretsecretsecretsecret", "sessiontoken"),
	})
}

func TestEKSTokenFormat(t *testing.T) {
	tok, err := eksToken(context.Background(), staticSTSClient(), "my-cluster")
	if err != nil {
		t.Fatalf("eksToken: %v", err)
	}
	if !strings.HasPrefix(tok, tokenPrefix) {
		t.Fatalf("token %q missing prefix %q", tok, tokenPrefix)
	}
	rawURL, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(tok, tokenPrefix))
	if err != nil {
		t.Fatalf("token payload isn't valid unpadded base64url: %v", err)
	}
	u, err := url.Parse(string(rawURL))
	if err != nil {
		t.Fatalf("token payload isn't a URL: %v", err)
	}
	if got := u.Query().Get("Action"); got != "GetCallerIdentity" {
		t.Fatalf("Action = %q, want GetCallerIdentity", got)
	}
	if got := u.Query().Get("X-Amz-Signature"); got == "" {
		t.Fatal("presigned URL is missing X-Amz-Signature")
	}
}

func TestEKSTokenScopesToCluster(t *testing.T) {
	tokA, err := eksToken(context.Background(), staticSTSClient(), "cluster-a")
	if err != nil {
		t.Fatalf("eksToken: %v", err)
	}
	tokB, err := eksToken(context.Background(), staticSTSClient(), "cluster-b")
	if err != nil {
		t.Fatalf("eksToken: %v", err)
	}
	if tokA == tokB {
		t.Fatal("tokens for two different clusters must differ (the signed x-k8s-aws-id header scopes each)")
	}
}

func TestTokenSourceCachesUntilStale(t *testing.T) {
	ts := newTokenSource(credentials.NewStaticCredentialsProvider("AKIAEXAMPLE", "secretsecretsecretsecretsecret", ""), "us-west-2", "my-cluster")

	tok1, err := ts.Token(context.Background())
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	firstGenerated := ts.generated

	tok2, err := ts.Token(context.Background())
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if tok1 != tok2 {
		t.Fatalf("Token changed on a second call within the cache window: %q vs %q", tok1, tok2)
	}
	if !ts.generated.Equal(firstGenerated) {
		t.Fatal("Token regenerated even though the cache should still be fresh")
	}

	// Force staleness and confirm the source actually regenerates.
	ts.generated = time.Now().Add(-tokenLifetime)
	if _, err := ts.Token(context.Background()); err != nil {
		t.Fatalf("Token after staleness: %v", err)
	}
	if !ts.generated.After(firstGenerated) {
		t.Fatal("Token did not refresh its generation timestamp once stale")
	}
}

func TestBearerTokenTransportSetsAuthorizationHeader(t *testing.T) {
	var gotAuth string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer backend.Close()

	ts := newTokenSource(credentials.NewStaticCredentialsProvider("AKIAEXAMPLE", "secretsecretsecretsecretsecret", ""), "us-west-2", "my-cluster")
	transport := &bearerTokenTransport{base: http.DefaultTransport, source: ts}
	client := &http.Client{Transport: transport}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, backend.URL, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if !strings.HasPrefix(gotAuth, "Bearer "+tokenPrefix) {
		t.Fatalf("Authorization header = %q, want a Bearer k8s-aws-v1 token", gotAuth)
	}
}

func TestBearerTokenTransportDoesNotMutateOriginalRequest(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer backend.Close()

	ts := newTokenSource(credentials.NewStaticCredentialsProvider("AKIAEXAMPLE", "secretsecretsecretsecretsecret", ""), "us-west-2", "my-cluster")
	transport := &bearerTokenTransport{base: http.DefaultTransport, source: ts}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, backend.URL, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if req.Header.Get("Authorization") != "" {
		t.Fatal("RoundTrip mutated the caller's original request instead of a clone")
	}
}

var _ aws.CredentialsProvider = credentials.NewStaticCredentialsProvider("", "", "")
