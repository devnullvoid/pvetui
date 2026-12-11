package cli

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/spf13/cobra"

	"github.com/devnullvoid/pvetui/pkg/api"
)

type overviewGuestCount struct {
	Running int `json:"running"`
	Total   int `json:"total"`
}

type nodeOverview struct {
	Name            string              `json:"name"`
	SourceProfile   string              `json:"source_profile,omitempty"`
	Online          bool                `json:"online"`
	CPUUsage        *float64            `json:"cpu_usage"`
	MemoryFreeBytes *int64              `json:"memory_free_bytes"`
	VMs             *overviewGuestCount `json:"vms"`
	LXCs            *overviewGuestCount `json:"lxcs"`
}

func newNodesOverviewCmd() *cobra.Command {
	var order string
	cmd := &cobra.Command{
		Use:   "overview",
		Short: "Compare node CPU, RAM headroom, and guest counts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !slices.Contains([]string{"ram", "cpu", "guests"}, order) {
				return printError(fmt.Errorf("--sort must be ram, cpu, or guests"))
			}
			session, err := initCLISession(cmd)
			if err != nil {
				return printError(err)
			}
			if session == nil {
				return nil
			}
			rows, warnings, err := collectNodeOverview(cmd.Context(), session)
			if err != nil {
				return printError(err)
			}
			for _, warning := range warnings {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Warning:", warning)
			}
			sortNodeOverview(rows, order)
			if getOutputFormat(cmd) == outputTable {
				printNodeOverview(rows, session.group != nil)
				return nil
			}
			return printJSON(rows)
		},
	}
	cmd.Flags().StringVar(&order, "sort", "ram", "Sort online nodes by ram (most free), cpu (lowest), or guests (fewest total)")
	return cmd
}

func collectNodeOverview(ctx context.Context, session *cliSession) ([]nodeOverview, []string, error) {
	type snapshot struct {
		rows    []nodeOverview
		warning string
	}
	read := func(profile string, client *api.Client) (snapshot, error) {
		nodes, err := client.ListClusterNodeVitals(ctx)
		if err != nil {
			return snapshot{}, err
		}
		guests, err := client.ListClusterGuests(ctx)
		out := snapshot{rows: buildNodeOverview(profile, nodes, guests, err == nil)}
		if err != nil {
			out.warning = fmt.Sprintf("guest counts unavailable for profile %q: %v", profile, err)
		}
		return out, nil
	}
	var warnings []string
	var rows = make([]nodeOverview, 0)
	if session.group == nil {
		out, err := read(session.cfg.ActiveProfile, session.single)
		if out.warning != "" {
			warnings = append(warnings, out.warning)
		}
		return out.rows, warnings, err
	}
	available := make(map[string]bool)
	succeeded := false
	for _, result := range session.group.ExecuteOnAllProfiles(ctx, func(profile string, client *api.Client) (any, error) {
		return read(profile, client)
	}) {
		available[result.ProfileName] = true
		if !result.Success {
			warnings = append(warnings, result.Error.Error())
			continue
		}
		succeeded = true
		out, ok := result.Data.(snapshot)
		if !ok {
			return nil, nil, fmt.Errorf("invalid node overview for profile %q", result.ProfileName)
		}
		rows = append(rows, out.rows...)
		if out.warning != "" {
			warnings = append(warnings, out.warning)
		}
	}
	for _, profile := range session.group.GetAllClients() {
		if !available[profile.ProfileName] {
			warnings = append(warnings, fmt.Sprintf("profile %q is unavailable", profile.ProfileName))
		}
	}
	slices.Sort(warnings)
	if !succeeded {
		return nil, nil, fmt.Errorf("node overview unavailable for all group profiles: %v", warnings)
	}
	return rows, warnings, nil
}

func buildNodeOverview(profile string, nodes []api.NodeVitals, guests []*api.VM, countsAvailable bool) []nodeOverview {
	rows := make([]nodeOverview, 0, len(nodes))
	byName := make(map[string]int, len(nodes))
	for _, node := range nodes {
		row := nodeOverview{Name: node.Name, SourceProfile: profile, Online: node.Online, CPUUsage: node.CPUUsage, MemoryFreeBytes: node.MemoryFreeBytes}
		if countsAvailable {
			row.VMs, row.LXCs = &overviewGuestCount{}, &overviewGuestCount{}
		}
		byName[node.Name] = len(rows)
		rows = append(rows, row)
	}
	if !countsAvailable {
		return rows
	}
	for _, guest := range guests {
		if guest == nil || guest.Template {
			continue
		}
		i, ok := byName[guest.Node]
		if !ok {
			continue
		}
		var counts *overviewGuestCount
		switch guest.Type {
		case api.VMTypeQemu:
			counts = rows[i].VMs
		case api.VMTypeLXC:
			counts = rows[i].LXCs
		default:
			continue
		}
		counts.Total++
		if guest.Status == api.VMStatusRunning {
			counts.Running++
		}
	}
	return rows
}

func sortNodeOverview(rows []nodeOverview, order string) {
	slices.SortFunc(rows, func(a, b nodeOverview) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		var ranked int
		if a.Online {
			switch order {
			case "cpu":
				ranked = cmp.Compare(overviewValue(a.CPUUsage, math.Inf(1)), overviewValue(b.CPUUsage, math.Inf(1)))
			case "guests":
				ranked = cmp.Compare(overviewGuestTotal(a), overviewGuestTotal(b))
			default:
				ranked = cmp.Compare(overviewValue(b.MemoryFreeBytes, -1), overviewValue(a.MemoryFreeBytes, -1))
			}
		}
		if ranked != 0 {
			return ranked
		}
		if ranked = cmp.Compare(a.Name, b.Name); ranked != 0 {
			return ranked
		}
		return cmp.Compare(a.SourceProfile, b.SourceProfile)
	})
}

func overviewValue[T cmp.Ordered](value *T, unavailable T) T {
	if value == nil {
		return unavailable
	}
	return *value
}

func overviewGuestTotal(row nodeOverview) int {
	if row.VMs == nil || row.LXCs == nil {
		return math.MaxInt
	}
	return row.VMs.Total + row.LXCs.Total
}

func printNodeOverview(rows []nodeOverview, grouped bool) {
	headers := []string{"NODE", "STATUS", "CPU%", "RAM FREE", "VM RUN/TOTAL", "LXC RUN/TOTAL"}
	if grouped {
		headers = append(headers, "PROFILE")
	}
	table := make([][]string, 0, len(rows))
	count := func(c *overviewGuestCount) string {
		if c == nil {
			return "-"
		}
		return fmt.Sprintf("%d/%d", c.Running, c.Total)
	}
	for _, node := range rows {
		cpu, ram := "-", "-"
		if node.CPUUsage != nil {
			cpu = fmt.Sprintf("%.1f%%", *node.CPUUsage*100)
		}
		if node.MemoryFreeBytes != nil {
			ram = formatBytes(*node.MemoryFreeBytes)
		}
		row := []string{node.Name, onlineStr(node.Online), cpu, ram, count(node.VMs), count(node.LXCs)}
		if grouped {
			row = append(row, node.SourceProfile)
		}
		table = append(table, row)
	}
	printTable(headers, table)
}
