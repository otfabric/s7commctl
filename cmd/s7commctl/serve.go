// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/otfabric/go-s7comm/project"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/twin"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/app/plcproject"
)

type serveConfig struct {
	Manifest  string `flag:"manifest" desc:"Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them"`
	Scenario  string `flag:"scenario" desc:"Path to a JSON file: what the values do over time, and what goes wrong"`
	Listen    string `flag:"listen" env:"S7COMMCTL_SERVE_LISTEN" desc:"TCP address to listen on: 0.0.0.0 is every IPv4 address, [::] or no host every address; port 0 takes a free one, which the first line names"`
	AnyClient bool   `flag:"insecure-allow-any-client" desc:"Let in every client that can reach the address"`

	ZeroUnknown bool `flag:"zero-unknown" desc:"Take zero for each start value that is not understood, and print it"`

	Check   bool   `flag:"check" desc:"Serve nothing: wait, for at most --timeout, until something accepts a TCP connection at --listen; what that is, is not checked"`
	Timeout int    `flag:"timeout" env:"S7COMMCTL_TIMEOUT" desc:"How long --check waits, in milliseconds"`
	Format  string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, jsonl"`

	// Repeatable, and so not among the types of config.RegisterFlags.
	project, clients []string
}

var serveConf = serveConfig{Listen: "127.0.0.1:1102", Timeout: 5000, Format: "text"}

// What bounds the end of serve: how long it waits for the twin, for the connections after
// that, for stdout, for stderr, and for the error message of Execute. Together they are less
// than the 10 s after which a container is killed.
const (
	serveTwinEnd   = 4 * time.Second
	serveServerEnd = 2 * time.Second
	serveOutputEnd = time.Second
	serveNotesEnd  = time.Second
	serveErrorEnd  = time.Second

	// serveListEnd is how long a start that failed waits for its list of what is wrong to be
	// read, before serveNotesEnd. Nobody has to send a signal to end it.
	serveListEnd = 3 * time.Second
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Simulate a controller from a TIA Portal project, for tests of clients",
	Long: `Run a simulated controller for development and tests. It is made from the files that TIA
Portal exports: it has the data blocks with standard access, their start values and the areas
of the PLC tags, and clients of classic S7comm can read and write them. A signal ends it, and
on Windows Ctrl-C or Ctrl-Break.

IT IS A SIMULATOR AND NO PLC. It runs no PLC program, has no timing of a CPU, and is not
PLCSIM. A client that works with it fits the export. That is no evidence that it works with a
real controller, or that a real controller runs this project.

--project is a file that TIA Portal exported, or a directory: then every .db, .udt, .nvt, .scl
and .xml file in it and below. Repeat it, and give all files of one controller. What the
simulated controller does not have is a line on stderr. A start value that is not understood
stops it, with a list of all of them; with --zero-unknown it goes on with zeros.

Values change when a client writes them, and as a --scenario says, which can also refuse,
delay and lose answers, end connections and restart the simulated controller. Without one
nothing changes by itself. The time zero of a scenario is after the port is open, and before the
first line of the output is written. So a client that connects when it has read that line has
missed only what the scenario did before its first request.

It listens on the loopback address unless --listen says otherwise. On another address it
needs --allow-client for each client, or --insecure-allow-any-client. Classic S7comm has no
authentication, and an IP address is only what the network says: this keeps out mistakes and
no attacker. Who gets in can write. That changes the memory of this command and nothing else:
serve connects to no PLC, and so it has no --dangerous. It has no passwords, no protection
levels, no TLS and no S7commPlus.

Code of generate go that writes compares the length of the data block first. Only S7-300 CPUs
are recorded telling it, so only a simulated S7-300 does: with the other families, and without
a manifest, such a write is refused and nothing is sent. Other writes work.

With --check it serves nothing, and waits for at most --timeout until something accepts a TCP
connection at --listen: for a health check, or for a job. It does not know who listens: when
another program has the port, serve fails and --check is content. It goes with --listen,
--timeout and --format only.`,
	Example: `  s7commctl serve --project ./export --manifest plant.json
  s7commctl serve --project Tank.db --manifest tank.json --scenario scenario.json
  s7commctl serve --project ./export --listen 192.0.2.10:1102 --allow-client 192.0.2.30
  s7commctl serve --check`,
	Args: func(cmd *cobra.Command, args []string) error { return late(cobra.NoArgs(cmd, args)) },
	RunE: runServe,
}

