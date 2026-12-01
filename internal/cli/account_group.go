package cli

import (
	"errors"
	"net/http"

	"github.com/inovector/mixpost-cli/internal/output"
	"github.com/spf13/cobra"
)

func accountGroupColumns() []output.Column {
	return []output.Column{
		{Header: "id", Path: "id"},
		{Header: "uuid", Path: "uuid"},
		{Header: "name", Path: "name", MaxWidth: 40},
		{Header: "accounts", Path: "account_ids"},
	}
}

func newAccountGroupCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "account-group",
		Aliases: []string{"account-groups"},
		Short:   "Manage named sets of accounts, such as one client's profiles",
	}
	cmd.AddCommand(
		newAccountGroupListCommand(),
		newAccountGroupGetCommand(),
		newAccountGroupCreateCommand(),
		newAccountGroupUpdateCommand(),
		newAccountGroupDeleteCommand(),
	)
	return cmd
}

func newAccountGroupListCommand() *cobra.Command {
	var list listFlags
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List account groups",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return list.run(cmd, env, "account-groups", nil, accountGroupColumns())
		},
	}
	list.register(cmd)
	return cmd
}

func newAccountGroupGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <group-uuid>",
		Short: "Show one account group",
		Args:  exactArgs(1, "mixpost account-group get <group-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := env.Client.Get(ctxOf(cmd), "account-groups/"+args[0], nil)
			if err != nil {
				return err
			}
			return env.Render(resp, accountGroupColumns())
		},
	}
}

func newAccountGroupCreateCommand() *cobra.Command {
	var (
		name     string
		accounts []string
	)

	cmd := &cobra.Command{
		Use:     "create",
		Short:   "Create an account group",
		Example: `  mixpost account-group create --name "Client A" --account acme_x --account acme_linkedin`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireFlags(cmd, "name"); err != nil {
				return err
			}
			ids, err := resolveAccountIDs(ctxOf(cmd), env.Client, splitList(accounts))
			if err != nil {
				return err
			}
			resp, err := env.Client.Call(ctxOf(cmd), http.MethodPost, "account-groups", nil, map[string]any{
				"name": name, "accounts": nonNilIDs(ids),
			})
			if err != nil {
				return err
			}
			return env.Render(resp, accountGroupColumns())
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "group name (required)")
	cmd.Flags().StringArrayVarP(&accounts, "account", "a", nil, "account by id, uuid, username or provider; repeatable")
	return cmd
}

func newAccountGroupUpdateCommand() *cobra.Command {
	var (
		name                  string
		accounts, add, remove []string
	)

	cmd := &cobra.Command{
		Use:   "update <group-uuid>",
		Short: "Rename an account group or change its accounts",
		Long: `Rename an account group or change its accounts. Only what you pass changes.

--account replaces the whole set; --account "" empties the group. --add-account
and --remove-account change the current set instead, and cannot be combined
with --account.`,
		Example: `  mixpost account-group update <group-uuid> --name "Client A (EU)"
  mixpost account-group update <group-uuid> --add-account acme_threads --remove-account acme_x`,
		Args: exactArgs(1, "mixpost account-group update <group-uuid> --name <name>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			replacing := flags.Changed("account")
			editing := flags.Changed("add-account") || flags.Changed("remove-account")
			if replacing && editing {
				return usageError(errors.New("--account cannot be combined with --add-account or --remove-account"))
			}
			if !flags.Changed("name") && !replacing && !editing {
				return usageError(errors.New("nothing to update: pass --name, --account, --add-account or --remove-account"))
			}

			ctx := ctxOf(cmd)
			path := "account-groups/" + args[0]
			body := map[string]any{}
			if flags.Changed("name") {
				body["name"] = name
			}

			if replacing {
				ids, err := resolveAccountIDs(ctx, env.Client, splitList(accounts))
				if err != nil {
					return err
				}
				body["accounts"] = nonNilIDs(ids)
			}

			if editing {
				toAdd, err := resolveAccountIDs(ctx, env.Client, splitList(add))
				if err != nil {
					return err
				}
				toRemove, err := resolveAccountIDs(ctx, env.Client, splitList(remove))
				if err != nil {
					return err
				}
				resp, err := env.Client.Get(ctx, path, nil)
				if err != nil {
					return err
				}
				var current struct {
					AccountIDs []int `json:"account_ids"`
				}
				if err := resp.DecodeInto(&current); err != nil {
					return err
				}
				body["accounts"] = editIDs(current.AccountIDs, toAdd, toRemove)
			}

			resp, err := env.Client.Call(ctx, http.MethodPut, path, nil, body)
			if err != nil {
				return err
			}
			return env.Render(resp, accountGroupColumns())
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "new group name")
	f.StringArrayVarP(&accounts, "account", "a", nil, "replace the group's accounts; by id, uuid, username or provider; repeatable")
	f.StringArrayVar(&add, "add-account", nil, "add this account to the group; repeatable")
	f.StringArrayVar(&remove, "remove-account", nil, "remove this account from the group; repeatable")
	return cmd
}

func newAccountGroupDeleteCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "delete <group-uuid>...",
		Aliases: []string{"rm"},
		Short:   "Delete one or more account groups; their accounts stay connected",
		Args:    minArgs(1, "mixpost account-group delete <group-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := env.Confirm(pluralPrompt("Delete", len(args), "account group")); err != nil {
				return err
			}
			for _, uuid := range args {
				resp, err := env.Client.Call(ctxOf(cmd), http.MethodDelete, "account-groups/"+uuid, nil, nil)
				if err != nil {
					return err
				}
				if err := env.Render(resp, nil); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// editIDs applies additions and removals to a set of ids, keeping its order
// and never repeating an id.
func editIDs(current, add, remove []int) []int {
	removed := make(map[int]bool, len(remove))
	for _, id := range remove {
		removed[id] = true
	}
	seen := map[int]bool{}
	out := []int{}
	for _, id := range append(append([]int{}, current...), add...) {
		if removed[id] || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// nonNilIDs makes an empty set encode as [] rather than null.
func nonNilIDs(ids []int) []int {
	if ids == nil {
		return []int{}
	}
	return ids
}
