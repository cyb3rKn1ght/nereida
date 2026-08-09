package main

import (
	"fmt"

	"nereida/core"
	"nereida/internal/awslogin"
)

// This file is the Wails glue for native Keycloak SAML login and EKS cluster
// discovery (see internal/awslogin). No saml2aws binary, AWS CLI, or
// aws-iam-authenticator binary needed.
//
// Flow: AWSKeycloakLogin -> AWSKeycloakChooseRole ->
// AWSDiscoverClustersForKeycloak -> AWSConnectKeycloakClusters. Connected
// clusters then show up in GetContexts alongside kubeconfig contexts.

// AWSListProfiles lists the named AWS profiles found in the user's shared
// AWS config/credentials files, for the "AWS profile to write credentials
// to" field's suggestion list.
func (a *App) AWSListProfiles() ([]awslogin.AWSProfile, error) {
	return awslogin.ListProfiles()
}

type AWSDiscoverClustersResult struct {
	Clusters []awslogin.ClusterInfo `json:"clusters"`
	Errors   []awslogin.RegionError `json:"errors"`
}

// AWSProfileClusterRef identifies one discovered cluster the user chose to connect to.
type AWSProfileClusterRef struct {
	Region string `json:"region"`
	Name   string `json:"name"`
}

type AWSConnectClustersResult struct {
	// Contexts are the synthetic context names now usable with the rest of the
	// API (GetPods, GetContexts, etc.), one per successfully connected cluster.
	Contexts []core.ContextInfo  `json:"contexts"`
	Errors   []core.ContextError `json:"errors"`
}

// AWSKeycloakLoginResult is what the frontend needs after a successful
// Keycloak login: an id for ChooseKeycloakRole plus the AWS roles the
// resulting SAML assertion grants, for the role picker.
type AWSKeycloakLoginResult struct {
	LoginID string              `json:"loginId"`
	Roles   []awslogin.SAMLRole `json:"roles"`
	// SavePasswordError is set when rememberPassword was true but saving
	// the password to the OS keyring failed (e.g. no Secret Service daemon
	// running on Linux). The login itself still succeeded — this only
	// means the password won't be there to prefill next time.
	SavePasswordError string `json:"savePasswordError,omitempty"`
}

// AWSKeycloakLogin logs into Keycloak's SAML SSO-initiation URL with the
// given credentials (and TOTP code, if the account has one — pass "" if
// not), then parses the resulting assertion's role attribute. If
// rememberPassword is true, password is also saved to the OS's native
// credential store under username — both as one backend call, the same way
// AWSKeycloakChooseRole assumes a role and writes its credentials in one
// call, rather than the frontend sequencing a separate save afterward.
func (a *App) AWSKeycloakLogin(startURL, username, password, mfaToken string, rememberPassword bool) (AWSKeycloakLoginResult, error) {
	ctx, cancel := a.requestContext()
	defer cancel()
	id, roles, err := a.awsLogins.StartKeycloakLogin(ctx, awslogin.KeycloakLoginDetails{
		StartURL: startURL,
		Username: username,
		Password: password,
		MFAToken: mfaToken,
	})
	if err != nil {
		return AWSKeycloakLoginResult{}, err
	}
	result := AWSKeycloakLoginResult{LoginID: id, Roles: roles}
	if rememberPassword {
		if saveErr := awslogin.SaveKeycloakPassword(username, password); saveErr != nil {
			result.SavePasswordError = saveErr.Error()
		}
	}
	return result, nil
}

// AWSKeycloakSavedPassword returns the password previously saved for
// username via AWSKeycloakLogin's "Remember password" option, or "" if none
// was saved. Backed by the OS's native credential store (macOS Keychain,
// Windows Credential Manager, Linux Secret Service) — never a plaintext
// file. An error here means that store itself is unavailable (e.g. no
// Secret Service daemon running on Linux), not "this username has nothing
// saved".
func (a *App) AWSKeycloakSavedPassword(username string) (string, error) {
	return awslogin.SavedKeycloakPassword(username)
}

// AWSKeycloakForgetPassword removes username's saved password from the OS
// credential store, so future sign-ins stop prefilling it. Idempotent:
// calling it for a username with nothing saved is not an error.
func (a *App) AWSKeycloakForgetPassword(username string) error {
	return awslogin.DeleteKeycloakPassword(username)
}

type AWSKeycloakChooseRoleResult struct {
	// WriteError is set when the role was assumed successfully but writing
	// its credentials to profileName's ~/.aws/credentials section failed
	// (e.g. permission denied). The role is still assumed and usable for
	// AWSDiscoverClustersForKeycloak/AWSConnectKeycloakClusters even when
	// this is set — only the on-disk copy for external tools failed.
	WriteError string `json:"writeError,omitempty"`
}

