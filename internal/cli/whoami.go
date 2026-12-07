package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newWhoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the current authenticated identity",
		Long:  "Show the current authenticated identity and the credential in use.\n\n" + credentialPrecedence,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := resolveCredential()
			if err != nil {
				return err
			}
			client, err := newClient()
			if err != nil {
				return err
			}

			id, err := resolveIdentity(cmdContext(cmd), client)
			if err != nil {
				return err
			}

			w := cmd.OutOrStdout()
			if currentOutputFormat().Structured() {
				out, err := marshalStructured(struct {
					*identityResult
					Credential *credential `json:"credential"`
				}{id, cred})
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintln(w, string(out))
				return nil
			}
			printIdentity(w, id)
			_, _ = fmt.Fprintf(w, "  Auth:     %s\n", cred.describe())
			return nil
		},
	}
}
