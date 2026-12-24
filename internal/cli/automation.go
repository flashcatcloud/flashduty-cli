package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/flashcatcloud/go-flashduty"
	"github.com/spf13/cobra"

	"github.com/flashcatcloud/flashduty-cli/internal/timeutil"
)

const (
	automationHTTPPostOnlyCron = "0 0 * * *"
	automationTimezoneNote     = "The rule's timezone defaults to the caller's member timezone, then the account timezone; pass the user's local wall-clock time here, do not convert it to UTC."
)

func newAutomationCmd() *cobra.Command {
	cmd := newGroupCmd("automation", "Manage AI SRE Automations")
	cmd.Long = "Create, list, update, delete, inspect, and trigger AI SRE Automations."
	cmd.Example = `  flashduty automation create --name "Daily SRE brief" --schedule daily --at 09:30 --prompt "Summarize yesterday's incidents"
  flashduty automation create --name "Webhook triage" --http-post-trigger --prompt-file ./prompt.md
  flashduty automation list --scope all --limit 20
  flashduty automation fire auttrig_123 --token "$TOKEN" --text "manual test"`

	cmd.AddCommand(newAutomationCreateCmd())
	cmd.AddCommand(newAutomationListCmd())
	cmd.AddCommand(newAutomationGetCmd())
	cmd.AddCommand(newAutomationUpdateCmd())
	cmd.AddCommand(newAutomationDeleteCmd())
	cmd.AddCommand(newAutomationRunsCmd())
	cmd.AddCommand(newAutomationTemplatesCmd())
	cmd.AddCommand(newAutomationFireCmd())
	return cmd
}

