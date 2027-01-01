// SPDX-License-Identifier: MIT

package plcproject

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/otfabric/go-s7comm/project"
	"github.com/otfabric/go-s7comm/twin"
)

const motor = `TYPE "Axis"
VERSION : 0.1
   STRUCT
      Speed : Int;   // rpm
      Ready : Bool;
   END_STRUCT;

END_TYPE

DATA_BLOCK "Motor"
{ S7_Optimized_Access := 'FALSE' }
VERSION : 0.1
NON_RETAIN
   STRUCT
      Count : DInt := 5;   // parts
      Axis : Array[1..2] of "Axis";
      Name : String[10] := 'abc';
   END_STRUCT;


BEGIN
   Axis[2].Speed := 7;

END_DATA_BLOCK
`

func write(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, paths ...string) *project.Project {
	t.Helper()
	p, err := Load(paths)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestLoad_Directory: the files of an export are found below a directory, named by
// their path in it, and what else lies there is not read.
func TestLoad_Directory(t *testing.T) {
	udt, db, _ := strings.Cut(motor, "DATA_BLOCK")
	dir := write(t, t.TempDir(), map[string]string{
		"types/Axis.UDT": udt, "types/Mode.nvt": "TYPE nvtMode : USInt ( OFF := 0, AUTO := 1 ); END_TYPE", "Motor.db": "DATA_BLOCK" + db,
		"Thumbs.db": "\xff\xfe", ".hidden.db": "\xff", ".git/x.xml": "\xff", "notes.txt": "\xff",
	})
	p := load(t, dir)
	var names []string
	for _, s := range p.Sources {
		names = append(names, s.Name)
	}
	if !slices.Equal(names, []string{"Motor.db", "types/Axis.UDT", "types/Mode.nvt"}) {
		t.Errorf("sources %v", names)
	}
	if p.Block("motor") == nil || p.Type("axis") == nil || p.NamedType("NVTMODE") == nil || len(p.Issues) != 0 {
		t.Errorf("project %+v", p)
	}
	if p := load(t, filepath.Join(dir, "Motor.db"), filepath.Join(dir, "types", "Axis.UDT")); len(p.Sources) != 2 || p.Sources[1].Name != "Axis.UDT" {
		t.Errorf("sources of files %+v", p.Sources)
	}
}

func TestLoad_Refused(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{"empty/readme.txt": "", "bad/a.db": "\xff", "two/a.db": motor, "three/a.db": motor})
	none := filepath.Join(dir, "none.db")
	_, missing := os.Stat(none)
	for name, paths := range map[string][]string{
		missing.(*os.PathError).Err.Error(): {none},
		"no .db, .udt":                      {filepath.Join(dir, "empty")},
		"not a TIA Portal":                  {filepath.Join(dir, "bad")},
		"two sources of one":                {filepath.Join(dir, "two", "a.db"), filepath.Join(dir, "three", "a.db")},
		"not a regular file":                {os.DevNull},
		"no .db, .udt, .nvt, .scl,":         {},
	} {
		if _, err := Load(paths); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%v: %v, want %q", paths, err, name)
		}
	}
	if os.Getuid() > 0 {
		locked := filepath.Join(dir, "two", "a.db")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := Load([]string{locked}); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("a file without permission: %v", err)
		}
		if err := os.Chmod(filepath.Join(dir, "three"), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "three"), 0o755) })
		if _, err := Load([]string{dir}); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("a directory without permission: %v", err)
		}
	}
}

func TestLoad_Limits(t *testing.T) {
	path := filepath.Join(write(t, t.TempDir(), map[string]string{"a.db": motor}), "a.db")
	l := loader{room: int64(len(motor))}
	if err := l.file(path, "a"); err != nil {
		t.Fatal(err)
	}
	if err := l.file(path, "b"); err == nil || !strings.Contains(err.Error(), "bytes in all files") {
		t.Errorf("more bytes than there is room for: %v", err)
	}
	l = loader{room: project.MaxBytes, inputs: make([]project.Input, maxFiles)}
	if err := l.file(path, "a"); err == nil || !strings.Contains(err.Error(), "files") {
		t.Errorf("more than the most files: %v", err)
	}
	if err := l.file(path+"x", "a"); !os.IsNotExist(err) {
		t.Errorf("a file that is gone: %v", err)
	}
}