func init() {
	serveCmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return late(err) })
	config.RegisterFlags(serveCmd, &serveConf)
	config.LoadFromEnv(&serveConf)
	f := serveCmd.Flags()
	f.StringArrayVar(&serveConf.project, "project", nil, "File or directory that TIA Portal exported; repeatable (required)")
	f.StringArrayVar(&serveConf.clients, "allow-client", nil, "IP address of a client to let in, and no other one; repeatable")
	rootCmd.AddCommand(serveCmd)
}

func runServe(cmd *cobra.Command, _ []string) error {
	// Without this a write to a stdout that nobody reads any more ends the process at once,
	// with the twin still there. Now it is an error, also for stderr and until the end.
	signal.Ignore(syscall.SIGPIPE)
	endsItself.Store(true) // so that a second signal does not cut off its end
	return late(serveOrCheck(cmd, serveConf))
}

// late makes each error of serve a [lateError], also of a start that failed and of flags that
// are wrong: stderr can be one that takes nothing.
func late(err error) error {
	if err == nil {
		return nil
	}
	return &lateError{err}
}

func serveOrCheck(cmd *cobra.Command, c serveConfig) error {
	asJSON, err := lineFormat(c.Format)
	if err != nil {
		return err
	}
	if err := unusedFlags(cmd.Flags(), c.Check); err != nil {
		return ExitUsage(err)
	}
	if c.Check {
		return checkServe(cmd.Context(), c, asJSON, os.Stdout)
	}
	return serve(cmd.Context(), c, asJSON, os.Stdout, os.Stderr)
}

// unusedFlags refuses a flag that would do nothing: somebody expects something of it.
func unusedFlags(given *pflag.FlagSet, check bool) (err error) {
	ofCheck := map[string]bool{"check": true, "listen": true, "timeout": true, "format": true}
	given.VisitAll(func(f *pflag.Flag) {
		switch {
		case err != nil || !f.Changed:
		case check && !ofCheck[f.Name]:
			err = fmt.Errorf("--check does nothing with --%s: it goes with --listen, --timeout and --format only", f.Name)
		case !check && f.Name == "timeout":
			err = errors.New("--timeout is how long --check waits, and does nothing without it")
		case (f.Name == "scenario" || f.Name == "manifest") && f.Value.String() == "":
			err = fmt.Errorf("--%s is empty: give a file, or leave the flag out", f.Name)
		case f.Name == "listen" && f.Value.String() == "":
			// It would be every address and any port, and comes from a variable that is not set.
			err = errors.New("--listen is empty: give an address, or leave the flag out")
		}
	})
	return err
}

// lineFormat reports whether format is one JSON object for each line, and refuses all but
// that and text. json is taken too, for S7COMMCTL_FORMAT.
func lineFormat(format string) (bool, error) {
	switch strings.ToLower(format) {
	case "jsonl", output.FormatJSON:
		return true, nil
	case output.FormatText:
		return false, nil
	}
	return false, ExitUsage(fmt.Errorf("unknown format %q: text or jsonl", format))
}

// serve runs the simulated controller until ctx ends.
func serve(ctx context.Context, c serveConfig, asJSON bool, stdout, stderr io.Writer) error {
	if len(c.project) == 0 || slices.Contains(c.project, "") {
		return ExitUsage(errors.New("--project is required, and not empty: a file or directory that TIA Portal exported"))
	}
	admit, err := whoMayConnect(c.clients, c.AnyClient)
	if err != nil {
		return ExitUsage(err)
	}
	// The address is resolved once, so that the one that is looked at is the one that is used.
	lookup := lookupTCP
	address, err := unlessEnded(ctx, func() (*net.TCPAddr, error) { return lookup("tcp", c.Listen) }, nil)
	if errors.Is(err, errEnded) {
		return nil
	}
	if err != nil {
		return ExitUsage(fmt.Errorf("--listen: %w", err))
	}
	if !address.IP.IsLoopback() && admit == nil && !c.AnyClient {
		return ExitUsage(fmt.Errorf("--listen %s is not a loopback address: name each client with --allow-client, or use --insecure-allow-any-client. Classic S7comm has no authentication", c.Listen))
	}

	notes := newServeNotes(stderr)
	served, err := serveAt(ctx, c, address, admit, newServeLog(asJSON), stdout, notes)
	if !served {
		// A list of what is wrong is worth a longer wait.
		patient, cancel := context.WithTimeout(ctx, serveListEnd)
		defer cancel()
		notes.end(patient.Done())
		return err
	}
	now := make(chan struct{})
	close(now)
	notes.end(now)
	return err
}

