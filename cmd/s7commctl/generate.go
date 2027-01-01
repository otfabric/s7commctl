// SPDX-License-Identifier: MIT

package s7commctl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/otfabric/go-s7comm/gen"
	"github.com/otfabric/go-s7comm/project"
	"github.com/spf13/cobra"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
)

type generateGoConfig struct {
	Manifest  string `flag:"manifest" desc:"Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them"`
	Output    string `flag:"output" desc:"Go file to write, in a directory that exists (-: stdout)"`
	Package   string `flag:"package" desc:"Name of the Go package"`
	Overwrite bool   `flag:"overwrite" desc:"Replace the --output file also when this command did not write it"`
	Format    string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, json"`

	// Repeatable, and so not among the types of config.RegisterFlags.
	names, renames, writable []string
}

type generateMarkerConfig struct {
	Manifest string `flag:"manifest" desc:"Path to an s7-manifest/1 file with the number and the offsets of the block, as TIA Portal shows them"`
	Block    string `flag:"block" desc:"The data block (required)"`
	Format   string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, json"`
}

var (
	generateGoConf     = generateGoConfig{Output: "-", Package: "plc", Format: "text"}
	generateMarkerConf = generateMarkerConfig{Format: "text"}
)

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Write Go code from exports of a TIA Portal project, offline",
	Long: `Write Go code from the files that TIA Portal exports. These commands work offline: they
connect to nothing and write to no PLC.`,
}

var generateGoCmd = &cobra.Command{
	Use:   "go PATH...",
	Short: "Write Go types and typed names of the data blocks and tags",
	Long: `Write a Go file for go-s7comm: a structure for each data block and type, and a typed name for
each data block, member and tag that has a known place. A name or a type that the project does
not have then does not compile.

` + projectPathsUsageText + `

What cannot be read, such as a block with optimized access, is a line on stderr and a comment
in the code; the exit code is still 0. Instance data blocks, functions and other parts that are
no global data block are only counted there: "project validate" lists them. The same files and
flags give the same code. The code goes to stdout without --output, whatever --format says. A
file that this command wrote is replaced, and any other only with --overwrite; a directory, a
link or a device never is.

The code reads. With --writable it can also write the values that are named, one by one. That
is EXPERIMENTAL, was tried with simulators only, and is no safety function. The project has to
be an export in XML that permits it, the offsets verified by a manifest, and the data block has
to end with a marker (see "generate marker"). No flag gets around this. The program that uses
the code has to permit each write.`,
	Example: `  s7commctl generate go ./export --manifest plant.json --output plc/plc.go
  s7commctl generate go ./export --name Motor --rename Motor.bOn=Running --package motor
  s7commctl generate go ./export --manifest plant.json --writable Drive.Setpoint --output plc/plc.go`,
	Args: cobra.MinimumNArgs(1),
	RunE: runGenerateGo,
}

var generateMarkerCmd = &cobra.Command{
	Use:   "marker PATH...",
	Short: "Show the start values of the layout marker of a data block",
	Long: `Show the start values for the member LayoutMarker, which a data block with values to write
(generate go --writable) ends with. A person enters them in TIA Portal, and again after each
change of the data block or of who may write to it. This command only shows them.

A download can keep the old values in the controller, and then an older program that can write
still writes. Stop such programs before the download. After it, compare these values with what
"read --area DB --type dword" gives for the last 20 bytes of the data block, and start programs
that can write only when all five are equal.

` + projectPathsUsageText + `

Take them from the export in XML that the code is made from: a source file (.db) does not have
all restrictions, and gives other values. That there are values does not say that the project
permits a write: generate go --writable checks that, and refuses blocks of a safety program.`,
	Example: `  s7commctl generate marker ./export --manifest plant.json --block Drive`,
	Args:    cobra.MinimumNArgs(1),
	RunE:    runGenerateMarker,
}

