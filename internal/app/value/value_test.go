// SPDX-License-Identifier: MIT

package value

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// samples has a value of every type but raw: its bytes, how JSON and Text show it,
// and what Encode takes (the JSON when text is empty).
var samples = []struct{ typ, hex, json, text, in string }{
	{"bool", "01", `[true,false,false,false,false,false,false,false]`, "bit 0: true\nbit 1: false\nbit 2: false\nbit 3: false\nbit 4: false\nbit 5: false\nbit 6: false\nbit 7: false", "true"},
	{"byte", "FE", `[254]`, "[0]: 254 (0xFE)", "0xFE"},
	{"word", "0102", `[258]`, "[0]: 258 (0x0102)", ""},
	{"dword", "FFFFFFFF", `[4294967295]`, "[0]: 4294967295 (0xFFFFFFFF)", ""},
	{"lword", "FFFFFFFFFFFFFFFF", `[18446744073709551615]`, "[0]: 18446744073709551615 (0xFFFFFFFFFFFFFFFF)", ""},
	{"sint", "80", `[-128]`, "[0]: -128", ""},
	{"usint", "80", `[128]`, "[0]: 128", ""},
	{"int", "FFFE", `[-2]`, "[0]: -2", ""},
	{"uint", "FFFE", `[65534]`, "[0]: 65534", ""},
	{"dint", "FFFFFFFE", `[-2]`, "[0]: -2", ""},
	{"udint", "FFFFFFFE", `[4294967294]`, "[0]: 4294967294", ""},
	{"lint", "8000000000000000", `[-9223372036854775808]`, "[0]: -9223372036854775808", ""},
	{"ulint", "0020000000000001", `[9007199254740993]`, "[0]: 9007199254740993", ""},
	{"real", "3FC00000", `[1.5]`, "[0]: 1.5", ""},
	{"lreal", "3FB999999999999A", `[0.1]`, "[0]: 0.1", ""},
	{"char", "41", `["A"]`, `[0]: "A"`, ""},
	{"wchar", "20AC", `["€"]`, `[0]: "€"`, ""},
	{"s5time", "0123", `["1.23s"]`, "[0]: 1.23s", ""},
	{"time", "FFFFFA24", `["-1.5s"]`, "[0]: -1.5s", ""},
	{"ltime", "0000000000000001", `["1ns"]`, "[0]: 1ns", ""},
	{"date", "0001", `["1990-01-02"]`, "[0]: 1990-01-02", ""},
	{"tod", "05265BFF", `["23:59:59.999"]`, "[0]: 23:59:59.999", ""},
	{"ltod", "0000000000000001", `["00:00:00.000000001"]`, "[0]: 00:00:00.000000001", ""},
	{"dt", "26 12 30 12 34 56 78 94", `["2026-12-30T12:34:56.789"]`, "[0]: 2026-12-30T12:34:56.789", ""},
	{"dtl", "07EA 0C 1E 04 0C 22 38 00000001", `["2026-12-30T12:34:56.000000001"]`, "[0]: 2026-12-30T12:34:56.000000001", ""},
	{"ldt", "0000000000000000", `["1970-01-01T00:00:00"]`, "[0]: 1970-01-01T00:00:00", ""},
	{"string", "02 02 6F 6B", `["ok"]`, `"ok"`, ""},
	{"wstring", "0002 0002 006F 20AC", `["o€"]`, `"o€"`, ""},
}

// TestEveryType: what the output shows for a value, Encode turns back into its
// bytes, for every type there is.
func TestEveryType(t *testing.T) {
	names := []string{Raw}
	for _, s := range samples {
		names = append(names, s.typ)
		data := unhex(t, s.hex)
		got, err := json.Marshal(JSON(data, strings.ToUpper(s.typ)))
		if err != nil || string(got) != s.json {
			t.Errorf("%s: JSON %s (%v), want %s", s.typ, got, err, s.json)
		}
		if got := Text(data, strings.ToUpper(s.typ)); got != s.text {
			t.Errorf("%s: Text %q, want %q", s.typ, got, s.text)
		}
		if first := First(data, s.typ); !reflect.DeepEqual(first, JSON(data, s.typ)[0]) {
			t.Errorf("%s: First %v", s.typ, first)
		}
		in := s.in
		if in == "" {
			in = strings.Trim(s.json, `[]"`)
		}
		if back, err := Encode(in, strings.ToUpper(s.typ)); err != nil || !bytes.Equal(back, data) {
			t.Errorf("%s: Encode(%q) = % X (%v), want % X", s.typ, in, back, err, data)
		}
		if err := Check(strings.ToUpper(s.typ)); err != nil {
			t.Error(err)
		}
	}
	slices.Sort(names)
	all := slices.Sorted(slices.Values(Names()))
	if !slices.Equal(names, all) {
		t.Errorf("tested %v\nof     %v", names, all)
	}
}

func TestUnknownType(t *testing.T) {
	if Check("integer") == nil || JSON([]byte{1}, "integer") != nil || First([]byte{1}, "integer") != nil || Text([]byte{1}, "integer") != "" {
		t.Error("an unknown type has values")
	}
	if _, err := Encode("1", "integer"); err == nil {
		t.Error("an unknown type is encoded")
	}
	if Check(Raw) != nil || JSON([]byte{1}, Raw) != nil || Text([]byte{1}, Raw) != "" {
		t.Error("raw has values")
	}
}