// errEnded: ctx ended first.
var errEnded = errors.New("ended")

// unlessEnded returns what f returns, or [errEnded] as soon as ctx ends: a lookup of a name,
// reading a project and making a twin take no context. f goes on alone then, for as long as
// the process is there, and late gets what it made.
func unlessEnded[T any](ctx context.Context, f func() (T, error), late func(T)) (T, error) {
	type result struct {
		made T
		err  error
	}
	results := make(chan result)
	go func() {
		made, err := f()
		select {
		case results <- result{made, err}:
		case <-ctx.Done():
			if late != nil && err == nil {
				late(made)
			}
		}
	}()
	select {
	case r := <-results:
		return r.made, r.err
	case <-ctx.Done():
		return *new(T), errEnded
	}
}

// What a test makes slow. They are read before a goroutine is started: one that is left over
// from an interrupted start must not read them while the next test sets them.
var (
	lookupTCP  = net.ResolveTCPAddr
	loadServed = readServed
	newTwin    = twin.New
)

// serveAt is serve with its output: no write to stdout or stderr holds it. It reports whether
// it has listened.
func serveAt(ctx context.Context, c serveConfig, address *net.TCPAddr, admit clientCheck, log *serveLog, stdout io.Writer, notes *serveNotes) (served bool, err error) {
	ctx, log.cancel = context.WithCancelCause(ctx)
	defer log.cancel(nil)
	load, newOne := loadServed, newTwin
	p, err := unlessEnded(ctx, func() (*servedProject, error) { return load(c) }, nil)
	if errors.Is(err, errEnded) {
		return false, whyEnded(ctx)
	}
	if err != nil {
		return false, err
	}
	// The clock of the scenario stands until openAndStart, however long this takes.
	t, err := unlessEnded(ctx, func() (*twin.Twin, error) {
		return newOne(p.project, p.manifest, twin.Options{Server: serverConfig(admit, log), Scenario: p.scenario, ZeroUnknown: c.ZeroUnknown, WaitForStart: true, Events: log.twin})
	}, func(t *twin.Twin) { _ = endTwin(t) })
	if errors.Is(err, errEnded) {
		return false, whyEnded(ctx)
	}
	if err != nil {
		return false, whyNoTwin(err, notes)
	}
	areas := areasOf(t)
	if p.blocks+len(areas) == 0 {
		notes.print(newServed(p, areas, t).report())
		return false, errors.Join(exitInput(errors.New("the project has nothing that a client could read: a data block needs standard access and a number, which a manifest can give")), endTwin(t))
	}
	if ctx.Err() != nil { // a signal came first
		return false, errors.Join(whyEnded(ctx), endTwin(t))
	}
	has := newServed(p, areas, t)
	notes.print(has.report())
	ln, began, err := openAndStart(t, address)
	if err != nil {
		return false, errors.Join(err, endTwin(t))
	}
	if !address.IP.IsLoopback() {
		notes.print(fmt.Sprintf("warning: %s is not a loopback address: other machines can reach this simulator\n", ln.Addr()))
	}
	has.Timestamp, has.Address = began, ln.Addr().String()
	log.start(stdout, has)
	return true, errors.Join(serveOn(ctx, t.Server(), ln), finish(t, log, notes))
}

