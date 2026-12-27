//go:build windows

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const releaseBase = "https://github.com/jboxberger/code-portable/releases/download/"

// the answer of GitHub, reduced to the fields that are read
func releaseJSON(tag string, assets map[string]string) string {
	var parts []string
	for name, u := range assets {
		parts = append(parts, `{"name":"`+name+`","size":1,"browser_download_url":"`+u+`"}`)
	}
	return `{"tag_name":"` + tag + `","name":"CodePortable ` + tag + `","draft":false,"assets":[` + strings.Join(parts, ",") + `]}`
}

func TestParseSelfRelease(t *testing.T) {
	good := map[string]string{
		"CodePortable.exe":        releaseBase + "0.9.6/CodePortable.exe",
		"CodePortable.exe.sha256": releaseBase + "0.9.6/CodePortable.exe.sha256",
		"THIRD-PARTY-NOTICES.txt": releaseBase + "0.9.6/THIRD-PARTY-NOTICES.txt",
	}
	for _, tag := range []string{"0.9.6", "v0.9.6"} {
		rel, err := parseSelfRelease(strings.NewReader(releaseJSON(tag, good)))
		if err != nil {
			t.Fatalf("tag %s: a complete release was refused: %v", tag, err)
		}
		if rel.Version != "0.9.6" || rel.ExeURL != good["CodePortable.exe"] || rel.SumURL != good["CodePortable.exe.sha256"] {
			t.Errorf("tag %s: release read as %+v", tag, rel)
		}
	}

	without := func(name string) map[string]string {
		m := map[string]string{}
		for k, v := range good {
			if k != name {
				m[k] = v
			}
		}
		return m
	}
	elsewhere := func(name, u string) map[string]string {
		m := without(name)
		m[name] = u
		return m
	}
	for what, body := range map[string]string{
		"no exe":                 releaseJSON("0.9.6", without("CodePortable.exe")),
		"no checksum file":       releaseJSON("0.9.6", without("CodePortable.exe.sha256")),
		"exe on another server":  releaseJSON("0.9.6", elsewhere("CodePortable.exe", "https://evil.example/CodePortable.exe")),
		"exe of another project": releaseJSON("0.9.6", elsewhere("CodePortable.exe", "https://github.com/someone/else/releases/download/0.9.6/CodePortable.exe")),
		"exe over http":          releaseJSON("0.9.6", elsewhere("CodePortable.exe", "http://github.com/jboxberger/code-portable/releases/download/0.9.6/CodePortable.exe")),
		"checksum elsewhere":     releaseJSON("0.9.6", elsewhere("CodePortable.exe.sha256", "https://evil.example/x.sha256")),
		"tag is not a version":   releaseJSON("latest", good),
		"tag with a path":        releaseJSON("0.9.6/../x", good),
		"no tag":                 releaseJSON("", good),
		"not json":               "<html>rate limit</html>",
	} {
		if rel, err := parseSelfRelease(strings.NewReader(body)); err == nil {
			t.Errorf("%s: accepted as %+v", what, rel)
		}
	}
}

func TestParseSumFile(t *testing.T) {
	for _, content := range []string{
		goodHash + "  CodePortable.exe\n",
		strings.ToUpper(goodHash) + "  CodePortable.exe\r\n",
		goodHash,
	} {
		got, err := parseSumFile(content)
		if err != nil || got != goodHash {
			t.Errorf("parseSumFile(%q) = %q, %v", content, got, err)
		}
	}
	for _, content := range []string{"", "\n", "CodePortable.exe  " + goodHash, goodHash[:40] + "  CodePortable.exe", "<html>not found</html>"} {
		if got, err := parseSumFile(content); err == nil {
			t.Errorf("parseSumFile(%q) accepted as %q", content, got)
		}
	}
}

