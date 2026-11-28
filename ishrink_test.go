package main

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testConfig(t *testing.T, env map[string]string) Config {
	t.Helper()
	cfg := loadConfig(func(name string) string { return env[name] })
	cfg.URLsDir = t.TempDir()
	return cfg
}

func write(t *testing.T, cfg Config, name, content string) {
	t.Helper()
	// Replace atomically, so that every write changes the file's identity.
	temp := filepath.Join(cfg.URLsDir, ".test.tmp")
	if err := os.WriteFile(temp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, filepath.Join(cfg.URLsDir, name)); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, cfg Config, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(cfg.URLsDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func newTestStore(t *testing.T, cfg Config) (*Store, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	store := NewStore(cfg.URLsDir, log.New(logs, "", 0))
	refresh(t, store)
	return store, logs
}

func refresh(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
}

func get(h http.Handler, method, uri string) (int, string) {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, uri, nil))
	return w.Code, w.Header().Get("Location")
}

func run(cfg Config, c command, args ...string) (int, string) {
	var out bytes.Buffer
	status := c(cfg, args, &out)
	return status, out.String()
}

func TestParseExpiry(t *testing.T) {
	end := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	for _, value := range []string{
		"2026-12-31T23:59:59", "2026-12-31 23:59:59", "2026-12-31T23:59:59Z",
		"2027-01-01T01:59:59+02:00", "2027-01-01T01:59:59+0200", "2027-01-01T01:59:59+02",
		"@1798761599",
	} {
		if got, err := parseExpiry(value); err != nil || !got.Equal(end) {
			t.Errorf("parseExpiry(%q) = %v, %v; want %v", value, got, err, end)
		}
	}
	for _, value := range []string{"2026-12-31", "2026-12-31T23", "2026-12-31T23:59", "2026-12-31T23:59Z", "2026-12-31T23:59:59.5Z"} {
		if _, err := parseExpiry(value); err != nil {
			t.Errorf("parseExpiry(%q): %v", value, err)
		}
	}
	for _, value := range []string{"", "tomorrow", "23:59", "2026-02-30", "2026-13-01", "@x"} {
		if got, err := parseExpiry(value); err == nil {
			t.Errorf("parseExpiry(%q) = %v, want error", value, got)
		}
	}
}

func TestRedirects(t *testing.T) {
	cfg := testConfig(t, nil)
	write(t, cfg, "a.json", `[
		{"short": "gh", "url": "https://github.com"},
		{"short": "odata", "url": "https://example.com/p?$filter=1&q=\"x\""},
		{"short": "promo/2026", "url": "https://example.com/promo"},
		{"short": "`+strings.Repeat("a", 200)+`", "url": "https://example.com/long"}
	]`)
	write(t, cfg, "single.json", `{"short": "one", "url": "https://example.com/one"}`)
	store, _ := newTestStore(t, cfg)
	h := newHandler(store, cfg, io.Discard)

	for uri, want := range map[string]string{
		"/gh":                          "https://github.com",
		"/GH":                          "https://github.com",
		"/gh/":                         "https://github.com",
		"/gh?utm=1":                    "https://github.com",
		"/one":                         "https://example.com/one",
		"/odata":                       `https://example.com/p?$filter=1&q="x"`,
		"/promo/2026":                  "https://example.com/promo",
		"/" + strings.Repeat("a", 200): "https://example.com/long",
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			if status, location := get(h, method, uri); status != http.StatusFound || location != want {
				t.Errorf("%s %s = %d %q, want 302 %q", method, uri, status, location, want)
			}
		}
	}
	for _, uri := range []string{"/", "/?x=1", "/nope", "/gh//", "//gh", "/gh/x"} {
		if status, location := get(h, http.MethodGet, uri); status != http.StatusNotFound || location != "" {
			t.Errorf("GET %s = %d %q, want 404", uri, status, location)
		}
	}
}

