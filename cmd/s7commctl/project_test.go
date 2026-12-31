// SPDX-License-Identifier: MIT

package s7commctl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/otfabric/go-s7comm/project"

	"github.com/otfabric/s7commctl/internal/app/plcproject"
)

const axisType = `TYPE "Axis"
VERSION : 0.1
   STRUCT
      Speed : Int;   // rpm
      Ready : Bool;
   END_STRUCT;

END_TYPE
`

const motorBlock = `DATA_BLOCK "Motor"
{ S7_Optimized_Access := 'FALSE' }
TITLE = Conveyor
VERSION : 0.1
NON_RETAIN
   STRUCT
      Count : DInt := 5;   // parts
      Axis : Array[1..2] of "Axis";
      Pos : Struct
         X : Real;
      END_STRUCT;
   END_STRUCT;


BEGIN

END_DATA_BLOCK
`

const tagTable = `<?xml version="1.0" encoding="utf-8"?>
<Document>
  <Engineering version="V18" />
  <SW.Tags.PlcTagTable ID="0">
    <AttributeList><Name>IO</Name></AttributeList>
    <ObjectList>
      <SW.Tags.PlcTag ID="1" CompositionName="Tags">
        <AttributeList><DataTypeName>Bool</DataTypeName><LogicalAddress>%I0.1</LogicalAddress><Name>Start</Name></AttributeList>
      </SW.Tags.PlcTag>
      <SW.Tags.PlcUserConstant ID="2" CompositionName="UserConstants">
        <AttributeList><DataTypeName>Int</DataTypeName><Name>Most</Name><Value>7</Value></AttributeList>
      </SW.Tags.PlcUserConstant>
    </ObjectList>
  </SW.Tags.PlcTagTable>
</Document>
`

// projectDir writes files into a new directory and returns it.
func projectDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func motorProject(t *testing.T) string {
	t.Helper()
	return projectDir(t, map[string]string{"Axis.udt": axisType, "Motor.db": motorBlock, "IO.xml": tagTable})
}

func manifestFile(t *testing.T, blocks string) string {
	t.Helper()
	return filepath.Join(projectDir(t, map[string]string{"m.json": `{"format": "s7-manifest/1", "source": "a test", "family": "S7-1500", "blocks": {` + blocks + `}}`}), "m.json")
}

// motorManifest gives every offset that Motor needs to be verified.
const motorManifest = `"Motor": {"number": 12, "size": 16, "offsets": {"Count": "0.0", "Axis": "4.0", "Axis[1].Speed": "4.0", "Axis[1].Ready": "6.0", "Axis[2]": "8.0", "Pos": "12.0", "Pos.X": "12.0"}}`

// pressBlock has a type of the controller and one of a named value type.
const pressBlock = `DATA_BLOCK "Press"
{ S7_Optimized_Access := 'FALSE' }
VERSION : 0.1
   STRUCT
      Count : Int;   // parts
      Hold : IEC_TIMER;
      Mode : "nvtMode" := "nvtMode"#AUTO;
      Force : Real;   // kN
   END_STRUCT;
BEGIN
END_DATA_BLOCK
`

// TestProjectTypes: the values around a type of the controller have their offsets, and
// a named value type is taken from a directory.
func TestProjectTypes(t *testing.T) {
	dir := projectDir(t, map[string]string{"Press.db": pressBlock, "Mode.nvt": "TYPE\n   nvtMode : USInt ( OFF := 0, AUTO := 1 ) := OFF;\nEND_TYPE\n"})
	runCLI(t, "project", "inspect", dir).ok(t).has(t, "Named value types: 1", "nvtMode  USInt  2 values", "Press  DB?  standard  computed")
	runCLI(t, "project", "inspect", dir, "--block", "Press").ok(t).has(t, "0.0 ", "2.0 ", "18.0", "20.0", "nvtMode", "kN")
	runCLI(t, "project", "validate", dir).ok(t).has(t, "0 findings")

	m := runCLI(t, "project", "inspect", dir, "--format", "json").ok(t).jsonOut(t)
	named := field(t, m, "result", "named_types").([]any)[0].(map[string]any)
	wantField(t, named, "USInt", "of")
	wantField(t, named, "OFF", "default")
	wantField(t, named["values"].([]any)[1].(map[string]any), "1", "value")

	out := filepath.Join(t.TempDir(), "plc.go")
	runCLI(t, "generate", "go", dir, "--manifest", manifestFile(t, `"Press": {"number": 7}`), "--output", out).ok(t)
	code, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(code), "Force") || !strings.Contains(string(code), "IEC_TIMER") {
		t.Errorf("%v\n%s", err, code)
	}
}

