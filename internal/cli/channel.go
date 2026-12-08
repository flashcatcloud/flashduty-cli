package cli

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/flashcatcloud/go-flashduty"
	"github.com/spf13/cobra"

	"github.com/flashcatcloud/flashduty-cli/internal/output"
)

// channelIDsFlag registers --channel-ids, the one spelling every
// channel-filtering command uses (the API field is channel_ids). Each name in
// deprecated is registered on the same flag value, so it behaves exactly like
// --channel-ids, stays out of help and cards, and prints a notice naming
// --channel-ids when used.
func channelIDsFlag(cmd *cobra.Command, dst *[]int64, deprecated ...string) {
	fs := cmd.Flags()
	value := &channelIDsValue{dst}
	fs.Var(value, "channel-ids", "Filter by channel ID(s) (repeatable or comma-separated)")
	for _, name := range deprecated {
		fs.Var(value, name, "")
		_ = fs.MarkDeprecated(name, "use --channel-ids instead")
	}
}

// channelIDsValue parses with parseIntSlice rather than pflag's int64 slice:
// base-10 IDs, with spaces around them and empty elements ignored, so an
// empty value adds nothing. That is what the string --channel flag accepted,
// and scripts still pass it. Repeated uses accumulate.
type channelIDsValue struct{ ids *[]int64 }

func (v *channelIDsValue) Set(s string) error {
	ids, err := parseIntSlice(s)
	if err != nil {
		return err
	}
	*v.ids = append(*v.ids, ids...)
	return nil
}

func (v *channelIDsValue) Type() string { return "int64Slice" }

func (v *channelIDsValue) String() string { return strings.Join(v.GetSlice(), ",") }

// Append, Replace and GetSlice implement pflag.SliceValue.
func (v *channelIDsValue) Append(s string) error { return v.Set(s) }

func (v *channelIDsValue) Replace(vals []string) error {
	*v.ids = nil
	return v.Set(strings.Join(vals, ","))
}

func (v *channelIDsValue) GetSlice() []string {
	out := make([]string, len(*v.ids))
	for i, id := range *v.ids {
		out[i] = strconv.FormatInt(id, 10)
	}
	return out
}

func newChannelCmd() *cobra.Command {
	cmd := newGroupCmd("channel", "Manage channels")
	cmd.AddCommand(newChannelListCmd())
	cmd.AddCommand(newChannelEscalateRuleListCmd())
	return cmd
}

func newChannelListCmd() *cobra.Command {
	var name, channelName, orderby, fields string
	var teamIDs, channelIDs []int64
	var page, limit int
	var asc, isBrief, isMyCreated, isMyManaged, isMyStarred, isMyTeam bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List channels",
		Long: curatedLong("List channels in the account, optionally filtered by name or owning team. In json/toon mode, rows carry every field the API returns; pass --fields to project a subset.",
			"Channels", "ChannelList"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if err := checkFieldsFlag(ctx, fields); err != nil {
					return err
				}
				// --name keeps its case-insensitive substring semantics by sending
				// the escaped text as the server's query regex, so the match runs
				// across every page instead of only the page returned.
				req := &flashduty.ListChannelsRequest{
					TeamIDs:     teamIDs,
					ChannelIDs:  channelIDs,
					ChannelName: channelName,
					Query:       regexp.QuoteMeta(name),
					Orderby:     orderby,
					Asc:         asc,
					IsBrief:     isBrief,
					IsMyCreated: isMyCreated,
					IsMyManaged: isMyManaged,
					IsMyStarred: isMyStarred,
					IsMyTeam:    isMyTeam,
				}
				if cmd.Flags().Changed("page") {
					req.Page = page
				}
				if cmd.Flags().Changed("limit") {
					req.Limit = limit
				}
				result, _, err := ctx.Client.Channels.ChannelList(cmdContext(ctx.Cmd), req)
				if err != nil {
					return err
				}

				if fields != "" && ctx.Structured() {
					proj, err := projectFields(result.Items, parseStringSlice(fields))
					if err != nil {
						return err
					}
					return ctx.PrintList(proj, nil, len(proj), page, limit, int(result.Total))
				}

				cols := []output.Column{
					{Header: "ID", Field: func(v any) string { return strconv.FormatInt(v.(flashduty.ChannelItem).ChannelID, 10) }},
					{Header: "NAME", Field: func(v any) string { return v.(flashduty.ChannelItem).ChannelName }},
					{Header: "TEAM", Field: func(v any) string { return v.(flashduty.ChannelItem).TeamName }},
					{Header: "CREATOR", Field: func(v any) string { return v.(flashduty.ChannelItem).CreatorName }},
					{Header: "DESCRIPTION", MaxWidth: 50, Field: func(v any) string { return v.(flashduty.ChannelItem).Description }},
				}

				return ctx.PrintList(result.Items, cols, len(result.Items), page, limit, int(result.Total))
			})
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Case-insensitive substring of the channel name or description, server-side")
	cmd.Flags().StringVar(&channelName, "channel-name", "", "Exact channel name, server-side")
	channelIDsFlag(cmd, &channelIDs)
	cmd.Flags().BoolVar(&isMyTeam, "is-my-team", false, "Only channels owned by your teams (exclusive with --is-my-starred)")
	cmd.Flags().BoolVar(&isMyStarred, "is-my-starred", false, "Only channels you starred (exclusive with --is-my-team)")
	cmd.Flags().BoolVar(&isMyManaged, "is-my-managed", false, "Only channels you manage")
	cmd.Flags().BoolVar(&isMyCreated, "is-my-created", false, "Only channels you created (with an app key: created by the account)")
	cmd.Flags().BoolVar(&isBrief, "is-brief", false, "Return only id, name, description and status, all matches without pagination")
	cmd.Flags().StringVar(&orderby, "orderby", "", "Sort field: ranking, created_at, updated_at, channel_name, or last_incident_at (server default: created_at)")
	cmd.Flags().BoolVar(&asc, "asc", false, "Sort in ascending order")
	cmd.Flags().IntVar(&page, "page", 1, "Page number")
	cmd.Flags().IntVar(&limit, "limit", 100, "Page size (server default 100)")
	cmd.Flags().Int64SliceVar(&teamIDs, "team-ids", nil, "Filter by owning team ID(s), server-side (repeatable or comma-separated)")
	cmd.Flags().StringVar(&fields, "fields", "", "Comma-separated fields to project in json/toon output (e.g. channel_id,channel_name,description,team_name); ignored in table mode. Use to avoid dumping the full nested record.")

	return cmd
}

