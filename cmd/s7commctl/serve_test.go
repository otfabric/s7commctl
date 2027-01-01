// SPDX-License-Identifier: MIT

package s7commctl

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/project"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/twin"
	"github.com/otfabric/go-s7comm/wire"

	"github.com/otfabric/s7commctl/internal/app/output"
)

const tankBlock = `DATA_BLOCK "Tank"
{ S7_Optimized_Access := 'FALSE' }
VAR
  Level : Real := 20.0;
  Batches : Int := 5;
END_VAR
END_DATA_BLOCK
`

// tank returns what serve needs for a data block 1 and the input I0.1. source is that of the
// data block.
func tank(t *testing.T, source string) serveConfig {
	t.Helper()
	dir := projectDir(t, map[string]string{"Tank.db": source, "IO.xml": strings.Replace(tagTable, "<ObjectList>", `<ObjectList>
      <SW.Tags.PlcTag ID="9" CompositionName="Tags">
        <AttributeList><DataTypeName>"Axis"</DataTypeName><LogicalAddress>%I0.0</LogicalAddress><Name>Whole</Name></AttributeList>
      </SW.Tags.PlcTag>`, 1)})
	return serveConfig{project: []string{dir}, Manifest: manifestFile(t, `"Tank": {"number": 1}`), Listen: "127.0.0.1:0"}
}

// a serving is a serve that runs in the test.
type serving struct {
	address string
	first   map[string]any
	stop    func() (events string, err error) // once
	stderr  *bytes.Buffer                     // after stop
}

func startServe(t *testing.T, c serveConfig) *serving {
	t.Helper()
	ctx, cancel := context.WithCancelCause(t.Context())
	r, w := io.Pipe()
	s, done := &serving{stderr: &bytes.Buffer{}}, make(chan error, 1)
	go func() {
		err := serve(ctx, c, true, w, s.stderr)
		_ = w.Close()
		done <- err
	}()
	lines := bufio.NewReader(r)
	line, err := lines.ReadString('\n')
	if err != nil {
		t.Fatalf("no first line: %v, %v", err, <-done)
	}
	if err := json.Unmarshal([]byte(line), &s.first); err != nil {
		t.Fatalf("%v in %s", err, line)
	}
	s.address = field(t, s.first, "address").(string)
	rest := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(lines)
		rest <- string(b)
	}()
	stopped := false
	s.stop = func() (string, error) {
		stopped = true
		cancel(errors.New("terminated signal received")) // as signal.NotifyContext does
		return <-rest, <-done
	}
	t.Cleanup(func() {
		if !stopped {
			_, _ = s.stop()
		}
	})
	return s
}

func (s *serving) connect(t *testing.T) (*client.Client, error) {
	t.Helper()
	at := netip.MustParseAddrPort(s.address)
	c := client.New(at.Addr().String(), client.WithPort(int(at.Port())), client.WithRackSlot(0, 1), client.WithTimeout(10*time.Second))
	t.Cleanup(func() { _ = c.Close() })
	return c, c.Connect(t.Context())
}

func bytesOf(t *testing.T, c *client.Client, db, start, size int) []byte {
	t.Helper()
	r, err := c.ReadArea(t.Context(), model.Address{Area: model.AreaDB, DBNumber: db, Start: start, Size: size})
	if err != nil {
		t.Fatal(err)
	}
	return r.Data
}

func TestServe(t *testing.T) {
	s := startServe(t, tank(t, tankBlock))
	wantField(t, s.first, "Listening", "event")
	wantField(t, s.first, true, "simulated")
	wantField(t, s.first, 1.0, "data_blocks")
	if areas := field(t, s.first, "areas").([]any); len(areas) != 1 || areas[0] != "I" {
		t.Errorf("areas %v", areas)
	}
	// Nothing says how long a tag of a PLC data type is.
	if limited := field(t, s.first, "limited").([]any); len(limited) != 1 || field(t, limited[0].(map[string]any), "name") != "Whole" {
		t.Errorf("limited %v", limited)
	}
	c, err := s.connect(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := bytesOf(t, c, 1, 0, 6); !bytes.Equal(got, []byte{0x41, 0xA0, 0, 0, 0, 5}) {
		t.Errorf("start values % X", got)
	}
	// Without a scenario a value is what a client wrote.
	if err := c.WriteArea(t.Context(), model.Address{Area: model.AreaDB, DBNumber: 1, Start: 4, Size: 2}, []byte{0, 7}); err != nil {
		t.Error(err)
	}
	if got := bytesOf(t, c, 1, 4, 2); !bytes.Equal(got, []byte{0, 7}) {
		t.Errorf("written % X", got)
	}
	bytesOf(t, c, 9, 0, 2)
	info, err := c.Identify(t.Context())
	if err != nil || info.ModuleName != twin.Name {
		t.Errorf("identity %+v, %v", info, err)
	}
	if _, err := c.GetCPUState(t.Context()); err == nil {
		t.Error("no S7-1500 is recorded telling its state")
	}
	events, err := s.stop()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"event":"ConnectionOpened","connection":1,"remote":"127.0.0.1:`,
		`"function":"Read Var","address":"DB9.DBB0"`, `"reason":"0x0A object not available"`, `"event":"RequestRefused"`, `"reason":"no-data"`} {
		if !strings.Contains(events, want) {
			t.Errorf("no %s in\n%s", want, events)
		}
	}
	if want := "the files do not say whether the values of 1 data block(s) are retentive"; !strings.Contains(s.stderr.String(), want) {
		t.Errorf("no %q in\n%s", want, s.stderr)
	}
}