// openAndStart opens the port and then starts the clock of the scenario. So the clock has not
// run while nobody could connect. A client that is early waits for its first answer until
// serveOn, which is after both. began is not before the time zero.
func openAndStart(t interface{ Start() error }, address *net.TCPAddr) (ln net.Listener, began string, err error) {
	// With "tcp", 0.0.0.0 would be every IPv6 address too.
	network := "tcp"
	if address.IP.To4() != nil {
		network = "tcp4"
	}
	ln, err = net.ListenTCP(network, address)
	if err != nil {
		return nil, "", ExitConnect(fmt.Errorf("listen failed: %w", err))
	}
	if err := t.Start(); err != nil {
		_ = ln.Close()
		return nil, "", &ExitError{Code: codeInternal, Err: fmt.Errorf("the scenario did not start: %w", err)}
	}
	return ln, timestamp(), nil
}

func serverConfig(admit clientCheck, log *serveLog) server.Config {
	return server.Config{Admit: admit, CloseTimeout: serveServerEnd, OnConnection: log.connection, OnRequest: log.request}
}

// served is what the end needs of a twin.
type served interface {
	Close(context.Context) error
	EventsDropped() uint64
	Server() *server.Server
}

// finish ends the twin and then the output, and says how many events are not in it.
func finish(t served, log *serveLog, notes *serveNotes) error {
	err := endTwin(t)
	return errors.Join(err, log.end(notes, t.EventsDropped(), t.Server().ObservationsAfterClose()))
}

// serveOn serves until ctx ends, which is an error only when the cause is an [ExitError], or
// until it cannot go on.
func serveOn(ctx context.Context, s *server.Server, ln net.Listener) error {
	err := s.Serve(ctx, ln)
	if ctx.Err() == nil {
		return ExitConnect(fmt.Errorf("serve: %w", err))
	}
	return whyEnded(ctx)
}

// whyEnded is the error with which serve ended itself, or nil after a signal.
func whyEnded(ctx context.Context) error {
	if e, ok := errors.AsType[*ExitError](context.Cause(ctx)); ok {
		return e
	}
	return nil
}

// endTwin ends the twin within a bound. What does not end is an error of this program:
// none of its functions waits for anything.
func endTwin(t interface{ Close(context.Context) error }) error {
	ctx, cancel := context.WithTimeout(context.Background(), serveTwinEnd)
	defer cancel()
	if err := t.Close(ctx); err != nil {
		return &ExitError{Code: codeInternal, Err: fmt.Errorf("the simulated controller did not end: %w", err)}
	}
	return nil
}

// clientCheck decides who may connect; nil lets every client in.
type clientCheck func(context.Context, server.Peer) error

func whoMayConnect(clients []string, anyClient bool) (clientCheck, error) {
	if len(clients) == 0 {
		return nil, nil
	}
	if anyClient {
		return nil, errors.New("--allow-client and --insecure-allow-any-client exclude each other")
	}
	allowed := map[netip.Addr]bool{}
	for _, c := range clients {
		ip, err := clientAddress(c)
		if err != nil {
			return nil, fmt.Errorf("--allow-client %q: %w", c, err)
		}
		allowed[ip] = true
	}
	return func(_ context.Context, p server.Peer) error {
		at, err := netip.ParseAddrPort(p.Remote.String())
		if ip := at.Addr().Unmap(); err != nil || !allowed[ip] {
			return fmt.Errorf("%v is not one of --allow-client", ip)
		}
		return nil
	}, nil
}

// clientAddress reads an address that a client can have. A link-local IPv6 address is there
// once for each network interface, and the system names the interface with each client: an
// address without one would fit no client.
func clientAddress(s string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return ip, fmt.Errorf("want an IP address: %w", err)
	}
	ip = ip.Unmap()
	local := ip.Is6() && ip.IsLinkLocalUnicast()
	switch {
	case ip.IsUnspecified():
		return ip, errors.New("no client has this address; --insecure-allow-any-client lets in every one")
	case ip.Zone() != "" && !local:
		return ip, errors.New("only a link-local address (fe80::) has a zone")
	case local && ip.Zone() == "":
		return ip, errors.New("a link-local address needs its zone, the network interface of this machine, such as fe80::1%eth0")
	case local:
		if _, err := net.InterfaceByName(ip.Zone()); err != nil {
			return ip, fmt.Errorf("its zone is no network interface of this machine: %w", err)
		}
	}
	return ip, nil
}

