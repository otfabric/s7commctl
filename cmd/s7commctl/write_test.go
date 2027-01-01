// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/wire"
	"github.com/otfabric/s7commctl/internal/socks5test"
)

// An error of a value in several requests: the library has no word for what came before it.
func TestFailedWriteText(t *testing.T) {
	const (
		advice   = "do not repeat it automatically: read the value back, which shows what it is now, not whether this write was carried out"
		part     = "the value needs more than one request, and a part of it can be written; "
		unusable = "outcome unknown: the write request was sent, and no answer says what became of it; "
	)
	for _, test := range []struct {
		err  error
		one  bool
		want string
	}{
		{context.Canceled, true, "write failed: context canceled; nothing was written"},
		{context.Canceled, false, "write failed: context canceled; the value needs more than one request, and a part of it can be written: read it back"},
		{fmt.Errorf("%w: %w", context.Canceled, client.ErrOutcomeUnknown), true, "write failed: context canceled: " + client.ErrOutcomeUnknown.Error() + "; " + advice},
		{fmt.Errorf("%w: %w", context.Canceled, client.ErrOutcomeUnknown), false, "write failed: context canceled: " + client.ErrOutcomeUnknown.Error() + "; " + part + advice},
		{context.DeadlineExceeded, false, "write failed: context deadline exceeded; the value needs more than one request, and a part of it can be written: read it back"},
		{client.ErrNotConnected, true, "write failed: not connected; nothing was written"},
		{wire.ReturnCodeError(wire.RetCodeAccessFault), true, "write failed: access denied"},
		{wire.NewS7Error(0x81, 4), true, "write failed: " + wire.NewS7Error(0x81, 4).Error()},
		{client.ErrProtocolFailure, true, "write failed: protocol failure; " + unusable + advice},
		{client.ErrProtocolFailure, false, "write failed: protocol failure; " + unusable + part + advice},
		{errors.Join(client.ErrProtocolFailure, wire.NewS7Error(0x81, 4)), true, "write failed: protocol failure\n" + wire.NewS7Error(0x81, 4).Error() + "; " + unusable + advice},
		{wire.ParseWriteVarResponse([]byte{wire.FuncWriteVar, 1}, nil), true, "write failed: write response: 0 item codes for 1 items; " + unusable + advice},
		{errors.New("something new"), true, "write failed: something new; " + unusable + advice},
		{&client.ValidationError{Message: "no such address"}, false, "write failed: no such address"},
	} {
		before := ExitRuntime(fmt.Errorf("write failed: %w", test.err))
		if got := failedWrite(before, test.one); got.Error() != test.want || exitCode(got) != exitCode(before) || !errors.Is(got, test.err) {
			t.Errorf("%d, %v; want %q", exitCode(got), got, test.want)
		}
	}
}

func TestConfirmWrite(t *testing.T) {
	if !confirmWrite(strings.NewReader("yes\n"), io.Discard) {
		t.Fatal("expected yes confirmation")
	}
	if confirmWrite(strings.NewReader("no\n"), io.Discard) {
		t.Fatal("expected no confirmation to fail")
	}
}

// A value that the PLC refuses at a later request is in it up to there, and the error says so.
// The most that one request carries of it is exactly what the library sends in one.
func TestRefusedWriteInParts(t *testing.T) {
	const most = 240 - wire.WriteVarRequestOverhead // the PDU of the simulated PLC
	for _, test := range []struct{ size, refused, writes int }{
		{most, 1, 1}, {most + 1, 1, 1}, {most + 1, 2, 2}, {most + 2, 2, 2}, {700, 2, 2}, {most, 0, 1}, {most + 1, 0, 2},
	} {
		p := newFakePLC(t)
		p.onRequest = func(n int) bool { // 1 is the setup, and the write n is the request n+1
			if n == test.refused {
				p.writeRet = wire.RetCodeAccessFault // for the next one
			}
			return true
		}
		r := runCLI(t, p.args("write", "--dangerous", "--force", "--value", strings.Repeat("01", test.size))...)
		if got := len(p.recordedWrites()); got != test.writes {
			t.Errorf("%+v: %d writes", test, got)
		}
		if test.refused == 0 {
			r.ok(t)
			continue
		}
		r.exits(t, 6, "write failed: access denied")
		if part := strings.Contains(r.err.Error(), "; the value needs more than one request, and a part of it can be written: read it back"); part != (test.size > most) {
			t.Errorf("%+v: %v", test, r.err)
		}
	}
}

