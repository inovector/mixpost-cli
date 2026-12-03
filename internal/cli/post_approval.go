package cli

import (
	"net/http"

	"github.com/spf13/cobra"
)

var postApprovalStates = []string{"pending_approval", "changes_requested", "declined", "assigned_to_me"}

// approvalFlags are the approval choices that scheduling and queueing a post
// take along.
type approvalFlags struct {
	send     bool
	approver int
}

func (a *approvalFlags) register(cmd *cobra.Command) {
	f := cmd.Flags()
	f.BoolVar(&a.send, "send-for-approval", false, "send the post to an approver even if you publish directly")
	f.IntVar(&a.approver, "approver", 0, "id of the approver the post goes to when it needs approval (see 'mixpost approver list')")
}

func (a *approvalFlags) changed(cmd *cobra.Command) bool {
	f := cmd.Flags()
	return f.Changed("send-for-approval") || f.Changed("approver")
}

// apply adds the approval choices that were given to body, creating it when
// it is nil.
func (a *approvalFlags) apply(cmd *cobra.Command, body map[string]any) map[string]any {
	if !a.changed(cmd) {
		return body
	}
	if body == nil {
		body = map[string]any{}
	}
	if cmd.Flags().Changed("send-for-approval") {
		body["send_for_approval"] = a.send
	}
	if cmd.Flags().Changed("approver") {
		body["approver_id"] = a.approver
	}
	return body
}

func newPostSendForApprovalCommand() *cobra.Command {
	var approver int

	cmd := &cobra.Command{
		Use:   "send-for-approval <post-uuid>...",
		Short: "Send posts to an approver as they are",
		Long: `Send posts to an approver, moving them to needs_approval.

A post keeps the date and time it carries, or goes without one and the approver
picks it when approving. To give it a time or a queue slot on the way, use
'post schedule' or 'post queue' with --send-for-approval instead.

Without --approver a post goes to your manager, or to every approver when you
have none. 'mixpost approver list' shows the ids to pass.`,
		Example: `  mixpost post send-for-approval 8eb4e98d-...
  mixpost post send-for-approval 8eb4e98d-... b1b06706-... --approver 7`,
		Args: minArgs(1, "mixpost post send-for-approval <post-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			var body any
			if cmd.Flags().Changed("approver") {
				body = map[string]any{"approver_id": approver}
			}
			return postActionEach(cmd, "posts/send-for-approval/", args, body)
		},
	}
	cmd.Flags().IntVar(&approver, "approver", 0, "id of the approver to send the posts to")
	return cmd
}

func newPostWithdrawCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "withdraw <post-uuid>...",
		Short: "Take posts waiting for approval back to draft",
		Long: `Withdraw posts from approval.

Each post goes back to draft, keeping its date and time, and approvers no
longer wait on it. Only the member who sent it for approval, or a workspace
admin, can withdraw it.`,
		Example: `  mixpost post withdraw 8eb4e98d-...`,
		Args:    minArgs(1, "mixpost post withdraw <post-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return postActionEach(cmd, "posts/withdraw/", args, nil)
		},
	}
}

func newPostRequestChangesCommand() *cobra.Command {
	var note string

	cmd := &cobra.Command{
		Use:   "request-changes <post-uuid>...",
		Short: "Return posts waiting for approval to their author with a note",
		Long: `Request changes to posts waiting for approval.

Each post goes back to its author as a draft, keeping its date and time, with
the note telling them what to change. The author can then send it for approval
again.`,
		Example: `  mixpost post request-changes 8eb4e98d-... --note "Shorten the intro"`,
		Args:    minArgs(1, "mixpost post request-changes <post-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlags(cmd, "note"); err != nil {
				return err
			}
			return postActionEach(cmd, "posts/request-changes/", args, map[string]any{"note": note})
		},
	}
	cmd.Flags().StringVar(&note, "note", "", "what the author should change (required, up to 5000 characters)")
	return cmd
}

func newPostDeclineCommand() *cobra.Command {
	var note string

	cmd := &cobra.Command{
		Use:   "decline <post-uuid>...",
		Short: "Decline posts waiting for approval",
		Long: `Decline posts waiting for approval.

Each post goes back to its author as a draft, keeping its date and time, with
the note when one is given.`,
		Example: `  mixpost post decline 8eb4e98d-...
  mixpost post decline 8eb4e98d-... --note "Off-brand for this campaign"`,
		Args: minArgs(1, "mixpost post decline <post-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			var body any
			if cmd.Flags().Changed("note") {
				body = map[string]any{"note": note}
			}
			return postActionEach(cmd, "posts/decline/", args, body)
		},
	}
	cmd.Flags().StringVar(&note, "note", "", "why the post is declined")
	return cmd
}

func newPostMoveToDraftCommand() *cobra.Command {
	var (
		note         string
		notifyAuthor bool
	)

	cmd := &cobra.Command{
		Use:   "move-to-draft <post-uuid>...",
		Short: "End the approval of posts without a verdict",
		Long: `Move posts waiting for approval back to draft.

The approval round ends without approving or declining: each post goes back to
draft, keeping its date and time. The author is told only with
--notify-author.`,
		Example: `  mixpost post move-to-draft 8eb4e98d-...
  mixpost post move-to-draft 8eb4e98d-... --note "Holding until the launch date is set" --notify-author`,
		Args: minArgs(1, "mixpost post move-to-draft <post-uuid>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{}
			if cmd.Flags().Changed("note") {
				body["note"] = note
			}
			if cmd.Flags().Changed("notify-author") {
				body["notify_author"] = notifyAuthor
			}
			var payload any
			if len(body) > 0 {
				payload = body
			}
			return postActionEach(cmd, "posts/move-to-draft/", args, payload)
		},
	}
	f := cmd.Flags()
	f.StringVar(&note, "note", "", "a note for the author")
	f.BoolVar(&notifyAuthor, "notify-author", false, "tell the author the post is back in draft")
	return cmd
}

// postActionEach posts body to prefix+uuid for every post and prints each
// response.
func postActionEach(cmd *cobra.Command, prefix string, uuids []string, body any) error {
	for _, uuid := range uuids {
		resp, err := env.Client.Call(ctxOf(cmd), http.MethodPost, prefix+uuid, nil, body)
		if err != nil {
			return err
		}
		if err := env.Render(resp, postColumns()); err != nil {
			return err
		}
	}
	return nil
}
