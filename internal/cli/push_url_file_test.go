package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/flashcatcloud/go-flashduty"
)

const (
	testPushKey = "fixture-push-key"
	testPushURL = "https://api.example.test/event/push/alert/prometheus?integration_key=" + testPushKey
)

func TestGenWritePushURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "push_url")
	out := &flashduty.IntegrationDetail{IntegrationKey: testPushKey, PushURL: testPushURL}
	if err := genWritePushURL(out, path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != testPushURL {
		t.Fatalf("file = %q, want the push address", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no POSIX mode bits; config_test.go skips the same check there.
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Fatalf("mode = %o, want 600", perm)
	}
	if out.IntegrationKey != maskedSecret || strings.Contains(out.PushURL, testPushKey) {
		t.Fatalf("secret still printed: key=%q push_url=%q", out.IntegrationKey, out.PushURL)
	}
	if out.PushURL != strings.ReplaceAll(testPushURL, testPushKey, maskedSecret) {
		t.Fatalf("push_url = %q, want the address with the key masked", out.PushURL)
	}
}

func TestGenWritePushURLMasksWholeAddressWhenKeyIsNotFoundInIt(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
	}{
		{"no key in response", ""},
		{"key encoded differently in the address", "fixture push/key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "push_url")
			address := "https://api.example.test/event/push/alert/prometheus?integration_key=fixture+push%2Fkey"
			out := &flashduty.IntegrationDetail{IntegrationKey: tc.key, PushURL: address}
			if err := genWritePushURL(out, path); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != address {
				t.Fatalf("file = %q, want the push address", got)
			}
			if out.PushURL != maskedSecret {
				t.Fatalf("push_url = %q, want it fully masked", out.PushURL)
			}
			if tc.key != "" && out.IntegrationKey != maskedSecret {
				t.Fatalf("integration_key = %q, want it masked", out.IntegrationKey)
			}
		})
	}
}

func TestGenWritePushURLNarrowsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "push_url")
	if err := os.WriteFile(path, []byte("old content that is longer than the new one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := genWritePushURL(&flashduty.ChannelIntegrationItem{IntegrationKey: testPushKey, PushURL: testPushURL}, path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) || string(got) != testPushURL {
		t.Fatalf("mode = %o, content = %q", info.Mode().Perm(), got)
	}
}

func TestGenWritePushURLWithoutFlagLeavesOutputAlone(t *testing.T) {
	out := &flashduty.IntegrationDetail{IntegrationKey: testPushKey, PushURL: testPushURL}
	if err := genWritePushURL(out, ""); err != nil {
		t.Fatal(err)
	}
	if out.IntegrationKey != testPushKey || out.PushURL != testPushURL {
		t.Fatalf("output changed without the flag: %#v", out)
	}
}

func TestGenWritePushURLRejectsIntegrationWithoutPushAddress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "push_url")
	err := genWritePushURL(&flashduty.IntegrationDetail{IntegrationKey: testPushKey}, path)
	if err == nil || !strings.Contains(err.Error(), "no push address") {
		t.Fatalf("err = %v, want a no-push-address error", err)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("file was created for an integration without a push address")
	}
}

func TestPushURLFileFlagOnIntegrationCommands(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"shared info", []string{"integration", "info", "10001"}},
		{"dedicated info", []string{"channel", "integration-info", "10001"}},
		{"shared create", []string{"integration", "create", "--plugin-type", "prometheus.alert"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saveAndResetGlobals(t)
			stub := newGFStub(t)
			stub.data = map[string]any{"integration_id": 10001, "integration_key": testPushKey, "push_url": testPushURL}
			path := filepath.Join(t.TempDir(), "push_url")
			out, err := execCommand(append(tc.args, "--json", "--push-url-file", path)...)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, testPushKey) {
				t.Fatalf("output leaks the integration key: %s", out)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != testPushURL {
				t.Fatalf("file = %q", got)
			}
		})
	}
}
