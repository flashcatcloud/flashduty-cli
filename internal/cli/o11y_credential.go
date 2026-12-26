package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
	"github.com/flashcatcloud/flashduty-cli/internal/oauth"
)

const (
	defaultWriteKeyEnvVar = "FLASHDUTY_O11Y_WRITE_KEY"
	defaultWriteKeyK8sKey = "write-key"
)

var validEnvVarRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// applyK8sSecretFn applies a Kubernetes Secret manifest provided on stdin.
// Replaced in unit tests.
var applyK8sSecretFn = applyK8sSecretWithKubectl

// o11yWriteKeyHTTPClientFn returns the HTTP client used for device write-key
// issuance. Replaced in unit tests.
var o11yWriteKeyHTTPClientFn = func(cred *credential) *http.Client {
	base := http.RoundTripper(userAgentTransport{ua: cliUserAgent()})
	if cred != nil && cred.Kind == credOAuth && cred.oauth != nil {
		base = oauth.NewTransport(*cred.oauth, base)
	}
	return &http.Client{Timeout: 30 * time.Second, Transport: base}
}

func attachO11yCredential(root *cobra.Command) {
	o11yGroup := genGroup(root, "o11y", "Observability API")
	credGroup := genGroup(o11yGroup, "credential", "Observability write credentials")
	genAddLeaf(credGroup, newO11yCredentialRequestCmd())
}