func TestProjectInspect(t *testing.T) {
	dir := motorProject(t)
	runCLI(t, "project", "inspect", dir).ok(t).has(t,
		"Sources: 3", "Axis.udt  tia-source", "V18", "Types: 1", "Axis  2 members", "Data blocks: 1",
		"Motor  DB?  standard  computed  16 bytes  Conveyor", "Tag tables: 1", "IO       1 tags  1 constants", "Start  Bool    %I0.1", "Most   Int     7",
		"Not understood or left out: 0")
	runCLI(t, "project", "inspect", dir, "--manifest", manifestFile(t, motorManifest)).ok(t).has(t, "Motor  DB12  standard  verified  16 bytes")

	m := runCLI(t, "project", "inspect", dir, "--format", "json").ok(t).jsonOut(t)
	result := field(t, m, "result").(map[string]any)
	block := result["blocks"].([]any)[0].(map[string]any)
	wantField(t, block, "computed", "state")
	wantField(t, block, float64(16), "size")
	wantField(t, block, nil, "number")
	members := block["members"].([]any)
	wantField(t, members[1].(map[string]any), `Array[1..2] of "Axis"`, "type")
	wantField(t, members[2].(map[string]any)["members"].([]any)[0].(map[string]any), "X", "name")
	table := result["tag_tables"].([]any)[0].(map[string]any)
	wantField(t, table["tags"].([]any)[0].(map[string]any), "%I0.1", "address")
	wantField(t, table["constants"].([]any)[0].(map[string]any), "7", "value")
	if issues := result["issues"].([]any); len(issues) != 0 {
		t.Errorf("issues %v", issues)
	}
}

// TestProjectInspect_Issues: what was not understood is listed, with its place.
func TestProjectInspect_Issues(t *testing.T) {
	dir := projectDir(t, map[string]string{"Motor.db": motorBlock}) // without the type "Axis"
	runCLI(t, "project", "inspect", dir).ok(t).has(t, "Not understood or left out: 1\n  Motor.db:8: missing-type:")
	m := runCLI(t, "project", "inspect", dir, "--format", "json").ok(t).jsonOut(t)
	issues := field(t, m, "result", "issues").([]any)
	if len(issues) != 1 {
		t.Fatalf("issues %v", issues)
	}
	wantField(t, issues[0].(map[string]any), "missing-type", "reason")
	wantField(t, issues[0].(map[string]any), "Motor.db", "source")
}

