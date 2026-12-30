// SPDX-License-Identifier: MIT

package s7commctl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/wire"

	"github.com/otfabric/s7commctl/internal/app/config"
	"github.com/otfabric/s7commctl/internal/app/value"
)

// answering makes p answer every read with data.
func (p *fakePLC) answering(data ...byte) *fakePLC {
	p.read = func(_ byte, _, _, size int) fakeReply { return fakeReply{data: data[:min(size, len(data))]} }
	return p
}

// TestTypeFlag_NamesEveryType: the help of --type and the completion have the types
// there are.
func TestTypeFlag_NamesEveryType(t *testing.T) {
	want := "Data type: " + strings.Join(value.Names(), ", ")
	for name, cfg := range map[string]any{"read": config.ReadConfig{}, "write": config.WriteConfig{}, "record": recordConfig{}} {
		f, _ := reflect.TypeOf(cfg).FieldByName("Type")
		have, all := map[string]bool{}, strings.TrimPrefix(f.Tag.Get("desc"), "Data type: ")
		for v := range strings.SplitSeq(all, ", ") {
			have[v] = true
		}
		for _, v := range value.Names() {
			if !have[v] {
				t.Errorf("%s: the help lacks %s", name, v)
			}
		}
		if len(have) != len(value.Names()) {
			t.Errorf("%s: %q, want the names of %q", name, f.Tag.Get("desc"), want)
		}
	}
}

// TestRead_Types: the values of the types since v0.15.0, and a REAL that is no
// number, which left the JSON empty before.
func TestRead_Types(t *testing.T) {
	p := newFakePLC(t).answering(0x7F, 0xC0, 0, 0, 0x3F, 0x80, 0, 0)
	m := runCLI(t, p.args("read", "--size", "8", "--type", "REAL", "--format", "json")...).ok(t).jsonOut(t)
	if got := field(t, m, "result", "decoded"); !reflect.DeepEqual(got, []any{"NaN", float64(1)}) {
		t.Errorf("decoded %v", got)
	}
	p.answering(0x00, 0x00, 0x05, 0xDC)
	runCLI(t, p.args("read", "--size", "4", "--type", "time")...).ok(t).has(t, "[0]: 1.5s")
	p.answering(0xFF, 0xFF)
	runCLI(t, p.args("read", "--size", "2", "--type", "s5time")...).ok(t).has(t, "[0]: invalid: S5TIME:")
	m = runCLI(t, p.args("read", "--size", "2", "--type", "s5time", "--format", "json")...).ok(t).jsonOut(t)
	if got := field(t, m, "result", "decoded"); !reflect.DeepEqual(got, []any{nil}) {
		t.Errorf("decoded %v", got)
	}
}

// TestUnknownType: a type that does not exist is refused before connecting. read
// and record took it for raw before v0.15.0.
func TestUnknownType(t *testing.T) {
	p := newFakePLC(t)
	out := filepath.Join(t.TempDir(), "x")
	for _, args := range [][]string{
		{"read"}, {"record", "--output", out, "--count", "1"}, {"write", "--value", "1", "--dangerous", "--force"},
	} {
		runCLI(t, append(p.args(args...), "--type", "integer")...).wantUsage(t, "unsupported type: integer")
	}
	if n := p.dialCount(); n != 0 {
		t.Errorf("%d connections", n)
	}
}

func TestRecord_Types(t *testing.T) {
	p := newFakePLC(t).answering(0x07, 0xEA, 12, 30, 4, 12, 34, 56, 0, 0, 0, 0)
	out := filepath.Join(t.TempDir(), "x.jsonl")
	runCLI(t, p.args("record", "--output", out, "--count", "1", "--every-ms", "1", "--size", "12", "--type", "DTL")...).ok(t)
	line, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatal(err)
	}
	wantField(t, m, "2026-12-30T12:34:56", "decoded")
}

func TestWrite_Types(t *testing.T) {
	for typ, tc := range map[string]struct {
		value string
		want  []byte
	}{
		"byte": {"0xFE", []byte{0xFE}}, "ulint": {"1", []byte{0, 0, 0, 0, 0, 0, 0, 1}}, "date": {"1990-01-03", []byte{0, 2}},
		"tod": {"00:00:01", []byte{0, 0, 3, 0xE8}}, "char": {"A", []byte{'A'}},
	} {
		p := newFakePLC(t)
		runCLI(t, p.args("write", "--type", typ, "--value", tc.value, "--dangerous", "--force")...).ok(t)
		if w := p.recordedWrites(); len(w) != 1 || w[0].start != 0 || !reflect.DeepEqual(w[0].data, tc.want) {
			t.Errorf("%s: %+v", typ, w)
		}
	}
	p := newFakePLC(t)
	runCLI(t, p.args("write", "--type", "s5time", "--value", "10001ms", "--dangerous", "--force")...).wantUsage(t, "not a value of the data type")
	if n := p.dialCount(); n != 0 {
		t.Errorf("%d connections", n)
	}
}

