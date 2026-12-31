package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/flashcatcloud/flashduty-cli/internal/output"
)

type incidentClusterRecallRequest struct {
	IncidentID string `json:"incident_id"`
	Limit      int    `json:"limit,omitempty"`
}

type incidentClusterRecallPrecedentItem struct {
	IncidentID    string  `json:"incident_id" toon:"incident_id"`
	Num           string  `json:"num,omitempty" toon:"num,omitempty"`
	Title         string  `json:"title" toon:"title"`
	StartTime     int64   `json:"start_time" toon:"start_time"`
	Score         float64 `json:"score" toon:"score"`
	SubClusterKey string  `json:"sub_cluster_key,omitempty" toon:"sub_cluster_key,omitempty"`
	HasDiagnosis  bool    `json:"has_diagnosis" toon:"has_diagnosis"`
	DiagSource    string  `json:"diag_source,omitempty" toon:"diag_source,omitempty"`
	DiagText      string  `json:"diag_text" toon:"diag_text"`
}

type incidentClusterRecallResponse struct {
	Matched    bool                                 `json:"matched" toon:"matched"`
	Track      string                               `json:"track" toon:"track"`
	MatchScore float64                              `json:"match_score" toon:"match_score"`
	Theme      *incidentThemeItem                   `json:"theme,omitempty" toon:"theme,omitempty"`
	Precedents []incidentClusterRecallPrecedentItem `json:"precedents" toon:"precedents"`
}

type incidentThemeExperienceSummary struct {
	Summary          string   `json:"summary" toon:"summary"`
	CommonRootCauses []string `json:"common_root_causes,omitempty" toon:"common_root_causes,omitempty"`
	QuickChecks      []string `json:"quick_checks,omitempty" toon:"quick_checks,omitempty"`
	SuggestedActions []string `json:"suggested_actions,omitempty" toon:"suggested_actions,omitempty"`
	UpdatedAt        int64    `json:"updated_at,omitempty" toon:"updated_at,omitempty"`
}

type incidentThemeBreakdownValue struct {
	Value string  `json:"value" toon:"value"`
	Count int     `json:"count" toon:"count"`
	Share float64 `json:"share" toon:"share"`
}

type incidentThemeBreakdownItem struct {
	Key            string                        `json:"key" toon:"key"`
	Coverage       float64                       `json:"coverage" toon:"coverage"`
	DistinctValues int                           `json:"distinct_values" toon:"distinct_values"`
	Entropy        float64                       `json:"entropy" toon:"entropy"`
	Score          float64                       `json:"score" toon:"score"`
	Values         []incidentThemeBreakdownValue `json:"values,omitempty" toon:"values,omitempty"`
}

type incidentThemeScopeBadge struct {
	Key      string  `json:"key" toon:"key"`
	Value    string  `json:"value" toon:"value"`
	Coverage float64 `json:"coverage" toon:"coverage"`
}

