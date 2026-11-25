package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const term = `!?[a-z0-9_=.-]+`

var (
	termRe    = regexp.MustCompile(`\[(` + term + `)\]`)
	markerRe  = regexp.MustCompile(`(?:^|\s)(?://|#|--|<!--)\s*((?:\[` + term + `\])+)`)
	fileRe    = regexp.MustCompile(`^\s*(?://|#|--|<!--)\s*go-goth:\s*((?:\[` + term + `\])+)`)
	variantRe = regexp.MustCompile(`^(.+)@(` + term + `(?:\+` + term + `)*)$`)
)

// ConflictError lists destination paths that already exist.
type ConflictError []string

func (c ConflictError) Error() string {
	return "destination files already exist:\n  " + strings.Join(c, "\n  ")
}

func match(terms []string, tags map[string]bool) bool {
	for _, t := range terms {
		if neg, ok := strings.CutPrefix(t, "!"); ok {
			if tags[neg] {
				return false
			}
		} else if !tags[t] {
			return false
		}
	}
	return true
}

func bracketTerms(s string) []string {
	var ts []string
	for _, m := range termRe.FindAllStringSubmatch(s, -1) {
		ts = append(ts, m[1])
	}
	return ts
}

// renderText applies file-, block- and line-level markers. ok=false: skip file.
func renderText(s string, tags map[string]bool) (res string, ok bool) {
	lines := strings.Split(s, "\n")
	if m := fileRe.FindStringSubmatch(lines[0]); m != nil {
		if !match(bracketTerms(m[1]), tags) {
			return "", false
		}
		lines = lines[1:]
	}
	var out []string
	inBlock, keep := false, true
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			inBlock = false
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		m := markerRe.FindStringSubmatchIndex(l)
		if m != nil && strings.TrimSpace(l[:m[0]]) == "" { // block marker
			inBlock, keep = true, match(bracketTerms(l[m[2]:m[3]]), tags)
			continue
		}
		if inBlock && !keep {
			continue
		}
		if m != nil {
			if !match(bracketTerms(l[m[2]:m[3]]), tags) {
				continue
			}
			l = strings.TrimRight(l[:m[0]], " \t")
		}
		out = append(out, l)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return "", true
	}
	return strings.Join(out, "\n") + "\n", true
}

type outFile struct {
	data []byte
	mode fs.FileMode
}

// Render renders src into dst. Returns files written (or listed when dry).
// A ConflictError means nothing was written; other errors may be partial (gofmt failures).
func Render(src, dst string, tags map[string]bool, set map[string]string, dry bool, w io.Writer) (int, error) {
	var pairs []string
	for k, v := range set {
		pairs = append(pairs, "{{"+k+"}}", v)
	}
	repl := strings.NewReplacer(pairs...)
	files := map[string]outFile{}
	var errs []error

	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if m := variantRe.FindStringSubmatch(rel); m != nil {
			if !match(strings.Split(m[2], "+"), tags) {
				return nil
			}
			rel = m[1]
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !bytes.ContainsRune(data, 0) { // binary files are copied verbatim
			txt, ok := renderText(string(data), tags)
			if !ok {
				return nil
			}
			data = []byte(repl.Replace(txt))
			if strings.HasSuffix(rel, ".go") {
				if f, err := format.Source(data); err != nil {
					errs = append(errs, fmt.Errorf("gofmt %s: %w", rel, err))
				} else {
					data = f
				}
			}
		}
		if _, dup := files[rel]; dup {
			return fmt.Errorf("multiple variants match output %s", rel)
		}
		files[rel] = outFile{data, info.Mode().Perm()}
		return nil
	})
	if err != nil {
		return 0, err
	}

	paths := make([]string, 0, len(files))
	var conflicts ConflictError
	for rel := range files {
		paths = append(paths, rel)
		if _, err := os.Lstat(filepath.Join(dst, rel)); err == nil {
			conflicts = append(conflicts, filepath.Join(dst, rel))
		}
	}
	sort.Strings(paths)
	sort.Strings(conflicts)
	if len(conflicts) > 0 {
		return 0, conflicts
	}
	for _, rel := range paths {
		if dry {
			fmt.Fprintln(w, rel)
			continue
		}
		f, p := files[rel], filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return 0, err
		}
		if err := os.WriteFile(p, f.data, f.mode); err != nil {
			return 0, err
		}
	}
	return len(paths), errors.Join(errs...)
}
