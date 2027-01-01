// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/app/validate"
	"github.com/spf13/cobra"
)

var diagnosticConfig = config.DefaultDiagnosticConfig()

var diagnosticCmd = &cobra.Command{
	Use:   "diagnostic",
	Short: "Read diagnostic buffer from S7 device",
	Long: `Read the CPU state, the protection level and the diagnostic buffer. The PLC can refuse one and
answer the others: what is known is printed, and what is not has its reason. Only without the
diagnostic buffer the command fails.`,
	RunE: runDiagnostic,
}

func init() {
	config.RegisterFlags(diagnosticCmd, &diagnosticConfig)
	config.LoadFromEnv(&diagnosticConfig)
	rootCmd.AddCommand(diagnosticCmd)
}

func runDiagnostic(cmd *cobra.Command, args []string) error {
	if err := validate.ValidateIP(diagnosticConfig.IP); err != nil {
		return ExitUsage(err)
	}
	if !diagnosticConfig.UseExplicitTSAP() && !diagnosticConfig.AutoRack {
		if err := validate.ValidateRackSlot(diagnosticConfig.Rack, diagnosticConfig.Slot); err != nil {
			return ExitUsage(err)
		}
	}
	warnIfPublicTarget(diagnosticConfig.IP, diagnosticConfig.Quiet, "verify authorization and network exposure", diagnosticConfig.NoExposureWarning)

	opts, err := diagnosticConfig.ToClientOptions()
	if err != nil {
		return ExitUsage(err)
	}
	c := client.New(diagnosticConfig.IP, opts...)

	if err := c.Connect(cmd.Context()); err != nil {
		err = fmt.Errorf("connect failed: %w", err)
		if strings.ToLower(diagnosticConfig.Format) == output.FormatJSON {
			printDiagnosticJSON(diagnosticConfig, "", nil, err)
		}
		return ExitConnect(err)
	}
	defer func() { _ = c.Close() }()

	diag, diagErr := c.ReadDiagBuffer(cmd.Context())
	// The CPU can refuse one of these and answer the others.
	state := readDiagnosticState(cmd.Context(), c)
	if err := cmd.Context().Err(); err != nil { // and no result with what an interrupt left out
		err = fmt.Errorf("read diagnostic buffer failed: %w", err)
		if strings.ToLower(diagnosticConfig.Format) == output.FormatJSON {
			printDiagnosticJSON(diagnosticConfig, "", nil, err)
		}
		return ExitRuntime(err)
	}
	if diagErr != nil {
		state.print(diagnosticConfig, diagErr)
		return ExitRuntime(fmt.Errorf("read diagnostic buffer failed: %w", diagErr))
	}

	if diagnosticConfig.Quiet {
		_, _ = fmt.Fprintln(os.Stdout, state.cpu.String())
		state.warn()
		return nil
	}

	if strings.ToLower(diagnosticConfig.Format) == output.FormatJSON {
		result := state.fields()
		result["diagnostic"] = output.DiagBufferResultMap(diag)
		printDiagnosticJSON(diagnosticConfig, "result", result, nil)
		return nil
	}

	state.printText()
	_, _ = fmt.Fprint(os.Stdout, "\n"+output.FormatDiagBuffer(diag, diagnosticConfig.Format))
	return nil
}

// diagnosticState is what diagnostic reads besides the buffer, each with the reason when it
// could not be read.
type diagnosticState struct {
	cpu           model.CPUState
	protection    model.ProtectionLevel
	cpuErr        error
	protectionErr error
}

func readDiagnosticState(ctx context.Context, c *client.Client) diagnosticState {
	var s diagnosticState
	s.cpu, s.cpuErr = c.GetCPUState(ctx)
	s.protection, s.protectionErr = c.GetProtectionLevel(ctx)
	return s
}

// fields is s for JSON. An unreadable state stays the text UNKNOWN, as it was before it had
// its reason; an unreadable level is null.
func (s diagnosticState) fields() map[string]any {
	m := map[string]any{"cpu_state": s.cpu.String(), "cpu_state_error": nil, "protection_level": s.protection.String(), "protection_error": nil}
	if s.cpuErr != nil {
		m["cpu_state_error"] = s.cpuErr.Error()
	}
	if s.protectionErr != nil {
		m["protection_level"], m["protection_error"] = nil, s.protectionErr.Error()
	}
	return m
}

func (s diagnosticState) printText() {
	cpu, protection := s.cpu.String(), s.protection.String()
	if s.cpuErr != nil {
		cpu = fmt.Sprintf("unknown (%v)", s.cpuErr)
	}
	if s.protectionErr != nil {
		protection = fmt.Sprintf("unknown (%v)", s.protectionErr)
	}
	_, _ = fmt.Fprintf(os.Stdout, "CPU State: %s\nProtection: %s\n", cpu, protection)
}

func (s diagnosticState) warn() {
	if s.cpuErr != nil {
		_, _ = fmt.Fprintf(os.Stderr, "WARNING: CPU state unknown: %v\n", s.cpuErr)
	}
}

// print prints s without the diagnostic buffer, which could not be read for err. When nothing
// of s is known, only JSON has an output.
func (s diagnosticState) print(cfg config.DiagnosticConfig, err error) {
	switch {
	case strings.ToLower(cfg.Format) == output.FormatJSON: // also with --quiet, as a failed connection
		printDiagnosticJSON(cfg, "known", s.fields(), fmt.Errorf("read diagnostic buffer failed: %w", err))
	case cfg.Quiet:
		if s.cpuErr == nil {
			_, _ = fmt.Fprintln(os.Stdout, s.cpu.String())
		} else {
			s.warn()
		}
	case s.cpuErr == nil || s.protectionErr == nil:
		s.printText()
	}
}

// printDiagnosticJSON prints the envelope, with the error of the command when it has one.
func printDiagnosticJSON(cfg config.DiagnosticConfig, name string, value any, err error) {
	port := cfg.Port
	if port == 0 {
		port = 102
	}
	out := map[string]any{"target": map[string]any{"ip": cfg.IP, "port": port}, "request": cfg.ConnectionRequestMeta()}
	if value != nil {
		out[name] = value
	}
	if err != nil {
		out["error"] = map[string]string{"code": "runtime", "message": err.Error()}
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	_, _ = fmt.Fprintln(os.Stdout, string(data))
}
