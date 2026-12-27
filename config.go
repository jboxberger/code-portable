//go:build windows

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const defaultKeepVersions = 5

const defaultLogLevel = "warn"

// Where Code is downloaded from is not a setting, see install.go.
const configTemplate = `; =====================================================================
; Code Portable Launcher - Configuration
; =====================================================================
;
; Where Code is downloaded from cannot be set here: the launcher always
; asks Microsoft's update server for the latest stable version.
;
; keepversions
; ------------
; How many previous versions to keep as a backup in the "old" folder.
; On every update the active "current" folder is moved to
; "old\<version>" (including its data folder), so any version can be
; restored quickly. Once more than this many folders exist in "old",
; the oldest ones are deleted.
;
; Default: %d   (0 = keep none, delete every previous version)
;
; loglevel
; --------
; Minimum severity written to the logfile next to the EXE
; (<ExeName>.log). The logfile is created only once a message of at
; least this level occurs, so at the default level a cleanly working
; launcher writes no logfile at all.
;
;   error   only failures
;   warn    failures + warnings, e.g. update check offline (default)
;   info    full trace of every step (use for debugging)
;
; Default: %s
;
; selfupdate
; ----------
; Whether the launcher looks for a new version of itself at every start
; and offers to install it. It asks GitHub, where its releases are
; published, and only installs a file that carries the same signature
; as this one. The dialog that offers an update has a checkbox that
; sets this to "no".
;
;   yes   look for a new version of the launcher (default)
;   no    never
;
; Default: yes
;
; =====================================================================

[update]
keepversions = %d
loglevel = %s
selfupdate = yes
`

type config struct {
	KeepVersions int
	LogLevel     string
	// SelfUpdate: look for a new version of the launcher at every start.
	SelfUpdate bool
	// IgnoredAPIURL is the value of a line "apiurl" in config.ini. Launchers
	// up to 0.9.2 wrote one and used it; it has no effect any more and is
	// only kept to say so in the logfile.
	IgnoredAPIURL string
}

// loadConfig reads the config.ini next to the EXE. If it does not exist
// yet (first run), it is created with default values and an explanatory
// comment.
func loadConfig(path string) *config {
	cfg := &config{KeepVersions: defaultKeepVersions, LogLevel: defaultLogLevel, SelfUpdate: true}

	raw, err := os.ReadFile(path)
	if err != nil {
		content := fmt.Sprintf(configTemplate, defaultKeepVersions, defaultLogLevel, defaultKeepVersions, defaultLogLevel)
		if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
			fatal("config.ini could not be created:\n" + writeErr.Error())
		}
		return cfg
	}

	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "apiurl":
			cfg.IgnoredAPIURL = value // not used, see config.IgnoredAPIURL
		case "keepversions":
			if n, err := strconv.Atoi(value); err == nil && n >= 0 {
				cfg.KeepVersions = n
			}
		case "loglevel":
			if value != "" {
				cfg.LogLevel = value
			}
		case "selfupdate":
			switch strings.ToLower(value) {
			case "yes", "true", "on", "1":
				cfg.SelfUpdate = true
			case "no", "false", "off", "0":
				cfg.SelfUpdate = false
			}
		}
	}
	return cfg
}

// setConfigValue writes one setting into the config.ini at path and leaves
// everything else - comments, the other settings, the line endings - as it
// is. A config.ini that does not have the setting yet (it was written by an
// older launcher) gets it as a new line at the end.
func setConfigValue(path, key, value string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	eol := "\n"
	if strings.Contains(string(raw), "\r\n") {
		eol = "\r\n"
	}
	lines := strings.Split(string(raw), "\n")
	found := false
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, ";") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "[") {
			continue
		}
		k, _, ok := strings.Cut(t, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), key) {
			continue
		}
		lines[i] = key + " = " + value
		if strings.HasSuffix(line, "\r") {
			lines[i] += "\r"
		}
		found = true
		break
	}
	out := strings.Join(lines, "\n")
	if !found {
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		out += key + " = " + value + eol
	}
	return os.WriteFile(path, []byte(out), 0o644)
}