// TestWrite_WString: as with STRING, the maximum length is read, kept, and a longer
// value refused; both lengths are words, and count characters.
func TestWrite_WString(t *testing.T) {
	p := newFakePLC(t).answering(0, 3)
	write := func(v string) cliResult {
		return runCLI(t, p.args("write", "--offset", "4", "--type", "wstring", "--value", v, "--dangerous", "--force")...)
	}
	write("a€c").ok(t).has(t, "Successfully wrote 8 bytes to DB1.DBB6 (current length and characters of the WSTRING at DB1.DBB4)")
	if w := p.recordedWrites(); len(w) != 1 || w[0].start != 6 || !reflect.DeepEqual(w[0].data, []byte{0, 3, 0, 'a', 0x20, 0xAC, 0, 'c'}) {
		t.Errorf("%+v", w)
	}
	write("a€cd").wantUsage(t, "the value has 4 characters and the WSTRING at DB1.DBB4 holds at most 3 (its first word); nothing was written")
	write(strings.Repeat("x", 16383)).wantUsage(t, "an S7 WSTRING holds at most 16382")
	if n := len(p.recordedWrites()); n != 1 {
		t.Errorf("%d writes", n)
	}
	runCLI(t, p.args("write", "--area", "T", "--type", "wstring", "--value", "a", "--dangerous", "--force")...).wantUsage(t, "--type wstring do not apply")

	cfg := config.WriteConfig{Type: "wchar", Value: "\n"}
	if got := writePrompt(cfg, model.AreaDB, writePlan{bit: -1}); !strings.Contains(got, `(wchar "\n")`) {
		t.Errorf("prompt %q", got)
	}
}

// TestProfile_Parts: the parts of the profile since v0.15.0, and a part that the PLC
// refuses, which does not keep the others from being read.
func TestProfile_Parts(t *testing.T) {
	p := newFakePLC(t)
	runCLI(t, p.args("profile")...).ok(t).
		has(t, "Firmware:   V3.2.7", "CPU state:             RUN", "Protection:            ", "Block count: 2 (DB 2)", "Diagnostic entries:    2").
		lacks(t, "Not read")
	m := runCLI(t, p.args("profile", "--format", "json")...).ok(t).jsonOut(t)
	wantField(t, m, "RUN", "result", "cpu_state")
	wantField(t, m, float64(2), "result", "block_counts", "DB")
	wantField(t, m, float64(2), "result", "diagnostic", "total_count")
	if e := field(t, m, "result", "errors").(map[string]any); len(e) != 0 {
		t.Errorf("errors %v", e)
	}

	p.szl = func(id, index uint16) fakeReply {
		if id == wire.SZLProtectionInfo || id == fakeBlockCounts {
			return fakeReply{ret: 0x0A}
		}
		return defaultSZL(id, index)
	}
	runCLI(t, p.args("profile")...).ok(t).has(t, "CPU state:             RUN", "Block list support:    no", "Not read:\n  block-counts: ", "  protection: ")
	m = runCLI(t, p.args("profile", "--format", "json")...).ok(t).jsonOut(t)
	wantField(t, m, nil, "result", "protection_level")
	wantField(t, m, nil, "result", "block_counts")
	errs := field(t, m, "result", "errors").(map[string]any)
	if len(errs) != 3 || errs["protection"] == nil || errs["block-counts"] == nil || errs["blocks"] == nil {
		t.Errorf("errors %v", errs)
	}
}

func TestBlockCountText(t *testing.T) {
	if got := blockCountText(map[model.BlockType]int{model.BlockDB: 0}); got != "" {
		t.Errorf("%q", got)
	}
}

// TestProfile_ConnectFails: a PLC that takes the connection of the probe and then no
// other one has a rack and slot, and no profile; the reason is there.
func TestProfile_ConnectFails(t *testing.T) {
	once := func() *fakePLC {
		p := newFakePLC(t)
		var probed sync.Map
		p.admit = func(rack, slot int) admission {
			if _, again := probed.LoadOrStore([2]int{rack, slot}, true); again {
				return admitNoCOTP
			}
			return admitOK
		}
		return p
	}
	m := runCLI(t, once().args("profile", "--format", "json")...).ok(t).jsonOut(t)
	wantField(t, m, true, "result", "setup_support")
	wantField(t, m, false, "result", "identify_transport_ok")
	wantField(t, m, false, "result", "block_list_support")
	for _, part := range []string{"cpu_state", "protection_level", "block_counts", "diagnostic"} {
		wantField(t, m, nil, "result", part)
	}
	errs := field(t, m, "result", "errors").(map[string]any)
	reason, _ := errs["connect"].(string)
	if len(errs) != 1 || reason == "" || strings.Contains(reason, "not connected") {
		t.Errorf("errors %v, want why connecting failed and nothing else", errs)
	}
	runCLI(t, once().args("profile")...).ok(t).has(t, "Setup support:         yes", "Not read:\n  connect: ").lacks(t, "CPU state")
}

// TestProfile_ConnectionLost: a connection that ends within the profile leaves what
// was read before, and a reason for each part after it.
func TestProfile_ConnectionLost(t *testing.T) {
	p := newFakePLC(t)
	p.szl = func(id, index uint16) fakeReply {
		if id == wire.SZLProtectionInfo {
			return fakeReply{hangUp: true}
		}
		return defaultSZL(id, index)
	}
	m := runCLI(t, p.args("profile", "--format", "json")...).ok(t).jsonOut(t)
	wantField(t, m, true, "result", "identify_transport_ok")
	wantField(t, m, "RUN", "result", "cpu_state")
	wantField(t, m, nil, "result", "protection_level")
	wantField(t, m, nil, "result", "diagnostic")
	wantField(t, m, false, "result", "block_list_support")
	errs := field(t, m, "result", "errors").(map[string]any)
	if len(errs) != 4 || errs["protection"] == nil || errs["block-counts"] == nil || errs["blocks"] == nil || errs["diagnostics"] == nil {
		t.Errorf("errors %v", errs)
	}
}
