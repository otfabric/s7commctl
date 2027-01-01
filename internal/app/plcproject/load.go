// SPDX-License-Identifier: MIT

// Package plcproject opens the exports of a Siemens PLC project, and what goes with one, for
// the commands, and compares two of them. It reads files and nothing else.
package plcproject

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/otfabric/go-s7comm/project"
	"github.com/otfabric/go-s7comm/twin"
)

// maxFiles is the most files of one project.
const maxFiles = 10_000

// extensions are those of the files that are taken from a directory.
var extensions = []string{".db", ".udt", ".nvt", ".scl", ".xml"}

// Load reads a project from files and directories. Of a directory it takes the
// files with the extensions of an export, those of its subdirectories too, and
// names them by their path in it. A file keeps its own name without a directory.
func Load(paths []string) (*project.Project, error) {
	l := loader{room: project.MaxBytes}
	for _, p := range paths {
		if err := l.path(p); err != nil {
			return nil, err
		}
	}
	if len(l.inputs) == 0 {
		return nil, fmt.Errorf("no %s file in %s", strings.Join(extensions, ", "), strings.Join(paths, ", "))
	}
	return project.Read(l.inputs...)
}

// LoadManifest reads a manifest, or returns nil when path is empty.
func LoadManifest(path string) (*project.Manifest, error) {
	if path == "" {
		return nil, nil
	}
	l := loader{room: project.MaxBytes}
	if err := l.file(path, filepath.Base(path)); err != nil {
		return nil, err
	}
	return project.ReadManifest(l.inputs[0])
}

// LoadScenario reads what the values of a simulated controller do, or returns nil when path
// is empty.
func LoadScenario(path string) (*twin.Scenario, error) {
	if path == "" {
		return nil, nil
	}
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	return readScenario(f, path)
}

// maxScenario is the longest scenario in bytes, which is the default of package twin.
const maxScenario = 1 << 20

// readScenario reads f and closes it. Of one that is too long it reads one byte more than is
// allowed, which is enough for the error.
func readScenario(f io.ReadCloser, path string) (*twin.Scenario, error) {
	data, err := io.ReadAll(io.LimitReader(f, maxScenario+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s, err := twin.ParseScenario(data, twin.ScenarioLimits{Size: maxScenario})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

type loader struct {
	inputs []project.Input
	room   int64 // bytes that may still be read
}

func (l *loader) path(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return l.file(path, filepath.Base(path))
	}
	// By way of os.DirFS, which follows a path that is itself a link to a directory,
	// and gives each name by its path in it.
	return fs.WalkDir(os.DirFS(path), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		hidden := strings.HasPrefix(d.Name(), ".") && name != "."
		if d.IsDir() {
			if hidden {
				return filepath.SkipDir
			}
			return nil
		}
		// Thumbs.db is what Windows leaves in a directory with pictures.
		if hidden || !slices.Contains(extensions, strings.ToLower(filepath.Ext(name))) || strings.EqualFold(d.Name(), "Thumbs.db") {
			return nil
		}
		return l.file(filepath.Join(path, filepath.FromSlash(name)), name)
	})
}

func (l *loader) file(path, name string) error {
	f, err := open(path)
	if err != nil {
		return err
	}
	if len(l.inputs) == maxFiles {
		return errors.Join(fmt.Errorf("more than %d files", maxFiles), f.Close())
	}
	return l.add(f, path, name)
}

// open opens a file, and no pipe or device, which could keep the command waiting.
func open(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return os.Open(filepath.Clean(path))
}

// add reads f, the file at path, to its end and closes it.
func (l *loader) add(f io.ReadCloser, path, name string) error {
	data, err := io.ReadAll(io.LimitReader(f, l.room+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if l.room -= int64(len(data)); l.room < 0 {
		return fmt.Errorf("%s: more than %d bytes in all files", path, project.MaxBytes)
	}
	l.inputs = append(l.inputs, project.Input{Name: name, Data: data})
	return nil
}

// TypeText writes a type as TIA Portal shows it: Array[0..9] of String[20].
func TypeText(t project.Type) string {
	var sb strings.Builder
	if len(t.Dimensions) > 0 {
		dims := make([]string, len(t.Dimensions))
		for i, d := range t.Dimensions {
			if dims[i] = d.Text; d.Text == "" {
				dims[i] = strconv.Itoa(d.Low) + ".." + strconv.Itoa(d.High)
			}
		}
		sb.WriteString("Array[" + strings.Join(dims, ", ") + "] of ")
	}
	switch t.Kind {
	case project.KindStruct:
		sb.WriteString("Struct")
	case project.KindUser, project.KindMissing:
		sb.WriteString(`"` + t.Name + `"`)
	default:
		sb.WriteString(t.Name)
	}
	switch {
	case t.LengthText != "":
		sb.WriteString("[" + t.LengthText + "]")
	case t.Length > 0:
		sb.WriteString("[" + strconv.Itoa(t.Length) + "]")
	}
	return sb.String()
}
