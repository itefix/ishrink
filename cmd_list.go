package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

const listUsage = `Usage: list_urls [file.json]

Arguments:
  file.json   JSON file name under the URL directory. If omitted, lists the
              JSON file names available there.

Examples:
  list_urls               # list available JSON files
  list_urls links.json    # list entries in links.json
`

func listCommand(cfg Config, args []string, out io.Writer) int {
	if len(args) == 1 && args[0] == "--help" {
		fmt.Fprint(out, listUsage)
		return 0
	}
	if len(args) > 1 {
		fmt.Fprint(out, listUsage)
		return 1
	}

	if len(args) == 0 {
		names, err := urlFiles(cfg.URLsDir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fail(out, "%v", err)
		}
		if len(names) == 0 {
			fmt.Fprintf(out, "No JSON files found in %s\n", cfg.URLsDir)
		}
		for _, name := range names {
			fmt.Fprintln(out, name)
		}
		return 0
	}

	// An absolute path under the URL directory is accepted too.
	fileName := strings.TrimPrefix(args[0], strings.TrimSuffix(cfg.URLsDir, "/")+"/")
	if err := checkFileName(fileName); err != nil {
		return fail(out, "%v", err)
	}
	path := filepath.Join(cfg.URLsDir, fileName)
	entries, err := readEntries(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fail(out, "File not found: %s", path)
	}
	if err != nil {
		return fail(out, "cannot read %s: %v", path, err)
	}

	const row = "%-24s %-8s %-20s %s\n"
	fmt.Fprintf(out, row, "SHORT", "STATUS", "EXPIRY", "URL")
	fmt.Fprintf(out, row, strings.Repeat("-", 24), strings.Repeat("-", 8), strings.Repeat("-", 20), "---")

	now := time.Now()
	var total, active, expired, invalid, noExpiry int
	for _, raw := range entries {
		// An entry is invalid if the server would skip it.
		e, parseErr := parseEntry(raw)
		m, mappingErr := newMapping(raw, fileName)
		status, expiry := "active", "-"
		if e.Expiry != "" {
			expiry = e.Expiry
		}
		switch {
		case parseErr != nil || mappingErr != nil:
			status = "invalid"
			invalid++
		case !m.activeAt(now):
			status = "expired"
			expired++
		default:
			active++
			if e.Expiry == "" {
				noExpiry++
			}
		}
		fmt.Fprintf(out, row, e.Short, status, expiry, e.URL)
		total++
	}

	fmt.Fprintf(out, "\nTotal entries: %d\nActive: %d | Expired: %d | Invalid: %d | No expiry: %d\n",
		total, active, expired, invalid, noExpiry)
	return 0
}