func TestServeScenario(t *testing.T) {
	c := tank(t, tankBlock)
	c.Scenario = filepath.Join(projectDir(t, map[string]string{"s.json": `{"version":1,"cycle":"5ms",
		"values":{"Tank.Batches":9},
		"signals":[{"symbol":"Tank.Level","form":"ramp","from":20,"to":40,"over":"1ms"}],
		"faults":[{"name":"busy","kind":"refuse","code":"0x03","symbols":["Tank.Batches"],"operations":["write"]}]}`}), "s.json")
	s := startServe(t, c)
	plc, err := s.connect(t)
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); !bytes.Equal(bytesOf(t, plc, 1, 0, 6), []byte{0x42, 0x20, 0, 0, 0, 9}); {
		if time.Now().After(end) {
			t.Fatalf("% X", bytesOf(t, plc, 1, 0, 6))
		}
	}
	if err := plc.WriteArea(t.Context(), model.Address{Area: model.AreaDB, DBNumber: 1, Start: 4, Size: 2}, []byte{0, 7}); err == nil {
		t.Error("the fault did not refuse the write")
	}
	events, err := s.stop()
	if err != nil || !strings.Contains(events, `"event":"FaultHappened","connection":1,`) || !strings.Contains(events, `"fault":"busy"`) || strings.Contains(events, "ItemRefused") {
		t.Errorf("%v\n%s", err, events)
	}
}

// A fault for an area that the project does not have happens to a client that asks for it, in
// place of the answer that there is no such area, and counts.
func TestServeFaultOfMissingArea(t *testing.T) {
	c := tank(t, tankBlock)
	c.Scenario = filepath.Join(projectDir(t, map[string]string{"s.json": `{"version":1,
		"faults":[{"name":"no markers","kind":"refuse","code":"0x03","areas":["M"],"times":1}]}`}), "s.json")
	s := startServe(t, c)
	if areas := field(t, s.first, "areas").([]any); len(areas) != 1 || areas[0] != "I" {
		t.Fatalf("areas %v", areas)
	}
	plc, err := s.connect(t)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []byte{0x03, 0x0A} {
		r, err := plc.ReadArea(t.Context(), model.Address{Area: model.AreaMerkers, Start: 0, Size: 1})
		if err != nil || r.ReturnCode != want {
			t.Errorf("read %d: %v, %+v, want 0x%02X", i+1, err, r, want)
		}
	}
	events, err := s.stop()
	if err != nil || strings.Count(events, `"event":"FaultHappened"`) != 1 || strings.Count(events, `"event":"ItemRefused"`) != 1 {
		t.Errorf("%v\n%s", err, events)
	}
}

// Who is not named does not get in, and the address of a client is not the only thing that
// is looked at: a wildcard address needs somebody to be named.
func TestServeClients(t *testing.T) {
	c := tank(t, tankBlock)
	c.clients = []string{"192.0.2.1"}
	s := startServe(t, c)
	if _, err := s.connect(t); err == nil {
		t.Error("another client got in")
	}
	if events, err := s.stop(); err != nil || !strings.Contains(events, `"event":"ConnectionRefused"`) || !strings.Contains(events, "is not one of --allow-client") {
		t.Errorf("%v\n%s", err, events)
	}

	// With 0.0.0.0 there is no IPv6 address, and with no host there are both.
	c.clients, c.Listen = []string{"127.0.0.1", "::1"}, "0.0.0.0:0"
	s = startServe(t, c)
	if !strings.HasPrefix(s.address, "0.0.0.0:") || dials(s, "::1") || !dials(s, "127.0.0.1") {
		t.Errorf("%s: IPv6 %v, IPv4 %v", s.address, dials(s, "::1"), dials(s, "127.0.0.1"))
	}
	c.Listen = "[::]:0"
	s = startServe(t, c)
	if !dials(s, "::1") || !dials(s, "127.0.0.1") {
		t.Errorf("%s: IPv6 %v, IPv4 %v", s.address, dials(s, "::1"), dials(s, "127.0.0.1"))
	}

	c.clients, c.Listen = []string{"::ffff:127.0.0.1"}, ":0" // what the system calls it with a listener for both kinds
	s = startServe(t, c)
	_, port, _ := net.SplitHostPort(s.address)
	s.address = "127.0.0.1:" + port
	if _, err := s.connect(t); err != nil {
		t.Error(err)
	}
	if _, err := s.stop(); err != nil || !strings.Contains(s.stderr.String(), "is not a loopback address: other machines can reach this simulator") {
		t.Errorf("%v\n%s", err, s.stderr)
	}

	c.clients, c.AnyClient = nil, true
	s = startServe(t, c)
	_, port, _ = net.SplitHostPort(s.address)
	s.address = "127.0.0.1:" + port
	if _, err := s.connect(t); err != nil {
		t.Error(err)
	}
}

// dials reports whether something accepts connections at the port of s and this address.
func dials(s *serving, host string) bool {
	_, port, _ := net.SplitHostPort(s.address)
	conn, err := net.Dial("tcp", net.JoinHostPort(host, port))
	if err == nil {
		_ = conn.Close()
	}
	return err == nil
}

func TestServeClientsIPv6(t *testing.T) {
	c := tank(t, tankBlock)
	c.Listen = "[::1]:0"
	for _, x := range []struct {
		clients []string
		in      bool
	}{{nil, true}, {[]string{"192.0.2.1", "0:0:0:0:0:0:0:1"}, true}, {[]string{"2001:db8::1", "127.0.0.1"}, false}} {
		c.clients = x.clients
		s := startServe(t, c)
		if _, err := s.connect(t); (err == nil) != x.in {
			t.Errorf("%v: %v", x.clients, err)
		}
		events, err := s.stop()
		const refusal = `"reason":"s7 server: connection not admitted: ::1 is not one of --allow-client"`
		if err != nil || strings.Contains(events, refusal) == x.in {
			t.Errorf("%v: %v\n%s", x.clients, err, events)
		}
	}
}

