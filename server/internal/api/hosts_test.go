package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHostsRefuseForeignNames(t *testing.T) {
	h := NewHosts([]string{"kicker.local", "Kicker", "table.example.org."})
	for host, want := range map[string]bool{
		"kicker.local": true, "KICKER.local:8443": true, "kicker": true, "kicker.local.": true,
		"table.example.org": true, "localhost:8080": true,
		"192.168.1.20": true, "192.168.1.20:80": true, "[fe80::1]:443": true, "::1": true,
		"evil.example": false, "evil.example:8443": false, "kicker.local.evil.example": false, "": false,
	} {
		if got := h.Allowed(host); got != want {
			t.Errorf("%q: %v, want %v", host, got, want)
		}
	}

	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	g := h.Guard(ok)
	for host, want := range map[string]int{"kicker.local": 204, "10.0.0.5:8443": 204, "rebound.evil.example": 421} {
		r := httptest.NewRequest(http.MethodPost, "/api/onboarding/start", nil)
		r.Host = host
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s: %d, want %d", host, w.Code, want)
		}
	}
	if NewHosts(nil).Allowed("anything") != true {
		t.Error("no names: everything is allowed")
	}
}