type incidentThemeItem struct {
	ThemeID              string                          `json:"theme_id" toon:"theme_id"`
	AccountID            int64                           `json:"account_id" toon:"account_id"`
	ChannelID            int64                           `json:"channel_id" toon:"channel_id"`
	Status               string                          `json:"status" toon:"status"`
	Title                string                          `json:"title" toon:"title"`
	TitleSource          string                          `json:"title_source" toon:"title_source"`
	ExperienceSummary    *incidentThemeExperienceSummary `json:"experience_summary,omitempty" toon:"experience_summary,omitempty"`
	DominantRule         string                          `json:"dominant_rule,omitempty" toon:"dominant_rule,omitempty"`
	IncidentCount        int                             `json:"incident_count" toon:"incident_count"`
	SubstantiveCount     int                             `json:"substantive_count" toon:"substantive_count"`
	DiagnosedCount       int                             `json:"diagnosed_count" toon:"diagnosed_count"`
	FirstSeenAt          int64                           `json:"first_seen_at" toon:"first_seen_at"`
	LastSeenAt           int64                           `json:"last_seen_at" toon:"last_seen_at"`
	TimeSpanSec          int64                           `json:"time_span_sec" toon:"time_span_sec"`
	ShortUnacked10mShare float64                         `json:"short_unacked_10m_share" toon:"short_unacked_10m_share"`
	GovernanceFlags      []string                        `json:"governance_flags,omitempty" toon:"governance_flags,omitempty"`
	TopBreakdowns        []incidentThemeBreakdownItem    `json:"top_breakdowns,omitempty" toon:"top_breakdowns,omitempty"`
	ScopeBadges          []incidentThemeScopeBadge       `json:"scope_badges,omitempty" toon:"scope_badges,omitempty"`
	AdaptiveThreshold    float64                         `json:"adaptive_threshold" toon:"adaptive_threshold"`
	TauMulti             float64                         `json:"tau_multi" toon:"tau_multi"`
	MergedIntoID         string                          `json:"merged_into_id,omitempty" toon:"merged_into_id,omitempty"`
	RunID                string                          `json:"run_id,omitempty" toon:"run_id,omitempty"`
	CreatedAt            int64                           `json:"created_at" toon:"created_at"`
	UpdatedAt            int64                           `json:"updated_at" toon:"updated_at"`
}

type incidentThemeMemberItem struct {
	ThemeID         string  `json:"theme_id" toon:"theme_id"`
	IncidentID      string  `json:"incident_id" toon:"incident_id"`
	Num             string  `json:"num,omitempty" toon:"num,omitempty"`
	Title           string  `json:"title,omitempty" toon:"title,omitempty"`
	IncidentStartAt int64   `json:"incident_start_at" toon:"incident_start_at"`
	IsSubstantive   bool    `json:"is_substantive" toon:"is_substantive"`
	IsShortFlap     bool    `json:"is_short_flap" toon:"is_short_flap"`
	HasDiagnosis    bool    `json:"has_diagnosis" toon:"has_diagnosis"`
	DiagSource      string  `json:"diag_source,omitempty" toon:"diag_source,omitempty"`
	DiagText        string  `json:"diag_text" toon:"diag_text"`
	ScoreToCentroid float64 `json:"score_to_centroid" toon:"score_to_centroid"`
	SubClusterKey   string  `json:"sub_cluster_key,omitempty" toon:"sub_cluster_key,omitempty"`
	AssignedBy      string  `json:"assigned_by" toon:"assigned_by"`
	CreatedAt       int64   `json:"created_at" toon:"created_at"`
}

type incidentClusterRunItem struct {
	RunID                string  `json:"run_id" toon:"run_id"`
	AccountID            int64   `json:"account_id" toon:"account_id"`
	ChannelID            int64   `json:"channel_id" toon:"channel_id"`
	Status               string  `json:"status" toon:"status"`
	TriggerSource        string  `json:"trigger_source" toon:"trigger_source"`
	WindowStartAt        int64   `json:"window_start_at" toon:"window_start_at"`
	WindowEndAt          int64   `json:"window_end_at" toon:"window_end_at"`
	TotalIncidents       int     `json:"total_incidents" toon:"total_incidents"`
	SubstantiveIncidents int     `json:"substantive_incidents" toon:"substantive_incidents"`
	DiagnosedIncidents   int     `json:"diagnosed_incidents" toon:"diagnosed_incidents"`
	CappedAtN            bool    `json:"capped_at_n" toon:"capped_at_n"`
	IsTagless            bool    `json:"is_tagless" toon:"is_tagless"`
	ThemeCount           int     `json:"theme_count" toon:"theme_count"`
	ActiveThemeCount     int     `json:"active_theme_count" toon:"active_theme_count"`
	SingleBurstCount     int     `json:"single_burst_count" toon:"single_burst_count"`
	IDChurnRate          float64 `json:"id_churn_rate" toon:"id_churn_rate"`
	TauMulti             float64 `json:"tau_multi" toon:"tau_multi"`
	TauTagless           float64 `json:"tau_tagless" toon:"tau_tagless"`
	DurationMs           int64   `json:"duration_ms" toon:"duration_ms"`
	ErrorMessage         string  `json:"error_message,omitempty" toon:"error_message,omitempty"`
	CreatedAt            int64   `json:"created_at" toon:"created_at"`
	FinishedAt           int64   `json:"finished_at" toon:"finished_at"`
}

