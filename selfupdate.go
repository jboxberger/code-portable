//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// The launcher updates itself. At every start it asks GitHub, where its
// releases are published, for the latest one; if that is newer than the
// file that is running, it offers to install it.
//
// What is downloaded replaces the launcher and is started, so it is checked
// three times before that happens:
//
//  1. Where it comes from is fixed: the release of the repository selfRepo,
//     asked for at api.github.com over HTTPS. Neither is a setting; config.ini
//     can only switch the check off.
//  2. The download has to have the SHA-256 the release names for it.
//  3. The download has to carry a valid Authenticode signature of the same
//     signer as the file that is running. This is the check that counts: who
//     gets hold of the repository still cannot sign.
//
// A launcher that is not signed itself - one built by hand - has nothing to
// compare with and does not update itself.

const (
	selfRepo      = "jboxberger/code-portable"
	selfAPIHost   = "api.github.com"
	selfLatestURL = "https://" + selfAPIHost + "/repos/" + selfRepo + "/releases/latest"
	// every file of a release is below this address
	selfDownloadPrefix = "https://github.com/" + selfRepo + "/releases/download/"
	selfExeName        = "CodePortable.exe"
	// set for the launcher that was just installed: it does not look again
	selfUpdatedEnv = "CODEPORTABLE_UPDATED"
)

var versionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)

// selfRelease is the latest release of the launcher.
type selfRelease struct {
	Version string // without a leading "v"
	ExeURL  string
	SumURL  string // the file with the SHA-256 of the exe
}

// parseSelfRelease reads the answer of GitHub to "the latest release" and
// accepts it only if it is complete: a version, the exe and its checksum
// file, both at the address of this repository.
func parseSelfRelease(r io.Reader) (*selfRelease, error) {
	var answer struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(r, 4<<20)).Decode(&answer); err != nil {
		return nil, fmt.Errorf("unexpected response from GitHub: %v", err)
	}
	rel := &selfRelease{Version: strings.TrimPrefix(answer.TagName, "v")}
	if !versionPattern.MatchString(rel.Version) {
		return nil, fmt.Errorf("the latest release has no version as its tag (%q)", answer.TagName)
	}
	for _, a := range answer.Assets {
		switch a.Name {
		case selfExeName:
			rel.ExeURL = a.URL
		case selfExeName + ".sha256":
			rel.SumURL = a.URL
		}
	}
	for what, u := range map[string]string{selfExeName: rel.ExeURL, selfExeName + ".sha256": rel.SumURL} {
		if u == "" {
			return nil, fmt.Errorf("the release %s has no file %s", rel.Version, what)
		}
		if !strings.HasPrefix(u, selfDownloadPrefix) {
			return nil, fmt.Errorf("the release %s names %s at an unexpected address", rel.Version, what)
		}
	}
	return rel, nil
}

// selfAPIRedirect keeps the question for the latest release at api.github.com.
func selfAPIRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" || !strings.EqualFold(req.URL.Host, selfAPIHost) || req.URL.User != nil {
		return fmt.Errorf("GitHub redirects to %s, which is refused", req.URL.Host)
	}
	return nil
}

// fetchSelfRelease asks GitHub for the latest release of the launcher.
func fetchSelfRelease() (*selfRelease, error) {
	req, err := http.NewRequest(http.MethodGet, selfLatestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CodePortable/"+version)
	client := &http.Client{Timeout: updateCheckTimeout, CheckRedirect: selfAPIRedirect}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub responded with HTTP %d", resp.StatusCode)
	}
	return parseSelfRelease(resp.Body)
}

// parseSumFile reads a checksum file as sha256sum writes it ("<hash>  <name>")
// and returns the hash.
func parseSumFile(content string) (string, error) {
	fields := strings.Fields(content)
	if len(fields) == 0 || !isSHA256(fields[0]) {
		return "", errors.New("the checksum file of the release does not start with a SHA-256")
	}
	return strings.ToLower(fields[0]), nil
}

// fetchSelfSum downloads the checksum file of a release.
func fetchSelfSum(sumURL string) (string, error) {
	u, err := checkDownloadURL(sumURL)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 4 * updateCheckTimeout, CheckRedirect: downloadRedirect}
	resp, err := client.Get(u.String())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the checksum file responded with HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	return parseSumFile(string(raw))
}

// selfUpdateCandidate decides whether there is something to offer: the
// latest release, if the check is switched on, this launcher can be updated
// at all, and the release is newer. Otherwise nil; why is in the logfile.
// It makes one request and is run beside the query for Code.
func selfUpdateCandidate(cfg *config, exePath string) (rel *selfRelease, signer string) {
	switch {
	case !cfg.SelfUpdate:
		logInfo("self-update: switched off in config.ini (selfupdate = no)")
		return nil, ""
	case os.Getenv(selfUpdatedEnv) != "":
		// only for this start: Code, started below, must not inherit it
		os.Unsetenv(selfUpdatedEnv)
		logInfo("self-update: this launcher was installed just now, not looking again")
		return nil, ""
	case !versionPattern.MatchString(version):
		logInfo("self-update: this launcher has no version (%q), it does not update itself", version)
		return nil, ""
	}
	signer, err := fileSigner(exePath)
	if err != nil {
		logInfo("self-update: this launcher is not signed (%v), it does not update itself", err)
		return nil, ""
	}
	rel, err = fetchSelfRelease()
	if err != nil {
		// Offline, GitHub unreachable or its limit of requests reached: the
		// next start asks again.
		logWarn("self-update: looking for a new version failed: %v", err)
		return nil, ""
	}
	if !isNewer(rel.Version, version) {
		logInfo("self-update: no new version (this: %s, latest: %s)", version, rel.Version)
		return nil, ""
	}
	logInfo("self-update: new version available: %s -> %s", version, rel.Version)
	return rel, signer
}

