package awslogin

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"k8s.io/client-go/rest"
)

// roleCredsSafetyMargin is how long before a role credential's real expiry it
// is refreshed, so a request never starts signing with creds that expire mid-flight.
const roleCredsSafetyMargin = 2 * time.Minute

// samlRoleAttribute is the well-known SAML attribute AWS's SAML integration
// reads role/principal pairs from.
// https://docs.aws.amazon.com/IAM/latest/UserGuide/create-role-saml-IdP-tasks.html
const samlRoleAttribute = "https://aws.amazon.com/SAML/Attributes/Role"

// stsRegion is used for the (unsigned, credential-less) AssumeRoleWithSAML
// call. STS's assume-role-with-SAML operation is effectively region-agnostic
// for standard AWS partition accounts, so a fixed region is fine here.
const stsRegion = "us-east-1"

// SAMLRole is one (RoleArn, PrincipalArn) pair a SAML assertion grants —
// PrincipalArn is the ARN of the IAM SAML provider object representing the
// IdP (Keycloak), not a user identity.
type SAMLRole struct {
	RoleArn      string `json:"roleArn"`
	PrincipalArn string `json:"principalArn"`
}

// samlAssertionRoles decodes a base64 SAML assertion and returns the AWS
// role/principal pairs it grants. Each AttributeValue is documented as
// "RoleArn,PrincipalArn" but AWS accepts either order, so this disambiguates
// by matching ":role/" vs ":saml-provider/" in each half rather than
// trusting position.
func samlAssertionRoles(base64Assertion string) ([]SAMLRole, error) {
	raw, err := base64.StdEncoding.DecodeString(base64Assertion)
	if err != nil {
		return nil, fmt.Errorf("decode SAML assertion: %w", err)
	}

	var envelope struct {
		Assertion struct {
			AttributeStatement struct {
				Attribute []struct {
					Name           string   `xml:"Name,attr"`
					AttributeValue []string `xml:"AttributeValue"`
				} `xml:"Attribute"`
			} `xml:"AttributeStatement"`
		} `xml:"Assertion"`
	}
	if err := xml.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("parse SAML assertion: %w", err)
	}

	var roles []SAMLRole
	for _, attr := range envelope.Assertion.AttributeStatement.Attribute {
		if attr.Name != samlRoleAttribute {
			continue
		}
		for _, v := range attr.AttributeValue {
			parts := strings.SplitN(strings.TrimSpace(v), ",", 2)
			if len(parts) != 2 {
				continue
			}
			a, b := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
			var role SAMLRole
			switch {
			case strings.Contains(a, ":role/") && strings.Contains(b, ":saml-provider/"):
				role = SAMLRole{RoleArn: a, PrincipalArn: b}
			case strings.Contains(b, ":role/") && strings.Contains(a, ":saml-provider/"):
				role = SAMLRole{RoleArn: b, PrincipalArn: a}
			default:
				continue // malformed/unrecognized pair
			}
			roles = append(roles, role)
		}
	}
	if len(roles) == 0 {
		return nil, errors.New("the SAML assertion didn't grant any AWS roles — check the SAML provider/role trust setup in IAM")
	}
	sort.Slice(roles, func(i, j int) bool { return roles[i].RoleArn < roles[j].RoleArn })
	return roles, nil
}

// newTestSTSEndpoint lets tests redirect the AssumeRoleWithSAML call at a
// fixture server instead of the real STS endpoint. Empty in production.
var newTestSTSEndpoint string

// assumeRoleWithSAML exchanges assertion for temporary AWS credentials
// scoped to role. This STS call is unsigned: the caller's identity comes
// entirely from the SAML assertion, not from any AWS credentials.
func assumeRoleWithSAML(ctx context.Context, role SAMLRole, assertion string) (aws.Credentials, error) {
	opts := sts.Options{Region: stsRegion, Credentials: aws.AnonymousCredentials{}}
	if newTestSTSEndpoint != "" {
		opts.BaseEndpoint = aws.String(newTestSTSEndpoint)
	}
	client := sts.New(opts)
	out, err := client.AssumeRoleWithSAML(ctx, &sts.AssumeRoleWithSAMLInput{
		PrincipalArn:  aws.String(role.PrincipalArn),
		RoleArn:       aws.String(role.RoleArn),
		SAMLAssertion: aws.String(assertion),
	})
	if err != nil {
		return aws.Credentials{}, fmt.Errorf("assume role %s: %w", role.RoleArn, err)
	}
	c := out.Credentials
	return aws.Credentials{
		AccessKeyID:     aws.ToString(c.AccessKeyId),
		SecretAccessKey: aws.ToString(c.SecretAccessKey),
		SessionToken:    aws.ToString(c.SessionToken),
		CanExpire:       true,
		Expires:         aws.ToTime(c.Expiration),
	}, nil
}