func newO11yCredentialRequestCmd() *cobra.Command {
	var (
		name      string
		writeEnv  string
		envVar    string
		k8sSecret string
		k8sKey    string
	)

	cmd := &cobra.Command{
		Use:   "request",
		Short: "Request a human-approved Observability write key and store it safely",
		Long: `Request a new Observability write key through a human-approved device flow.

The command starts a scoped device authorization request using your current
CLI login, prints a verification URL and short code for a signed-in member to
approve in the Flashduty console, then creates the write credential and stores
its secret directly in the requested destination.

The plaintext secret is never printed to stdout or stderr. You must specify
exactly one destination:
  - --write-env <file>: writes <env-var>=<secret> to a mode 0600 file
  - --k8s-secret <[namespace/]name>: applies an Opaque Kubernetes Secret via
    'kubectl apply -f -' over stdin`,
		Example: `  flashduty o11y credential request --name prod-collector --write-env /etc/o11y/write-key.env
  flashduty o11y credential request --name k8s-cluster-a --k8s-secret observability/flashduty-write-key`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runO11yCredentialRequest(cmd, o11yCredentialRequestOpts{
				Name:      name,
				WriteEnv:  writeEnv,
				EnvVar:    envVar,
				K8sSecret: k8sSecret,
				K8sKey:    k8sKey,
			})
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Name for the new Observability write credential (required)")
	cmd.Flags().StringVar(&writeEnv, "write-env", "", "Path to a mode 0600 env file to write the secret into")
	cmd.Flags().StringVar(&envVar, "env-var", defaultWriteKeyEnvVar, "Environment variable name used with --write-env")
	cmd.Flags().StringVar(&k8sSecret, "k8s-secret", "", "Kubernetes Secret target as <namespace>/<name> or <name>")
	cmd.Flags().StringVar(&k8sKey, "k8s-key", defaultWriteKeyK8sKey, "Secret data key name used with --k8s-secret")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

type o11yCredentialRequestOpts struct {
	Name      string
	WriteEnv  string
	EnvVar    string
	K8sSecret string
	K8sKey    string
}

type o11yCredentialResult struct {
	CredentialID string `json:"credential_id"`
	Name         string `json:"name"`
	Prefix       string `json:"prefix"`
	Destination  string `json:"destination"`
}

func runO11yCredentialRequest(cmd *cobra.Command, opts o11yCredentialRequestOpts) error {
	opts.Name = strings.TrimSpace(opts.Name)
	opts.WriteEnv = strings.TrimSpace(opts.WriteEnv)
	opts.K8sSecret = strings.TrimSpace(opts.K8sSecret)
	if opts.EnvVar == "" {
		opts.EnvVar = defaultWriteKeyEnvVar
	}
	if opts.K8sKey == "" {
		opts.K8sKey = defaultWriteKeyK8sKey
	}

	if opts.Name == "" {
		return errors.New("--name is required")
	}
	if (opts.WriteEnv == "") == (opts.K8sSecret == "") {
		return errors.New("specify exactly one of --write-env or --k8s-secret")
	}
	if opts.WriteEnv != "" && !validEnvVarRe.MatchString(opts.EnvVar) {
		return fmt.Errorf("invalid --env-var %q: must match [A-Za-z_][A-Za-z0-9_]*", opts.EnvVar)
	}
	var k8sNamespace, k8sName string
	if opts.K8sSecret != "" {
		var err error
		k8sNamespace, k8sName, err = parseK8sSecretTarget(opts.K8sSecret)
		if err != nil {
			return err
		}
		if strings.ContainsAny(opts.K8sKey, " \t\r\n/") || opts.K8sKey == "" {
			return fmt.Errorf("invalid --k8s-key %q", opts.K8sKey)
		}
	}

	if _, err := resolveOutputFormat(); err != nil {
		return err
	}

	cred, err := resolveCredential()
	if err != nil {
		return err
	}
	if cred.Kind == credBroker {
		return errors.New("requesting a write key requires a direct CLI login ('flashduty login') or App Key")
	}
	baseURL := cred.baseURL
	if baseURL == "" {
		baseURL = config.DefaultBaseURL
	}

	ctx := cmdContext(cmd)
	hc := o11yWriteKeyHTTPClientFn(cred)
	md, err := oauth.Discover(ctx, hc, baseURL)
	if err != nil {
		return err
	}

	reqOpts := oauth.DeviceRequestOptions{
		Scope:          oauth.DeviceScopeO11yWriteKey,
		CredentialName: opts.Name,
	}
	switch cred.Kind {
	case credOAuth:
		reqOpts.AuthHeader = "Bearer " + cred.oauth.AccessToken
	case credAppKey:
		reqOpts.AppKey = cred.appKey
	}

	da, err := oauth.StartDeviceWithOptions(ctx, hc, md, reqOpts)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(
		cmd.ErrOrStderr(),
		"To approve creating Observability write key %q, open this URL on any device where you are signed in to Flashduty:\n\n  %s\n\nand enter the code:\n\n  %s\n\nWaiting for approval (the code expires in %d minutes)...\n",
		opts.Name,
		da.VerificationURI,
		da.UserCode,
		max(1, int(time.Until(da.Expiry).Round(time.Minute).Minutes())),
	)

	tok, err := oauth.PollDevice(ctx, hc, md, da)
	if err != nil {
		return err
	}

	created, err := createO11yWriteCredential(ctx, hc, baseURL, tok.AccessToken, opts.Name)
	if err != nil {
		return err
	}
	if created.Secret == "" {
		return errors.New("server response did not include a write key secret")
	}

	var dest string
	if opts.WriteEnv != "" {
		if err := writeSecretEnvFile(opts.WriteEnv, opts.EnvVar, created.Secret); err != nil {
			return err
		}
		dest = fmt.Sprintf("env:%s (%s)", opts.WriteEnv, opts.EnvVar)
	} else {
		if err := applyK8sSecretFn(ctx, k8sNamespace, k8sName, opts.K8sKey, created.Secret); err != nil {
			return err
		}
		if k8sNamespace != "" {
			dest = fmt.Sprintf("k8s:%s/%s (%s)", k8sNamespace, k8sName, opts.K8sKey)
		} else {
			dest = fmt.Sprintf("k8s:%s (%s)", k8sName, opts.K8sKey)
		}
	}

	res := o11yCredentialResult{
		CredentialID: created.CredentialID,
		Name:         created.Name,
		Prefix:       created.Prefix,
		Destination:  dest,
	}
	if currentOutputFormat().Structured() {
		out, err := marshalStructured(res)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), string(out))
		return nil
	}
	_, _ = fmt.Fprintf(
		cmd.OutOrStdout(),
		"Write key stored safely (secret not printed).\n  Credential ID: %s\n  Name:          %s\n  Prefix:        %s\n  Destination:   %s\n",
		res.CredentialID, res.Name, res.Prefix, res.Destination,
	)
	return nil
}

