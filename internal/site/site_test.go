package site

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// github is a stand-in for the Releases API, answering with status and body.
type github struct {
	status atomic.Int32
	body   atomic.Value
	calls  atomic.Int32
}

func newSite(t *testing.T, status int, body string) (*Site, *Releases, *github) {
	t.Helper()
	gh := &github{}
	gh.status.Store(int32(status))
	gh.body.Store(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gh.calls.Add(1)
		if r.URL.Path != "/repos/lsariol/plop-desktop/releases" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(int(gh.status.Load()))
		_, _ = io.WriteString(w, gh.body.Load().(string))
	}))
	t.Cleanup(srv.Close)
	r := NewReleases("lsariol/plop-desktop", quiet)
	r.API, r.Web = srv.URL, "https://github.example"
	s, err := New(r, quiet)
	if err != nil {
		t.Fatal(err)
	}
	return s, r, gh
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	return w
}

// release is one Release as GitHub lists it, with the files named.
func release(tag string, extra string, files ...string) string {
	var assets []string
	for _, f := range files {
		assets = append(assets, `{"name":"`+f+`","size":3145728}`)
	}
	return `{"tag_name":"` + tag + `","published_at":"2027-01-05T23:30:00Z",` + extra + `"assets":[` + strings.Join(assets, ",") + `]}`
}

var published = "[" + release("v0.1.10", "", Setup, feed) + "," + release("v0.1.9", "", Setup, feed) + "]"

func TestPages(t *testing.T) {
	s, _, _ := newSite(t, 200, published)
	h := s.Handler()
	for target, want := range map[string]string{
		"/":         "How it works",
		"/download": "Windows protected your PC",
		"/privacy":  "STUN",
		"/healthz":  "ok",
	} {
		w := get(t, h, target)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d, lacks %q", target, w.Code, want)
		}
	}
}

// Every address a page uses must be one the shared hostname sends here, or one the Plop server has.
func TestPagesStayOnTheirOwnPaths(t *testing.T) {
	s, _, _ := newSite(t, 200, published)
	h := s.Handler()
	links := regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	allowed := regexp.MustCompile(`^(/|/download|/privacy|/login|/app|#[a-z]+|/site/[^?]+\?v=[0-9a-f]+|https://github\.(com|example)/.*)$`)
	for _, page := range []string{"/", "/download", "/privacy", "/nothing"} {
		for _, m := range links.FindAllStringSubmatch(get(t, h, page).Body.String(), -1) {
			if !allowed.MatchString(m[1]) {
				t.Errorf("%s uses %q", page, m[1])
			}
			if strings.HasPrefix(m[1], "/site/") {
				w := get(t, h, m[1])
				if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
					t.Errorf("%s: %d %q", m[1], w.Code, w.Header().Get("Cache-Control"))
				}
			}
			// Loaded files come from the site itself; other sites are only linked to.
			if strings.HasPrefix(m[0], "src") && !strings.HasPrefix(m[1], "/site/") {
				t.Errorf("%s loads %q", page, m[1])
			}
		}
	}
}

func TestTheNewestReleaseIsOffered(t *testing.T) {
	list := "[" + strings.Join([]string{
		release("v0.4.0", `"draft":true,`, Setup, feed),
		release("v0.3.0-rc.1", `"prerelease":true,`, Setup, feed),
		release("v0.2.0", "", Setup), // the feed isn't uploaded yet
		release("v0.1.9", "", Setup, feed),
		release("v0.1.10", "", Setup, feed),
	}, ",") + "]"
	s, _, _ := newSite(t, 200, list)
	body := get(t, s.Handler(), "/download").Body.String()
	for _, want := range []string{
		`href="https://github.example/lsariol/plop-desktop/releases/download/v0.1.10/Plop-win-Setup.exe"`,
		"Version 0.1.10, released 5 January 2027.",
		"3.0 MB",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("download lacks %q", want)
		}
	}
}

func TestNoReleaseYet(t *testing.T) {
	for name, gh := range map[string]struct {
		status int
		body   string
	}{
		"no repository": {404, ""},
		"no releases":   {200, "[]"},
		"no files yet":  {200, "[" + release("v0.1.0", "") + "]"},
	} {
		s, _, _ := newSite(t, gh.status, gh.body)
		h := s.Handler()
		body := get(t, h, "/download").Body.String()
		if !strings.Contains(body, "isn&#39;t out yet") && !strings.Contains(body, "isn't out yet") {
			t.Errorf("%s: download doesn't say so", name)
		}
		if strings.Contains(body, "/releases/download/") {
			t.Errorf("%s: offers a download", name)
		}
		if w := get(t, h, "/updates/releases.win.json"); w.Code != http.StatusNotFound {
			t.Errorf("%s: feed %d", name, w.Code)
		}
	}
}

func TestGitHubUnreachable(t *testing.T) {
	for _, gh := range []struct {
		status int
		body   string
	}{{403, ""}, {500, ""}, {200, "not json"}} {
		s, _, _ := newSite(t, gh.status, gh.body)
		h := s.Handler()
		if w := get(t, h, "/download"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "looked up right now") {
			t.Errorf("%d: download %d", gh.status, w.Code)
		}
		if w := get(t, h, "/"); w.Code != http.StatusOK {
			t.Errorf("%d: home %d", gh.status, w.Code)
		}
		if w := get(t, h, "/updates/releases.win.json"); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%d: feed %d", gh.status, w.Code)
		}
	}
}

