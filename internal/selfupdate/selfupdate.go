// Package selfupdate checks GitHub Releases for newer yara builds and replaces
// the running binary in place. It mirrors the artifacts produced by goreleaser
// (see .goreleaser.yaml): tar.gz archives named yara_<version>_<os>_<arch>.tar.gz
// plus a checksums.txt.
package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Elsayed91/yara/internal/config"
)

const (
	repoOwner = "Elsayed91"
	repoName  = "yara"

	// maxDownload caps the archive read to guard against a runaway response.
	maxDownload = 200 << 20 // 200 MiB
)

// Asset is a single downloadable file attached to a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Release is the subset of the GitHub release payload we care about.
type Release struct {
	TagName string  `json:"tag_name"`
	HTMLURL string  `json:"html_url"`
	Assets  []Asset `json:"assets"`
}

// FetchLatest returns the most recent published (non-draft) release.
func FetchLatest(ctx context.Context) (*Release, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", repoOwner, repoName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github API returned %s", resp.Status)
	}
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, err
	}
	if rel.TagName == "" {
		return nil, fmt.Errorf("no published release found")
	}
	return &rel, nil
}

// Apply downloads the release asset for the running OS/arch, verifies its
// checksum, and atomically replaces the current executable. On a permission
// error it returns a message hinting at sudo.
func Apply(ctx context.Context, rel *Release) error {
	verNoV := strings.TrimPrefix(rel.TagName, "v")
	assetName := fmt.Sprintf("yara_%s_%s_%s.tar.gz", verNoV, runtime.GOOS, runtime.GOARCH)

	assetURL := ""
	for _, a := range rel.Assets {
		if a.Name == assetName {
			assetURL = a.URL
			break
		}
	}
	if assetURL == "" {
		return fmt.Errorf("no prebuilt binary for %s/%s in release %s", runtime.GOOS, runtime.GOARCH, rel.TagName)
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}

	data, err := download(ctx, assetURL)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", assetName, err)
	}

	// Best-effort integrity check against checksums.txt.
	if want := checksumFor(ctx, rel, assetName); want != "" {
		got := sha256.Sum256(data)
		if hex.EncodeToString(got[:]) != want {
			return fmt.Errorf("checksum mismatch for %s — refusing to install", assetName)
		}
	}

	bin, err := extractBinary(data, "yara")
	if err != nil {
		return err
	}

	// Write next to the current binary, then rename over it. Rename is atomic
	// on the same filesystem and works even while the old binary is running
	// (the inode stays live for the current process).
	dir := filepath.Dir(exePath)
	tmp, err := os.CreateTemp(dir, ".yara-update-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s (try re-running with sudo): %w", dir, err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(bin); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmpName, exePath); err != nil {
		return fmt.Errorf("cannot replace %s (try re-running with sudo): %w", exePath, err)
	}
	return nil
}

func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDownload))
}

// checksumFor fetches checksums.txt and returns the hex sha256 for assetName,
// or "" if the file is absent or the entry is missing (verification is then
// skipped rather than failing the update).
func checksumFor(ctx context.Context, rel *Release, assetName string) string {
	url := ""
	for _, a := range rel.Assets {
		if a.Name == "checksums.txt" {
			url = a.URL
			break
		}
	}
	if url == "" {
		return ""
	}
	data, err := download(ctx, url)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == assetName {
			return fields[0]
		}
	}
	return ""
}

// extractBinary returns the named file's contents from a .tar.gz archive.
func extractBinary(archive []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("opening gzip: %w", err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading tar: %w", err)
		}
		if filepath.Base(hdr.Name) == name {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
	return nil, fmt.Errorf("%q not found in archive", name)
}

// IsNewer reports whether candidate is a strictly newer version than current.
func IsNewer(current, candidate string) bool {
	return compareSemver(candidate, current) > 0
}

// compareSemver compares two MAJOR.MINOR.PATCH[-prerelease] strings, returning
// -1, 0, or 1. A version without a prerelease suffix outranks the same core
// version with one (per semver), so 0.1.0 > 0.1.0-dev.
func compareSemver(a, b string) int {
	a = strings.TrimPrefix(strings.TrimSpace(a), "v")
	b = strings.TrimPrefix(strings.TrimSpace(b), "v")

	aCore, aPre, _ := strings.Cut(a, "-")
	bCore, bPre, _ := strings.Cut(b, "-")

	if c := compareCore(aCore, bCore); c != 0 {
		return c
	}
	switch {
	case aPre == "" && bPre == "":
		return 0
	case aPre == "":
		return 1
	case bPre == "":
		return -1
	default:
		return strings.Compare(aPre, bPre)
	}
}

func compareCore(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var an, bn int
		if i < len(ap) {
			an, _ = strconv.Atoi(ap[i])
		}
		if i < len(bp) {
			bn, _ = strconv.Atoi(bp[i])
		}
		if an != bn {
			if an < bn {
				return -1
			}
			return 1
		}
	}
	return 0
}

// --- Startup notification (throttled) -------------------------------------

type cacheState struct {
	CheckedAt int64  `json:"checked_at"`
	Latest    string `json:"latest"`
}

func cachePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, config.YarDir, ".update-check.json"), nil
}

// NotifyIfOutdated prints a one-line upgrade hint to stderr when a newer release
// exists. The network check is throttled to once per 24h via a cache file in
// ~/.yara, and any failure is silent so startup is never blocked or noisy.
func NotifyIfOutdated(current string) {
	latest := cachedLatest()
	if latest == "" || !IsNewer(current, latest) {
		return
	}
	fmt.Fprintf(os.Stderr,
		"\n  ↑ A new version of yara is available: %s → %s\n    Run `yara update` to upgrade.\n\n",
		current, latest)
}

func cachedLatest() string {
	p, err := cachePath()
	if err != nil {
		return ""
	}
	now := time.Now().Unix()
	const ttl = int64(24 * 60 * 60)

	if data, err := os.ReadFile(p); err == nil {
		var st cacheState
		if json.Unmarshal(data, &st) == nil && now-st.CheckedAt < ttl {
			return st.Latest
		}
	}

	// Stale or missing: refresh with a short timeout so we never hang startup.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rel, err := FetchLatest(ctx)
	if err != nil {
		// Stamp the attempt so we don't retry on every invocation.
		writeCache(p, cacheState{CheckedAt: now})
		return ""
	}
	writeCache(p, cacheState{CheckedAt: now, Latest: rel.TagName})
	return rel.TagName
}

func writeCache(path string, st cacheState) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	if data, err := json.Marshal(st); err == nil {
		_ = os.WriteFile(path, data, 0o644)
	}
}