type incidentThemeListRequest struct {
	ChannelID      int64  `json:"channel_id"`
	Status         string `json:"status,omitempty"`
	GovernanceFlag string `json:"governance_flag,omitempty"`
	Orderby        string `json:"orderby,omitempty"`
	Asc            bool   `json:"asc,omitempty"`
	P              int    `json:"p,omitempty"`
	Limit          int    `json:"limit,omitempty"`
}

type incidentThemeListResponse struct {
	Items   []incidentThemeItem     `json:"items" toon:"items"`
	Total   int64                   `json:"total" toon:"total"`
	LastRun *incidentClusterRunItem `json:"last_run,omitempty" toon:"last_run,omitempty"`
}

type incidentThemeInfoRequest struct {
	ChannelID   int64  `json:"channel_id"`
	ThemeID     string `json:"theme_id"`
	MemberLimit int    `json:"member_limit,omitempty"`
}

type incidentThemeInfoResponse struct {
	Theme   *incidentThemeItem        `json:"theme" toon:"theme"`
	Members []incidentThemeMemberItem `json:"members" toon:"members"`
}

func callIncidentClusterAPI[Req any, Resp any](ctx *RunContext, path string, req Req) (*Resp, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}
	raw, _, err := ctx.Client.Call(cmdContext(ctx.Cmd), http.MethodPost, path, payload)
	if err != nil {
		return nil, err
	}
	out := new(Resp)
	if len(raw) > 0 && strings.TrimSpace(string(raw)) != "null" {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("failed to decode response: %w", err)
		}
	}
	return out, nil
}

func newIncidentRecallCmd() *cobra.Command {
	var limit int

	cmd := &cobra.Command{
		Use:   "recall <incident_id>",
		Short: "Recall recurring theme and past investigation conclusions for an incident",
		Long: `Recall the matched recurring incident theme, experience summary, and historical diagnosed precedents for an incident.

Full diagnosis text (diag_text) is always returned verbatim without truncation. Requires the Professional plan and the incident clustering feature flag.

API: POST /incident/cluster/recall

Response fields (single object — 'data' envelope is unwrapped):
  - matched (boolean) — Whether a recurring theme or direct historical precedent matched.
  - track (string) — Recall track used: 'theme', 'direct', or 'none'.
  - match_score (number) — Match score for the winning theme or top precedent.
  - theme (object) — Matched recurring theme and structured experience summary when track is 'theme'.
  - precedents (array<object>) — Historical precedents with full non-truncated diag_text.`,
		Example: `  flashduty incident recall 66c0a1b2c3d4e5f6a7b8c9d0 --output-format toon
  flashduty incident recall 66c0a1b2c3d4e5f6a7b8c9d0 --limit 10 --json`,
		Args: requireExactArg("incident_id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit < 1 || limit > 20 {
				return fmt.Errorf("invalid --limit %d: must be between 1 and 20", limit)
			}
			return runIncidentCommand(cmd, args, readsIncidents, func(ctx *RunContext) error {
				resp, err := callIncidentClusterAPI[incidentClusterRecallRequest, incidentClusterRecallResponse](
					ctx,
					"/incident/cluster/recall",
					incidentClusterRecallRequest{
						IncidentID: ctx.Args[0],
						Limit:      limit,
					},
				)
				if err != nil {
					return err
				}
				if ctx.Structured() {
					return ctx.Printer.Print(resp, nil)
				}
				printIncidentRecallDetail(ctx.Writer, resp)
				return nil
			})
		},
	}

	cmd.Flags().IntVar(&limit, "limit", 5, "Maximum number of historical precedents to return (1-20)")
	return cmd
}