func TestClientAddress(t *testing.T) {
	all, err := net.Interfaces()
	if err != nil || len(all) == 0 {
		t.Fatal("no network interface", err)
	}
	local := "fe80::1%" + all[0].Name
	for s, want := range map[string]string{
		"192.0.2.1": "", "::ffff:192.0.2.1": "", "2001:db8::1": "", local: "", "169.254.1.1": "",
		"0.0.0.0": "no client has this address", "::": "no client has this address", "::ffff:0.0.0.0": "no client has this address",
		"2001:db8::1%" + all[0].Name: "only a link-local address", "fe80::1": "needs its zone", "fe80::1%none such": "no network interface of this machine",
		"192.0.2.0/24": "want an IP address", "": "want an IP address",
	} {
		if _, err := clientAddress(s); (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", s, err, want)
		}
	}
	admit, err := whoMayConnect([]string{local}, false)
	if err != nil {
		t.Fatal(err)
	}
	for zone, in := range map[string]bool{all[0].Name: true, "another": false} {
		if err := admit(t.Context(), server.Peer{Remote: &net.TCPAddr{IP: net.ParseIP("fe80::1"), Zone: zone, Port: 9}}); (err == nil) != in {
			t.Errorf("%s: %v", zone, err)
		}
	}
}

// What is not there is in the record and on stderr, with the same words, and the first line
// says that something is missing.
func TestServeWhatIsMissing(t *testing.T) {
	dir := projectDir(t, map[string]string{
		"Tank.db":  tankBlock,
		"Fast.db":  "DATA_BLOCK \"Fast\"\n{ S7_Optimized_Access := 'TRUE' }\nVAR\n  A : Int;\nEND_VAR\nEND_DATA_BLOCK\n",
		"Pump.xml": `<Document><Engineering version="V18" /><SW.Blocks.InstanceDB ID="0"><AttributeList><Name>Pump` + "\u009b" + `</Name></AttributeList></SW.Blocks.InstanceDB></Document>`,
		"Odd.xml":  `<Document><Engineering version="V18" /><SW.Blocks.OddDB ID="0"></SW.Blocks.OddDB></Document>`,
		"FC.xml":   `<Document><Engineering version="V18" /><SW.Blocks.FC ID="0"><AttributeList><Name>Sum</Name></AttributeList></SW.Blocks.FC></Document>`,
		"IO.xml":   strings.Replace(tagTable, "<ObjectList>", `<ObjectList><SW.Tags.Other ID="9"></SW.Tags.Other>`, 1),
	})
	c := serveConfig{project: []string{dir}, Manifest: manifestFile(t, `"Tank": {"number": 1}, "Fast": {"number": 2}`), Listen: "127.0.0.1:0"}
	s := startServe(t, c)
	wantField(t, s.first, 1.0, "data_blocks")
	wantField(t, s.first, 4.0, "project_data_blocks")
	if _, err := s.stop(); err != nil {
		t.Fatal(err)
	}
	for key, x := range map[string]struct {
		what  string
		parts map[string]string
	}{
		"omitted": {"not in the simulated controller: ", map[string]string{"Fast": "no offsets (optimized)", "Pump\u009b": "not read: SW.Blocks.InstanceDB", "": "not read: SW.Blocks.OddDB", "Sum": "not read: SW.Blocks.FC"}},
		"limited": {"only partly in the simulated controller: ", map[string]string{"IO": "not read: SW.Tags.Other, at IO.xml:"}},
	} {
		parts := field(t, s.first, key).([]any)
		if len(parts) != len(x.parts) {
			t.Errorf("%s: %v", key, parts)
		}
		for _, p := range parts {
			name, reason := field(t, p.(map[string]any), "name").(string), field(t, p.(map[string]any), "reason").(string)
			if why, ok := x.parts[name]; !ok || !strings.HasPrefix(reason, why) {
				t.Errorf("%s: %q: %q", key, name, reason)
			}
			line := x.what + name + ": " + reason
			if name == "" {
				line = x.what + reason
			}
			if !strings.Contains(s.stderr.String(), output.Printable(line)+"\n") {
				t.Errorf("no %q in\n%s", line, s.stderr)
			}
		}
	}
	if strings.Contains(s.stderr.String(), "\u009b") {
		t.Errorf("a control character in %q", s.stderr)
	}
}

func TestServeZeroUnknown(t *testing.T) {
	c := tank(t, strings.NewReplacer("20.0", "nonsense", ":= 5", ":= 99999").Replace(tankBlock))
	var stderr bytes.Buffer
	err := serve(t.Context(), c, false, io.Discard, &stderr)
	if exitCode(err) != 3 || strings.Count(stderr.String(), "\n") != 2 || !strings.Contains(err.Error(), "2 start value(s) not understood: --zero-unknown") ||
		!strings.Contains(stderr.String(), `start value not understood: Tank.Level := "nonsense": `) || !strings.Contains(stderr.String(), "Tank.Batches") {
		t.Errorf("%v\n%s", err, &stderr)
	}

	// A name of the project does nothing to the terminal.
	odd := c
	odd.project = []string{projectDir(t, map[string]string{"Odd.db": strings.NewReplacer("Tank", "Ta\u009bnk", "20.0", "nonsense").Replace(tankBlock)})}
	odd.Manifest = manifestFile(t, `"Ta\u009bnk": {"number": 1}`)
	stderr.Reset()
	if err := serve(t.Context(), odd, false, io.Discard, &stderr); exitCode(err) != 3 || stderr.String() == "" || strings.Contains(stderr.String(), "\u009b") {
		t.Errorf("%v\n%q", err, &stderr)
	}

	c.ZeroUnknown = true
	s := startServe(t, c)
	plc, err := s.connect(t)
	if err != nil {
		t.Fatal(err)
	}
	if got := bytesOf(t, plc, 1, 0, 6); !bytes.Equal(got, make([]byte, 6)) {
		t.Errorf("% X", got)
	}
	if zeroed := field(t, s.first, "zeroed").([]any); len(zeroed) != 2 || field(t, zeroed[0].(map[string]any), "name") != "Tank.Level" {
		t.Errorf("zeroed %v", zeroed)
	}
	if _, err := s.stop(); err != nil || !strings.Contains(s.stderr.String(), "start value not understood, so it is zero: Tank.Level: ") {
		t.Errorf("%v\n%s", err, s.stderr)
	}
}