func TestProjectInspect_Block(t *testing.T) {
	dir := motorProject(t)
	runCLI(t, "project", "inspect", dir, "--block", "motor").ok(t).has(t,
		"Motor DB?, standard access, computed, 16 bytes", "0.0     DInt  Count          5      parts", "8.0     Int   Axis[2].Speed         rpm", "12.0    Real  Pos.X")
	runCLI(t, "project", "inspect", dir, "--block", "Motor", "--limit", "2").ok(t).has(t, "Axis[1].Speed", "... more than 2 values").lacks(t, "Axis[1].Ready")

	m := runCLI(t, "project", "inspect", dir, "--block", "Motor", "--limit", "6", "--manifest", manifestFile(t, motorManifest), "--format", "json").ok(t).jsonOut(t)
	wantField(t, m, float64(12), "result", "number")
	wantField(t, m, "verified", "result", "state")
	wantField(t, m, false, "result", "truncated")
	values := field(t, m, "result", "values").([]any)
	if len(values) != 6 {
		t.Fatalf("%d values", len(values))
	}
	last := values[5].(map[string]any)
	wantField(t, last, "Pos.X", "path")
	wantField(t, last, "12.0", "offset")
	wantField(t, last, float64(4), "size")

	// A block without offsets: its values are shown, and the reason is.
	optimized := projectDir(t, map[string]string{"Axis.udt": axisType, "Motor.db": strings.Replace(motorBlock, "FALSE", "TRUE", 1)})
	runCLI(t, "project", "inspect", optimized, "--block", "Motor").ok(t).has(t, "optimized access, declared, -", "Note: Motor.db:1: optimized:", "-       DInt  Count")
	m = runCLI(t, "project", "inspect", optimized, "--block", "Motor", "--format", "json").ok(t).jsonOut(t)
	wantField(t, m, nil, "result", "size")
	wantField(t, field(t, m, "result", "values").([]any)[0].(map[string]any), nil, "offset")

	// A block of a type, and one of an array, whose elements have no declaration.
	of := projectDir(t, map[string]string{"a.db": axisType + strings.NewReplacer(`"Motor"`, `"One"`).Replace(`
DATA_BLOCK "Motor"
{ S7_Optimized_Access := 'FALSE' }
VERSION : 0.1
NON_RETAIN
"Axis"

BEGIN

END_DATA_BLOCK
`)})
	wantField(t, runCLI(t, "project", "inspect", of, "--block", "One", "--format", "json").ok(t).jsonOut(t), `"Axis"`, "result", "of")
	if c := valueComment(project.Placed{}); c != "" {
		t.Errorf("comment %q without a declaration", c)
	}
}

func TestProject_Usage(t *testing.T) {
	dir := motorProject(t)
	for _, args := range [][]string{{"inspect"}, {"validate"}, {"diff", dir}, {"diff", dir, dir, dir}} {
		if err := runCLI(t, append([]string{"project"}, args...)...).err; exitCode(err) != codeUsage {
			t.Errorf("%v: %v", args, err)
		}
	}
	runCLI(t, "project", "inspect", dir, "--block", "Pump").wantUsage(t, `no data block "Pump"`)
	runCLI(t, "project", "inspect", dir, "--limit", "-1").wantUsage(t, "--limit must be 0 or more")
	for _, args := range [][]string{{"inspect", dir}, {"validate", dir}, {"diff", dir, dir}} {
		runCLI(t, append(append([]string{"project"}, args...), "--format", "xml")...).wantUsage(t, `unknown format "xml"`)
	}
}

// TestProject_InvalidInput: a file that cannot be read is exit 3, or 9 when the
// system refuses it.
func TestProject_InvalidInput(t *testing.T) {
	dir := motorProject(t)
	none := filepath.Join(dir, "none.db")
	invalid := func(code int) bool { return code == codeInvalidInput }
	for _, args := range [][]string{
		{"inspect", none}, {"validate", none}, {"diff", none, dir}, {"diff", dir, none},
		{"inspect", dir, "--manifest", none},
		{"inspect", dir, "--manifest", manifestFile(t, `"Pump": {"number": 1}`)},
		{"inspect", dir, "--block", "Motor", "--manifest", manifestFile(t, `"Motor": {"size": 1}`)},
		{"inspect", projectDir(t, map[string]string{"a.db": "DATA_BLOCK"})},
	} {
		runCLI(t, append([]string{"project"}, args...)...).wantCode(t, "", invalid, "3")
	}
	if os.Getuid() > 0 {
		locked := filepath.Join(dir, "Motor.db")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		runCLI(t, "project", "inspect", locked).wantCode(t, "", func(code int) bool { return code == codePermission }, "9")
	}
}

