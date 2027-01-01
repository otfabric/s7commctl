// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/gen"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/typed"
	"github.com/otfabric/go-s7comm/wire"

	"github.com/otfabric/s7commctl/internal/socks5test"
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
	last := project
	last[4] ^= 1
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
		"equal":                  {driveHas{data: marked(30, project), lengthOf: 30}, "equal", "equal", 0, "Drive (DB20): equal\n1 of 1 compared data block(s) equal, at the moment of the read. This does not replace the check before each write"},
		"another layout":         {driveHas{data: marked(30, layout), lengthOf: 30}, "other", "equal", 1, oldProject},
		"another policy only":    {driveHas{data: marked(30, policy), lengthOf: 30}, "other", "equal", 1, oldProject},
		"another version":        {driveHas{data: marked(30, version), lengthOf: 30}, "other-version", "equal", 1, oldProject},
		"another last word":      {driveHas{data: marked(30, last), lengthOf: 30}, "other", "equal", 1, oldProject},
		"no marker":              {driveHas{data: make([]byte, 30), lengthOf: 30}, "none", "equal", 1, oldProject},
		"longer":                 {driveHas{data: longer, lengthOf: 32}, "equal", "other", 1, oldProject},
		"longer, marker at end":  {driveHas{data: marked(32, project), lengthOf: 32}, "none", "other", 1, oldProject},
		"shorter":                {driveHas{data: marked(28, project), lengthOf: 28}, "not-there", "other", 1, oldProject},
		"shorter, not told":      {driveHas{data: marked(28, project)}, "not-there", "unknown", 1, notRead},
		"not there":              {driveHas{}, "not-there", "unknown", 1, notRead},
		"refused":                {driveHas{data: marked(30, project), lengthOf: 30, read: wire.RetCodeAccessFault}, "refused", "equal", 6, notRead + "  marker: access denied"},
		"refused, longer":        {driveHas{data: longer, lengthOf: 32, read: wire.RetCodeAccessFault}, "refused", "other", 1, oldProject},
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

// Several data blocks: one that is a mismatch decides, and then one that was not read.
func TestCompareMarkerBlocks(t *testing.T) {
	export, manifest := twoMarked(t, func(member, offsets string) (string, string) { return member, offsets })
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
	r.exits(t, 1, "1 of 2 compared data block(s) equal, 1 insufficient evidence")
	r.has(t, "Drive (DB20): equal\n", "Pump (DB22): insufficient evidence. ", "1 of 2 compared data block(s) equal, 1 insufficient evidence, at the moment of the read")
	runCLI(t, append(command, "--block", "Drive", "--block", "Drive")...).ok(t).has(t, "1 of 1 compared data block(s) equal")
	if r := runCLI(t, append(command, "--block", "Pump", "--quiet")...); exitCode(r.err) != 1 || r.stdout != "" {
		t.Errorf("quiet: %v, %q", r.err, r.stdout)
	}
	if r := runCLI(t, append(command, "--block", "Drive", "--port", driveHas{data: marked(30, words)}.controller(t), "--quiet")...); exitCode(r.err) != 1 || !strings.Contains(r.err.Error(), "0 of 1 compared data block(s) equal, 1 insufficient evidence") {
		t.Errorf("quiet, and the length is not known: %v", r.err)
	}

	// A mismatch gives 1 in both orders, and only without one a failed read gives its own code.
	pumpWords, err := gen.Marker(p, m, "Pump")
	if err != nil {
		t.Fatal(err)
	}
	good := map[int][]byte{20: marked(30, words)[10:], 22: marked(30, pumpWords)[10:]}
	answers := map[string]func(db int) fakeReply{
		"equal":    func(db int) fakeReply { return fakeReply{data: good[db]} },
		"mismatch": func(int) fakeReply { return fakeReply{data: make([]byte, 20)} },
		"refused":  func(int) fakeReply { return fakeReply{ret: wire.RetCodeAccessFault} },
		"lost":     func(int) fakeReply { return fakeReply{hangUp: true} },
	}
	const (
		mismatch = "0 of 2 compared data block(s) equal, 1 insufficient evidence, 1 mismatch; not everything could be read"
		noneIs   = "1 of 2 compared data block(s) equal, 1 insufficient evidence; not everything could be read"
		neither  = "0 of 2 compared data block(s) equal, 2 insufficient evidence; not everything could be read"
	)
	for _, test := range []struct {
		first, second string
		exit          int
		want          string
	}{
		{"mismatch", "refused", 1, mismatch},
		{"refused", "mismatch", 1, mismatch},
		{"mismatch", "lost", 1, mismatch},
		{"equal", "refused", 6, noneIs},
		{"refused", "equal", 6, noneIs},
		{"equal", "lost", 4, neither},
		{"refused", "lost", 6, neither},
	} {
		for _, order := range [][]string{{"Drive", "Pump"}, {"Pump", "Drive"}} {
			t.Run(test.first+", "+test.second+", "+order[0]+" first", func(t *testing.T) {
				plc := newFakePLC(t)
				plc.szl = tellsLength(30)
				number := map[string]int{"Drive": 20, "Pump": 22}[order[0]]
				plc.read = func(_ byte, db, _, _ int) fakeReply {
					if db == number {
						return answers[test.first](db)
					}
					return answers[test.second](db)
				}
				r := runCLI(t, append(command, "--port", plc.port, "--block", order[0], "--block", order[1], "--format", "json")...)
				r.exits(t, test.exit, test.want)
				verdict := verdictUnknown
				if test.exit == 1 {
					verdict = verdictMismatch
				}
				wantField(t, r.jsonOut(t), verdict, "result", "verdict")
			})
		}
	}
}