func newIncidentThemeCmd() *cobra.Command {
	cmd := newGroupCmd("theme", "Inspect recurring incident themes")
	cmd.Long = `Inspect recurring incident themes and their historical incidents within a collaboration channel.

Requires the Professional plan and the incident clustering feature flag.`
	cmd.Example = `  flashduty incident theme list --channel-id 12345 --output-format toon
  flashduty incident theme list --channel-id 12345 --status active --limit 20
  flashduty incident theme info --channel-id 12345 --theme-id 66c0a1b2c3d4e5f6a7b8c9d0 --output-format toon`
	cmd.AddCommand(newIncidentThemeListCmd())
	cmd.AddCommand(newIncidentThemeInfoCmd())
	return cmd
}

func newIncidentThemeListCmd() *cobra.Command {
	var (
		channelID      int64
		status         string
		governanceFlag string
		orderby        string
		asc            bool
		page           int
		limit          int
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List recurring incident themes for a channel",
		Long: `List clustered recurring incident themes in a collaboration channel.

API: POST /incident/theme/list

Response fields ('data' envelope is unwrapped — rows are nested under items[]; pipe 'jq '.items[]'', NOT '.data.items[]'):
  - items (array<object>) — Recurring incident themes for the channel.
    - theme_id (string) — Stable 24-hex theme ID.
    - account_id (integer) — Account ID.
    - channel_id (integer) — Channel ID.
    - status (string) — Theme status: 'active', 'single_burst', 'merged', or 'archived'.
    - title (string) — Display title of the theme.
    - title_source (string) — Origin of the title: 'rule', 'llm', or 'manual'.
    - experience_summary (object) — Structured experience card when available.
    - dominant_rule (string) — Normalized dominant alert rule.
    - incident_count (integer) — Total incidents in the 90-day window.
    - substantive_count (integer) — Substantive incidents excluding short unacked flaps.
    - diagnosed_count (integer) — Incidents carrying real diagnosis text.
    - first_seen_at (integer) — Earliest incident timestamp (Unix seconds).
    - last_seen_at (integer) — Latest incident timestamp (Unix seconds).
    - time_span_sec (integer) — Time span between first and last incident in seconds.
    - short_unacked_10m_share (number) — Share of <=10m unacknowledged auto-recovered flaps.
    - governance_flags (array<string>) — Governance tags such as 'flapping_noise'.
    - top_breakdowns (array<object>) — Top dynamic breakdown dimensions.
    - scope_badges (array<object>) — Constant scope tags shared by the theme.
    - adaptive_threshold (number) — Precomputed recall similarity threshold.
    - tau_multi (number) — Channel calibration baseline.
  - total (integer) — Total matching themes.
  - last_run (object) — Most recent clustering run metadata for the channel.`,
		Example: `  flashduty incident theme list --channel-id 12345 --output-format toon
  flashduty incident theme list --channel-id 12345 --status active --limit 20 --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if channelID <= 0 {
				return fmt.Errorf("--channel-id must be a positive integer")
			}
			if page < 1 {
				return fmt.Errorf("invalid --page %d: must be >= 1", page)
			}
			if limit < 1 || limit > 100 {
				return fmt.Errorf("invalid --limit %d: must be between 1 and 100", limit)
			}
			return runCommand(cmd, args, func(ctx *RunContext) error {
				resp, err := callIncidentClusterAPI[incidentThemeListRequest, incidentThemeListResponse](
					ctx,
					"/incident/theme/list",
					incidentThemeListRequest{
						ChannelID:      channelID,
						Status:         status,
						GovernanceFlag: governanceFlag,
						Orderby:        orderby,
						Asc:            asc,
						P:              page,
						Limit:          limit,
					},
				)
				if err != nil {
					return err
				}
				pg := listPage{
					Count: len(resp.Items),
					Page:  page,
					Base:  pageOne,
					Limit: limit,
					Total: int(resp.Total),
				}
				if ctx.Structured() {
					if err := ctx.Printer.Print(resp, nil); err != nil {
						return err
					}
					ctx.announce(pg)
					return nil
				}
				if len(resp.Items) == 0 {
					_, _ = fmt.Fprintln(ctx.Writer, "No incident themes found.")
					return nil
				}
				return ctx.PrintPage(resp.Items, incidentThemeColumns(), pg)
			})
		},
	}

	cmd.Flags().Int64Var(&channelID, "channel-id", 0, "Collaboration channel ID (required)")
	cmd.Flags().StringVar(&status, "status", "", "Filter by theme status: active, single_burst, merged, archived")
	cmd.Flags().StringVar(&governanceFlag, "governance-flag", "", "Filter by governance flag (e.g. flapping_noise, single_burst_oscillation)")
	cmd.Flags().StringVar(&orderby, "orderby", "", "Sort field (e.g. last_seen_at, incident_count, substantive_count)")
	cmd.Flags().BoolVar(&asc, "asc", false, "Sort ascending")
	cmd.Flags().IntVar(&page, "page", 1, "Page number (starts at 1)")
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum themes per page (1-100)")
	registerEnumFlag(cmd, "status", "active", "single_burst", "merged", "archived")
	_ = cmd.MarkFlagRequired("channel-id")
	return cmd
}

func newIncidentThemeInfoCmd() *cobra.Command {
	var (
		channelID   int64
		themeID     string
		memberLimit int
	)

	cmd := &cobra.Command{
		Use:   "info",
		Short: "View a recurring incident theme and its member incidents",
		Long: `View detailed information, experience summary, breakdowns, and member incidents (with full non-truncated diagnosis text) for one recurring incident theme.

API: POST /incident/theme/info

Response fields (single object — 'data' envelope is unwrapped):
  - theme (object) — Full incident theme metadata and experience summary.
  - members (array<object>) — Associated incidents with full non-truncated diag_text.`,
		Example: `  flashduty incident theme info --channel-id 12345 --theme-id 66c0a1b2c3d4e5f6a7b8c9d0 --output-format toon
  flashduty incident theme info --channel-id 12345 --theme-id 66c0a1b2c3d4e5f6a7b8c9d0 --member-limit 50 --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if channelID <= 0 {
				return fmt.Errorf("--channel-id must be a positive integer")
			}
			if strings.TrimSpace(themeID) == "" {
				return fmt.Errorf("--theme-id is required")
			}
			if memberLimit < 1 {
				return fmt.Errorf("invalid --member-limit %d: must be >= 1", memberLimit)
			}
			return runCommand(cmd, args, func(ctx *RunContext) error {
				resp, err := callIncidentClusterAPI[incidentThemeInfoRequest, incidentThemeInfoResponse](
					ctx,
					"/incident/theme/info",
					incidentThemeInfoRequest{
						ChannelID:   channelID,
						ThemeID:     strings.TrimSpace(themeID),
						MemberLimit: memberLimit,
					},
				)
				if err != nil {
					return err
				}
				if ctx.Structured() {
					return ctx.Printer.Print(resp, nil)
				}
				printIncidentThemeInfo(ctx.Writer, resp)
				return nil
			})
		},
	}

	cmd.Flags().Int64Var(&channelID, "channel-id", 0, "Collaboration channel ID (required)")
	cmd.Flags().StringVar(&themeID, "theme-id", "", "Theme ID (24-hex ObjectID, required)")
	cmd.Flags().IntVar(&memberLimit, "member-limit", 50, "Maximum member incidents to return")
	_ = cmd.MarkFlagRequired("channel-id")
	_ = cmd.MarkFlagRequired("theme-id")
	return cmd
}

