package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/flashcatcloud/go-flashduty"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	toon "github.com/toon-format/toon-go"
	"golang.org/x/term"

	"github.com/flashcatcloud/flashduty-cli/internal/config"
	"github.com/flashcatcloud/flashduty-cli/internal/oauth"
	"github.com/flashcatcloud/flashduty-cli/internal/output"
	"github.com/flashcatcloud/flashduty-cli/internal/update"
)

// newClientFn creates the go-flashduty client used by all commands.
// Override in tests to inject a stub server.
var newClientFn = defaultNewClient

var (
	flagJSON         bool
	flagNoTrunc      bool
	flagAppKey       string
	flagBaseURL      string
	flagOutputFormat string
	flagFields       string
)

var (
	updateNotice         *update.CheckResult
	updateCheckWarning   string
	isTerminalFn         = term.IsTerminal
	checkForUpdateAutoFn = update.CheckForUpdateAuto
)

var rootCmd = &cobra.Command{
	Use:           "flashduty",
	Short:         "Flashduty CLI - incident management from your terminal",
	Long:          "Flashduty CLI - incident management from your terminal.\n\nGet started by running 'flashduty login' to authenticate.",
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
		// Commands carrying ownsOutputFormat resolve --output-format against
		// their own value set (e.g. session commands accept jsonl, which the
		// global table|json|toon enum rejects). Skip the strict global check
		// for them; they validate in their own RunE. Every other command still
		// fails fast here on a bad --output-format.
		if cmd.Annotations[ownsOutputFormat] != "true" {
			if _, err := resolveOutputFormat(); err != nil {
				return err
			}
		}
		updateNotice = nil
		updateCheckWarning = ""
		fieldsApplied = false
		if cmd.CommandPath() == cmd.Root().Name()+" update" {
			return nil
		}
		if update.IsManagedByRunner() {
			return nil
		}
		if !isTerminalFn(int(os.Stderr.Fd())) {
			return nil
		}
		if update.ShouldCheck(versionStr) {
			result, err := checkForUpdateAutoFn(versionStr)
			if err != nil {
				if update.IsTimeout(err) {
					updateCheckWarning = "auto update check timeout, please run '" + cmd.Root().Name() + " update --check' manually"
				} else {
					updateNotice = update.StateHasUpdate(versionStr)
				}
				return nil
			}
			if result.UpdateAvailable {
				updateNotice = result
			}
			return nil
		}
		updateNotice = update.StateHasUpdate(versionStr)
		return nil
	},
	PersistentPostRun: func(cmd *cobra.Command, _ []string) {
		noteFieldsNotApplied(cmd)
		if updateCheckWarning != "" {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "\n%s\n", updateCheckWarning)
		}
		if updateNotice != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "\nA new version of %s is available: v%s -> %s\n",
				cmd.Root().Name(), update.StripV(updateNotice.CurrentVersion), updateNotice.LatestVersion)
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "To update, run: %s update\n", cmd.Root().Name())
		}
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&flagJSON, "json", false, "Output as JSON (alias for --output-format json)")
	rootCmd.PersistentFlags().StringVar(&flagOutputFormat, "output-format", "", "Output format: table (default), json, or toon (compact, fewer tokens)")
	rootCmd.PersistentFlags().BoolVar(&flagNoTrunc, "no-trunc", false, "Do not truncate table output")
	rootCmd.PersistentFlags().StringVar(&flagAppKey, "app-key", "", "Override app key")
	rootCmd.PersistentFlags().StringVar(&flagBaseURL, "base-url", "", "Override base URL")
	rootCmd.PersistentFlags().StringVar(&flagFields, globalFieldsFlag, "", "Comma-separated top-level fields to keep in json/toon output (per row of a list, or of a single record); ignored in table mode")
	_ = rootCmd.PersistentFlags().MarkHidden("app-key")
	registerEnumFlag(rootCmd, "output-format", "table", "json", "toon")
	rootCmd.SetFlagErrorFunc(flagErrorWithCandidates)
	// --version prints the same line as the version command.
	rootCmd.SetVersionTemplate("flashduty version {{.Version}}\n")
	setRootVersion()

	rootCmd.AddCommand(newVersionCmd())
	rootCmd.AddCommand(newLoginCmd())
	rootCmd.AddCommand(newLogoutCmd())
	rootCmd.AddCommand(newConfigCmd())
	rootCmd.AddCommand(newIncidentCmd())
	rootCmd.AddCommand(newChangeCmd())
	// member is served by the generated command group (member list now exposes
	// --query/--role-id/--orderby/--asc and the full member API surface).
	rootCmd.AddCommand(newTeamCmd())
	rootCmd.AddCommand(newChannelCmd())
	rootCmd.AddCommand(newFieldCmd())
	rootCmd.AddCommand(newTemplateCmd())

	// Phase 1
	rootCmd.AddCommand(newAlertCmd())
	rootCmd.AddCommand(newAlertEventCmd())

	// Phase 2
	rootCmd.AddCommand(newOncallCmd())

	// Phase 3
	rootCmd.AddCommand(newInsightCmd())
	rootCmd.AddCommand(newAuditCmd())

	rootCmd.AddCommand(newWhoamiCmd())
	rootCmd.AddCommand(newUpdateCmd())

	// AI agent sessions (list + transcript export).
	rootCmd.AddCommand(newSessionCmd())
	rootCmd.AddCommand(newAutomationCmd())

	// Diagnostics entry points (value-add over the raw API).
	rootCmd.AddCommand(newMonitQueryCmd())

	// Hidden command-tree oracle for the skill-card tooling (internal/skilldoc).
	rootCmd.AddCommand(newDumpCommandsCmd())

	// Generated commands (full OpenAPI coverage). Registered AFTER curated
	// commands so curated leaves win on any name conflict (see genAddLeaf).
	registerGenerated(rootCmd)

	// session/export is a streaming op excluded from the generated tree; attach
	// its path-is-king leaf to the (now-existing) generated `safari` group so the
	// operation stays reachable at safari session-export.
	attachSafariSessionExport(rootCmd)
	attachSafariArtifactDownload(rootCmd)
	attachSafariAutomationTriggerFire(rootCmd)

	// monit-prometheus-read-label-values carries a path parameter, so it is
	// excluded from generation; attach its curated leaf to the generated
	// `monit` group so the operation stays reachable at its path-name.
	attachMonitPrometheusLabelValues(rootCmd)

	// Observability Prometheus-compatible /o11y/api/v1/* endpoints return native
	// Prometheus JSON payloads and are served by hand-written SDK methods.
	attachO11yPrometheus(rootCmd)
	attachO11yCredential(rootCmd)

	// Multipart uploads are excluded from generation (non-JSON request body);
	// attach their curated leaves to the generated path groups.
	attachEnrichmentMappingDataUpload(rootCmd)
	attachSafariSkillUpload(rootCmd)

	// Curated AI SRE chat commands (message/subscribe are not generated).
	attachSafariChat(rootCmd)

	// Curated IM self-chat list commands (Auth: service, excluded from public OpenAPI).
	attachDatasourceSelfChats(rootCmd)
}

