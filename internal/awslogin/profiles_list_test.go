package awslogin

import (
	"os"
	"path/filepath"
	"testing"
)

// writeConfig writes contents to a fresh temp config file and points
// $AWS_CONFIG_FILE at it for the duration of the test.
func writeConfig(t *testing.T, contents string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("AWS_CONFIG_FILE", path)
}

func TestListProfilesEmptyWhenNoFiles(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "does-not-exist"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "does-not-exist"))

	got, err := ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

func TestListProfilesFromConfigFile(t *testing.T) {
	writeConfig(t, `
[default]
region = us-east-1

[profile prod]
sso_start_url = https://my-org.awsapps.com/start
sso_region = us-east-1

[sso-session shared]
sso_start_url = https://my-org.awsapps.com/start
sso_region = us-east-1
`)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "does-not-exist"))

	got, err := ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles: %v", err)
	}
	var names []string
	for _, p := range got {
		names = append(names, p.Name)
	}
	// "shared" must not appear: an sso-session block isn't itself a usable profile.
	want := []string{"default", "prod"}
	if len(names) != len(want) || names[0] != want[0] || names[1] != want[1] {
		t.Fatalf("profile names = %v, want %v", names, want)
	}
}

func TestListProfilesFromCredentialsFile(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "does-not-exist"))
	writeCredentials(t, `
[default]
aws_access_key_id = AKIAEXAMPLE
aws_secret_access_key = secret

[saml2aws-prod]
aws_access_key_id = AKIAEXAMPLE2
aws_secret_access_key = secret2
aws_session_token = token
`)

	got, err := ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles: %v", err)
	}
	var names []string
	for _, p := range got {
		names = append(names, p.Name)
	}
	want := []string{"default", "saml2aws-prod"}
	if len(names) != len(want) || names[0] != want[0] || names[1] != want[1] {
		t.Fatalf("profile names = %v, want %v", names, want)
	}
}

func TestListProfilesDeduplicatesAcrossBothFiles(t *testing.T) {
	writeConfig(t, "[profile prod]\nregion = us-east-1\n")
	writeCredentials(t, "[prod]\naws_access_key_id = AKIAEXAMPLE\naws_secret_access_key = secret\n")

	got, err := ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles: %v", err)
	}
	if len(got) != 1 || got[0].Name != "prod" {
		t.Fatalf("got %+v, want a single deduplicated \"prod\" entry", got)
	}
}