func incidentThemeColumns() []output.Column {
	return []output.Column{
		{Header: "THEME ID", Field: func(v any) string { return v.(incidentThemeItem).ThemeID }},
		{Header: "STATUS", Field: func(v any) string { return v.(incidentThemeItem).Status }},
		{Header: "TITLE", MaxWidth: 48, Field: func(v any) string { return v.(incidentThemeItem).Title }},
		{Header: "INCIDENTS", Field: func(v any) string {
			it := v.(incidentThemeItem)
			return fmt.Sprintf("%d (sub:%d diag:%d)", it.IncidentCount, it.SubstantiveCount, it.DiagnosedCount)
		}},
		{Header: "FLAGS", Field: func(v any) string {
			return orDash(strings.Join(v.(incidentThemeItem).GovernanceFlags, ","))
		}},
		{Header: "LAST SEEN", Field: func(v any) string { return formatUnixTime(v.(incidentThemeItem).LastSeenAt) }},
	}
}

func formatUnixTime(ts int64) string {
	if ts <= 0 {
		return "-"
	}
	return time.Unix(ts, 0).Local().Format("2006-01-02 15:04")
}

func printIncidentRecallDetail(w io.Writer, resp *incidentClusterRecallResponse) {
	if resp == nil {
		_, _ = fmt.Fprintln(w, "No recall match.")
		return
	}
	_, _ = fmt.Fprintf(w, "Matched:     %t\n", resp.Matched)
	_, _ = fmt.Fprintf(w, "Track:       %s\n", orDash(resp.Track))
	_, _ = fmt.Fprintf(w, "Match Score: %.4f\n", resp.MatchScore)
	if resp.Theme != nil {
		_, _ = fmt.Fprintln(w)
		printThemeSummaryBlock(w, resp.Theme)
	}
	if len(resp.Precedents) == 0 {
		_, _ = fmt.Fprintln(w, "\nPrecedents:  none")
		return
	}
	_, _ = fmt.Fprintf(w, "\nPrecedents (%d):\n", len(resp.Precedents))
	for i, p := range resp.Precedents {
		_, _ = fmt.Fprintf(w, "  [%d] %s", i+1, p.IncidentID)
		if p.Num != "" {
			_, _ = fmt.Fprintf(w, " (%s)", p.Num)
		}
		_, _ = fmt.Fprintf(w, " | score=%.4f | started=%s\n", p.Score, formatUnixTime(p.StartTime))
		_, _ = fmt.Fprintf(w, "      Title: %s\n", orDash(p.Title))
		if p.SubClusterKey != "" {
			_, _ = fmt.Fprintf(w, "      Sub-cluster: %s\n", p.SubClusterKey)
		}
		if p.HasDiagnosis || p.DiagText != "" {
			src := p.DiagSource
			if src == "" {
				src = "unknown"
			}
			_, _ = fmt.Fprintf(w, "      Diagnosis (%s):\n%s\n", src, p.DiagText)
		}
	}
}