// The PLC has the value, and its answer cannot be used: the error says that it is not known. With
// a clear refusal it does not. Each is the answer to the last request, and for the long value also
// to its first one.
func TestUnusableWriteAnswer(t *testing.T) {
	answers := map[string]func(resp []byte) []byte{
		"wrong reference": func(b []byte) []byte { b[4] ^= 0x55; return b },
		"one byte short":  func(b []byte) []byte { return b[:len(b)-1] },
		"cut header":      func(b []byte) []byte { return b[:2] },
		"wrong type":      func(b []byte) []byte { b[1] = byte(wire.ROSCTRUserdata); return b[:10] },
		"no item code":    func(b []byte) []byte { b[9] = 0; return b[:len(b)-1] },
		"item code 0":     func(b []byte) []byte { b[len(b)-1] = 0; return b },
		"two item codes":  func(b []byte) []byte { b[9], b[13] = 2, 2; return append(b, wire.RetCodeSuccess) },
		"refused":         func(b []byte) []byte { b[10], b[11] = 0x81, 0x04; return b },
	}
	for name, test := range map[string]struct {
		args []string
		at   int
	}{
		"raw":          {[]string{"--value", "01"}, 2},
		"bool":         {[]string{"--type", "bool", "--bit", "1", "--value", "true"}, 2},
		"string":       {[]string{"--type", "string", "--value", "a"}, 3}, // its length is read first
		"long, first":  {[]string{"--value", strings.Repeat("01", 300)}, 2},
		"long, second": {[]string{"--value", strings.Repeat("01", 300)}, 3},
	} {
		for answer, change := range answers {
			t.Run(name+"/"+answer, func(t *testing.T) {
				p := newFakePLC(t)
				p.read = func(byte, int, int, int) fakeReply { return fakeReply{data: []byte{20}} }
				p.onRequest = func(int) bool { return true }
				p.mangle = func(n int, resp []byte) []byte {
					if n == test.at {
						return change(resp)
					}
					return resp
				}
				r := runCLI(t, append(p.args("write", "--dangerous", "--force"), test.args...)...)
				r.exits(t, 6, "write failed: ")
				if len(p.recordedWrites()) == 0 {
					t.Error("the PLC has no write")
				}
				part := ""
				if strings.HasPrefix(name, "long") { // the PLC can have the requests before
					part = "the value needs more than one request, and a part of it can be written; "
				}
				unknown := strings.HasSuffix(r.err.Error(), ": "+client.ErrOutcomeUnknown.Error()+"; "+part+unknownAdvice)
				if unknown != (answer != "refused") {
					t.Error(r.err)
				}
			})
		}
	}
}

// answerLater is a stdin on which nobody answers. It is read only after the question.
type answerLater struct{ read func() }

func (a answerLater) Read([]byte) (int, error) { a.read(); select {} }

// takesNothing is a stderr that nobody reads.
type takesNothing struct{ write func() }

func (o takesNothing) Write([]byte) (int, error) { o.write(); select {} }

// An interrupt while the question is not even printed: the line end for it would not be either.
func TestAskWriteNotAsked(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	yes, err := askWrite(ctx, strings.NewReader("yes\n"), takesNothing{cancel}, "Write? ")
	if yes || !errors.Is(err, context.Canceled) || !strings.HasSuffix(err.Error(), "; nothing was written") {
		t.Errorf("%v, %v", yes, err)
	}
}

// Without a port, read and write use 102, and say so.
func TestDefaultPort(t *testing.T) {
	p := newFakePLC(t)
	px := socks5test.Start(t)
	px.Forward = func(string) string { return net.JoinHostPort("127.0.0.1", p.port) }
	for _, command := range [][]string{{"read", "--size", "1"}, {"write", "--dangerous", "--force", "--value", "01"}} {
		r := runCLI(t, append(command, "--ip", "192.0.2.1", "--port", "0", "--proxy", px.URL(), "--format", "json")...).ok(t)
		var got struct{ Target struct{ Port int } }
		if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || got.Target.Port != 102 {
			t.Errorf("%v: port %d, %v\n%s", command, got.Target.Port, err, r.stdout)
		}
	}
	for _, asked := range px.Requests() {
		if asked.Port != 102 {
			t.Errorf("%+v", asked)
		}
	}
	if len(px.Requests()) == 0 {
		t.Error("no connection through the proxy")
	}
}

func TestAskWriteInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var out strings.Builder
	yes, err := askWrite(ctx, answerLater{cancel}, &out, "Write? ")
	if yes || !errors.Is(err, context.Canceled) || !strings.HasSuffix(err.Error(), "; nothing was written") || out.String() != "Write? \n" {
		t.Errorf("%v, %v, %q", yes, err, out.String())
	}
}
