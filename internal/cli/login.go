package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/flashcatcloud/go-flashduty"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
	"github.com/flashcatcloud/flashduty-cli/internal/oauth"
)

// browserLoginTimeout bounds the wait for the user to finish signing in.
const browserLoginTimeout = 5 * time.Minute

// openBrowserFn opens a URL in the user's browser. Tests replace it.
var openBrowserFn = openBrowser

// readAppKeyFn reads the App Key typed at the prompt. Tests replace it.
var readAppKeyFn = func() ([]byte, error) { return term.ReadPassword(int(os.Stdin.Fd())) }

// loginStdinFn returns the reader the sign-in method prompt reads from and
// whether it is an interactive terminal. Tests replace it.
var loginStdinFn = func() (io.Reader, bool) { return os.Stdin, term.IsTerminal(int(os.Stdin.Fd())) }

// maxMethodAttempts bounds how often the sign-in method prompt is shown.
const maxMethodAttempts = 3

func newLoginCmd() *cobra.Command {
	var useAppKey, useBrowser, noBrowser, useDevice bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Sign in to Flashduty",
		Long: `Sign in to Flashduty.

Login asks how to sign in:
  1) Browser sign-in: opens your browser to sign in with your Flashduty
     account (OAuth). If no browser opens, visit the printed URL in a browser
     on this machine: the sign-in returns to a local address (127.0.0.1) that
     only this machine can reach. Pass --no-browser to print the sign-in URL
     and wait for the callback without launching a browser automatically.
  2) Device code: prints a URL and a short code. Open the URL on any device
     where you are signed in to the Flashduty console (a laptop, a phone),
     check the code and approve. Use this over SSH, in a container, or
     anywhere without a browser; no key is typed or pasted.
  3) App Key: enter an App Key (console: My → APP Key).
--browser, --no-browser, --device, or --app-key picks the method without
asking. Without a terminal, login uses the device code unless a flag picks
another method; automation can set FLASHDUTY_APP_KEY instead of logging in.

Login saves the credential and the base URL to ~/.flashduty/config.yaml (mode
0600), replacing the credential saved before. A browser or device sign-in
refreshes its access token automatically; when that is no longer possible,
run 'flashduty login' again.

` + credentialPrecedence,
		Example: `  flashduty login
  flashduty login --browser
  flashduty login --no-browser
  flashduty login --device
  flashduty login --app-key
  flashduty login --base-url https://api.example.com`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Read()
			if err != nil {
				return err
			}
			if v := os.Getenv("FLASHDUTY_BASE_URL"); v != "" {
				cfg.BaseURL = v
			}
			if flagBaseURL != "" {
				cfg.BaseURL = flagBaseURL
			}

			method := methodAsk
			switch {
			case useAppKey:
				method = methodAppKey
			case useDevice:
				method = methodDevice
			case useBrowser || noBrowser:
				method = methodBrowser
			}
			if method == methodAsk {
				method, err = askLoginMethod(cmd)
				if err != nil {
					return err
				}
			}
			var client *flashduty.Client
			switch method {
			case methodAppKey:
				client, err = loginWithAppKey(cmd, cfg)
			case methodDevice:
				client, err = loginWithDevice(cmd, cfg)
			default:
				client, err = loginWithBrowser(cmd, cfg, noBrowser)
			}
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Second)
			defer cancel()
			id, err := resolveIdentity(ctx, client)
			if err != nil {
				return err
			}
			if err := config.Save(cfg); err != nil {
				return fmt.Errorf("failed to save config: %w", err)
			}

			w := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(w, "Logged in successfully.\n")
			printIdentity(w, id)
			if os.Getenv("FLASHDUTY_APP_KEY") != "" {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Note: FLASHDUTY_APP_KEY is set; commands use it instead of this login until you unset it.")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&useBrowser, "browser", false, "Sign in with a browser without asking")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "Print the sign-in URL instead of opening a browser")
	cmd.Flags().BoolVar(&useDevice, "device", false, "Sign in by approving a code on another device, without asking")
	cmd.Flags().BoolVar(&useAppKey, "app-key", false, "Sign in with an App Key typed at a prompt without asking")
	cmd.MarkFlagsMutuallyExclusive("browser", "app-key", "device")
	cmd.MarkFlagsMutuallyExclusive("no-browser", "app-key", "device")
	return cmd
}

// loginMethod is how login signs in.
type loginMethod int

const (
	methodAsk loginMethod = iota
	methodBrowser
	methodDevice
	methodAppKey
)

// askLoginMethod asks on stderr how to sign in. Empty input picks the
// browser. Without a terminal there is nobody to ask, and no browser to rely
// on, so it picks the device code: it needs nothing typed here.
func askLoginMethod(cmd *cobra.Command) (loginMethod, error) {
	in, isTerminal := loginStdinFn()
	if !isTerminal {
		return methodDevice, nil
	}
	w := cmd.ErrOrStderr()
	_, _ = fmt.Fprint(w, "How would you like to sign in?\n  1) Browser sign-in (opens a browser on this machine)\n  2) Device code (approve on another device; use this over SSH)\n  3) App Key\n")
	r := bufio.NewReader(in)
	for range maxMethodAttempts {
		_, _ = fmt.Fprint(w, "Choose 1, 2 or 3 [1]: ")
		line, err := r.ReadString('\n')
		if err != nil && (err != io.EOF || line == "") {
			_, _ = fmt.Fprintln(w)
			return methodAsk, fmt.Errorf("failed to read the sign-in method: %w", err)
		}
		switch strings.TrimSpace(line) {
		case "", "1":
			return methodBrowser, nil
		case "2":
			return methodDevice, nil
		case "3":
			return methodAppKey, nil
		}
		_, _ = fmt.Fprintf(w, "%q is not a choice.\n", strings.TrimSpace(line))
	}
	return methodAsk, fmt.Errorf("no valid sign-in method after %d attempts: enter 1, 2 or 3, or pass --browser, --device, or --app-key", maxMethodAttempts)
}