func init() {
	config.RegisterFlags(generateGoCmd, &generateGoConf)
	config.LoadFromEnv(&generateGoConf)
	f := generateGoCmd.Flags()
	f.StringArrayVar(&generateGoConf.names, "name", nil, "Only this data block or tag, and the types it needs; repeatable (default all)")
	f.StringArrayVar(&generateGoConf.renames, "rename", nil, "Go name for a block, type, tag or member, PLC-NAME=GoName; repeatable. Needed where two names of the PLC are one in Go")
	f.StringArrayVar(&generateGoConf.writable, "writable", nil, "Experimental: a value that the code can also write, by its full name, such as Drive.Axis[1].Target; repeatable")
	config.RegisterFlags(generateMarkerCmd, &generateMarkerConf)
	config.LoadFromEnv(&generateMarkerConf)
	generateCmd.AddCommand(generateGoCmd, generateMarkerCmd)
	rootCmd.AddCommand(generateCmd)
}

// exitGenerate is the exit code of an error of package gen: 2 for a name on the command
// line, which a flag also corrects, and otherwise that of an input that does not do.
func exitGenerate(err error) error {
	if errors.Is(err, gen.ErrName) {
		return ExitUsage(err)
	}
	return exitInput(err)
}

// renameMap reads PLC-NAME=GoName. A name of the PLC can have a = in it, and one of Go
// cannot.
func renameMap(renames []string) (map[string]string, error) {
	out := map[string]string{}
	for _, r := range renames {
		i := strings.LastIndex(r, "=")
		if i < 1 || i == len(r)-1 {
			return nil, fmt.Errorf("--rename %q: want PLC-NAME=GoName", r)
		}
		if _, twice := out[r[:i]]; twice {
			return nil, fmt.Errorf("--rename %q: %s has a name already", r, r[:i])
		}
		out[r[:i]] = r[i+1:]
	}
	return out, nil
}

func runGenerateGo(_ *cobra.Command, args []string) error {
	c := &generateGoConf
	asJSON, err := jsonFormat(c.Format)
	if err != nil {
		return err
	}
	if c.Package == "" {
		return ExitUsage(errors.New("--package has no name"))
	}
	renames, err := renameMap(c.renames)
	if err != nil {
		return ExitUsage(err)
	}
	p, m, err := loadProject(args, c.Manifest)
	if err != nil {
		return err
	}
	code, err := gen.Generate(p, m, gen.Options{Package: c.Package, Names: c.names, Rename: renames, Writable: c.writable})
	if err != nil {
		return exitGenerate(err)
	}
	toStdout := c.Output == "" || c.Output == "-"
	written := false
	if !toStdout {
		if written, err = writeGenerated(c.Output, code.Source, c.Overwrite); err != nil {
			return err
		}
	}
	for _, o := range code.Omitted {
		_, _ = fmt.Fprintf(os.Stderr, "not in the code: %s: %s\n", output.Printable(o.Name), output.Printable(o.Why))
	}
	notRead := leftOut(p)
	printNotRead(os.Stderr, notRead)
	if len(c.writable) > 0 {
		_, _ = fmt.Fprintln(os.Stderr, "warning: writes from generated code are experimental, were tried with simulators only, and are no safety function")
	}
	switch {
	case toStdout:
		_, err := os.Stdout.Write(code.Source)
		return exitOutput(err)
	case asJSON:
		result := generatedMap(c, code, written)
		result["not_read"] = issueMaps(notRead)
		return printJSON(map[string]any{"request": map[string]any{"paths": args}, "result": result})
	default:
		did := "wrote"
		if !written {
			did = "no change in"
		}
		_, err := fmt.Printf("%s %s: package %s, %d names, %d left out\n", did, output.Printable(c.Output), c.Package, len(code.Values), len(code.Omitted))
		return exitOutput(err)
	}
}

// leftOut returns the parts of the files that the reader does not take into the project, so
// that package gen does not know of them.
func leftOut(p *project.Project) []project.Issue {
	var out []project.Issue
	for _, i := range p.Issues {
		if i.Reason == project.ReasonLeftOut {
			out = append(out, i)
		}
	}
	return out
}

// printNotRead says how many of these parts there are.
func printNotRead(w io.Writer, parts []project.Issue) {
	if n := len(parts); n > 0 {
		_, _ = fmt.Fprintf(w, "not read: %d part(s) of the files that are no global data block, type or tag, such as instance data blocks and functions; project validate lists them\n", n)
	}
}

// printJSON is output.PrintJSON with an exit code for a stdout that takes nothing.
func printJSON(v any) error {
	b, _ := json.MarshalIndent(v, "", "  ")
	_, err := os.Stdout.Write(append(b, '\n'))
	return exitOutput(err)
}

