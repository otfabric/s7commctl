// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"

	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/server"
	"github.com/otfabric/go-s7comm/twin"
	"github.com/otfabric/go-s7comm/wire"

	"github.com/otfabric/s7commctl/internal/app/output"
)

// serveWaiting is how many lines wait for stdout before others are dropped.
const serveWaiting = 1024

// serveLog prints what happens in serve. A connection and the twin never wait for stdout:
// when that is slow, lines are dropped and counted.
type serveLog struct {
	json    bool
	cancel  context.CancelCauseFunc // ends serve; with an *ExitError, that is how it ends
	waiting chan string
	ending  chan struct{}
	ended   chan error // the first error of stdout, or nil
	dropped atomic.Uint64
}

func newServeLog(asJSON bool, cancel context.CancelCauseFunc) *serveLog {
	return &serveLog{json: asJSON, cancel: cancel, waiting: make(chan string, serveWaiting), ending: make(chan struct{}), ended: make(chan error, 1)}
}

func (l *serveLog) line(e fmt.Stringer) string {
	line := output.Printable(e.String())
	if l.json {
		b, _ := json.Marshal(e)
		line = string(b)
	}
	return line + "\n"
}

func (l *serveLog) add(e fmt.Stringer) {
	select {
	case l.waiting <- l.line(e):
	default:
		l.dropped.Add(1)
	}
}

// write writes first, also when something happened before, and then the lines until end is
// called. After an error it takes them and writes none.
func (l *serveLog) write(w io.Writer, first fmt.Stringer) {
	var failed error
	put := func(line string) {
		if failed == nil {
			if _, failed = io.WriteString(w, line); failed != nil {
				l.cancel(failed)
			}
		}
	}
	put(l.line(first))
	for {
		select {
		case line := <-l.waiting:
			put(line)
		case <-l.ending:
			for len(l.waiting) > 0 { // nothing else takes one
				put(<-l.waiting)
			}
			l.ended <- failed
			return
		}
	}
}

// end waits for at most d until the lines are written, and says how many are missing: those
// that it dropped, and other ones that never came here.
func (l *serveLog) end(stderr io.Writer, other uint64, d time.Duration) error {
	close(l.ending)
	var err error
	select {
	case err = <-l.ended:
	case <-time.After(d):
		err = errors.New("nothing takes the last lines")
	}
	if n := l.dropped.Load() + other; n > 0 {
		_, _ = fmt.Fprintf(stderr, "warning: %d events were not printed\n", n)
	}
	return exitOutput(err)
}

// servedRecord is the first line: the simulated controller is there, and what it has.
type servedRecord struct {
	Timestamp  string       `json:"timestamp"`
	Event      string       `json:"event"`
	Address    string       `json:"address"`
	Simulated  bool         `json:"simulated"`
	DataBlocks int          `json:"data_blocks"`
	Areas      []string     `json:"areas"`
	Omitted    []servedPart `json:"omitted"`
	Limited    []servedPart `json:"limited"`
	Zeroed     []servedPart `json:"zeroed"`
	Assumed    []servedPart `json:"assumed"`
}

// servedPart is a part of the project that is not there, or not as the project has it.
type servedPart struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// newServed has what the twin says about itself, and nothing of where it listens.
func newServed(blocks int, t *twin.Twin) *servedRecord {
	r := &servedRecord{Event: "Listening", Simulated: true, DataBlocks: blocks, Areas: []string{},
		Omitted: []servedPart{}, Limited: []servedPart{}, Zeroed: []servedPart{}, Assumed: []servedPart{}}
	for _, a := range []server.Area{server.AreaInputs, server.AreaOutputs, server.AreaMerkers, server.AreaTimers, server.AreaCounters} {
		if _, err := t.Server().Read(a, 0, 0, 1); err == nil {
			r.Areas = append(r.Areas, a.String())
		}
	}
	has := t.Report()
	for _, o := range has.Omitted {
		r.Omitted = append(r.Omitted, servedPart{o.Name, o.Why})
	}
	for _, o := range has.Limited {
		r.Limited = append(r.Limited, servedPart{o.Name, o.Why})
	}
	for _, u := range has.Unused {
		r.Zeroed = append(r.Zeroed, servedPart{strings.TrimSuffix(u.Block+"."+u.Path, "."), u.Why})
	}
	for _, o := range has.Assumed {
		r.Assumed = append(r.Assumed, servedPart{o.Name, o.Why})
	}
	return r
}

// report prints what the simulated controller does not have of the project.
func (r *servedRecord) report(w io.Writer) {
	for _, l := range []struct {
		what  string
		parts []servedPart
	}{{"not in the simulated controller", r.Omitted}, {"only partly in the simulated controller", r.Limited}, {"start value not understood, so it is zero", r.Zeroed}} {
		for _, p := range l.parts {
			_, _ = fmt.Fprintf(w, "%s: %s: %s\n", l.what, output.Printable(p.Name), output.Printable(p.Reason))
		}
	}
	if n := len(r.Assumed); n > 0 {
		_, _ = fmt.Fprintf(w, "the files do not say whether the values of %d data block(s) are retentive: a simulated restart gives them their start values\n", n)
	}
}

