package cli

import (
	"fmt"
	"io"

	flashduty "github.com/flashcatcloud/go-flashduty"
)

// streamReplaySegments writes a page of replay segments to stdout as the server
// sends it: newline-delimited JSON, one segment per line, whatever the output
// format. The cursor of the next page goes to stderr, so stdout stays pure NDJSON.
func streamReplaySegments(ctx *RunContext, req *flashduty.RUMSessionReplaySegmentsRequest) error {
	tr := startTransfer(cmdContext(ctx.Cmd))
	rc, resp, err := ctx.Client.SessionReplay.SegmentsStream(tr.ctx, req)
	if err != nil {
		return tr.done(err)
	}
	defer func() { _ = rc.Close() }()

	n, err := io.Copy(ctx.Writer, tr.trackBody(rc))
	if err = tr.done(err); err != nil {
		return err
	}
	switch {
	case resp.SearchAfterCtx != "":
		_, _ = fmt.Fprintf(ctx.Cmd.ErrOrStderr(), "More segments may follow: pass --search-after-ctx %s\n", resp.SearchAfterCtx)
	case n == 0:
		_, _ = fmt.Fprintln(ctx.Cmd.ErrOrStderr(), "No replay segments.")
	}
	return nil
}
