package awslogin

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	ini "gopkg.in/ini.v1"
)

// AWSProfile is one named profile found in the user's shared AWS config or
// credentials files, offered as a one-click fill for the "AWS profile to
// write credentials to" field.
type AWSProfile struct {
	Name string `json:"name"`
}

// awsConfigPath resolves the shared AWS config file path, honoring
// $AWS_CONFIG_FILE the way the AWS CLI/SDKs do.
func awsConfigPath() (string, error) {
	if p := os.Getenv("AWS_CONFIG_FILE"); p != "" {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".aws", "config"), nil
}

// ListProfiles lists the named profiles across the user's shared AWS config
// and credentials files (~/.aws/config, ~/.aws/credentials, honoring
// $AWS_CONFIG_FILE/$AWS_SHARED_CREDENTIALS_FILE) — a convenience lookup so a
// profile name already used by this app (or by saml2aws/aws configure) can
// be picked from a list instead of retyped. Missing files are not an error:
// an empty result just means nothing's been written yet.
func ListProfiles() ([]AWSProfile, error) {
	configPath, err := awsConfigPath()
	if err != nil {
		return nil, err
	}
	credsPath, err := awsCredentialsPath()
	if err != nil {
		return nil, err
	}

	names := make(map[string]bool)
	config, err := loadINIIfExists(configPath)
	if err != nil {
		return nil, err
	}
	for _, s := range config.Sections() {
		name := s.Name()
		switch {
		case name == ini.DefaultSection:
			continue // ini.v1's implicit top-level section, not a profile
		case name == "default":
			names[name] = true
		case strings.HasPrefix(name, "profile "):
			names[strings.TrimPrefix(name, "profile ")] = true
		}
	}
	creds, err := loadINIIfExists(credsPath)
	if err != nil {
		return nil, err
	}
	for _, s := range creds.Sections() {
		if name := s.Name(); name != ini.DefaultSection {
			names[name] = true
		}
	}

	out := make([]AWSProfile, 0, len(names))
	for name := range names {
		out = append(out, AWSProfile{Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// loadINIIfExists loads path as an INI file, or returns an empty *ini.File
// (never nil) if it doesn't exist yet.
func loadINIIfExists(path string) (*ini.File, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return ini.Empty(), nil
		}
		return nil, err
	}
	return ini.Load(path)
}
