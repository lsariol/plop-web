package site

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Setup is the installer's name in each Release.
const Setup = "Plop-win-Setup.exe"

// feed is the update list installed copies read; a Release without it isn't complete yet.
const feed = "releases.win.json"

// Release is one published version of the desktop app.
type Release struct {
	Version string
	// Tag is its Git tag, such as v0.1.0.
	Tag       string
	Published time.Time
	// Size is the installer's, in bytes.
	Size int64
}

// Date is the day the Release was published, in UTC.
func (r Release) Date() string { return r.Published.UTC().Format("2 January 2006") }

// MB is the installer's size in megabytes.
func (r Release) MB() string { return fmt.Sprintf("%.1f MB", float64(r.Size)/(1<<20)) }

// State is what's known about the newest Release.
type State int

const (
	// Unreachable means GitHub hasn't answered since the site started.
	Unreachable State = iota
	// None means GitHub answered, and there's no installer yet.
	None
	// Found means there's an installer to offer.
	Found
)

// Releases finds and caches the newest GitHub Release that holds an installer.
type Releases struct {
	// Repo is the repository, such as lsariol/plop-desktop.
	Repo string
	// API and Web are GitHub's addresses; tests point them elsewhere.
	API, Web string
	// Fresh is how long an answer is kept, and Retry how long after a failed check the next one waits.
	Fresh, Retry time.Duration

	client *http.Client
	log    *slog.Logger

	// mu is held while asking GitHub, so visitors arriving together cause one question.
	mu     sync.Mutex
	latest Release
	state  State
	next   time.Time
}

// NewReleases watches repo's Releases on GitHub.
func NewReleases(repo string, log *slog.Logger) *Releases {
	return &Releases{
		Repo:   repo,
		API:    "https://api.github.com",
		Web:    "https://github.com",
		Fresh:  10 * time.Minute,
		Retry:  time.Minute,
		client: &http.Client{Timeout: 5 * time.Second},
		log:    log,
	}
}

// Latest is the newest Release with an installer; it's only meaningful when the State is Found.
func (r *Releases) Latest(ctx context.Context) (Release, State) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Now().Before(r.next) {
		return r.latest, r.state
	}
	// A visitor who leaves mustn't fail the check for everyone else.
	latest, state, err := r.fetch(context.WithoutCancel(ctx))
	if err != nil {
		// Keep showing what was known; GitHub may be briefly away.
		r.log.Warn("release check failed", "component", "releases", "err", err)
		r.next = time.Now().Add(r.Retry)
		return r.latest, r.state
	}
	r.latest, r.state, r.next = latest, state, time.Now().Add(r.Fresh)
	return latest, state
}

var versionTag = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// fetch asks GitHub for the Releases and picks the highest version that's complete.
func (r *Releases) fetch(ctx context.Context) (Release, State, error) {
	url := fmt.Sprintf("%s/repos/%s/releases?per_page=20", r.API, r.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, Unreachable, fmt.Errorf("github: building the request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "plop-web")
	resp, err := r.client.Do(req)
	if err != nil {
		return Release{}, Unreachable, fmt.Errorf("github: releases unreachable, check the network: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// No repository yet, so no Release.
		return Release{}, None, nil
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, Unreachable, fmt.Errorf("github: releases answered %s (a rate limit clears within the hour)", resp.Status)
	}
	var list []struct {
		TagName     string    `json:"tag_name"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return Release{}, Unreachable, fmt.Errorf("github: reading the releases: %w", err)
	}
	var best Release
	var bestVersion []int
	for _, rel := range list {
		m := versionTag.FindStringSubmatch(rel.TagName)
		if m == nil || rel.Draft || rel.Prerelease {
			continue
		}
		var size int64
		hasFeed := false
		for _, a := range rel.Assets {
			switch a.Name {
			case Setup:
				size = a.Size
			case feed:
				hasFeed = true
			}
		}
		version := make([]int, 3)
		for i := range version {
			version[i], _ = strconv.Atoi(m[i+1])
		}
		if size > 0 && hasFeed && slices.Compare(version, bestVersion) > 0 {
			best, bestVersion = Release{Version: rel.TagName[1:], Tag: rel.TagName, Published: rel.PublishedAt, Size: size}, version
		}
	}
	if bestVersion == nil {
		return Release{}, None, nil
	}
	return best, Found, nil
}

// fileURL is where a Release's file is downloaded from.
func (r *Releases) fileURL(tag, name string) string {
	return fmt.Sprintf("%s/%s/releases/download/%s/%s", r.Web, r.Repo, tag, name)
}
