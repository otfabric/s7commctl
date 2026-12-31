// SPDX-License-Identifier: MIT

package s7commctl

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/otfabric/go-s7comm/project"
	"github.com/spf13/cobra"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/app/plcproject"
)

type projectInspectConfig struct {
	Manifest string `flag:"manifest" desc:"Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them"`
	Block    string `flag:"block" desc:"Show the values of this data block, with their offsets when they are known"`
	Limit    int    `flag:"limit" desc:"Most values to show with --block (0: all)"`
	Format   string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, json"`
}

type projectValidateConfig struct {
	Manifest string `flag:"manifest" desc:"Path to an s7-manifest/1 file, whose numbers, sizes and offsets are compared with the project"`
	Format   string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, json"`
}

type projectDiffConfig struct {
	Format string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, json"`
}

var (
	inspectConfig         = projectInspectConfig{Limit: 10_000, Format: "text"}
	projectValidateConf   = projectValidateConfig{Format: "text"}
	projectDiffConf       = projectDiffConfig{Format: "text"}
	projectPathsUsageText = "A PATH is a file that TIA Portal exported, or a directory: then every .db, .udt, .nvt, .scl\nand .xml file in it and below. Give all files of one controller together."
)

var projectCmd = &cobra.Command{
	Use:   "project",
	Short: "Read exports of a TIA Portal project, offline",
	Long: `Read the data blocks, types and tags of a PLC project from the files that TIA Portal
exports: source files (.db, .udt, .nvt, .scl) and the XML of TIA Portal Openness. These
commands work offline. They read the given files, connect to nothing, change nothing
and run nothing of the program. They do not say whether a PLC runs this project.`,
}

var projectInspectCmd = &cobra.Command{
	Use:   "inspect PATH...",
	Short: "Show the blocks, types and tags of a project",
	Long: "Show what the exported files of a project have: data blocks, types, tag tables, and what was\nnot understood.\n\n" + projectPathsUsageText + `

The state of a block says how its offsets are known: declared (there are none: optimized
access, or the files do not say enough), computed (by the rules of Siemens for standard
access, confirmed by nothing) or verified (a manifest gives them as TIA Portal shows them).`,
	Args: cobra.MinimumNArgs(1),
	RunE: runProjectInspect,
}

var projectValidateCmd = &cobra.Command{
	Use:   "validate PATH...",
	Short: "Check that a project was understood, and fits a manifest",
	Long: "Check the exported files of a project. A finding is something that was not understood, does not\nfit together, or is not what the manifest says; the exit code is then 1. A note, such as a program\nthat is left out, is no finding.\n\n" +
		projectPathsUsageText,
	Args: cobra.MinimumNArgs(1),
	RunE: runProjectValidate,
}

var projectDiffCmd = &cobra.Command{
	Use:   "diff OLD NEW",
	Short: "Compare two exports of a project",
	Long: `Compare two exports of a project: blocks, types, tags, constants, their comments and
attributes, and the offsets of the blocks with standard access. The exit code is 1 when
anything differs, and 0 when nothing does.

OLD and NEW are each a file that TIA Portal exported, or a directory with all files of
one controller. Which files they come from is not compared.`,
	Args: cobra.ExactArgs(2),
	RunE: runProjectDiff,
}

func init() {
	config.RegisterFlags(projectInspectCmd, &inspectConfig)
	config.LoadFromEnv(&inspectConfig)
	config.RegisterFlags(projectValidateCmd, &projectValidateConf)
	config.LoadFromEnv(&projectValidateConf)
	config.RegisterFlags(projectDiffCmd, &projectDiffConf)
	config.LoadFromEnv(&projectDiffConf)
	projectCmd.AddCommand(projectInspectCmd, projectValidateCmd, projectDiffCmd)
	rootCmd.AddCommand(projectCmd)
}

