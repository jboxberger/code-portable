# Changelog

What changed for users, newest version first. New entries go under
`## Unreleased`; a release turns that block into the section of the version,
and that section is the text of the release.

## 1.0.0 - 2026-12-27

- The properties of `CodePortable.exe` show its version, name and copyright.
- After an update of the launcher, `CodePortable.exe.old` is removed at once.

## 0.9.7 - 2026-12-27

- The first version that arrives by itself: a launcher of version 0.9.6 offers
  it at its next start and installs it with one click.

## 0.9.6 - 2026-12-27

- New: the launcher updates itself. At every start it looks for a new release
  and asks before it installs one.
- The update dialog has a checkbox to switch the check off; it is the new
  setting `selfupdate` in `config.ini`.
- An update of the launcher is only installed if its SHA-256 checksum matches
  and it carries the same signature as the running launcher.

## 0.9.5 - 2026-12-27

- No changes to the launcher.

## 0.9.4 - 2026-12-27

- `CodePortable.exe` is signed.
- New icon.
- The download source is fixed: always the latest stable Visual Studio Code
  from Microsoft's update server. The setting `apiurl` is gone; a line left in
  `config.ini` has no effect.
- A download without a SHA-256 checksum is refused.
- The logfile names the launcher's version.

## 0.9.2 - 2026-07-19

- Updates are faster: the user data is copied while the new version downloads.
- All dialogs and buttons are in English, on every Windows language.

## 0.9.1 - 2026-07-09

- New: a logfile next to the EXE. Set `loglevel` in `config.ini`.
- The update check gives up after 5 seconds. Starting offline is no longer
  held up.
- All texts are in English.

## 0.9.0 - 2026-07-09

- First release.