// offerSelfUpdate shows the dialog for a new version of the launcher. The
// checkbox below it is the setting "selfupdate": taking the tick away writes
// "selfupdate = no" into config.ini, whatever button is clicked then.
// Returns true if the user wants the update.
func offerSelfUpdate(cfg *config, cfgPath string, rel *selfRelease) bool {
	msg := fmt.Sprintf("A new version of CodePortable is available.\n\n"+
		"Installed version:  %s\nAvailable version:  %s\n\nUpdate now?", version, rel.Version)
	keep := true
	yes := askYesNoCheck("CodePortable update", msg, "Check for updates of CodePortable automatically", &keep)
	if !keep {
		cfg.SelfUpdate = false
		if err := setConfigValue(cfgPath, "selfupdate", "no"); err != nil {
			logError("self-update: config.ini could not be changed: %v", err)
			errorDialog(appTitle, "The setting could not be saved in config.ini:\n\n"+err.Error())
		} else {
			logInfo("self-update: switched off by the user (selfupdate = no written to config.ini)")
		}
	}
	if !yes {
		logInfo("self-update: declined by user")
	}
	return yes
}

// installSelfUpdate downloads the release, checks it, puts it in the place
// of the running launcher and starts it with the arguments this one was
// started with. On success it does not return: the new launcher takes over.
// If anything fails, the running launcher is left as it is and goes on.
func installSelfUpdate(rel *selfRelease, signer, exePath string) {
	newPath := exePath + ".new"
	oldPath := exePath + ".old"
	os.Remove(newPath)
	giveUp := func(msg string) {
		os.Remove(newPath)
		logError("self-update: %s", msg)
		errorDialog(appTitle, "CodePortable was not updated:\n\n"+msg+"\n\nThe installed version goes on.")
	}

	win := newProgressWin(appTitle)
	status := "Downloading CodePortable " + rel.Version + " ..."
	win.SetStatus(status)
	sum, err := fetchSelfSum(rel.SumURL)
	if err == nil {
		err = downloadZip(&updateInfo{URL: rel.ExeURL, ProductVersion: rel.Version, SHA256Hash: sum},
			newPath, win.Canceled, func(done, total int64) { win.SetProgress(done, total) })
	}
	if err == nil && win.Canceled() {
		err = errCanceled
	}
	win.Close()
	if err == errCanceled {
		os.Remove(newPath)
		logInfo("self-update: download canceled by user")
		return
	}
	if err != nil {
		giveUp("The download failed:\n" + err.Error())
		return
	}
	logInfo("self-update: download finished and SHA-256 verified")

	// The check that counts: the same signer as the file that is running.
	newSigner, err := fileSigner(newPath)
	if err != nil {
		giveUp("The downloaded file is not signed:\n" + err.Error())
		return
	}
	if newSigner != signer {
		giveUp(fmt.Sprintf("The downloaded file is signed by %q, this launcher by %q.", newSigner, signer))
		return
	}
	logInfo("self-update: signature verified (signer: %s)", newSigner)

	// A running exe cannot be overwritten, but it can be renamed.
	os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		giveUp("The launcher could not be replaced:\n" + err.Error())
		return
	}
	if err := os.Rename(newPath, exePath); err != nil {
		os.Rename(oldPath, exePath)
		giveUp("The launcher could not be replaced:\n" + err.Error())
		return
	}

	cmd := exec.Command(exePath, os.Args[1:]...)
	cmd.Env = append(os.Environ(), selfUpdatedEnv+"=1")
	if err := cmd.Start(); err != nil {
		// back to the launcher that works
		os.Remove(exePath)
		os.Rename(oldPath, exePath)
		giveUp("The new version could not be started:\n" + err.Error())
		return
	}
	logInfo("self-update: version %s installed and started, this one exits", rel.Version)
	closeLog()
	os.Exit(0)
}

// cleanupSelfUpdate removes what an update of the launcher left behind: the
// previous exe. Right after an update the previous launcher is still on its
// way out and Windows does not let go of its file yet, so the removal is
// tried again for a moment instead of leaving the file until the next start.
func cleanupSelfUpdate(exePath string) {
	os.Remove(exePath + ".new")
	old := exePath + ".old"
	for i := 0; i < 50; i++ { // 5 seconds at most, usually one or two rounds
		err := os.Remove(old)
		if err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	logWarn("self-update: the previous launcher %s could not be removed", old)
}