func TestServeErrors(t *testing.T) {
	dir := projectDir(t, map[string]string{"Tank.db": tankBlock})
	manifest := manifestFile(t, `"Tank": {"number": 1}`)
	files := projectDir(t, map[string]string{"bad.json": "{}", "other.json": `{"version":1,"values":{"Tank.None":1}}`, "empty.json": `{"version":1}`,
		"stop.json": `{"version":1,"faults":[{"name":"halt","kind":"stop","from":"1s"}]}`})
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	from := []string{"--project", dir, "--manifest", manifest}
	for name, c := range map[string]struct {
		code int
		want string
		args []string
	}{
		"no project":        {2, "--project is required", nil},
		"an argument":       {2, "unknown command", []string{dir}},
		"a format":          {2, "text or jsonl", append(from, "--format", "table")},
		"no such project":   {3, noSuchFile(t), []string{"--project", dir + "x"}},
		"no such scenario":  {3, "--scenario: ", append(from, "--scenario", files+"x")},
		"no file":           {3, "is not a regular file", append(from, "--scenario", files)},
		"no scenario":       {3, "bad.json: twin: scenario", append(from, "--scenario", filepath.Join(files, "bad.json"))},
		"another scenario":  {3, "Tank.None", append(from, "--scenario", filepath.Join(files, "other.json"))},
		"another manifest":  {3, "Other", []string{"--project", dir, "--manifest", manifestFile(t, `"Other": {"number": 1}`)}},
		"nothing to read":   {3, "the project has nothing that a client could read", []string{"--project", dir}},
		"no address":        {2, "--listen", append(from, "--listen", "x")},
		"every address":     {2, "0.0.0.0:0 is not a loopback address", append(from, "--listen", "0.0.0.0:0")},
		"no host":           {2, "--insecure-allow-any-client", append(from, "--listen", ":0")},
		"no client address": {2, "want an IP address", append(from, "--allow-client", "192.0.2.0/24")},
		"some and all":      {2, "exclude each other", append(from, "--allow-client", "192.0.2.1", "--insecure-allow-any-client")},
		"before it listens": {3, "Tank.None", append(from, "--listen", taken.Addr().String(), "--scenario", filepath.Join(files, "other.json"))},
		"no CPU state":      {3, `"halt": twin: options: the twin does not tell its CPU state, since no recording shows that an S7-1500 does, so a scenario for it can have no fault of the kind stop`, append(from, "--scenario", filepath.Join(files, "stop.json"))},
		"no client has it":  {2, "no client has this address", append(from, "--allow-client", "::")},
		"an empty project":  {2, "--project is required, and not empty", append(from, "--project", "")},
		"an empty manifest": {2, "--manifest is empty", []string{"--project", dir, "--manifest", ""}},
		"an empty scenario": {2, "--scenario is empty", append(from, "--scenario", "")},
		"a timeout":         {2, "--timeout is how long --check waits", append(from, "--timeout", "100")},
		"an empty address":  {2, "--listen is empty", append(from, "--listen", "", "--insecure-allow-any-client")},
		"a taken port":      {4, "listen failed", append(from, "--listen", taken.Addr().String(), "--scenario", filepath.Join(files, "empty.json"))},

		"check, no address":     {2, "--listen", []string{"--check", "--listen", "x"}},
		"check, a project":      {2, "--check does nothing with --project", []string{"--check", "--project", dir}},
		"check, zeros":          {2, "--check does nothing with --zero-unknown", []string{"--check", "--zero-unknown"}},
		"check, no port":        {2, "needs the port", []string{"--check", "--listen", "127.0.0.1:0"}},
		"check, port 00":        {2, "needs the port", []string{"--check", "--listen", "127.0.0.1:00"}},
		"check, no such port":   {2, "invalid port", []string{"--check", "--listen", "127.0.0.1:65536"}},
		"check, empty address":  {2, "--listen is empty", []string{"--check", "--listen", ""}},
		"check, no time":        {2, "needs a --timeout above 0", []string{"--check", "--timeout", "0"}},
		"check, nobody":         {4, "nothing accepts connections at 127.0.0.1:1 within 100ms", []string{"--check", "--listen", "0.0.0.0:1", "--timeout", "100"}},
		"check, nobody, IPv6":   {4, "[::1]:1", []string{"--check", "--listen", "[::]:1", "--timeout", "1"}},
		"check, without a host": {4, "127.0.0.1:1", []string{"--check", "--listen", ":1", "--timeout", "1"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := runCLI(t, append([]string{"serve"}, c.args...)...)
			if r.exits(t, c.code, c.want); r.stdout != "" {
				t.Errorf("stdout %q", r.stdout)
			}
		})
	}
	if os.Getuid() > 0 { // root reads every file, and Windows has no such rights
		if err := os.Chmod(filepath.Join(files, "empty.json"), 0); err != nil {
			t.Fatal(err)
		}
		runCLI(t, append([]string{"serve", "--scenario", filepath.Join(files, "empty.json")}, from...)...).exits(t, 9, "--scenario")
	}
}

func TestServeCheck(t *testing.T) {
	s := startServe(t, tank(t, tankBlock))
	r := runCLI(t, "serve", "--check", "--listen", s.address).ok(t)
	if r.stdout != s.address+" accepts connections\n" {
		t.Errorf("%q", r.stdout)
	}
	r = runCLI(t, "serve", "--check", "--listen", s.address, "--format", "jsonl").ok(t)
	if wantField(t, r.jsonOut(t), s.address, "result", "address"); strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("more than one line: %q", r.stdout)
	}

	// Ctrl-C ends the wait, and is no answer about the simulator.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runCLIContext(t, ctx, "serve", "--check", "--listen", "127.0.0.1:1").exits(t, 130, "canceled")
}

