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
; =====================================================================

[update]
keepversions = %d
loglevel = %s
`

type config struct {
	KeepVersions int
	LogLevel     string
	// IgnoredAPIURL is the value of a line "apiurl" in config.ini. Launchers
	// up to 0.9.2 wrote one and used it; it has no effect any more and is
	// only kept to say so in the logfile.
	IgnoredAPIURL string
}

// loadConfig reads the config.ini next to the EXE. If it does not exist
// yet (first run), it is created with default values and an explanatory
// comment.
func loadConfig(path string) *config {
	cfg := &config{KeepVersions: defaultKeepVersions, LogLevel: defaultLogLevel}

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
		}
	}
	return cfg
}
