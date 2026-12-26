package api

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Without bato-auth the server trusts everything on this machine, and that
// includes the browser: any web page open in it could use every route. With
// bato-auth a page on another .bato.lan host is same-site, so the browser sends
// the sign-in cookie along. What a browser sends for a website is refused here.
//
// The real clients never look like that. A native client and Electron's main
// process send no Origin and ask for the machine by its address or its name on
// the network; bato-hub's web bundle sends its own app:// origin; a page this
// server serves has the server's own; a dev build runs on localhost. An app
// whose clients come from anywhere else adds them in ownOrigin.
//
// Nearly the same file is in BatoBrowse, TheWatcher, BatoMusic, TheHopper,
// BatoGit, BatoSound, BatoGen and BatoNotify; carry fixes over.

func hostName(host string) string {
	name := (&url.URL{Host: host}).Hostname()
	return strings.ToLower(strings.TrimSuffix(name, "."))
}

// ownHost reports whether host ("name", "name:port", "[::1]:port") can't be a
// website's name pointed at this machine: an address, this machine's own name,
// or a name no website can have (without a dot, *.lan such as *.bato.lan,
// *.local, Tailscale's *.ts.net).
func ownHost(host string) bool {
	name := hostName(host)
	if name == "" {
		return false
	}
	if ip := net.ParseIP(name); ip != nil {
		return !ip.IsUnspecified() // 0.0.0.0 also reaches localhost
	}
	if !strings.Contains(name, ".") {
		return true
	}
	for _, own := range []string{".lan", ".local", ".ts.net"} {
		if strings.HasSuffix(name, own) {
			return true
		}
	}
	self, err := os.Hostname()
	return err == nil && strings.EqualFold(name, self)
}

// ownOrigin reports whether an Origin header belongs to one of our clients, or
// to a page this server itself served under the name host. "null" (sandboxed
// frames, file pages) does not.
func ownOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "app": // bato-hub; no website can have it
		return true
	case "http", "https":
		name := hostName(u.Host)
		ip := net.ParseIP(name)
		return name == "localhost" || ip != nil && ip.IsLoopback() || strings.EqualFold(u.Host, host)
	}
	return false
}

// fromWebsite reports whether a browser may have sent r for a web page.
func fromWebsite(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		return !ownOrigin(origin, r.Host)
	}
	// No Origin: a GET from an <img>, <script> or link. Browsers say where it
	// came from; "none" is the user typing the address. So never change anything
	// on a GET: over plain http to another machine browsers don't say it.
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return true
	}
	return false
}

// opensPage reports whether r opens a page in a tab: a link in a message, or
// the way back from bato-auth's sign-in. The page it came from sees nothing.
func opensPage(r *http.Request) bool {
	return r.Method == http.MethodGet && r.Header.Get("Origin") == "" &&
		r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document"
}

// browserGuard refuses websites (see above) and lets our own web clients read
// the answers (CORS). With bato-auth (signIn) the server may have a public name
// and pages that others link to. Without it a site could point its own name at
// this machine: to the browser that is the same site, so only the name it asked
// for gives it away.
func browserGuard(signIn bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "Origin")
		if fromWebsite(r) && !(signIn && opensPage(r)) || !signIn && !ownHost(r.Host) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "websites may not use this server"})
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