// tellsLength answers the question for a data block with its length.
func tellsLength(size int) func(id, index uint16) fakeReply {
	return func(id, index uint16) fakeReply {
		if id == wire.SZLBlockInfo {
			return fakeReply{data: blockInfo(int(index), 100, 20, size)}
		}
		return defaultSZL(id, index)
	}
}

// A connection that is lost, a controller that does not answer, and one that says success and
// gives too little or too much: the marker was not read. That is no marker that is equal and no
// other one, whatever the bytes are.
func TestCompareMarkerNotRead(t *testing.T) {
	command := func(p *fakePLC, more ...string) []string {
		return append(p.args("compare", "marker", driveExport, "--manifest", driveManifest, "--format", "json"), more...)
	}
	gives := func(reply fakeReply) func(p *fakePLC) {
		return func(p *fakePLC) { p.read = func(byte, int, int, int) fakeReply { return reply } }
	}
	p, m, err := loadProject([]string{driveExport}, driveManifest)
	if err != nil {
		t.Fatal(err)
	}
	words, err := gen.Marker(p, m, "Drive")
	if err != nil {
		t.Fatal(err)
	}
	marker := marked(30, words)[10:]
	for name, test := range map[string]struct {
		plc    func(p *fakePLC)
		length string
		exit   int
		reason string
	}{
		"the connection ends in place of the marker": {gives(fakeReply{hangUp: true}), "unknown", 4, ""},
		"no bytes":             {gives(fakeReply{}), "equal", 6, "no data"},
		"one byte":             {gives(fakeReply{data: marker[:1]}), "equal", 6, "requested 20, got 1"},
		"other bytes, too few": {gives(fakeReply{data: make([]byte, 8)}), "equal", 6, "requested 20, got 8"},
		"one byte too few":     {gives(fakeReply{data: marker[:19]}), "equal", 6, "requested 20, got 19"},
		"one byte too many":    {gives(fakeReply{data: append(marker[:20:20], 0)}), "equal", 6, "21 bytes for 20 requested"},
		"no answer in time":    {func(p *fakePLC) { p.slowAnswer = time.Minute }, "unknown", 5, ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := newFakePLC(t)
			p.szl = tellsLength(30)
			test.plc(p)
			r := runCLI(t, command(p, "--request-timeout", "300")...)
			r.exits(t, test.exit, "0 of 1 compared data block(s) equal, 1 insufficient evidence; not everything could be read")
			block := field(t, r.jsonOut(t), "result", "blocks").([]any)[0].(map[string]any)
			wantField(t, block, verdictUnknown, "verdict")
			wantField(t, block, "not-read", "marker")
			wantField(t, block, test.length, "length")
			if reason, _ := field(t, block, "marker_reason").(string); reason == "" || !strings.Contains(reason, test.reason) {
				t.Errorf("no %q in %q", test.reason, reason)
			}
			if found := field(t, block, "controller_marker"); found != nil {
				t.Errorf("controller_marker: %v", found)
			}
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	plc := newFakePLC(t)
	plc.read = func(byte, int, int, int) fakeReply { cancel(); return fakeReply{hangUp: true} }
	if r := runCLIContext(t, ctx, command(plc)...); exitCode(r.err) != 130 || r.stdout != "" {
		t.Errorf("interrupted: %v, %q", r.err, r.stdout)
	}
	runCLI(t, "compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "127.0.0.1", "--port", closedPort(t)).exits(t, 4, "connect failed")

	// A number that no data block has: the library refuses it, and nothing is sent.
	none := markedBlock{typed.Block{Name: "Drive", Number: 70000, Size: 30}, make([]uint32, 5)}
	if r := compareMarkers(t.Context(), client.New("127.0.0.1"), []markedBlock{none})[0]; r.verdict() != verdictUnknown || r.marker != compareNotRead || r.markerCode == 0 {
		t.Errorf("%+v", r)
	}
}

// Each of the five words counts, and each bit of it.
func TestCompareWords(t *testing.T) {
	want := []uint32{0x53374D02, 2, 3, 4, 5}
	if got, reason := compareWords(slices.Clone(want), want); got != compareEqual || reason != "" {
		t.Errorf("%q, %q", got, reason)
	}
	for word := range want {
		for bit := range 32 {
			found := slices.Clone(want)
			found[word] ^= 1 << bit
			if got, reason := compareWords(found, want); got == compareEqual || reason == "" {
				t.Errorf("word %d, bit %d: %q, %q", word, bit, got, reason)
			}
		}
	}
}

// twoMarked writes a project with a marker in Drive and in Pump, DB20 and DB22, after change has
// been at the last member of Pump and at its name in the manifest.
func twoMarked(t *testing.T, change func(member, offsets string) (string, string)) (export, manifest string) {
	t.Helper()
	source := readFile(t, driveExport)
	drive := source[strings.Index(source, `  <SW.Blocks.GlobalDB ID="0">`):strings.Index(source, `  <SW.Blocks.GlobalDB ID="1">`)]
	pump := strings.NewReplacer(`ID="0"`, `ID="2"`, "<Name>Drive</Name>", "<Name>Pump</Name>", "<Number>20</Number>", "<Number>22</Number>").Replace(drive)
	start := strings.Index(pump, `    <Member Name="LayoutMarker"`)
	end := start + strings.Index(pump[start:], "</Member>\n") + len("</Member>\n")
	member, offsets := change(pump[start:end], `"size": 30, "offsets": {"Setpoint": "0.0", "Enable": "4.0", "Hours": "6.0", "LayoutMarker": "10.0"}`)
	pump = pump[:start] + member + pump[end:]
	export = filepath.Join(projectDir(t, map[string]string{"Both.xml": strings.Replace(source, "</Document>", pump+"</Document>", 1)}), "Both.xml")
	return export, filepath.Join(projectDir(t, map[string]string{"m.json": strings.Replace(readFile(t, driveManifest), `"Drive": {`, `"Pump": {"number": 22, `+offsets+`}, "Drive": {`, 1)}), "m.json")
}

// A data block that had a marker is not left out in silence: one whose marker is no valid one is
// an error, and one without any is named. Old code may still write to both.
func TestCompareMarkerLeavesNothingOut(t *testing.T) {
	p, m, err := loadProject([]string{driveExport}, driveManifest)
	if err != nil {
		t.Fatal(err)
	}
	words, err := gen.Marker(p, m, "Drive")
	if err != nil {
		t.Fatal(err)
	}
	port := driveHas{data: marked(30, words), lengthOf: 30}.controller(t)
	for name, test := range map[string]struct {
		change func(member, offsets string) (string, string)
		exit   int
	}{
		"in other letters": {func(member, offsets string) (string, string) {
			return strings.Replace(member, "LayoutMarker", "Layoutmarker", 1), strings.Replace(offsets, "LayoutMarker", "Layoutmarker", 1)
		}, 3},
		"a member behind it": {func(member, offsets string) (string, string) {
			return member + `    <Member Name="Extra" Datatype="Int" />` + "\n", `"size": 32, ` + strings.TrimPrefix(strings.Replace(offsets, `"10.0"`, `"10.0", "Extra": "30.0"`, 1), `"size": 30, `)
		}, 3},
		"removed": {func(_, offsets string) (string, string) {
			return "", `"size": 10, ` + strings.TrimPrefix(strings.Replace(offsets, `, "LayoutMarker": "10.0"`, "", 1), `"size": 30, `)
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			export, manifest := twoMarked(t, test.change)
			command := []string{"compare", "marker", export, "--manifest", manifest, "--ip", "127.0.0.1", "--port", port}
			// A script that names it always gets the error.
			runCLI(t, append(command, "--block", "Drive", "--block", "Pump")...).exits(t, 3, "its last member is not LayoutMarker")
			// Without --block, and with only the other one, it is never missing in silence.
			r := runCLI(t, command...)
			if test.exit != 0 {
				r.exits(t, test.exit, "its last member is not LayoutMarker")
				command = append(command, "--block", "Drive")
				r = runCLI(t, command...)
			}
			r.ok(t).has(t, "\n1 of 1 compared data block(s) equal, ", "\nNot compared, 2 other data block(s) of the project: Recipe, Pump\n")
			out := runCLI(t, append(command, "--format", "json")...).ok(t).jsonOut(t)
			if got := field(t, out, "result", "not_compared").([]any); !slices.Equal(got, []any{"Recipe", "Pump"}) {
				t.Errorf("not_compared: %v", got)
			}
		})
	}

	// A name in other letters is the same data block, and it has the name of the project.
	r := runCLI(t, "compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "127.0.0.1", "--port", port, "--block", "drive", "--block", "Drive", "--block", "DRIVE").ok(t)
	r.has(t, "Drive (DB20): equal\n1 of 1 compared data block(s) equal", "Not compared, 1 other data block(s) of the project: Recipe\n")
}

// The first line and the target in JSON are the way that was used, also when only the
// environment or the detection knows it.
func TestCompareMarkerSaysWhichController(t *testing.T) {
	p := newFakePLC(t)
	p.admit = func(_, slot int) admission { // the first that is tried is not the one
		if slot == 2 {
			return admitOK
		}
		return admitNoCOTP
	}
	px := socks5test.Start(t)
	px.Forward = func(string) string { return net.JoinHostPort("127.0.0.1", p.port) }
	port, _ := net.LookupPort("tcp", p.port)
	for _, test := range []struct {
		args   []string
		want   string
		target map[string]any
	}{
		{[]string{"--rack", "0", "--slot", "2"}, "rack 0, slot 2", map[string]any{"rack": 0., "slot": 2., "proxy": nil}},
		{[]string{"--auto-rack-slot"}, "rack 0, slot 2 (detected)", map[string]any{"rack": 0., "slot": 2., "proxy": nil}},
		{[]string{"--rack", "0", "--slot", "2", "--proxy", px.URL()}, "rack 0, slot 2, through " + px.URL(), map[string]any{"rack": 0., "slot": 2., "proxy": px.URL()}},
		// As from the environment: they win over the rack and the slot, and over the detection.
		{[]string{"--rack", "0", "--slot", "1", "--auto-rack-slot", "--local-tsap", "256", "--remote-tsap", "0x102"}, "local TSAP 0x0100, remote TSAP 0x0102", map[string]any{"local_tsap": "0x0100", "remote_tsap": "0x0102", "proxy": nil}},
	} {
		command := []string{"compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "127.0.0.1", "--port", p.port}
		r := runCLI(t, append(command, test.args...)...)
		if want := "Controller: 127.0.0.1, port " + p.port + ", " + test.want + "\n"; !strings.HasPrefix(r.stdout, want) {
			t.Errorf("no %q in %q, %v", want, r.stdout, r.err)
			continue
		}
		test.target["ip"], test.target["port"] = "127.0.0.1", float64(port)
		if got := field(t, runCLI(t, append(append(command, test.args...), "--format", "json")...).jsonOut(t), "target"); !reflect.DeepEqual(got, any(test.target)) {
			t.Errorf("target %v, want %v", got, test.target)
		}
	}
}

// What is used is not what was given: a rack and a slot that were detected, and the port for 0.
func TestCompareMarkerUsedIsNotGiven(t *testing.T) {
	p := newFakePLC(t)
	p.admit = func(rack, slot int) admission {
		if rack == 2 && slot == 3 {
			return admitOK
		}
		return admitNoCOTP
	}
	px := socks5test.Start(t)
	px.Forward = func(string) string { return net.JoinHostPort("127.0.0.1", p.port) }
	r := runCLI(t, "compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "192.0.2.1", "--proxy", px.URL(), "--port", "0", "--auto-rack-slot", "--brute-rack-slot", "--rack", "1", "--slot", "5")
	if want := "Controller: 192.0.2.1, port 102, rack 2, slot 3 (detected), through " + px.URL() + "\n"; !strings.HasPrefix(r.stdout, want) {
		t.Errorf("no %q in %q, %v", want, r.stdout, r.err)
	}
}

// Every marker is read before the first question for a length, so a controller that ends the
// connection at that question hides no old marker.
func TestCompareMarkerBeforeLengths(t *testing.T) {
	export, manifest := twoMarked(t, func(member, offsets string) (string, string) { return member, offsets })
	plc := newFakePLC(t)
	plc.szl = func(uint16, uint16) fakeReply { return fakeReply{hangUp: true} }
	plc.read = func(byte, int, int, int) fakeReply {
		return fakeReply{data: marked(30, [5]uint32{0x53374D02, 1, 2, 3, 4})[10:]}
	}
	r := runCLI(t, plc.args("compare", "marker", export, "--manifest", manifest)...)
	r.exits(t, 1, "0 of 2 compared data block(s) equal, 2 mismatch; not everything could be read")
	r.has(t, "Drive (DB20): mismatch", "Pump (DB22): mismatch")

	// Without a mismatch the code is that of the first question that failed, which is for a marker.
	p, m, err := loadProject([]string{export}, manifest)
	if err != nil {
		t.Fatal(err)
	}
	words, err := gen.Marker(p, m, "Drive")
	if err != nil {
		t.Fatal(err)
	}
	plc.read = func(_ byte, db, _, _ int) fakeReply {
		if db == 20 {
			return fakeReply{data: marked(30, words)[10:]}
		}
		return fakeReply{ret: wire.RetCodeAccessFault}
	}
	r = runCLI(t, plc.args("compare", "marker", export, "--manifest", manifest)...)
	r.exits(t, 6, "0 of 2 compared data block(s) equal, 2 insufficient evidence; not everything could be read")
	r.has(t, "Drive (DB20): insufficient evidence. The marker is equal, and the length is not known.")
}

// A result that cannot be written is 10, whatever it is.
func TestCompareMarkerStdoutFails(t *testing.T) {
	good := variant(t, `<Member Name="Hours"`, `<Member  Name="Hours"`) // the same project
	for _, words := range [][5]uint32{good, {}} {
		port := driveHas{data: marked(30, words), lengthOf: 30}.controller(t)
		for _, format := range []string{"text", "json"} {
			resetCommands(t.Context())
			closed, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
			if err != nil {
				t.Fatal(err)
			}
			_ = closed.Close()
			old := os.Stdout
			os.Stdout = closed
			rootCmd.SetArgs([]string{"compare", "marker", driveExport, "--manifest", driveManifest, "--ip", "127.0.0.1", "--port", port, "--format", format})
			err = rootCmd.ExecuteContext(t.Context())
			os.Stdout = old
			if exitCode(err) != 10 {
				t.Errorf("%s: exit %d, %v", format, exitCode(err), err)
			}
		}
	}
	resetCommands(t.Context())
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
		{[]string{dir}, 3, "no data block of the project has a member LayoutMarker"},
	} {
		runCLI(t, append(append([]string{"compare", "marker"}, closed...), test.args...)...).exits(t, test.exit, test.want)
	}
}
