// Package cli holds the argument, path and JSON output helpers the xtctool
// subcommands share.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// ErrUsage marks a usage error; the command exits with 2.
var ErrUsage = errors.New("usage")

// Args are parsed command arguments: positionals in order, and options.
type Args struct {
	Pos    []string
	Values map[string]string
	Flags  map[string]bool
}

// Parse splits args into positionals and options. valued names options that
// take a value (--name value or --name=value); flags names options without
// one. want is the exact number of positionals.
func Parse(args []string, want int, valued, flags []string) (Args, error) {
	a := Args{Values: map[string]string{}, Flags: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		s := args[i]
		if !strings.HasPrefix(s, "--") {
			a.Pos = append(a.Pos, s)
			continue
		}
		name, val, hasVal := strings.Cut(s[2:], "=")
		switch {
		case slices.Contains(flags, name) && !hasVal:
			a.Flags[name] = true
		case slices.Contains(valued, name) && hasVal:
			a.Values[name] = val
		case slices.Contains(valued, name) && i+1 < len(args):
			i++
			a.Values[name] = args[i]
		default:
			return a, fmt.Errorf("%w: unrecognized or incomplete option %s", ErrUsage, s)
		}
	}
	if len(a.Pos) != want {
		return a, fmt.Errorf("%w: expected %d arguments, got %d", ErrUsage, want, len(a.Pos))
	}
	return a, nil
}

// Resolve makes path absolute and resolves symlinks in its longest existing
// prefix, so it also works for a path that does not exist yet.
func Resolve(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rest := ""
	cur := abs
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// Within reports whether dst is dir or lies below it.
func Within(dst, dir string) bool {
	return dst == dir || strings.HasPrefix(dst, strings.TrimSuffix(dir, "/")+"/")
}

// Exists reports whether path exists (a dangling symlink counts).
func Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Glob returns the sorted names in dir that match pattern.
func Glob(dir, pattern string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(globEscape(dir), pattern))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	sort.Strings(names)
	return names, nil
}

func globEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)
	return r.Replace(s)
}

// WriteNew creates dir (which must not exist) with its parents, then writes
// each file into it.
func WriteNew(dir string, files map[string][]byte, order []string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	for _, name := range order {
		if err := os.WriteFile(filepath.Join(dir, name), files[name], 0o644); err != nil {
			return err
		}
	}
	return nil
}

// HelpError carries help text that the command prints on standard output
// before exiting with 0.
type HelpError struct{ Text string }

func (e HelpError) Error() string { return e.Text }

// Help returns the help text as a HelpError.
func Help(text string) error { return HelpError{text} }

// FindUp returns the first dir/rel that exists, walking up from the working
// directory; the tools run from inside the repository checkout.
func FindUp(rel string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		p := filepath.Join(dir, rel)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%s not found above the working directory: run inside the repository checkout", rel)
		}
		dir = parent
	}
}

// WriteJSON writes v as JSON and a newline, each level indented by indent
// ("" writes it on one line), without escaping <, > and &.
func WriteJSON(w io.Writer, v any, indent string) error {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	e.SetIndent("", indent)
	return e.Encode(v)
}

// WriteJSONFile writes v to path with WriteJSON.
func WriteJSONFile(path string, v any, indent string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = WriteJSON(f, v, indent)
	return errors.Join(err, f.Close())
}
