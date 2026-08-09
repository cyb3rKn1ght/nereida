package awslogin

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eks"
	ekstypes "github.com/aws/aws-sdk-go-v2/service/eks/types"
	"k8s.io/client-go/rest"
)

// maxDiscoverConcurrency bounds how many regions are searched for clusters at once.
const maxDiscoverConcurrency = 8

// ClusterInfo is one EKS cluster discovered via an assumed role, ready to connect to.
type ClusterInfo struct {
	AccountID string `json:"accountId"`
	Region    string `json:"region"`
	Name      string `json:"name"`
	Arn       string `json:"arn"`
	Status    string `json:"status"`
}

// RegionError reports that discovering clusters in one region failed.
type RegionError struct {
	Region string `json:"region"`
	Error  string `json:"error"`
}

// newTestEKSEndpoint lets tests redirect a region's EKS client at a fixture
// server instead of the real regional endpoint. Nil in production.
var newTestEKSEndpoint map[string]string

// newEKSClient builds an EKS client for region, signing with creds — a
// Keycloak-assumed role's cached credentials, or anything else that
// implements aws.CredentialsProvider.
func newEKSClient(creds aws.CredentialsProvider, region string) *eks.Client {
	return eks.New(eks.Options{
		Region:       region,
		Credentials:  creds,
		BaseEndpoint: testEndpointOverride(region),
	})
}

func testEndpointOverride(region string) *string {
	if url, ok := newTestEKSEndpoint[region]; ok {
		return aws.String(url)
	}
	return nil
}

// arnAccountID extracts the account id from an ARN
// ("arn:partition:service:region:account-id:resource"), or "" if it doesn't parse.
func arnAccountID(arn string) string {
	parts := strings.SplitN(arn, ":", 6)
	if len(parts) < 5 {
		return ""
	}
	return parts[4]
}

// discoverClustersWithCreds fans per-region discovery work out concurrently
// for any credentials source. A failure in one region doesn't stop the
// others; it's reported alongside whatever was found.
func discoverClustersWithCreds(ctx context.Context, creds aws.CredentialsProvider, regions []string) ([]ClusterInfo, []RegionError) {
	type result struct {
		clusters []ClusterInfo
		err      *RegionError
	}
	results := make([]result, len(regions))
	sem := make(chan struct{}, maxDiscoverConcurrency)
	var wg sync.WaitGroup
	for i, region := range regions {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, region string) {
			defer wg.Done()
			defer func() { <-sem }()
			clusters, err := discoverRegionWithCreds(ctx, creds, region)
			if err != nil {
				results[i].err = &RegionError{Region: region, Error: err.Error()}
				return
			}
			results[i].clusters = clusters
		}(i, region)
	}
	wg.Wait()

	var clusters []ClusterInfo
	var errs []RegionError
	for _, r := range results {
		clusters = append(clusters, r.clusters...)
		if r.err != nil {
			errs = append(errs, *r.err)
		}
	}
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].Region != clusters[j].Region {
			return clusters[i].Region < clusters[j].Region
		}
		return clusters[i].Name < clusters[j].Name
	})
	return clusters, errs
}

// discoverRegionWithCreds lists then describes every cluster in one region.
func discoverRegionWithCreds(ctx context.Context, creds aws.CredentialsProvider, region string) ([]ClusterInfo, error) {
	client := newEKSClient(creds, region)

	var names []string
	var nextToken *string
	for {
		resp, err := client.ListClusters(ctx, &eks.ListClustersInput{NextToken: nextToken})
		if err != nil {
			return nil, fmt.Errorf("list clusters: %w", err)
		}
		names = append(names, resp.Clusters...)
		if resp.NextToken == nil {
			break
		}
		nextToken = resp.NextToken
	}

	clusters := make([]ClusterInfo, 0, len(names))
	for _, name := range names {
		desc, err := client.DescribeCluster(ctx, &eks.DescribeClusterInput{Name: aws.String(name)})
		if err != nil {
			return clusters, fmt.Errorf("describe cluster %s: %w", name, err)
		}
		c := desc.Cluster
		arn := aws.ToString(c.Arn)
		clusters = append(clusters, ClusterInfo{
			AccountID: arnAccountID(arn),
			Region:    region,
			Name:      aws.ToString(c.Name),
			Arn:       arn,
			Status:    string(c.Status),
		})
	}
	return clusters, nil
}

// buildRestConfigWithCreds turns a discovered cluster into a rest.Config for
// any credentials source — no kubeconfig entry, no exec plugin. Its
// transport generates and refreshes the EKS bearer token in-process for as
// long as the underlying credentials stay valid.
func buildRestConfigWithCreds(ctx context.Context, creds aws.CredentialsProvider, region, clusterName string) (*rest.Config, error) {
	client := newEKSClient(creds, region)

	desc, err := client.DescribeCluster(ctx, &eks.DescribeClusterInput{Name: aws.String(clusterName)})
	if err != nil {
		return nil, fmt.Errorf("describe cluster %s: %w", clusterName, err)
	}
	c := desc.Cluster
	if c.Status != ekstypes.ClusterStatusActive {
		return nil, fmt.Errorf("cluster %s is %s, not active", clusterName, c.Status)
	}
	if c.CertificateAuthority == nil || c.CertificateAuthority.Data == nil {
		return nil, fmt.Errorf("cluster %s has no certificate authority data", clusterName)
	}
	caData, err := base64.StdEncoding.DecodeString(aws.ToString(c.CertificateAuthority.Data))
	if err != nil {
		return nil, fmt.Errorf("decode cluster %s certificate authority: %w", clusterName, err)
	}

	ts := newTokenSource(creds, region, clusterName)
	cfg := &rest.Config{
		Host:            aws.ToString(c.Endpoint),
		TLSClientConfig: rest.TLSClientConfig{CAData: caData},
	}
	cfg.WrapTransport = func(rt http.RoundTripper) http.RoundTripper {
		return &bearerTokenTransport{base: rt, source: ts}
	}
	return cfg, nil
}