func newChannelEscalateRuleListCmd() *cobra.Command {
	var dataJSON, fields string
	var fChannelID int64

	cmd := &cobra.Command{
		Use:   "escalate-rule-list <channel-id>",
		Short: "List escalation rules",
		Long: curatedLong("List all escalation rules for a channel. In json/toon mode, rows carry every field; pass --fields to project a subset.",
			"Channels", "ChannelEscalateRuleList"),
		Args:    requireBodyFieldOrExactArg("channel_id", "channel-id"),
		Example: `  flashduty channel escalate-rule-list --data '{"channel_id":1001}'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if err := checkFieldsFlag(ctx, fields); err != nil {
					return err
				}
				body, err := genAssembleBody(dataJSON, func(body map[string]any) error {
					if err := genFoldPositional(args, body, "channel_id", "int"); err != nil {
						return err
					}
					if cmd.Flags().Changed("channel-id") {
						body["channel_id"] = fChannelID
					}
					return nil
				})
				if err != nil {
					return err
				}
				req := new(flashduty.ChannelScopedListRequest)
				if err := genBindBody(ctx.Cmd.ErrOrStderr(), body, req); err != nil {
					return err
				}
				out, _, err := ctx.Client.Channels.ChannelEscalateRuleList(cmdContext(ctx.Cmd), req)
				if err != nil {
					return err
				}

				if fields != "" && ctx.Structured() {
					proj, err := projectFields(out.Items, parseStringSlice(fields))
					if err != nil {
						return err
					}
					return ctx.PrintPage(proj, nil, listPage{Count: len(proj), Total: -1})
				}

				cols := []output.Column{
					{Header: "ID", Field: func(v any) string { return v.(flashduty.EscalateRuleItem).RuleID }},
					{Header: "NAME", MaxWidth: 50, Field: func(v any) string { return v.(flashduty.EscalateRuleItem).RuleName }},
					{Header: "STATUS", Field: func(v any) string { return v.(flashduty.EscalateRuleItem).Status }},
					{Header: "PRIORITY", Field: func(v any) string { return strconv.FormatInt(v.(flashduty.EscalateRuleItem).Priority, 10) }},
					{Header: "UPDATED", Field: func(v any) string { return output.FormatTime(v.(flashduty.EscalateRuleItem).UpdatedAt) }},
				}
				return ctx.PrintPage(out.Items, cols, listPage{Count: len(out.Items), Total: -1})
			})
		},
	}
	cmd.Flags().Int64Var(&fChannelID, "channel-id", 0, "Channel to list rules for. (required)")
	cmd.Flags().StringVar(&dataJSON, "data", "", "Full request body as JSON; positional arguments and typed flags override its fields. Accepts inline JSON, or - to read stdin.")
	cmd.Flags().StringVar(&fields, "fields", "", "Comma-separated fields to project in json/toon output (e.g. rule_id,rule_name,status,priority); ignored in table mode. Use to avoid dumping the full nested record.")
	return cmd
}
