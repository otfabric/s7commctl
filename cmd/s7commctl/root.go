// SPDX-License-Identifier: MIT

package s7commctl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/otfabric/s7commctl/internal/app/output"
	"github.com/otfabric/s7commctl/internal/buildinfo"
)

// SetBuildInfo sets version metadata (normally from main via -ldflags on main.version, main.tag, main.commit, main.buildDate).
func SetBuildInfo(version, tag, commit, buildDate string) {
	buildinfo.Set(version, tag, commit, buildDate)
}

var rootCmd = &cobra.Command{
	Use:   "s7commctl",
	Short: "Siemens S7 protocol communication tool",
	Long:  `s7commctl is a professional tool for communicating with Siemens S7 PLCs using the S7comm protocol over ISO-on-TCP (RFC1006).`,
	// Do not print usage on runtime/execution failures (e.g. short-read, EOF, timeout).
	// Usage is only appropriate for invalid flags or missing required args.
	SilenceUsage: true,
	// Execute prints the error, once and with errorText. Cobra would print it as it is.
	SilenceErrors: true,
}

// versionJSON is the --json flag of version.
var versionJSON bool

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print version information",
	Long: `Print the version of s7commctl on one line: version, tag, commit, build date, the OT
Fabric libraries it is built with (go-s7comm), Go version and platform. --json, or
S7COMMCTL_FORMAT=json, prints it as one JSON object.`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, _ []string) {
		info := buildinfo.Get("s7commctl")
		line := info.String()
		if versionJSON || strings.EqualFold(strings.TrimSpace(os.Getenv("S7COMMCTL_FORMAT")), "json") {
			line = info.JSON()
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), line)
	},
}

func init() {
	versionCmd.Flags().BoolVar(&versionJSON, "json", false, "Print the version as one JSON object")
	rootCmd.AddCommand(versionCmd)
}

// Execute runs the CLI until it finishes or SIGINT or SIGTERM cancels it. A second signal ends
// the process at once: a command can wait for something that no context ends, such as a stdout
// that nobody reads.
func Execute() {
	// First of all: a signal before this ends the process by itself.
	// Nothing gives the signals back: one that comes after the command has done its work must
	// not end the process as if it had not.
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	execute(signals, os.Exit)
}

// execute is Execute with these signals. exit ends the process, and does not return.
func execute(signals <-chan os.Signal, exit func(code int)) {
	ctx, cancel := context.WithCancel(context.Background())
	end := func(err error) {
		printError(ctx, os.Stderr, err)
		exit(exitCode(err))
	}
	var work work
	go work.watch(signals, cancel, end)
	registerCompletions(rootCmd)
	err := rootCmd.ExecuteContext(ctx)
	work.finish()
	if err != nil {
		end(err)
	}
}

// endsItself is set by a command that ends within a bound after one signal, whatever hangs.
var endsItself atomic.Bool

// signalMeanwhile is what somebody has to know when a second signal ends the command now.
var signalMeanwhile atomic.Pointer[string]

// work is what a command does, and either it is done or a second signal ends it.
type work struct{ over atomic.Bool }

// finish says that the work is done. When a second signal was first, it does not return: the
// process ends.
func (w *work) finish() {
	if w.over.Swap(true) {
		select {}
	}
}

// sameSignal is how long a second signal waits for the work after the first one. Some programs
// send each signal twice at once, such as timeout of GNU: to the process, and to its group. That
// must not cut off the end of a command that one signal ends well.
const sameSignal = time.Second

// watch calls cancel for the first signal, and end for the second one when the work is not done
// and the command does not end itself.
func (w *work) watch(signals <-chan os.Signal, cancel func(), end func(error)) {
	<-signals
	first := time.Now()
	cancel()
	for range signals {
		time.Sleep(sameSignal - time.Since(first))
		if endsItself.Load() || w.over.Swap(true) {
			continue
		}
		text := "ended by a second signal"
		if more := signalMeanwhile.Load(); more != nil {
			text += "; " + *more
		}
		end(&ExitError{Code: codeInterrupted, Err: errors.New(text)})
		return
	}
}

