// SPDX-License-Identifier: MIT

//go:build e2e

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// run executes the binary named by S7COMMCTL_E2E_BIN (set by make e2e).
func run(t *testing.T, args ...string) (output string, exitCode int) {
	t.Helper()
	return runEnv(t, nil, args...)
}

// runEnv is run with env ("NAME=value") added to the environment.
func runEnv(t *testing.T, env []string, args ...string) (output string, exitCode int) {
	t.Helper()
	bin := os.Getenv("S7COMMCTL_E2E_BIN")
	if bin == "" {
		t.Fatal("S7COMMCTL_E2E_BIN is not set; run make e2e")
	}
	var out bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out.String(), 0
	case errors.As(err, &exit):
		return out.String(), exit.ExitCode()
	default:
		t.Fatalf("run %s: %v", bin, err)
		return "", -1
	}
}

func TestVersionPrintsTheBuiltVersion(t *testing.T) {
	output, code := run(t, "version")
	if code != 0 {
		t.Fatalf("exit code %d, want 0\n%s", code, output)
	}
	// make e2e sets the variable to the tag of HEAD, empty when HEAD has none: then dev.
	want, ok := os.LookupEnv("S7COMMCTL_E2E_VERSION")
	if !ok {
		t.Fatal("S7COMMCTL_E2E_VERSION is not set; run make e2e")
	}
	if want = strings.TrimPrefix(want, "v"); want == "" {
		want = "dev"
	}
	if !strings.HasPrefix(output, "s7commctl "+want+" (") || strings.Count(output, "\n") != 1 ||
		!strings.Contains(output, ", go-s7comm ") {
		t.Fatalf("output is not the line of s7commctl %s:\n%s", want, output)
	}
	output, code = run(t, "version", "--json")
	if code != 0 || !strings.HasPrefix(output, `{"name":"s7commctl","version":"`+want+`","tag":`) {
		t.Fatalf("version --json: exit %d\n%s", code, output)
	}
}

// An unknown command is a usage error: exit code 2 in docs/exitcodes.md.
func TestUnknownCommandIsAUsageError(t *testing.T) {
	output, code := run(t, "nosuchcommand")
	if code != 2 {
		t.Fatalf("exit code %d, want 2\n%s", code, output)
	}
	if !strings.Contains(output, `unknown command "nosuchcommand"`) {
		t.Fatalf("output does not name the unknown command:\n%s", output)
	}
}

// S7COMMCTL_REQUEST_TIMEOUT sets --request-timeout: a negative value is a
// usage error (exit 2) before connecting, as on the command line.
func TestRequestTimeoutFromTheEnvironment(t *testing.T) {
	output, code := runEnv(t, []string{"S7COMMCTL_REQUEST_TIMEOUT=-1"}, "identify", "--ip", "127.0.0.1", "--port", "1")
	if code != 2 {
		t.Fatalf("exit code %d, want 2\n%s", code, output)
	}
	if !strings.Contains(output, "request-timeout must be >= 0 (0: no bound per request), got -1") {
		t.Fatalf("output does not name --request-timeout:\n%s", output)
	}
}

// The project commands work on files alone: exit code 1 for a difference, 3 for a
// file that is no export.
func TestProjectDiff(t *testing.T) {
	const block = "DATA_BLOCK \"Motor\"\n{ S7_Optimized_Access := 'FALSE' }\nVERSION : 0.1\nNON_RETAIN\n   STRUCT\n      Count : %s;\n      Speed : Int;\n   END_STRUCT;\n\n\nBEGIN\n\nEND_DATA_BLOCK\n"
	dir := t.TempDir()
	file := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	before, after := file("before.db", fmt.Sprintf(block, "Int")), file("after.db", fmt.Sprintf(block, "DInt"))
	if output, code := run(t, "project", "diff", before, before); code != 0 || !strings.Contains(output, "No differences") {
		t.Errorf("the same: exit %d\n%s", code, output)
	}
	if output, code := run(t, "project", "diff", before, after); code != 1 || !strings.Contains(output, "~ blocks/Motor/layout/offsets/Speed: 2.0 -> 4.0") {
		t.Errorf("a difference: exit %d\n%s", code, output)
	}
	if output, code := run(t, "project", "validate", file("bad.db", "no export")); code != 3 {
		t.Errorf("no export: exit %d\n%s", code, output)
	}
}

// From an export to a program: the marker, the code, and a program with it that reads and
// writes a test server.
func TestGenerate(t *testing.T) {
	const dir = "testdata/drive"
	export, manifest := filepath.Join(dir, "Drive.xml"), filepath.Join(dir, "manifest.json")
	source, err := os.ReadFile(export)
	if err != nil {
		t.Fatal(err)
	}
	output, code := run(t, "generate", "marker", export, "--manifest", manifest, "--block", "Drive")
	if code != 0 || strings.Count(output, "16#") != 5 {
		t.Fatalf("marker: exit %d\n%s", code, output)
	}
	for _, f := range strings.Fields(output) {
		if strings.HasPrefix(f, "16#") && !bytes.Contains(source, []byte(f)) {
			t.Errorf("%s does not have %s", export, f)
		}
	}

	file := filepath.Join(t.TempDir(), "plc.go")
	output, code = run(t, "generate", "go", export, "--manifest", manifest, "--writable", "Drive.Setpoint", "--output", file)
	if code != 0 || !strings.Contains(output, "not in the code: Recipe: ") || !strings.Contains(output, "warning: writes from generated code are experimental") {
		t.Fatalf("go: exit %d\n%s", code, output)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(dir, "plc", "plc.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the code is not that of %s/plc/plc.go, whose README.md says how to renew it:\n%s", dir, got)
	}

	out, err := exec.Command("go", "run", "./"+dir+"/client").CombinedOutput()
	const wantRun = "setpoint 1.5, enable true, hours 1234\n" +
		"without permission: not-sent true\n" +
		"acknowledged: setpoint 25.5\n" +
		"another marker: not-sent true\n"
	if err != nil || string(out) != wantRun {
		t.Errorf("the program: %v\n%s\nwant\n%s", err, out, wantRun)
	}

	// What the project forbids stays forbidden, and there is no code.
	if output, code := run(t, "generate", "go", export, "--manifest", manifest, "--writable", "Drive.Hours"); code != 3 || !strings.Contains(output, "ExternalWritable") {
		t.Errorf("a restricted value: exit %d\n%s", code, output)
	}
}
