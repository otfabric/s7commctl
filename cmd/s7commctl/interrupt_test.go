// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/s7commctl/internal/socks5test"
	"github.com/spf13/cobra"
)

// An interrupt at each request of each command, while connecting too, ends it with 130 and
// without a result. When it needed no more than it has, because the answer came just then or
// only an upload was left to end, a command can also have its whole result, with the exit code
// that it has without an interrupt. It never has a part of it.
func TestInterruptedAtEachRequest(t *testing.T) {
	commands := [][]string{
		{"read"}, {"read", "--strict-read"}, {"read", "--quiet"}, {"read", "--size", "500"}, {"identify"}, {"fingerprint"}, {"diagnostic"}, {"profile"},
		{"list", "blocks"}, {"list", "db"}, {"blocks"}, {"block", "info", "--type", "DB", "--number", "1"}, {"block", "upload", "--type", "DB", "--number", "1"},
		{"scan", "read-ranges", "--start", "0", "--end", "3", "--probe-size", "1"}, {"compare", "read", "--area", "DB", "--size", "1", "--candidates", "0/0,0/1"},
		{"compare", "marker", driveExport, "--manifest", driveManifest}, {"probe", "rackslot", "--rack-max", "0", "--slot-max", "2"},
		{"probe", "rackslot", "--rack-max", "0", "--slot-max", "2", "--strict"}, {"probe", "rackslot", "--rack-max", "0", "--slot-max", "1", "--repeat", "2"}, {"discover", "--parallel", "1"},
	}
	// Each with the reason why it is not in the table.
	others := map[string]string{
		"write":  "TestInterruptedWrite: it says what is known of the write",
		"record": "0, and the samples until then are in the file: TestRecord_CancelEndsCleanly",
		"serve":  "0, its normal end", "sniff": "130, and the frames until then are printed: TestSniffAndReplay_CancelWhileReading", "replay": "130, as sniff",
		"list areas": "no request", "pcap-decode": "no request", "version": "no request", "completion": "no request",
		"project inspect": "no request", "project validate": "no request", "project diff": "no request", "generate go": "no request", "generate marker": "no request",
	}
	var all func(c *cobra.Command)
	all = func(c *cobra.Command) {
		name := strings.TrimPrefix(c.CommandPath(), rootCmd.Name()+" ")
		words := strings.Fields(name)
		if c.Runnable() && c != rootCmd && others[name] == "" && !slices.ContainsFunc(commands, func(args []string) bool { return slices.Equal(args[:min(len(words), len(args))], words) }) {
			t.Errorf("%s is not tested, and there is no reason", name)
		}
		for _, sub := range c.Commands() {
			if sub.Name() != "help" && !strings.HasPrefix(sub.Name(), "__") {
				all(sub)
			}
		}
	}
	all(rootCmd)

	for _, command := range commands {
		for _, format := range []string{"", "json"} {
			t.Run(strings.TrimSpace(strings.Join(command, " ")+" "+format), func(t *testing.T) {
				// run interrupts at a request, 0 is never, and counts the requests.
				run := func(at int, answers bool) (r cliResult, requests int) {
					p := newFakePLC(t)
					defer p.stop()
					p.upload = [][]byte{{1, 2}, {3, 4}}
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					p.onRequest = func(n int) bool {
						if n == at {
							cancel()
						}
						return answers || n < at
					}
					args := p.args(command...)
					if command[0] == "discover" { // it has no --port
						px := socks5test.Start(t)
						px.Forward = func(string) string { return net.JoinHostPort("127.0.0.1", p.port) }
						args = append(slices.Clone(command), "--cidr", "192.0.2.0/31", "--proxy", px.URL())
					}
					if format != "" {
						args = append(args, "--format", format)
					}
					start := time.Now()
					r = runCLIContext(t, ctx, append(args, "--timeout", "20000")...)
					if time.Since(start) > 10*time.Second {
						t.Errorf("at request %d: it took %v", at, time.Since(start))
					}
					if at > 0 && ctx.Err() == nil {
						t.Fatalf("request %d did not come, so nothing was interrupted: %v", at, r.err)
					}
					r.stdout = strings.ReplaceAll(r.stdout, p.port, "1") // and it is still JSON
					p.mu.Lock()
					defer p.mu.Unlock()
					return r, p.requests
				}
				whole, requests := run(0, true)
				if code := exitCode(whole.err); code > codeFindings || requests == 0 {
					t.Fatalf("without an interrupt: %v, %d requests", whole.err, requests)
				}
				for at := 1; at <= requests; at++ {
					for _, answers := range []bool{false, true} {
						r, _ := run(at, answers)
						if exitCode(r.err) == exitCode(whole.err) && r.stdout == whole.stdout {
							continue
						}
						if exitCode(r.err) != codeInterrupted || !errors.Is(r.err, context.Canceled) {
							t.Errorf("at request %d of %d, answered %v: exit code %d, %v", at, requests, answers, exitCode(r.err), r.err)
						}
						if r.stdout == "" {
							continue
						}
						var has map[string]any // an error in JSON is no result
						if err := json.Unmarshal([]byte(r.stdout), &has); err != nil || has["error"] == nil || has["result"] != nil || has["known"] != nil {
							t.Errorf("at request %d of %d, answered %v: a result after an interrupt:\n%s", at, requests, answers, r.stdout)
						}
					}
				}
			})
		}
	}
}

