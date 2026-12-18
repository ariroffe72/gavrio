// Package upgrade finds gavrio's latest GitHub release, downloads the
// archive for this OS and architecture, checks it against the release's
// checksums.txt and extracts the gavrio binary.
package upgrade

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// BaseURL is the repository's GitHub address. Tests point it at a fake.
var BaseURL = "https://github.com/ariroffe72/gavrio"

var client = &http.Client{
	Timeout: 2 * time.Minute,
	// Latest reads the redirect itself rather than following it.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Latest returns the tag of the newest release, e.g. "v0.4.1". It reads the
// redirect of /releases/latest, which avoids the GitHub API's rate limit.
func Latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, BaseURL+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode/100 != 3 || !strings.Contains(loc, "/releases/tag/") {
		return "", fmt.Errorf("no latest release found (HTTP %d)", resp.StatusCode)
	}
	return path.Base(loc), nil
}

// AssetName is the release archive for goos/goarch, as GoReleaser names it.
func AssetName(goos, goarch string) string {
	if goos == "windows" {
		return fmt.Sprintf("gavrio_%s_%s.zip", goos, goarch)
	}
	return fmt.Sprintf("gavrio_%s_%s.tar.gz", goos, goarch)
}

// Fetch downloads release tag for this machine, verifies its checksum and
// writes the gavrio binary into dir. It returns the binary's path.
func Fetch(ctx context.Context, tag, dir string) (string, error) {
	asset := AssetName(runtime.GOOS, runtime.GOARCH)
	base := BaseURL + "/releases/download/" + tag + "/"
	sums, err := get(ctx, base+"checksums.txt")
	if err != nil {
		return "", err
	}
	want, err := checksum(sums, asset)
	if err != nil {
		return "", err
	}
	archive, err := get(ctx, base+asset)
	if err != nil {
		return "", err
	}
	got := sha256.Sum256(archive)
	if hex.EncodeToString(got[:]) != want {
		return "", fmt.Errorf("%s: checksum mismatch, not installing it", asset)
	}
	name := "gavrio"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var bin []byte
	if strings.HasSuffix(asset, ".zip") {
		bin, err = fromZip(archive, name)
	} else {
		bin, err = fromTarGz(archive, name)
	}
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, name)
	if err := os.WriteFile(out, bin, 0o755); err != nil {
		return "", err
	}
	return out, nil
}

func get(ctx context.Context, url string) ([]byte, error) {
	for range 5 { // follow redirects to GitHub's download host
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode/100 == 3 {
			resp.Body.Close()
			next, err := resp.Request.URL.Parse(resp.Header.Get("Location"))
			if err != nil {
				return nil, err
			}
			url = next.String()
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("download %s: HTTP %d", path.Base(url), resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	}
	return nil, fmt.Errorf("download %s: too many redirects", path.Base(url))
}

// checksum finds asset's SHA-256 in a checksums.txt ("<hex>  <file>").
func checksum(sums []byte, asset string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == asset {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("%s is not in the release's checksums.txt", asset)
}

func fromZip(b []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if path.Base(f.Name) == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("%s not found in the archive", name)
}

func fromTarGz(b []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s not found in the archive", name)
		}
		if err != nil {
			return nil, err
		}
		if path.Base(h.Name) == name && h.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
}

// Newer reports whether release tag a is newer than b. Versions that don't
// parse (a local "dev" build) count as older than any release.
func Newer(a, b string) bool {
	pa, oka := parse(a)
	pb, okb := parse(b)
	if !okb {
		return oka
	}
	if !oka {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
