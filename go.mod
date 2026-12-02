module github.com/flashcatcloud/flashduty-cli

go 1.26.0

require (
	github.com/flashcatcloud/go-flashduty v0.22.1
	github.com/mattn/go-runewidth v0.0.31
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
	github.com/toon-format/toon-go v0.1.0
	golang.org/x/term v0.48.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/clipperhouse/uax29/v2 v2.2.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

// TODO(post-sdk-merge): remove this local replace and bump go-flashduty to the
// released tag/commit once go-flashduty feat/incident-card-footers merges.
replace github.com/flashcatcloud/go-flashduty => ../icf-sdk
