// SPDX-License-Identifier: MIT

//go:build e2e && !windows

package e2e

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The image is made of both archives of a release, each verified by its own line of the
// checksum file.
func TestReleaseBinaries(t *testing.T) {
	dir := t.TempDir()
	sums := map[string]string{}
	content := map[string]string{"amd64": "#!/bin/sh\necho amd64 # c0ffee\n", "arm64": "#!/bin/sh\necho arm64 # c0ffee and not badc0de\n"}
	for _, arch := range []string{"amd64", "arm64"} {
		name := "s7commctl-1.2.3-linux-" + arch
		f, err := os.Create(filepath.Join(dir, name+".tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.New()
		z := gzip.NewWriter(f)
		w := tar.NewWriter(z)
		_ = w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content[arch]))})
		_, _ = w.Write([]byte(content[arch]))
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = hash.Write(b)
		sums[arch] = fmt.Sprintf("%x  %s.tar.gz\n", hash.Sum(nil), name)
	}
	other := strings.Repeat("0", 64) + "  s7commctl-1.2.3-windows-amd64.zip\n" // not downloaded
	wrong := strings.Repeat("0", 64) + sums["arm64"][64:]
	for name, c := range map[string]struct {
		file, commit, want string
	}{
		"both":           {other + sums["amd64"] + sums["arm64"], "c0ffee", ""},
		"another commit": {other + sums["amd64"] + sums["arm64"], "badc0de", "linux-amd64 is not of the commit badc0de"},
		"one missing":    {other + sums["amd64"], "c0ffee", "needs one line for s7commctl-1.2.3-linux-arm64.tar.gz"},
		"one twice":      {sums["amd64"] + sums["arm64"] + wrong, "c0ffee", "needs one line for s7commctl-1.2.3-linux-arm64.tar.gz"},
		"one wrong":      {sums["amd64"] + wrong, "c0ffee", "FAILED"},
	} {
		if err := os.WriteFile(filepath.Join(dir, "s7commctl-1.2.3-checksums.txt"), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		context := filepath.Join(t.TempDir(), "context")
		out, err := exec.Command("../packaging/release-binaries.sh", dir, "1.2.3", c.commit, context).CombinedOutput()
		if (err == nil) != (c.want == "") || !strings.Contains(string(out), c.want) {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
		// The workflow runs one of them.
		for _, arch := range []string{"amd64", "arm64"} {
			if c.want != "" && arch == "amd64" {
				continue // it can be there: the other one is what is wrong
			}
			got, err := exec.Command(filepath.Join(context, arch, "s7commctl")).Output()
			if c.want == "" && string(got) != arch+"\n" || c.want != "" && err == nil {
				t.Errorf("%s, %s: %q, %v", name, arch, got, err)
			}
		}
	}
}

// A tag that is not there, a registry that gives no access, and one that does not answer are
// three things.
func TestImageDigest(t *testing.T) {
	const image = "ghcr.io/otfabric/x:1"
	digest := "sha256:" + strings.Repeat("a", 64)
	bin := t.TempDir()
	script := "#!/bin/sh\n[ \"$SAYS\" = \"$DIGEST\" ] && echo \"$SAYS\" && exit 0\necho \"$SAYS\" >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		says, want string
		code       int
	}{
		{digest, digest + "\n", 0},
		{"ERROR: " + image + ": not found", "none\n", 0},
		{"ERROR: failed to authorize: unexpected status from GET request to https://ghcr.io/token: 403 Forbidden", "", 2},
		{"ERROR: failed to authorize: failed to fetch oauth token: denied: denied", "", 2},
		{"ERROR: unexpected status from HEAD request: 502 Bad Gateway", "", 1},
		{"ERROR: dial tcp: lookup ghcr.io: host not found", "", 1},
		{"", "", 1},
	} {
		cmd := exec.Command("../packaging/image-digest.sh", image)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "SAYS="+c.says, "DIGEST="+digest)
		out, err := cmd.Output()
		if string(out) != c.want || cmd.ProcessState.ExitCode() != c.code {
			t.Errorf("%q: %q, %v", c.says, out, err)
		}
	}
}