func printIncidentThemeInfo(w io.Writer, resp *incidentThemeInfoResponse) {
	if resp == nil || resp.Theme == nil {
		_, _ = fmt.Fprintln(w, "Theme not found.")
		return
	}
	printThemeSummaryBlock(w, resp.Theme)
	if len(resp.Theme.ScopeBadges) > 0 {
		badges := make([]string, 0, len(resp.Theme.ScopeBadges))
		for _, b := range resp.Theme.ScopeBadges {
			badges = append(badges, fmt.Sprintf("%s=%s", b.Key, b.Value))
		}
		_, _ = fmt.Fprintf(w, "Scope Badges: %s\n", strings.Join(badges, ", "))
	}
	if len(resp.Theme.TopBreakdowns) > 0 {
		_, _ = fmt.Fprintln(w, "Breakdowns:")
		for _, bd := range resp.Theme.TopBreakdowns {
			vals := make([]string, 0, len(bd.Values))
			for _, v := range bd.Values {
				vals = append(vals, fmt.Sprintf("%s (%d, %.0f%%)", v.Value, v.Count, v.Share*100))
			}
			_, _ = fmt.Fprintf(w, "  - %s (cov=%.0f%%, distinct=%d): %s\n", bd.Key, bd.Coverage*100, bd.DistinctValues, strings.Join(vals, ", "))
		}
	}
	if len(resp.Members) == 0 {
		_, _ = fmt.Fprintln(w, "\nMembers: none")
		return
	}
	_, _ = fmt.Fprintf(w, "\nMembers (%d):\n", len(resp.Members))
	for i, m := range resp.Members {
		_, _ = fmt.Fprintf(w, "  [%d] %s", i+1, m.IncidentID)
		if m.Num != "" {
			_, _ = fmt.Fprintf(w, " (%s)", m.Num)
		}
		_, _ = fmt.Fprintf(w, " | score=%.4f | started=%s | by=%s\n", m.ScoreToCentroid, formatUnixTime(m.IncidentStartAt), orDash(m.AssignedBy))
		if m.Title != "" {
			_, _ = fmt.Fprintf(w, "      Title: %s\n", m.Title)
		}
		if m.SubClusterKey != "" {
			_, _ = fmt.Fprintf(w, "      Sub-cluster: %s\n", m.SubClusterKey)
		}
		if m.HasDiagnosis || m.DiagText != "" {
			src := m.DiagSource
			if src == "" {
				src = "unknown"
			}
			_, _ = fmt.Fprintf(w, "      Diagnosis (%s):\n%s\n", src, m.DiagText)
		}
	}
}