// What an interrupted write says agrees with what the PLC got: nothing was written only when no
// write was sent, and otherwise that it is not known, or that a part can be written.
func TestInterruptedWrite(t *testing.T) {
	for name, command := range map[string][]string{
		"one request":   {"--value", "01"},
		"a bit":         {"--type", "bool", "--bit", "1", "--value", "true"},
		"a string":      {"--type", "string", "--value", "a"}, // its length is read first
		"more requests": {"--value", strings.Repeat("01", 500)},
	} {
		t.Run(name, func(t *testing.T) {
			said := map[string]bool{}
			for at, requests := 0, 1; at <= requests; at++ {
				for _, answers := range []bool{true, false} {
					p := newFakePLC(t)
					ctx, cancel := context.WithCancel(t.Context())
					p.read = func(byte, int, int, int) fakeReply { return fakeReply{data: []byte{20}} }
					p.onRequest = func(n int) bool {
						if n == at {
							cancel()
						}
						return answers || at == 0 || n < at
					}
					r := runCLIContext(t, ctx, append(p.args("write", "--dangerous", "--force"), command...)...)
					cancel()
					p.stop()
					sent := len(p.recordedWrites())
					if at == 0 {
						r.ok(t)
						requests = p.requests
						continue
					}
					if answers && r.err == nil && at == requests {
						continue // the last answer came first
					}
					if exitCode(r.err) != codeInterrupted || r.stdout != "" {
						t.Errorf("at request %d of %d: exit code %d, %v, %q", at, requests, exitCode(r.err), r.err, r.stdout)
						continue
					}
					text := r.err.Error()
					nothing := strings.Contains(text, "nothing was written")
					unknown, part := errors.Is(r.err, client.ErrOutcomeUnknown), strings.Contains(text, "a part of it can be written")
					if nothing && sent > 0 || !nothing && !unknown && !part || !answers && sent > 0 && !unknown {
						t.Errorf("at request %d of %d, answered %v, the PLC has %d writes: %s", at, requests, answers, sent, text)
					}
					said[fmt.Sprint(nothing, unknown)] = true
				}
			}
			if !said["true false"] || !said["false true"] {
				t.Errorf("%v", said)
			}
		})
	}
}

// An interrupt while a long value waits for the time of its next request: a part is written.
func TestInterruptedWriteBetweenItsRequests(t *testing.T) {
	p := newFakePLC(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.onRequest = func(n int) bool {
		if n == 2 { // the first write; the answer has time to arrive
			time.AfterFunc(300*time.Millisecond, cancel)
		}
		return true
	}
	r := runCLIContext(t, ctx, p.args("write", "--dangerous", "--force", "--value", strings.Repeat("01", 500), "--rate-limit-ms", "60000")...)
	wantInterrupted(t, r)
	if sent := len(p.recordedWrites()); sent != 1 || !strings.Contains(r.err.Error(), "a part of it can be written") && !errors.Is(r.err, client.ErrOutcomeUnknown) {
		t.Errorf("%d writes: %v", sent, r.err)
	}
	t.Log(r.err)
}

// Ctrl-C at the question of write ends it, and nobody has to press Enter first.
func TestInterruptedWritePrompt(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = r.Close(), w.Close() })
	stdin := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = stdin })
	p := newFakePLC(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	time.AfterFunc(50*time.Millisecond, cancel)
	help := time.AfterFunc(5*time.Second, func() { _, _ = w.WriteString("\n") })
	defer help.Stop()
	got := runCLIContext(t, ctx, p.args("write", "--dangerous", "--value", "01")...)
	wantInterrupted(t, got)
	if !strings.Contains(got.err.Error(), "nothing was written") || p.dialCount() != 0 {
		t.Errorf("%v, %d connections", got.err, p.dialCount())
	}
}
