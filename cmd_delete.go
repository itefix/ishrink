package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

const deleteUsage = `Usage: delete_url <file.json> <short|pattern> [OPTIONS]

Arguments:
  file.json         JSON file name under the URL directory
  short|pattern     Short code to delete (exact, case sensitive)

Options:
  --wildcard        Treat the second argument as a wildcard pattern (* and ?)
  --dry-run         Show what would be removed without writing changes
  --help            Show this help message

Examples:
  delete_url links.json gh
  delete_url links.json 'gh_*' --wildcard
  delete_url links.json 'promo-2026-*' --wildcard --dry-run
`

func deleteCommand(cfg Config, args []string, out io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(out, deleteUsage)
		return 0
	}
	if len(args) < 2 {
		fmt.Fprint(out, deleteUsage)
		return 1
	}
	fileName, pattern := args[0], args[1]

	var wildcard, dryRun bool
	help, err := parseOptions(args[2:], flagSpec{
		switches: map[string]*bool{"--wildcard": &wildcard, "--dry-run": &dryRun},
	})
	if err != nil {
		fail(out, "%v", err)
		fmt.Fprint(out, deleteUsage)
		return 1
	}
	if help {
		fmt.Fprint(out, deleteUsage)
		return 0
	}
	if err := checkFileName(fileName); err != nil {
		return fail(out, "%v", err)
	}

	match := func(code string) bool { return code == pattern }
	if wildcard {
		match = globPattern(pattern).MatchString
	}

	path := filepath.Join(cfg.URLsDir, fileName)
	if !dryRun {
		unlock, err := lockDir(cfg.URLsDir)
		if errors.Is(err, fs.ErrNotExist) {
			return fail(out, "File not found: %s", path)
		}
		if err != nil {
			return fail(out, "%v", err)
		}
		defer unlock()
	}
	entries, err := readEntries(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(out, "File not found: %s", path)
	}
	if err != nil {
		return fail(out, "cannot read %s: %v", path, err)
	}

	var kept []json.RawMessage
	var removed []Entry
	for _, raw := range entries {
		if e, err := parseEntry(raw); err == nil && match(e.Short) {
			removed = append(removed, e)
		} else {
			kept = append(kept, raw)
		}
	}
	if len(removed) == 0 {
		if wildcard {
			fmt.Fprintf(out, "No matching entries found for wildcard pattern: %s\n", pattern)
		} else {
			fmt.Fprintf(out, "No entry found for short code: %s\n", pattern)
		}
		return 0
	}

	fmt.Fprintln(out, "Matched entries:")
	for _, e := range removed {
		fmt.Fprintf(out, "  %s -> %s\n", e.Short, e.URL)
	}
	if dryRun {
		fmt.Fprintf(out, "\nDry run: %d entries would be removed.\n", len(removed))
		return 0
	}
	if err := writeFile(path, kept); err != nil {
		return fail(out, "%v", err)
	}
	fmt.Fprintf(out, "\nDeleted %d entries from %s\n", len(removed), path)
	return 0
}

// globPattern converts a pattern with the wildcards * and ? into an anchored
// regular expression.
func globPattern(glob string) *regexp.Regexp {
	quoted := regexp.QuoteMeta(glob)
	quoted = strings.ReplaceAll(quoted, `\*`, ".*")
	quoted = strings.ReplaceAll(quoted, `\?`, ".")
	return regexp.MustCompile("^" + quoted + "$")
}