// lateError is an error after which the process has to end soon, also when nobody takes its
// message.
type lateError struct{ error }

func (e *lateError) Unwrap() error { return e.error }

// printError prints err once. It waits until stderr takes it, but not for long after a
// signal or for a [lateError].
func printError(ctx context.Context, w io.Writer, err error) {
	printed := make(chan struct{})
	go func() {
		defer close(printed)
		_, _ = fmt.Fprintln(w, "Error:", errorText(err))
	}()
	if _, late := errors.AsType[*lateError](err); !late {
		select {
		case <-printed:
			return
		case <-ctx.Done():
		}
	}
	select {
	case <-printed:
	case <-time.After(serveErrorEnd):
	}
}

// errorText is the text of an error for a terminal. It can have the name of a file, or text
// of a file or a device, with control characters and line ends in it. Only the line ends
// between joined errors stay, and those of the commands that cobra suggests.
func errorText(err error) string {
	if _, ours := errors.AsType[*ExitError](err); !ours { // as in exitCode: it is of cobra
		text, suggested := cutSuggestions(err.Error())
		if suggested != "" {
			return output.Printable(text) + suggested
		}
	}
	return joinedText(err)
}

// fmtWrappers are the types of the errors of fmt.Errorf, which have the text of each error that
// they wrap in their own. Another type can wrap an error that its text does not show.
var fmtWrappers = []reflect.Type{reflect.TypeOf(fmt.Errorf("%w", io.EOF)), reflect.TypeOf(fmt.Errorf("%w%w", io.EOF, io.EOF))}

// joinedText keeps a line end only where the errors themselves say that it is between joined
// ones. A name can have the text of an error in it, so a place that is not certain has none.
func joinedText(err error) string {
	text := err.Error()
	var inner []error
	switch e := err.(type) {
	case interface{ Unwrap() error }:
		inner = []error{e.Unwrap()}
	case interface{ Unwrap() []error }:
		inner = e.Unwrap()
	}
	inner = slices.DeleteFunc(slices.Clone(inner), func(e error) bool { return e == nil })
	var texts, lines []string
	for _, e := range inner {
		texts, lines = append(texts, e.Error()), append(lines, joinedText(e))
	}
	if len(inner) > 0 && text == strings.Join(texts, "\n") { // joined, or one with nothing added
		return strings.Join(lines, "\n")
	}
	if !slices.Contains(fmtWrappers, reflect.TypeOf(err)) {
		return output.Printable(text)
	}
	// The text of a wrapped error is in this one. When it is there once, that is its place.
	type place struct{ start, end, inner int }
	var places []place
	for i, t := range texts {
		if !strings.Contains(lines[i], "\n") {
			continue // no line end to keep
		}
		start := strings.Index(text, t)
		if start < 0 || start != strings.LastIndex(text, t) {
			return output.Printable(text)
		}
		places = append(places, place{start, start + len(t), i})
	}
	slices.SortFunc(places, func(a, b place) int { return a.start - b.start })
	var b strings.Builder
	end := 0
	for _, p := range places {
		b.WriteString(output.Printable(text[end:p.start]) + lines[p.inner])
		end = p.end
	}
	return b.String() + output.Printable(text[end:])
}

// cutSuggestions cuts the commands that cobra suggests from its error for an unknown one. The
// name of a file can have the same text in it, so each line has to be a command.
func cutSuggestions(text string) (before, suggested string) {
	const title = "\n\nDid you mean this?\n"
	before, suggested, ok := strings.Cut(text, title)
	if !ok || !strings.HasPrefix(before, `unknown command "`) {
		return text, ""
	}
	for line := range strings.Lines(suggested) {
		if !slices.ContainsFunc(rootCmd.Commands(), func(c *cobra.Command) bool { return line == "\t"+c.Name()+"\n" }) {
			return text, ""
		}
	}
	return before, title + suggested
}
