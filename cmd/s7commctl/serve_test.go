// SPDX-License-Identifier: MIT

package s7commctl

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/twin"
	"github.com/otfabric/go-s7comm/wire"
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

func TestServeZeroUnknown(t *testing.T) {
	c := tank(t, strings.NewReplacer("20.0", "nonsense", ":= 5", ":= 99999").Replace(tankBlock))
	var stderr bytes.Buffer
	err := serve(t.Context(), c, false, io.Discard, &stderr)
	if exitCode(err) != 3 || !strings.Contains(err.Error(), "2 start value(s) not understood: --zero-unknown") ||
		!strings.Contains(stderr.String(), `start value not understood: Tank.Level := "nonsense": `) || !strings.Contains(stderr.String(), "Tank.Batches") {
		t.Errorf("%v\n%s", err, &stderr)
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
	files := projectDir(t, map[string]string{"bad.json": "{}", "other.json": `{"version":1,"values":{"Tank.None":1}}`, "empty.json": `{"version":1}`})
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
		"no such project":   {3, "no such", []string{"--project", dir + "x"}},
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
		"a taken port":      {4, "listen failed", append(from, "--listen", taken.Addr().String(), "--scenario", filepath.Join(files, "empty.json"))},

		"check, no address":     {2, "--listen", []string{"--check", "--listen", "x"}},
		"check, no port":        {2, "needs the port", []string{"--check", "--listen", "127.0.0.1:0"}},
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
	wantField(t, runCLI(t, "serve", "--check", "--listen", s.address, "--format", "jsonl").ok(t).jsonOut(t), s.address, "result", "address")

	// Ctrl-C ends the wait, and is no answer about the simulator.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	runCLIContext(t, ctx, "serve", "--check", "--listen", "127.0.0.1:1").exits(t, 130, "canceled")
}

// A signal is the normal end, also one that came before it listens.
func TestServeInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := tank(t, tankBlock)
	r := runCLIContext(t, ctx, "serve", "--project", c.project[0], "--manifest", c.Manifest, "--listen", "127.0.0.1:0")
	r.ok(t).has(t, "listening on 127.0.0.1:", "It is no PLC and not PLCSIM")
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

type hangingTwin struct{}

func (hangingTwin) Close(context.Context) error { return twin.ErrStillRunning }

func TestEndTwin(t *testing.T) {
	if err := endTwin(hangingTwin{}); exitCode(err) != 10 || !errors.Is(err, twin.ErrStillRunning) {
		t.Error(err)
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

	blocked, free := make(chan struct{}), make(chan struct{})
	defer close(free)
	l := newServeLog(false, func(error) {})
	go l.write(writerFunc(func([]byte) (int, error) { close(blocked); <-free; return 0, io.ErrClosedPipe }), &servedRecord{})
	e := server.ConnectionEvent{State: server.ConnOpened, Peer: server.Peer{Conn: 1, Remote: &net.TCPAddr{}}}
	<-blocked
	for range serveWaiting + 3 {
		l.connection(e)
	}
	var stderr bytes.Buffer
	if err := l.end(&stderr, 2, time.Millisecond); exitCode(err) != 10 || stderr.String() != "warning: 5 events were not printed\n" {
		t.Errorf("%v, %q", err, stderr.String())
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
	l := newServeLog(false, cancel)
	l.twin(twin.Event{Kind: twin.TaskFailed, Time: 2 * time.Second, Task: "scenario", Text: "its step failed", Err: twin.ErrBudget})
	if err := serveOn(ctx, s, ln); exitCode(err) != 10 || !errors.Is(err, twin.ErrBudget) {
		t.Error(err)
	}
	if line := <-l.waiting; !strings.HasSuffix(line, " TaskFailed at 2s task scenario: its step failed: twin: a step over its time\n") {
		t.Errorf("%q", line)
	}
}

func TestServeEvents(t *testing.T) {
	l := newServeLog(false, nil)
	remote := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 9}
	item := func(a server.Area, start, size, bit int) server.RequestEvent {
		return server.RequestEvent{Outcome: server.OutcomeItemRefused, Conn: 3, Remote: remote, Function: wire.FuncWriteVar, Code: wire.RetCodeAccessFault,
			Item: server.Item{Area: a, DB: 7, Start: start, Size: size, Bit: bit}}
	}
	for want, happen := range map[string]func(){
		"ItemRefused #3 192.0.2.1:9 Write Var DB7.DBB4 (2 bytes): 0x03 access denied": func() { l.request(item(server.AreaDB, 4, 2, -1)) },
		"ItemRefused #3 192.0.2.1:9 Write Var M4.5 (1 bytes): 0x03 access denied":     func() { l.request(item(server.AreaMerkers, 4, 1, 5)) },
		"ItemRefused #3 192.0.2.1:9 Write Var T2 (2 bytes): 0x03 access denied":       func() { l.request(item(server.AreaTimers, 4, 2, -1)) },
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
	r := &servedRecord{Address: "127.0.0.1:1102", DataBlocks: 2, Areas: []string{"I", "M"}, Limited: []servedPart{{"Name\n", "why"}}}
	if got := r.String(); got != "listening on 127.0.0.1:1102: a simulated controller with 2 data block(s), areas I M. It is no PLC and not PLCSIM, and runs no PLC program" {
		t.Error(got)
	}
	var b bytes.Buffer
	if r.report(&b); b.String() != "only partly in the simulated controller: Name\\x0a: why\n" {
		t.Errorf("%q", &b)
	}
}
