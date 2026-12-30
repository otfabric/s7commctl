// SPDX-License-Identifier: MIT

// Package value converts values of the S7 data types between the bytes of a PLC
// and the text that --value takes and the output shows. What Text and JSON show
// for a value, Encode takes back.
package value

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/otfabric/go-s7comm/model"
	"github.com/otfabric/go-s7comm/model/codec"
)

// Raw is the type of bytes without an interpretation.
const Raw = "raw"

// The date and time types have no time zone, and neither do these layouts.
const (
	clockLayout    = "15:04:05.999999999"
	dateTimeLayout = "2006-01-02T15:04:05.999999999"
)

// kind is a data type whose values all have the same size.
type kind struct {
	name   string
	size   int
	format string // of the text of a value: %v, or with %[1] twice
	decode func([]byte) (any, error)
	encode func(string) ([]byte, error)
}

var kinds = []kind{
	{"byte", 1, "%d (0x%02[1]X)", dec(codec.ParseByte), encUint(8)},
	{"word", 2, "%d (0x%04[1]X)", dec(codec.ParseWord), encUint(16)},
	{"dword", 4, "%d (0x%08[1]X)", dec(codec.ParseDWord), encUint(32)},
	{"lword", 8, "%d (0x%016[1]X)", dec(codec.ParseLWord), encUint(64)},
	{"sint", 1, "%d", dec(codec.ParseSInt), encInt(8)},
	{"usint", 1, "%d", dec(codec.ParseUSInt), encUint(8)},
	{"int", 2, "%d", dec(codec.ParseInt), encInt(16)},
	{"uint", 2, "%d", dec(codec.ParseUInt), encUint(16)},
	{"dint", 4, "%d", dec(codec.ParseDInt), encInt(32)},
	{"udint", 4, "%d", dec(codec.ParseUDInt), encUint(32)},
	{"lint", 8, "%d", dec(codec.ParseLInt), encInt(64)},
	{"ulint", 8, "%d", dec(codec.ParseULInt), encUint(64)},
	{"real", 4, "%v", decFloat(codec.ParseReal, 32), encReal},
	{"lreal", 8, "%v", decFloat(codec.ParseLReal, 64), encLReal},
	{"char", 1, "%q", decAs(codec.ParseChar, func(c byte) string { return string([]byte{c}) }), encChar},
	{"wchar", 2, "%q", decAs(codec.ParseWChar, func(c rune) string { return string(c) }), encWChar},
	{"s5time", 2, "%s", decAs(codec.ParseS5Time, time.Duration.String), encDuration(codec.EncodeS5Time)},
	{"time", 4, "%s", decAs(codec.ParseTime, time.Duration.String), encDuration(codec.EncodeTime)},
	{"ltime", 8, "%s", decAs(codec.ParseLTime, time.Duration.String), encDuration(func(d time.Duration) ([]byte, error) { return codec.EncodeLTime(d), nil })},
	{"date", 2, "%s", decAs(codec.ParseDate, layout(time.DateOnly)), encTime(time.DateOnly, codec.EncodeDate)},
	{"tod", 4, "%s", decAs(codec.ParseTimeOfDay, clock), encClock(codec.EncodeTimeOfDay)},
	{"ltod", 8, "%s", decAs(codec.ParseLTimeOfDay, clock), encClock(codec.EncodeLTimeOfDay)},
	{"dt", 8, "%s", decAs(codec.ParseDateAndTime, layout(dateTimeLayout)), encTime(dateTimeLayout, codec.EncodeDateAndTime)},
	{"dtl", 12, "%s", decAs(codec.ParseDTL, layout(dateTimeLayout)), encTime(dateTimeLayout, codec.EncodeDTL)},
	{"ldt", 8, "%s", decAs(codec.ParseLDT, layout(dateTimeLayout)), encTime(dateTimeLayout, codec.EncodeLDT)},
}

// Names returns the data types, raw first.
func Names() []string {
	names := []string{Raw, "bool"}
	for _, k := range kinds {
		names = append(names, k.name)
	}
	return append(names, "string", "wstring")
}

