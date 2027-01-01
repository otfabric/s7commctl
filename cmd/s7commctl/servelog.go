// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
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

// serveWaitingBytes is how long those lines are together at most. Each line about a fault has
// its name, and a scenario can have one of almost 1 MiB.
const serveWaitingBytes = 8 << 20

// serveLog prints what happens in serve. A connection and the twin never wait for stdout:
// when that is slow, lines are dropped and counted.
type serveLog struct {
	json    bool
	cancel  context.CancelCauseFunc // ends serve; with an *ExitError, that is how it ends
	waiting chan string
	ending  chan struct{}
	ended   chan error   // the first error of stdout, or nil
	bytes   atomic.Int64 // of the lines that wait

	// Each line is one of these in the end, or it is not written yet.
	full, taken, written, failed atomic.Uint64
}

func newServeLog(asJSON bool) *serveLog {
	return &serveLog{json: asJSON, cancel: func(error) {}, waiting: make(chan string, serveWaiting), ending: make(chan struct{}), ended: make(chan error, 1)}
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
	line := l.line(e)
	size := int64(len(line))
	if l.bytes.Add(size) <= serveWaitingBytes {
		select {
		case l.waiting <- line:
			l.taken.Add(1)
			return
		default:
		}
	}
	l.bytes.Add(-size)
	l.full.Add(1)
}

// start writes first, also when something happened before, and then the lines until end is
// called.
func (l *serveLog) start(w io.Writer, first fmt.Stringer) {
	l.taken.Add(1)
	go l.write(w, l.line(first))
}

// write takes the lines after an error too, and writes none.
func (l *serveLog) write(w io.Writer, first string) {
	var failed error
	put := func(line string) {
		if failed == nil {
			_, failed = io.WriteString(w, line)
			if failed == nil {
				l.written.Add(1)
				return
			}
			l.cancel(failed)
		}
		l.failed.Add(1)
	}
	waited := func(line string) {
		put(line)
		l.bytes.Add(-int64(len(line)))
	}
	put(first)
	for {
		select {
		case line := <-l.waiting:
			waited(line)
		case <-l.ending:
			for len(l.waiting) > 0 { // nothing else takes one
				waited(<-l.waiting)
			}
			l.ended <- failed
			return
		}
	}
}

// end waits for at most serveOutputEnd until the lines are written. Then it says how many
// are missing and why, with those that the twin dropped and those that came too late.
func (l *serveLog) end(notes *serveNotes, twin, late uint64) error {
	close(l.ending)
	var err error
	select {
	case err = <-l.ended:
	case <-time.After(serveOutputEnd):
		err = errors.New("stdout does not take the last lines")
	}
	failed, written := l.failed.Load(), l.written.Load()
	var why []string
	for _, m := range []struct {
		n    uint64
		what string
	}{{l.full.Load(), "dropped, since stdout was too slow"}, {failed, "after an error of stdout"}, {l.taken.Load() - failed - written, "not written in time at the end"},
		{twin, "dropped by the simulated controller"}, {late, "too late, while it ended"}} {
		if m.n > 0 {
			why = append(why, fmt.Sprintf("%d %s", m.n, m.what))
		}
	}
	if len(why) > 0 {
		notes.print("warning: lines are missing in the output: " + strings.Join(why, "; ") + "\n")
	}
	return exitOutput(err)
}

// serveNotes writes to stderr, and holds nothing when that takes nothing.
type serveNotes struct {
	waiting chan string
	ended   chan struct{}
}

func newServeNotes(w io.Writer) *serveNotes {
	n := &serveNotes{waiting: make(chan string, 8), ended: make(chan struct{})} // serve prints fewer texts
	go func() {
		defer close(n.ended)
		for text := range n.waiting {
			_, _ = io.WriteString(w, text)
		}
	}()
	return n
}

func (n *serveNotes) print(text string) { n.waiting <- text }

// end waits until all is written, and after hurry for at most serveNotesEnd.
func (n *serveNotes) end(hurry <-chan struct{}) {
	close(n.waiting)
	select {
	case <-n.ended:
		return
	case <-hurry:
	}
	select {
	case <-n.ended:
	case <-time.After(serveNotesEnd):
	}
}

