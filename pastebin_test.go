package main

import (
	"context"
	"encoding/json"
	"github.com/google/go-github/v93/github"
	"github.com/spf13/viper"
	"net/http"
	"net/http/httptest"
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
	if f.Content != "hello" {
		t.Errorf("content = %q", f.Content)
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
	if len(g.Files) != 2 || g.Files["a.txt"].Content != "A" || g.Files["b.txt"].Content != "B" {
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
	if c, ok := g.Files["a.txt"]; !ok || c.Content != "A" {
		t.Errorf("unexpected files: %v", g.Files)
	}
}

func TestBuildGistRejectsParentDir(t *testing.T) {
	if _, err := buildGist([]string{"../a.txt"}, nil, false); err == nil {
		t.Error("expected error for ../a.txt")
	}
}

func newTestClient(t *testing.T, h http.HandlerFunc) *github.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	base := srv.URL + "/"
	client, err := github.NewClient(github.WithAuthToken("tok"), github.WithURLs(&base, &base))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestPostGist(t *testing.T) {
	var got map[string]any
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/gists" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("unexpected auth header %q", r.Header.Get("Authorization"))
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"html_url":"https://gist.github.com/x/1"}`))
	})

	req, err := buildGist(nil, strings.NewReader("hello"), true)
	if err != nil {
		t.Fatal(err)
	}
	url, err := postGist(context.Background(), client, req)
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://gist.github.com/x/1" {
		t.Errorf("url = %q", url)
	}
	if got["public"] != true {
		t.Errorf("public = %v", got["public"])
	}
	files, _ := got["files"].(map[string]any)
	stdin, _ := files["stdin"].(map[string]any)
	if stdin["content"] != "hello" {
		t.Errorf("unexpected body: %v", got)
	}
}

func TestPostGistAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message":"Bad credentials"}`))
	})
	req, _ := buildGist(nil, strings.NewReader("x"), false)
	if _, err := postGist(context.Background(), client, req); err == nil || !strings.Contains(err.Error(), "Bad credentials") {
		t.Errorf("expected api error, got %v", err)
	}
}

func TestPostGistWithoutURL(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{}`))
	})
	req, _ := buildGist(nil, strings.NewReader("x"), false)
	if _, err := postGist(context.Background(), client, req); err == nil {
		t.Error("expected error for missing url")
	}
}

func writeConfig(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pastebin.toml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestReadConfigPrefersEarlierDirs(t *testing.T) {
	root := t.TempDir()
	preferred, legacy := filepath.Join(root, "new"), filepath.Join(root, "old")
	writeConfig(t, preferred, "token = \"new\"\n")
	writeConfig(t, legacy, "token = \"old\"\n")

	v := viper.New()
	if err := readConfig(v, preferred, legacy); err != nil {
		t.Fatal(err)
	}
	if v.GetString("token") != "new" {
		t.Errorf("token = %q, want the one of the first dir", v.GetString("token"))
	}
}

func TestReadConfigFallsBackToLaterDirs(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "old")
	writeConfig(t, legacy, "token = \"old\"\n")

	v := viper.New()
	if err := readConfig(v, filepath.Join(root, "new"), legacy); err != nil {
		t.Fatal(err)
	}
	if v.GetString("token") != "old" {
		t.Errorf("token = %q, want the legacy one", v.GetString("token"))
	}
}

func TestConfigDirs(t *testing.T) {
	cfg := t.TempDir()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", home)

	dirs := configDirs()
	want := []string{filepath.Join(cfg, "pastebin"), filepath.Join(home, ".pastebin")}
	if len(dirs) != 2 || dirs[0] != want[0] || dirs[1] != want[1] {
		t.Errorf("got %v, want %v", dirs, want)
	}
}