// TestSeveralValues: every whole value is shown, a rest is not, and bytes that are
// no value of the type keep their place.
func TestSeveralValues(t *testing.T) {
	for _, tc := range []struct{ typ, hex, json, text string }{
		{"int", "0001 0002 03", `[1,2]`, "[0]: 1\n[1]: 2"},
		{"int", "01", `null`, ""},
		{"real", "7FC00000 7F800000 FF800000 3F800000", `["NaN","+Inf","-Inf",1]`, "[0]: NaN\n[1]: +Inf\n[2]: -Inf\n[3]: 1"},
		{"lreal", "7FF8000000000001", `["NaN"]`, "[0]: NaN"},
		{"tod", "05265C00 00000001", `[null,"00:00:00.001"]`, "[0]: invalid: TIME_OF_DAY: not a value of the data type: 86400000 ms\n[1]: 00:00:00.001"},
		{"string", "05 00", `null`, `""`},
		{"wstring", "0005 0000", `[""]`, `""`},
		{"wstring", "0005 0001 0041 0000", `["A"]`, `"A"`},
		{"wstring", "0005", `[null]`, "invalid: a WSTRING has at least 4 bytes, got 2"},
		{"wstring", "0001 0002 0041 0041", `[null]`, "invalid: current length 2 and maximum length 1 are not those of a WSTRING"},
		{"wstring", "FFFF 0001 0041", `[null]`, "invalid: current length 1 and maximum length 65535 are not those of a WSTRING"},
		{"wstring", "0005 0002 0041", `[null]`, "invalid: the WSTRING has 2 characters: 8 bytes, got 6"},
	} {
		data := unhex(t, tc.hex)
		if got, err := json.Marshal(JSON(data, tc.typ)); err != nil || string(got) != tc.json {
			t.Errorf("%s % X: JSON %s (%v), want %s", tc.typ, data, got, err, tc.json)
		}
		if got := Text(data, tc.typ); got != tc.text {
			t.Errorf("%s % X: Text %q, want %q", tc.typ, data, got, tc.text)
		}
	}
	if n := len(JSON(make([]byte, 9), "bool")); n != maxBools {
		t.Errorf("%d bits", n)
	}
	if First([]byte{5, 0}, "string") != "" || First([]byte{1}, "int") != nil {
		t.Error("First of an empty STRING, or of a part of a value")
	}
}

func TestEncode_Refused(t *testing.T) {
	for _, tc := range [][2]string{
		{"bool", "maybe"},
		{"byte", "256"}, {"byte", "-1"}, {"word", "65536"}, {"dword", "4294967296"}, {"lword", "18446744073709551616"},
		{"sint", "128"}, {"usint", "-1"}, {"int", "32768"}, {"uint", "65536"}, {"dint", "2147483648"}, {"udint", "-1"},
		{"lint", "9223372036854775808"}, {"ulint", "-1"}, {"int", ""}, {"int", "1.5"},
		{"real", "1e39"}, {"real", "one"}, {"lreal", "1e309"},
		{"char", ""}, {"char", "ab"}, {"char", "é"}, {"wchar", ""}, {"wchar", "ab"}, {"wchar", "\xff"}, {"wchar", "😀"},
		{"s5time", "10001ms"}, {"s5time", "-1s"}, {"s5time", "3h"}, {"time", "1"}, {"time", "600h"}, {"time", "1us"}, {"ltime", "1d"},
		{"date", "1989-12-31"}, {"date", "2026-02-30"}, {"date", "30-12-2026"},
		{"tod", "24:00:00"}, {"tod", "00:00:00.0001"}, {"tod", "noon"},
		{"dt", "2090-01-01T00:00:00"}, {"dt", "2026-12-30"}, {"dtl", "1969-12-31T00:00:00"}, {"ldt", "2026-12-30T12:00:00Z"},
		{"string", strings.Repeat("x", 255)}, {"wstring", "😀"}, {"wstring", "\xff"},
	} {
		if b, err := Encode(tc[1], tc[0]); err == nil {
			t.Errorf("%s %q gives % X", tc[0], tc[1], b)
		}
	}
}

// FuzzValues: any bytes can be shown, and what is shown for a whole value that is
// one is taken back as the same value.
func FuzzValues(f *testing.F) {
	for _, s := range samples {
		f.Add(s.typ, unhex(f, s.hex))
	}
	f.Fuzz(func(t *testing.T, typ string, data []byte) {
		Text(data, typ)
		vs := JSON(data, typ)
		if _, err := json.Marshal(vs); err != nil {
			t.Fatalf("%s % X: %v", typ, data, err)
		}
		k := find(typ)
		if k == nil {
			return
		}
		for i, v := range vs {
			s, ok := v.(string)
			if !ok || k.name == "char" && data[i] > 0x7F {
				continue
			}
			back, err := Encode(s, typ)
			if err != nil || !reflect.DeepEqual(JSON(back, typ), []any{v}) {
				t.Fatalf("%s % X: %q is taken back as % X (%v)", typ, data, s, back, err)
			}
		}
	})
}
