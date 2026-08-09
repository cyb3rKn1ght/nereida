package awslogin

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// clusterIDHeader is the header the STS presigned URL carries the target
// cluster name in; EKS's authenticating webhook uses it to scope the token to
// one cluster so it can't be replayed against another.
const clusterIDHeader = "x-k8s-aws-id"

// tokenPrefix marks the bearer token as a v1 AWS IAM-authenticator token, the
// scheme EKS's authenticator webhook expects. Not a credential — it's a fixed
// format marker prepended to every such token.
//
//nolint:gosec // G101 false positive: this is a format marker, not a credential value
const tokenPrefix = "k8s-aws-v1."

// tokenLifetime is how long EKS accepts a generated token, matching
// aws-iam-authenticator/"aws eks get-token" convention (independent of the
// presigned URL's own X-Amz-Expires).
const tokenLifetime = 15 * time.Minute

// tokenSafetyMargin is refreshed off tokenLifetime so a token is never handed
// out right before EKS would start rejecting it.
const tokenSafetyMargin = 1 * time.Minute

// eksToken presigns an STS GetCallerIdentity request tagged with clusterName,
// encoded as EKS expects: "k8s-aws-v1." + unpadded base64url of the URL.
func eksToken(ctx context.Context, stsClient *sts.Client, clusterName string) (string, error) {
	presignClient := sts.NewPresignClient(stsClient)
	presigned, err := presignClient.PresignGetCallerIdentity(ctx, &sts.GetCallerIdentityInput{},
		func(po *sts.PresignOptions) {
			po.ClientOptions = append(po.ClientOptions, func(o *sts.Options) {
				o.APIOptions = append(o.APIOptions, smithyhttp.SetHeaderValue(clusterIDHeader, clusterName))
			})
		})
	if err != nil {
		return "", fmt.Errorf("presign EKS token request: %w", err)
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString([]byte(presigned.URL)), nil
}

// tokenSource caches one cluster's EKS bearer token, regenerating it once
// within tokenSafetyMargin of tokenLifetime. Safe for concurrent use.
type tokenSource struct {
	stsClient   *sts.Client
	clusterName string

	mu        sync.Mutex
	token     string
	generated time.Time
}

// newTokenSource builds a tokenSource for clusterName, signing with creds
// (typically an SSO role's cached temporary credentials) in region.
func newTokenSource(creds aws.CredentialsProvider, region, clusterName string) *tokenSource {
	return &tokenSource{
		stsClient: sts.New(sts.Options{
			Region:      region,
			Credentials: creds,
		}),
		clusterName: clusterName,
	}
}

// Token returns a currently-valid bearer token, generating a fresh one if the
// cached token is stale or this is the first call.
func (t *tokenSource) Token(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" && time.Since(t.generated) < tokenLifetime-tokenSafetyMargin {
		return t.token, nil
	}
	tok, err := eksToken(ctx, t.stsClient, t.clusterName)
	if err != nil {
		return "", err
	}
	t.token = tok
	t.generated = time.Now()
	return tok, nil
}

// bearerTokenTransport injects a fresh EKS bearer token into every request's
// Authorization header — no exec plugin or AWS CLI binary required.
type bearerTokenTransport struct {
	base   http.RoundTripper
	source *tokenSource
}

// RoundTrip implements http.RoundTripper.
func (b *bearerTokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tok, err := b.source.Token(req.Context())
	if err != nil {
		return nil, fmt.Errorf("generate EKS token: %w", err)
	}
	// Requests must not be mutated in place: base transports (and retries) may reuse req.
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+tok)
	return b.base.RoundTrip(cloned)
}
