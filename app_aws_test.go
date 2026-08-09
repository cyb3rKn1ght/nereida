package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"nereida/core"
	"nereida/internal/awslogin"
)

// awsTestApp builds an App with a live fleet and AWS login manager, so the
// AWSConnectKeycloakClusters -> GetContexts path can be exercised end to end
// without a real cluster or Keycloak server.
func awsTestApp() *App {
	return &App{
		ctx:       context.Background(),
		sessions:  make(map[string]*session),
		fleet:     core.NewFleet(),
		awsLogins: awslogin.NewManager(),
	}
}

func TestAWSListProfilesEmptyWhenNoFiles(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "does-not-exist"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "does-not-exist"))

	a := awsTestApp()
	got, err := a.AWSListProfiles()
	if err != nil {
		t.Fatalf("AWSListProfiles: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

func TestGetContextsMergesAWSRegisteredContexts(t *testing.T) {
	a := awsTestApp()

	before, err := a.GetContexts()
	if err != nil {
		t.Fatalf("GetContexts: %v", err)
	}
	beforeCount := len(before)

	a.fleet.RegisterService("aws-keycloak:arn:aws:iam::111111111111:role/Admin:us-east-1:my-cluster", &core.Service{}, "my-cluster")

	after, err := a.GetContexts()
	if err != nil {
		t.Fatalf("GetContexts: %v", err)
	}
	if len(after) != beforeCount+1 {
		t.Fatalf("GetContexts returned %d entries, want %d (kubeconfig contexts + 1 AWS context)", len(after), beforeCount+1)
	}
	found := false
	for _, c := range after {
		if c.Name == "aws-keycloak:arn:aws:iam::111111111111:role/Admin:us-east-1:my-cluster" && c.Cluster == "my-cluster" {
			found = true
		}
	}
	if !found {
		t.Fatalf("GetContexts didn't include the registered AWS context: %+v", after)
	}
}

func TestGetContextsWithoutFleetOmitsAWSContexts(t *testing.T) {
	// fleet is nil (app not yet started) — GetContexts must still succeed
	// using only kubeconfig, rather than panicking on a.fleet.RegisteredContexts().
	a := &App{sessions: make(map[string]*session), awsLogins: awslogin.NewManager()}
	if _, err := a.GetContexts(); err != nil {
		t.Fatalf("GetContexts with nil fleet: %v", err)
	}
}

func TestAWSKeycloakContextNameFormat(t *testing.T) {
	got := awsKeycloakContextName("arn:aws:iam::111111111111:role/Admin", "us-east-1", "my-cluster")
	want := "aws-keycloak:arn:aws:iam::111111111111:role/Admin:us-east-1:my-cluster"
	if got != want {
		t.Fatalf("awsKeycloakContextName = %q, want %q", got, want)
	}
}

func TestAWSKeycloakLoginUnreachableHost(t *testing.T) {
	a := awsTestApp()
	if _, err := a.AWSKeycloakLogin("http://127.0.0.1:0/no-such-server", "alice", "hunter2", "", false); err == nil {
		t.Fatal("AWSKeycloakLogin: expected an error for an unreachable start URL")
	}
}

// TestAWSKeycloakSavedPassword seeds the OS keyring directly via
// awslogin.SaveKeycloakPassword — the same thing AWSKeycloakLogin's
// rememberPassword option does internally — since reaching that path
// through AWSKeycloakLogin itself needs a live Keycloak server (see
// internal/awslogin's httptest-fixture-based end-to-end coverage instead).
func TestAWSKeycloakSavedPassword(t *testing.T) {
	keyring.MockInit()
	a := awsTestApp()

	if err := awslogin.SaveKeycloakPassword("alice", "hunter2"); err != nil {
		t.Fatalf("SaveKeycloakPassword: %v", err)
	}
	got, err := a.AWSKeycloakSavedPassword("alice")
	if err != nil {
		t.Fatalf("AWSKeycloakSavedPassword: %v", err)
	}
	if got != "hunter2" {
		t.Fatalf("AWSKeycloakSavedPassword = %q, want %q", got, "hunter2")
	}
}

func TestAWSKeycloakSavedPasswordNoneSaved(t *testing.T) {
	keyring.MockInit()
	a := awsTestApp()

	got, err := a.AWSKeycloakSavedPassword("nobody-saved-this")
	if err != nil {
		t.Fatalf("AWSKeycloakSavedPassword: %v", err)
	}
	if got != "" {
		t.Fatalf("AWSKeycloakSavedPassword = %q, want empty", got)
	}
}

func TestAWSKeycloakForgetPassword(t *testing.T) {
	keyring.MockInit()
	a := awsTestApp()

	if err := awslogin.SaveKeycloakPassword("alice", "hunter2"); err != nil {
		t.Fatalf("SaveKeycloakPassword: %v", err)
	}
	if err := a.AWSKeycloakForgetPassword("alice"); err != nil {
		t.Fatalf("AWSKeycloakForgetPassword: %v", err)
	}
	got, err := a.AWSKeycloakSavedPassword("alice")
	if err != nil {
		t.Fatalf("AWSKeycloakSavedPassword: %v", err)
	}
	if got != "" {
		t.Fatalf("AWSKeycloakSavedPassword after forget = %q, want empty", got)
	}
}

func TestAWSKeycloakChooseRoleUnknownID(t *testing.T) {
	a := awsTestApp()
	if _, err := a.AWSKeycloakChooseRole("nope", "arn:aws:iam::111111111111:role/Admin", "prod"); err == nil {
		t.Fatal("AWSKeycloakChooseRole: expected an error for an unknown login id")
	}
}

func TestAWSDisconnectKeycloakIsSafeOnUnknownID(t *testing.T) {
	a := awsTestApp()
	a.AWSDisconnectKeycloak("nope") // must not panic even though "nope" was never started
	if _, err := a.AWSKeycloakChooseRole("nope", "arn:aws:iam::111111111111:role/Admin", "prod"); err == nil {
		t.Fatal("AWSKeycloakChooseRole: expected an error for the (still) unknown login id")
	}
}

func TestAWSConnectKeycloakClustersReportsPerClusterErrors(t *testing.T) {
	a := awsTestApp()
	// No Keycloak login was ever completed under "missing-login", so
	// BuildRestConfigForKeycloak must fail for every requested cluster, and
	// the failure must be attributed per-cluster rather than aborting the call.
	result, err := a.AWSConnectKeycloakClusters("missing-login", "arn:aws:iam::111111111111:role/Admin", []AWSProfileClusterRef{
		{Region: "us-east-1", Name: "cluster-a"},
		{Region: "us-west-2", Name: "cluster-b"},
	})
	if err != nil {
		t.Fatalf("AWSConnectKeycloakClusters: unexpected top-level error: %v", err)
	}
	if len(result.Contexts) != 0 {
		t.Fatalf("Contexts = %+v, want none to have connected", result.Contexts)
	}
	if len(result.Errors) != 2 {
		t.Fatalf("Errors = %+v, want one entry per failed cluster", result.Errors)
	}
	if result.Errors[0].Context != "cluster-a" || result.Errors[1].Context != "cluster-b" {
		t.Fatalf("errors not attributed to the right cluster: %+v", result.Errors)
	}
}
