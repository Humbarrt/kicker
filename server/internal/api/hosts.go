package api

import (
	"net"
	"net/http"
	"strings"
)

// Hosts guards against DNS rebinding: a web page whose own domain is made to point at the
// kicker's address would otherwise talk to the kicker as a same-origin page – no cookies, but
// enough to run the setup wizard of a fresh kicker or read what Anybody may see. The kicker
// answers only to its own names (the ones on its certificate, spec 03 §9) and to plain IP
// addresses; any other Host gets 421. Found by the M8 penetration test.
type Hosts struct {
	names map[string]bool
}

// NewHosts allows these DNS names (case and a trailing dot don't matter), "localhost" and every
// IP address. Without names, every Host is allowed (tests).
func NewHosts(names []string) *Hosts {
	if len(names) == 0 {
		return nil
	}
	h := &Hosts{names: map[string]bool{"localhost": true}}
	for _, n := range names {
		if n = normalizeHost(n); n != "" {
			h.names[n] = true
		}
	}
	return h
}

func normalizeHost(s string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
}

// Allowed reports whether a request's Host (with or without port) is the kicker's.
func (h *Hosts) Allowed(hostport string) bool {
	if h == nil {
		return true
	}
	host := hostport
	if hp, _, err := net.SplitHostPort(hostport); err == nil {
		host = hp
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if net.ParseIP(host) != nil {
		return true
	}
	return h.names[normalizeHost(host)]
}

// Guard wraps a handler: requests for another host get 421 Misdirected Request.
func (h *Hosts) Guard(next http.Handler) http.Handler {
	if h == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.Allowed(r.Host) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusMisdirectedRequest)
			_, _ = w.Write([]byte("This kicker doesn't answer to the name " + strings.ToValidUTF8(r.Host, "") +
				". Open it by its address or as kicker.local; other names can be added with kicker serve --tls-names.\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
