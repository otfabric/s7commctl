// SPDX-License-Identifier: MIT

//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// THIRD_PARTY_NOTICES.md has each module that is in a binary of any platform, with its version
// and the text of its licence, and no other one.
func TestNotices(t *testing.T) {
	text, err := os.ReadFile("../THIRD_PARTY_NOTICES.md")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{}
	for line := range strings.Lines(string(text)) {
		if cells := strings.Split(line, "|"); len(cells) > 3 && strings.HasPrefix(cells[1], " `") {
			listed[strings.Trim(cells[1], " `")] = strings.TrimSpace(cells[2])
		}
	}
	command := func(env, name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), env)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %v: %v", name, args, err)
		}
		return string(out)
	}
	built := map[string]string{}
	for line := range strings.Lines(command("", "go", "version", "-m", os.Getenv("S7COMMCTL_E2E_BIN"))) {
		if f := strings.Fields(line); len(f) > 2 && f[0] == "dep" && f[1] != "github.com/otfabric/s7commctl" {
			built[f[1]] = f[2]
		}
	}
	if len(built) == 0 {
		t.Fatal("no module in the binary")
	}
	needed := map[string]string{}
	for _, system := range []string{"linux", "darwin", "windows"} {
		for line := range strings.Lines(command("GOOS="+system, "go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}", "..")) {
			if f := strings.SplitN(strings.TrimSpace(line), " ", 3); len(f) == 3 {
				needed[f[0]] = f[1]
				files, err := filepath.Glob(filepath.Join(f[2], "LICENSE*"))
				if err != nil || len(files) != 1 {
					t.Fatalf("%s: %q, %v", f[2], files, err)
				}
				licence, err := os.ReadFile(files[0])
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(text), strings.Trim(string(licence), "\n")) {
					t.Errorf("the notices do not have the text of %s", files[0])
				}
			}
		}
	}
	for module, version := range built {
		if needed[module] != version {
			t.Errorf("%s %s is in the binary, and go list has %q", module, version, needed[module])
		}
	}
	for module, version := range needed {
		if listed[module] != version {
			t.Errorf("%s %s is needed, and the notices have %q", module, version, listed[module])
		}
	}
	if len(listed) != len(needed) {
		t.Errorf("the notices list %v, and the binaries have %v", listed, needed)
	}
}
