package cli

import (
	"fmt"
	"strconv"

	"github.com/devnullvoid/pvetui/internal/plugins/stacks"
	"github.com/devnullvoid/pvetui/pkg/api"
	"github.com/spf13/cobra"
)

func newStacksListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use: "ls", Aliases: []string{"list"}, Short: "List observed OCI LXC stacks",
		Args: cobra.NoArgs, RunE: runStacksList,
	}
	cmd.Flags().String("node", "", "List stacks on one node instead of querying cluster inventory")
	return cmd
}

func runStacksList(cmd *cobra.Command, _ []string) error {
	profile, _ := cmd.Flags().GetString("profile")
	if profile == "" {
		return printError(fmt.Errorf("stacks ls requires an explicit --profile"))
	}
	session, err := initCLISession(cmd)
	if err != nil {
		return printError(err)
	}
	if session == nil {
		return nil
	}
	if session.group != nil {
		return printError(fmt.Errorf("stacks ls requires a single connection profile, not an aggregate group"))
	}
	node, _ := cmd.Flags().GetString("node")
	var guests []*api.VM
	if node != "" {
		guests, err = session.single.ListNodeGuestsContext(cmd.Context(), node)
	} else {
		guests, err = session.single.ListClusterGuests(cmd.Context())
	}
	if err != nil {
		return printError(err)
	}
	results := stacks.Discover(guests)
	if getOutputFormat(cmd) == outputTable {
		rows := make([][]string, 0, len(results))
		for _, result := range results {
			rows = append(rows, []string{result.Name, profile, result.Node, strconv.Itoa(result.Running), strconv.Itoa(result.Stopped), strconv.Itoa(result.Other)})
		}
		printTable([]string{"STACK", "PROFILE", "NODE", "RUNNING", "STOPPED", "OTHER"}, rows)
		return nil
	}
	return printJSON(map[string]any{"profile": profile, "stacks": results})
}
