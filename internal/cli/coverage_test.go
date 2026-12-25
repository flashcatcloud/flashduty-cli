package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// specOpMeta is the slice of an operation the coverage tests reason about.
type specOpMeta struct {
	id        string
	path      string
	streaming bool // 200 body is application/x-ndjson with no JSON variant
}

var curatedOperationIDs = map[string]bool{
	// Uses a path parameter plus bearer trigger token instead of the app_key
	// generated command runtime. Served by a hand-written path command.
	"automation-trigger-write-fire": true,
	// Multipart/form-data file uploads cannot be assembled from --data/flags;
	// both are served by curated commands built on the hand-written SDK
	// upload methods (see upload.go).
	"mapping-data-write-upload": true,
	"skill-write-upload":        true,
	// Returns a user's file verbatim (any type and size), served by the
	// hand-written SDK Artifacts.Download and curated commands (see
	// artifact_download.go).
	"artifact-read-stream": true,
	// Path parameter plus X-DSID header; the response is also the data
	// source's native (non-enveloped) payload. Served by a curated command
	// built on the hand-written SDK method (see monit_prometheus_label_values.go).
	"monit-prometheus-read-label-values": true,
	// Native Prometheus HTTP API endpoints under /o11y/api/v1/* return
	// Prometheus's own envelope and are served by curated commands built on
	// hand-written SDK methods (see o11y_prometheus.go).
	"o11y-metric-promql-read-buildinfo":       true,
	"o11y-metric-promql-read-label-values":    true,
	"o11y-metric-promql-read-labels":          true,
	"o11y-metric-promql-read-metadata":        true,
	"o11y-metric-promql-read-query":           true,
	"o11y-metric-promql-read-query-exemplars": true,
	"o11y-metric-promql-read-query-range":     true,
	"o11y-metric-promql-read-series":          true,
}

// loadSpecOps reads every public GET/POST operation from the openapi spec
// shipped in the linked go-flashduty module — the same spec cligen generates
// against — recording each op's id, path, and whether its 200 response is an
// ndjson stream. Streaming ops are served by curated commands (the generated
// typed-response template cannot model an io.ReadCloser), so the
// generator-coverage check excludes them. Bounded binary downloads (csv,
// octet-stream) are NOT streams: the generated command streams Response.Raw.
func loadSpecOps(t *testing.T) []specOpMeta {
	t.Helper()
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/flashcatcloud/go-flashduty").Output()
	if err != nil {
		t.Fatalf("locate go-flashduty module: %v", err)
	}
	specPath := filepath.Join(strings.TrimSpace(string(out)), "openapi", "openapi.en.json")
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatalf("read spec: %v", err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			OperationID string   `json:"operationId"`
			Tags        []string `json:"tags"`
			Responses   map[string]struct {
				Content map[string]json.RawMessage `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatalf("parse spec: %v", err)
	}
	var ops []specOpMeta
	for path, methods := range spec.Paths {
		for verb, op := range methods {
			v := strings.ToUpper(verb)
			if v != "GET" && v != "POST" {
				continue
			}
			if op.OperationID == "" || len(op.Tags) == 0 {
				continue
			}
			streaming := false
			if resp, ok := op.Responses["200"]; ok && len(resp.Content) > 0 {
				_, hasJSON := resp.Content["application/json"]
				_, hasNDJSON := resp.Content["application/x-ndjson"]
				streaming = !hasJSON && hasNDJSON
			}
			ops = append(ops, specOpMeta{id: op.OperationID, path: path, streaming: streaming})
		}
	}
	return ops
}

// pathCommand derives the path-is-king command for an API path: the first
// segment is the group, the remaining segments hyphen-join into the verb. This
// is openapi.CommandPath (what cligen names generated commands by) except that
// a {param} segment stays verbatim, as the curated path-parameter commands
// spell it (monit prometheus-api-v1-label-{label_name}-values).
func pathCommand(apiPath string) string {
	var segs []string
	for _, s := range strings.Split(apiPath, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	if len(segs) == 0 {
		return ""
	}
	if len(segs) == 1 {
		return segs[0]
	}
	return segs[0] + " " + strings.Join(segs[1:], "-")
}

// leafCommandPaths walks the real rootCmd (built by init()) and returns the set
// of every command path a user can invoke, minus the "flashduty " root prefix.
func leafCommandPaths() map[string]bool {
	set := map[string]bool{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			path := strings.TrimPrefix(sub.CommandPath(), "flashduty ")
			set[path] = true
			walk(sub)
		}
	}
	walk(rootCmd)
	return set
}

// TestEveryOperationHasPathCommand is the core invariant of the path-is-king
// command tree: every public operation in the spec is reachable at the command
// derived mechanically from its API path (group = first segment, verb = the
// rest hyphen-joined). An agent that knows only the API path can always invoke
// the operation without guessing — generated commands provide the path-name and
// curated commands win the exact name when they already own it.
func TestEveryOperationHasPathCommand(t *testing.T) {
	specPaths := map[string]string{}
	for _, op := range loadSpecOps(t) {
		specPaths[op.id] = op.path
	}
	leaves := leafCommandPaths()
	var missing []string
	for _, apiPath := range specPaths {
		cmd := pathCommand(apiPath)
		if !leaves[cmd] {
			missing = append(missing, cmd+"  (<= "+apiPath+")")
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d operations have no command at their path-name:\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}
	t.Logf("path-is-king: all %d operations reachable at their path-name", len(specPaths))
}

// TestGeneratorTargetsFullSpec asserts the generator emitted a command for every
// non-streaming spec operation (no gaps, no phantom manifest entries from a
// stale run). Streaming ops (200 body is application/x-ndjson) are deliberately
// excluded from generation — they cannot be modeled by the typed-response
// template and are served by curated commands instead — so the manifest must NOT
// contain them and they are not required to be generated. A small number of
// non-streaming operations can also be curated when the generated app_key
// runtime cannot model their auth, path, or multipart-body shape.
func TestGeneratorTargetsFullSpec(t *testing.T) {
	ops := loadSpecOps(t)
	streaming := map[string]bool{}
	curated := map[string]bool{}
	wantGenerated := map[string]bool{}
	for _, op := range ops {
		if op.streaming {
			streaming[op.id] = true
			continue
		}
		if curatedOperationIDs[op.id] {
			curated[op.id] = true
			continue
		}
		wantGenerated[op.id] = true
	}

	gen := map[string]bool{}
	for _, id := range generatedOpIDs {
		gen[id] = true
		switch {
		case streaming[id]:
			t.Errorf("manifest op %q is streaming and must not be generated (curated only)", id)
		case curated[id]:
			t.Errorf("manifest op %q is curated and must not be generated", id)
		case !wantGenerated[id]:
			t.Errorf("manifest op %q is not in the current spec (regenerate cligen)", id)
		}
	}
	for id := range wantGenerated {
		if !gen[id] {
			t.Errorf("op %q has no generated command (regenerate cligen)", id)
		}
	}
	t.Logf("generator targets %d/%d non-streaming spec operations (%d streaming, %d curated)",
		len(gen), len(wantGenerated), len(streaming), len(curated))
}