// Execute runs the root command as name, the command word the binary was
// invoked as. Help and error text is authored with the canonical "flashduty";
// under any other name the tree's text and the returned error are rewritten
// to it, and cobra derives completion scripts from the root's name.
func Execute(name string) error {
	if name == rootCmd.Name() {
		return executeArgs(os.Args[1:])
	}
	renameCommandText(rootCmd, name)
	rootCmd.Use = name
	if err := executeArgs(os.Args[1:]); err != nil {
		return errors.New(renameCLI(err.Error(), name))
	}
	return nil
}

// executeArgs runs the command tree on args, rejecting an unknown subcommand
// before cobra dispatch (see rejectUnknownSubcommand).
func executeArgs(args []string) error {
	if err := rejectUnknownSubcommand(rootCmd, args); err != nil {
		return err
	}
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

// renameCommandText rewrites the CLI name in cmd's help text and flag usages,
// recursively.
func renameCommandText(cmd *cobra.Command, name string) {
	cmd.Short = renameCLI(cmd.Short, name)
	cmd.Long = renameCLI(cmd.Long, name)
	cmd.Example = renameCLI(cmd.Example, name)
	rename := func(f *pflag.Flag) { f.Usage = renameCLI(f.Usage, name) }
	cmd.Flags().VisitAll(rename)
	cmd.PersistentFlags().VisitAll(rename)
	for _, c := range cmd.Commands() {
		renameCommandText(c, name)
	}
}

// cliWord matches "flashduty" used as a command word: followed by a space, and
// not part of a path, domain or longer identifier ("go-flashduty",
// "~/.flashduty"). Every match contains cliWordLiteral.
var cliWord = regexp.MustCompile(`(^|[^\w./~-])flashduty `)

// cliWordLiteral is the fixed text every cliWord match contains.
const cliWordLiteral = "flashduty "

// renameCLI replaces every command-word "flashduty" in s with name.
//
// Text without cliWordLiteral cannot match, so it is returned as is. Running
// under another name renames the whole command tree at startup, about 2MB of
// help text of which only a few hundred strings mention the CLI; scanning all
// of it with the regex cost tens of milliseconds per invocation.
func renameCLI(s, name string) string {
	if !strings.Contains(s, cliWordLiteral) {
		return s
	}
	return cliWord.ReplaceAllString(s, "${1}"+strings.ReplaceAll(name, "$", "$$")+" ")
}

// newClient creates a go-flashduty client using the current factory.
func newClient() (*flashduty.Client, error) {
	return newClientFn()
}

// defaultNewClient creates a real go-flashduty client for the credential
// resolveCredential picks. In broker mode (FLASHDUTY_CRED_FD set — runner-injected),
// it routes all egress over the inherited control fd and sends a sentinel app_key
// the broker overwrites with the real per-person key. A saved OAuth sign-in
// goes through an oauth.Transport, which keeps its access token fresh.
func defaultNewClient() (*flashduty.Client, error) {
	cred, err := resolveCredential()
	if err != nil {
		return nil, err
	}
	opts := clientOptions(cred.baseURL)

	switch cred.Kind {
	case credBroker:
		fdStr := os.Getenv("FLASHDUTY_CRED_FD")
		fd, perr := strconv.Atoi(fdStr)
		// fds 0/1/2 are stdio; the runner inherits the control end at fd 3+. A
		// value below 3 means a misconfigured runner, not a real control fd —
		// reject it rather than handshaking on stdin/stdout.
		if perr != nil || fd < 3 {
			return nil, fmt.Errorf("invalid FLASHDUTY_CRED_FD=%q", fdStr)
		}
		hc, err := newBrokerHTTPClient(fd)
		if err != nil {
			return nil, err
		}
		opts = append(opts, flashduty.WithHTTPClient(hc))
		return flashduty.NewClient("broker-sentinel", opts...) // non-empty: go-flashduty rejects ""; broker overwrites it
	case credOAuth:
		opts = append(opts, flashduty.WithTransport(oauth.NewTransport(*cred.oauth, http.DefaultTransport)))
		return flashduty.NewClientWithAccessToken(cred.oauth.AccessToken, opts...)
	default:
		return flashduty.NewClient(cred.appKey, opts...)
	}
}

// clientOptions are the options every CLI client is built with.
func clientOptions(baseURL string) []flashduty.Option {
	opts := []flashduty.Option{
		flashduty.WithUserAgent(cliUserAgent()),
		flashduty.WithLogger(&silentLogger{}),
	}
	if baseURL != "" && baseURL != config.DefaultBaseURL {
		opts = append(opts, flashduty.WithBaseURL(baseURL))
	}
	return opts
}

// ownsOutputFormat is a command annotation key. A command sets it to "true" to
// declare that it resolves --output-format itself (against a command-specific
// value set) instead of through the global table|json|toon resolver. The root
// PersistentPreRunE skips its strict --output-format validation for such
// commands so a session-only value like jsonl is not rejected before RunE runs.
const ownsOutputFormat = "owns-output-format"

// resolveOutputFormat maps the global flags to an output.Format. --output-format
// wins when set; otherwise --json selects JSON; otherwise the human table view.
// An unrecognized --output-format value is an error so a typo fails fast rather
// than silently falling back.
func resolveOutputFormat() (output.Format, error) {
	switch strings.ToLower(strings.TrimSpace(flagOutputFormat)) {
	case "table":
		return output.FormatTable, nil
	case "json":
		return output.FormatJSON, nil
	case "toon":
		return output.FormatTOON, nil
	case "":
		if flagJSON {
			return output.FormatJSON, nil
		}
		return output.FormatTable, nil
	default:
		return output.FormatTable, fmt.Errorf("invalid --output-format %q (want table, json, or toon)", flagOutputFormat)
	}
}

// currentOutputFormat returns the resolved format, defaulting to table on the
// error path (the error is surfaced once in PersistentPreRunE, so call sites
// that already passed validation can ignore it).
func currentOutputFormat() output.Format {
	f, _ := resolveOutputFormat()
	return f
}

// marshalStructured serializes v for machine-readable output: indented JSON for
// FormatJSON (byte-compatible with the legacy --json path, except that unset
// SDK timestamps now render as null instead of the bare integer 0 — see
// output.NullUnsetInstants) and TOON via the toon-format encoder for FormatTOON.
func marshalStructured(v any) ([]byte, error) {
	if currentOutputFormat() == output.FormatTOON {
		return toon.Marshal(v)
	}
	return json.MarshalIndent(output.NullUnsetInstants(v), "", "  ")
}

// newPrinter creates the Printer for cmd's stdout based on global flags,
// applying the global --fields projection to structured output.
func newPrinter(cmd *cobra.Command) output.Printer {
	return projectingPrinter{
		inner: output.NewPrinter(currentOutputFormat(), flagNoTrunc, cmd.OutOrStdout()),
		cmd:   cmd,
	}
}

// cmdContext returns the command's context.
func cmdContext(cmd *cobra.Command) context.Context {
	return cmd.Context()
}

// writeResult prints a success message as plain text, or as a structured
// {"message": ...} object in JSON/TOON mode.
func writeResult(w io.Writer, message string) {
	if w == nil {
		w = os.Stdout
	}
	if currentOutputFormat().Structured() {
		out, _ := marshalStructured(map[string]string{"message": message})
		_, _ = fmt.Fprintln(w, string(out))
	} else {
		_, _ = fmt.Fprintln(w, message)
	}
}

// silentLogger suppresses all SDK log output for CLI use.
type silentLogger struct{}

func (s *silentLogger) Debug(msg string, keysAndValues ...any) {}
func (s *silentLogger) Info(msg string, keysAndValues ...any)  {}
func (s *silentLogger) Warn(msg string, keysAndValues ...any)  {}
func (s *silentLogger) Error(msg string, keysAndValues ...any) {}
