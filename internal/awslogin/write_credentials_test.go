package awslogin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ini "gopkg.in/ini.v1"
)

// writeCredentials writes contents to a fresh temp credentials file and
// points AWS_SHARED_CREDENTIALS_FILE at it for the duration of the test.
func writeCredentials(t *testing.T, contents string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "credentials")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", path)
}

func TestWriteCredentialsProfileCreatesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", path)

	expires := time.Now().Add(time.Hour).UTC()
	err := WriteCredentialsProfile("saml2aws-prod", aws.Credentials{
		AccessKeyID:     "ASIAEXAMPLE",
		SecretAccessKey: "secretsecretsecretsecretsecret",
		SessionToken:    "sessiontoken123",
		Expires:         expires,
	}, "arn:aws:iam::111111111111:saml-provider/Keycloak")
	if err != nil {
		t.Fatalf("WriteCredentialsProfile: %v", err)
	}

	cfg, err := ini.Load(path)
	if err != nil {
		t.Fatalf("ini.Load: %v", err)
	}
	section, err := cfg.GetSection("saml2aws-prod")
	if err != nil {
		t.Fatalf("GetSection: %v", err)
	}
	if got := section.Key("aws_access_key_id").String(); got != "ASIAEXAMPLE" {
		t.Fatalf("aws_access_key_id = %q, want ASIAEXAMPLE", got)
	}
	if got := section.Key("aws_secret_access_key").String(); got != "secretsecretsecretsecretsecret" {
		t.Fatalf("aws_secret_access_key = %q, want the secret key", got)
	}
	if got := section.Key("aws_session_token").String(); got != "sessiontoken123" {
		t.Fatalf("aws_session_token = %q, want sessiontoken123", got)
	}
	// aws_security_token is the legacy alias saml2aws also writes, for older SDKs.
	if got := section.Key("aws_security_token").String(); got != "sessiontoken123" {
		t.Fatalf("aws_security_token = %q, want sessiontoken123", got)
	}
	if got := section.Key("x_principal_arn").String(); got != "arn:aws:iam::111111111111:saml-provider/Keycloak" {
		t.Fatalf("x_principal_arn = %q, want the principal ARN", got)
	}
}

func TestWriteCredentialsProfileSetsOwnerOnlyPermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", path)

	if err := WriteCredentialsProfile("prod", aws.Credentials{AccessKeyID: "x"}, ""); err != nil {
		t.Fatalf("WriteCredentialsProfile: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file permissions = %o, want 0600", perm)
	}
}

func TestWriteCredentialsProfilePreservesOtherProfiles(t *testing.T) {
	writeCredentials(t, "[other-profile]\naws_access_key_id = AKIAOTHER\naws_secret_access_key = othersecret\n")

	if err := WriteCredentialsProfile("saml2aws-prod", aws.Credentials{
		AccessKeyID:     "ASIAEXAMPLE",
		SecretAccessKey: "secret",
	}, ""); err != nil {
		t.Fatalf("WriteCredentialsProfile: %v", err)
	}

	path := os.Getenv("AWS_SHARED_CREDENTIALS_FILE")
	cfg, err := ini.Load(path)
	if err != nil {
		t.Fatalf("ini.Load: %v", err)
	}
	other, err := cfg.GetSection("other-profile")
	if err != nil {
		t.Fatalf("GetSection(other-profile): %v", err)
	}
	if got := other.Key("aws_access_key_id").String(); got != "AKIAOTHER" {
		t.Fatalf("other-profile's aws_access_key_id = %q, want it untouched (AKIAOTHER)", got)
	}
	if _, err := cfg.GetSection("saml2aws-prod"); err != nil {
		t.Fatalf("expected the new profile to also be present: %v", err)
	}
}

func TestWriteCredentialsProfileOverwritesInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", path)

	if err := WriteCredentialsProfile("prod", aws.Credentials{AccessKeyID: "OLD_KEY"}, ""); err != nil {
		t.Fatalf("first WriteCredentialsProfile: %v", err)
	}
	if err := WriteCredentialsProfile("prod", aws.Credentials{AccessKeyID: "NEW_KEY"}, ""); err != nil {
		t.Fatalf("second WriteCredentialsProfile: %v", err)
	}

	cfg, err := ini.Load(path)
	if err != nil {
		t.Fatalf("ini.Load: %v", err)
	}
	sections := cfg.Sections()
	count := 0
	for _, s := range sections {
		if s.Name() == "prod" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("found %d sections named \"prod\", want exactly 1 (overwritten, not duplicated)", count)
	}
	section, err := cfg.GetSection("prod")
	if err != nil {
		t.Fatalf("GetSection: %v", err)
	}
	if got := section.Key("aws_access_key_id").String(); got != "NEW_KEY" {
		t.Fatalf("aws_access_key_id = %q, want NEW_KEY (overwritten)", got)
	}
}

func TestWriteCredentialsProfileEmptyName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", path)

	if err := WriteCredentialsProfile("", aws.Credentials{AccessKeyID: "x"}, ""); err == nil {
		t.Fatal("expected an error for an empty profile name")
	}
}