// exitInput is the exit code of a file that could not be read: 9 when the system
// refuses it, and otherwise 3.
func exitInput(err error) error {
	code := codeInvalidInput
	if errors.Is(err, fs.ErrPermission) {
		code = codePermission
	}
	return &ExitError{Code: code, Err: err}
}

// jsonFormat reports whether format is json, and refuses all but text and json.
func jsonFormat(format string) (bool, error) {
	switch strings.ToLower(format) {
	case output.FormatJSON:
		return true, nil
	case output.FormatText:
		return false, nil
	}
	return false, ExitUsage(fmt.Errorf("unknown format %q: text or json", format))
}

func loadProject(paths []string, manifest string) (*project.Project, *project.Manifest, error) {
	p, err := plcproject.Load(paths)
	if err != nil {
		return nil, nil, exitInput(err)
	}
	m, err := plcproject.LoadManifest(manifest)
	if err != nil {
		return nil, nil, exitInput(err)
	}
	return p, m, nil
}

func runProjectInspect(cmd *cobra.Command, args []string) error {
	asJSON, err := jsonFormat(inspectConfig.Format)
	if err != nil {
		return err
	}
	if inspectConfig.Limit < 0 {
		return ExitUsage(fmt.Errorf("--limit must be 0 or more"))
	}
	p, m, err := loadProject(args, inspectConfig.Manifest)
	if err != nil {
		return err
	}
	if inspectConfig.Block != "" {
		return inspectBlock(os.Stdout, p, m, asJSON)
	}
	var layouts []*project.Layout
	for i := range p.Blocks {
		l, err := p.Layout(p.Blocks[i].Name, m)
		if err != nil {
			return exitInput(err)
		}
		layouts = append(layouts, l)
	}
	if asJSON {
		output.PrintJSON(map[string]any{"request": map[string]any{"paths": args}, "result": projectMap(p, layouts)})
		return nil
	}
	return printProject(os.Stdout, p, layouts)
}

func printProject(w io.Writer, p *project.Project, layouts []*project.Layout) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	row := func(cells ...string) {
		for i, c := range cells {
			cells[i] = output.Printable(c)
		}
		_, _ = fmt.Fprintln(tw, "  "+strings.Join(cells, "\t"))
	}
	_, _ = fmt.Fprintf(tw, "Sources: %d\n", len(p.Sources))
	for _, s := range p.Sources {
		row(s.Name, s.Format, fmt.Sprintf("%d bytes", s.Size), s.Tool)
	}
	_, _ = fmt.Fprintf(tw, "Types: %d\n", len(p.Types))
	for _, t := range p.Types {
		row(t.Name, fmt.Sprintf("%d members", len(t.Members)), t.Comment)
	}
	if len(p.NamedTypes) > 0 { // only an S7-1500 has them
		_, _ = fmt.Fprintf(tw, "Named value types: %d\n", len(p.NamedTypes))
	}
	for _, t := range p.NamedTypes {
		row(t.Name, t.Base, fmt.Sprintf("%d values", len(t.Values)))
	}
	_, _ = fmt.Fprintf(tw, "Data blocks: %d\n", len(p.Blocks))
	for i, b := range p.Blocks {
		row(b.Name, blockNumberText(layouts[i].Number), string(b.Access), string(layouts[i].State), blockSizeText(layouts[i]), b.Title)
	}
	_, _ = fmt.Fprintf(tw, "Tag tables: %d\n", len(p.Tables))
	for _, t := range p.Tables {
		row(t.Name, fmt.Sprintf("%d tags", len(t.Tags)), fmt.Sprintf("%d constants", len(t.Constants)))
		for _, tag := range t.Tags {
			row("  "+tag.Name, plcproject.TypeText(tag.Type), tag.Address, tag.Comment)
		}
		for _, c := range t.Constants {
			row("  "+c.Name, plcproject.TypeText(c.Type), c.Value, c.Comment)
		}
	}
	_, _ = fmt.Fprintf(tw, "Not understood or left out: %d\n", len(p.Issues))
	for _, i := range p.Issues {
		row(i.String())
	}
	return exitOutput(tw.Flush())
}

