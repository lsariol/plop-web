// Package site serves Plop's website: its pages, its files under /site/ and the desktop app's
// update feed. It shares its address with the Plop server, so it answers nothing else.
package site

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static
var staticFiles embed.FS

// Site serves the pages, and points downloads and updates at the Releases.
type Site struct {
	releases *Releases
	pages    map[string]*template.Template
	// hashes holds a short hash of each static file's contents, by its name.
	hashes map[string]string
	log    *slog.Logger
}

// view is what a page is drawn from.
type view struct {
	// Path marks the current page in the navigation.
	Path      string
	Say       Statements
	Release   Release
	State     State
	Installer string
	// Download is the installer's address, when there is one.
	Download string
}

// Found reports whether there's an installer to offer.
func (v view) Found() bool { return v.State == Found }

// Unreachable reports whether GitHub couldn't be asked.
func (v view) Unreachable() bool { return v.State == Unreachable }

// New prepares the pages.
func New(releases *Releases, log *slog.Logger) (*Site, error) {
	s := &Site{releases: releases, pages: map[string]*template.Template{}, hashes: map[string]string{}, log: log}
	files, err := fs.ReadDir(staticFiles, "static")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		b, err := staticFiles.ReadFile("static/" + f.Name())
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		s.hashes[f.Name()] = hex.EncodeToString(sum[:5])
	}
	funcs := template.FuncMap{"asset": s.asset}
	for _, name := range []string{"home", "download", "privacy", "missing"} {
		t, err := template.New(name).Funcs(funcs).ParseFS(templateFiles, "templates/layout.html", "templates/"+name+".html")
		if err != nil {
			return nil, err
		}
		s.pages[name] = t
	}
	return s, nil
}

// asset is a static file's address with its hash, for templates: {{asset "style.css"}}.
func (s *Site) asset(name string) (string, error) {
	h, ok := s.hashes[name]
	if !ok {
		return "", fmt.Errorf("site: no static file %q; check the name against internal/site/static", name)
	}
	return "/site/" + name + "?v=" + h, nil
}

// Handler routes every path the site answers.
func (s *Site) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page("home"))
	mux.HandleFunc("GET /download", s.page("download"))
	mux.HandleFunc("GET /privacy", s.page("privacy"))
	mux.HandleFunc("GET /updates/{file}", s.update)
	mux.HandleFunc("GET /site/{file}", s.static)
	// For the container's own health check; the public address doesn't route it here.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", s.missing)
	return headers(mux)
}

func (s *Site) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := view{Path: r.URL.Path, Say: say, Installer: Setup}
		// The privacy page shows nothing about Releases, so it never waits for GitHub.
		if name != "privacy" {
			v.Release, v.State = s.releases.Latest(r.Context())
			if v.State == Found {
				v.Download = s.releases.fileURL(v.Release.Tag, Setup)
			}
		}
		s.render(w, http.StatusOK, name, v)
	}
}

func (s *Site) missing(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusNotFound, "missing", view{Say: say})
}

func (s *Site) render(w http.ResponseWriter, status int, name string, v view) {
	var buf bytes.Buffer
	if err := s.pages[name].ExecuteTemplate(&buf, "layout", v); err != nil {
		s.log.Error("page failed", "component", "http", "page", name, "err", fmt.Errorf("templates: %w", err))
		http.Error(w, "This page couldn't be shown. Try again in a moment.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

var (
	// fileName is what an update file may be called.
	fileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)
	// packageName matches an update package; its version says which Release holds it.
	packageName = regexp.MustCompile(`^Plop-(\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)-(?:full|delta)\.nupkg$`)
)

// update redirects a request for one of the desktop app's update files to its GitHub Release.
func (s *Site) update(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if !fileName.MatchString(name) {
		s.missing(w, r)
		return
	}
	// A package's name says which Release holds it, so that answer never changes.
	if m := packageName.FindStringSubmatch(name); m != nil {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.Redirect(w, r, s.releases.fileURL("v"+m[1], name), http.StatusFound)
		return
	}
	latest, state := s.releases.Latest(r.Context())
	switch state {
	case Unreachable:
		// Not "no such file": installed copies should simply check again later.
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Updates can't be checked right now. Try again in a moment.", http.StatusServiceUnavailable)
	case None:
		s.missing(w, r)
	default:
		// Anything else, such as the feed, is the newest Release's, which changes.
		w.Header().Set("Cache-Control", "no-cache")
		http.Redirect(w, r, s.releases.fileURL(latest.Tag, name), http.StatusFound)
	}
}

// static serves one file under /site/, kept for a year when it's asked for by its current hash,
// since that address changes with the file, and for an hour otherwise.
func (s *Site) static(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	hash, ok := s.hashes[name]
	if !ok {
		s.missing(w, r)
		return
	}
	b, err := staticFiles.ReadFile("static/" + name)
	if err != nil {
		s.log.Error("file failed", "component", "http", "file", name, "err", fmt.Errorf("static: %w", err))
		http.Error(w, "This file couldn't be read. Try again in a moment.", http.StatusInternalServerError)
		return
	}
	policy := "public, max-age=3600"
	if r.URL.Query().Get("v") == hash {
		policy = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", policy)
	// Windows' own type table may not know these, so they're named here.
	switch {
	case strings.HasSuffix(name, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(name, ".ico"):
		w.Header().Set("Content-Type", "image/x-icon")
	case strings.HasSuffix(name, ".woff2"):
		w.Header().Set("Content-Type", "font/woff2")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
}

// headers adds the security headers every response carries.
func headers(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		hd.Set("Strict-Transport-Security", "max-age=31536000")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cross-Origin-Opener-Policy", "same-origin")
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
		hd.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
		h.ServeHTTP(w, r)
	})
}