func TestSelfAPIRedirectStaysAtGitHubAPI(t *testing.T) {
	via := []*http.Request{redirectTo(t, selfLatestURL)}
	if err := selfAPIRedirect(redirectTo(t, "https://api.github.com/repositories/1/releases/latest"), via); err != nil {
		t.Errorf("redirect at api.github.com refused: %v", err)
	}
	for _, raw := range []string{
		"https://github.com/jboxberger/code-portable/releases/latest",
		"https://api.github.com.evil.example/x",
		"https://evil.example/repos/jboxberger/code-portable/releases/latest",
		"http://api.github.com/repos/jboxberger/code-portable/releases/latest",
		"https://api.github.com@evil.example/x",
	} {
		if err := selfAPIRedirect(redirectTo(t, raw), via); err == nil {
			t.Errorf("redirect to %s accepted", raw)
		}
	}
}

func TestSelfUpdateNeedsVersionSignatureAndSetting(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := version
	defer func() { version = old }()

	// None of these may ask GitHub: each ends before the request.
	version = "0.9.5"
	if rel, _ := selfUpdateCandidate(&config{SelfUpdate: false}, exe); rel != nil {
		t.Error("an update was offered although selfupdate = no")
	}
	version = "dev"
	if rel, _ := selfUpdateCandidate(&config{SelfUpdate: true}, exe); rel != nil {
		t.Error("an update was offered to a launcher without a version")
	}
	// the test program is not signed: nothing to compare a download with
	version = "0.0.1"
	if _, err := fileSigner(exe); err == nil {
		t.Skip("the test program is signed, which this test does not expect")
	}
	if rel, _ := selfUpdateCandidate(&config{SelfUpdate: true}, exe); rel != nil {
		t.Error("an update was offered to a launcher that is not signed")
	}
}

func TestFileSignerRefusesUnsignedFiles(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.exe")
	if err := os.WriteFile(plain, []byte("MZ this is not a program"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{plain, filepath.Join(dir, "missing.exe")} {
		if name, err := fileSigner(f); err == nil {
			t.Errorf("fileSigner(%s) = %q without an error", filepath.Base(f), name)
		}
	}
}

func TestSelfUpdateSetting(t *testing.T) {
	dir := t.TempDir()

	// a new config.ini has the setting, switched on
	fresh := filepath.Join(dir, "fresh.ini")
	if cfg := loadConfig(fresh); !cfg.SelfUpdate {
		t.Error("selfupdate is off in a new config.ini")
	}
	written, _ := os.ReadFile(fresh)
	if !strings.Contains(string(written), "\nselfupdate = yes\n") {
		t.Error("a new config.ini has no line 'selfupdate = yes'")
	}

	// a config.ini of an older launcher does not have it: on, until switched off
	older := filepath.Join(dir, "older.ini")
	before := "; a comment that stays\r\n[update]\r\nkeepversions = 3\r\nloglevel = info\r\n"
	if err := os.WriteFile(older, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg := loadConfig(older); !cfg.SelfUpdate {
		t.Error("selfupdate is off without the line in config.ini")
	}
	if err := setConfigValue(older, "selfupdate", "no"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(older)
	if want := before + "selfupdate = no\r\n"; string(got) != want {
		t.Errorf("after switching off:\n%q\nexpected:\n%q", got, want)
	}
	cfg := loadConfig(older)
	if cfg.SelfUpdate || cfg.KeepVersions != 3 || cfg.LogLevel != "info" {
		t.Errorf("config read as %+v", cfg)
	}

	// the line is there: only its value changes, whatever its spelling
	for _, line := range []string{"selfupdate = yes", "SelfUpdate=YES", "  selfupdate   =   on  "} {
		f := filepath.Join(dir, "has.ini")
		content := "; selfupdate = yes   <- a comment, not the setting\n[update]\nkeepversions = 5\n" + line + "\nloglevel = warn\n"
		if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if !loadConfig(f).SelfUpdate {
			t.Errorf("%q is not read as on", line)
		}
		if err := setConfigValue(f, "selfupdate", "no"); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(f)
		want := "; selfupdate = yes   <- a comment, not the setting\n[update]\nkeepversions = 5\nselfupdate = no\nloglevel = warn\n"
		if string(got) != want {
			t.Errorf("%q changed to:\n%q\nexpected:\n%q", line, got, want)
		}
		if loadConfig(f).SelfUpdate {
			t.Errorf("after %q was changed, selfupdate is still on", line)
		}
	}
}
