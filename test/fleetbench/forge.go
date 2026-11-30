package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// forge is one fake server: a provider API and git smart HTTP on one port,
// over one folder of bare repositories. It counts what reaches it, and it
// can be switched into a blackhole that accepts connections and never
// answers.
type forge struct {
	name    string
	host    string // the hostname in its URL: 127.0.0.1, localhost or [::1]
	baseURL string
	root    string
	fx      *fixture

	mu        sync.Mutex
	counts    serverCounts
	blackhole bool
	held      []net.Conn

	listeners []net.Listener
	conns     chan net.Conn
	done      chan struct{}
	active    map[net.Conn]bool // connections the HTTP server is serving
}

// serverCounts is what one server saw.
type serverCounts struct {
	// Adverts are smart HTTP ref advertisements: one per git network
	// operation (fetch or ls-remote) that reached the server.
	Adverts int `json:"adverts"`
	// Packs are upload-pack requests that ask for objects.
	Packs int `json:"packs"`
	// LsRefs are protocol v2 ref listings.
	LsRefs int `json:"lsRefs"`
	// API counts provider requests by route class.
	API map[string]int `json:"api"`
	// Unknown lists the provider routes the fake does not serve.
	Unknown map[string]int `json:"unknown,omitempty"`
	// Held is the number of connections the blackhole held.
	Held int `json:"held,omitempty"`
}

func newServerCounts() serverCounts {
	return serverCounts{API: map[string]int{}, Unknown: map[string]int{}}
}

// listen opens the forge's listeners: addrs share one port.
func listenForge(name, host string, addrs []string) (*forge, error) {
	f := &forge{name: name, host: host, conns: make(chan net.Conn), done: make(chan struct{}), counts: newServerCounts()}
	for range 20 {
		first, err := net.Listen("tcp", addrs[0])
		if err != nil {
			return nil, fmt.Errorf("forge %s: %w", name, err)
		}
		_, port, _ := net.SplitHostPort(first.Addr().String())
		ls := []net.Listener{first}
		ok := true
		for _, a := range addrs[1:] {
			h, _, _ := net.SplitHostPort(a)
			l, err := net.Listen("tcp", net.JoinHostPort(h, port))
			if err != nil {
				ok = false
				break
			}
			ls = append(ls, l)
		}
		if !ok {
			for _, l := range ls {
				_ = l.Close()
			}
			continue
		}
		f.listeners = ls
		f.baseURL = "http://" + net.JoinHostPort(strings.Trim(host, "[]"), port)
		return f, nil
	}
	return nil, fmt.Errorf("forge %s: no port free on every address", name)
}

// serve starts accepting. A connection accepted while the forge is a
// blackhole is held open and never read.
func (f *forge) serve() {
	for _, l := range f.listeners {
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				f.mu.Lock()
				if f.blackhole {
					f.held = append(f.held, c)
					f.counts.Held++
					f.mu.Unlock()
					continue
				}
				f.mu.Unlock()
				select {
				case f.conns <- c:
				case <-f.done:
					_ = c.Close()
					return
				}
			}
		}()
	}
	srv := &http.Server{Handler: f, ConnState: f.track}
	go func() { _ = srv.Serve(chanListener{f}) }()
}

// track keeps the served connections, so a blackhole can cut them.
func (f *forge) track(c net.Conn, state http.ConnState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch state {
	case http.StateNew:
		if f.active == nil {
			f.active = map[net.Conn]bool{}
		}
		f.active[c] = true
	case http.StateClosed, http.StateHijacked:
		delete(f.active, c)
	}
}

func (f *forge) close() {
	close(f.done)
	for _, l := range f.listeners {
		_ = l.Close()
	}
	f.setBlackhole(false)
}

// setBlackhole switches the blackhole on or off. On cuts the connections
// in service, so a kept-alive client connection cannot reach the server
// either; off closes the held connections.
func (f *forge) setBlackhole(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.blackhole = on
	if on {
		for c := range f.active {
			_ = c.Close()
		}
	} else {
		for _, c := range f.held {
			_ = c.Close()
		}
		f.held = nil
	}
}

// take returns the counts since the last take.
func (f *forge) take() serverCounts {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.counts
	f.counts = newServerCounts()
	return c
}

func (f *forge) count(fn func(*serverCounts)) {
	f.mu.Lock()
	fn(&f.counts)
	f.mu.Unlock()
}

// chanListener hands the accepted connections of every listener to one
// http.Server.
type chanListener struct{ f *forge }

func (l chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.f.conns:
		return c, nil
	case <-l.f.done:
		return nil, net.ErrClosed
	}
}
func (l chanListener) Close() error   { return nil }
func (l chanListener) Addr() net.Addr { return l.f.listeners[0].Addr() }

