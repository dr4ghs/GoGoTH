package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gone = "\x00gone"

func put(t *testing.T, dir, rel, content string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func tagSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, t := range strings.Split(s, ",") {
		if t != "" {
			m[t] = true
		}
	}
	return m
}

// renderOne renders a single file and returns its output (or gone).
func renderOne(t *testing.T, name, in, tags string, set map[string]string) string {
	t.Helper()
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, name, in, 0o644)
	if _, err := Render(src, dst, tagSet(tags), set, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dst, strings.SplitN(name, "@", 2)[0]))
	if err != nil {
		return gone
	}
	return string(b)
}

func TestMarkers(t *testing.T) {
	tests := []struct{ name, in, tags, want string }{
		{"line keep", "a // [db]\nb\n", "db", "a\nb\n"},
		{"line drop", "a // [db]\nb\n", "", "b\n"},
		{"line negated", "a // [!db]\nb\n", "db", "b\n"},
		{"line negated keep", "a // [!db]\nb\n", "", "a\nb\n"},
		{"combined both", "a // [a][b]\n", "a,b", "a\n"},
		{"combined one", "a // [a][b]\n", "a", ""},
		{"line text after marker removed", "a  // [db] why\n", "db", "a\n"},
		{"block keep", "x\n// [sql] DSN default: see docs\nA\nB\n\nC\n", "sql", "x\nA\nB\n\nC\n"},
		{"block drop ends at blank", "x\n// [sql] DSN default: see docs\nA\nB\n\nC\n", "", "x\n\nC\n"},
		{"new block ends previous", "// [a]\nA\n// [b]\nB\n", "b", "B\n"},
		{"nested line in kept block", "// [a]\nX // [b]\nY\n", "a", "Y\n"},
		{"sql", "-- [postgres]\nCREATE;\n\nSELECT 1; -- [sqlite]\n", "postgres", "CREATE;\n"},
		{"html", "<p>x</p> <!-- [sessions] -->\ny\n", "", "y\n"},
		{"html kept", "<p>x</p> <!-- [sessions] -->\ny\n", "sessions", "<p>x</p>\ny\n"},
		{"hash", "FOO=1 # [sqlc][!api]\nBAR=2\n", "sqlc", "FOO=1\nBAR=2\n"},
		{"hash dropped", "FOO=1 # [sqlc][!api]\n", "sqlc,api", ""},
		{"hash block", "# [x]\nA=1\n", "", ""},
		{"non markers", "// [PostgreSQL] $1\nRUN a $([ \"$X\" = arm64 ] && echo a)\nx := []string{}\n# [ -f x ]\nhttp://h/#[a]\n", "",
			"// [PostgreSQL] $1\nRUN a $([ \"$X\" = arm64 ] && echo a)\nx := []string{}\n# [ -f x ]\nhttp://h/#[a]\n"},
		{"blank collapse", "\n\na\n\n\n\nb\n\n", "", "a\n\nb\n"},
		{"file-level kept", "// go-goth: [x][!y]\ncontent\n", "x", "content\n"},
		{"file-level skipped", "# go-goth: [x]\ncontent\n", "", gone},
		{"file-level html", "<!-- go-goth: [x] -->\n<p/>\n", "x", "<p/>\n"},
		{"file-level sql negated", "-- go-goth: [!x]\nS;\n", "x", gone},
		{"placeholders", "{{NAME}} {{version}} {{OTHER}}\n", "", "app {{version}} {{OTHER}}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := renderOne(t, "f.txt", tt.in, tt.tags, map[string]string{"NAME": "app"})
			if got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestVariants(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, "pkg/logger.go@zap", "package pkg\n// zap\n", 0o644)
	put(t, src, "pkg/logger.go@slog", "package pkg\n// slog\n", 0o644)
	put(t, src, "db.go@sql+!goose", "package a\n", 0o644)
	put(t, src, "x@!sessions", "no-sessions", 0o755)
	put(t, src, "plain", "p", 0o644)
	n, err := Render(src, dst, tagSet("zap,sql"), nil, false, io.Discard)
	if err != nil || n != 4 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	for _, f := range []string{"pkg/logger.go", "db.go", "x", "plain"} {
		if _, err := os.Stat(filepath.Join(dst, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "pkg/logger.go")); !strings.Contains(string(b), "zap") {
		t.Errorf("wrong variant: %s", b)
	}
	if fi, _ := os.Stat(filepath.Join(dst, "x")); fi.Mode().Perm() != 0o755 {
		t.Errorf("mode lost: %v", fi.Mode())
	}
	dst2 := t.TempDir()
	if _, err := Render(src, dst2, tagSet("sql,goose,sessions"), nil, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"db.go", "x", "pkg/logger.go"} {
		if _, err := os.Stat(filepath.Join(dst2, f)); err == nil {
			t.Errorf("unexpected %s", f)
		}
	}
}

func TestVariantConflict(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, "a@x", "1", 0o644)
	put(t, src, "a@y", "2", 0o644)
	if _, err := Render(src, dst, tagSet("x,y"), nil, false, io.Discard); err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Stat(filepath.Join(dst, "a")); err == nil {
		t.Fatal("nothing should be written")
	}
}

func TestNoOverwrite(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, "new.txt", "n", 0o644)
	put(t, src, "old.txt", "new", 0o644)
	put(t, dst, "old.txt", "keep", 0o644)
	_, err := Render(src, dst, nil, nil, false, io.Discard)
	var c ConflictError
	if !errors.As(err, &c) || len(c) != 1 {
		t.Fatalf("err=%v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "old.txt")); string(b) != "keep" {
		t.Error("overwritten")
	}
	if _, err := os.Stat(filepath.Join(dst, "new.txt")); err == nil {
		t.Error("partial write")
	}
}

func TestGofmt(t *testing.T) {
	got := renderOne(t, "m.go", "package a\nfunc  f( ) {\nx:=1 // [db]\n_=x\n}\n", "db", nil)
	if want := "package a\n\nfunc f() {\n\tx := 1\n\t_ = x\n}\n"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	// invalid Go: written unformatted, error reported
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, "bad.go", "package a\nfunc (\n", 0o644)
	if _, err := Render(src, dst, nil, nil, false, io.Discard); err == nil {
		t.Error("want gofmt error")
	}
	if _, err := os.Stat(filepath.Join(dst, "bad.go")); err != nil {
		t.Error("unformatted file should be written")
	}
}

func TestDryRun(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, src, "a/b.txt", "x", 0o644)
	var sb strings.Builder
	if _, err := Render(src, dst, nil, nil, true, &sb); err != nil {
		t.Fatal(err)
	}
	if sb.String() != "a/b.txt\n" {
		t.Errorf("got %q", sb.String())
	}
	if _, err := os.Stat(filepath.Join(dst, "a")); err == nil {
		t.Error("dry run wrote")
	}
}
