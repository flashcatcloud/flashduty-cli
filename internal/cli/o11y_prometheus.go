package cli

import (
	"fmt"
	"net/url"

	flashduty "github.com/flashcatcloud/go-flashduty"
	"github.com/spf13/cobra"
)

func addStringIfSet(q url.Values, k, v string) {
	if v != "" {
		q.Set(k, v)
	}
}

func addRepeated(q url.Values, k string, vals []string) {
	for _, v := range vals {
		if v != "" {
			q.Add(k, v)
		}
	}
}

func printO11yProm(ctx *RunContext, out *flashduty.O11yPrometheusResponse, err error) error {
	if err != nil {
		return err
	}
	return printGenericResult(ctx, out, nil, listDefaults{})
}

func newO11yPromQueryCmd() *cobra.Command {
	var expr, ts, timeout string
	cmd := &cobra.Command{
		Use:   "api-v1-query",
		Short: "Execute instant PromQL query",
		Long:  "Evaluate an instant PromQL query at a single point in time against Observability metrics.\n\nAPI: GET /o11y/api/v1/query (o11y-metric-promql-read-query)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if expr == "" {
					return fmt.Errorf("--query is required")
				}
				q := url.Values{}
				q.Set("query", expr)
				addStringIfSet(q, "time", ts)
				addStringIfSet(q, "timeout", timeout)
				out, _, err := ctx.Client.O11yMetrics.QueryPromQL(cmdContext(ctx.Cmd), q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&expr, "query", "", "PromQL expression to evaluate. (required)")
	cmd.Flags().StringVar(&ts, "time", "", "Evaluation timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&timeout, "timeout", "", "Evaluation timeout duration (e.g. 30s).")
	_ = cmd.MarkFlagRequired("query")
	return cmd
}

func newO11yPromQueryRangeCmd() *cobra.Command {
	var expr, start, end, step, timeout string
	cmd := &cobra.Command{
		Use:   "api-v1-query_range",
		Short: "Execute range PromQL query",
		Long:  "Evaluate a PromQL expression over a range of time against Observability metrics.\n\nAPI: GET /o11y/api/v1/query_range (o11y-metric-promql-read-query-range)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if expr == "" || start == "" || end == "" || step == "" {
					return fmt.Errorf("--query, --start, --end, and --step are required")
				}
				q := url.Values{}
				q.Set("query", expr)
				q.Set("start", start)
				q.Set("end", end)
				q.Set("step", step)
				addStringIfSet(q, "timeout", timeout)
				out, _, err := ctx.Client.O11yMetrics.QueryRangePromQL(cmdContext(ctx.Cmd), q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&expr, "query", "", "PromQL expression to evaluate. (required)")
	cmd.Flags().StringVar(&start, "start", "", "Start timestamp (RFC3339 or Unix seconds). (required)")
	cmd.Flags().StringVar(&end, "end", "", "End timestamp (RFC3339 or Unix seconds). (required)")
	cmd.Flags().StringVar(&step, "step", "", "Query resolution step width (e.g. 60s). (required)")
	cmd.Flags().StringVar(&timeout, "timeout", "", "Evaluation timeout duration (e.g. 30s).")
	_ = cmd.MarkFlagRequired("query")
	_ = cmd.MarkFlagRequired("start")
	_ = cmd.MarkFlagRequired("end")
	_ = cmd.MarkFlagRequired("step")
	return cmd
}

func newO11yPromLabelsCmd() *cobra.Command {
	var start, end, limit string
	var matches []string
	cmd := &cobra.Command{
		Use:   "api-v1-labels",
		Short: "List PromQL label names",
		Long:  "List metric label names from Observability metrics.\n\nAPI: GET /o11y/api/v1/labels (o11y-metric-promql-read-labels)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				q := url.Values{}
				addStringIfSet(q, "start", start)
				addStringIfSet(q, "end", end)
				addStringIfSet(q, "limit", limit)
				addRepeated(q, "match[]", matches)
				out, _, err := ctx.Client.O11yMetrics.LabelsPromQL(cmdContext(ctx.Cmd), q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&start, "start", "", "Start timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&end, "end", "", "End timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&limit, "limit", "", "Maximum number of returned label names.")
	cmd.Flags().StringArrayVar(&matches, "match", nil, "Repeated series selector argument (match[]).")
	return cmd
}

func newO11yPromLabelValuesCmd() *cobra.Command {
	var start, end, limit string
	var matches []string
	cmd := &cobra.Command{
		Use:   "api-v1-label-{name}-values <name>",
		Short: "List PromQL label values",
		Long:  "List values for a given label name from Observability metrics.\n\nAPI: GET /o11y/api/v1/label/{name}/values (o11y-metric-promql-read-label-values)",
		Args:  requireExactArg("name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				q := url.Values{}
				addStringIfSet(q, "start", start)
				addStringIfSet(q, "end", end)
				addStringIfSet(q, "limit", limit)
				addRepeated(q, "match[]", matches)
				out, _, err := ctx.Client.O11yMetrics.LabelValuesPromQL(cmdContext(ctx.Cmd), ctx.Args[0], q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&start, "start", "", "Start timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&end, "end", "", "End timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&limit, "limit", "", "Maximum number of returned label values.")
	cmd.Flags().StringArrayVar(&matches, "match", nil, "Repeated series selector argument (match[]).")
	return cmd
}

func newO11yPromSeriesCmd() *cobra.Command {
	var start, end, limit string
	var matches []string
	cmd := &cobra.Command{
		Use:   "api-v1-series",
		Short: "List matching PromQL time series",
		Long:  "Find time series matching one or more label matchers in Observability metrics.\n\nAPI: GET /o11y/api/v1/series (o11y-metric-promql-read-series)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if len(matches) == 0 {
					return fmt.Errorf("at least one --match selector is required")
				}
				q := url.Values{}
				addStringIfSet(q, "start", start)
				addStringIfSet(q, "end", end)
				addStringIfSet(q, "limit", limit)
				addRepeated(q, "match[]", matches)
				out, _, err := ctx.Client.O11yMetrics.SeriesPromQL(cmdContext(ctx.Cmd), q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&start, "start", "", "Start timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&end, "end", "", "End timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&limit, "limit", "", "Maximum number of returned series.")
	cmd.Flags().StringArrayVar(&matches, "match", nil, "Repeated series selector argument (match[]). (required)")
	_ = cmd.MarkFlagRequired("match")
	return cmd
}

func newO11yPromMetadataCmd() *cobra.Command {
	var metric, limit string
	cmd := &cobra.Command{
		Use:   "api-v1-metadata",
		Short: "Get PromQL metric metadata",
		Long:  "Retrieve metadata (type, help, unit) for metrics in Observability.\n\nAPI: GET /o11y/api/v1/metadata (o11y-metric-promql-read-metadata)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				q := url.Values{}
				addStringIfSet(q, "metric", metric)
				addStringIfSet(q, "limit", limit)
				out, _, err := ctx.Client.O11yMetrics.MetadataPromQL(cmdContext(ctx.Cmd), q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&metric, "metric", "", "Filter metadata by metric name.")
	cmd.Flags().StringVar(&limit, "limit", "", "Maximum number of metrics to return.")
	return cmd
}

func newO11yPromExemplarsCmd() *cobra.Command {
	var expr, start, end string
	cmd := &cobra.Command{
		Use:   "api-v1-query_exemplars",
		Short: "Query PromQL exemplars",
		Long:  "Query trace-linked exemplars for a PromQL expression in Observability metrics.\n\nAPI: GET /o11y/api/v1/query_exemplars (o11y-metric-promql-read-query-exemplars)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				if expr == "" {
					return fmt.Errorf("--query is required")
				}
				q := url.Values{}
				q.Set("query", expr)
				addStringIfSet(q, "start", start)
				addStringIfSet(q, "end", end)
				out, _, err := ctx.Client.O11yMetrics.QueryExemplarsPromQL(cmdContext(ctx.Cmd), q)
				return printO11yProm(ctx, out, err)
			})
		},
	}
	cmd.Flags().StringVar(&expr, "query", "", "PromQL selector or expression. (required)")
	cmd.Flags().StringVar(&start, "start", "", "Start timestamp (RFC3339 or Unix seconds).")
	cmd.Flags().StringVar(&end, "end", "", "End timestamp (RFC3339 or Unix seconds).")
	_ = cmd.MarkFlagRequired("query")
	return cmd
}

func newO11yPromBuildInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "api-v1-status-buildinfo",
		Short: "Get PromQL API build info",
		Long:  "Return Prometheus-compatible build metadata for the Observability metrics endpoint.\n\nAPI: GET /o11y/api/v1/status/buildinfo (o11y-metric-promql-read-buildinfo)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				out, _, err := ctx.Client.O11yMetrics.BuildInfoPromQL(cmdContext(ctx.Cmd))
				return printO11yProm(ctx, out, err)
			})
		},
	}
}

func attachO11yPrometheus(root *cobra.Command) {
	g := genGroup(root, "o11y", "Observability API")
	genAddLeaf(g, newO11yPromQueryCmd())
	genAddLeaf(g, newO11yPromQueryRangeCmd())
	genAddLeaf(g, newO11yPromLabelsCmd())
	genAddLeaf(g, newO11yPromLabelValuesCmd())
	genAddLeaf(g, newO11yPromSeriesCmd())
	genAddLeaf(g, newO11yPromMetadataCmd())
	genAddLeaf(g, newO11yPromExemplarsCmd())
	genAddLeaf(g, newO11yPromBuildInfoCmd())
}