// loginWithAppKey prompts for an App Key and stores it in cfg, replacing a
// saved sign-in. It returns a client for verifying the key.
func loginWithAppKey(cmd *cobra.Command, cfg *config.Config) (*flashduty.Client, error) {
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Enter your Flashduty App Key: ")
	raw, err := readAppKeyFn()
	_, _ = fmt.Fprintln(cmd.ErrOrStderr())
	if err != nil {
		return nil, fmt.Errorf("failed to read app key: %w", err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("app key cannot be empty")
	}

	cfg.AppKey = string(raw)
	cfg.OAuth = nil
	return flashduty.NewClient(cfg.AppKey, clientOptions(cfg.BaseURL)...)
}

// loginWithBrowser signs in through the authorization server cfg.BaseURL
// advertises and stores the tokens in cfg, replacing a saved App Key. It
// returns a client for resolving the identity.
func loginWithBrowser(cmd *cobra.Command, cfg *config.Config, noBrowser bool) (*flashduty.Client, error) {
	ctx, cancel := context.WithTimeout(cmd.Context(), browserLoginTimeout)
	defer cancel()

	if !noBrowser {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "No browser on this host? Run 'flashduty login --device' instead.")
	}
	hc := signInHTTPClient()
	md, err := oauth.Discover(ctx, hc, cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	tok, err := oauth.Login(ctx, hc, md, func(authURL string) {
		if noBrowser {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Open this URL in a browser on this machine to sign in to Flashduty:\n\n  %s\n\nWaiting for the sign-in to finish...\n", authURL)
			return
		}
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Opening your browser to sign in to Flashduty. If it does not open, visit this URL in a browser on this machine:\n\n  %s\n\nWaiting for the sign-in to finish...\n", authURL)
		_ = openBrowserFn(authURL)
	})
	if err != nil {
		return nil, err
	}

	return saveSignIn(cfg, md, tok)
}

// loginWithDevice signs in with the device authorization grant: it prints
// the verification URL and user code, waits for the user to approve the
// request from any signed-in device, and stores the tokens in cfg exactly as
// a browser sign-in does.
func loginWithDevice(cmd *cobra.Command, cfg *config.Config) (*flashduty.Client, error) {
	hc := signInHTTPClient()
	md, err := oauth.Discover(cmd.Context(), hc, cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	da, err := oauth.StartDevice(cmd.Context(), hc, md)
	if err != nil {
		return nil, err
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "To sign in, open this URL on any device where you are signed in to Flashduty:\n\n  %s\n\nand enter the code:\n\n  %s\n\nWaiting for approval (the code expires in %d minutes)...\n",
		da.VerificationURI, da.UserCode, int(time.Until(da.Expiry).Round(time.Minute).Minutes()))
	tok, err := oauth.PollDevice(cmd.Context(), hc, md, da)
	if err != nil {
		return nil, err
	}
	return saveSignIn(cfg, md, tok)
}

// signInHTTPClient is the client for talking to the authorization server.
// It sends the CLI's User-Agent, which the device sign-in page shows the
// approving user as the program asking to sign in.
func signInHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, Transport: userAgentTransport{ua: cliUserAgent()}}
}

type userAgentTransport struct{ ua string }

func (t userAgentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("User-Agent", t.ua)
	return http.DefaultTransport.RoundTrip(r)
}

// saveSignIn stores an OAuth sign-in in cfg, replacing a saved App Key, and
// returns a client using it.
func saveSignIn(cfg *config.Config, md *oauth.Metadata, tok *oauth.Token) (*flashduty.Client, error) {
	cfg.AppKey = ""
	cfg.OAuth = &config.OAuth{
		BaseURL:       cfg.BaseURL,
		TokenEndpoint: md.TokenEndpoint,
		AccessToken:   tok.AccessToken,
		RefreshToken:  tok.RefreshToken,
		Expiry:        tok.Expiry,
	}
	return flashduty.NewClientWithAccessToken(tok.AccessToken, clientOptions(cfg.BaseURL)...)
}

// openBrowser asks the desktop to open rawURL. It does not wait for the
// browser. Only http(s) URLs are opened: the desktop openers also launch files
// and custom-scheme handlers.
func openBrowser(rawURL string) error {
	if u, err := url.Parse(rawURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("refusing to open %q: not an http(s) URL", rawURL)
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", rawURL)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		c = exec.Command("xdg-open", rawURL)
	}
	return c.Start()
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the saved credential",
		Long: `Remove the credential saved by 'flashduty login' from ~/.flashduty/config.yaml.
The base URL stays. The saved tokens are deleted from this machine; they are
not revoked on the server, where the access token lapses within an hour.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Read()
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if cfg.AppKey == "" && cfg.OAuth == nil {
				_, _ = fmt.Fprintln(w, "No saved credential.")
			} else {
				cfg.AppKey = ""
				cfg.OAuth = nil
				if err := config.Save(cfg); err != nil {
					return err
				}
				_, _ = fmt.Fprintf(w, "Logged out: removed the saved credential from %s.\n", config.ConfigPath())
			}
			if os.Getenv("FLASHDUTY_APP_KEY") != "" {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Note: FLASHDUTY_APP_KEY is still set; commands keep using it.")
			}
			return nil
		},
	}
}