func TestHomeAndForwardedQuery(t *testing.T) {
	cfg := testConfig(t, map[string]string{"HOME_REDIRECT_URL": "https://example.org", "FORWARD_QUERY": "true"})
	write(t, cfg, "a.json", `[
		{"short": "plain", "url": "https://example.com/p"},
		{"short": "query", "url": "https://example.com/p?a=1#top"}
	]`)
	store, _ := newTestStore(t, cfg)
	h := newHandler(store, cfg, io.Discard)

	for uri, want := range map[string]string{
		"/":          "https://example.org",
		"/plain":     "https://example.com/p",
		"/plain?b=2": "https://example.com/p?b=2",
		"/query?b=2": "https://example.com/p?a=1&b=2#top",
	} {
		if _, location := get(h, http.MethodGet, uri); location != want {
			t.Errorf("GET %s -> %q, want %q", uri, location, want)
		}
	}
}

func TestAccessLogQuotesClientValues(t *testing.T) {
	cfg := testConfig(t, nil)
	store, _ := newTestStore(t, cfg)
	var logs bytes.Buffer
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.Header.Set("User-Agent", "a\"\nforged")
	newHandler(store, cfg, &logs).ServeHTTP(httptest.NewRecorder(), r)
	if got := logs.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, `"GET /x HTTP/1.1" 404`) {
		t.Errorf("access log = %q", got)
	}
}

func TestExpiryAppliesWithoutReload(t *testing.T) {
	cfg := testConfig(t, nil)
	write(t, cfg, "a.json", `[{"short": "e", "url": "https://example.com", "expiry": "2030-01-01T00:00:00"}]`)
	store, _ := newTestStore(t, cfg)
	before := time.Date(2029, 12, 31, 23, 59, 59, 0, time.UTC)
	if _, ok := store.Lookup("e", before); !ok {
		t.Error("not found before expiry")
	}
	if _, ok := store.Lookup("e", before.Add(2*time.Second)); ok {
		t.Error("found after expiry")
	}
}

func TestBadEntriesAreSkipped(t *testing.T) {
	cfg := testConfig(t, nil)
	write(t, cfg, "a.json", `[
		"text",
		{"short": 5, "url": "https://example.com"},
		{"short": "nourl"},
		{"short": "a b", "url": "https://example.com"},
		{"short": "crlf", "url": "https://example.com/\r\nX: y"},
		{"short": "when", "url": "https://example.com", "expiry": "soon"},
		{"short": "good", "url": "https://example.com/good"}
	]`)
	write(t, cfg, "broken.json", `[`)
	store, logs := newTestStore(t, cfg)

	if _, ok := store.Lookup("good", time.Now()); !ok {
		t.Error("good entry not loaded")
	}
	for _, code := range []string{"nourl", "a b", "crlf", "when"} {
		if _, ok := store.Lookup(code, time.Now()); ok {
			t.Errorf("%q should have been skipped", code)
		}
	}
	if got := strings.Count(logs.String(), "skipped"); got != 7 {
		t.Errorf("logged %d skips, want 7:\n%s", got, logs)
	}
}

func TestDuplicates(t *testing.T) {
	cfg := testConfig(t, nil)
	write(t, cfg, "a.json", `[
		{"short": "x", "url": "https://example.com/old", "expiry": "2000-01-01"},
		{"short": "y", "url": "https://example.com/first"}
	]`)
	write(t, cfg, "b.json", `[
		{"short": "X", "url": "https://example.com/new"},
		{"short": "Y", "url": "https://example.com/second"}
	]`)
	store, logs := newTestStore(t, cfg)
	for code, want := range map[string]string{"x": "https://example.com/new", "y": "https://example.com/first"} {
		if got, _ := store.Lookup(code, time.Now()); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", code, got, want)
		}
	}
	if !strings.Contains(logs.String(), "duplicate short code") {
		t.Error("duplicates not logged")
	}
}

