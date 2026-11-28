package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Entry is one URL mapping as stored in a JSON file.
type Entry struct {
	Short       string
	URL         string
	Description string
	Expiry      string
}

// parseFile splits the content of a URL file, an array of entries or a single
// entry, into its raw entries. An empty file holds no entries.
func parseFile(data []byte) ([]json.RawMessage, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(data) == 0 {
		return nil, nil
	}
	switch data[0] {
	case '[':
		var entries []json.RawMessage
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	case '{':
		var entry json.RawMessage
		if err := json.Unmarshal(data, &entry); err != nil {
			return nil, err
		}
		return []json.RawMessage{entry}, nil
	}
	return nil, errors.New("expected a JSON array or object")
}

// parseEntry reads the known fields of an entry. Field names are case
// sensitive and unknown fields are ignored.
func parseEntry(raw json.RawMessage) (Entry, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return Entry{}, errors.New("entry is not a JSON object")
	}
	var e Entry
	for name, target := range map[string]*string{
		"short":       &e.Short,
		"url":         &e.URL,
		"description": &e.Description,
		"expiry":      &e.Expiry,
	} {
		value, ok := fields[name]
		if !ok {
			continue
		}
		// A JSON null leaves the string empty.
		if err := json.Unmarshal(value, target); err != nil {
			return Entry{}, fmt.Errorf("field %q is not a string", name)
		}
	}
	return e, nil
}

// expiryLayouts lists the accepted date formats, after a space separating
// date and time has been replaced by "T". Fractional seconds are accepted
// wherever seconds are.
var expiryLayouts = []string{
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04:05Z07",
	"2006-01-02T15:04Z07:00",
	"2006-01-02T15:04Z0700",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02T15",
	"2006-01-02",
}

// parseExpiry parses an ISO 8601 date or date and time, or "@" followed by a
// Unix timestamp. Values without a time zone are in UTC.
func parseExpiry(value string) (time.Time, error) {
	if seconds, ok := strings.CutPrefix(value, "@"); ok {
		if n, err := strconv.ParseInt(seconds, 10, 64); err == nil {
			return time.Unix(n, 0).UTC(), nil
		}
	}
	normalized := strings.Replace(value, " ", "T", 1)
	for _, layout := range expiryLayouts {
		if t, err := time.ParseInLocation(layout, normalized, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid expiry %q", value)
}