func printThemeSummaryBlock(w io.Writer, t *incidentThemeItem) {
	_, _ = fmt.Fprintf(w, "Theme ID:    %s\n", t.ThemeID)
	_, _ = fmt.Fprintf(w, "Title:       %s [%s]\n", t.Title, orDash(t.TitleSource))
	_, _ = fmt.Fprintf(w, "Status:      %s\n", orDash(t.Status))
	_, _ = fmt.Fprintf(w, "Channel:     %d\n", t.ChannelID)
	_, _ = fmt.Fprintf(w, "Counts:      %d total, %d substantive, %d diagnosed\n", t.IncidentCount, t.SubstantiveCount, t.DiagnosedCount)
	_, _ = fmt.Fprintf(w, "Seen:        %s .. %s\n", formatUnixTime(t.FirstSeenAt), formatUnixTime(t.LastSeenAt))
	if t.DominantRule != "" {
		_, _ = fmt.Fprintf(w, "Rule:        %s\n", t.DominantRule)
	}
	if len(t.GovernanceFlags) > 0 {
		_, _ = fmt.Fprintf(w, "Flags:       %s\n", strings.Join(t.GovernanceFlags, ", "))
	}
	if t.ExperienceSummary != nil {
		es := t.ExperienceSummary
		if es.Summary != "" {
			_, _ = fmt.Fprintf(w, "Experience:  %s\n", es.Summary)
		}
		if len(es.CommonRootCauses) > 0 {
			_, _ = fmt.Fprintf(w, "Root Causes: %s\n", strings.Join(es.CommonRootCauses, "; "))
		}
		if len(es.QuickChecks) > 0 {
			_, _ = fmt.Fprintf(w, "Quick Checks: %s\n", strings.Join(es.QuickChecks, "; "))
		}
		if len(es.SuggestedActions) > 0 {
			_, _ = fmt.Fprintf(w, "Actions:     %s\n", strings.Join(es.SuggestedActions, "; "))
		}
	}
}