// AWSKeycloakChooseRole assumes roleArn (one of the roles AWSKeycloakLogin
// returned), caching the resulting temporary AWS credentials for subsequent
// AWSDiscoverClustersForKeycloak/AWSConnectKeycloakClusters calls, then
// writes those credentials into profileName's section of the user's shared
// AWS credentials file (~/.aws/credentials) — so kubectl's exec-plugin
// auth, the AWS CLI, and other external tools see them too. Both steps
// happen here as one backend operation, the same way `saml2aws login
// --profile <name>` performs SAML auth, role assumption and the
// credentials-file write as a single atomic step with no separate "save"
// action — the frontend does not sequence these itself. This function is
// only called from the Wails-bound JS frontend (see AwsLoginDialog.svelte's
// chooseKeycloakRole), not by any Go caller; ChooseKeycloakRole/
// WriteKeycloakCredentials themselves are covered in internal/awslogin.
//
//nolint:unparam // the non-error result's WriteError field is read by the Wails-bound JS frontend, not any Go caller
func (a *App) AWSKeycloakChooseRole(loginID, roleArn, profileName string) (AWSKeycloakChooseRoleResult, error) {
	ctx, cancel := a.requestContext()
	defer cancel()
	if err := a.awsLogins.ChooseKeycloakRole(ctx, loginID, roleArn); err != nil {
		return AWSKeycloakChooseRoleResult{}, err
	}
	if err := a.awsLogins.WriteKeycloakCredentials(ctx, loginID, profileName); err != nil {
		return AWSKeycloakChooseRoleResult{WriteError: err.Error()}, nil
	}
	return AWSKeycloakChooseRoleResult{}, nil
}

// AWSDiscoverClustersForKeycloak searches regions for EKS clusters reachable
// via loginID's assumed roleArn, run concurrently. A failure in one region is
// reported alongside whatever clusters were found in the others.
func (a *App) AWSDiscoverClustersForKeycloak(loginID, roleArn string, regions []string) (AWSDiscoverClustersResult, error) {
	ctx, cancel := a.requestContext()
	defer cancel()
	clusters, errs := a.awsLogins.DiscoverClustersForKeycloak(ctx, loginID, roleArn, regions)
	return AWSDiscoverClustersResult{Clusters: clusters, Errors: errs}, nil
}

// awsKeycloakContextName builds the synthetic Fleet context name for a
// cluster connected via a native Keycloak login.
func awsKeycloakContextName(roleArn, region, clusterName string) string {
	return fmt.Sprintf("aws-keycloak:%s:%s:%s", roleArn, region, clusterName)
}

// AWSConnectKeycloakClusters builds a live client for each chosen cluster
// and registers it with the fleet under a synthetic context name, so it
// behaves like any kubeconfig context to the rest of the app from then on.
// roleArn selects which of loginID's assumed roles to connect with — each
// gets its own independently-cached credentials provider, so connecting (or
// later choosing) a different role never affects clusters already connected
// under this one.
func (a *App) AWSConnectKeycloakClusters(loginID, roleArn string, clusters []AWSProfileClusterRef) (AWSConnectClustersResult, error) {
	fleet, err := a.requireFleet()
	if err != nil {
		return AWSConnectClustersResult{}, err
	}
	ctx, cancel := a.requestContext()
	defer cancel()

	var result AWSConnectClustersResult
	for _, c := range clusters {
		cfg, err := a.awsLogins.BuildRestConfigForKeycloak(ctx, loginID, roleArn, c.Region, c.Name)
		if err != nil {
			result.Errors = append(result.Errors, core.ContextError{Context: c.Name, Error: err.Error()})
			continue
		}
		svc, err := core.NewServiceForConfig(cfg)
		if err != nil {
			result.Errors = append(result.Errors, core.ContextError{Context: c.Name, Error: err.Error()})
			continue
		}
		name := awsKeycloakContextName(roleArn, c.Region, c.Name)
		fleet.RegisterService(name, svc, c.Name)
		result.Contexts = append(result.Contexts, core.ContextInfo{Name: name, Cluster: c.Name})
	}
	return result, nil
}

// AWSDisconnectKeycloak drops loginID's cached login/credentials. Clusters
// already connected via AWSConnectKeycloakClusters keep working: each
// captured its own credentials provider independently.
func (a *App) AWSDisconnectKeycloak(loginID string) {
	a.awsLogins.DisconnectKeycloak(loginID)
}
