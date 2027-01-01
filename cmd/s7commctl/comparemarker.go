// SPDX-License-Identifier: MIT

package s7commctl

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/gen"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/project"
	"github.com/otfabric/go-s7comm/typed"
	"github.com/otfabric/go-s7comm/wire"
	"github.com/spf13/cobra"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/app/validate"
)

type compareMarkerConfig struct {
	config.DeviceConfig
	Manifest string `flag:"manifest" desc:"Path to an s7-manifest/1 file with the numbers and the offsets of the blocks, as TIA Portal shows them"`
	Format   string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, json"`

	// Repeatable, and so not among the types of config.RegisterFlags.
	blocks []string
}

var compareMarkerConf = compareMarkerConfig{DeviceConfig: config.DefaultDeviceConfig(), Format: "text"}

var compareMarkerCmd = &cobra.Command{
	Use:   "marker PATH...",
	Short: "Compare the layout markers in a controller with those of a project",
	Long: `Read the layout marker of data blocks in a controller, and compare it with the one of the
project: the five values that "generate marker" shows. It only reads. It is for the time after
a download, because a download can keep the old marker in the controller, and then an older
program that can write still writes.

` + projectPathsUsageText + ` Take the same export in
XML, and the same manifest, that the code was made from: a source file (.db) gives other values.

Without --block it takes each data block that has a member LayoutMarker. One that is not a valid
marker at the end, or has the name in other letters, is an error. Data blocks that were not
compared are named in the output, and the exit code does not count them. So a script names each
data block that programs write with --block: one without a marker is an error there, exit 3.

The first line says which controller was asked, and how. Environment variables such as
S7COMMCTL_PORT count too.

It compares the length of each data block too, as code of generate go does before each write.
For each block it says one of these:

  equal                   the length and the marker are those of the project
  mismatch                another marker, none, or another length. The project from before can
                          still be in the controller: start no program that writes
  insufficient evidence   the marker could not be read, or the controller did not tell the length.
                          When the marker is equal and only the length is not known, this is no
                          sign of an old project, and generated code refuses to write there too

Only S7-300 CPUs are recorded telling the length of a data block. What an S7-1200 or S7-1500
tells is not known.

The exit code is 0 only when all that were compared are equal. It is 1 as soon as one data block
is a mismatch, also when another one could not be read. Without a mismatch it is 4, 5 or 6 when
something could not be read, and 1 when the controller only answered that a block is not there, or
did not tell a length.

The result is about the moment of the read, so run it after each download. It does not replace
the check that generated code makes before each write. It does not show that older programs are
stopped, or that the controller at this address is the one you mean, and it says nothing about
safety.`,
	Example: `  s7commctl compare marker ./export --manifest plant.json --ip 192.168.0.1 --rack 0 --slot 1
  s7commctl compare marker ./export --manifest plant.json --ip 192.168.0.1 --block Drive --format json`,
	Args: cobra.MinimumNArgs(1),
	RunE: runCompareMarker,
}

func init() {
	config.RegisterFlags(compareMarkerCmd, &compareMarkerConf)
	config.LoadFromEnv(&compareMarkerConf)
	compareMarkerCmd.Flags().StringArrayVar(&compareMarkerConf.blocks, "block", nil, "Only this data block; repeatable (default: every one that has a "+gen.MarkerName+")")
	compareCmd.AddCommand(compareMarkerCmd)
}

// What compare marker found out about the marker and the length of a data block. The text is
// that of the JSON output.
const (
	compareEqual    = "equal"
	compareOther    = "other"         // another marker, or another length
	compareVersion  = "other-version" // a marker of another version
	compareNone     = "none"          // no marker
	compareNotThere = "not-there"     // the address of the marker is not there
	compareRefused  = "refused"
	compareNotRead  = "not-read"
	compareUnknown  = "unknown" // the length
)

// markedBlock is a data block with the marker that the project has for it.
type markedBlock struct {
	block typed.Block // without the digests: see compareWith
	words []uint32
}

// markerResult is what the controller has of a data block.
type markerResult struct {
	markedBlock
	marker, markerReason string
	length, lengthReason string
	found                []uint32 // nil when it was not read
	// The exit codes when one of them could not be read, otherwise 0.
	markerCode, lengthCode int
}

// What is concluded for a data block, and for all of them.
const (
	verdictEqual    = "equal"
	verdictMismatch = "mismatch" // the controller has told something that differs
	verdictUnknown  = "insufficient evidence"
)

