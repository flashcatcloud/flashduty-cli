package main

import "testing"

func TestPageBaseOf(t *testing.T) {
	cases := []struct {
		wire   string
		schema map[string]any
		want   string
	}{
		{"p", map[string]any{"type": "integer", "default": float64(1)}, "pageOne"},
		{"page", map[string]any{"type": "integer", "default": float64(0)}, "pageZero"},
		{"p", map[string]any{"type": "integer"}, "pageUnknown"},
		// A RUM heatmap's page is the app page the heatmap is about, not a page number.
		{"page", map[string]any{"type": "string"}, ""},
		{"limit", map[string]any{"type": "integer", "default": float64(20)}, ""},
	}
	for _, c := range cases {
		if got := pageBaseOf(c.wire, c.schema); got != c.want {
			t.Errorf("pageBaseOf(%q, %v) = %q, want %q", c.wire, c.schema, got, c.want)
		}
	}
}
