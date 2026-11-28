package main

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const (
	defaultURLsDir      = "/app/urls"
	defaultShortBaseURL = "https://go.example.com"
	defaultHTTPPort     = "8080"
	defaultBindAddress  = "0.0.0.0"
)

// Config holds the settings read from the environment.
type Config struct {
	URLsDir         string
	ShortBaseURL    string
	HTTPPort        string
	BindAddress     string
	HomeRedirectURL string
	ForwardQuery    string
}

func loadConfig(getenv func(string) string) Config {
	value := func(name, fallback string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return fallback
	}
	return Config{
		URLsDir:         value("URLS_DIR", defaultURLsDir),
		ShortBaseURL:    strings.TrimSuffix(value("SHORT_BASE_URL", defaultShortBaseURL), "/"),
		HTTPPort:        value("HTTP_PORT", defaultHTTPPort),
		BindAddress:     value("BIND_ADDRESS", defaultBindAddress),
		HomeRedirectURL: getenv("HOME_REDIRECT_URL"),
		ForwardQuery:    value("FORWARD_QUERY", "false"),
	}
}

// validateServer checks the settings used by the server. The command line
// tools do not depend on them.
func (c Config) validateServer() error {
	if port, err := strconv.Atoi(c.HTTPPort); err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid HTTP_PORT %q: must be a number from 1 to 65535", c.HTTPPort)
	}
	if net.ParseIP(c.BindAddress) == nil {
		return fmt.Errorf("invalid BIND_ADDRESS %q: must be an IP address", c.BindAddress)
	}
	if c.HomeRedirectURL != "" {
		u, err := url.Parse(c.HomeRedirectURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			strings.ContainsRune(c.HomeRedirectURL, ' ') || hasControl(c.HomeRedirectURL) {
			return fmt.Errorf("invalid HOME_REDIRECT_URL %q: must be an http:// or https:// URL", c.HomeRedirectURL)
		}
	}
	if _, err := strconv.ParseBool(c.ForwardQuery); err != nil {
		return fmt.Errorf("invalid FORWARD_QUERY %q: must be true or false", c.ForwardQuery)
	}
	return nil
}

// listenAddress returns the network and address to listen on. An IPv4 bind
// address listens on IPv4 only; "::" accepts both IPv6 and IPv4.
func (c Config) listenAddress() (network, address string) {
	network = "tcp"
	if ip := net.ParseIP(c.BindAddress); ip != nil && ip.To4() != nil {
		network = "tcp4"
	}
	return network, net.JoinHostPort(c.BindAddress, c.HTTPPort)
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0
}