func TestReleasesAreCached(t *testing.T) {
	_, r, gh := newSite(t, 200, published)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { r.Latest(context.Background()) })
	}
	wg.Wait()
	if n := gh.calls.Load(); n != 1 {
		t.Fatalf("asked GitHub %d times within the fresh period", n)
	}
	r.next = time.Time{}
	r.Latest(context.Background())
	if n := gh.calls.Load(); n != 2 {
		t.Fatalf("asked GitHub %d times after the fresh period", n)
	}
}

func TestAFailureKeepsTheLastAnswerAndWaits(t *testing.T) {
	_, r, gh := newSite(t, 200, published)
	r.Latest(context.Background())
	gh.status.Store(500)
	r.next = time.Time{}
	for range 3 {
		if latest, state := r.Latest(context.Background()); state != Found || latest.Version != "0.1.10" {
			t.Fatalf("lost the known release: %v %v", state, latest)
		}
	}
	if n := gh.calls.Load(); n != 2 {
		t.Errorf("asked GitHub %d times; a failure should wait before the next", n)
	}
}

func TestAVisitorLeavingDoesNotFailTheCheck(t *testing.T) {
	_, r, _ := newSite(t, 200, published)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, state := r.Latest(ctx); state != Found {
		t.Errorf("state %v", state)
	}
}

func TestUpdateFeed(t *testing.T) {
	s, _, _ := newSite(t, 200, published)
	h := s.Handler()
	const base = "https://github.example/lsariol/plop-desktop/releases/download/"
	w := get(t, h, "/updates/releases.win.json?id=Plop&localVersion=0.1.9&arch=x64")
	if w.Code != http.StatusFound || w.Header().Get("Location") != base+"v0.1.10/releases.win.json" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("feed: %d %v", w.Code, w.Header())
	}
	// A package is found in its own version's Release, which may be an older one.
	for _, name := range []string{"Plop-0.1.9-full.nupkg", "Plop-0.1.9-delta.nupkg"} {
		w := get(t, h, "/updates/"+name)
		if w.Header().Get("Location") != base+"v0.1.9/"+name || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %v", name, w.Header())
		}
	}
	for _, p := range []string{"/updates", "/updates/", "/updates/.hidden", "/updates/..%2fsite.go", "/updates/a%3Fb", "/updates/a/b"} {
		if w := get(t, h, p); w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Errorf("%s: %d %s", p, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	s, _, _ := newSite(t, 200, published)
	h := s.Handler()
	for _, p := range []string{"/", "/download", "/privacy", "/nothing", "/updates/releases.win.json", "/site/style.css"} {
		hd := get(t, h, p).Header()
		csp := hd.Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: CSP %q", p, csp)
		}
		for name, want := range map[string]string{
			"X-Content-Type-Options":    "nosniff",
			"X-Frame-Options":           "DENY",
			"Referrer-Policy":           "no-referrer",
			"Strict-Transport-Security": "max-age=31536000",
		} {
			if got := hd.Get(name); got != want {
				t.Errorf("%s: %s is %q", p, name, got)
			}
		}
		if hd.Get("Set-Cookie") != "" {
			t.Errorf("%s sets a cookie", p)
		}
	}
	// The policy allows no inline styles or scripts, so a page must have none.
	for _, p := range []string{"/", "/download", "/privacy", "/nothing"} {
		body := get(t, h, p).Body.String()
		if strings.Contains(body, "<script") || strings.Contains(body, "<style") || strings.Contains(body, "style=") {
			t.Errorf("%s has something its policy blocks", p)
		}
	}
}

func TestUnknownPaths(t *testing.T) {
	s, _, gh := newSite(t, 200, published)
	h := s.Handler()
	for _, p := range []string{"/nothing", "/download/", "/privacy/x", "/site/", "/site/nope.css", "/site/..%2fsite.go", "/static/style.css", "/favicon.ico", "/robots.txt"} {
		w := get(t, h, p)
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "Nothing landed here") {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	if n := gh.calls.Load(); n != 0 {
		t.Errorf("an unknown path asked GitHub %d times", n)
	}
}

func TestAssetsChangeAddressWithTheirContent(t *testing.T) {
	s, _, _ := newSite(t, 200, "[]")
	h := s.Handler()
	for _, p := range []string{"/site/style.css", "/site/style.css?v=old"} {
		if cc := get(t, h, p).Header().Get("Cache-Control"); cc != "public, max-age=3600" {
			t.Errorf("%s: %q", p, cc)
		}
	}
	for file, want := range map[string]string{"favicon.svg": "image/svg+xml", "figtree.woff2": "font/woff2"} {
		if ct := get(t, h, "/site/"+file).Header().Get("Content-Type"); ct != want {
			t.Errorf("%s is %q", file, ct)
		}
	}
	if _, err := s.asset("nope.css"); err == nil {
		t.Error("a missing file got a link")
	}
}
