// SPDX-License-Identifier: MIT

package s7commctl

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/app/validate"
	"github.com/spf13/cobra"
)

var profileConfig = config.DefaultProfileConfig()

var profileCmd = &cobra.Command{
	Use:   "profile",
	Short: "Summarize S7 device capabilities and connection profile",
	Long: `Probe the target for a valid rack and slot, then read on one connection its identity,
CPU state, protection level, blocks and diagnostic buffer. It only reads, and reads
nothing of the memory areas or of the program. A part that the PLC refuses is named
with the reason.`,
	RunE: runProfile,
}

func init() {
	rootCmd.AddCommand(profileCmd)
	config.RegisterFlags(profileCmd, &profileConfig)
	config.LoadFromEnv(&profileConfig)
}

func runProfile(cmd *cobra.Command, args []string) error {
	if err := validate.ValidateIP(profileConfig.IP); err != nil {
		return ExitUsage(err)
	}
	warnIfPublicTarget(profileConfig.IP, false, "verify authorization and network exposure", profileConfig.NoExposureWarning)

	dial, err := profileConfig.Dialer()
	if err != nil {
		return ExitUsage(err)
	}
	requestBound, err := profileConfig.RequestBound()
	if err != nil {
		return ExitUsage(err)
	}
	ctx := cmd.Context()
	timeout := time.Duration(profileConfig.Timeout) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout*2) // for the probe and the profile together
	defer cancel()

	// Quick probe: limited rack/slot range
	probeReq := client.DefaultRackSlotProbeRequest(profileConfig.IP)
	probeReq.Port = profileConfig.Port
	if probeReq.Port == 0 {
		probeReq.Port = 102
	}
	probeReq.RackMin, probeReq.RackMax = 0, 1
	probeReq.SlotMin, probeReq.SlotMax = 0, 5
	probeReq.Timeout = timeout
	probeReq.Parallelism = 4
	probeReq.Dialer = dial

	probeRes, err := client.ProbeRackSlots(ctx, probeReq)
	if err != nil {
		return ExitRuntime(fmt.Errorf("probe failed: %w", err))
	}

	setupSupport := probeRes.SetupAccepted > 0
	confirmedByQuery := probeRes.ConfirmedByQuery > 0
	var firstValid *client.RackSlotCandidate
	var recommendedRack, recommendedSlot int
	if len(probeRes.Valid) > 0 {
		firstValid = &probeRes.Valid[0]
		recommendedRack, recommendedSlot = firstValid.Rack, firstValid.Slot
	}

	// With a rack and slot, the profile of the controller. A part that could not be
	// read, or connecting, is in failed with its reason.
	prof := &client.Profile{}
	failed := map[string]string{}

	if firstValid != nil {
		opts := []client.Option{
			client.WithRackSlot(firstValid.Rack, firstValid.Slot),
			client.WithTimeout(timeout),
		}
		// Each request of the profile is bounded as on the
		// device commands: --request-timeout, or --timeout when it is not set
		// (0 or a negative --timeout: no such bound). ctx, the run's bound of
		// twice --timeout, bounds them too; the earlier deadline ends a request.
		if requestBound > 0 {
			opts = append(opts, client.WithRequestTimeout(requestBound))
		}
		if profileConfig.Port > 0 {
			opts = append(opts, client.WithPort(profileConfig.Port))
		}
		if dial != nil {
			opts = append(opts, client.WithDialer(dial))
		}
		c := client.New(profileConfig.IP, opts...)
		defer func() { _ = c.Close() }()
		err := c.Connect(ctx)
		// There is no profile without a connection: one that was not made, or that
		// ended at once.
		if p, readErr := c.ReadProfile(ctx); p != nil {
			prof = p
		} else {
			failed["connect"] = cmp.Or(err, readErr).Error()
		}
		for part, err := range prof.Errors {
			failed[string(part)] = err.Error()
		}
	}
	if err := cmd.Context().Err(); err != nil { // and no result with what an interrupt left out
		return ExitRuntime(fmt.Errorf("profile failed: %w", err))
	}
	// The identity counts as read only when nothing of it failed, and so do the blocks.
	identifyOK := prof.Identity != nil && prof.Errors[client.ProfileIdentity] == nil
	identifyFieldsFound := identifyOK && profileHasIdentifyFields(prof.Identity)
	blocksOK := prof.BlockCounts != nil && prof.Errors[client.ProfileBlocks] == nil

	effectivePort := profileConfig.Port
	if effectivePort == 0 {
		effectivePort = 102
	}
	format := strings.ToLower(profileConfig.Format)
	if format == output.FormatJSON {
		result := profileResult(prof, failed)
		result["setup_support"] = setupSupport
		result["rack_slot_confirmed"] = confirmedByQuery
		result["identify_transport_ok"] = identifyOK
		result["identify_fields_found"] = identifyFieldsFound
		result["block_list_support"] = blocksOK
		if firstValid != nil {
			result["recommended_rack"], result["recommended_slot"] = recommendedRack, recommendedSlot
		}
		if identifyOK {
			result["identify"] = map[string]any{
				"cpu_type":    profileStrOrNull(prof.Identity.CPUType),
				"order":       profileStrOrNull(prof.Identity.OrderNumber),
				"module_name": profileStrOrNull(prof.Identity.ModuleName),
			}
		}
		if blocksOK {
			result["block_count"] = len(prof.Blocks)
		}
		output.PrintJSON(map[string]any{
			"target":  map[string]any{"ip": profileConfig.IP, "port": effectivePort},
			"request": map[string]any{},
			"result":  result,
		})
		return nil
	}

	// Text summary (single source: recommendedRack/recommendedSlot for both plain and JSON - IMPROVEMENT_PLAN 4.1)
	fmt.Printf("Target: %s\n", profileConfig.IP)
	fmt.Printf("Port: %d\n", effectivePort)
	fmt.Println()
	fmt.Println("Setup support:        ", yesNo(setupSupport))
	fmt.Println("Rack/slot confirmed:  ", yesNo(confirmedByQuery))
	if firstValid != nil {
		fmt.Printf("Recommended rack/slot: %d/%d\n", recommendedRack, recommendedSlot)
	} else {
		fmt.Println("Recommended rack/slot: (none)")
	}
	fmt.Println()
	identifyLabel := yesNo(identifyOK)
	if identifyOK && !identifyFieldsFound {
		identifyLabel = "partial"
	}
	fmt.Println("Identify support:     ", identifyLabel)
	if identifyOK {
		for _, f := range []struct{ name, value string }{
			{"CPU type:  ", prof.Identity.CPUType},
			{"Order:     ", prof.Identity.OrderNumber},
			{"Module:    ", prof.Identity.ModuleName},
			{"Firmware:  ", prof.Identity.FWVersion},
		} {
			if f.value != "" {
				fmt.Printf("  %s %s\n", f.name, output.Printable(f.value))
			}
		}
	}
	if prof.State != nil {
		fmt.Println("CPU state:            ", *prof.State)
	}
	if prof.Protection != nil {
		fmt.Println("Protection:           ", *prof.Protection)
	}
	fmt.Println("Block list support:   ", yesNo(blocksOK))
	if blocksOK {
		fmt.Printf("  Block count: %d%s\n", len(prof.Blocks), blockCountText(prof.BlockCounts))
	} else {
		fmt.Println("  (command failed or not attempted)")
	}
	if prof.Diagnostics != nil && prof.Errors[client.ProfileDiagnostics] == nil {
		fmt.Println("Diagnostic entries:   ", prof.Diagnostics.TotalCount)
	}
	if len(failed) > 0 {
		fmt.Println("Not read:")
		for _, part := range slices.Sorted(maps.Keys(failed)) {
			fmt.Printf("  %s: %s\n", part, output.Printable(failed[part]))
		}
	}
	fmt.Println()
	return nil
}

