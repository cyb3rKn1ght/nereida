// Package awslogin implements native Keycloak SAML login and EKS cluster
// discovery via aws-sdk-go-v2 — no AWS CLI or aws-iam-authenticator binary,
// and no saml2aws binary, required.
//
// StartKeycloakLogin authenticates against Keycloak and returns the AWS roles
// the resulting SAML assertion grants; ChooseKeycloakRole assumes one of
// them. DiscoverClustersForKeycloak/BuildRestConfigForKeycloak then turn a
// chosen role, region and cluster into a ready rest.Config, with EKS bearer
// tokens generated and refreshed in-process (see token.go).
package awslogin

import "sync"

// Manager holds every in-flight or completed Keycloak login, keyed by an
// opaque id. Safe for concurrent use.
type Manager struct {
	mu sync.Mutex
	// keycloakLogins holds sessions from StartKeycloakLogin (see keycloak_session.go).
	keycloakLogins map[string]*keycloakLogin
	seq            uint64
}

func NewManager() *Manager {
	return &Manager{
		keycloakLogins: make(map[string]*keycloakLogin),
	}
}
