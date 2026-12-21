package main

import (
	"github.com/spf13/viper"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chdirTemp switches into a fresh temp dir (file names must be relative).
func chdirTemp(t *testing.T) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func TestBuildGistStdin(t *testing.T) {
	g, err := buildGist(nil, strings.NewReader("hello"), false)
	if err != nil {
		t.Fatal(err)
	}
	if *g.Public {
		t.Error("gist should be private")
	}
	f, ok := g.Files["stdin"]
	if !ok || len(g.Files) != 1 {
		t.Fatalf("unexpected files: %v", g.Files)
	}
	if *f.Content != "hello" {
		t.Errorf("content = %q", *f.Content)
	}
}

func TestBuildGistFiles(t *testing.T) {
	chdirTemp(t)
	if err := os.WriteFile("a.txt", []byte("A"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("b.txt", []byte("B"), 0644); err != nil {
		t.Fatal(err)
	}

	// stdin must be ignored when files are given
	g, err := buildGist([]string{"a.txt", "b.txt"}, strings.NewReader("ignored"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !*g.Public {
		t.Error("gist should be public")
	}
	if len(g.Files) != 2 || *g.Files["a.txt"].Content != "A" || *g.Files["b.txt"].Content != "B" {
		t.Errorf("unexpected files: %v", g.Files)
	}
}

func TestBuildGistRejectsSubdirectory(t *testing.T) {
	if _, err := buildGist([]string{"dir/a.txt"}, nil, false); err == nil {
		t.Error("expected error for file in subdirectory")
	}
}

func TestBuildGistMissingFile(t *testing.T) {
	chdirTemp(t)
	if _, err := buildGist([]string{"missing.txt"}, nil, false); err == nil {
		t.Error("expected error for missing file")
	}
}

func TestReadConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pastebin.toml"), []byte("token = \"abc\"\npublic = true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	v := viper.New()
	if err := readConfig(v, dir); err != nil {
		t.Fatal(err)
	}
	if v.GetString("token") != "abc" || !v.GetBool("public") {
		t.Errorf("config not read: %v", v.AllSettings())
	}
}

func TestReadConfigMissingFileIsFine(t *testing.T) {
	v := viper.New()
	if err := readConfig(v, t.TempDir()); err != nil {
		t.Errorf("missing config must not be an error: %v", err)
	}
}

func TestReadConfigInvalidFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pastebin.toml"), []byte("token = = broken"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := readConfig(viper.New(), dir); err == nil {
		t.Error("expected error for invalid config")
	}
}

func TestRequireToken(t *testing.T) {
	for _, tok := range []string{"", "  "} {
		if err := requireToken(tok); err == nil {
			t.Errorf("token %q should be rejected", tok)
		}
	}
	if err := requireToken("abc"); err != nil {
		t.Errorf("valid token rejected: %v", err)
	}
}

func TestBuildGistAcceptsDotSlash(t *testing.T) {
	chdirTemp(t)
	if err := os.WriteFile("a.txt", []byte("A"), 0644); err != nil {
		t.Fatal(err)
	}
	g, err := buildGist([]string{"./a.txt"}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := g.Files["a.txt"]; !ok || *c.Content != "A" {
		t.Errorf("unexpected files: %v", g.Files)
	}
}

func TestBuildGistRejectsParentDir(t *testing.T) {
	if _, err := buildGist([]string{"../a.txt"}, nil, false); err == nil {
		t.Error("expected error for ../a.txt")
	}
}
