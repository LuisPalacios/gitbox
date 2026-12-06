package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"time"
)

// ReleaseInfo holds metadata about a GitHub release.
type ReleaseInfo struct {
	TagName   string `json:"tag_name"`
	HTMLURL   string `json:"html_url"`
	Published string `json:"published_at"`
	Assets    []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckResult is the outcome of an update check.
type CheckResult struct {
	Available bool
	Current   string
	Latest    string
	Release   *ReleaseInfo
}

// Options configures the updater.
type Options struct {
	CurrentVersion string       // e.g. "v2.19.2" from ldflags
	Repo           string       // e.g. "LuisPalacios/gitbox"
	HTTPClient     *http.Client // nil = default with 10s timeout
}

func (o *Options) defaults() {
	if o.Repo == "" {
		o.Repo = "LuisPalacios/gitbox"
	}
	if o.HTTPClient == nil {
		o.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
}

// CheckLatest queries GitHub for the latest release. It always asks the
// API: the GUI checks once per launch and every few hours, far below
// GitHub's unauthenticated limit, so a pending update is never hidden.
func CheckLatest(ctx context.Context, opts Options) (*CheckResult, error) {
	opts.defaults()
	return checkLatestAPI(ctx, opts)
}

func checkLatestAPI(ctx context.Context, opts Options) (*CheckResult, error) {
	release, err := fetchLatest(ctx, opts)
	if err != nil {
		return nil, err
	}

	// Compare versions. If the current version is unparseable (a dev build
	// where git describe failed, a shallow clone, or any other tagless
	// state), hide the banner rather than nag with a false positive.
	newer, err := IsNewer(opts.CurrentVersion, release.TagName)
	if err != nil {
		newer = false
	}

	return &CheckResult{
		Available: newer,
		Current:   opts.CurrentVersion,
		Latest:    release.TagName,
		Release:   release,
	}, nil
}

// fetchLatest returns the release GitHub marks as latest.
func fetchLatest(ctx context.Context, opts Options) (*ReleaseInfo, error) {
	var release ReleaseInfo
	if err := getJSON(ctx, opts, "releases/latest", &release); err != nil {
		return nil, err
	}
	return &release, nil
}

// getJSON GETs https://api.github.com/repos/<repo>/<path> and decodes it.
func getJSON(ctx context.Context, opts Options, path string, out any) error {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s", opts.Repo, path)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	req.Header.Set("User-Agent", "gitbox-updater")

	// Use GITHUB_TOKEN if available for higher rate limits.
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "token "+token)
	}

	resp, err := tokenHTTPClient(opts.HTTPClient).Do(req)
	if err != nil {
		return fmt.Errorf("fetching releases: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("GitHub API rate limit exceeded (HTTP 403)")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("parsing release JSON: %w", err)
	}
	return nil
}

// ArtifactName returns the expected zip/artifact name for the current platform.
func ArtifactName() string {
	return artifactNameFor(runtime.GOOS, runtime.GOARCH)
}

// SelfUpdateSupported reports whether this build can download and install
// updates in place. The AppImage build only notifies: its users manage the
// AppImage file themselves, so the GUI sends them to the release page.
func SelfUpdateSupported() bool {
	return !runningFromAppImage() && ArtifactName() != ""
}

// artifactNameFor returns the release artifact name for a given GOOS/GOARCH
// pair, or "" when no release asset exists for that combination. Exported via
// ArtifactName() but separated so tests can cover every supported platform
// without runtime.GOOS/GOARCH.
func artifactNameFor(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "gitbox-win-amd64.zip"
	case "windows/arm64":
		return "gitbox-win-arm64.zip"
	case "darwin/arm64":
		return "gitbox-macos-arm64.zip"
	case "darwin/amd64":
		return "gitbox-macos-amd64.zip"
	case "linux/amd64":
		return "gitbox-linux-amd64.zip"
	default:
		return ""
	}
}

// FindAssetURL finds the download URL for a specific asset in a release.
func FindAssetURL(release *ReleaseInfo, assetName string) string {
	for _, a := range release.Assets {
		if a.Name == assetName {
			return a.BrowserDownloadURL
		}
	}
	return ""
}