// A signal is the normal end. One that comes before it listens leaves it at that.
func TestServeInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := tank(t, tankBlock)
	args := []string{"serve", "--project", c.project[0], "--manifest", c.Manifest, "--listen", "127.0.0.1:0"}
	if r := runCLIContext(t, ctx, args...).ok(t); r.stdout != "" {
		t.Errorf("%q", r.stdout)
	}
	// What is wrong is said all the same.
	runCLIContext(t, ctx, append(args, "--allow-client", "x")...).exits(t, 2, "want an IP address")
}

// A stderr that takes nothing holds up neither the start nor the end. The clock of the
// scenario is near zero when a client can connect.
func TestServeBlockedStderr(t *testing.T) {
	free := make(chan struct{})
	defer close(free)
	blocked := writerFunc(func(b []byte) (int, error) { <-free; return len(b), nil })
	// There are two texts for stderr: what is missing, and that the address is no loopback one.
	c := tank(t, tankBlock)
	c.Listen, c.clients = "0.0.0.0:0", []string{"127.0.0.1"}
	c.Scenario = filepath.Join(projectDir(t, map[string]string{"s.json": `{"version":1,"cycle":"5ms",
		"signals":[{"symbol":"Tank.Level","form":"ramp","from":0,"to":600,"over":"600s"}],
		"faults":[{"name":"later","kind":"refuse","code":"0x03","areas":["DB"],"from":"300s","until":"301s"}]}`}), "s.json")
	ctx, cancel := context.WithCancel(t.Context())
	r, w := io.Pipe()
	done := make(chan error, 1)
	began := time.Now()
	go func() {
		err := serve(ctx, c, true, w, blocked)
		_ = w.Close()
		done <- err
	}()
	lines := bufio.NewReader(r)
	late := time.AfterFunc(30*time.Second, func() { _ = r.CloseWithError(errors.New("it does not listen")) })
	first, err := lines.ReadString('\n')
	if late.Stop(); err != nil {
		t.Fatal(err)
	}
	var has servedRecord
	if err := json.Unmarshal([]byte(first), &has); err != nil {
		t.Fatal(err)
	}
	rest := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(lines)
		rest <- string(b)
	}()
	plc, err := (&serving{address: strings.Replace(has.Address, "0.0.0.0", "127.0.0.1", 1)}).connect(t)
	if err != nil {
		t.Fatal(err)
	}
	level := math.Float32frombits(binary.BigEndian.Uint32(bytesOf(t, plc, 1, 0, 4)))
	if most := time.Since(began).Seconds(); float64(level) > most {
		t.Errorf("level %g after %g s", level, most)
	}
	stop := time.Now()
	cancel()
	events := <-rest
	if err := <-done; err != nil || time.Since(stop) > 9*time.Second || strings.Contains(events, "Fault") {
		t.Errorf("%v after %v\n%s", err, time.Since(stop), events)
	}

	// A start that is refused waits longer for its list to be read than the end of one that
	// served. A signal ends that, and so does time: nobody has to come.
	c.project = []string{projectDir(t, map[string]string{"Tank.db": strings.Replace(tankBlock, "20.0", "nonsense", 1)})}
	c.Scenario = ""
	ctx, cancel = context.WithCancel(t.Context())
	alone := make(chan error, 1)
	go func() { alone <- serve(t.Context(), c, true, io.Discard, blocked) }()
	go func() { done <- serve(ctx, c, true, io.Discard, blocked) }()
	select {
	case err := <-done:
		t.Fatalf("it did not wait: %v", err)
	case <-time.After(serveNotesEnd + 500*time.Millisecond):
	}
	cancel()
	if err := <-done; exitCode(err) != 3 {
		t.Error(err)
	}
	select {
	case err := <-alone:
		if exitCode(err) != 3 {
			t.Error(err)
		}
	case <-time.After(30 * time.Second):
		t.Error("a start that failed waits for a stderr that takes nothing")
	}
}

// Every error of serve has a message that holds up nothing.
func TestServeErrorsAreLate(t *testing.T) {
	for _, args := range [][]string{{"--format", "x"}, {"--project", "x", "--listen", "x"}, {"--check", "--listen", "x"}, {"--timeout=bad"}, {"--nothing"}, {"x"}} {
		err := runCLI(t, append([]string{"serve"}, args...)...).err
		if _, ok := errors.AsType[*lateError](err); !ok || exitCode(err) != 2 {
			t.Errorf("%v: %T, %v", args, err, err)
		}
	}
}

// A signal ends the start at once, whatever that waits for, and nothing listens afterwards.
func TestServeInterruptedStart(t *testing.T) {
	lookup, load, newOne := net.DefaultResolver, loadServed, newTwin
	restore := func() { net.DefaultResolver, loadServed, newTwin = lookup, load, newOne }
	t.Cleanup(restore)
	for _, slow := range []string{"name", "project", "twin"} {
		t.Run(slow, func(t *testing.T) {
			restore()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			free, made := make(chan struct{}), make(chan *twin.Twin, 1)
			leave := sync.OnceFunc(func() { close(free) })
			defer leave()
			wait := func() { cancel(); <-free }
			c := tank(t, tankBlock)
			switch slow {
			case "name":
				c.Listen = "plc.invalid:0"
				net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
					wait()
					return nil, io.EOF
				}}
			case "project":
				loadServed = func(c serveConfig) (*servedProject, error) { wait(); return load(c) }
			case "twin":
				newTwin = func(p *project.Project, m *project.Manifest, o twin.Options) (*twin.Twin, error) {
					wait()
					t, err := newOne(p, m, o)
					made <- t
					return t, err
				}
			}
			done := make(chan error, 1)
			var stdout bytes.Buffer
			go func() { done <- serve(ctx, c, false, &stdout, io.Discard) }()
			select {
			case err := <-done:
				if err != nil || stdout.Len() > 0 {
					t.Errorf("%v, %q", err, &stdout)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("it waits after the signal")
			}
			if slow != "twin" {
				return
			}
			leave() // one that is ready too late is closed
			late := <-made
			for end := time.Now().Add(30 * time.Second); late.SetFault(twin.Fault{Name: "x", Kind: twin.FaultRefuse, Code: 3}) == nil; time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("the twin is not closed")
				}
			}
		})
	}
}

