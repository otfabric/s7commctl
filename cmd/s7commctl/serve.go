// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/otfabric/go-s7comm/project"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/twin"
	"github.com/spf13/cobra"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/app/plcproject"
)

type serveConfig struct {
	Manifest  string `flag:"manifest" desc:"Path to an s7-manifest/1 file: the CPU family, and the numbers and offsets of blocks as TIA Portal shows them"`
	Scenario  string `flag:"scenario" desc:"Path to a JSON file: what the values do over time, and what goes wrong"`
	Listen    string `flag:"listen" env:"S7COMMCTL_SERVE_LISTEN" desc:"TCP address to listen on; port 0 takes a free one, which the first line names"`
	AnyClient bool   `flag:"insecure-allow-any-client" desc:"Let in every client that can reach the address"`

	ZeroUnknown bool `flag:"zero-unknown" desc:"Take zero for each start value that is not understood, and print it"`

	Check   bool   `flag:"check" desc:"Serve nothing: wait until s7commctl serve accepts connections at --listen, for at most --timeout"`
	Timeout int    `flag:"timeout" env:"S7COMMCTL_TIMEOUT" desc:"How long --check waits, in milliseconds"`
	Format  string `flag:"format" env:"S7COMMCTL_FORMAT" desc:"Output format: text, jsonl"`

	// Repeatable, and so not among the types of config.RegisterFlags.
	project, clients []string
}

var serveConf = serveConfig{Listen: "127.0.0.1:1102", Timeout: 5000, Format: "text"}

// What bounds the end of serve: how long it waits for the twin, for the connections after
// that, and for the output. Together they are less than the 10 s after which a container is killed.
const (
	serveTwinEnd   = 5 * time.Second
	serveServerEnd = 2 * time.Second
	serveOutputEnd = 2 * time.Second
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Simulate a controller from a TIA Portal project, for tests of clients",
	Long: `Run a simulated controller for development and tests. It is made from the files that TIA
Portal exports: it has the data blocks with standard access, their start values and the areas
of the PLC tags, and any client of classic S7comm can read and write them. A signal ends it.

IT IS A SIMULATOR AND NO PLC. It runs no PLC program, has no timing of a CPU, and is not
PLCSIM. A client that works with it fits the export. That is no evidence that it works with a
real controller, or that a real controller runs this project.

--project is a file that TIA Portal exported, or a directory: then every .db, .udt, .nvt, .scl
and .xml file in it and below. Repeat it, and give all files of one controller. What the
simulated controller does not have is a line on stderr. A start value that is not understood
stops it, with a list of all of them; with --zero-unknown it goes on with zeros.

Values change when a client writes them, and as a --scenario says, which can also refuse,
delay and lose answers, end connections and restart the simulated controller. Without one
nothing changes by itself.

It listens on the loopback address unless --listen says otherwise. On another address it
needs --allow-client for each client, or --insecure-allow-any-client. Classic S7comm has no
authentication, and an IP address is only what the network says: this keeps out mistakes and
no attacker. Who gets in can write. That changes the memory of this command and nothing else:
serve connects to no PLC, and so it has no --dangerous. It has no passwords, no protection
levels, no TLS and no S7commPlus.

With --check it serves nothing, and waits for at most --timeout until another s7commctl serve
accepts connections at --listen: for a health check, or for a job.`,
	Example: `  s7commctl serve --project ./export --manifest plant.json
  s7commctl serve --project Tank.db --manifest tank.json --scenario scenario.json
  s7commctl serve --project ./export --listen 192.0.2.10:1102 --allow-client 192.0.2.30
  s7commctl serve --check`,
	Args: cobra.NoArgs,
	RunE: runServe,
}

func init() {
	config.RegisterFlags(serveCmd, &serveConf)
	config.LoadFromEnv(&serveConf)
	f := serveCmd.Flags()
	f.StringArrayVar(&serveConf.project, "project", nil, "File or directory that TIA Portal exported; repeatable (required)")
	f.StringArrayVar(&serveConf.clients, "allow-client", nil, "IP address of a client to let in, and no other one; repeatable")
	rootCmd.AddCommand(serveCmd)
}