// verdict is a mismatch only for what the controller has told: what was not read, or not told,
// is no evidence for either.
func (r markerResult) verdict() string {
	switch {
	case r.length == compareOther, r.marker == compareOther, r.marker == compareVersion, r.marker == compareNone:
		return verdictMismatch
	case r.marker == compareEqual && r.length == compareEqual:
		return verdictEqual
	}
	return verdictUnknown
}

// verdictOf is a mismatch when one data block is, and equal only when all are. The text has how
// many of each there are.
func verdictOf(results []markerResult) (verdict, text string) {
	n := map[string]int{}
	for _, r := range results {
		n[r.verdict()]++
	}
	verdict, text = verdictEqual, fmt.Sprintf("%d of %d compared data block(s) equal", n[verdictEqual], len(results))
	for _, v := range []string{verdictUnknown, verdictMismatch} {
		if n[v] > 0 {
			verdict = v
			text += fmt.Sprintf(", %d %s", n[v], v)
		}
	}
	return verdict, text
}

func runCompareMarker(cmd *cobra.Command, args []string) error {
	c := &compareMarkerConf
	asJSON, err := jsonFormat(c.Format)
	if err != nil {
		return err
	}
	if err := validate.ValidateIP(c.IP); err != nil {
		return ExitUsage(err)
	}
	if !c.UseExplicitTSAP() && !c.AutoRack {
		if err := validate.ValidateRackSlot(c.Rack, c.Slot); err != nil {
			return ExitUsage(err)
		}
	}
	opts, err := c.ToClientOptions()
	if err != nil {
		return ExitUsage(err)
	}
	p, m, err := loadProject(args, c.Manifest)
	if err != nil {
		return err
	}
	blocks, others, err := markedBlocks(p, m, c.blocks)
	if err != nil {
		return err
	}

	warnIfPublicTarget(c.IP, c.Quiet, "verify authorization and network exposure", c.NoExposureWarning)
	plc := client.New(c.IP, opts...)
	if err := plc.Connect(cmd.Context()); err != nil {
		return ExitConnect(fmt.Errorf("connect failed: %w", err))
	}
	defer func() { _ = plc.Close() }()
	used := usedConnection(c, plc.ConnectionInfo()) // which a lost connection takes away
	results := compareMarkers(cmd.Context(), plc, blocks)
	if err := cmd.Context().Err(); err != nil {
		return ExitRuntime(fmt.Errorf("compare marker: %w", err))
	}
	if !c.Quiet {
		if asJSON {
			err = printJSON(compareMarkerMap(c, args, used, results, others))
		} else {
			_, err = os.Stdout.WriteString(compareMarkerText(used, results, others))
			err = exitOutput(err)
		}
	}
	return errors.Join(err, compareMarkerExit(results))
}

// connection is the way to the controller that was really used, whatever the flags, the
// environment and the detection of the rack and the slot have to do with it.
type connection struct {
	ip, proxy     string
	port          int
	tsap          bool // it was given, and the rack and the slot were not used
	local, remote uint16
	rack, slot    int
	detected      bool
}

func usedConnection(c *compareMarkerConfig, info model.ConnectionInfo) connection {
	tsap := c.UseExplicitTSAP()
	return connection{ip: info.Host, port: info.Port, proxy: c.Proxy, tsap: tsap, local: info.LocalTSAP, remote: info.RemoteTSAP,
		rack: info.Rack, slot: info.Slot, detected: c.AutoRack && !tsap}
}

func (c connection) String() string {
	s := fmt.Sprintf("%s, port %d, ", c.ip, c.port)
	switch {
	case c.tsap:
		s += fmt.Sprintf("local TSAP 0x%04X, remote TSAP 0x%04X", c.local, c.remote)
	case c.detected:
		s += fmt.Sprintf("rack %d, slot %d (detected)", c.rack, c.slot)
	default:
		s += fmt.Sprintf("rack %d, slot %d", c.rack, c.slot)
	}
	if c.proxy != "" {
		s += ", through " + c.proxy
	}
	return output.Printable(s)
}

