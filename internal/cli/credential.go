package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
)

// credentialPrecedence documents resolveCredential for help text.
const credentialPrecedence = `Credentials are used in this order (first match wins):
  1. FLASHDUTY_APP_KEY environment variable
  2. the credential saved by 'flashduty login' in ~/.flashduty/config.yaml:
     a browser sign-in (OAuth) or an App Key, whichever login saved last`

// Credential kinds.
const (
	credAppKey = "app_key"
	credOAuth  = "oauth"
	credBroker = "broker"
)

// credential is the credential a command authenticates with.
type credential struct {
	Kind   string `json:"type"`
	Source string `json:"source"`

	appKey  string
	oauth   *config.OAuth
	baseURL string
}

// resolveCredential picks the credential and base URL for API calls, in
// credentialPrecedence order. A runner-injected credential broker
// (FLASHDUTY_CRED_FD, inside AI SRE sandboxes) supplies the credential itself
// and takes precedence over everything. The hidden --app-key flag sits above
// FLASHDUTY_APP_KEY.
func resolveCredential() (*credential, error) {
	cfg, err := config.Read()
	if err != nil {
		return nil, err
	}
	baseURL := cfg.BaseURL
	if v := os.Getenv("FLASHDUTY_BASE_URL"); v != "" {
		baseURL = v
	}
	if flagBaseURL != "" {
		baseURL = flagBaseURL
	}

	c := &credential{baseURL: baseURL}
	switch {
	case os.Getenv("FLASHDUTY_CRED_FD") != "":
		c.Kind, c.Source = credBroker, "runner credential broker (FLASHDUTY_CRED_FD)"
	case flagAppKey != "":
		c.Kind, c.Source, c.appKey = credAppKey, "--app-key flag", flagAppKey
	case os.Getenv("FLASHDUTY_APP_KEY") != "":
		c.Kind, c.Source, c.appKey = credAppKey, "env FLASHDUTY_APP_KEY", os.Getenv("FLASHDUTY_APP_KEY")
	case cfg.OAuth != nil:
		if !sameBaseURL(cfg.OAuth.BaseURL, baseURL) {
			return nil, fmt.Errorf("the saved sign-in is for %s, not %s. Run 'flashduty login' to sign in to %s", cfg.OAuth.BaseURL, baseURL, baseURL)
		}
		c.Kind, c.Source, c.oauth = credOAuth, config.ConfigPath(), cfg.OAuth
	case cfg.AppKey != "":
		c.Kind, c.Source, c.appKey = credAppKey, config.ConfigPath(), cfg.AppKey
	default:
		return nil, fmt.Errorf("not logged in. Run 'flashduty login' or set FLASHDUTY_APP_KEY")
	}
	return c, nil
}

// describe is the one-line, secret-free description of c for display.
func (c *credential) describe() string {
	switch c.Kind {
	case credOAuth:
		return fmt.Sprintf("OAuth sign-in (%s, access token expires %s)", c.Source, c.oauth.Expiry.Local().Format("2006-01-02 15:04"))
	case credAppKey:
		return fmt.Sprintf("App Key %s (%s)", config.MaskKey(c.appKey), c.Source)
	default:
		return c.Source
	}
}

func sameBaseURL(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}
