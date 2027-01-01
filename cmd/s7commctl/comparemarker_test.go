// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/gen"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/typed"
	"github.com/otfabric/go-s7comm/wire"
)

// driveHas is the data block 20 in a simulated controller. The zero value of lengthOf tells no
// length.
type driveHas struct {
	data     []byte // nil: there is no such data block
	lengthOf int
	read     byte // the code for a read, when it is refused
}

// marked is a data block of size bytes with a marker at its end.
func marked(size int, words [5]uint32) []byte {
	b := make([]byte, size-4*len(words), size)
	for _, w := range words {
		b = binary.BigEndian.AppendUint32(b, w)
	}
	return b
}

// controller serves the data block, and returns the port.
func (h driveHas) controller(t *testing.T) string {
	t.Helper()
	s, err := server.New(server.Config{CheckRead: func(server.Item) byte {
		if h.read != 0 {
			return h.read
		}
		return wire.RetCodeSuccess
	}})
	if err != nil {
		t.Fatal(err)
	}
	if h.data != nil {
		err = s.RegisterDB(20, h.data, server.AreaOptions{})
	}
	if h.lengthOf > 0 {
		info, err2 := wire.EncodeBlockInfoRecord(wire.BlockInfoData{Language: 5, SubBlockType: 0x0A, Number: 20, MC7Size: h.lengthOf})
		err = errors.Join(err, err2, s.SetBlocks([]server.Block{{Type: wire.BlockTypeDB, Number: 20, Info: info}}))
	}
	ln, err2 := net.Listen("tcp", "127.0.0.1:0")
	if err := errors.Join(err, err2); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = s.Serve(context.Background(), ln) }()
	t.Cleanup(func() { _ = s.Close(); <-done })
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	return port
}

// variant returns the marker of the project of the test data with one change.
func variant(t *testing.T, old, changed string) [5]uint32 {
	t.Helper()
	source := strings.Replace(readFile(t, driveExport), old, changed, 1)
	if source == readFile(t, driveExport) {
		t.Fatalf("no %q", old)
	}
	p, m, err := loadProject([]string{filepath.Join(projectDir(t, map[string]string{"Drive.xml": source}), "Drive.xml")}, driveManifest)
	if err != nil {
		t.Fatal(err)
	}
	words, err := gen.Marker(p, m, "Drive")
	if err != nil {
		t.Fatal(err)
	}
	return words
}