// exitOutput is the exit code of output that could not be written.
func exitOutput(err error) error {
	if err == nil {
		return nil
	}
	return &ExitError{Code: codeInternal, Err: fmt.Errorf("write the output: %w", err)}
}

func blockNumberText(n int) string {
	if n == 0 {
		return "DB?"
	}
	return fmt.Sprintf("DB%d", n)
}

func blockSizeText(l *project.Layout) string {
	if l.State == project.StateDeclared {
		return "-"
	}
	return fmt.Sprintf("%d bytes", l.Size)
}

// projectMap is the JSON of a project.
func projectMap(p *project.Project, layouts []*project.Layout) map[string]any {
	types := make([]map[string]any, 0, len(p.Types))
	for _, t := range p.Types {
		types = append(types, map[string]any{"name": t.Name, "comment": t.Comment, "members": memberMaps(t.Members)})
	}
	named := make([]map[string]any, 0, len(p.NamedTypes))
	for _, t := range p.NamedTypes {
		values := make([]map[string]any, 0, len(t.Values))
		for _, v := range t.Values {
			values = append(values, map[string]any{"name": v.Name, "value": v.Value})
		}
		named = append(named, map[string]any{"name": t.Name, "of": t.Base, "default": t.Default, "values": values})
	}
	blocks := make([]map[string]any, 0, len(p.Blocks))
	for i, b := range p.Blocks {
		m := blockMap(&b, layouts[i])
		m["members"] = memberMaps(b.Members)
		blocks = append(blocks, m)
	}
	tables := make([]map[string]any, 0, len(p.Tables))
	for _, t := range p.Tables {
		tags := make([]map[string]any, 0, len(t.Tags))
		for _, tag := range t.Tags {
			tags = append(tags, map[string]any{"name": tag.Name, "type": plcproject.TypeText(tag.Type), "address": tag.Address,
				"state": tag.State, "comment": tag.Comment})
		}
		constants := make([]map[string]any, 0, len(t.Constants))
		for _, c := range t.Constants {
			constants = append(constants, map[string]any{"name": c.Name, "type": plcproject.TypeText(c.Type), "value": c.Value, "comment": c.Comment})
		}
		tables = append(tables, map[string]any{"name": t.Name, "tags": tags, "constants": constants})
	}
	return map[string]any{"sources": sourceMaps(p), "types": types, "named_types": named, "blocks": blocks, "tag_tables": tables, "issues": issueMaps(p.Issues)}
}

func sourceMaps(p *project.Project) []map[string]any {
	out := make([]map[string]any, 0, len(p.Sources))
	for _, s := range p.Sources {
		out = append(out, map[string]any{"name": s.Name, "format": s.Format, "tool": s.Tool, "sha256": s.SHA256, "size": s.Size})
	}
	return out
}

// memberMaps lists the members of a block or type as declared, those of a
// structure in it as its own.
func memberMaps(members []project.Member) []map[string]any {
	out := make([]map[string]any, 0, len(members))
	for _, m := range members {
		e := map[string]any{"name": m.Name, "type": plcproject.TypeText(m.Type), "start": m.Start, "comment": m.Comment}
		if len(m.Type.Members) > 0 {
			e["members"] = memberMaps(m.Type.Members)
		}
		out = append(out, e)
	}
	return out
}

// blockMap is the JSON of a block without what is in it: number null when it is
// not known, and size and digest null without a layout.
func blockMap(b *project.DataBlock, l *project.Layout) map[string]any {
	m := map[string]any{"name": b.Name, "number": nil, "access": b.Access, "of": nil, "state": l.State,
		"size": nil, "digest": nil, "title": b.Title, "comment": b.Comment, "notes": issueMaps(l.Notes)}
	if l.Number != 0 {
		m["number"] = l.Number
	}
	if b.Of != nil {
		m["of"] = plcproject.TypeText(*b.Of)
	}
	if l.State != project.StateDeclared {
		m["size"], m["digest"] = l.Size, l.Digest
	}
	return m
}