type createdWriteCredential struct {
	CredentialID string `json:"credential_id"`
	Name         string `json:"name"`
	Prefix       string `json:"prefix"`
	Secret       string `json:"secret"`
}

func createO11yWriteCredential(ctx context.Context, hc *http.Client, baseURL, accessToken, name string) (*createdWriteCredential, error) {
	payload, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/o11y/credential/create"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("create write credential: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, fmt.Errorf("create write credential: read response: %w", err)
	}
	var env struct {
		Data  *createdWriteCredential `json:"data"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("create write credential: HTTP %d", resp.StatusCode)
	}
	if env.Error != nil {
		return nil, fmt.Errorf("create write credential: %s (%s)", env.Error.Message, env.Error.Code)
	}
	if resp.StatusCode != http.StatusOK || env.Data == nil {
		return nil, fmt.Errorf("create write credential: HTTP %d", resp.StatusCode)
	}
	return env.Data, nil
}

func writeSecretEnvFile(path, key, secret string) error {
	if strings.ContainsAny(secret, "\r\n") {
		return errors.New("write key contains invalid newline characters")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}

	var lines []string
	if existing, err := os.ReadFile(path); err == nil {
		for _, line := range strings.Split(strings.TrimRight(string(existing), "\n"), "\n") {
			if line == "" && len(lines) == 0 && len(existing) == 0 {
				continue
			}
			lines = append(lines, line)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s: %w", path, err)
	}

	prefix := key + "="
	entry := prefix + secret
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, entry)
	}
	content := strings.Join(lines, "\n") + "\n"

	tmp, err := os.CreateTemp(dir, ".flashduty-write-key-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename %s: %w", path, err)
	}
	cleanup = false
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	return nil
}

func parseK8sSecretTarget(raw string) (namespace, name string, err error) {
	parts := strings.Split(raw, "/")
	switch len(parts) {
	case 1:
		name = strings.TrimSpace(parts[0])
	case 2:
		namespace = strings.TrimSpace(parts[0])
		name = strings.TrimSpace(parts[1])
		if namespace == "" {
			return "", "", fmt.Errorf("invalid --k8s-secret %q: empty namespace", raw)
		}
	default:
		return "", "", fmt.Errorf("invalid --k8s-secret %q: want <namespace>/<name> or <name>", raw)
	}
	if name == "" || strings.ContainsAny(namespace+name, " \t\r\n") {
		return "", "", fmt.Errorf("invalid --k8s-secret %q: want <namespace>/<name> or <name>", raw)
	}
	return namespace, name, nil
}

func buildK8sSecretManifest(namespace, name, key, secret string) ([]byte, error) {
	meta := map[string]any{"name": name}
	if namespace != "" {
		meta["namespace"] = namespace
	}
	manifest := map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"type":       "Opaque",
		"metadata":   meta,
		"stringData": map[string]string{key: secret},
	}
	return json.Marshal(manifest)
}

func applyK8sSecretWithKubectl(ctx context.Context, namespace, name, key, secret string) error {
	manifest, err := buildK8sSecretManifest(namespace, name, key, secret)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "kubectl", "apply", "-f", "-")
	cmd.Stdin = bytes.NewReader(manifest)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(strings.ReplaceAll(stderr.String(), secret, "[REDACTED]"))
		if msg != "" {
			return fmt.Errorf("kubectl apply failed: %s", msg)
		}
		return fmt.Errorf("kubectl apply failed: %w", err)
	}
	return nil
}