func TestLoadManifest(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{
		"m.json":   `{"format": "s7-manifest/1", "source": "a test", "family": "S7-300", "blocks": {"Motor": {"number": 3}}}`,
		"bad.json": `{}`,
	})
	if m, err := LoadManifest(""); m != nil || err != nil {
		t.Errorf("no manifest: %v %v", m, err)
	}
	if m, err := LoadManifest(filepath.Join(dir, "m.json")); err != nil || m.Name != "m.json" || m.Family != project.FamilyS7300 {
		t.Errorf("manifest %+v (%v)", m, err)
	}
	for _, name := range []string{"bad.json", "none.json"} {
		if _, err := LoadManifest(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s is read", name)
		}
	}
}

func TestTypeText(t *testing.T) {
	for want, typ := range map[string]project.Type{
		"Int":                           {Kind: project.KindElementary, Name: "Int"},
		"String[20]":                    {Kind: project.KindElementary, Name: "String", Length: 20},
		"String[MAX]":                   {Kind: project.KindElementary, Name: "String", LengthText: `MAX`},
		`Array[0..9, 1..2] of "Axis"`:   {Kind: project.KindUser, Name: "Axis", Dimensions: []project.Dimension{{High: 9}, {Low: 1, High: 2}}},
		`Array[1..N] of Struct`:         {Kind: project.KindStruct, Dimensions: []project.Dimension{{Text: "1..N"}}},
		`"Nowhere"`:                     {Kind: project.KindMissing, Name: "Nowhere"},
		"IEC_TIMER":                     {Kind: project.KindSystem, Name: "IEC_TIMER"},
		"Array[-1..1] of Bool":          {Kind: project.KindElementary, Name: "Bool", Dimensions: []project.Dimension{{Low: -1, High: 1}}},
		"Array[0..1] of WString[16382]": {Kind: project.KindElementary, Name: "WString", Length: 16382, Dimensions: []project.Dimension{{High: 1}}},
	} {
		if got := TypeText(typ); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// diffText is what Diff says, one line for each change.
func diffText(t *testing.T, before, after string) []string {
	t.Helper()
	read := func(text string) *project.Project {
		p, err := project.Read(project.Input{Name: "a.db", Data: []byte(text)})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	changes, err := Diff(read(before), read(after))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range changes {
		a, _ := json.Marshal(c.Old)
		b, _ := json.Marshal(c.New)
		if len(a)+len(b) > 100 {
			a, b = nil, nil
		}
		out = append(out, strings.TrimSpace(c.Change+" "+c.Path+" "+string(a)+" "+string(b)))
	}
	return out
}

func TestDiff(t *testing.T) {
	change := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(motor) }
	for name, tc := range map[string]struct {
		after string
		want  []string
	}{
		"the same":                    {motor, nil},
		"a line more":                 {"\n" + motor, nil},
		"a name in capitals":          {change("Count :", "COUNT :"), []string{`changed blocks/COUNT/name "Count" "COUNT"`}},
		"a start value":               {change(":= 5;", ":= 6;"), []string{`changed blocks/Motor/members/Count/start "5" "6"`}},
		"a start value of an element": {change("Speed := 7;", "Speed := 8;"), []string{`changed blocks/Motor/starts/Axis[2].Speed/text "7" "8"`}},
		"a comment":                   {change("// parts", "// pieces"), []string{`changed blocks/Motor/members/Count/comment "parts" "pieces"`}},
		"an offset moves with the type before it": {change("Count : DInt", "Count : LInt"), []string{
			`changed blocks/Motor/layout/offsets/Axis "4.0" "8.0"`,
			`changed blocks/Motor/layout/offsets/Axis[1].Ready "6.0" "10.0"`,
			`changed blocks/Motor/layout/offsets/Axis[1].Speed "4.0" "8.0"`,
			`changed blocks/Motor/layout/offsets/Axis[2] "8.0" "12.0"`,
			`changed blocks/Motor/layout/offsets/Name "12.0" "16.0"`,
			`changed blocks/Motor/layout/size 24 28`,
			`changed blocks/Motor/members/Count/type/name "DInt" "LInt"`,
		}},
		"optimized access has no offsets": {change("'FALSE'", "'TRUE'"), []string{
			`changed blocks/Motor/access "standard" "optimized"`,
			`changed blocks/Motor/attributes/S7_Optimized_Access/value "FALSE" "TRUE"`,
			`removed blocks/Motor/layout`,
		}},
		"a block with another name": {change(`"Motor"`, `"Pump/2"`), []string{`removed blocks/Motor`, `added blocks/"Pump/2"`}},
	} {
		got := diffText(t, motor, tc.after)
		if name == "a name in capitals" { // the offsets have it too
			got = slices.DeleteFunc(got, func(s string) bool { return strings.Contains(s, "/offsets/") })
			tc.want = []string{`changed blocks/Motor/members/Count/name "Count" "COUNT"`}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

// TestDiff_Entries: entries without a name of their own, or with one that is there
// twice, are compared too.
func TestDiff_Entries(t *testing.T) {
	var d differ
	d.values(nil, map[string]any{
		"dims":  []any{map[string]any{"low": 0, "high": 1}},
		"same":  []any{map[string]any{"name": "X", "v": 1}, map[string]any{"name": "x", "v": 2}},
		"words": []any{"A", "B"},
		"none":  nil,
		"issue": []any{map[string]any{"reason": "constant", "in": "B", "text": "N"}},
		"kind":  "a",
	}, map[string]any{
		"dims":  []any{map[string]any{"low": 0, "high": 2}},
		"same":  []any{map[string]any{"name": "X", "v": 1}, map[string]any{"name": "x", "v": 3}},
		"words": []any{"A"},
		"none":  []any{},
		"issue": nil,
		"kind":  map[string]any{},
	})
	var got []string
	for _, c := range d.changes {
		got = append(got, c.Change+" "+c.Path)
	}
	want := []string{"changed dims/0/high", "removed issue/constant B  N", "changed kind", "changed same/x#2/v", "removed words/1"}
	if !slices.Equal(got, want) {
		t.Errorf("%q\nwant %q", got, want)
	}
}

// TestLoad_Link: a path that is a link to a directory is that directory, with or
// without a separator at its end.
func TestLoad_Link(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{"types/a.db": motor})
	link := filepath.Join(t.TempDir(), "export")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	for _, path := range []string{dir, link, link + string(filepath.Separator)} {
		if p := load(t, path); len(p.Sources) != 1 || p.Sources[0].Name != "types/a.db" {
			t.Errorf("%s: sources %+v", path, p.Sources)
		}
	}
}

// closer is a file whose Close fails with err.
type closer struct {
	io.Reader
	err error
}

func (c closer) Close() error { return c.err }

// TestLoad_ReadFails: a file that cannot be read to its end is no part of the
// project, and the error names it.
func TestLoad_ReadFails(t *testing.T) {
	gone := errors.New("disk gone")
	for name, f := range map[string]closer{
		"read":  {io.MultiReader(strings.NewReader("DATA_BLOCK"), iotest.ErrReader(gone)), nil},
		"close": {strings.NewReader(motor), gone},
	} {
		l := loader{room: project.MaxBytes}
		if err := l.add(f, "x/a.db", "a.db"); !errors.Is(err, gone) || !strings.HasPrefix(err.Error(), "x/a.db: ") || len(l.inputs) != 0 {
			t.Errorf("%s: %v with %d inputs", name, err, len(l.inputs))
		}
	}
}

// TestDiff_NoLayout: a block whose layout cannot be asked for is an error, on
// either side, and not a difference. A project that Read did not make has such.
func TestDiff_NoLayout(t *testing.T) {
	read, err := project.Read(project.Input{Name: "a.db", Data: []byte(motor)})
	if err != nil {
		t.Fatal(err)
	}
	made := &project.Project{Blocks: []project.DataBlock{{Name: "Pump"}, {Name: "Fan"}}}
	for _, both := range [][2]*project.Project{{made, read}, {read, made}} {
		changes, err := Diff(both[0], both[1])
		if err == nil || changes != nil || !strings.Contains(err.Error(), `"Pump"`) || !strings.Contains(err.Error(), `"Fan"`) {
			t.Errorf("%v, %v", changes, err)
		}
	}
}

func TestLoadScenario(t *testing.T) {
	if s, err := LoadScenario(""); s != nil || err != nil {
		t.Errorf("%v, %v", s, err)
	}
	file := filepath.Join(t.TempDir(), "scenario.json")
	if _, err := LoadScenario(file); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	for text, want := range map[string]error{`{"version": 1}`: nil, `{"version": 2}`: twin.ErrScenario, strings.Repeat(" ", 1<<20+1): twin.ErrLimit} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := LoadScenario(file); !errors.Is(err, want) || (s == nil) != (want != nil) {
			t.Errorf("%.20s: %v, %v", text, s, err)
		}
	}
}

// endless is a file that does not end, and counts what is read of it.
type endless struct{ read int }

func (e *endless) Read(b []byte) (int, error) { e.read += len(b); return len(b), nil }
func (*endless) Close() error                 { return nil }

// A scenario that is too long is not read to its end.
func TestScenarioTooLong(t *testing.T) {
	f := new(endless)
	if _, err := readScenario(f, "long.json"); !errors.Is(err, twin.ErrLimit) || !strings.HasPrefix(err.Error(), "long.json: ") || f.read > maxScenario+1 {
		t.Errorf("%v after %d bytes", err, f.read)
	}
}