// Check returns an error for a name that is no data type. Upper and lower case
// are the same, as in the other functions.
func Check(typ string) error {
	if !slices.Contains(Names(), strings.ToLower(typ)) {
		return fmt.Errorf("unsupported type: %s (one of %s)", typ, strings.Join(Names(), ", "))
	}
	return nil
}

func find(typ string) *kind {
	typ = strings.ToLower(typ)
	if i := slices.IndexFunc(kinds, func(k kind) bool { return k.name == typ }); i >= 0 {
		return &kinds[i]
	}
	return nil
}

// maxBools is how many bits JSON gives.
const maxBools = 64

// JSON returns the values in data, ready for encoding/json: numbers, booleans and
// strings, and nil for bytes that are no value of the type. Bytes at the end that
// are not a whole value are left out. An infinite or undefined number, which JSON
// does not have, is the string +Inf, -Inf or NaN.
func JSON(data []byte, typ string) []any {
	var out []any
	switch typ = strings.ToLower(typ); typ {
	case "bool":
		for i := range min(len(data)*8, maxBools) {
			out = append(out, model.DecodeBool(data, i))
		}
	case "string":
		if s := model.DecodeString(data); s != "" {
			out = append(out, s)
		}
	case "wstring":
		if s, err := wstring(data); err == nil {
			out = append(out, s)
		} else {
			out = append(out, nil)
		}
	default:
		k := find(typ)
		if k == nil {
			return nil
		}
		for b := range slices.Chunk(data, k.size) {
			if len(b) < k.size {
				break
			}
			v, err := k.decode(b)
			if err != nil {
				v = nil
			}
			out = append(out, v)
		}
	}
	return out
}

// First returns the first value in data as JSON does, or nil when there is none.
func First(data []byte, typ string) any {
	if strings.EqualFold(typ, "string") {
		return model.DecodeString(data) // an empty one too
	}
	if vs := JSON(data, typ); len(vs) > 0 {
		return vs[0]
	}
	return nil
}

// Text returns the values in data as lines of text, "" for raw.
func Text(data []byte, typ string) string {
	var lines []string
	switch typ = strings.ToLower(typ); typ {
	case "bool":
		for i := range len(data) * 8 {
			lines = append(lines, fmt.Sprintf("bit %d: %v", i, model.DecodeBool(data, i)))
		}
	case "string":
		return strconv.Quote(model.DecodeString(data))
	case "wstring":
		s, err := wstring(data)
		if err != nil {
			return "invalid: " + err.Error()
		}
		return strconv.Quote(s)
	default:
		k := find(typ)
		if k == nil {
			return ""
		}
		for b := range slices.Chunk(data, k.size) {
			if len(b) < k.size {
				break
			}
			text := ""
			if v, err := k.decode(b); err != nil {
				text = "invalid: " + err.Error()
			} else {
				text = fmt.Sprintf(k.format, v)
			}
			lines = append(lines, fmt.Sprintf("[%d]: %s", len(lines), text))
		}
	}
	return strings.Join(lines, "\n")
}

// Encode returns the bytes of a value. A STRING or WSTRING is declared as long as
// the value is. A value that the type cannot hold exactly is an error; a REAL and
// a LREAL are the nearest number.
func Encode(text, typ string) ([]byte, error) {
	switch typ = strings.ToLower(typ); typ {
	case "bool":
		v, err := strconv.ParseBool(text)
		if err != nil {
			return nil, err
		}
		return codec.EncodeBool(v), nil
	case "string":
		return codec.EncodeStringN(text, len(text))
	case "wstring":
		return codec.EncodeWString(text, utf8.RuneCountInString(text))
	}
	k := find(typ)
	if k == nil {
		return nil, fmt.Errorf("unsupported type: %s", typ)
	}
	return k.encode(text)
}

