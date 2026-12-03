package cli

import (
	"github.com/inovector/mixpost-cli/internal/output"
	"github.com/spf13/cobra"
)

func approverColumns() []output.Column {
	return []output.Column{
		{Header: "id", Path: "id"},
		{Header: "name", Path: "name", MaxWidth: 40},
		{Header: "is_manager", Path: "is_manager"},
	}
}

func newApproverCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "approver",
		Aliases: []string{"approvers"},
		Short:   "List who can approve posts in the workspace",
	}
	cmd.AddCommand(newApproverListCommand())
	return cmd
}

func newApproverListCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the approvers you can send a post to",
		Long: `List the members who can approve posts in the workspace, other than you,
sorted by name.

The ids are what --approver takes on 'post send-for-approval', 'post schedule'
and 'post queue'. Your manager, where posts go when no approver is given, is
marked with is_manager.

The list is not paginated and takes no filters.`,
		Example: `  mixpost approver list
  mixpost post send-for-approval 8eb4e98d-... --approver "$(mixpost approver list -o id | head -1)"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			resp, err := env.Client.Get(ctxOf(cmd), "approvers", nil)
			if err != nil {
				return err
			}
			return env.Render(resp, approverColumns())
		},
	}
}