func (c connection) target() map[string]any {
	t := map[string]any{"ip": c.ip, "port": c.port, "proxy": profileStrOrNull(c.proxy)}
	if c.tsap {
		t["local_tsap"], t["remote_tsap"] = fmt.Sprintf("0x%04X", c.local), fmt.Sprintf("0x%04X", c.remote)
	} else {
		t["rack"], t["slot"] = c.rack, c.slot
	}
	return t
}

// markedBlocks returns the data blocks of names, or those that have a member with the name of
// the marker in any letters, and the names of all others. A member with that name that is no
// valid marker is an error: the data block had a marker, or was meant to have one, and code that
// was made before can still write to it. One without such a member is only named, since most
// data blocks of a project never had a marker. Whether it is missing, only a person knows, or
// a script that names the data block.
func markedBlocks(p *project.Project, m *project.Manifest, names []string) (blocks []markedBlock, others []string, err error) {
	if len(names) == 0 {
		for _, b := range p.Blocks {
			if slices.ContainsFunc(b.Members, func(m project.Member) bool { return strings.EqualFold(m.Name, gen.MarkerName) }) {
				names = append(names, b.Name)
			}
		}
		if len(names) == 0 {
			return nil, nil, exitInput(fmt.Errorf("no data block of the project has a member %s", gen.MarkerName))
		}
	}
	taken := map[string]bool{} // by the name as the project has it
	for _, name := range names {
		b := p.Block(name)
		if b == nil {
			return nil, nil, ExitUsage(fmt.Errorf("no data block %q in the project", name))
		}
		if taken[b.Name] {
			continue
		}
		taken[b.Name] = true
		l, err := p.Layout(b.Name, m)
		if err != nil {
			return nil, nil, exitInput(err)
		}
		words, err := gen.Marker(p, m, b.Name)
		if err != nil {
			return nil, nil, exitInput(err)
		}
		blocks = append(blocks, markedBlock{typed.Block{Name: b.Name, Number: l.Number, Size: l.Size}, words[:]})
	}
	for _, b := range p.Blocks {
		if !taken[b.Name] {
			others = append(others, b.Name)
		}
	}
	return blocks, others, nil
}

// compareMarkers asks a controller for what generated code asks before a write: the marker at
// the end and the length. All markers come first: a controller that ends the connection at the
// question for a length has then told them already. typed.Block.CheckMarker needs a digest that
// only generated code has, so the marker is compared here. TestCompareMarkerAsGeneratedCode
// holds the two together.
func compareMarkers(ctx context.Context, c *client.Client, blocks []markedBlock) []markerResult {
	results := make([]markerResult, len(blocks))
	for i, b := range blocks {
		results[i].markedBlock = b
		results[i].readMarker(ctx, c)
	}
	for i := range results {
		results[i].askLength(ctx, c)
	}
	return results
}

// askLength compares the length as typed.Block.Check has it.
func (r *markerResult) askLength(ctx context.Context, c *client.Client) {
	r.length = compareEqual
	if err := r.block.Check(ctx, c); errors.Is(err, typed.ErrBlock) {
		r.length, r.lengthReason = compareOther, typedText(err)
	} else if err != nil {
		r.length, r.lengthReason, r.lengthCode = compareUnknown, typedText(err), classify(err, 0)
	}
}

func (r *markerResult) readMarker(ctx context.Context, c *client.Client) {
	// A read without an error has all the bytes that were asked for: fewer are a short or an empty
	// read, and more are a protocol failure. So what came of them is never compared.
	size := 4 * len(r.words)
	res, err := c.ReadDB(ctx, r.block.Number, r.block.Size-size, size)
	if err == nil {
		err = res.Err()
	}
	switch {
	case err == nil:
		r.found = make([]uint32, len(r.words))
		for i := range r.found {
			r.found[i] = binary.BigEndian.Uint32(res.Data[4*i:])
		}
		r.marker, r.markerReason = compareWords(r.found, r.words)
		return
	case res != nil && res.Status == client.ReadStatusRejected && (res.ReturnCode == wire.RetCodeNotAvailable || res.ReturnCode == wire.RetCodeAddressFault):
		r.marker, err = compareNotThere, fmt.Errorf("the data block is not there, is shorter, or cannot be read: %w", err)
	case res != nil && res.Status == client.ReadStatusRejected:
		r.marker, r.markerCode = compareRefused, codeProtocol
	case res != nil:
		r.marker, r.markerCode = compareNotRead, readStatusCode(res.Status)
	default:
		r.marker, r.markerCode = compareNotRead, classify(err, codeProtocol)
	}
	r.markerReason = oneLine(err)
}

