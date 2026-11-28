package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	generatedLength   = 6
	generatedAttempts = 100
)

var (
	shortCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	targetPattern    = regexp.MustCompile(`^https?://`)
)

const addUsage = `Usage: add_url <file.json> <url> [OPTIONS]

Arguments:
  file.json   JSON file name under the URL directory (created if it does not exist)
  url         Target URL to redirect to

Options:
  --prefix PREFIX        Add prefix to the short code
  --suffix SUFFIX        Add suffix to the short code
  --short SHORT_CODE     Use a specific short code (no auto-generation)
  --desc DESCRIPTION     Add a description for this mapping
  --expiry DATETIME      Expiry in ISO 8601 format, UTC unless a zone is given
                         (e.g. 2026-12-31T23:59:59 or 2026-12-31T23:59:59+02:00)
  --verbose              Also show the file and its mappings
  --help                 Show this help message

Environment:
  SHORT_BASE_URL         Base URL for printed short links

Examples:
  add_url links.json https://github.com --prefix gh
  add_url links.json https://example.com --short ex
  add_url links.json https://docs.example.com --prefix docs --suffix site --desc "Documentation site"
  add_url links.json https://example.com/event --short evt --expiry 2026-12-31T23:59:59
  add_url links.json 'https://shop.example.net/pay?id=488&method=card'
`

type newEntry struct {
	Short       string `json:"short"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
	Expiry      string `json:"expiry,omitempty"`
}

func addCommand(cfg Config, args []string, out io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(out, addUsage)
		return 0
	}
	if len(args) < 2 {
		fmt.Fprint(out, addUsage)
		return 1
	}
	fileName, targetURL := args[0], args[1]

	var prefix, suffix, short, description, expiry string
	var verbose bool
	help, err := parseOptions(args[2:], flagSpec{
		values: map[string]*string{
			"--prefix": &prefix, "--suffix": &suffix, "--short": &short,
			"--desc": &description, "--expiry": &expiry,
		},
		switches: map[string]*bool{"--verbose": &verbose},
	})
	if err != nil {
		fail(out, "%v", err)
		fmt.Fprint(out, addUsage)
		return 1
	}
	if help {
		fmt.Fprint(out, addUsage)
		return 0
	}

	if err := checkFileName(fileName); err != nil {
		return fail(out, "%v", err)
	}
	if !targetPattern.MatchString(targetURL) || hasControl(targetURL) {
		return fail(out, "URL must start with http:// or https:// and contain no control characters")
	}
	if expiry != "" {
		if _, err := parseExpiry(expiry); err != nil {
			return fail(out, "--expiry must be a valid ISO 8601 date/time")
		}
	}
	// Check every user-supplied part before touching any file.
	for _, part := range []string{prefix, short, suffix} {
		if part != "" && !shortCodePattern.MatchString(part) {
			return fail(out, "short code can only contain letters, numbers, _ and -")
		}
	}

	if err := os.MkdirAll(cfg.URLsDir, 0o755); err != nil {
		return fail(out, "%v", err)
	}
	unlock, err := lockDir(cfg.URLsDir)
	if err != nil {
		return fail(out, "%v", err)
	}
	defer unlock()

	used, err := usedCodes(cfg.URLsDir)
	if err != nil {
		return fail(out, "%v", err)
	}
	if short == "" {
		if short, err = generateCode(prefix, suffix, used); err != nil {
			return fail(out, "%v", err)
		}
	} else {
		short = joinCode(prefix, short, suffix)
		if used[strings.ToLower(short)] {
			return fail(out, "Short code '%s' already exists (codes are not case sensitive)", short)
		}
	}

	path := filepath.Join(cfg.URLsDir, fileName)
	entries, err := readEntries(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail(out, "cannot read %s: %v", path, err)
	}
	var raw bytes.Buffer
	encoder := json.NewEncoder(&raw)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(newEntry{short, targetURL, description, expiry}); err != nil {
		return fail(out, "%v", err)
	}
	entries = append(entries, raw.Bytes())
	if err := writeFile(path, entries); err != nil {
		return fail(out, "%v", err)
	}

	shortURL := cfg.ShortBaseURL + "/" + short
	if !verbose {
		fmt.Fprintln(out, shortURL)
		return 0
	}
	fmt.Fprintf(out, "Added: /%s -> %s\nShort URL: %s\nFile: %s\n\nCurrent mappings:\n", short, targetURL, shortURL, path)
	for _, raw := range entries {
		if e, err := parseEntry(raw); err == nil {
			fmt.Fprintf(out, "  %s -> %s\n", e.Short, e.URL)
		}
	}
	return 0
}

// usedCodes returns the lower-cased short codes of all URL files, including
// expired ones. Files with invalid JSON are not considered.
func usedCodes(dir string) (map[string]bool, error) {
	names, err := urlFiles(dir)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, name := range names {
		entries, err := readEntries(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		for _, raw := range entries {
			if e, err := parseEntry(raw); err == nil {
				used[strings.ToLower(e.Short)] = true
			}
		}
	}
	return used, nil
}

func joinCode(prefix, code, suffix string) string {
	if prefix != "" {
		code = prefix + "_" + code
	}
	if suffix != "" {
		code += "_" + suffix
	}
	return code
}

// generateCode returns an unused code made of random lower-case letters.
func generateCode(prefix, suffix string, used map[string]bool) (string, error) {
	letters := big.NewInt(26)
	for attempt := 0; attempt < generatedAttempts; attempt++ {
		random := make([]byte, generatedLength)
		for i := range random {
			n, err := rand.Int(rand.Reader, letters)
			if err != nil {
				return "", err
			}
			random[i] = 'a' + byte(n.Int64())
		}
		if code := joinCode(prefix, string(random), suffix); !used[strings.ToLower(code)] {
			return code, nil
		}
	}
	return "", fmt.Errorf("could not generate a unique short code after %d attempts; use --short to provide one", generatedAttempts)
}