// servedRecord is the first line: the simulated controller is there, and what it has.
type servedRecord struct {
	Timestamp  string       `json:"timestamp"`
	Event      string       `json:"event"`
	Address    string       `json:"address"`
	Simulated  bool         `json:"simulated"`
	DataBlocks int          `json:"data_blocks"`
	OfProject  int          `json:"project_data_blocks"`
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

// areasOf returns the areas outside the data blocks that t has.
func areasOf(t *twin.Twin) []string {
	areas := []string{}
	for _, a := range []server.Area{server.AreaInputs, server.AreaOutputs, server.AreaMerkers, server.AreaTimers, server.AreaCounters} {
		if _, err := t.Server().Read(a, 0, 0, 1); err == nil {
			areas = append(areas, a.String())
		}
	}
	return areas
}

// newServed is the first line without the time and the address.
func newServed(p *servedProject, areas []string, t *twin.Twin) *servedRecord {
	r := &servedRecord{Event: "Listening", Simulated: true, DataBlocks: p.blocks, OfProject: p.all, Areas: areas,
		Omitted: []servedPart{}, Limited: []servedPart{}, Zeroed: []servedPart{}, Assumed: []servedPart{}}
	has := t.Report()
	for _, o := range has.Omitted {
		r.Omitted = append(r.Omitted, servedPart{o.Name, o.Why})
	}
	for _, o := range has.Limited {
		r.Limited = append(r.Limited, servedPart{o.Name, o.Why})
	}
	for _, i := range p.notRead {
		reason := fmt.Sprintf("not read: %s, at %v", i.Text, i.Pos)
		_, quoted, _ := strings.Cut(i.Text, " \"")
		name, _ := strconv.QuotedPrefix("\"" + quoted)
		name, _ = strconv.Unquote(name)
		if name == "" && i.In != "" { // a part of something that was read
			r.Limited = append(r.Limited, servedPart{i.In, reason})
		} else {
			r.Omitted = append(r.Omitted, servedPart{name, reason})
		}
	}
	for _, u := range has.Unused {
		r.Zeroed = append(r.Zeroed, servedPart{strings.TrimSuffix(u.Block+"."+u.Path, "."), u.Why})
	}
	for _, o := range has.Assumed {
		r.Assumed = append(r.Assumed, servedPart{o.Name, o.Why})
	}
	return r
}

// report is what the simulated controller does not have of the project, a line for each.
func (r *servedRecord) report() string {
	w := &strings.Builder{}
	for _, l := range []struct {
		what  string
		parts []servedPart
	}{{"not in the simulated controller", r.Omitted}, {"only partly in the simulated controller", r.Limited}, {"start value not understood, so it is zero", r.Zeroed}} {
		for _, p := range l.parts {
			name := p.Name
			if name != "" {
				name += ": "
			}
			_, _ = fmt.Fprintf(w, "%s: %s%s\n", l.what, output.Printable(name), output.Printable(p.Reason))
		}
	}
	if n := len(r.Assumed); n > 0 {
		_, _ = fmt.Fprintf(w, "the files do not say whether the values of %d data block(s) are retentive: a simulated restart gives them their start values\n", n)
	}
	return w.String()
}

func (r *servedRecord) String() string {
	areas, missing := "", ""
	if len(r.Areas) > 0 {
		areas = ", areas " + strings.Join(r.Areas, " ")
	}
	if len(r.Omitted)+len(r.Limited)+len(r.Zeroed) > 0 {
		missing = ". NOT ALL of the project is there, see stderr"
	}
	return fmt.Sprintf("listening on %s: a simulated controller with %d of the %d data block(s) of the project%s%s. It is no PLC and not PLCSIM, and runs no PLC program",
		r.Address, r.DataBlocks, r.OfProject, areas, missing)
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

// oneLine is the text of an error that can be several joined ones.
func oneLine(err error) string {
	return strings.Join(strings.FieldsFunc(err.Error(), func(r rune) bool { return r == '\n' }), ": ")
}

func timestamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

var connectionEvents = map[server.ConnState]string{server.ConnRefused: "ConnectionRefused", server.ConnOpened: "ConnectionOpened", server.ConnClosed: "ConnectionClosed"}

func (l *serveLog) connection(e server.ConnectionEvent) {
	r := &serveRecord{Timestamp: timestamp(), Event: connectionEvents[e.State], Connection: e.Peer.Conn, Remote: e.Peer.Remote.String()}
	if e.Count > 1 {
		r.Count = e.Count
	}
	if e.Err != nil {
		r.Reason = oneLine(e.Err)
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
	case server.OutcomeItemRefused, server.OutcomeItemLate: // late is of a hook, and serve has none yet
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
		r.Reason += ": " + oneLine(e.Err)
	}
	l.add(r)
	if e.Kind == twin.TaskFailed {
		l.cancel(&ExitError{Code: codeInternal, Err: fmt.Errorf("the scenario stopped: %w", e.Err)})
	}
}
