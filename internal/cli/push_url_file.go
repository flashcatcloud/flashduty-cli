package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
)

const maskedSecret = "******"

// genWritePushURL writes out's push address to path and masks the secret in out,
// so the key lands only in the file. out is the SDK response (a pointer to a
// struct with string fields PushURL and, optionally, IntegrationKey). An empty
// path is a no-op.
func genWritePushURL(out any, path string) error {
	if path == "" {
		return nil
	}
	v := reflect.ValueOf(out)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return errors.New("--push-url-file: response has no push address")
	}
	push := v.Elem().FieldByName("PushURL")
	if !push.IsValid() || push.Kind() != reflect.String {
		return errors.New("--push-url-file: response has no push address")
	}
	pushURL := push.String()
	if pushURL == "" {
		return errors.New("--push-url-file: this integration has no push address (it does not receive pushed events)")
	}
	if err := writeSecretFile(path, pushURL); err != nil {
		return fmt.Errorf("--push-url-file: %w", err)
	}

	key := v.Elem().FieldByName("IntegrationKey")
	if key.IsValid() && key.Kind() == reflect.String && key.CanSet() {
		if k := key.String(); k != "" {
			pushURL = strings.ReplaceAll(pushURL, k, maskedSecret)
			key.SetString(maskedSecret)
		}
	}
	if push.CanSet() {
		push.SetString(pushURL)
	}
	return nil
}

// writeSecretFile writes content to path readable only by the owner. An existing
// file is truncated and narrowed to 0600 before the secret is written.
func writeSecretFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