// keycloakLogin holds one completed Keycloak authentication: the raw SAML
// assertion (reusable to assume any of the granted roles, any number of
// times, until it expires) and, once a role has been chosen, the resulting
// temporary AWS credentials for whichever role should currently be written
// to disk (see WriteKeycloakCredentials). Unlike the SSO login's role
// credentials, these can't be silently refreshed once they expire — that
// needs a fresh SAML assertion, i.e. logging into Keycloak again.
type keycloakLogin struct {
	assertion string
	roles     []SAMLRole

	// roleCreds caches one independent, self-refreshing aws.CredentialsProvider
	// per role ARN (mirrors login.roleCreds for the SSO path) — so a cluster
	// connected under one role keeps working unaffected by later choosing a
	// different role on this same login.
	roleCreds sync.Map

	mu     sync.Mutex
	creds  *aws.Credentials // nil until ChooseKeycloakRole succeeds
	chosen *SAMLRole        // the role creds were assumed for, for WriteCredentialsProfile's principal ARN
}

// Retrieve implements aws.CredentialsProvider.
func (kl *keycloakLogin) Retrieve(context.Context) (aws.Credentials, error) {
	kl.mu.Lock()
	defer kl.mu.Unlock()
	if kl.creds == nil {
		return aws.Credentials{}, errors.New("no AWS role has been chosen for this Keycloak sign-in yet")
	}
	if time.Now().After(kl.creds.Expires) {
		return aws.Credentials{}, errors.New("keycloak session has expired; sign in again")
	}
	return *kl.creds, nil
}

// keycloakRoleCredentials lazily assumes and caches temporary AWS
// credentials for one role under a Keycloak login, re-assuming from the
// login's SAML assertion as they near expiry. Mirrors roleCredentials for
// the SSO path (see credentials.go): every role gets its own independent,
// stable provider, so re-choosing a login's "current" role (kl.creds) never
// affects credentials an already-connected cluster is reading from.
type keycloakRoleCredentials struct {
	kl   *keycloakLogin
	role SAMLRole
}

// Retrieve implements aws.CredentialsProvider.
func (rc *keycloakRoleCredentials) Retrieve(ctx context.Context) (aws.Credentials, error) {
	return assumeRoleWithSAML(ctx, rc.role, rc.kl.assertion)
}

// credentialsProvider returns the caching aws.CredentialsProvider for
// roleArn under this login, creating it on first use.
func (kl *keycloakLogin) credentialsProvider(roleArn string) (aws.CredentialsProvider, error) {
	if v, ok := kl.roleCreds.Load(roleArn); ok {
		return v.(aws.CredentialsProvider), nil
	}
	var role *SAMLRole
	for i := range kl.roles {
		if kl.roles[i].RoleArn == roleArn {
			role = &kl.roles[i]
			break
		}
	}
	if role == nil {
		return nil, fmt.Errorf("unknown role %q for this Keycloak sign-in", roleArn)
	}
	rc := &keycloakRoleCredentials{kl: kl, role: *role}
	provider := aws.NewCredentialsCache(rc, func(o *aws.CredentialsCacheOptions) {
		o.ExpiryWindow = roleCredsSafetyMargin
	})
	actual, _ := kl.roleCreds.LoadOrStore(roleArn, provider)
	return actual.(aws.CredentialsProvider), nil
}

// StartKeycloakLogin logs into Keycloak (see keycloak.go) and returns the AWS
// roles the resulting SAML assertion grants, under a new id for
// ChooseKeycloakRole.
func (m *Manager) StartKeycloakLogin(ctx context.Context, details KeycloakLoginDetails) (string, []SAMLRole, error) {
	assertion, err := keycloakAuthenticate(ctx, details)
	if err != nil {
		return "", nil, err
	}
	roles, err := samlAssertionRoles(assertion)
	if err != nil {
		return "", nil, err
	}
	id := m.registerKeycloakLogin(&keycloakLogin{assertion: assertion, roles: roles})
	return id, roles, nil
}

