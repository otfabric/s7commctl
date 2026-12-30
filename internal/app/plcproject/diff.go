// SPDX-License-Identifier: MIT

package plcproject

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/otfabric/go-s7comm/project"
)

// The kinds of a Change.
const (
	Added   = "added"
	Removed = "removed"
	Changed = "changed"
)

// Change is one difference between two projects.
type Change struct {
	Change string `json:"change"` // Added, Removed or Changed
	Path   string `json:"path"`   // such as blocks/Motor/members/Speed/type/name
	Old    any    `json:"old"`    // nil when Added
	New    any    `json:"new"`    // nil when Removed
}

// Diff compares all that two projects say but the files they come from: types,
// blocks, tags, constants, their comments and attributes, and what was not
// understood. A name is the same in upper and lower case. Of blocks with a layout
// in both projects it also compares the offsets: a member that moved is read at
// the wrong place by whoever has the old offset.
//
// The order of members is compared by the offsets only.
func Diff(before, after *project.Project) ([]Change, error) {
	a, errA := tree(before)
	b, errB := tree(after)
	if err := errors.Join(errA, errB); err != nil {
		return nil, err
	}
	var d differ
	d.values(nil, a, b)
	return d.changes, nil
}

// tree is the canonical form of a project with the layouts of its blocks, and
// without its sources. What fails is in the error, all of it.
func tree(p *project.Project) (map[string]any, error) {
	b, err := p.Canonical()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var t map[string]any
	err = errors.Join(err, dec.Decode(&t))
	delete(t, "sources")
	blocks, _ := t["blocks"].([]any)
	for _, v := range blocks {
		block := v.(map[string]any)
		l, e := p.Layout(block["name"].(string), nil)
		if e != nil {
			err = errors.Join(err, e)
			continue
		}
		if l.State == project.StateDeclared {
			continue
		}
		offsets := map[string]any{}
		for path, at := range l.Required() {
			offsets[path] = at.String()
		}
		block["layout"] = map[string]any{"size": json.Number(strconv.Itoa(l.Size)), "offsets": offsets}
	}
	return t, err
}

type differ struct{ changes []Change }

func (d *differ) add(change string, path []string, before, after any) {
	d.changes = append(d.changes, Change{change, strings.Join(path, "/"), before, after})
}

func (d *differ) values(path []string, a, b any) {
	if reflect.DeepEqual(a, b) {
		return
	}
	am, aok := object(a)
	bm, bok := object(b)
	if !aok || !bok {
		d.add(Changed, path, a, b)
		return
	}
	for _, key := range slices.Sorted(maps.Keys(union(am, bm))) {
		av, inA := am[key]
		bv, inB := bm[key]
		at := append(slices.Clip(path), segment(key, av, bv))
		switch {
		case !inA:
			d.add(Added, at, nil, bv)
		case !inB:
			d.add(Removed, at, av, nil)
		default:
			d.values(at, av, bv)
		}
	}
}

func union(a, b map[string]any) map[string]any {
	u := maps.Clone(a)
	maps.Copy(u, b)
	return u
}

// object returns the parts of a value by their keys: an object's own, and those of
// the entries of an array by their name or path, in lower case. An entry without
// either, or with one that is there twice, has its number of appearance as well.
func object(v any) (map[string]any, bool) {
	switch v := v.(type) {
	case map[string]any:
		return v, true
	case []any:
		out := make(map[string]any, len(v))
		seen := map[string]int{}
		for i, e := range v {
			key := label(e)
			if key == "" {
				key = strconv.Itoa(i)
			}
			key = strings.ToLower(key)
			seen[key]++
			if n := seen[key]; n > 1 {
				key = fmt.Sprintf("%s#%d", key, n)
			}
			out[key] = e
		}
		return out, true
	case nil: // an array without entries
		return map[string]any{}, true
	}
	return nil, false
}

// label is what an entry of an array is known by: the name of a block, type,
// member, tag or attribute, the path of a start value, or all that an issue says.
func label(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if reason, ok := m["reason"].(string); ok {
		in, _ := m["in"].(string)
		member, _ := m["member"].(string)
		text, _ := m["text"].(string)
		return strings.Join([]string{reason, in, member, text}, " ")
	}
	for _, key := range []string{"name", "path"} {
		if s, ok := m[key].(string); ok {
			return s
		}
	}
	return ""
}

// segment is a key as a path shows it: a name as it is written, in quotation marks
// when it could be taken for more than one segment.
func segment(key string, values ...any) string {
	for _, v := range values {
		if s := label(v); s != "" && strings.HasPrefix(key, strings.ToLower(s)) {
			key = s + key[len(strings.ToLower(s)):]
		}
	}
	if strings.ContainsAny(key, `/"`) {
		return strconv.Quote(key)
	}
	return key
}