func issueMaps(issues []project.Issue) []map[string]any {
	out := make([]map[string]any, 0, len(issues))
	for _, i := range issues {
		out = append(out, map[string]any{"source": i.Pos.Source, "line": i.Pos.Line, "in": i.In, "member": i.Member, "reason": i.Reason, "text": i.Text})
	}
	return out
}

// inspectBlock shows the values of one block.
func inspectBlock(w io.Writer, p *project.Project, m *project.Manifest, asJSON bool) error {
	b := p.Block(inspectConfig.Block)
	if b == nil {
		return ExitUsage(fmt.Errorf("no data block %q in the project", inspectConfig.Block))
	}
	l, err := p.Layout(b.Name, m)
	if err != nil {
		return exitInput(err)
	}
	var values []project.Placed
	truncated := false
	add := func(v project.Placed) bool {
		if truncated = inspectConfig.Limit > 0 && len(values) == inspectConfig.Limit; truncated {
			return false
		}
		values = append(values, v)
		return true
	}
	placed := l.State != project.StateDeclared
	if placed {
		l.Variables()(add)
	} else {
		p.Variables(b)(func(v project.Variable) bool { return add(project.Placed{Variable: v}) })
	}

	if asJSON {
		list := make([]map[string]any, 0, len(values))
		for _, v := range values {
			e := map[string]any{"path": v.Path, "type": plcproject.TypeText(v.Type), "offset": nil, "size": nil,
				"start": v.Start, "start_from": v.From, "comment": valueComment(v)}
			if placed {
				e["offset"], e["size"] = v.Offset.String(), v.Size
			}
			list = append(list, e)
		}
		out := blockMap(b, l)
		out["values"], out["truncated"] = list, truncated
		output.PrintJSON(map[string]any{"request": map[string]any{"block": inspectConfig.Block}, "result": out})
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintf(tw, "%s %s, %s access, %s, %s\n", output.Printable(b.Name), blockNumberText(l.Number), b.Access, l.State, blockSizeText(l))
	for _, n := range l.Notes {
		_, _ = fmt.Fprintf(tw, "Note: %s\n", output.Printable(n.String()))
	}
	_, _ = fmt.Fprintln(tw, "\nOFFSET\tTYPE\tPATH\tSTART\tCOMMENT")
	for _, v := range values {
		at := "-"
		if placed {
			at = v.Offset.String()
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", at, output.Printable(plcproject.TypeText(v.Type)), output.Printable(v.Path), output.Printable(v.Start), output.Printable(valueComment(v)))
	}
	if truncated {
		_, _ = fmt.Fprintf(tw, "... more than %d values: see --limit\n", inspectConfig.Limit)
	}
	return exitOutput(tw.Flush())
}

func valueComment(v project.Placed) string {
	if v.Member == nil {
		return ""
	}
	return v.Member.Comment
}

// projectNotes are the reasons that say nothing against a project: what the reader
// leaves out by design, and what the files cannot have.
var projectNotes = map[project.Reason]bool{
	project.ReasonLeftOut: true, project.ReasonSystemType: true, project.ReasonProtected: true,
	project.ReasonOptimized: true, project.ReasonAccess: true,
}

func runProjectValidate(cmd *cobra.Command, args []string) error {
	asJSON, err := jsonFormat(projectValidateConf.Format)
	if err != nil {
		return err
	}
	p, m, err := loadProject(args, projectValidateConf.Manifest)
	if err != nil {
		return err
	}
	var findings, notes []project.Issue
	sort := func(i project.Issue) {
		if projectNotes[i.Reason] {
			notes = append(notes, i)
		} else {
			findings = append(findings, i)
		}
	}
	for _, i := range p.Issues {
		sort(i)
	}
	seen := map[project.Issue]bool{}
	states := map[project.State]int{}
	for i := range p.Blocks {
		b := &p.Blocks[i]
		l, err := p.Layout(b.Name, m)
		if err != nil {
			// The manifest and the project do not agree. A mistake in the manifest is
			// met with every block, and is one finding.
			issue := project.Issue{Pos: b.Pos, In: b.Name, Reason: "manifest", Text: err.Error()}
			if e, ok := errors.AsType[*project.Error](err); ok {
				issue = project.Issue{Pos: e.Pos, Reason: "manifest", Text: e.Text}
			}
			if !seen[issue] {
				seen[issue] = true
				findings = append(findings, issue)
			}
			continue
		}
		states[l.State]++
		for _, n := range l.Notes {
			sort(n)
		}
	}
	if asJSON {
		output.PrintJSON(map[string]any{
			"request": map[string]any{"paths": args},
			"result": map[string]any{
				"ok": len(findings) == 0, "sources": sourceMaps(p),
				"blocks":   map[string]int{"declared": states[project.StateDeclared], "computed": states[project.StateComputed], "verified": states[project.StateVerified]},
				"findings": issueMaps(findings), "notes": issueMaps(notes),
			},
		})
	} else {
		for _, i := range findings {
			fmt.Printf("finding: %s\n", output.Printable(i.String()))
		}
		for _, i := range notes {
			fmt.Printf("note: %s\n", output.Printable(i.String()))
		}
		fmt.Printf("%d sources, %d types, %d data blocks (%d declared, %d computed, %d verified): %d findings, %d notes\n", len(p.Sources), len(p.Types), len(p.Blocks),
			states[project.StateDeclared], states[project.StateComputed], states[project.StateVerified], len(findings), len(notes))
	}
	if len(findings) > 0 {
		return ExitOperation(fmt.Errorf("%d findings", len(findings)))
	}
	return nil
}

func runProjectDiff(cmd *cobra.Command, args []string) error {
	asJSON, err := jsonFormat(projectDiffConf.Format)
	if err != nil {
		return err
	}
	var both [2]*project.Project
	for i, path := range args {
		if both[i], err = plcproject.Load([]string{path}); err != nil {
			return exitInput(err)
		}
	}
	changes, err := plcproject.Diff(both[0], both[1])
	if err != nil {
		return ExitRuntime(err)
	}
	if asJSON {
		if changes == nil {
			changes = []plcproject.Change{}
		}
		output.PrintJSON(map[string]any{"request": map[string]any{"old": args[0], "new": args[1]}, "result": map[string]any{"same": len(changes) == 0, "changes": changes}})
	} else {
		for _, c := range changes {
			fmt.Println(changeText(c))
		}
		if len(changes) == 0 {
			fmt.Println("No differences")
		}
	}
	if len(changes) > 0 {
		return ExitOperation(fmt.Errorf("%d differences", len(changes)))
	}
	return nil
}

// changeText is a line for a change: + for added, - for removed, ~ for changed. Of
// an object that was added or removed it has no more than the path.
func changeText(c plcproject.Change) string {
	path := output.Printable(c.Path)
	switch c.Change {
	case plcproject.Added:
		return "+ " + path + scalarText(": ", c.New)
	case plcproject.Removed:
		return "- " + path + scalarText(": ", c.Old)
	}
	return "~ " + path + ": " + scalarText("", c.Old) + " -> " + scalarText("", c.New)
}

func scalarText(prefix string, v any) string {
	switch v := v.(type) {
	case map[string]any, []any:
		return ""
	case string:
		return prefix + output.Printable(v)
	default:
		b, _ := json.Marshal(v)
		return prefix + string(b)
	}
}