// servedProject is what the files have for a simulated controller.
type servedProject struct {
	project  *project.Project
	manifest *project.Manifest
	scenario *twin.Scenario
	blocks   int             // data blocks that a client can read
	all      int             // data blocks of the project, also those that were not read
	notRead  []project.Issue // parts of the files
}

func readServed(c serveConfig) (*servedProject, error) {
	p, m, err := loadProject(c.project, c.Manifest)
	if err != nil {
		return nil, err
	}
	s, err := plcproject.LoadScenario(c.Scenario)
	if err != nil {
		return nil, exitInput(fmt.Errorf("--scenario: %w", err))
	}
	has := &servedProject{project: p, manifest: m, scenario: s, all: len(p.Blocks), notRead: leftOut(p)}
	for _, i := range has.notRead { // the kind of a part is in its text only
		if kind, _, _ := strings.Cut(i.Text, " "); strings.HasPrefix(kind, "SW.Blocks.") && strings.HasSuffix(kind, "DB") {
			has.all++
		}
	}
	for l, err := range p.Layouts(m) {
		if err != nil {
			return nil, exitInput(err)
		}
		if l.State != project.StateDeclared && l.Number != 0 {
			has.blocks++
		}
	}
	return has, nil
}

// whyNoTwin is the error of serve for one of twin.New.
func whyNoTwin(err error, notes *serveNotes) error {
	if e, ok := errors.AsType[*twin.IncompleteError](err); ok {
		var list strings.Builder
		for _, u := range e.Unused {
			list.WriteString("start value not understood: " + output.Printable(u.String()) + "\n")
		}
		notes.print(list.String())
		return exitInput(fmt.Errorf("%d start value(s) not understood: --zero-unknown goes on with zeros for them", len(e.Unused)))
	}
	if errors.Is(err, twin.ErrFault) && errors.Is(err, twin.ErrOptions) {
		// A fault of the kind stop. The option that the library names is none of this command.
		text, _, _ := strings.Cut(err.Error(), "; Options.")
		err = fmt.Errorf("%s, so a scenario for it can have no fault of the kind stop", text)
	}
	return exitInput(err)
}

// checkServe waits until something accepts connections where serve listens, for as long as
// --timeout says.
func checkServe(ctx context.Context, c serveConfig, asJSON bool, stdout io.Writer) error {
	host, name, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return ExitUsage(fmt.Errorf("--listen: %w", err))
	}
	// Here, since a port that cannot be would only look like one on which nobody listens yet.
	port, err := net.DefaultResolver.LookupPort(ctx, "tcp", name)
	if err != nil && ctx.Err() == nil {
		return ExitUsage(fmt.Errorf("--listen: %w", err))
	}
	if port == 0 && err == nil {
		return ExitUsage(errors.New("--check needs the port on which serve listens: name it with --listen"))
	}
	if c.Timeout <= 0 {
		return ExitUsage(fmt.Errorf("--check needs a --timeout above 0, got %d", c.Timeout))
	}
	if ip, err := netip.ParseAddr(host); host == "" || err == nil && ip.IsUnspecified() {
		host = "127.0.0.1"
		if err == nil && ip.Is6() {
			host = "::1"
		}
	}
	address, most := net.JoinHostPort(host, strconv.Itoa(port)), time.Duration(c.Timeout)*time.Millisecond
	limited, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	for {
		conn, err := new(net.Dialer).DialContext(limited, "tcp", address)
		if err == nil {
			_ = conn.Close()
			break
		}
		if sleepCtx(limited, 50*time.Millisecond) != nil {
			if ctx.Err() != nil { // interrupted
				return ExitConnect(ctx.Err())
			}
			// The same exit code whether the last try was refused or had no time left.
			return &ExitError{Code: codeTransport, Err: fmt.Errorf("nothing accepts connections at %s within %v: %w", address, most, err)}
		}
	}
	line := address + " accepts connections"
	if asJSON {
		b, _ := json.Marshal(map[string]any{"request": map[string]any{"listen": c.Listen}, "result": map[string]any{"address": address}})
		line = string(b)
	}
	_, err = unlessEnded(ctx, func() (int, error) { return fmt.Fprintln(stdout, line) }, nil)
	if errors.Is(err, errEnded) { // stdout takes nothing
		return ExitConnect(ctx.Err())
	}
	return exitOutput(err)
}