func newAutomationCreateCmd() *cobra.Command {
	var (
		name            string
		teamID          int64
		schedule        string
		at              string
		weekday         string
		cronExpr        string
		disabled        bool
		scheduleEnabled = true
		httpPostTrigger bool
		prompt          string
		promptFile      string
		environmentKind string
		environmentID   string
		model           string
		runIn           string
		timezone        string
		warRoomTrigger  bool
		warRoomChannels []int64
		warRoomFilters  string
	)

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an Automation",
		Long: curatedLong(`Create an AI SRE Automation.

By default the rule is enabled. Use --disabled only when the user explicitly
asks to create it disabled. Omit --team-id to let the server inherit the live
IM conversation scope when available; --team-id 0 explicitly selects personal
scope and --team-id >0 selects that team. The scope is immutable after creation.

	When this command is invoked from a live IM conversation, omitting --run-in
lets the server bind the Automation to that current chat. Use --run-in web to
run it in the web console instead. Do not supply chat, platform, integration,
or session identifiers: the server resolves and authorizes the current chat.
	Each ordinary current-chat run starts a fresh execution session and, where the
	IM integration creates threads, a fresh IM thread. It remains bound to the
	original chat and its immutable scope, rather than an old session or thread.
	Write the task prompt with the needed chat context; do not refer to an earlier
	session or say "above". A retry of the same run reuses that run's execution
	identity. If the bound chat's scope no longer matches the rule, the run is
	skipped. War-room Automations keep their existing behavior.

	Schedule helpers build a 5-field cron expression evaluated in the rule's
	timezone. Pass --timezone when the user names one. When --timezone is
	omitted, leave it unset so the server uses the caller's member timezone,
	then the account timezone, then Asia/Shanghai. Do not send a timezone
	default from the CLI. Pass the user's local wall-clock time to --at or
	--cron-expr; do not convert it to UTC first.
	Custom cron uses five fields, but its minute must be one fixed integer from
	0 through 59. The fastest supported schedule is once per hour; minute
	wildcards, ranges, lists, and steps are unsupported.

	For HTTP POST-only rules, pass --http-post-trigger without a schedule; the CLI
	sends a valid placeholder cron and disables the schedule trigger.

	For a war room trigger, pass --war-room-trigger together with
	--war-room-channel-ids, and --war-room-filters to narrow which incidents
	match (omit it to match every incident in those channels). When an AI SRE
	war room (IM group chat) is created for a matching incident, the agent runs
	inside that group chat. A war-room-only rule needs no schedule flags: the CLI
	sends a placeholder cron and disables the schedule trigger, same as an
	HTTP POST-only rule.`, "Automations", "RuleWriteCreate"),
		Example: `  flashduty automation create --name "Daily SRE brief" --schedule daily --at 01:30 --prompt "Summarize yesterday's incidents"
  flashduty automation create --name "Weekly noise review" --team-id 123 --schedule weekly --weekday mon --at 02:00 --prompt-file ./prompt.md
  flashduty automation create --name "Webhook triage" --http-post-trigger --prompt "Handle the posted payload"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				taskPrompt, err := resolveAutomationPrompt(cmd, prompt, promptFile)
				if err != nil {
					return err
				}
				name = strings.TrimSpace(name)
				if name == "" {
					return fmt.Errorf("--name is required")
				}
				if strings.TrimSpace(taskPrompt) == "" {
					return fmt.Errorf("one of --prompt or --prompt-file is required")
				}
				if warRoomTrigger && len(warRoomChannels) == 0 {
					return fmt.Errorf("--war-room-trigger requires --war-room-channel-ids")
				}
				if cmd.Flags().Changed("run-in") {
					runIn = strings.TrimSpace(runIn)
					if runIn != "current-chat" && runIn != "web" {
						return fmt.Errorf("--run-in must be current-chat or web")
					}
				}

				effectiveScheduleEnabled := scheduleEnabled
				cron, err := resolveAutomationCreateCron(cmd, schedule, at, weekday, cronExpr, httpPostTrigger || warRoomTrigger, &effectiveScheduleEnabled)
				if err != nil {
					return err
				}

				req := &flashduty.AutomationRuleCreateRequest{
					Name:                   name,
					CronExpr:               cron,
					Enabled:                !disabled,
					ScheduleTriggerEnabled: flashduty.Bool(effectiveScheduleEnabled),
					HTTPPostTriggerEnabled: httpPostTrigger,
					Prompt:                 taskPrompt,
					Model:                  strings.TrimSpace(model),
					EnvironmentKind:        strings.TrimSpace(environmentKind),
					EnvironmentID:          strings.TrimSpace(environmentID),
					WarRoomTriggerEnabled:  warRoomTrigger,
				}
				if cmd.Flags().Changed("war-room-channel-ids") {
					req.WarRoomChannelIDs = warRoomChannels
				}
				if cmd.Flags().Changed("war-room-filters") {
					filters, err := parseAutomationIncidentFilters("--war-room-filters", warRoomFilters)
					if err != nil {
						return err
					}
					req.WarRoomFilters = filters
				}
				if cmd.Flags().Changed("team-id") {
					req.TeamID = flashduty.Int64(teamID)
				}
				if cmd.Flags().Changed("run-in") {
					req.RunIn = flashduty.String(runIn)
				}
				if cmd.Flags().Changed("timezone") {
					req.Timezone = strings.TrimSpace(timezone)
				}
				out, _, err := ctx.Client.Automations.RuleWriteCreate(cmdContext(ctx.Cmd), req)
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaults{})
			})
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Automation name")
	cmd.Flags().Int64Var(&teamID, "team-id", 0, "Scope team ID; omit to inherit IM scope when available, or pass 0 for personal scope")
	cmd.Flags().StringVar(&runIn, "run-in", "", "Execution destination: current-chat or web; omit for the server default")
	cmd.Flags().StringVar(&schedule, "schedule", "", "Schedule helper: hourly, daily, weekly, or cron")
	cmd.Flags().StringVar(&at, "at", "", "Local time in HH:MM (rule's timezone); for hourly schedules, only the minute is used. "+automationTimezoneNote)
	cmd.Flags().StringVar(&weekday, "weekday", "", "Weekday for weekly schedules: sun, mon, tue, wed, thu, fri, sat, or 0-7")
	cmd.Flags().StringVar(&cronExpr, "cron-expr", "", "Supported 5-field cron expression in the rule's timezone. The minute must be a fixed 0-59 integer, so the fastest schedule is hourly; overrides --schedule helpers. "+automationTimezoneNote)
	cmd.Flags().StringVar(&timezone, "timezone", "", "IANA timezone name cron_expr is evaluated in, for example Asia/Shanghai. The server must be able to load it; an invalid value is rejected. Omit to use the caller's member timezone, then the account timezone, then Asia/Shanghai.")
	cmd.Flags().BoolVar(&disabled, "disabled", false, "Create the Automation disabled")
	cmd.Flags().BoolVar(&scheduleEnabled, "schedule-enabled", true, "Whether the schedule trigger is enabled")
	cmd.Flags().BoolVar(&httpPostTrigger, "http-post-trigger", false, "Create and enable an HTTP POST trigger")
	cmd.Flags().BoolVar(&warRoomTrigger, "war-room-trigger", false, "Create and enable the AI SRE war room trigger; requires --war-room-channel-ids")
	cmd.Flags().Int64SliceVar(&warRoomChannels, "war-room-channel-ids", nil, "Channel (collaboration space) IDs whose new AI SRE war rooms trigger this Automation; at least one")
	cmd.Flags().StringVar(&warRoomFilters, "war-room-filters", "", automationIncidentFiltersUsage+" Omit to match every incident in --war-room-channel-ids.")
	cmd.Flags().StringVar(&prompt, "prompt", "", "Self-contained task prompt for the fresh AI SRE execution; include needed chat context and do not refer to earlier messages or 'above'")
	cmd.Flags().StringVar(&promptFile, "prompt-file", "", "Read task prompt from a file, or - for stdin")
	cmd.Flags().StringVar(&model, "model", "", "Model every run uses: lite, pro or max, one the account is offered (see safari model-get); omit for the deployment default")
	cmd.Flags().StringVar(&environmentKind, "environment-kind", "", "Runtime environment kind: cloud or byoc; empty means automatic")
	cmd.Flags().StringVar(&environmentID, "environment-id", "", "BYOC Runner ID when --environment-kind=byoc")
	registerEnumFlag(cmd, "schedule", "hourly", "daily", "weekly", "cron")
	registerEnumFlag(cmd, "model", "lite", "pro", "max")
	registerEnumFlag(cmd, "environment-kind", "cloud", "byoc")
	registerEnumFlag(cmd, "run-in", "current-chat", "web")
	return cmd
}

func newAutomationListCmd() *cobra.Command {
	var (
		page    int
		limit   int
		scope   string
		keyword string
		enabled bool
		teamIDs []int64
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List visible Automations",
		Long:  curatedLong("List Automation rules visible to the caller.", "Automations", "RuleReadList"),
		Example: `  flashduty automation list --scope all --limit 20
  flashduty automation list --scope team --team-ids 123,456
  flashduty automation list --enabled=false --output-format json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				req := &flashduty.AutomationRuleListRequest{
					ListOptions: flashduty.ListOptions{Page: page, Limit: limit},
					Scope:       strings.TrimSpace(scope),
					Keyword:     strings.TrimSpace(keyword),
					TeamIDs:     teamIDs,
				}
				if cmd.Flags().Changed("enabled") {
					req.Enabled = flashduty.Bool(enabled)
				}
				out, _, err := ctx.Client.Automations.RuleReadList(cmdContext(ctx.Cmd), req)
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaultsFor("Automations", "RuleReadList"))
			})
		},
	}

	cmd.Flags().IntVar(&page, "page", 1, "Page number")
	cmd.Flags().IntVar(&limit, "limit", 20, "Page size, max 100")
	cmd.Flags().StringVar(&scope, "scope", "all", "Scope filter: all, personal, or team")
	cmd.Flags().StringVar(&keyword, "keyword", "", "Filter by name keyword")
	cmd.Flags().BoolVar(&enabled, "enabled", false, "Filter by enabled status")
	cmd.Flags().Int64SliceVar(&teamIDs, "team-ids", nil, "Filter to these team IDs; does not expand access")
	registerEnumFlag(cmd, "scope", "all", "personal", "team")
	return cmd
}

func newAutomationGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get <rule_id>",
		Short: "Get an Automation",
		Long:  curatedLong("Get one Automation rule by ID.", "Automations", "RuleReadGet"),
		Args:  requireExactArg("rule_id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				out, _, err := ctx.Client.Automations.RuleReadGet(cmdContext(ctx.Cmd), &flashduty.AutomationRuleIDRequest{RuleID: ctx.Args[0]})
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaults{})
			})
		},
	}
	return cmd
}

func newAutomationUpdateCmd() *cobra.Command {
	var (
		name                   string
		schedule               string
		at                     string
		weekday                string
		cronExpr               string
		enableRule             bool
		disableRule            bool
		enableSchedule         bool
		disableSchedule        bool
		prompt                 string
		promptFile             string
		environmentKind        string
		environmentID          string
		model                  string
		enableHTTPPostTrigger  bool
		disableHTTPPostTrigger bool
		rotateHTTPPostToken    bool
		timezone               string
		enableWarRoomTrigger   bool
		disableWarRoomTrigger  bool
		warRoomChannels        []int64
		warRoomFilters         string
	)

	cmd := &cobra.Command{
		Use:   "update <rule_id>",
		Short: "Update an Automation",
		Long: curatedLong(`Update mutable fields on an Automation rule.

	The personal/team scope is intentionally not exposed here. Scope is immutable
	after creation; create a new Automation if the target person/team scope needs to change.

	Schedule helpers build a 5-field cron expression evaluated in the rule's
	timezone. Pass --timezone when the user names one. When --timezone is
	omitted, the stored timezone stays, including a legacy empty string. Pass
	the user's local wall-clock time to --at or --cron-expr; do not convert it
	to UTC first. An explicit empty --timezone "" is sent and stored as UTC,
	not the account default. Update recalculates the next fire immediately;
	read schedule_next_fire_at_ms from the response and do not assume the
	previously scheduled occurrence will still run.

	Use --enable-war-room-trigger or --disable-war-room-trigger to toggle the
	AI SRE war room trigger; --war-room-channel-ids and --war-room-filters
	replace its channels and incident conditions. Creating the trigger through
	update requires --war-room-channel-ids.`, "Automations", "RuleWriteUpdate"),
		Example: `  flashduty automation update auto_123 --name "Daily brief v2" --cron-expr "15 1 * * *"
  flashduty automation update auto_123 --disable
  flashduty automation update auto_123 --enable-http-post-trigger --rotate-http-post-token
  flashduty automation update auto_123 --enable-war-room-trigger --war-room-channel-ids 3521074710131 --war-room-filters '[[{"key":"severity","oper":"IN","vals":["Critical","Warning"]}]]'`,
		Args: requireExactArg("rule_id"),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if enableRule && disableRule {
				return fmt.Errorf("only one of --enable or --disable may be set")
			}
			if enableSchedule && disableSchedule {
				return fmt.Errorf("only one of --enable-schedule or --disable-schedule may be set")
			}
			if enableHTTPPostTrigger && disableHTTPPostTrigger {
				return fmt.Errorf("only one of --enable-http-post-trigger or --disable-http-post-trigger may be set")
			}
			if enableWarRoomTrigger && disableWarRoomTrigger {
				return fmt.Errorf("only one of --enable-war-room-trigger or --disable-war-room-trigger may be set")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				req := &flashduty.AutomationRuleUpdateRequest{RuleID: ctx.Args[0]}
				changed := false

				if cmd.Flags().Changed("name") {
					req.Name = flashduty.String(strings.TrimSpace(name))
					changed = true
				}
				if cmd.Flags().Changed("prompt") || cmd.Flags().Changed("prompt-file") {
					taskPrompt, err := resolveAutomationPrompt(cmd, prompt, promptFile)
					if err != nil {
						return err
					}
					req.Prompt = flashduty.String(taskPrompt)
					changed = true
				}
				if enableRule {
					req.Enabled = flashduty.Bool(true)
					changed = true
				}
				if disableRule {
					req.Enabled = flashduty.Bool(false)
					changed = true
				}
				if automationScheduleChanged(cmd) {
					cron, err := resolveAutomationCron(schedule, at, weekday, cronExpr)
					if err != nil {
						return err
					}
					req.CronExpr = flashduty.String(cron)
					changed = true
				}
				if cmd.Flags().Changed("timezone") {
					req.Timezone = flashduty.String(strings.TrimSpace(timezone))
					changed = true
				}
				if enableSchedule {
					req.ScheduleTriggerEnabled = flashduty.Bool(true)
					changed = true
				}
				if disableSchedule {
					req.ScheduleTriggerEnabled = flashduty.Bool(false)
					changed = true
				}
				if cmd.Flags().Changed("model") {
					req.Model = flashduty.String(strings.TrimSpace(model))
					changed = true
				}
				if cmd.Flags().Changed("environment-kind") {
					req.EnvironmentKind = flashduty.String(strings.TrimSpace(environmentKind))
					changed = true
				}
				if cmd.Flags().Changed("environment-id") {
					req.EnvironmentID = flashduty.String(strings.TrimSpace(environmentID))
					changed = true
				}
				if enableHTTPPostTrigger {
					req.HTTPPostTriggerEnabled = flashduty.Bool(true)
					changed = true
				}
				if disableHTTPPostTrigger {
					req.HTTPPostTriggerEnabled = flashduty.Bool(false)
					changed = true
				}
				if rotateHTTPPostToken {
					req.RotateHTTPPostTriggerToken = true
					changed = true
				}
				if enableWarRoomTrigger {
					req.WarRoomTriggerEnabled = flashduty.Bool(true)
					changed = true
				}
				if disableWarRoomTrigger {
					req.WarRoomTriggerEnabled = flashduty.Bool(false)
					changed = true
				}
				if cmd.Flags().Changed("war-room-channel-ids") {
					req.WarRoomChannelIDs = &warRoomChannels
					changed = true
				}
				if cmd.Flags().Changed("war-room-filters") {
					filters, err := parseAutomationIncidentFilters("--war-room-filters", warRoomFilters)
					if err != nil {
						return err
					}
					req.WarRoomFilters = &filters
					changed = true
				}
				if !changed {
					return fmt.Errorf("at least one update field is required")
				}

				out, _, err := ctx.Client.Automations.RuleWriteUpdate(cmdContext(ctx.Cmd), req)
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaults{})
			})
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "New Automation name")
	cmd.Flags().StringVar(&schedule, "schedule", "", "Schedule helper: hourly, daily, weekly, or cron")
	cmd.Flags().StringVar(&at, "at", "", "Local time in HH:MM (rule's timezone); for hourly schedules, only the minute is used. "+automationTimezoneNote)
	cmd.Flags().StringVar(&weekday, "weekday", "", "Weekday for weekly schedules: sun, mon, tue, wed, thu, fri, sat, or 0-7")
	cmd.Flags().StringVar(&cronExpr, "cron-expr", "", "Supported 5-field cron expression in the rule's timezone. The minute must be a fixed 0-59 integer, so the fastest schedule is hourly; overrides --schedule helpers. "+automationTimezoneNote)
	cmd.Flags().StringVar(&timezone, "timezone", "", "IANA timezone name cron_expr is evaluated in. The server must be able to load it; an invalid value is rejected. Omit to leave the stored timezone unchanged, including a legacy empty string. An explicit empty string is stored as UTC, not the account default.")
	cmd.Flags().BoolVar(&enableRule, "enable", false, "Enable the Automation")
	cmd.Flags().BoolVar(&disableRule, "disable", false, "Disable the Automation")
	cmd.Flags().BoolVar(&enableSchedule, "enable-schedule", false, "Enable the schedule trigger")
	cmd.Flags().BoolVar(&disableSchedule, "disable-schedule", false, "Disable the schedule trigger")
	cmd.Flags().StringVar(&prompt, "prompt", "", "New task prompt")
	cmd.Flags().StringVar(&promptFile, "prompt-file", "", "Read new task prompt from a file, or - for stdin")
	cmd.Flags().StringVar(&model, "model", "", "New model for every run: lite, pro or max, one the account is offered (see safari model-get); --model \"\" restores the deployment default")
	cmd.Flags().StringVar(&environmentKind, "environment-kind", "", "Runtime environment kind: cloud or byoc; empty means automatic")
	cmd.Flags().StringVar(&environmentID, "environment-id", "", "BYOC Runner ID when --environment-kind=byoc")
	cmd.Flags().BoolVar(&enableHTTPPostTrigger, "enable-http-post-trigger", false, "Enable or create the HTTP POST trigger")
	cmd.Flags().BoolVar(&disableHTTPPostTrigger, "disable-http-post-trigger", false, "Disable the HTTP POST trigger")
	cmd.Flags().BoolVar(&rotateHTTPPostToken, "rotate-http-post-token", false, "Rotate the HTTP POST trigger token")
	cmd.Flags().BoolVar(&enableWarRoomTrigger, "enable-war-room-trigger", false, "Enable or create the AI SRE war room trigger; creating it requires --war-room-channel-ids")
	cmd.Flags().BoolVar(&disableWarRoomTrigger, "disable-war-room-trigger", false, "Disable the AI SRE war room trigger")
	cmd.Flags().Int64SliceVar(&warRoomChannels, "war-room-channel-ids", nil, "Replace the war room trigger's channel (collaboration space) IDs; at least one")
	cmd.Flags().StringVar(&warRoomFilters, "war-room-filters", "", "Replace the war room trigger's incident conditions. "+automationIncidentFiltersUsage+" Pass [] to match every incident in its channels.")
	registerEnumFlag(cmd, "schedule", "hourly", "daily", "weekly", "cron")
	registerEnumFlag(cmd, "model", "lite", "pro", "max")
	registerEnumFlag(cmd, "environment-kind", "cloud", "byoc")
	return cmd
}

func newAutomationDeleteCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "delete <rule_id>",
		Short: "Delete an Automation",
		Long: `Delete an Automation rule.

This is a destructive operation. Prompts for confirmation in an interactive
terminal unless --force is set. In non-interactive mode the command aborts
unless --force is provided.`,
		Args: requireExactArg("rule_id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if !confirmAction(ctx.Cmd, fmt.Sprintf("Are you sure you want to delete Automation %s?", ctx.Args[0])) {
					_, _ = fmt.Fprintln(ctx.Writer, "Aborted.")
					return nil
				}
				_, _, err := ctx.Client.Automations.RuleWriteDelete(cmdContext(ctx.Cmd), &flashduty.AutomationRuleIDRequest{RuleID: ctx.Args[0]})
				if err != nil {
					return err
				}
				ctx.WriteResult(fmt.Sprintf("Deleted Automation %s.", ctx.Args[0]))
				return nil
			})
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "Skip confirmation prompt")
	return cmd
}

func newAutomationRunsCmd() *cobra.Command {
	var (
		page        int
		limit       int
		since       string
		until       string
		status      string
		triggerKind string
	)

	cmd := &cobra.Command{
		Use:   "runs <rule_id>",
		Short: "List Automation runs",
		Long:  curatedLong("List run history for a rule the caller can manage.", "Automations", "RunReadList"),
		Args:  requireExactArg("rule_id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				req := &flashduty.AutomationRunListRequest{
					ListOptions: flashduty.ListOptions{Page: page, Limit: limit},
					RuleID:      ctx.Args[0],
					Status:      strings.TrimSpace(status),
					TriggerKind: strings.TrimSpace(triggerKind),
				}
				if v, ok, err := automationMillisFlag(cmd, "since", since); err != nil {
					return err
				} else if ok {
					req.StartedAfterMs = v
				}
				if v, ok, err := automationMillisFlag(cmd, "until", until); err != nil {
					return err
				} else if ok {
					req.StartedBeforeMs = v
				}
				out, _, err := ctx.Client.Automations.RunReadList(cmdContext(ctx.Cmd), req)
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaultsFor("Automations", "RunReadList"))
			})
		},
	}

	cmd.Flags().IntVar(&page, "page", 1, "Page number")
	cmd.Flags().IntVar(&limit, "limit", 20, "Page size, max 100")
	cmd.Flags().StringVar(&since, "since", "", "Start-time lower bound; accepts duration, date, datetime, RFC3339, or unix seconds")
	cmd.Flags().StringVar(&until, "until", "", "Start-time upper bound; accepts duration, date, datetime, RFC3339, or unix seconds")
	cmd.Flags().StringVar(&status, "status", "", "Run status filter")
	cmd.Flags().StringVar(&triggerKind, "trigger-kind", "", "Trigger kind filter: schedule, debug, or http_post")
	registerEnumFlag(cmd, "status", "queued", "running", "retrying", "succeeded", "partial", "failed", "skipped", "abandoned")
	registerEnumFlag(cmd, "trigger-kind", "schedule", "debug", "http_post", "war_room_created")
	return cmd
}

