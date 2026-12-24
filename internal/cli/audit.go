package cli

import (
	"fmt"

	"github.com/flashcatcloud/go-flashduty"
	"github.com/spf13/cobra"

	"github.com/flashcatcloud/flashduty-cli/internal/output"
)

func newAuditCmd() *cobra.Command {
	cmd := newGroupCmd("audit", "Manage audit logs")
	cmd.AddCommand(newAuditSearchCmd())
	return cmd
}

// auditRetentionNote rides the window note: an empty result for a window
// older than the plan's retention is not evidence that nothing happened.
const auditRetentionNote = "audit retention: 10d Standard, 30d Professional, license-set on-premises, none on Free; " +
	"older rows are never returned, so 0 rows inside retention is final"

const auditSearchIntro = `Search audit logs within a time window, optionally filtered by person, operation type, write/read, risk level and request ID. Rows come newest first.

Retention: an account keeps audit logs only for its plan's audit retention — none on Free, 10 days on Standard, 30 days on Professional, the license's setting on-premises. The server moves the window start up to 00:00 (server time) of the oldest retained day, and a window that ends before that floor returns 0 rows. 0 rows for a window inside retention is the answer. Older rows are never returned, so do not re-query shifted or older windows to look for more. On SaaS one --since 31d query covers everything the account still has.

Window: --since/--until may span at most 90 days. --limit max is 99. --page N follows the server's cursor from the first page, one request per page; the result reports the total match count, so read it instead of paging to count.`

func newAuditSearchCmd() *cobra.Command {
	var since, until, operation, requestID string
	var isWrite, isDangerous bool
	var person int64
	var limit, page int

	cmd := &cobra.Command{
		Use:   "search",
		Short: "Search audit logs",
		Long:  curatedLong(auditSearchIntro, "AuditLogs", "Search"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				startTime, endTime, err := parseWindow(cmd, since, until, auditRetentionNote)
				if err != nil {
					return err
				}

				input := &flashduty.AuditSearchRequest{
					StartTime: startTime,
					EndTime:   endTime,
					Limit:     int64(limit),
					PersonID:  uint64(person),
					RequestID: requestID,
				}
				if cmd.Flags().Changed("is-write") {
					input.IsWrite = &isWrite
				}
				if cmd.Flags().Changed("is-dangerous") {
					input.IsDangerous = &isDangerous
				}
				if operation != "" {
					input.Operations = parseStringSlice(operation)
				}

				var (
					result *flashduty.AuditSearchResponse
					cursor string
				)
				for currentPage := 1; currentPage <= page; currentPage++ {
					input.SearchAfterCtx = cursor
					result, _, err = ctx.Client.AuditLogs.Search(cmdContext(ctx.Cmd), input)
					if err != nil {
						return err
					}
					if currentPage == page {
						break
					}
					if result.SearchAfterCtx == "" {
						result = &flashduty.AuditSearchResponse{
							Docs:  []flashduty.AuditLog{},
							Total: result.Total,
						}
						break
					}
					cursor = result.SearchAfterCtx
				}

				cols := []output.Column{
					{Header: "TIME", Field: func(v any) string {
						return output.FormatTime(v.(flashduty.AuditLog).CreatedAt)
					}},
					{Header: "PERSON", MaxWidth: 20, Field: func(v any) string {
						r := v.(flashduty.AuditLog)
						if r.MemberName != "" {
							return r.MemberName
						}
						return fmt.Sprintf("%d", r.MemberID)
					}},
					{Header: "OPERATION", MaxWidth: 30, Field: func(v any) string {
						r := v.(flashduty.AuditLog)
						if r.OperationName != "" {
							return r.OperationName
						}
						return r.Operation
					}},
					{Header: "DETAIL", MaxWidth: 50, Field: func(v any) string {
						r := v.(flashduty.AuditLog)
						if r.Body != "" {
							return r.Body
						}
						return "-"
					}},
				}

				return ctx.PrintList(result.Docs, cols, len(result.Docs), page, limit, int(result.Total))
			})
		},
	}

	cmd.Flags().StringVar(&since, "since", "7d", "Start time")
	cmd.Flags().StringVar(&until, "until", "now", "End time")
	cmd.Flags().Int64Var(&person, "person", 0, "Filter by person ID")
	cmd.Flags().StringVar(&operation, "operation", "", "Filter by exact operation name(s) from 'flashduty audit operation-list' (e.g. monitRule:write:update); comma-separate to match several in one call. Prefixes do NOT match (\"monitRule\" returns nothing).")
	cmd.Flags().StringVar(&requestID, "request-id", "", "Filter to a single request by its request ID")
	cmd.Flags().BoolVar(&isWrite, "is-write", false, "Only write operations; --is-write=false returns only read operations")
	cmd.Flags().BoolVar(&isDangerous, "is-dangerous", false, "Only high-risk (dangerous) operations")
	cmd.Flags().IntVar(&limit, "limit", 20, "Max results (max 99)")
	cmd.Flags().IntVar(&page, "page", 1, "Page number")

	return cmd
}
