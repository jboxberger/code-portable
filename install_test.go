//go:build windows

package main

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodHash = "4e6ab3d7468ea9c0aeb743c81a38af44031605be9e410f62d6f830ed5e46d75a"

func TestAPIURLPointsToAPIHost(t *testing.T) {
	u, err := url.Parse(apiURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkAPILocation(u); err != nil {
		t.Errorf("the constant apiURL (%s) is not on apiHost: %v", apiURL, err)
	}
}

// The update server is a constant; a line "apiurl" in config.ini, as every
// launcher up to 0.9.2 wrote it, must not have any effect.
func TestConfigCannotChangeTheUpdateServer(t *testing.T) {
	dir := t.TempDir()

	old := filepath.Join(dir, "old.ini")
	content := "[update]\napiurl = https://evil.example/latest\nkeepversions = 3\nloglevel = info\n"
	if err := os.WriteFile(old, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := loadConfig(old)
	if cfg.KeepVersions != 3 || cfg.LogLevel != "info" {
		t.Errorf("the other settings were not read: %+v", cfg)
	}
	if cfg.IgnoredAPIURL != "https://evil.example/latest" {
		t.Errorf("IgnoredAPIURL = %q", cfg.IgnoredAPIURL)
	}

	// a config.ini created now does not offer the setting any more
	fresh := filepath.Join(dir, "fresh.ini")
	cfg = loadConfig(fresh)
	written, err := os.ReadFile(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(written)), "apiurl") {
		t.Error("a new config.ini still mentions apiurl")
	}
	if strings.Contains(string(written), "%!") {
		t.Errorf("the template and its arguments do not match:\n%s", written)
	}
	if cfg.KeepVersions != defaultKeepVersions || cfg.LogLevel != defaultLogLevel || cfg.IgnoredAPIURL != "" {
		t.Errorf("defaults of a new config.ini: %+v", cfg)
	}
	if again := loadConfig(fresh); *again != *cfg {
		t.Errorf("the written config.ini reads as %+v, expected %+v", again, cfg)
	}
}

func redirectTo(t *testing.T, raw string) *http.Request {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
	return &http.Request{URL: u}
}

func TestAPIRedirectStaysOnHost(t *testing.T) {
	via := []*http.Request{redirectTo(t, apiURL)}

	for _, raw := range []string{
		"https://update.code.visualstudio.com/api/other",
		"HTTPS://UPDATE.CODE.VISUALSTUDIO.COM/api/other",
	} {
		if err := apiRedirect(redirectTo(t, raw), via); err != nil {
			t.Errorf("redirect on the same server (%s) refused: %v", raw, err)
		}
	}

	for _, raw := range []string{
		// what the server really does for some paths: on to the CDN
		"https://vscode.download.prss.microsoft.com/dbazure/download/stable/x/VSCode-win32-x64-1.120.0.zip",
		"https://evil.example/latest",
		"http://update.code.visualstudio.com/api/update/win32-x64-archive/stable/latest",
		"file:///C:/evil.json",
		// names that merely look like the right one
		"https://update.code.visualstudio.com.evil.example/x",
		"https://evil-update.code.visualstudio.com/x",
		"https://code.visualstudio.com/x",
		"https://evil.example/update.code.visualstudio.com/x",
		"https://evil.example/?u=https://update.code.visualstudio.com/",
		// the right name as user name, the real host behind the @
		"https://update.code.visualstudio.com@evil.example/x",
		"https://update.code.visualstudio.com:pw@evil.example/x",
		"https://user@update.code.visualstudio.com/x",
		// other port, trailing dot
		"https://update.code.visualstudio.com:8443/x",
		"https://update.code.visualstudio.com./x",
		"https:///update.code.visualstudio.com/x",
	} {
		if err := apiRedirect(redirectTo(t, raw), via); err == nil {
			t.Errorf("redirect of the version query to %s accepted", raw)
		}
	}

	var many []*http.Request
	for i := 0; i < maxRedirects; i++ {
		many = append(many, redirectTo(t, apiURL))
	}
	if err := apiRedirect(redirectTo(t, apiURL), many); err == nil {
		t.Errorf("more than %d redirects accepted", maxRedirects)
	}
}

func TestDownloadRedirectHTTPSOnly(t *testing.T) {
	via := []*http.Request{redirectTo(t, "https://vscode.download.prss.microsoft.com/a.zip")}
	if err := downloadRedirect(redirectTo(t, "https://other-cdn.example/a.zip"), via); err != nil {
		t.Errorf("https redirect of the download refused: %v", err)
	}
	if err := downloadRedirect(redirectTo(t, "http://other-cdn.example/a.zip"), via); err == nil {
		t.Error("http redirect of the download accepted")
	}
}

func TestParseUpdateInfo(t *testing.T) {
	const dl = "https://vscode.download.prss.microsoft.com/dbazure/download/stable/x/VSCode-win32-x64-1.151.1.zip"
	answer := func(u, version, hash string) string {
		return `{"url":"` + u + `","productVersion":"` + version + `","sha256hash":"` + hash + `","name":"x"}`
	}

	info, err := parseUpdateInfo(strings.NewReader(answer(dl, "1.151.1", goodHash)))
	if err != nil {
		t.Fatalf("a complete answer was refused: %v", err)
	}
	if info.URL != dl || info.ProductVersion != "1.151.1" || info.SHA256Hash != goodHash {
		t.Errorf("answer read as %+v", info)
	}
	if _, err := parseUpdateInfo(strings.NewReader(answer(dl, "1.151.1", strings.ToUpper(goodHash)))); err != nil {
		t.Errorf("a checksum in capitals was refused: %v", err)
	}

	for name, body := range map[string]string{
		"no checksum":           answer(dl, "1.151.1", ""),
		"checksum too short":    answer(dl, "1.151.1", goodHash[:40]),
		"checksum not hex":      answer(dl, "1.151.1", strings.Repeat("z", 64)),
		"checksum field absent": `{"url":"` + dl + `","productVersion":"1.151.1"}`,
		"download over http":    answer("http://vscode.download.prss.microsoft.com/a.zip", "1.151.1", goodHash),
		"download from a file":  answer("file:///C:/a.zip", "1.151.1", goodHash),
		"no download url":       answer("", "1.151.1", goodHash),
		"no version":            answer(dl, "", goodHash),
		"not json":              "<html>captive portal</html>",
	} {
		if info, err := parseUpdateInfo(strings.NewReader(body)); err == nil {
			t.Errorf("%s: accepted as %+v", name, info)
		}
	}
}

func TestDownloadZipNeedsChecksumAndHTTPS(t *testing.T) {
	never := func() bool { return false }
	quiet := func(done, total int64) {}
	dest := filepath.Join(t.TempDir(), "code.zip")

	// Both are refused before any request: 192.0.2.1 would not answer.
	err := downloadZip(&updateInfo{URL: "https://192.0.2.1/a.zip", ProductVersion: "1.0.0"}, dest, never, quiet)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("download without a checksum: %v", err)
	}
	err = downloadZip(&updateInfo{URL: "http://192.0.2.1/a.zip", ProductVersion: "1.0.0", SHA256Hash: goodHash}, dest, never, quiet)
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("download over http: %v", err)
	}
}