// ChooseKeycloakRole assumes roleArn (one of the roles StartKeycloakLogin
// returned for id) and caches the resulting temporary credentials for
// subsequent DiscoverClustersForKeycloak/BuildRestConfigForKeycloak calls.
func (m *Manager) ChooseKeycloakRole(ctx context.Context, id, roleArn string) error {
	kl, err := m.getKeycloakLogin(id)
	if err != nil {
		return err
	}
	var chosen *SAMLRole
	for i := range kl.roles {
		if kl.roles[i].RoleArn == roleArn {
			chosen = &kl.roles[i]
			break
		}
	}
	if chosen == nil {
		return fmt.Errorf("unknown role %q for this Keycloak sign-in", roleArn)
	}
	creds, err := assumeRoleWithSAML(ctx, *chosen, kl.assertion)
	if err != nil {
		return err
	}
	kl.mu.Lock()
	kl.creds = &creds
	kl.chosen = chosen
	kl.mu.Unlock()
	return nil
}

// WriteKeycloakCredentials writes id's currently-assumed role credentials
// into profileName's section of the user's shared AWS credentials file, so
// external tools — kubectl's exec-plugin auth, the AWS CLI, other SDKs — see
// them too. A role must already have been chosen via ChooseKeycloakRole.
func (m *Manager) WriteKeycloakCredentials(ctx context.Context, id, profileName string) error {
	kl, err := m.getKeycloakLogin(id)
	if err != nil {
		return err
	}
	creds, err := kl.Retrieve(ctx)
	if err != nil {
		return err
	}
	kl.mu.Lock()
	var principalArn string
	if kl.chosen != nil {
		principalArn = kl.chosen.PrincipalArn
	}
	kl.mu.Unlock()
	return WriteCredentialsProfile(profileName, creds, principalArn)
}

func (m *Manager) registerKeycloakLogin(kl *keycloakLogin) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	id := fmt.Sprintf("awskeycloak-%d", m.seq)
	m.keycloakLogins[id] = kl
	return id
}

func (m *Manager) getKeycloakLogin(id string) (*keycloakLogin, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kl := m.keycloakLogins[id]
	if kl == nil {
		return nil, fmt.Errorf("unknown Keycloak sign-in %q", id)
	}
	return kl, nil
}

// DiscoverClustersForKeycloak mirrors DiscoverClusters for a Keycloak-based
// session, searching under roleArn's credentials (one of the roles
// StartKeycloakLogin returned for id).
func (m *Manager) DiscoverClustersForKeycloak(ctx context.Context, id, roleArn string, regions []string) ([]ClusterInfo, []RegionError) {
	kl, err := m.getKeycloakLogin(id)
	if err != nil {
		return nil, []RegionError{{Error: err.Error()}}
	}
	creds, err := kl.credentialsProvider(roleArn)
	if err != nil {
		return nil, []RegionError{{Error: err.Error()}}
	}
	return discoverClustersWithCreds(ctx, creds, regions)
}

// BuildRestConfigForKeycloak mirrors BuildRestConfig for a Keycloak-based
// session, using roleArn's own cached credentials provider — never the
// login's current "chosen" role — so a cluster connected under one role
// keeps working even after ChooseKeycloakRole later picks a different one.
func (m *Manager) BuildRestConfigForKeycloak(ctx context.Context, id, roleArn, region, clusterName string) (*rest.Config, error) {
	kl, err := m.getKeycloakLogin(id)
	if err != nil {
		return nil, err
	}
	creds, err := kl.credentialsProvider(roleArn)
	if err != nil {
		return nil, err
	}
	return buildRestConfigWithCreds(ctx, creds, region, clusterName)
}

// DisconnectKeycloak drops id's cached login/credentials. Safe to call more
// than once. Clusters already connected via BuildRestConfigForKeycloak keep
// working: each captured its own credentials provider independently.
func (m *Manager) DisconnectKeycloak(id string) {
	m.mu.Lock()
	delete(m.keycloakLogins, id)
	m.mu.Unlock()
}