func TestReload(t *testing.T) {
	cfg := testConfig(t, nil)
	store, _ := newTestStore(t, cfg)
	expect := func(code, want string) {
		t.Helper()
		refresh(t, store)
		if got, _ := store.Lookup(code, time.Now()); got != want {
			t.Errorf("Lookup(%q) = %q, want %q", code, got, want)
		}
	}

	write(t, cfg, "a.json", `[{"short": "x", "url": "https://example.com/1"}]`)
	expect("x", "https://example.com/1")
	write(t, cfg, "a.json", `[{"short": "x", "url": "https://example.com/2"}]`)
	expect("x", "https://example.com/2")
	// A file broken while being edited keeps its last good content.
	write(t, cfg, "a.json", `[{"short": "x",`)
	expect("x", "https://example.com/2")
	write(t, cfg, "b.json", `[{"short": "z", "url": "https://example.com/z"}]`)
	expect("x", "https://example.com/2")
	expect("z", "https://example.com/z")
	if err := os.Remove(filepath.Join(cfg.URLsDir, "a.json")); err != nil {
		t.Fatal(err)
	}
	expect("x", "")

	// An unreadable directory keeps the loaded redirects.
	if err := os.RemoveAll(cfg.URLsDir); err != nil {
		t.Fatal(err)
	}
	if err := store.Refresh(); err == nil {
		t.Error("Refresh of a missing directory succeeded")
	}
	if _, ok := store.Lookup("z", time.Now()); !ok {
		t.Error("redirects were dropped")
	}
}

func TestAdd(t *testing.T) {
	cfg := testConfig(t, map[string]string{"SHORT_BASE_URL": "https://s.example.org/"})
	write(t, cfg, "a.json", `{"url": "https://example.com", "short": "Old", "note": "kept"}`)

	status, out := run(cfg, addCommand, "a.json", "https://example.com/?a=1&b=<2>", "--short", "new", "--desc", "d", "--expiry", "2030-01-01")
	if status != 0 || out != "https://s.example.org/new\n" {
		t.Fatalf("add = %d %q", status, out)
	}
	want := `[
  {
    "url": "https://example.com",
    "short": "Old",
    "note": "kept"
  },
  {
    "short": "new",
    "url": "https://example.com/?a=1&b=<2>",
    "description": "d",
    "expiry": "2030-01-01"
  }
]
`
	if got := read(t, cfg, "a.json"); got != want {
		t.Errorf("file =\n%s\nwant\n%s", got, want)
	}

	status, out = run(cfg, addCommand, "b.json", "https://example.com", "--prefix", "p", "--suffix", "s")
	if status != 0 || !strings.HasPrefix(out, "https://s.example.org/p_") || !strings.HasSuffix(out, "_s\n") {
		t.Errorf("generated add = %d %q", status, out)
	}
	status, out = run(cfg, addCommand, "b.json", "https://example.com", "--short", "v", "--verbose")
	if status != 0 || !strings.Contains(out, "Added: /v -> https://example.com") || !strings.Contains(out, "Current mappings:") {
		t.Errorf("verbose add = %d %q", status, out)
	}
}

func TestAddErrors(t *testing.T) {
	cfg := testConfig(t, nil)
	write(t, cfg, "a.json", `[{"short": "gh", "url": "https://example.com"}]`)
	write(t, cfg, "broken.json", `[`)
	const u = "https://example.com"

	for name, args := range map[string][]string{
		"duplicate":         {"b.json", u, "--short", "gh"},
		"duplicate by case": {"b.json", u, "--short", "GH"},
		"path":              {"../a.json", u},
		"not json":          {"links", u},
		"hidden":            {".a.json", u},
		"scheme":            {"b.json", "ftp://example.com"},
		"control":           {"b.json", u + "\nx"},
		"expiry":            {"b.json", u, "--expiry", "soon"},
		"code":              {"b.json", u, "--short", "a/b"},
		"prefix":            {"b.json", u, "--prefix", "a b"},
		"missing value":     {"b.json", u, "--short"},
		"unknown option":    {"b.json", u, "--nope"},
		"invalid file":      {"broken.json", u},
		"too few":           {"b.json"},
	} {
		if status, out := run(cfg, addCommand, args...); status != 1 {
			t.Errorf("%s: status %d, output %q", name, status, out)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg.URLsDir, "b.json")); !os.IsNotExist(err) {
		t.Error("a rejected command created a file")
	}
	if got := read(t, cfg, "broken.json"); got != "[" {
		t.Errorf("invalid file was changed to %q", got)
	}
}

func TestConcurrentAdds(t *testing.T) {
	cfg := testConfig(t, nil)
	const n = 30
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if status, out := run(cfg, addCommand, "a.json", "https://example.com"); status != 0 {
				t.Error(out)
			}
		}()
	}
	wg.Wait()
	entries, err := readEntries(filepath.Join(cfg.URLsDir, "a.json"))
	if err != nil || len(entries) != n {
		t.Fatalf("got %d entries (%v), want %d", len(entries), err, n)
	}
}