// A signal ends --check also when stdout takes nothing.
func TestServeCheckBlockedStdout(t *testing.T) {
	s := startServe(t, tank(t, tankBlock))
	free := make(chan struct{})
	defer close(free)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- checkServe(ctx, serveConfig{Listen: s.address, Timeout: 20_000}, false, writerFunc(func([]byte) (int, error) { cancel(); <-free; return 0, io.EOF }))
	}()
	select {
	case err := <-done:
		if exitCode(err) != 130 {
			t.Error(err)
		}
	case <-time.After(30 * time.Second):
		t.Error("it waits after the signal")
	}
}

// starter is a simulated controller whose clock starts when somebody can connect.
type starter func() error

func (s starter) Start() error { return s() }

// The clock of a scenario starts when the port is open, and the first line is not before it.
// Nothing here depends on how long something takes.
func TestServeTimeZero(t *testing.T) {
	address, err := net.ResolveTCPAddr("tcp", net.JoinHostPort("127.0.0.1", closedPort(t)))
	if err != nil {
		t.Fatal(err)
	}
	var zero time.Time
	ln, began, err := openAndStart(starter(func() error {
		c, err := net.Dial("tcp", address.String())
		if err != nil {
			return fmt.Errorf("the clock starts before the port is open: %w", err)
		}
		zero = time.Now()
		return c.Close()
	}), address)
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()
	if at, err := time.Parse(time.RFC3339Nano, began); err != nil || at.Before(zero.Round(0)) {
		t.Errorf("%v: the line has %v, and the time zero is %v", err, at, zero)
	}

	_, _, err = openAndStart(starter(func() error { return twin.ErrClosed }), address)
	if exitCode(err) != 10 || !errors.Is(err, twin.ErrClosed) {
		t.Error(err)
	}
	if ln, err = net.ListenTCP("tcp", address); err != nil {
		t.Fatalf("the port is still open after a start that failed: %v", err)
	}
	_ = ln.Close()
}

// The start of the clock is the first thing that the output has of the scenario, and comes
// after the first line.
func TestServeClockStarted(t *testing.T) {
	c := tank(t, tankBlock)
	c.Scenario = filepath.Join(projectDir(t, map[string]string{"s.json": `{"version":1,"faults":[
		{"name":"from the start","kind":"refuse","code":"0x03","areas":["DB"],"from":"0s","until":"1h"}]}`}), "s.json")
	s := startServe(t, c)
	wantField(t, s.first, "Listening", "event")
	plc, err := s.connect(t)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := plc.ReadArea(t.Context(), model.Address{Area: model.AreaDB, DBNumber: 1, Size: 1}); err != nil || r.ReturnCode != 0x03 {
		t.Errorf("a client that came after the first line: %+v, %v", r, err)
	}
	events, err := s.stop()
	if err != nil {
		t.Fatal(err)
	}
	var of []string
	for line := range strings.Lines(events) {
		var e serveRecord
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		if e.Elapsed != "" {
			of = append(of, e.Event+" "+e.Fault)
			if len(of) == 1 && e.Reason == "" {
				t.Errorf("%s", line)
			}
		}
	}
	if want := []string{"ClockStarted ", "FaultBegan from the start", "FaultHappened from the start"}; !slices.Equal(of, want) {
		t.Errorf("%q, want %q", of, want)
	}
}

func TestPrintError(t *testing.T) {
	var b bytes.Buffer
	if printError(t.Context(), &b, io.EOF); b.String() != "Error: EOF\n" {
		t.Errorf("%q", &b)
	}
	b.Reset()
	if printError(t.Context(), &b, &lateError{errors.Join(errors.New("a\x1bb"), errors.New("c"))}); b.String() != "Error: a\\x1bb\nc\n" {
		t.Errorf("%q", &b)
	}
	free := make(chan struct{})
	defer close(free)
	blocked := writerFunc(func(b []byte) (int, error) { <-free; return len(b), nil })
	printError(t.Context(), blocked, &lateError{io.EOF}) // comes back
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	printError(ctx, blocked, io.EOF)
}

type brokenListener struct{ net.Listener }

func (brokenListener) Accept() (net.Conn, error) { return nil, errors.New("broken") }

func TestServeOnBrokenListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := server.New(server.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := serveOn(t.Context(), s, brokenListener{ln}); exitCode(err) != 4 || !strings.Contains(err.Error(), "broken") {
		t.Error(err)
	}
}

type hangingTwin struct{ s *server.Server }

func (hangingTwin) Close(context.Context) error { return twin.ErrStillRunning }
func (hangingTwin) EventsDropped() uint64       { return 3 }
func (h hangingTwin) Server() *server.Server    { return h.s }

