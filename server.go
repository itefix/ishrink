package main

import (
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type handler struct {
	store        *Store
	home         string
	forwardQuery bool
	access       *log.Logger
	now          func() time.Time
}

// newHandler returns the redirect handler for a validated configuration. One
// line per request is written to accessLog.
func newHandler(store *Store, cfg Config, accessLog io.Writer) *handler {
	forward, _ := strconv.ParseBool(cfg.ForwardQuery)
	return &handler{
		store:        store,
		home:         cfg.HomeRedirectURL,
		forwardQuery: forward,
		access:       log.New(accessLog, "", 0),
		now:          time.Now,
	}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	now := h.now()
	status := http.StatusNotFound
	if location, ok := h.resolve(r, now); ok {
		status = http.StatusFound
		w.Header().Set("Location", location)
		w.WriteHeader(status)
	} else {
		http.Error(w, "404 not found", status)
	}

	client, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		client = r.RemoteAddr
	}
	// %q keeps client-supplied values from forging log lines.
	h.access.Printf("%s - - [%s] %q %d %q %q",
		client, now.UTC().Format("02/Jan/2006:15:04:05 -0700"),
		r.Method+" "+r.RequestURI+" "+r.Proto, status, r.Referer(), r.UserAgent())
}

func (h *handler) resolve(r *http.Request, now time.Time) (string, bool) {
	path, ok := strings.CutPrefix(r.URL.Path, "/")
	if !ok {
		return "", false
	}
	if path == "" {
		return h.home, h.home != ""
	}
	location, ok := h.store.Lookup(path, now)
	if !ok {
		if trimmed, slash := strings.CutSuffix(path, "/"); slash {
			location, ok = h.store.Lookup(trimmed, now)
		}
	}
	if !ok {
		return "", false
	}
	if h.forwardQuery {
		location = appendQuery(location, r.URL.RawQuery)
	}
	return location, true
}

// appendQuery adds a raw query string to a URL, ahead of any fragment.
func appendQuery(location, query string) string {
	if query == "" {
		return location
	}
	base, fragment, hasFragment := strings.Cut(location, "#")
	switch {
	case !strings.Contains(base, "?"):
		base += "?"
	case !strings.HasSuffix(base, "?") && !strings.HasSuffix(base, "&"):
		base += "&"
	}
	base += query
	if hasFragment {
		base += "#" + fragment
	}
	return base
}