var safeName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func (f *forge) bare(o, repo string) (string, bool) {
	repo = strings.TrimSuffix(repo, ".git")
	if !safeName.MatchString(o) || !safeName.MatchString(repo) {
		return "", false
	}
	p := filepath.Join(f.root, o, repo+".git")
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

func (f *forge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.Contains(r.URL.Path, ".git/") {
		f.serveGit(w, r)
		return
	}
	f.serveAPI(w, r)
}

// serveGit counts the request and hands it to git http-backend.
func (f *forge) serveGit(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/info/refs"):
		f.count(func(c *serverCounts) { c.Adverts++ })
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git-upload-pack"):
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read", http.StatusBadRequest)
			return
		}
		plain := body
		if r.Header.Get("Content-Encoding") == "gzip" {
			if zr, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
				if p, err := io.ReadAll(zr); err == nil {
					plain = p
				}
			}
		}
		f.count(func(c *serverCounts) {
			switch {
			case bytes.Contains(plain, []byte("command=fetch")), bytes.Contains(plain, []byte("want ")):
				c.Packs++
			case bytes.Contains(plain, []byte("command=ls-refs")):
				c.LsRefs++
			}
		})
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
	}
	h := &cgi.Handler{
		Path: f.fx.gitBin,
		Args: []string{"http-backend"},
		Env:  append(f.fx.fixtureEnv(), "GIT_PROJECT_ROOT="+f.root, "GIT_HTTP_EXPORT_ALL=1"),
	}
	h.ServeHTTP(w, r)
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-OAuth-Scopes", "repo, read:org")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// serveAPI answers the provider requests of a refresh: the token check,
// repository lookups and branch heads, which come from the bare
// repositories, so they change when an upstream does.
func (f *forge) serveAPI(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	for _, prefix := range []string{"/api/v3", "/api/v1", "/api/v4", "/api"} {
		if rest, ok := strings.CutPrefix(p, prefix); ok {
			p = rest
			break
		}
	}
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if r.Method == http.MethodPost && p == "/graphql" {
		f.count(func(c *serverCounts) { c.API["branch-head"]++ })
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		answer, aerr := answerGraphQL(body, func(o, name, branch string) (string, bool) {
			bare, ok := f.bare(o, name)
			return f.head(bare, ok, branch)
		})
		if err != nil || aerr != nil {
			reply(w, http.StatusBadRequest, map[string]string{"message": "Bad request"})
			return
		}
		reply(w, http.StatusOK, answer)
		return
	}
	class, code, body := f.route(r.Method, parts, r.URL.Query().Get("page"))
	f.count(func(c *serverCounts) {
		c.API[class]++
		if class == "other" {
			c.Unknown[r.Method+" "+routeShape(parts)]++
		}
	})
	reply(w, code, body)
}

// route returns the class of a provider request and its answer.
func (f *forge) route(method string, parts []string, page string) (class string, code int, body any) {
	notFound := map[string]string{"message": "Not Found"}
	switch {
	case method == http.MethodGet && len(parts) == 1 && parts[0] == "user":
		return "user", http.StatusOK, map[string]any{"login": userName, "username": userName, "id": 1, "name": identity, "email": email}
	case method == http.MethodGet && len(parts) == 2 && parts[0] == "user" && parts[1] == "repos":
		repos := []any{}
		if page == "" || page == "1" {
			matches, _ := filepath.Glob(filepath.Join(f.root, owner, "*.git"))
			for _, m := range matches {
				repos = append(repos, f.repoObject(owner, strings.TrimSuffix(filepath.Base(m), ".git")))
			}
		}
		return "repo-list", http.StatusOK, repos
	case method == http.MethodGet && len(parts) >= 3 && parts[0] == "repos":
		bare, ok := f.bare(parts[1], parts[2])
		rest := parts[3:]
		switch {
		case len(rest) == 0:
			if !ok {
				return "repo", http.StatusNotFound, notFound
			}
			return "repo", http.StatusOK, f.repoObject(parts[1], strings.TrimSuffix(parts[2], ".git"))
		case len(rest) >= 2 && (rest[0] == "branches" || rest[0] == "commits"):
			sha, found := f.head(bare, ok, strings.Join(rest[1:], "/"))
			if !found {
				return "branch-head", http.StatusNotFound, notFound
			}
			return "branch-head", http.StatusOK, map[string]any{
				"name": rest[1], "sha": sha, "id": sha,
				"commit": map[string]string{"id": sha, "sha": sha},
			}
		case len(rest) >= 4 && rest[0] == "git" && rest[1] == "refs" && rest[2] == "heads":
			sha, found := f.head(bare, ok, strings.Join(rest[3:], "/"))
			if !found {
				return "branch-head", http.StatusNotFound, notFound
			}
			return "branch-head", http.StatusOK, map[string]any{"ref": "refs/heads/" + rest[3], "object": map[string]string{"sha": sha, "type": "commit"}}
		}
	}
	return "other", http.StatusNotFound, notFound
}

// routeShape names a route without its repository names, so the report
// groups the requests of every clone.
func routeShape(parts []string) string {
	out := make([]string, len(parts))
	for i, s := range parts {
		out[i] = s
		if i > 0 && parts[0] == "repos" && (i == 1 || i == 2) {
			out[i] = "*"
		}
	}
	return "/" + strings.Join(out, "/")
}

func (f *forge) repoObject(o, name string) map[string]any {
	full := o + "/" + name
	return map[string]any{
		"id": 1, "name": name, "full_name": full, "path_with_namespace": full,
		"owner":   map[string]string{"login": o, "username": o},
		"private": false, "fork": false, "archived": false, "empty": false,
		"default_branch": "main",
		"html_url":       f.baseURL + "/" + full,
		"clone_url":      f.baseURL + "/" + full + ".git",
		"ssh_url":        "git@" + sshAlias + ":" + full + ".git",
		"permissions":    map[string]bool{"admin": true, "push": true, "pull": true},
	}
}

// head resolves a branch of a bare repository.
func (f *forge) head(bare string, ok bool, branch string) (string, bool) {
	if !ok || !safeRef.MatchString(branch) {
		return "", false
	}
	cmd := exec.Command(f.fx.gitBin, "--git-dir", bare, "rev-parse", "--verify", "-q", "refs/heads/"+branch)
	cmd.Env = f.fx.fixtureEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

var safeRef = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