// The end of a twin that hangs is an error, and the output ends all the same. It says how many
// events are missing: here 3 of the twin, and the one of a connection that the server ended
// while a hook still ran.
func TestFinish(t *testing.T) {
	inHook, leaveHook := make(chan struct{}), make(chan struct{})
	s, err := server.New(server.Config{CloseTimeout: time.Millisecond, OnConnection: func(server.ConnectionEvent) {},
		OnRequest: func(e server.RequestEvent) {
			if e.Outcome == server.OutcomeItemRefused {
				close(inHook)
				<-leaveHook
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() { served <- serveOn(ctx, s, ln) }()
	c, err := (&serving{address: ln.Addr().String()}).connect(t)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = c.ReadArea(context.Background(), model.Address{Area: model.AreaDB, DBNumber: 9, Size: 1})
	}()
	<-inHook
	cancel()
	if err := errors.Join(<-served, s.Close()); err != nil {
		t.Error(err)
	}
	close(leaveHook)
	for end := time.Now().Add(20 * time.Second); s.ObservationsAfterClose() == 0 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}

	l := newServeLog(false)
	l.start(io.Discard, &servedRecord{})
	var stderr bytes.Buffer
	notes := newServeNotes(&stderr)
	err = finish(hangingTwin{s}, l, notes)
	notes.end(nil)
	if exitCode(err) != 10 || !errors.Is(err, twin.ErrStillRunning) || stderr.String() != "warning: lines are missing in the output: 3 dropped by the simulated controller; 1 too late, while it ended\n" {
		t.Errorf("%v, %q", err, &stderr)
	}
}

// The bounds of the end are less than the 10 s after which a container is killed.
func TestServeBounds(t *testing.T) {
	c := serverConfig(nil, newServeLog(false))
	if all := serveTwinEnd + c.CloseTimeout + serveOutputEnd + serveNotesEnd + serveErrorEnd; c.CloseTimeout != serveServerEnd || all > 9*time.Second {
		t.Errorf("%v, %v", c.CloseTimeout, all)
	}
}

// running waits for at most d for the end of every goroutine of a twin, and returns what is
// left of them.
func running(d time.Duration) string {
	for end := time.Now().Add(d); ; time.Sleep(time.Millisecond) {
		b := make([]byte, 1<<20)
		stacks := string(b[:runtime.Stack(b, true)])
		if !strings.Contains(stacks, "go-s7comm/twin.") || time.Now().After(end) {
			_, left, _ := strings.Cut(stacks, "go-s7comm/twin.")
			return left
		}
	}
}

// With active clients, a scenario that runs, and after an address that is taken: nothing of
// the twin is left, and each connection has an end.
func TestServeLeavesNothing(t *testing.T) {
	c := tank(t, tankBlock)
	c.Scenario = filepath.Join(projectDir(t, map[string]string{"s.json": `{"version":1,"cycle":"1ms","signals":[{"symbol":"Tank.Level","form":"noise","min":1,"max":2,"every":"1ms","seed":1}]}`}), "s.json")
	s := startServe(t, c)
	if running(0) == "" { // it sees one that runs
		t.Fatal("no twin")
	}
	const clients = 8
	busy := make(chan struct{}, clients)
	for range clients {
		plc, err := s.connect(t)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			for i := 0; ; i++ {
				if err := plc.WriteArea(context.Background(), model.Address{Area: model.AreaDB, DBNumber: 1, Start: 4, Size: 2}, []byte{0, 7}); err != nil {
					return
				}
				if i == 5 {
					busy <- struct{}{}
				}
			}
		}()
	}
	for range clients {
		<-busy
	}
	events, err := s.stop()
	if err != nil {
		t.Error(err)
	}
	missing := 0
	if _, late, ok := strings.Cut(s.stderr.String(), "missing in the output: "); ok {
		if _, err := fmt.Sscanf(late, "%d too late", &missing); err != nil {
			t.Errorf("%q", late)
		}
	}
	if n := strings.Count(events, `"event":"ConnectionClosed"`); n > clients || n+missing < clients {
		t.Errorf("%d connections closed, %d events missing\n%s", n, missing, events)
	}
	if left := running(20 * time.Second); left != "" {
		t.Errorf("after the end: %s", left)
	}

	c.Listen = s.address
	taken, err := net.Listen("tcp", s.address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	if err := serve(t.Context(), c, false, io.Discard, io.Discard); exitCode(err) != 4 {
		t.Error(err)
	}
	if left := running(20 * time.Second); left != "" {
		t.Errorf("after a failed listen: %s", left)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }

// A stdout that fails ends serve. One that takes nothing holds back no client, and the end
// does not wait for it.
func TestServeOutput(t *testing.T) {
	full := writerFunc(func([]byte) (int, error) { return 0, errors.New("disk full") })
	err := serve(t.Context(), tank(t, tankBlock), false, full, io.Discard)
	if exitCode(err) != 10 || !strings.Contains(err.Error(), "disk full") {
		t.Error(err)
	}

	// Each line is written or counted, and the reasons are told apart.
	e := server.ConnectionEvent{State: server.ConnOpened, Peer: server.Peer{Conn: 1, Remote: &net.TCPAddr{}}}
	end := func(l *serveLog) (string, error) {
		var stderr bytes.Buffer
		notes := newServeNotes(&stderr)
		err := l.end(notes, 0, 0)
		notes.end(nil)
		return strings.TrimPrefix(stderr.String(), "warning: lines are missing in the output: "), err
	}

	l := newServeLog(false)
	for range serveWaiting + 2 {
		l.connection(e)
	}
	var stdout bytes.Buffer
	go func() {
		<-l.ending
		l.start(&stdout, &servedRecord{})
	}()
	if missing, err := end(l); err != nil || strings.Count(stdout.String(), "\n") != 1+serveWaiting || missing != "2 dropped, since stdout was too slow\n" {
		t.Errorf("%v, %d lines, %q", err, strings.Count(stdout.String(), "\n"), missing)
	}

	l = newServeLog(false)
	for range 4 {
		l.connection(e)
	}
	l.start(full, &servedRecord{})
	if missing, err := end(l); exitCode(err) != 10 || missing != "5 after an error of stdout\n" {
		t.Errorf("%v, %q", err, missing)
	}

	blocked, free := make(chan struct{}), make(chan struct{})
	defer close(free)
	l = newServeLog(false)
	l.start(writerFunc(func([]byte) (int, error) { close(blocked); <-free; return 0, io.ErrClosedPipe }), &servedRecord{})
	<-blocked
	for range serveWaiting + 3 {
		l.connection(e)
	}
	if missing, err := end(l); exitCode(err) != 10 || missing != "3 dropped, since stdout was too slow; 1025 not written in time at the end\n" {
		t.Errorf("%v, %q", err, missing)
	}
}

// The lines that wait are bounded in bytes too, and what does not fit is counted. A scenario
// that fails then still ends serve: that needs no line.
func TestServeOutputBytes(t *testing.T) {
	l := newServeLog(true)
	var cause error
	l.cancel = func(err error) { cause = err }
	e := twin.Event{Kind: twin.FaultHappened, Fault: strings.Repeat("x", 1<<20)}
	for range 100 {
		l.twin(e)
	}
	waiting := len(l.waiting)
	if n := l.bytes.Load(); waiting < 2 || n > serveWaitingBytes || n < int64(waiting)<<20 {
		t.Errorf("%d lines with %d bytes", waiting, n)
	}
	l.twin(twin.Event{Kind: twin.TaskFailed, Text: e.Fault, Err: io.EOF})
	if exitCode(cause) != 10 || len(l.waiting) != waiting {
		t.Errorf("%v, %d lines", cause, len(l.waiting))
	}

	var stdout, stderr bytes.Buffer
	l.start(&stdout, &servedRecord{})
	notes := newServeNotes(&stderr)
	err := l.end(notes, 0, 0)
	notes.end(nil)
	if n := strings.Count(stdout.String(), "\n"); err != nil || n != 1+waiting || l.bytes.Load() != 0 || !strings.Contains(stderr.String(), fmt.Sprintf(": %d dropped, since stdout was too slow\n", 101-waiting)) {
		t.Errorf("%v, %d lines, %d bytes, %q", err, n, l.bytes.Load(), &stderr)
	}
}

// A scenario that stopped ends serve: the values would stand still without a word.
func TestServeTaskFailed(t *testing.T) {
	s, err := server.New(server.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	l := newServeLog(false)
	l.cancel = cancel
	l.twin(twin.Event{Kind: twin.TaskFailed, Time: 2 * time.Second, Task: "scenario", Text: "its step failed", Err: twin.ErrBudget})
	if err := serveOn(ctx, s, ln); exitCode(err) != 10 || !errors.Is(err, twin.ErrBudget) {
		t.Error(err)
	}
	if line := <-l.waiting; !strings.HasSuffix(line, " TaskFailed at 2s task scenario: its step failed: twin: a step over its time\n") {
		t.Errorf("%q", line)
	}
}

func TestServeEvents(t *testing.T) {
	l := newServeLog(false)
	remote := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 9}
	item := func(a server.Area, start, size, bit int) server.RequestEvent {
		return server.RequestEvent{Outcome: server.OutcomeItemRefused, Conn: 3, Remote: remote, Function: wire.FuncWriteVar, Code: wire.RetCodeAccessFault,
			Item: server.Item{Area: a, DB: 7, Start: start, Size: size, Bit: bit}}
	}
	for want, happen := range map[string]func(){
		"ItemRefused #3 192.0.2.1:9 Write Var DB7.DBB4 (2 bytes): 0x03 access denied": func() { l.request(item(server.AreaDB, 4, 2, -1)) },
		"ItemRefused #3 192.0.2.1:9 Write Var M4.5 (1 bytes): 0x03 access denied":     func() { l.request(item(server.AreaMerkers, 4, 1, 5)) },
		"ItemRefused #3 192.0.2.1:9 Write Var T2 (2 bytes): 0x03 access denied":       func() { l.request(item(server.AreaTimers, 4, 2, -1)) },
		"ItemRefused #3 192.0.2.1:9 Write Var DB7.DBB0 (1 bytes): 0x01 hardware fault": func() {
			e := item(server.AreaDB, 0, 1, -1)
			e.Outcome, e.Code = server.OutcomeItemLate, wire.RetCodeHWFault
			l.request(e)
		},
		"ConnectionRefused 192.0.2.1:9 (4 connections): no\\x1b": func() {
			l.connection(server.ConnectionEvent{State: server.ConnRefused, Count: 4, Peer: server.Peer{Remote: remote}, Err: errors.New("no\x1b")})
		},
		"ConnectionClosed #4 192.0.2.1:9: EOF": func() {
			l.connection(server.ConnectionEvent{State: server.ConnClosed, Count: 1, Peer: server.Peer{Conn: 4, Remote: remote}, Err: io.EOF})
		},
		`FaultHappened #3 at 1s "cut": refuse`: func() {
			l.twin(twin.Event{Kind: twin.FaultHappened, Conn: 3, Time: time.Second, Fault: "cut", Text: "refuse"})
		},
	} {
		happen()
		line := <-l.waiting
		if _, got, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " "); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	l.request(server.RequestEvent{Outcome: server.OutcomeSetup, Remote: remote})
	l.request(server.RequestEvent{Outcome: server.OutcomeItemFault, Remote: remote})
	if len(l.waiting) != 0 {
		t.Errorf("%q", <-l.waiting)
	}
}

func TestServedText(t *testing.T) {
	r := &servedRecord{Address: "127.0.0.1:1102", DataBlocks: 2, OfProject: 2, Areas: []string{"I", "M"}}
	if got := r.String(); got != "listening on 127.0.0.1:1102: a simulated controller with 2 of the 2 data block(s) of the project, areas I M. It is no PLC and not PLCSIM, and runs no PLC program" {
		t.Error(got)
	}
	r.Limited = []servedPart{{"Name\n", "why"}}
	if got := r.report(); got != "only partly in the simulated controller: Name\\x0a: why\n" {
		t.Errorf("%q", got)
	}
}