// profileResult is what the profile adds to the summary in JSON: null for a part
// that was not read, with the reason in errors.
func profileResult(p *client.Profile, failed map[string]string) map[string]any {
	result := map[string]any{"cpu_state": nil, "protection_level": nil, "block_counts": nil, "diagnostic": nil, "errors": failed}
	if p.State != nil {
		result["cpu_state"] = p.State.String()
	}
	if p.Protection != nil {
		result["protection_level"] = p.Protection.String()
	}
	if p.BlockCounts != nil {
		counts := map[string]int{}
		for typ, n := range p.BlockCounts {
			counts[typ.String()] += n
		}
		result["block_counts"] = counts
	}
	if p.Diagnostics != nil {
		result["diagnostic"] = output.DiagBufferResultMap(p.Diagnostics)
	}
	return result
}

// blockCountText lists the types that have blocks: " (DB 2, OB 1)".
func blockCountText(counts map[model.BlockType]int) string {
	var parts []string
	for typ, n := range counts {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", typ, n))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	slices.Sort(parts)
	return " (" + strings.Join(parts, ", ") + ")"
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func profileStrOrNull(s string) any {
	if s == "" || s == "N/A" {
		return nil
	}
	return s
}

func profileHasIdentifyFields(info *model.DeviceInfo) bool {
	if info == nil {
		return false
	}
	for _, s := range []string{info.CPUType, info.OrderNumber, info.ModuleName, info.SerialNumber, info.FWVersion, info.ModuleType, info.SystemName} {
		if s != "" && s != "N/A" {
			return true
		}
	}
	return false
}