// typedText is the text of an error of package typed without the name of the package.
func typedText(err error) string { return strings.TrimPrefix(oneLine(err), "typed: ") }

// compareWords compares a marker with the one of the project.
func compareWords(found, want []uint32) (result, reason string) {
	switch {
	case slices.Equal(found, want):
		return compareEqual, ""
	case found[0]>>8 != want[0]>>8:
		return compareNone, "there is no marker"
	case found[0] != want[0]:
		return compareVersion, fmt.Sprintf("a marker of version %d, and the project has one of version %d", found[0]&0xFF, want[0]&0xFF)
	}
	return compareOther, "the marker of another layout, or of one with other restrictions"
}

// compareMarkerExit is the exit code. A mismatch comes before what could not be read: it is known,
// and another try does not take it away. Without one it is the code of the first failure.
func compareMarkerExit(results []markerResult) error {
	verdict, text := verdictOf(results)
	if verdict == verdictEqual {
		return nil
	}
	code := 0
	for _, r := range results { // in the order of the questions
		code = cmp.Or(code, r.markerCode)
	}
	for _, r := range results {
		code = cmp.Or(code, r.lengthCode)
	}
	if code != 0 {
		text += "; not everything could be read"
	}
	if verdict == verdictMismatch || code == 0 {
		code = codeFindings
	}
	return &ExitError{Code: code, Err: errors.New(text)}
}

func markerWords(words []uint32) []string {
	var s []string
	for _, w := range words {
		s = append(s, fmt.Sprintf("16#%08X", w))
	}
	return s
}

func compareMarkerText(used connection, results []markerResult, others []string) string {
	w := &strings.Builder{}
	_, _ = fmt.Fprintf(w, "Controller: %s\n", used)
	for _, r := range results {
		verdict := r.verdict()
		_, _ = fmt.Fprintf(w, "%s (DB%d): %s", output.Printable(r.block.Name), r.block.Number, verdict)
		switch {
		case verdict == verdictMismatch:
			w.WriteString(". The project from before can still be in the controller: start no program that writes")
		case verdict == verdictUnknown && r.marker == compareEqual:
			w.WriteString(". The marker is equal, and the length is not known. Generated code refuses to write there too. This is no sign of an old project")
		case verdict == verdictUnknown:
			w.WriteString(". The marker could not be read: start no program that writes")
		}
		w.WriteString("\n")
		for _, reason := range []struct{ of, why string }{{"marker", r.markerReason}, {"length", r.lengthReason}} {
			if reason.why != "" {
				_, _ = fmt.Fprintf(w, "  %s: %s\n", reason.of, output.Printable(reason.why))
			}
		}
		if r.found != nil && r.marker != compareEqual {
			_, _ = fmt.Fprintf(w, "  in the project:    %s\n  in the controller: %s\n", strings.Join(markerWords(r.words), " "), strings.Join(markerWords(r.found), " "))
		}
	}
	_, text := verdictOf(results)
	w.WriteString(text + ", at the moment of the read. This does not replace the check before each write, and does not show that older programs are stopped\n")
	if len(others) > 0 {
		_, _ = fmt.Fprintf(w, "Not compared, %d other data block(s) of the project: %s\n", len(others), output.Printable(strings.Join(others, ", ")))
	}
	return w.String()
}

func compareMarkerMap(c *compareMarkerConfig, paths []string, used connection, results []markerResult, others []string) map[string]any {
	request := c.ConnectionRequestMeta()
	request["paths"] = paths
	blocks := make([]map[string]any, 0, len(results))
	names := make([]string, 0, len(results))
	for _, r := range results {
		names = append(names, r.block.Name)
		blocks = append(blocks, map[string]any{
			"block": r.block.Name, "number": r.block.Number, "verdict": r.verdict(),
			"marker": r.marker, "marker_reason": profileStrOrNull(r.markerReason), "project_marker": markerWords(r.words), "controller_marker": markerWords(r.found),
			"length": r.length, "length_reason": profileStrOrNull(r.lengthReason), "project_length": r.block.Size,
		})
	}
	request["blocks"] = names
	verdict, _ := verdictOf(results)
	return map[string]any{"target": used.target(), "request": request, "result": map[string]any{"verdict": verdict, "blocks": blocks, "not_compared": append([]string{}, others...)}}
}