func runServe(cmd *cobra.Command, _ []string) error {
	c := serveConf
	asJSON, err := lineFormat(c.Format)
	if err != nil {
		return err
	}
	if c.Check {
		return checkServe(cmd.Context(), c, asJSON)
	}
	return serve(cmd.Context(), c, asJSON, os.Stdout, os.Stderr)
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
	if len(c.project) == 0 {
		return ExitUsage(errors.New("--project is required: a file or directory that TIA Portal exported"))
	}
	admit, err := whoMayConnect(c.clients, c.AnyClient)
	if err != nil {
		return ExitUsage(err)
	}
	// The address is resolved once, so that the one that is looked at is the one that is used.
	address, err := net.ResolveTCPAddr("tcp", c.Listen)
	if err != nil {
		return ExitUsage(fmt.Errorf("--listen: %w", err))
	}
	if !address.IP.IsLoopback() && admit == nil && !c.AnyClient {
		return ExitUsage(fmt.Errorf("--listen %s is not a loopback address: name each client with --allow-client, or use --insecure-allow-any-client. Classic S7comm has no authentication", c.Listen))
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	log := newServeLog(asJSON, cancel)
	t, has, err := simulate(c, server.Config{Admit: admit, CloseTimeout: serveServerEnd, OnConnection: log.connection, OnRequest: log.request}, log.twin, stderr)
	if err != nil {
		return err
	}
	ln, err := net.ListenTCP("tcp", address)
	if err != nil {
		return errors.Join(ExitConnect(fmt.Errorf("listen failed: %w", err)), endTwin(t))
	}
	if !address.IP.IsLoopback() {
		_, _ = fmt.Fprintf(stderr, "warning: %s is not a loopback address: other machines can reach this simulator\n", ln.Addr())
	}
	has.Timestamp, has.Address = timestamp(), ln.Addr().String()
	go log.write(stdout, has)
	return errors.Join(serveOn(ctx, t.Server(), ln), endTwin(t), log.end(stderr, t.EventsDropped(), serveOutputEnd))
}

// serveOn serves until ctx ends, which is an error only when the cause is an [ExitError], or
// until it cannot go on.
func serveOn(ctx context.Context, s *server.Server, ln net.Listener) error {
	err := s.Serve(ctx, ln)
	if ctx.Err() == nil {
		return ExitConnect(fmt.Errorf("serve: %w", err))
	}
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

// whoMayConnect returns the decision who may connect, or nil when every client may.
func whoMayConnect(clients []string, anyClient bool) (func(context.Context, server.Peer) error, error) {
	if len(clients) == 0 {
		return nil, nil
	}
	if anyClient {
		return nil, errors.New("--allow-client and --insecure-allow-any-client exclude each other")
	}
	allowed := map[netip.Addr]bool{}
	for _, c := range clients {
		ip, err := netip.ParseAddr(c)
		if err != nil {
			return nil, fmt.Errorf("--allow-client: want an IP address: %w", err)
		}
		allowed[ip.Unmap()] = true
	}
	return func(_ context.Context, p server.Peer) error {
		if at, err := netip.ParseAddrPort(p.Remote.String()); err != nil || !allowed[at.Addr().Unmap()] {
			return errors.New("its address is not one of --allow-client")
		}
		return nil
	}, nil
}

// simulate makes the simulated controller, and prints to stderr what of the project it does
// not have.
func simulate(c serveConfig, conf server.Config, events func(twin.Event), stderr io.Writer) (*twin.Twin, *servedRecord, error) {
	p, m, err := loadProject(c.project, c.Manifest)
	if err != nil {
		return nil, nil, err
	}
	s, err := plcproject.LoadScenario(c.Scenario)
	if err != nil {
		return nil, nil, exitInput(fmt.Errorf("--scenario: %w", err))
	}
	blocks := 0
	for l, err := range p.Layouts(m) {
		if err != nil {
			return nil, nil, exitInput(err)
		}
		if l.State != project.StateDeclared && l.Number != 0 {
			blocks++
		}
	}
	t, err := twin.New(p, m, twin.Options{Server: conf, Scenario: s, ZeroUnknown: c.ZeroUnknown, Events: events})
	if e, ok := errors.AsType[*twin.IncompleteError](err); ok {
		for _, u := range e.Unused {
			_, _ = fmt.Fprintf(stderr, "start value not understood: %s\n", output.Printable(u.String()))
		}
		return nil, nil, exitInput(fmt.Errorf("%d start value(s) not understood: --zero-unknown goes on with zeros for them", len(e.Unused)))
	}
	if err != nil {
		return nil, nil, exitInput(err)
	}
	has := newServed(blocks, t)
	has.report(stderr)
	printNotRead(stderr, leftOut(p))
	if blocks+len(has.Areas) == 0 {
		return nil, nil, errors.Join(exitInput(errors.New("the project has nothing that a client could read: a data block needs standard access and a number, which a manifest can give")), endTwin(t))
	}
	return t, has, nil
}

// checkServe waits until something accepts connections where serve listens, for as long as
// --timeout says.
func checkServe(ctx context.Context, c serveConfig, asJSON bool) error {
	host, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return ExitUsage(fmt.Errorf("--listen: %w", err))
	}
	if port == "0" {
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
	address, most := net.JoinHostPort(host, port), time.Duration(c.Timeout)*time.Millisecond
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
	if asJSON {
		return printJSON(map[string]any{"request": map[string]any{"listen": c.Listen}, "result": map[string]any{"address": address}})
	}
	_, err = fmt.Println(address + " accepts connections")
	return exitOutput(err)
}
