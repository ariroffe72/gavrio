package upgrade

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

func archive(t *testing.T, name string, body []byte) []byte {
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create(name)
		w.Write(body)
		zw.Close()
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	tw.Write(body)
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func fakeRelease(t *testing.T, tag string, arch []byte, sum string) {
	asset := AssetName(runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			http.Redirect(w, r, "/releases/tag/"+tag, http.StatusFound)
		case "/releases/download/" + tag + "/checksums.txt":
			fmt.Fprintf(w, "%s  other_file.zip\n%s  %s\n", strings.Repeat("0", 64), sum, asset)
		case "/releases/download/" + tag + "/" + asset:
			// GitHub serves assets from another host via a redirect.
			http.Redirect(w, r, "/cdn/"+asset, http.StatusFound)
		case "/cdn/" + asset:
			w.Write(arch)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	old := BaseURL
	BaseURL = srv.URL
	t.Cleanup(func() { BaseURL = old })
}

func binName() string {
	if runtime.GOOS == "windows" {
		return "gavrio.exe"
	}
	return "gavrio"
}

func TestLatestAndFetch(t *testing.T) {
	arch := archive(t, binName(), []byte("new gavrio"))
	sum := sha256.Sum256(arch)
	fakeRelease(t, "v9.9.9", arch, hex.EncodeToString(sum[:]))

	tag, err := Latest(context.Background())
	if err != nil || tag != "v9.9.9" {
		t.Fatalf("Latest = %q, %v", tag, err)
	}
	bin, err := Fetch(context.Background(), tag, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "new gavrio" {
		t.Fatalf("got %q", b)
	}
}

func TestFetchRejectsBadChecksum(t *testing.T) {
	arch := archive(t, binName(), []byte("tampered"))
	fakeRelease(t, "v9.9.9", arch, strings.Repeat("a", 64))
	dir := t.TempDir()
	if _, err := Fetch(context.Background(), "v9.9.9", dir); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("want checksum error, got %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatal("wrote a binary despite the bad checksum")
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.4.1", "v0.4.0", true},
		{"v0.10.0", "v0.9.9", true},
		{"v0.4.0", "v0.4.0", false},
		{"v0.3.9", "v0.4.0", false},
		{"v0.4.1", "dev", true},
		{"dev", "v0.4.1", false},
		{"v1.0.0", "v1.0.0-rc1", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
