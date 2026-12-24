package cli

import (
	"testing"

	"github.com/spf13/cobra"
)

// TestPageImpliesLimit walks the full command tree and asserts that any
// command exposing a --page flag also exposes --limit. Agents transfer flag
// knowledge across command groups; a paginated list without --limit forces
// trial-and-error round-trips (seen in prod: `member list --limit` failing
// with "unknown flag"). A string --page names a page of the monitored app
// (RUM heatmaps), not a page number, and is not checked.
func TestPageImpliesLimit(t *testing.T) {
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		page := cmd.Flags().Lookup("page")
		if page != nil && page.Value.Type() != "string" && cmd.Flags().Lookup("limit") == nil {
			t.Errorf("%s registers --page but not --limit", cmd.CommandPath())
		}
		for _, sub := range cmd.Commands() {
			walk(sub)
		}
	}
	walk(rootCmd)
}