func TestProjectValidate(t *testing.T) {
	dir := motorProject(t)
	runCLI(t, "project", "validate", dir).ok(t).has(t, "3 sources, 1 types, 1 data blocks (0 declared, 1 computed, 0 verified): 0 findings, 0 notes")
	runCLI(t, "project", "validate", dir, "--manifest", manifestFile(t, motorManifest)).ok(t).has(t, "1 verified): 0 findings")

	// Optimized access is a note, and a type that no file defines a finding.
	r := runCLI(t, "project", "validate", projectDir(t, map[string]string{"Motor.db": strings.Replace(motorBlock, "FALSE", "TRUE", 1)})).wantFindings(t, "findings")
	r.has(t, "finding: Motor.db:8: missing-type:", "note: Motor.db:1: optimized:")

	// A manifest that is wrong is one finding, however many blocks there are.
	two := projectDir(t, map[string]string{"Axis.udt": axisType, "Motor.db": motorBlock, "Pump.db": strings.Replace(motorBlock, "Motor", "Pump", 1)})
	runCLI(t, "project", "validate", two, "--manifest", manifestFile(t, `"Fan": {"number": 1}`)).wantFindings(t, "1 findings").
		has(t, `finding: m.json:1: manifest: no data block "Fan" in the project`)
	runCLI(t, "project", "validate", two, "--manifest", manifestFile(t, `"Motor": {"offsets": {"Count": "2.0"}}`)).wantFindings(t, "1 findings").
		has(t, `is at 2.0 in the manifest and at 0.0 by the rules`)
	// An offset is missing.
	runCLI(t, "project", "validate", two, "--manifest", manifestFile(t, `"Motor": {"offsets": {"Count": "0.0"}}`)).wantFindings(t, "1 findings").has(t, "not-given")

	m := runCLI(t, "project", "validate", two, "--manifest", manifestFile(t, `"Motor": {"size": 1}`), "--format", "json").wantFindings(t, "1 findings").jsonOut(t)
	wantField(t, m, false, "result", "ok")
	wantField(t, m, float64(1), "result", "blocks", "computed")
	wantField(t, field(t, m, "result", "findings").([]any)[0].(map[string]any), "manifest", "reason")
	if notes := field(t, m, "result", "notes").([]any); len(notes) != 0 {
		t.Errorf("notes %v", notes)
	}
}

func TestProjectDiff(t *testing.T) {
	before := motorProject(t)
	after := projectDir(t, map[string]string{"all.db": axisType + strings.Replace(motorBlock, "Count : DInt := 5;", "Count : LInt := 6;", 1), "IO.xml": strings.Replace(tagTable, "Most", "Least", 1)})
	runCLI(t, "project", "diff", before, before).ok(t).has(t, "No differences")
	runCLI(t, "project", "diff", before, after).wantFindings(t, "differences").has(t,
		"~ blocks/Motor/layout/offsets/Pos.X: 12.0 -> 16.0\n", "~ blocks/Motor/layout/size: 16 -> 20\n",
		"~ blocks/Motor/members/Count/start: 5 -> 6\n", "- tables/IO/constants/Most\n", "+ tables/IO/constants/Least\n")

	m := runCLI(t, "project", "diff", before, before, "--format", "json").ok(t).jsonOut(t)
	wantField(t, m, true, "result", "same")
	if changes := field(t, m, "result", "changes").([]any); len(changes) != 0 {
		t.Errorf("changes %v", changes)
	}
	m = runCLI(t, "project", "diff", before, after, "--format", "json").wantFindings(t, "differences").jsonOut(t)
	wantField(t, m, false, "result", "same")
	first := field(t, m, "result", "changes").([]any)[0].(map[string]any)
	wantField(t, first, "changed", "change")
	wantField(t, first, "4.0", "old")
	wantField(t, first, "8.0", "new")
}

func TestChangeText(t *testing.T) {
	for want, c := range map[string]plcproject.Change{
		"+ a: x":             {Change: plcproject.Added, Path: "a", New: "x"},
		"- a: true":          {Change: plcproject.Removed, Path: "a", Old: true},
		"~ a: x -> ":         {Change: plcproject.Changed, Path: "a", Old: "x", New: []any{}},
		"~ a: null -> \\x1b": {Change: plcproject.Changed, Path: "a", New: "\x1b"},
	} {
		if got := changeText(c); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestProject_OutputFails: output that cannot be written is exit 10.
func TestProject_OutputFails(t *testing.T) {
	p, err := plcproject.Load([]string{motorProject(t)})
	if err != nil {
		t.Fatal(err)
	}
	l, err := p.Layout("Motor", nil)
	if err != nil {
		t.Fatal(err)
	}
	if code := exitCodeOf(t, printProject(failingWriter{}, p, []*project.Layout{l})); code != codeInternal {
		t.Errorf("exit %d", code)
	}
}