// wstring decodes a WSTRING from its start. The bytes after its last character
// can be missing: the declared length is only in the PLC program and in the bytes.
func wstring(data []byte) (string, error) {
	if len(data) < 4 {
		return "", fmt.Errorf("a WSTRING has at least 4 bytes, got %d", len(data))
	}
	most, n := int(binary.BigEndian.Uint16(data)), int(binary.BigEndian.Uint16(data[2:]))
	if most > codec.MaxWStringLen || n > most {
		return "", fmt.Errorf("current length %d and maximum length %d are not those of a WSTRING", n, most)
	}
	if len(data) < 4+2*n {
		return "", fmt.Errorf("the WSTRING has %d characters: %d bytes, got %d", n, 4+2*n, len(data))
	}
	whole := binary.BigEndian.AppendUint16(nil, uint16(n))
	return codec.ParseWString(append(whole, data[2:4+2*n]...), n)
}

func dec[T any](parse func([]byte) (T, error)) func([]byte) (any, error) {
	return func(b []byte) (any, error) { return parse(b) }
}

func decAs[T any](parse func([]byte) (T, error), show func(T) string) func([]byte) (any, error) {
	return func(b []byte) (any, error) {
		v, err := parse(b)
		if err != nil {
			return nil, err
		}
		return show(v), nil
	}
}

func decFloat[T float32 | float64](parse func([]byte) (T, error), bits int) func([]byte) (any, error) {
	return func(b []byte) (any, error) {
		v, err := parse(b)
		if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
			return strconv.FormatFloat(f, 'g', -1, bits), err
		}
		return v, err
	}
}

func layout(l string) func(time.Time) string {
	return func(t time.Time) string { return t.Format(l) }
}

func clock(d time.Duration) string { return time.Time{}.Add(d).Format(clockLayout) }

func encUint(bits int) func(string) ([]byte, error) {
	return func(s string) ([]byte, error) {
		v, err := strconv.ParseUint(s, 0, bits)
		return codec.EncodeLWord(v)[8-bits/8:], err
	}
}

func encInt(bits int) func(string) ([]byte, error) {
	return func(s string) ([]byte, error) {
		v, err := strconv.ParseInt(s, 0, bits)
		return codec.EncodeLInt(v)[8-bits/8:], err
	}
}

func encReal(s string) ([]byte, error) {
	v, err := strconv.ParseFloat(s, 32)
	return codec.EncodeReal(float32(v)), err
}

func encLReal(s string) ([]byte, error) {
	v, err := strconv.ParseFloat(s, 64)
	return codec.EncodeLReal(v), err
}

func encChar(s string) ([]byte, error) {
	if len(s) != 1 || s[0] > 0x7F {
		return nil, fmt.Errorf("%q is not one ASCII character; what the others are depends on the code page of the PLC project: write one as byte", s)
	}
	return codec.EncodeChar(s[0]), nil
}

func encWChar(s string) ([]byte, error) {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) != 1 {
		return nil, fmt.Errorf("%q is not one character", s)
	}
	r, _ := utf8.DecodeRuneInString(s)
	return codec.EncodeWChar(r)
}

func encDuration(encode func(time.Duration) ([]byte, error)) func(string) ([]byte, error) {
	return func(s string) ([]byte, error) {
		d, err := time.ParseDuration(s)
		if err != nil {
			return nil, fmt.Errorf("%q is not a duration such as 1h2m3.5s or 250ms", s)
		}
		return encode(d)
	}
}

func encTime(l string, encode func(time.Time) ([]byte, error)) func(string) ([]byte, error) {
	return func(s string) ([]byte, error) {
		t, err := time.Parse(l, s)
		if err != nil {
			return nil, fmt.Errorf("%q does not have the form %s", s, example(l))
		}
		return encode(t)
	}
}

func encClock(encode func(time.Duration) ([]byte, error)) func(string) ([]byte, error) {
	return func(s string) ([]byte, error) {
		t, err := time.Parse(clockLayout, s)
		if err != nil {
			return nil, fmt.Errorf("%q does not have the form %s", s, example(clockLayout))
		}
		h, m, sec := t.Clock()
		return encode(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(sec)*time.Second + time.Duration(t.Nanosecond()))
	}
}

// example is a value in a layout.
func example(l string) string {
	return time.Date(2026, 12, 31, 23, 59, 58, 5e8, time.UTC).Format(l)
}
