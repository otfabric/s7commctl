// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/otfabric/go-s7comm/client"
	"github.com/otfabric/go-s7comm/wire"
)

// An error of a value in several requests: the library has no word for what came before it.
func TestFailedWriteText(t *testing.T) {
	for _, test := range []struct {
		err  error
		one  bool
		want string
	}{
		{context.Canceled, true, "write failed: context canceled; nothing was written"},
		{context.Canceled, false, "write failed: context canceled; the value needs more than one request, and a part of it can be written: read it back"},
		{fmt.Errorf("%w: %w", context.Canceled, client.ErrOutcomeUnknown), true, "write failed: context canceled: " + client.ErrOutcomeUnknown.Error()},
		{context.DeadlineExceeded, false, "write failed: context deadline exceeded; the value needs more than one request, and a part of it can be written: read it back"},
		{client.ErrNotConnected, true, "write failed: " + client.ErrNotConnected.Error()},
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

// answerLater is a stdin on which nobody answers. It is read only after the question.
type answerLater struct{ read func() }

func (a answerLater) Read([]byte) (int, error) { a.read(); select {} }

func TestAskWriteInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var out strings.Builder
	yes, err := askWrite(ctx, answerLater{cancel}, &out, "Write? ")
	if yes || !errors.Is(err, context.Canceled) || !strings.HasSuffix(err.Error(), "; nothing was written") || out.String() != "Write? \n" {
		t.Errorf("%v, %v, %q", yes, err, out.String())
	}
}
