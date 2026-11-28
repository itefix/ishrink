package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type target struct {
	url    string
	expiry time.Time // zero if the mapping does not expire
	source string
}

func (t target) activeAt(now time.Time) bool {
	return t.expiry.IsZero() || !now.After(t.expiry)
}

// table maps a lower-cased short code to its targets in order of precedence.
type table map[string][]target

type mapping struct {
	code string
	target
}

// Store holds the redirects loaded from the URL files. Lookup is safe for
// concurrent use; Refresh must be called from one goroutine at a time.
type Store struct {
	dir     string
	log     *log.Logger
	current atomic.Pointer[table]

	signature string
	loaded    bool
	// files keeps the last successfully read mappings of each file.
	files map[string][]mapping
}

// NewStore returns an empty store for the URL files in dir.
func NewStore(dir string, logger *log.Logger) *Store {
	s := &Store{dir: dir, log: logger, files: map[string][]mapping{}}
	s.current.Store(&table{})
	return s
}

// Lookup returns the target of a short code. Codes are matched ignoring case.
func (s *Store) Lookup(code string, now time.Time) (string, bool) {
	for _, t := range (*s.current.Load())[strings.ToLower(code)] {
		if t.activeAt(now) {
			return t.url, true
		}
	}
	return "", false
}

// urlFiles returns the names of the JSON files in dir, sorted. Hidden files
// are ignored.
func urlFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".json") {
			continue
		}
		// Stat follows symbolic links.
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// Refresh reloads the redirects if any URL file was added, changed or removed.
// A file that cannot be read keeps its previously loaded mappings.
func (s *Store) Refresh() error {
	names, err := urlFiles(s.dir)
	if err != nil {
		return err
	}

	var signature strings.Builder
	for _, name := range names {
		info, err := os.Stat(filepath.Join(s.dir, name))
		if err != nil {
			continue // removed since it was listed; seen on the next call
		}
		// Inode and owner catch replaced files and repaired permissions.
		var inode, owner, group uint64
		if stat, ok := info.Sys().(*syscall.Stat_t); ok {
			inode, owner, group = uint64(stat.Ino), uint64(stat.Uid), uint64(stat.Gid)
		}
		fmt.Fprintf(&signature, "%q %d %d %d %v %d %d\n",
			name, info.Size(), info.ModTime().UnixNano(), inode, info.Mode(), owner, group)
	}
	if s.loaded && signature.String() == s.signature {
		return nil
	}

	files := make(map[string][]mapping, len(names))
	for _, name := range names {
		mappings, err := s.readMappings(name)
		if err != nil {
			previous, ok := s.files[name]
			if ok {
				s.log.Printf("ERROR: %s: %v (keeping its previous %d entries)", name, err, len(previous))
				files[name] = previous
			} else {
				s.log.Printf("ERROR: %s: %v (file skipped)", name, err)
			}
			continue
		}
		files[name] = mappings
	}

	next := table{}
	for _, name := range names {
		for _, m := range files[name] {
			key := strings.ToLower(m.code)
			if earlier := next[key]; len(earlier) > 0 {
				s.log.Printf("WARNING: duplicate short code %q in %s (already defined in %s); the first active definition wins",
					m.code, name, earlier[0].source)
			}
			next[key] = append(next[key], m.target)
		}
	}

	s.current.Store(&next)
	s.files, s.signature, s.loaded = files, signature.String(), true
	s.log.Printf("Loaded %d short codes from %d files", len(next), len(files))
	return nil
}

// readMappings returns the usable entries of one file. Unusable entries are
// logged and skipped.
func (s *Store) readMappings(name string) ([]mapping, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return nil, err
	}
	raws, err := parseFile(data)
	if err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	mappings := make([]mapping, 0, len(raws))
	for i, raw := range raws {
		m, err := newMapping(raw, name)
		if err != nil {
			s.log.Printf("WARNING: %s: entry %d skipped: %v", name, i+1, err)
			continue
		}
		mappings = append(mappings, m)
	}
	return mappings, nil
}

func newMapping(raw []byte, source string) (mapping, error) {
	e, err := parseEntry(raw)
	if err != nil {
		return mapping{}, err
	}
	switch {
	case e.Short == "" || e.URL == "":
		return mapping{}, fmt.Errorf(`"short" and "url" are required`)
	case strings.HasPrefix(e.Short, "/") || strings.ContainsAny(e.Short, " ?#") || hasControl(e.Short):
		return mapping{}, fmt.Errorf("invalid short code %q", e.Short)
	case hasControl(e.URL):
		return mapping{}, fmt.Errorf("short code %q: URL contains control characters", e.Short)
	}
	m := mapping{code: e.Short, target: target{url: e.URL, source: source}}
	if e.Expiry != "" {
		if m.expiry, err = parseExpiry(e.Expiry); err != nil {
			return mapping{}, fmt.Errorf("short code %q: %w", e.Short, err)
		}
	}
	return m, nil
}