func (r *servedRecord) String() string {
	areas := ""
	if len(r.Areas) > 0 {
		areas = ", areas " + strings.Join(r.Areas, " ")
	}
	return fmt.Sprintf("listening on %s: a simulated controller with %d data block(s)%s. It is no PLC and not PLCSIM, and runs no PLC program", r.Address, r.DataBlocks, areas)
}

// serveRecord is something that happened.
type serveRecord struct {
	Timestamp  string `json:"timestamp"`
	Event      string `json:"event"`
	Connection uint64 `json:"connection,omitempty"`
	Remote     string `json:"remote,omitempty"`
	Count      int    `json:"count,omitempty"`    // of connections, when it is more than one
	Function   string `json:"function,omitempty"` // of the request
	Address    string `json:"address,omitempty"`  // of the item
	Size       int    `json:"size,omitempty"`     // of the item, in bytes
	Elapsed    string `json:"elapsed,omitempty"`  // since the start, or the last simulated restart
	Fault      string `json:"fault,omitempty"`
	Task       string `json:"task,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

func (r *serveRecord) String() string {
	s := r.Timestamp + " " + r.Event
	if r.Connection > 0 {
		s += fmt.Sprintf(" #%d", r.Connection)
	}
	for _, part := range []struct{ name, value string }{{"", r.Remote}, {"", r.Function}, {"", r.Address}, {"at ", r.Elapsed}, {"task ", r.Task}} {
		if part.value != "" {
			s += " " + part.name + part.value
		}
	}
	if r.Size > 0 {
		s += fmt.Sprintf(" (%d bytes)", r.Size)
	}
	if r.Count > 0 {
		s += fmt.Sprintf(" (%d connections)", r.Count)
	}
	if r.Fault != "" {
		s += fmt.Sprintf(" %q", r.Fault)
	}
	if r.Reason != "" {
		s += ": " + r.Reason
	}
	return s
}

func timestamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

var connectionEvents = map[server.ConnState]string{server.ConnRefused: "ConnectionRefused", server.ConnOpened: "ConnectionOpened", server.ConnClosed: "ConnectionClosed"}

func (l *serveLog) connection(e server.ConnectionEvent) {
	r := &serveRecord{Timestamp: timestamp(), Event: connectionEvents[e.State], Connection: e.Peer.Conn, Remote: e.Peer.Remote.String()}
	if e.Count > 1 {
		r.Count = e.Count
	}
	if e.Err != nil {
		r.Reason = e.Err.Error()
	}
	l.add(r)
}

// request prints what the simulated controller refused. A fault of the scenario is an event
// of the twin, which has its name.
func (l *serveLog) request(e server.RequestEvent) {
	r := &serveRecord{Timestamp: timestamp(), Connection: e.Conn, Remote: e.Remote.String(), Function: wire.FunctionCodeString(e.Function)}
	if e.Userdata {
		r.Function = fmt.Sprintf("user data group %d function %d", e.Group, e.Subfunction)
	}
	switch e.Outcome {
	case server.OutcomeItemRefused:
		r.Event, r.Address, r.Size, r.Reason = "ItemRefused", itemAddress(e.Item), e.Item.Size, fmt.Sprintf("0x%02X %s", e.Code, wire.ItemReturnCodeString(e.Code))
	case server.OutcomeNotServed, server.OutcomeMalformed, server.OutcomeTooLarge, server.OutcomeNoData:
		r.Event, r.Reason = "RequestRefused", e.Outcome.String()
	default:
		return
	}
	l.add(r)
}

func itemAddress(i server.Item) string {
	area, start := model.Area(i.Area), i.Start
	if wire.IsElementArea(byte(i.Area)) {
		start /= wire.ElementAreaBytes
	}
	if i.Bit >= 0 {
		return formatBitAddress(area, i.DB, start, i.Bit)
	}
	return formatWriteAddress(area, i.DB, start)
}

// twin prints an event of the twin. Without the signals of its scenario the values stand
// still, and a client that is tested with them would not know: serve ends then.
func (l *serveLog) twin(e twin.Event) {
	r := &serveRecord{Timestamp: timestamp(), Event: e.Kind.String(), Connection: e.Conn, Elapsed: e.Time.String(), Fault: e.Fault, Task: e.Task, Reason: e.Text}
	if e.Err != nil {
		r.Reason += ": " + e.Err.Error()
	}
	l.add(r)
	if e.Kind == twin.TaskFailed {
		l.cancel(&ExitError{Code: codeInternal, Err: fmt.Errorf("the scenario stopped: %w", e.Err)})
	}
}
