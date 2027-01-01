// SPDX-License-Identifier: MIT

package s7commctl

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/model/codec"
	"github.com/otfabric/go-s7comm/wire"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/validate"
	"github.com/spf13/cobra"
)

var writeConfig = config.DefaultWriteConfig()

var writeCmd = &cobra.Command{
	Use:   "write",
	Short: "Write data to an S7 device",
	RunE:  runWrite,
}

func init() {
	config.RegisterFlags(writeCmd, &writeConfig)
	config.LoadFromEnv(&writeConfig)
	rootCmd.AddCommand(writeCmd)
}

func runWrite(cmd *cobra.Command, args []string) error {
	if err := validate.ValidateIP(writeConfig.IP); err != nil {
		return ExitUsage(err)
	}
	if !writeConfig.UseExplicitTSAP() && !writeConfig.AutoRack {
		if err := validate.ValidateRackSlot(writeConfig.Rack, writeConfig.Slot); err != nil {
			return ExitUsage(err)
		}
	}
	warnIfPublicTarget(writeConfig.IP, writeConfig.Quiet, "writes on exposed PLCs are high risk", writeConfig.NoExposureWarning)

	if !writeConfig.Dangerous {
		return ExitUsage(fmt.Errorf("write operations require --dangerous flag"))
	}

	area, err := validate.ValidateArea(writeConfig.Area)
	if err != nil {
		return ExitUsage(err)
	}
	plan, err := planWrite(writeConfig, area, cmd.Flags().Changed("bit"))
	if err != nil {
		return ExitUsage(err)
	}
	opts, err := writeConfig.ToClientOptions()
	if err != nil {
		return ExitUsage(err)
	}

	if !writeConfig.Force {
		yes, err := askWrite(cmd.Context(), os.Stdin, os.Stderr, writePrompt(writeConfig, area, plan))
		if err != nil {
			return ExitRuntime(err)
		}
		if !yes {
			return ExitUsage(fmt.Errorf("write aborted by user"))
		}
	}

	c := client.New(writeConfig.IP, opts...)

	if err := c.Connect(cmd.Context()); err != nil {
		return failedWrite(ExitConnect(fmt.Errorf("connect failed: %w", err)), true)
	}
	defer func() { _ = c.Close() }()

	if plan.str {
		if err := checkStringFits(cmd.Context(), c, area, writeConfig); err != nil {
			return failedWrite(err, true)
		}
	}
	// The library sends what does not fit in one request in parts.
	oneRequest := plan.bit >= 0 || len(plan.data) <= (c.ConnectionInfo().PDUSize-wire.WriteVarRequestOverhead)&^1
	if plan.bit >= 0 {
		err = c.WriteBit(cmd.Context(), model.BitAddress{
			Area:       area,
			DBNumber:   writeConfig.DBNumber,
			ByteOffset: plan.start,
			BitOffset:  plan.bit,
		}, plan.bitValue)
	} else {
		err = c.WriteArea(cmd.Context(), model.Address{
			Area:     area,
			DBNumber: writeConfig.DBNumber,
			Start:    plan.start,
			Size:     len(plan.data),
		}, plan.data)
	}
	if err != nil {
		return failedWrite(ExitRuntime(fmt.Errorf("write failed: %w", err)), oneRequest)
	}

	if writeConfig.Quiet {
		return nil
	}

	if strings.EqualFold(writeConfig.Format, "json") {
		port := writeConfig.Port
		if port == 0 {
			port = 102
		}
		reqMeta := writeConfig.ConnectionRequestMeta()
		reqMeta["area"] = area.String()
		reqMeta["db"] = writeConfig.DBNumber
		reqMeta["offset"] = writeConfig.Offset
		if plan.bit >= 0 {
			reqMeta["bit"] = plan.bit
		}
		if len(writeConfig.Value) <= maxValuePreview {
			reqMeta["value"] = writeConfig.Value
		} else {
			reqMeta["value"] = writeConfig.Value[:maxValuePreview] + "..."
			reqMeta["value_truncated"] = true
		}
		out := map[string]any{
			"target":  map[string]any{"ip": writeConfig.IP, "port": port},
			"request": reqMeta,
			"result":  map[string]any{"ok": true, "written": plan.size()},
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		_, _ = fmt.Fprintln(os.Stdout, string(b))
		return nil
	}

	if plan.bit >= 0 {
		_, _ = fmt.Fprintf(os.Stdout, "Successfully wrote 1 bit to %s\n", plan.address)
		return nil
	}
	_, _ = fmt.Fprintf(os.Stdout, "Successfully wrote %d bytes to %s%s\n", len(plan.data), plan.address, plan.noteSuffix())
	return nil
}

// failedWrite adds to the error of a write what the PLC has of the value. The library says so
// itself when a request was sent and not answered. Otherwise, of more than one request the ones
// before can be written, whatever the error is. An address that the library refuses, a usage
// error, comes before all of them. Of a single request an interrupt came before it was sent, and
// any other error says itself that it was refused.
func failedWrite(err error, oneRequest bool) error {
	e, ok := errors.AsType[*ExitError](err)
	has := ""
	switch {
	case !ok || errors.Is(err, client.ErrOutcomeUnknown) || e.Code == codeUsage:
	case !oneRequest:
		has = "the value needs more than one request, and a part of it can be written: read it back"
	case errors.Is(err, context.Canceled):
		has = "nothing was written"
	}
	if has == "" {
		return err
	}
	return &ExitError{Code: e.Code, Err: fmt.Errorf("%w; %s", e.Err, has)}
}

// maxValuePreview is how much of --value the JSON request and the prompt show.
const maxValuePreview = 128

// maxStringChars is the most characters an S7 STRING holds: its length bytes
// are one octet each, and 255 is not a valid maximum.
const maxStringChars = 254

// writePlan is what write sends: the octets of data from byte start, or, with
// bit 0-7, that one bit of byte start.
type writePlan struct {
	start    int
	data     []byte
	bit      int // -1 for a byte write
	bitValue bool
	address  string // the address written, as output names it
	note     string // what the octets are, when that is not plain
	str      bool   // a STRING or WSTRING: its declared maximum is read first
}

// size is the number of octets written, 1 for a bit write.
func (p writePlan) size() int {
	if p.bit >= 0 {
		return 1
	}
	return len(p.data)
}

func (p writePlan) noteSuffix() string {
	if p.note == "" {
		return ""
	}
	return " (" + p.note + ")"
}

// planWrite turns the flags into what write sends. bitSet reports whether
// --bit was given.
func planWrite(cfg config.WriteConfig, area model.Area, bitSet bool) (writePlan, error) {
	typ := strings.ToLower(cfg.Type)
	element := wire.IsElementArea(byte(area))
	if element && (bitSet || typ == "string" || typ == "wstring" || typ == "bool") {
		return writePlan{}, fmt.Errorf("on %s --offset is a %s number and a value is whole elements of two bytes: --bit, --type bool, --type string and --type wstring do not apply", area, elementName(area))
	}
	if bitSet {
		if typ != "bool" {
			return writePlan{}, fmt.Errorf("--bit applies to --type bool only")
		}
		if cfg.Bit < 0 || cfg.Bit > 7 {
			return writePlan{}, fmt.Errorf("--bit must be 0-7, got %d", cfg.Bit)
		}
		v, err := strconv.ParseBool(cfg.Value)
		if err != nil {
			return writePlan{}, fmt.Errorf("invalid value: %w", err)
		}
		return writePlan{
			start:    cfg.Offset,
			bit:      cfg.Bit,
			bitValue: v,
			address:  formatBitAddress(area, cfg.DBNumber, cfg.Offset, cfg.Bit),
		}, nil
	}
	switch typ {
	case "bool":
		return writePlan{}, fmt.Errorf("--type bool requires --bit 0-7, the bit of the byte at --offset to write; --type raw writes a whole byte")
	case "string":
		if n := len(cfg.Value); n > maxStringChars {
			return writePlan{}, fmt.Errorf("the value has %d octets; an S7 STRING holds at most %d", n, maxStringChars)
		}
	case "wstring":
		if n := utf8.RuneCountInString(cfg.Value); n > codec.MaxWStringLen {
			return writePlan{}, fmt.Errorf("the value has %d characters; an S7 WSTRING holds at most %d", n, codec.MaxWStringLen)
		}
	}

	data, err := validate.ParseTypedValue(cfg.Value, cfg.Type)
	if err != nil {
		return writePlan{}, fmt.Errorf("invalid value: %w", err)
	}
	if element && len(data)%wire.ElementAreaBytes != 0 {
		return writePlan{}, fmt.Errorf("on %s a value is whole %ss of two bytes, got %d bytes", area, elementName(area), len(data))
	}
	plan := writePlan{start: cfg.Offset, data: data, bit: -1}
	if n := lengthBytes(typ); n > 0 {
		// Byte 0 of an S7 STRING, and the first word of a WSTRING, is its maximum
		// length, which the PLC program declares. The write reads it, leaves it
		// and writes the current length, which has the same size, and the
		// characters. A negative offset is left for the client to refuse.
		if cfg.Offset >= 0 {
			plan.start = cfg.Offset + n
		}
		plan.data = data[n:]
		plan.note = "current length and characters of the " + strings.ToUpper(typ) + " at " + formatWriteAddress(area, cfg.DBNumber, cfg.Offset)
		plan.str = true
	}
	plan.address = formatWriteAddress(area, cfg.DBNumber, plan.start)
	return plan, nil
}

// lengthBytes is the size of each of the two lengths at the start of a string
// type, and 0 for the other types.
func lengthBytes(typ string) int {
	switch strings.ToLower(typ) {
	case "string":
		return 1
	case "wstring":
		return 2
	}
	return 0
}

// checkStringFits reads the maximum length of the STRING or WSTRING at cfg.Offset,
// which the PLC program declares, and refuses a value that is longer. A read that
// fails stops the write with its error.
func checkStringFits(ctx context.Context, c *client.Client, area model.Area, cfg config.WriteConfig) error {
	typ, size := strings.ToUpper(cfg.Type), lengthBytes(cfg.Type)
	n, unit, where := len(cfg.Value), "octets", "byte 0"
	if size == 2 {
		n, unit, where = utf8.RuneCountInString(cfg.Value), "characters", "first word"
	}
	at := formatWriteAddress(area, cfg.DBNumber, cfg.Offset)
	res, err := c.ReadArea(ctx, model.Address{Area: area, DBNumber: cfg.DBNumber, Start: cfg.Offset, Size: size})
	code := codeProtocol
	if err == nil {
		code = readStatusCode(res.Status)
		err = res.Err()
	}
	if err != nil {
		return &ExitError{Code: classify(err, code), Err: fmt.Errorf("write failed: read the maximum length of the %s at %s: %w", typ, at, err)}
	}
	limit := 0
	for _, b := range res.Data {
		limit = limit<<8 | int(b)
	}
	if n > limit {
		return ExitUsage(fmt.Errorf("the value has %d %s and the %s at %s holds at most %d (its %s); nothing was written", n, unit, typ, at, limit, where))
	}
	return nil
}

// formatWriteAddress returns the address of the byte at offset (e.g. DB1.DBB0,
// MB100, IB0, QB4), or the timer or counter (T20, C3).
func formatWriteAddress(area model.Area, dbNumber, offset int) string {
	switch area {
	case model.AreaDB:
		return fmt.Sprintf("DB%d.DBB%d", dbNumber, offset)
	case model.AreaMerkers:
		return fmt.Sprintf("MB%d", offset)
	case model.AreaInputs:
		return fmt.Sprintf("IB%d", offset)
	case model.AreaOutputs:
		return fmt.Sprintf("QB%d", offset)
	case model.AreaTimer:
		return fmt.Sprintf("T%d", offset)
	case model.AreaCounter:
		return fmt.Sprintf("C%d", offset)
	default:
		return fmt.Sprintf("%s %d", area.String(), offset)
	}
}

// formatBitAddress returns the address of bit bit of the byte at offset (e.g.
// DB1.DBX4.3, M10.0, I0.1, Q0.3).
func formatBitAddress(area model.Area, dbNumber, offset, bit int) string {
	switch area {
	case model.AreaDB:
		return fmt.Sprintf("DB%d.DBX%d.%d", dbNumber, offset, bit)
	case model.AreaMerkers, model.AreaInputs, model.AreaOutputs:
		return fmt.Sprintf("%s%d.%d", area.String(), offset, bit)
	default:
		return fmt.Sprintf("%s %d.%d", area.String(), offset, bit)
	}
}

// writePrompt is the confirmation question: what is written where, on which
// PLC and connection.
func writePrompt(cfg config.WriteConfig, area model.Area, plan writePlan) string {
	what := fmt.Sprintf("%d bytes", len(plan.data))
	if plan.bit >= 0 {
		what = "1 bit"
	}
	value := cfg.Value
	if len(value) > maxValuePreview {
		value = value[:maxValuePreview] + "..."
	}
	if lengthBytes(cfg.Type) > 0 || strings.EqualFold(cfg.Type, "char") || strings.EqualFold(cfg.Type, "wchar") {
		value = strconv.Quote(value)
	}
	where := "area " + strings.ToUpper(cfg.Area)
	if area == model.AreaDB {
		where += fmt.Sprintf(", DB %d", cfg.DBNumber)
	}
	where += fmt.Sprintf(", offset %d", plan.start)
	if plan.bit >= 0 {
		where += fmt.Sprintf(", bit %d", plan.bit)
	}
	if plan.note != "" {
		where += "; " + plan.note
	}
	port := cfg.Port
	if port == 0 {
		port = 102
	}
	conn := fmt.Sprintf("rack %d slot %d", cfg.Rack, cfg.Slot)
	switch {
	case cfg.UseExplicitTSAP():
		conn = fmt.Sprintf("local TSAP %s, remote TSAP %s", cfg.LocalTSAP, cfg.RemoteTSAP)
	case cfg.AutoRack:
		conn = "rack and slot detected automatically"
	}
	return fmt.Sprintf("WARNING: this operation writes to PLC memory: %s (%s %s) to %s (%s) on %s port %d, %s. Type 'yes' to continue: ",
		what, strings.ToLower(cfg.Type), value, plan.address, where, cfg.IP, port, conn)
}

// askWrite asks the question, and waits for the answer until ctx ends. Then it ends the line of
// the question, so that the error does not stand behind it.
func askWrite(ctx context.Context, in io.Reader, out io.Writer, prompt string) (bool, error) {
	asked := make(chan struct{})
	yes, err := unlessEnded(ctx, func() (bool, error) {
		_, _ = fmt.Fprint(out, prompt)
		close(asked)
		return confirmWrite(in, out), nil
	}, nil)
	if err != nil {
		select {
		case <-asked:
			_, _ = fmt.Fprintln(out)
		default: // maybe out takes nothing
		}
		return false, fmt.Errorf("%w; nothing was written", ctx.Err())
	}
	return yes, nil
}

func confirmWrite(in io.Reader, out io.Writer) bool {
	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil {
		_, _ = fmt.Fprintln(out, "confirmation input unavailable")
		return false
	}
	return strings.EqualFold(strings.TrimSpace(line), "yes")
}

// elementName is what one element of a timer or counter area is called.
func elementName(area model.Area) string {
	if area == model.AreaTimer {
		return "timer"
	}
	return "counter"
}
