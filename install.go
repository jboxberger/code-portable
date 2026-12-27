//go:build windows

package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// What the launcher downloads, it unpacks and starts. So that nobody can
// make this program fetch something else, the source is fixed in three
// steps:
//
//  1. The address asked for the version is the constant apiURL. It is not a
//     setting: config.ini cannot change it. Redirects of that query have to
//     stay on apiHost.
//  2. TLS then proves that the answer - the download URL and the SHA-256 of
//     the file - comes from that server.
//  3. The download has to have exactly that SHA-256. Which server delivers
//     it does not matter any more (Microsoft changes its CDN now and then),
//     so the download URL only has to be https.
//
// Step 3 carries the other two: an answer without a checksum is refused.

// apiHost is the only server asked which version to install and where to
// get it from.
const apiHost = "update.code.visualstudio.com"

// apiURL returns metadata (download URL, version, SHA-256) for the latest
// portable version (win32-x64-archive = ZIP) on the stable channel. Should
// Microsoft ever change the path, this is the place - and a new release of
// the launcher the way to get it to its users.
const apiURL = "https://" + apiHost + "/api/update/win32-x64-archive/stable/latest"

// maxRedirects limits the redirects followed for one request.
const maxRedirects = 5

// checkAPILocation reports why u is not a place the version may be asked
// at; nil if it is one.
func checkAPILocation(u *url.URL) error {
	if u.Scheme != "https" {
		return errors.New("it has to start with https://")
	}
	if u.User != nil {
		return errors.New("it must not contain a user name")
	}
	// Host is compared as a whole, port included: no other port, no trailing
	// dot, no longer name that merely starts or ends like the right one.
	if !strings.EqualFold(u.Host, apiHost) {
		return errors.New("the server has to be " + apiHost)
	}
	return nil
}

// apiRedirect is the redirect policy of the version query: a redirect may
// not lead away from apiHost, otherwise the answer could come from anywhere.
func apiRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if err := checkAPILocation(req.URL); err != nil {
		return fmt.Errorf("the update server redirects to %s, which is refused: %v", req.URL.Host, err)
	}
	return nil
}

// checkDownloadURL accepts the download URL named by the update server. Any
// server will do - the checksum decides - but only over https.
func checkDownloadURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, errors.New("the update server named an invalid download URL")
	}
	if u.Scheme != "https" {
		return nil, errors.New("the download URL has to start with https://")
	}
	return u, nil
}

// downloadRedirect is the redirect policy of the download: https only.
func downloadRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("the download redirects to %s without https, which is refused", req.URL.Host)
	}
	return nil
}

// isSHA256 reports whether s is a SHA-256 in hexadecimal notation.
func isSHA256(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// errCanceled signals a cancellation by the user.
var errCanceled = errors.New("canceled by user")

type updateInfo struct {
	URL            string `json:"url"`
	ProductVersion string `json:"productVersion"`
	SHA256Hash     string `json:"sha256hash"`
}

// updateCheckTimeout limits the version query. The check blocks the
// program start on every launch, but only downloads a tiny JSON - a
// healthy server answers in under a second. Without a network the call
// usually fails immediately (DNS error); only when a connection exists
// that swallows packets (captive portal, firewall) does it run into the
// timeout. Chosen short so that VS Code does not hang for seconds in that
// case.
const updateCheckTimeout = 5 * time.Second

// fetchLatest queries the latest available Code version from apiURL.
func fetchLatest() (*updateInfo, error) {
	client := &http.Client{Timeout: updateCheckTimeout, CheckRedirect: apiRedirect}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update server responded with HTTP %d", resp.StatusCode)
	}
	return parseUpdateInfo(resp.Body)
}

// parseUpdateInfo reads the answer of the update server and refuses one
// that could not be verified later: the checksum is not optional.
func parseUpdateInfo(r io.Reader) (*updateInfo, error) {
	var info updateInfo
	// the answer is a few hundred bytes; the limit keeps a wrong one small
	if err := json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&info); err != nil {
		return nil, fmt.Errorf("unexpected response from the update server: %v", err)
	}
	if info.URL == "" || info.ProductVersion == "" {
		return nil, errors.New("unexpected response from the update server")
	}
	if !isSHA256(info.SHA256Hash) {
		return nil, errors.New("the update server named no SHA-256 checksum for the download")
	}
	if _, err := checkDownloadURL(info.URL); err != nil {
		return nil, err
	}
	return &info, nil
}

// downloadZip downloads the ZIP to destPath, reports progress via
// progress(done, total), verifies the SHA-256 checksum and aborts as soon
// as canceled() returns true. Without a checksum nothing is downloaded.
func downloadZip(info *updateInfo, destPath string, canceled func() bool, progress func(done, total int64)) error {
	u, err := checkDownloadURL(info.URL)
	if err != nil {
		return err
	}
	if !isSHA256(info.SHA256Hash) {
		return errors.New("no SHA-256 checksum for the download")
	}
	client := &http.Client{CheckRedirect: downloadRedirect}
	resp, err := client.Get(u.String())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download responded with HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	hash := sha256.New()
	dst := io.MultiWriter(out, hash)

	total := resp.ContentLength
	buf := make([]byte, 256*1024)
	var done int64
	lastReport := time.Time{}
	for {
		if canceled() {
			return errCanceled
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if time.Since(lastReport) > 100*time.Millisecond {
				progress(done, total)
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	progress(done, total)

	got := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(got, info.SHA256Hash) {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", info.SHA256Hash, got)
	}
	return nil
}

// extractZip extracts the Code ZIP to destDir, reports progress via
// progress(done, total) per extracted file and aborts as soon as
// canceled() returns true. The portable ZIP contains Code.exe directly at
// the top level.
func extractZip(zipPath, destDir string, canceled func() bool, progress func(done, total int)) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	total := len(r.File)
	for i, f := range r.File {
		if canceled() {
			return errCanceled
		}
		target := filepath.Join(destDir, filepath.FromSlash(f.Name))
		// Protection against zip slip (paths like "..\..\foo").
		rel, err := filepath.Rel(destDir, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("illegal path in archive: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
		if err != nil {
			src.Close()
			return err
		}
		_, err = io.Copy(dst, src)
		src.Close()
		if cerr := dst.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		if i%50 == 0 || i == total-1 {
			progress(i+1, total)
		}
	}
	return nil
}

// copyDir copies a folder recursively (for carrying over the user data
// into the new version) and aborts as soon as canceled() returns true.
func copyDir(src, dst string, canceled func() bool) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if canceled() {
			return errCanceled
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	return nil
}