func newAutomationTemplatesCmd() *cobra.Command {
	var locale string

	cmd := &cobra.Command{
		Use:   "templates",
		Short: "List Automation templates",
		Long:  curatedLong("List preset Automation templates for the requested locale.", "Automations", "TemplateReadList"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				out, _, err := ctx.Client.Automations.TemplateReadList(cmdContext(ctx.Cmd), &flashduty.AutomationTemplateListRequest{Locale: strings.TrimSpace(locale)})
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaults{})
			})
		},
	}

	cmd.Flags().StringVar(&locale, "locale", "", "Template locale such as zh-CN or en-US")
	return cmd
}

func newAutomationFireCmd() *cobra.Command {
	return buildAutomationFireCmd("fire <trigger_id>")
}

func newSafariAutomationTriggerFireCmd() *cobra.Command {
	return buildAutomationFireCmd("automation-triggers-{trigger_id}-fire <trigger_id>")
}

func buildAutomationFireCmd(use string) *cobra.Command {
	var (
		token    string
		text     string
		dataJSON string
	)

	cmd := &cobra.Command{
		Use:   use,
		Short: "Fire an Automation HTTP POST trigger",
		Long: `Trigger an Automation run through its HTTP POST trigger.

The trigger authenticates with its one-time token, not the account app key. Pass
--token or set FLASHDUTY_AUTOMATION_TRIGGER_TOKEN.`,
		Args: requireExactArg("trigger_id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				out, err := runAutomationFire(ctx, ctx.Args[0], token, text, dataJSON)
				if err != nil {
					return err
				}
				return printGenericResult(ctx, out, nil, listDefaults{})
			})
		},
	}

	cmd.Flags().StringVar(&token, "token", "", "HTTP POST trigger token; defaults to FLASHDUTY_AUTOMATION_TRIGGER_TOKEN")
	cmd.Flags().StringVar(&text, "text", "", "Context text passed to this run")
	cmd.Flags().StringVar(&dataJSON, "data", "", "Full request body as JSON; typed flags override its fields. Accepts inline JSON, or - to read stdin.")
	return cmd
}