func generatedMap(c *generateGoConfig, code *gen.Code, written bool) map[string]any {
	values := make([]map[string]any, 0, len(code.Values))
	for _, v := range code.Values {
		values = append(values, map[string]any{"name": v.Name, "go": v.Go, "state": v.State, "writable": v.Writable})
	}
	omitted := make([]map[string]any, 0, len(code.Omitted))
	for _, o := range code.Omitted {
		omitted = append(omitted, map[string]any{"name": o.Name, "reason": o.Why})
	}
	return map[string]any{"file": c.Output, "package": c.Package, "written": written, "values": values, "omitted": omitted}
}

func runGenerateMarker(_ *cobra.Command, args []string) error {
	c := &generateMarkerConf
	asJSON, err := jsonFormat(c.Format)
	if err != nil {
		return err
	}
	if c.Block == "" {
		return ExitUsage(errors.New("--block is required"))
	}
	p, m, err := loadProject(args, c.Manifest)
	if err != nil {
		return err
	}
	b := p.Block(c.Block)
	if b == nil {
		return ExitUsage(fmt.Errorf("no data block %q in the project", c.Block))
	}
	words, err := gen.Marker(p, m, b.Name)
	if err != nil {
		return exitGenerate(err)
	}
	values := make([]string, len(words))
	for i, w := range words {
		values[i] = fmt.Sprintf("16#%08X", w)
	}
	if asJSON {
		return printJSON(map[string]any{"request": map[string]any{"paths": args, "block": c.Block},
			"result": map[string]any{"block": b.Name, "member": gen.MarkerName, "start_values": values}})
	}
	text := fmt.Sprintf("Start values of %s in %s:\n", gen.MarkerName, output.Printable(b.Name))
	for i, v := range values {
		text += fmt.Sprintf("  %s[%d]  %s\n", gen.MarkerName, i, v)
	}
	_, err = os.Stdout.WriteString(text)
	return exitOutput(err)
}

// generatedBy is how the code begins. A file that begins so may be written again.
const generatedBy = "// Code generated by go-s7comm/gen "

// writeGenerated writes code to the file name and reports whether it did: a file that has
// it already keeps its time. A file that begins otherwise than generated code is replaced
// only with overwrite, and nothing but a file ever is.
func writeGenerated(name string, code []byte, overwrite bool) (bool, error) {
	if os.IsPathSeparator(name[len(name)-1]) {
		return false, ExitUsage(fmt.Errorf("--output %s is a directory: want the name of a file", name))
	}
	info, err := os.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, exitFile(createFile(name, code))
	case err != nil:
		return false, exitFile(err)
	case !info.Mode().IsRegular():
		return false, ExitUsage(fmt.Errorf("--output %s is a directory, a link or a device: want the name of a file", name))
	}
	old, err := os.ReadFile(name)
	if err != nil {
		return false, exitFile(err)
	}
	if bytes.Equal(old, code) {
		return false, nil
	}
	if !overwrite && !bytes.HasPrefix(old, []byte(generatedBy)) {
		return false, ExitUsage(fmt.Errorf("%s exists and was not generated: --overwrite replaces it", name))
	}
	return true, exitFile(replaceFile(name, code, info.Mode().Perm()))
}

// exitFile is the exit code of a file that could not be written: 9 when the system
// refuses it, and otherwise 10.
func exitFile(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return &ExitError{Code: codePermission, Err: err}
	}
	return exitOutput(err)
}

// createFile fails when there is a file of that name by now.
func createFile(name string, data []byte) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return fill(f, data)
}

// replaceFile gives the file the new content in one step, so that a failure leaves the old
// one.
func replaceFile(name string, data []byte, mode fs.FileMode) error {
	// Not filepath.Dir: it takes "link/.." away, which can be another directory.
	dir, _ := filepath.Split(name)
	if dir == "" {
		dir = "."
	}
	f, err := os.CreateTemp(dir, ".s7commctl-*")
	if err != nil {
		return err
	}
	if err = fill(f, data); err == nil {
		if err = errors.Join(os.Chmod(f.Name(), mode), os.Rename(f.Name(), name)); err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}
	return err
}

// namedFile is an *os.File.
type namedFile interface {
	io.WriteCloser
	Name() string
}

// fill writes data to a new file and closes it. After an error the file is gone.
func fill(f namedFile, data []byte) error {
	_, err := f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
