// SPDX-License-Identifier: MIT

//go:build interop

package interop

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The clients of s7comm-interop v0.11.0, by digest. python-snap7 3.9.1 is written in Python
// and has nothing of the library Snap7 in it, but its API and its history are Snap7's: these
// are two implementations, and not two views of S7comm that know nothing of each other.
// Neither shares code with go-s7comm. None of this is a controller: a real one can differ from
// what all three agree on.
var clients = map[string]string{
	"python-snap7": "ghcr.io/otfabric/s7comm-interop-python@sha256:f60430b735d4814f32ccc7a6ecfee03917aef313ad5f1f425c9b98788d18dbc2",
	"Snap7":        "ghcr.io/otfabric/s7comm-interop-native@sha256:37b0040d9461d2cc5436f459555dfff64d17044aea31f60929af5aaac5fd820f",
}

// docker runs docker, and returns what it prints to stdout.
func docker(t *testing.T, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("docker %s: %w\n%s", strings.Join(args, " "), err, &stderr)
	}
	return strings.TrimSpace(stdout.String()), err
}

// must is docker without an error: no image and no Docker is a failure, and not a skipped test.
func must(t *testing.T, args ...string) string {
	t.Helper()
	out, err := docker(t, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var confined = []string{"run", "--rm", "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges"}

// shared returns a directory with files that a container can read, which runs as another user:
// what a umask takes away is given back.
func shared(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	err := os.Chmod(dir, 0o755)
	for name, b := range files {
		file := filepath.Join(dir, name)
		err = errors.Join(err, os.WriteFile(file, b, 0o644), os.Chmod(file, 0o644))
	}
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// served is serve in a container: its address in the network of Docker, and its output.
type served struct {
	address        string
	stdout, stderr bytes.Buffer // complete after end
	end            func() error
}

// serve starts serve in the image.
func serve(t *testing.T) *served {
	t.Helper()
	image := os.Getenv("S7COMMCTL_IMAGE")
	if image == "" {
		t.Fatal("S7COMMCTL_IMAGE is not set; run make interop")
	}
	files := map[string][]byte{}
	for name, from := range map[string]string{"Drive.xml": "../e2e/testdata/drive", "manifest.json": "../e2e/testdata/drive", "scenario.json": "testdata"} {
		b, err := os.ReadFile(filepath.Join(from, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = b
	}
	name := fmt.Sprintf("s7commctl-interop-%d-%d", os.Getpid(), time.Now().UnixNano())
	s := new(served)
	cmd := exec.Command("docker", slices.Concat(confined, []string{"--name", name, "-v", shared(t, files) + ":/plc:ro", image,
		"serve", "--project", "/plc/Drive.xml", "--manifest", "/plc/manifest.json", "--scenario", "/plc/scenario.json", "--insecure-allow-any-client"})...)
	cmd.Stdout, cmd.Stderr = &s.stdout, &s.stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s.end = sync.OnceValue(func() error {
		_, err := docker(t, "stop", name)
		return errors.Join(err, cmd.Wait())
	})
	t.Cleanup(func() {
		if err := s.end(); err != nil {
			t.Errorf("the end of serve: %v\n%s\n%s", err, &s.stdout, &s.stderr)
		}
	})
	for try := 0; ; try++ { // the container is there a moment after docker run
		_, err := docker(t, "exec", name, "/s7commctl", "serve", "--check", "--timeout", "30000")
		if err == nil {
			break
		}
		if try == 50 {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	s.address = must(t, "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", name)
	return s
}

// step is one operation of a client, and seen what it reports of it.
type step map[string]any

type seen struct {
	Outcome, BytesHex, Error string
}

func access(operation string, offset int, more step) step {
	s := step{"operation": operation, "area": step{"type": "db", "number": 20}, "offset": offset}
	for k, v := range more {
		s[k] = v
	}
	return s
}

func read(offset, length int) step { return access("read", offset, step{"length": length}) }

func write(operation string, offset int, hex string) step {
	return access(operation, offset, step{"data": step{"hex": hex}})
}

// runClient lets the client of an image do the steps with one connection. The format is that of
// the compiled fixtures of s7comm-interop, contract 1.2, which reports and judges nothing.
func runClient(t *testing.T, image, address string, steps []step) []seen {
	t.Helper()
	b, err := json.Marshal(step{
		"format": "snap-interop-compiled-fixture", "formatVersion": "1.0.0",
		"fixture": step{"id": "serve", "revision": 1}, "server": step{"rack": 0, "slot": 1, "pduSize": 480},
		"areas": []step{{"type": "db", "number": 20, "size": 1, "access": "read-write", "dataBase64": "AA=="}}, "expectations": steps,
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := docker(t, slices.Concat(confined, []string{"-v", shared(t, map[string][]byte{"steps.json": b}) + ":/fixtures:ro", image,
		"client", "run-fixture", "--host", address, "--port", "1102", "--fixture", "/fixtures/steps.json"})...)
	var doc struct {
		Outcome, Error string
		Result         struct{ Steps []seen }
	}
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil || err != nil || doc.Outcome != "success" || len(doc.Result.Steps) != len(steps) {
		t.Fatalf("%v, %v: %s %s\n%s", err, jsonErr, doc.Outcome, doc.Error, out)
	}
	return doc.Result.Steps
}

// TestClients lets each client read, write, meet two faults of a scenario, and read values that
// change together.
func TestClients(t *testing.T) {
	for name, image := range clients {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			must(t, "pull", "-q", image)
			t.Log(must(t, append(confined, image, "version")...))
			server := serve(t)

			// Enable is at byte 4. The scenario refuses the first write to it, and the connection
			// stays. Snap7 has no name for the code 0x03 and calls it refused.
			got := runClient(t, image, server.address, []step{write("rejected-write", 4, "01"), read(4, 1), write("write", 4, "01"), read(4, 1)})
			if got[0].Outcome != "write-protected" && got[0].Outcome != "refused" {
				t.Errorf("a write that the scenario refuses: %+v", got[0])
			}
			if got[1] != (seen{"success", "00", ""}) || got[2].Outcome != "success" || got[3] != (seen{"success", "01", ""}) {
				t.Errorf("after it: %+v", got[1:])
			}

			// The scenario ends each connection when it reads the marker.
			got = runClient(t, image, server.address, []step{read(4, 1), read(10, 4), {"operation": "reconnect"}, read(4, 1)})
			if got[0] != (seen{"success", "01", ""}) || got[1].Outcome == "success" || got[1].BytesHex != "" {
				t.Errorf("an ended connection: %+v", got[:2])
			}
			t.Logf("the client reports the ended connection as %+v", got[1])
			if got[2].Outcome != "success" || got[3] != (seen{"success", "01", ""}) {
				t.Errorf("the connection after it: %+v", got[2:])
			}

			// The scenario sets Setpoint, a Real at 0, and Hours, a DInt at 6, at one moment, and
			// one request reads both.
			reads := slices.Repeat([]step{read(0, 10)}, 100)
			changes, last := 0, int32(-1)
			for end := time.Now().Add(time.Minute); changes < 10; {
				if time.Now().After(end) {
					t.Fatalf("%d values in a minute", changes)
				}
				for i, g := range runClient(t, image, server.address, reads) {
					b, err := hex.DecodeString(g.BytesHex)
					if err != nil || g.Outcome != "success" || len(b) != 10 {
						t.Fatalf("read %d: %+v", i, g)
					}
					setpoint, hours := math.Float32frombits(binary.BigEndian.Uint32(b)), int32(binary.BigEndian.Uint32(b[6:]))
					if float32(hours) != 2*setpoint || hours < last || b[4] != 1 {
						t.Fatalf("read %d: hours %d after %d, setpoint %g, enable %d", i, hours, last, setpoint, b[4])
					}
					if hours > last {
						changes, last = changes+1, hours
					}
				}
			}
			t.Logf("%d different values, the last one %d", changes, last)

			if err := server.end(); err != nil {
				t.Error(err)
			}
			output := server.stdout.String()
			for _, fault := range []string{`"not now": refuse`, `"line cut": disconnect`} {
				happened := regexp.MustCompile(" FaultHappened (#[0-9]+) .* "+fault).FindAllStringSubmatch(output, -1)
				if len(happened) != 1 {
					t.Errorf("%s happened %d times, want once:\n%s", fault, len(happened), output)
					continue
				}
				// serve ended the connection, and the client did not give up in a silent one.
				closed := " ConnectionClosed " + happened[0][1] + " .*: s7 server: disconnected by the application\n"
				if regexp.MustCompile(closed).MatchString(output) != strings.Contains(fault, "disconnect") {
					t.Errorf("%s, and the end of connection %s:\n%s", fault, happened[0][1], output)
				}
			}
		})
	}
}