// This test is what holds compare marker and generated code together. The command compares the
// marker itself, because only generated code has all that typed.Block.CheckMarker needs. So here
// the data block comes out of code that generate go writes, and both are asked about the same
// simulated controller, for each answer that there is. The command says equal where generated
// code would go on to write, and nowhere else.
func TestCompareMarkerAsGeneratedCode(t *testing.T) {
	p, m, err := loadProject([]string{driveExport}, driveManifest)
	if err != nil {
		t.Fatal(err)
	}
	code, err := gen.Generate(p, m, gen.Options{Package: "plc", Writable: []string{"Drive.Setpoint"}})
	if err != nil {
		t.Fatal(err)
	}
	of := regexp.MustCompile(`Size: 30, Layout: "verified",\s+Digest: "([0-9a-f]{64})",\s+Policy: "([0-9a-f]{64})"`).FindSubmatch(code.Source)
	if of == nil {
		t.Fatalf("no data block in\n%s", code.Source)
	}
	generated := typed.Block{Name: "Drive", Number: 20, Size: 30, Layout: "verified", Digest: string(of[1]), Policy: string(of[2])}

	project, err := gen.Marker(p, m, "Drive")
	if err != nil {
		t.Fatal(err)
	}
	version := project
	version[0]++
	layout := variant(t, `Name="Setpoint" Datatype="Real"`, `Name="Setpoint" Datatype="DInt"`)
	policy := variant(t, `<Member Name="Enable" Datatype="Bool" />`, `<Member Name="Enable" Datatype="Bool"><AttributeList><BooleanAttribute Name="ExternalWritable" SystemDefined="true">false</BooleanAttribute></AttributeList></Member>`)
	if layout == project || policy == project || layout == policy {
		t.Fatalf("the same marker: %x, %x, %x", project, layout, policy)
	}
	longer := append(marked(30, project), 0, 0)

	const (
		oldProject = "Drive (DB20): mismatch. The project from before can still be in the controller"
		noSign     = "Drive (DB20): insufficient evidence. The marker is equal, and the length is not known."
		notRead    = "Drive (DB20): insufficient evidence. The marker could not be read: start no program that writes\n"
	)
	for name, test := range map[string]struct {
		has            driveHas
		marker, length string
		exit           int
		text           string
	}{
		"equal":                  {driveHas{data: marked(30, project), lengthOf: 30}, "equal", "equal", 0, "Drive (DB20): equal\n1 of 1 data block(s) equal, at the moment of the read. This does not replace the check before each write"},
		"another layout":         {driveHas{data: marked(30, layout), lengthOf: 30}, "other", "equal", 1, oldProject},
		"another policy only":    {driveHas{data: marked(30, policy), lengthOf: 30}, "other", "equal", 1, oldProject},
		"another version":        {driveHas{data: marked(30, version), lengthOf: 30}, "other-version", "equal", 1, oldProject},
		"no marker":              {driveHas{data: make([]byte, 30), lengthOf: 30}, "none", "equal", 1, oldProject},
		"longer":                 {driveHas{data: longer, lengthOf: 32}, "equal", "other", 1, oldProject},
		"longer, marker at end":  {driveHas{data: marked(32, project), lengthOf: 32}, "none", "other", 1, oldProject},
		"shorter":                {driveHas{data: marked(28, project), lengthOf: 28}, "not-there", "other", 1, oldProject},
		"shorter, not told":      {driveHas{data: marked(28, project)}, "not-there", "unknown", 1, notRead},
		"not there":              {driveHas{}, "not-there", "unknown", 1, notRead},
		"refused":                {driveHas{data: marked(30, project), lengthOf: 30, read: wire.RetCodeAccessFault}, "refused", "equal", 6, notRead + "  marker: access denied"},
		"refused, longer":        {driveHas{data: longer, lengthOf: 32, read: wire.RetCodeAccessFault}, "refused", "other", 6, oldProject},
		"length not told":        {driveHas{data: marked(30, project)}, "equal", "unknown", 1, noSign},
		"another, and not told":  {driveHas{data: marked(30, layout)}, "other", "unknown", 1, oldProject},
		"no marker and not told": {driveHas{data: make([]byte, 30)}, "none", "unknown", 1, oldProject},
	} {
		t.Run(name, func(t *testing.T) {
			port := test.has.controller(t)
			command := []string{"compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "127.0.0.1", "--port", port}
			r := runCLI(t, append(command, "--format", "json")...)
			if exitCode(r.err) != test.exit {
				t.Errorf("exit %d, want %d: %v", exitCode(r.err), test.exit, r.err)
			}
			out := r.jsonOut(t)
			block := field(t, out, "result", "blocks").([]any)[0].(map[string]any)
			wantField(t, block, test.marker, "marker")
			wantField(t, block, test.length, "length")
			_, verdict, _ := strings.Cut(test.text, ": ")
			verdict, _, _ = strings.Cut(strings.Split(verdict, "\n")[0], ".")
			if (verdict == verdictEqual) != (test.exit == 0) {
				t.Errorf("%q with exit %d", verdict, test.exit)
			}
			wantField(t, block, verdict, "verdict")
			wantField(t, out, verdict, "result", "verdict")
			for of, says := range map[string]string{"marker_reason": test.marker, "length_reason": test.length} {
				if reason := field(t, block, of); (reason == nil) != (says == "equal") {
					t.Errorf("%s of %s: %v", of, says, reason)
				}
			}
			if read := field(t, block, "controller_marker") != nil; read != (test.marker != "not-there" && test.marker != "refused") {
				t.Errorf("controller_marker: %v", field(t, block, "controller_marker"))
			}
			text := runCLI(t, command...).stdout
			if !strings.Contains(text, test.text) || strings.Count(text, verdict) < 2 {
				t.Errorf("no %q in\n%s", test.text, text)
			}

			at, err := net.LookupPort("tcp", port)
			if err != nil {
				t.Fatal(err)
			}
			c := client.New("127.0.0.1", client.WithPort(at), client.WithRackSlot(0, 1), client.WithTimeout(10*time.Second))
			defer func() { _ = c.Close() }()
			if err := c.Connect(t.Context()); err != nil {
				t.Fatal(err)
			}
			byMarker, byLength := generated.CheckMarker(t.Context(), c), generated.Check(t.Context(), c)
			if (byMarker == nil) != (test.marker == "equal") || (byLength == nil) != (test.length == "equal") || (byMarker == nil && byLength == nil) != (test.exit == 0) {
				t.Errorf("generated code: marker %v, length %v", byMarker, byLength)
			}
			// What is another marker for the one is no failed read for the other.
			if isOther := errors.Is(byMarker, typed.ErrMarker); isOther != (test.marker == "other" || test.marker == "other-version" || test.marker == "none") {
				t.Errorf("generated code: %v", byMarker)
			}
			if isOther := errors.Is(byLength, typed.ErrBlock); isOther != (test.length == "other") {
				t.Errorf("generated code: %v", byLength)
			}
		})
	}
}

// Several data blocks: the worst one decides, and what was not read comes first.
func TestCompareMarkerBlocks(t *testing.T) {
	second := strings.Replace(readFile(t, driveExport), `<Name>Recipe</Name>`, `<Name>Recipe2</Name>`, 1)
	drive := second[strings.Index(second, `  <SW.Blocks.GlobalDB ID="0">`):strings.Index(second, `  <SW.Blocks.GlobalDB ID="1">`)]
	pump := strings.NewReplacer(`ID="0"`, `ID="2"`, "<Name>Drive</Name>", "<Name>Pump</Name>", "<Number>20</Number>", "<Number>22</Number>").Replace(drive)
	export := filepath.Join(projectDir(t, map[string]string{"Both.xml": strings.Replace(second, "</Document>", pump+"</Document>", 1)}), "Both.xml")
	manifest := filepath.Join(projectDir(t, map[string]string{"m.json": strings.Replace(readFile(t, driveManifest), `"Drive": {`,
		`"Pump": {"number": 22, "size": 30, "offsets": {"Setpoint": "0.0", "Enable": "4.0", "Hours": "6.0", "LayoutMarker": "10.0"}}, "Drive": {`, 1)}), "m.json")
	p, m, err := loadProject([]string{export}, manifest)
	if err != nil {
		t.Fatal(err)
	}
	words, err := gen.Marker(p, m, "Drive")
	if err != nil {
		t.Fatal(err)
	}
	port := driveHas{data: marked(30, words), lengthOf: 30}.controller(t)
	command := []string{"compare", "marker", export, "--manifest", manifest, "--ip", "127.0.0.1", "--port", port}

	r := runCLI(t, command...)
	r.exits(t, 1, "1 of 2 data block(s) equal, 1 insufficient evidence")
	r.has(t, "Drive (DB20): equal\n", "Pump (DB22): insufficient evidence. ", "1 of 2 data block(s) equal, 1 insufficient evidence, at the moment of the read")
	runCLI(t, append(command, "--block", "Drive", "--block", "Drive")...).ok(t).has(t, "1 of 1 data block(s) equal")
	// The second one is asked on a connection that is gone. The code is that of the first.
	lost := newFakePLC(t)
	lost.read = func(byte, int, int, int) fakeReply { return fakeReply{hangUp: true} }
	r = runCLI(t, append(command, "--port", lost.port)...)
	r.exits(t, 4, "0 of 2 data block(s) equal, 1 insufficient evidence, 1 mismatch; not everything could be read")
	r.has(t, "Pump (DB22): insufficient evidence. The marker could not be read: start no program that writes\n  marker: ")
	if r := runCLI(t, append(command, "--block", "Pump", "--quiet")...); exitCode(r.err) != 1 || r.stdout != "" {
		t.Errorf("quiet: %v, %q", r.err, r.stdout)
	}
	if r := runCLI(t, append(command, "--block", "Drive", "--port", driveHas{data: marked(30, words)}.controller(t), "--quiet")...); exitCode(r.err) != 1 || !strings.Contains(r.err.Error(), "0 of 1 data block(s) equal, 1 insufficient evidence") {
		t.Errorf("quiet, and the length is not known: %v", r.err)
	}
}

// A connection that is lost, a controller that does not answer, and one that answers with too
// little: the marker was not read, and that is no marker that is equal or another one.
func TestCompareMarkerNotRead(t *testing.T) {
	command := func(p *fakePLC, more ...string) []string {
		return append(p.args("compare", "marker", driveExport, "--manifest", driveManifest, "--format", "json"), more...)
	}
	for name, test := range map[string]struct {
		plc    func(p *fakePLC)
		length string
		exit   int
	}{
		"the connection is lost": {func(p *fakePLC) { p.read = func(byte, int, int, int) fakeReply { return fakeReply{hangUp: true} } }, "other", 4},
		"too few bytes": {func(p *fakePLC) {
			p.read = func(byte, int, int, int) fakeReply { return fakeReply{data: make([]byte, 8)} }
		}, "other", 6},
		"no answer in time": {func(p *fakePLC) { p.slowAnswer = time.Minute }, "unknown", 5},
	} {
		t.Run(name, func(t *testing.T) {
			p := newFakePLC(t)
			test.plc(p)
			r := runCLI(t, command(p, "--request-timeout", "300")...)
			if exitCode(r.err) != test.exit || !strings.Contains(r.err.Error(), "not everything could be read") {
				t.Errorf("exit %d, want %d: %v", exitCode(r.err), test.exit, r.err)
			}
			block := field(t, r.jsonOut(t), "result", "blocks").([]any)[0].(map[string]any)
			wantField(t, block, "not-read", "marker")
			wantField(t, block, test.length, "length")
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	p := newFakePLC(t)
	p.read = func(byte, int, int, int) fakeReply { cancel(); return fakeReply{hangUp: true} }
	if r := runCLIContext(t, ctx, command(p)...); exitCode(r.err) != 130 || r.stdout != "" {
		t.Errorf("interrupted: %v, %q", r.err, r.stdout)
	}
	runCLI(t, "compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "127.0.0.1", "--port", closedPort(t)).exits(t, 4, "connect failed")

	// A number that no data block has: the library refuses it, and nothing is sent.
	none := markedBlock{typed.Block{Name: "Drive", Number: 70000, Size: 30}, make([]uint32, 5)}
	if r := none.compareWith(t.Context(), client.New("127.0.0.1")); r.verdict() != verdictUnknown || r.marker != compareNotRead || r.code == 0 {
		t.Errorf("%+v", r)
	}
}

// What is wrong is said before anything is sent: nothing listens here.
func TestCompareMarkerErrors(t *testing.T) {
	dir := projectDir(t, map[string]string{"Tank.db": tankBlock})
	closed := []string{"--ip", "127.0.0.1", "--port", closedPort(t)}
	for _, test := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{driveExport, "--ip", "x y"}, 2, "IP"},
		{[]string{driveExport, "--slot", "99"}, 2, "slot"},
		{[]string{driveExport, "--local-tsap", "1"}, 2, "--remote-tsap"},
		{[]string{driveExport, "--format", "xml"}, 2, "unknown format"},
		{[]string{driveExport, "--manifest", driveManifest, "--block", "Pump"}, 2, `no data block "Pump"`},
		{[]string{driveExport, "--manifest", driveManifest, "--block", "Recipe"}, 3, "gen: not writable"},
		{[]string{driveExport, "--manifest", manifestFile(t, `"Drive": {"offsets": {"Nothing": "0.0"}}`)}, 3, "Nothing"},
		{[]string{driveExport}, 3, "nothing has confirmed them"},
		{[]string{filepath.Join(dir, "no.db")}, 3, noSuchFile(t)},
		{[]string{dir}, 3, "no data block of the project ends with a member LayoutMarker"},
	} {
		runCLI(t, append(append([]string{"compare", "marker"}, closed...), test.args...)...).exits(t, test.exit, test.want)
	}
}
