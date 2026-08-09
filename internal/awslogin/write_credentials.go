package awslogin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	ini "gopkg.in/ini.v1"
)

// awsCredentialsPath resolves the shared AWS credentials file path, honoring
// $AWS_SHARED_CREDENTIALS_FILE the way the AWS CLI/SDKs do.
func awsCredentialsPath() (string, error) {
	if p := os.Getenv("AWS_SHARED_CREDENTIALS_FILE"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".aws", "credentials"), nil
}

// validProfileName matches the AWS CLI's own profile-name constraints. It
// deliberately excludes '[', ']', and control characters like '\n': ini.v1
// writes section names verbatim with no escaping, so an unrestricted
// profileName could inject extra INI lines (e.g. a credential_process
// directive) into another profile's section when this file is later parsed.
var validProfileName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// awsCredentialProfile mirrors saml2aws's on-disk credential shape (see its
// pkg/awsconfig package) — including its two bookkeeping-only fields,
// x_principal_arn and x_security_token_expires, which no AWS SDK reads but
// which saml2aws itself uses to know when to re-authenticate. Matching that
// shape means a profile this app writes is indistinguishable from one
// saml2aws would have written, and either tool can read the other's.
type awsCredentialProfile struct {
	AccessKeyID     string    `ini:"aws_access_key_id"`
	SecretAccessKey string    `ini:"aws_secret_access_key"`
	SessionToken    string    `ini:"aws_session_token"`
	SecurityToken   string    `ini:"aws_security_token"` // legacy alias some older SDKs read instead
	PrincipalArn    string    `ini:"x_principal_arn"`
	Expires         time.Time `ini:"x_security_token_expires"`
}

// WriteCredentialsProfile writes creds into profileName's section of the
// user's shared AWS credentials file (~/.aws/credentials, or
// $AWS_SHARED_CREDENTIALS_FILE), so external tools that read AWS profiles —
// kubectl's exec-plugin auth, the AWS CLI, other SDKs — see them too, the
// same way `saml2aws login` does. Other profiles already in the file are
// preserved; re-writing the same profile name updates it in place rather
// than duplicating it.
func WriteCredentialsProfile(profileName string, creds aws.Credentials, principalArn string) error {
	if profileName == "" {
		return errors.New("profile name is required")
	}
	if !validProfileName.MatchString(profileName) {
		return fmt.Errorf("invalid profile name %q: only letters, numbers, '.', '_', and '-' are allowed", profileName)
	}
	path, err := awsCredentialsPath()
	if err != nil {
		return err
	}
	if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o700); mkdirErr != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), mkdirErr)
	}

	var cfg *ini.File
	if _, statErr := os.Stat(path); statErr == nil {
		cfg, err = ini.Load(path)
		if err != nil {
			return fmt.Errorf("load %s: %w", path, err)
		}
	} else if os.IsNotExist(statErr) {
		cfg = ini.Empty()
	} else {
		return fmt.Errorf("stat %s: %w", path, statErr)
	}

	section, err := cfg.NewSection(profileName)
	if err != nil {
		return fmt.Errorf("create profile section: %w", err)
	}
	profile := awsCredentialProfile{
		AccessKeyID:     creds.AccessKeyID,
		SecretAccessKey: creds.SecretAccessKey,
		SessionToken:    creds.SessionToken,
		SecurityToken:   creds.SessionToken,
		PrincipalArn:    principalArn,
		Expires:         creds.Expires,
	}
	if err := section.ReflectFrom(&profile); err != nil {
		return fmt.Errorf("write profile fields: %w", err)
	}

	if err := cfg.SaveTo(path); err != nil {
		return fmt.Errorf("save %s: %w", path, err)
	}
	// Match saml2aws's file permissions: readable/writable by the owner only.
	return os.Chmod(path, 0o600)
}
