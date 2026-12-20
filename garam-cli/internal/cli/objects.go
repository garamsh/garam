package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/lib/errorx"
	apigen "github.com/garamsh/garam/lib/platform-sdk-go"
)

// newOrgsCommand saves the default organization; the derived orgs
// commands sit beside it (ADR-0122).
func newOrgsCommand() *cobra.Command {
	flags := &userFlags{}
	orgs := groupCommand(&cobra.Command{Use: "orgs", Short: "Organizations you are a member of"})
	flags.bind(orgs)
	orgs.AddCommand(&cobra.Command{
		Use:   "use <org>",
		Short: "Save the organization commands act in when --org is not passed",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newUserCommand(cmd, flags)
			if err != nil {
				return err
			}
			client, err := c.session.SignedIn(cmd.Context())
			if err != nil {
				return err
			}
			// Read first, so what is saved is an organization the session
			// can reach rather than a typo every later command trips on.
			resp, err := client.GetOrgWithResponse(cmd.Context(), args[0])
			if err != nil {
				return errorx.Wrap(err, "get org", errorx.KindUnavailable)
			}
			if resp.JSON200 == nil {
				return apiFailure(resp.HTTPResponse, resp.Body)
			}
			org := lastSegment(resp.JSON200.Grn)
			if err := c.session.SetOrg(org); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Commands on %s now act in %s.\n", c.session.Endpoint, org)
			return nil
		},
	})
	return orgs
}

// newBotsCommand lists, reads and renames an organization's bots.
func newBotsCommand() *cobra.Command {
	flags := &userFlags{}
	bots := groupCommand(&cobra.Command{Use: "bots", Short: "An organization's bots"})
	flags.bind(bots)
	header := []string{"BOT", "NAME", "PROVISIONING", "RUNTIME", "CREATED"}
	row := func(a apigen.Bot) []string {
		name := "-"
		if a.Name != nil {
			name = *a.Name
		}
		return []string{lastSegment(a.Grn), name, string(a.ProvisioningState), string(a.RuntimeState), stamp(a.CreatedAt)}
	}
	bots.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the organization's bots",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newUserCommand(cmd, flags)
			if err != nil {
				return err
			}
			org, err := c.org()
			if err != nil {
				return err
			}
			client, err := c.session.SignedIn(cmd.Context())
			if err != nil {
				return err
			}
			var list []apigen.Bot
			params := &apigen.ListBotsParams{}
			for {
				resp, err := client.ListBotsWithResponse(cmd.Context(), org, params)
				if err != nil {
					return errorx.Wrap(err, "list bots", errorx.KindUnavailable)
				}
				if resp.JSON200 == nil {
					return apiFailure(resp.HTTPResponse, resp.Body)
				}
				list = append(list, resp.JSON200.Bots...)
				if resp.JSON200.NextPageToken == nil {
					break
				}
				params.PageToken = resp.JSON200.NextPageToken
			}
			return c.render(list, header, func() [][]string {
				rows := make([][]string, 0, len(list))
				for _, a := range list {
					rows = append(rows, row(a))
				}
				return rows
			})
		},
	}, &cobra.Command{
		Use:   "get <bot>",
		Short: "Show one bot",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newUserCommand(cmd, flags)
			if err != nil {
				return err
			}
			org, err := c.org()
			if err != nil {
				return err
			}
			client, err := c.session.SignedIn(cmd.Context())
			if err != nil {
				return err
			}
			resp, err := client.GetBotWithResponse(cmd.Context(), org, args[0])
			if err != nil {
				return errorx.Wrap(err, "get bot", errorx.KindUnavailable)
			}
			if resp.JSON200 == nil {
				return apiFailure(resp.HTTPResponse, resp.Body)
			}
			return c.render(resp.JSON200, header, func() [][]string {
				return [][]string{row(*resp.JSON200)}
			})
		},
	}, newBotsRenameCommand(flags, header, row))
	return bots
}

// newBotsRenameCommand names a bot, or clears its name with
// --clear (ADR-0119).
func newBotsRenameCommand(flags *userFlags, header []string, row func(apigen.Bot) []string) *cobra.Command {
	var clear bool
	cmd := &cobra.Command{
		Use:   "rename <bot> [name]",
		Short: "Name a bot, or clear its name with --clear",
		Args: func(cmd *cobra.Command, args []string) error {
			if clear {
				return cobra.ExactArgs(1)(cmd, args)
			}
			return cobra.ExactArgs(2)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newUserCommand(cmd, flags)
			if err != nil {
				return err
			}
			org, err := c.org()
			if err != nil {
				return err
			}
			client, err := c.session.SignedIn(cmd.Context())
			if err != nil {
				return err
			}
			var name *string
			if !clear {
				name = &args[1]
			}
			resp, err := client.RenameBotWithResponse(cmd.Context(), org, args[0], apigen.BotPatch{Name: name})
			if err != nil {
				return errorx.Wrap(err, "rename bot", errorx.KindUnavailable)
			}
			if resp.JSON200 == nil {
				return apiFailure(resp.HTTPResponse, resp.Body)
			}
			return c.render(resp.JSON200, header, func() [][]string {
				return [][]string{row(*resp.JSON200)}
			})
		},
	}
	cmd.Flags().BoolVar(&clear, "clear", false, "clear the name, so the bot is shown by its identifier")
	return cmd
}

// stamp is a time as a table shows it: UTC, to the second.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
