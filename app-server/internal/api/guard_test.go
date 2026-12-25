package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Who may use the API, through the handler Run serves: in sign-in mode and, for
// a server of this machine only, without. An app that adds clients to
// ownOrigin adds them here.
func TestBrowserGuard(t *testing.T) {
	const local, lan = "127.0.0.1:8080", "app.bato.lan"
	link := map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}
	cases := []struct {
		name          string
		method        string
		host          string
		headers       map[string]string
		alone, signIn bool // allowed without bato-auth, with it
	}{
		// The real clients.
		{"native client, Electron's main process", "PUT", local, nil, true, true},
		{"a client using localhost", "GET", "localhost:8080", nil, true, true},
		{"a client using IPv6 loopback", "GET", "[::1]:8080", nil, true, true},
		{"a device on the network", "GET", "192.168.1.50:8080", nil, true, true},
		{"a name on the network", "GET", "tower:8080", nil, true, true},
		{"a page this server serves", "PUT", lan, map[string]string{"Origin": "https://" + lan, "Sec-Fetch-Site": "same-origin"}, true, true},
		{"bato-hub app:// bundle", "PUT", local, map[string]string{"Origin": "app://myapp", "Sec-Fetch-Site": "cross-site"}, true, true},
		{"vite dev on localhost", "PUT", local, map[string]string{"Origin": "http://localhost:5173", "Sec-Fetch-Site": "same-site"}, true, true},
		{"typed in the address bar", "GET", local, map[string]string{"Sec-Fetch-Site": "none"}, true, true},
		// Only a server with sign-in has pages others link to, and public names.
		{"link, or back from the sign-in page", "GET", lan, link, false, true},
		{"a public name", "GET", "app.example.com", nil, false, true},
		// What a web page can make a browser send.
		{"fetch from a web page", "PUT", local, map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}, false, false},
		{"fetch from another bato app", "POST", lan, map[string]string{"Origin": "https://other.bato.lan", "Sec-Fetch-Site": "same-site"}, false, false},
		{"form sent by a web page", "POST", lan, map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}, false, false},
		{"<img src> from a web page", "GET", local, map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "no-cors", "Sec-Fetch-Dest": "image"}, false, false},
		{"frame in a web page", "GET", lan, map[string]string{"Sec-Fetch-Site": "same-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"}, false, false},
		{"sandboxed frame", "PUT", local, map[string]string{"Origin": "null"}, false, false},
		{"a page named to look local", "GET", local, map[string]string{"Origin": "https://localhost.evil.example"}, false, false},
		{"a browser extension", "GET", local, map[string]string{"Origin": "chrome-extension://abcdef"}, false, false},
		{"preflight from a web page", "OPTIONS", local, map[string]string{"Origin": "https://evil.example"}, false, false},
		// A site that points its own name at this machine: to the browser it is
		// the same site. With sign-in there is no cookie for that name.
		{"rebound name", "GET", "evil.example:8080", map[string]string{"Origin": "http://evil.example:8080"}, false, true},
		{"0.0.0.0", "GET", "0.0.0.0:8080", nil, false, true},
	}
	for mode, authURL := range map[string]string{"alone": "", "sign-in": "http://127.0.0.1:1/unreachable"} {
		s := NewServer(t.TempDir(), 0, "test", authURL)
		reached := false
		s.mux.HandleFunc("/probe", func(http.ResponseWriter, *http.Request) { reached = true })
		for _, c := range cases {
			allowed := c.alone
			if authURL != "" {
				allowed = c.signIn
			}
			reached = false
			req := httptest.NewRequest(c.method, "http://"+c.host+"/probe", nil)
			for k, v := range c.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			s.handler().ServeHTTP(rec, req)
			if reached != allowed {
				t.Errorf("%s, %s: reached handler = %v, want %v (status %d)", mode, c.name, reached, allowed, rec.Code)
			}
			allow := rec.Header().Get("Access-Control-Allow-Origin")
			if !allowed && (rec.Code != http.StatusForbidden || allow != "") {
				t.Errorf("%s, %s: status %d, Allow-Origin %q, want 403 and none", mode, c.name, rec.Code, allow)
			}
			// A page may only read the answer if its own origin is echoed.
			if allowed && allow != c.headers["Origin"] {
				t.Errorf("%s, %s: Allow-Origin %q, want %q", mode, c.name, allow, c.headers["Origin"])
			}
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	s := NewServer(t.TempDir(), 0, "test", "")
	req := httptest.NewRequest(http.MethodOptions, "http://localhost:8080/api/info", nil)
	req.Header.Set("Origin", "app://myapp")
	rec := httptest.NewRecorder()
	s.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "app://myapp" {
		t.Errorf("status %d, Allow-Origin %q", rec.Code, rec.Header().Get("Access-Control-Allow-Origin"))
	}
}
