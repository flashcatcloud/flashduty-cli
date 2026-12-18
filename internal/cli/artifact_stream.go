package cli

import (
	"io"

	"github.com/spf13/cobra"
)

// newSafariArtifactStreamCmd builds the path-is-king `safari artifact-stream`
// command for GET /safari/artifact/stream. The endpoint returns a file
// verbatim (any content type, any size), so the SDK serves it as the
// hand-written streaming Artifacts.Download rather than a generated method,
// and the command copies the stream to stdout instead of buffering it.
func newSafariArtifactStreamCmd() *cobra.Command {
	var token string
	cmd := &cobra.Command{
		Use:   "artifact-stream",
		Short: "Download a file",
		Long: `Download a file's bytes using a signed token, written verbatim to stdout.

Get the token from 'flashduty safari artifact-sign': it is the t query
parameter of the download_url it returns, bound to the calling account and
person and valid for 5 minutes.

API: GET /safari/artifact/stream (artifact-read-stream)`,
		Example: `  flashduty safari artifact-stream --t "$TOKEN" > report.html`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCommand(cmd, args, func(ctx *RunContext) error {
				rc, _, err := ctx.Client.Artifacts.Download(cmdContext(ctx.Cmd), token)
				if err != nil {
					return err
				}
				defer func() { _ = rc.Close() }()
				_, err = io.Copy(ctx.Writer, rc)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&token, "t", "", "Signed token issued by 'safari artifact-sign' (required)")
	_ = cmd.MarkFlagRequired("t")
	return cmd
}

func attachSafariArtifactStream(root *cobra.Command) {
	genAddLeaf(genGroup(root, "safari", "AI SRE API"), newSafariArtifactStreamCmd())
}