func runAutomationFire(ctx *RunContext, triggerID, token, text, dataJSON string) (*flashduty.AutomationFireAPITriggerResponse, error) {
	body, err := genAssembleBody(dataJSON, func(body map[string]any) error {
		if ctx.Cmd.Flags().Changed("text") {
			body["text"] = text
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	req := new(flashduty.AutomationFireAPITriggerRequest)
	if err := genBindBody(ctx.Cmd.ErrOrStderr(), body, req); err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		token = strings.TrimSpace(os.Getenv("FLASHDUTY_AUTOMATION_TRIGGER_TOKEN"))
	}
	if token == "" {
		return nil, fmt.Errorf("--token or FLASHDUTY_AUTOMATION_TRIGGER_TOKEN is required")
	}
	out, _, err := ctx.Client.Automations.TriggerWriteFire(cmdContext(ctx.Cmd), triggerID, token, req)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func attachSafariAutomationTriggerFire(root *cobra.Command) {
	safari := genGroup(root, "safari", "AI SRE API")
	genAddLeaf(safari, newSafariAutomationTriggerFireCmd())
}

func resolveAutomationPrompt(cmd *cobra.Command, prompt, promptFile string) (string, error) {
	promptChanged := cmd.Flags().Changed("prompt")
	fileChanged := cmd.Flags().Changed("prompt-file")
	if promptChanged && fileChanged {
		return "", fmt.Errorf("only one of --prompt or --prompt-file may be set")
	}
	if fileChanged {
		promptFile = strings.TrimSpace(promptFile)
		if promptFile == "" {
			return "", fmt.Errorf("--prompt-file must not be empty")
		}
		b, err := readPathOrStdin("--prompt-file", promptFile)
		if err != nil {
			return "", fmt.Errorf("failed to read prompt file: %w", err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return strings.TrimSpace(prompt), nil
}

func resolveAutomationCreateCron(cmd *cobra.Command, schedule, at, weekday, cronExpr string, httpPostTrigger bool, scheduleEnabled *bool) (string, error) {
	if httpPostTrigger && !automationScheduleChanged(cmd) && !cmd.Flags().Changed("schedule-enabled") {
		*scheduleEnabled = false
		return automationHTTPPostOnlyCron, nil
	}
	return resolveAutomationCron(schedule, at, weekday, cronExpr)
}

func automationScheduleChanged(cmd *cobra.Command) bool {
	return cmd.Flags().Changed("schedule") ||
		cmd.Flags().Changed("at") ||
		cmd.Flags().Changed("weekday") ||
		cmd.Flags().Changed("cron-expr")
}

func resolveAutomationCron(schedule, at, weekday, cronExpr string) (string, error) {
	cronExpr = strings.TrimSpace(cronExpr)
	if cronExpr != "" {
		return cronExpr, nil
	}

	schedule = strings.ToLower(strings.TrimSpace(schedule))
	if schedule == "" {
		schedule = "daily"
	}

	switch schedule {
	case "hourly":
		_, minute, err := parseAutomationAt(at, 0, 0)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d * * * *", minute), nil
	case "daily":
		hour, minute, err := parseAutomationAt(at, 9, 0)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d %d * * *", minute, hour), nil
	case "weekly":
		hour, minute, err := parseAutomationAt(at, 9, 0)
		if err != nil {
			return "", err
		}
		dow, err := parseAutomationWeekday(weekday)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d %d * * %d", minute, hour, dow), nil
	case "cron":
		return "", fmt.Errorf("--cron-expr is required when --schedule=cron")
	default:
		return "", fmt.Errorf("invalid --schedule %q (want hourly, daily, weekly, or cron)", schedule)
	}
}

func parseAutomationAt(raw string, defaultHour, defaultMinute int) (int, int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultHour, defaultMinute, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("--at must be HH:MM")
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, 0, fmt.Errorf("--at hour must be 0-23")
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("--at minute must be 0-59")
	}
	return hour, minute, nil
}

func parseAutomationWeekday(raw string) (int, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return 1, nil
	}
	names := map[string]int{
		"sun": 0, "sunday": 0,
		"mon": 1, "monday": 1,
		"tue": 2, "tuesday": 2,
		"wed": 3, "wednesday": 3,
		"thu": 4, "thursday": 4,
		"fri": 5, "friday": 5,
		"sat": 6, "saturday": 6,
	}
	if v, ok := names[raw]; ok {
		return v, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("--weekday must be sun-sat or 0-7")
	}
	if n < 0 || n > 7 {
		return 0, fmt.Errorf("--weekday must be sun-sat or 0-7")
	}
	if n == 7 {
		return 0, nil
	}
	return n, nil
}

func automationMillisFlag(cmd *cobra.Command, name, raw string) (int64, bool, error) {
	if !cmd.Flags().Changed(name) {
		return 0, false, nil
	}
	sec, err := timeutil.Parse(raw)
	if err != nil {
		return 0, false, fmt.Errorf("invalid --%s: %w", name, err)
	}
	return sec * 1000, true, nil
}

const automationIncidentFiltersUsage = `Incident conditions as JSON: an array of groups, each an array of {"key","oper","vals"}. Groups are ORed and conditions in a group ANDed; key is title, description, severity (Critical, Warning, Info) or labels.<name>; oper is IN or NOTIN. Example: [[{"key":"severity","oper":"IN","vals":["Critical"]}]].`

func parseAutomationIncidentFilters(flag, raw string) ([][]flashduty.AutomationIncidentFilterCondition, error) {
	filters := [][]flashduty.AutomationIncidentFilterCondition{}
	if err := json.Unmarshal([]byte(raw), &filters); err != nil {
		return nil, fmt.Errorf("%s must be a JSON array of condition groups: %w", flag, err)
	}
	return filters, nil
}