func TestList(t *testing.T) {
	cfg := testConfig(t, nil)
	if _, out := run(cfg, listCommand); !strings.HasPrefix(out, "No JSON files found") {
		t.Errorf("empty list = %q", out)
	}
	write(t, cfg, "a.json", `[
		{"short": "on", "url": "https://example.com"},
		{"short": "off", "url": "https://example.com", "expiry": "2000-01-01"},
		{"short": "bad", "url": "https://example.com", "expiry": "soon"}
	]`)
	if _, out := run(cfg, listCommand); out != "a.json\n" {
		t.Errorf("file list = %q", out)
	}
	for _, name := range []string{"a.json", filepath.Join(cfg.URLsDir, "a.json")} {
		status, out := run(cfg, listCommand, name)
		if status != 0 || !strings.Contains(out, "Active: 1 | Expired: 1 | Invalid: 1 | No expiry: 1") {
			t.Errorf("list %s = %d %q", name, status, out)
		}
	}
	if status, _ := run(cfg, listCommand, "missing.json"); status != 1 {
		t.Error("listing a missing file succeeded")
	}
}

func TestDelete(t *testing.T) {
	cfg := testConfig(t, nil)
	write(t, cfg, "a.json", `[
		{"short": "gh_a", "url": "https://example.com/a"},
		{"short": "gh_b", "url": "https://example.com/b"},
		{"short": "keep", "url": "https://example.com/k"}
	]`)
	before := read(t, cfg, "a.json")

	status, out := run(cfg, deleteCommand, "a.json", "gh_*", "--wildcard", "--dry-run")
	if status != 0 || !strings.Contains(out, "2 entries would be removed") || read(t, cfg, "a.json") != before {
		t.Errorf("dry run = %d %q", status, out)
	}
	status, out = run(cfg, deleteCommand, "a.json", "GH_A")
	if status != 0 || !strings.Contains(out, "No entry found") {
		t.Errorf("case mismatch = %d %q", status, out)
	}
	status, out = run(cfg, deleteCommand, "a.json", "gh_?", "--wildcard")
	if status != 0 || !strings.Contains(out, "Deleted 2 entries") {
		t.Errorf("delete = %d %q", status, out)
	}
	if status, _ = run(cfg, deleteCommand, "a.json", "keep"); status != 0 || read(t, cfg, "a.json") != "[]\n" {
		t.Errorf("file = %q", read(t, cfg, "a.json"))
	}
	if status, _ = run(cfg, deleteCommand, "missing.json", "x"); status != 1 {
		t.Error("deleting from a missing file succeeded")
	}
}

func TestServerConfig(t *testing.T) {
	if err := testConfig(t, nil).validateServer(); err != nil {
		t.Errorf("defaults: %v", err)
	}
	for name, value := range map[string]string{
		"HTTP_PORT": "70000", "BIND_ADDRESS": "host", "HOME_REDIRECT_URL": "nope", "FORWARD_QUERY": "maybe",
	} {
		if err := testConfig(t, map[string]string{name: value}).validateServer(); err == nil {
			t.Errorf("%s=%q accepted", name, value)
		}
	}
}

func TestDispatch(t *testing.T) {
	dir := t.TempDir()
	getenv := func(name string) string {
		return map[string]string{"URLS_DIR": dir, "HOME_REDIRECT_URL": "nope"}[name]
	}
	for _, c := range []struct {
		argv   []string
		status int
		output string
	}{
		{[]string{"/usr/local/bin/list_urls"}, 0, "No JSON files"},
		{[]string{"ishrink", "list_urls"}, 0, "No JSON files"},
		{[]string{"ishrink", "--version"}, 0, strings.TrimSpace(versionFile)},
		{[]string{"ishrink", "bogus"}, 1, "Usage:"},
		{[]string{"ishrink"}, 1, "invalid HOME_REDIRECT_URL"},
	} {
		var out bytes.Buffer
		status := dispatch(context.Background(), c.argv, getenv, &out, &out)
		if status != c.status || !strings.Contains(out.String(), c.output) {
			t.Errorf("%v = %d %q", c.argv, status, out.String())
		}
	}
}
