<h1 align="center">CodePortable for Visual Studio Code</h1>

<p align="center">
  <img src="icon/codeportable.ico" alt="CodePortable" width="120">
</p>

<p align="center">
  <strong>A portable launcher for Visual Studio Code.</strong><br>
  One small EXE downloads VS Code, starts it and keeps it up to date — no
  installer, no admin rights, nothing left behind on the PC.
</p>

<p align="center">
  <a href="https://github.com/jboxberger/code-portable/releases/latest/download/CodePortable.exe"><img src="https://img.shields.io/badge/download-CodePortable.exe-2ea44f?logo=windows" alt="Download CodePortable.exe"></a>
  <a href="https://github.com/jboxberger/code-portable/releases/latest"><img src="https://img.shields.io/github/v/release/jboxberger/code-portable?label=release" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/jboxberger/code-portable" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/platform-Windows%20x64-blue" alt="Platform: Windows x64">
</p>

<p align="center">
  <sub>An independent open-source project. Not affiliated with or endorsed by
  Microsoft. Visual Studio Code is a trademark of Microsoft Corporation.</sub>
</p>

---

## Get started

1. **Download** [CodePortable.exe](https://github.com/jboxberger/code-portable/releases/latest/download/CodePortable.exe).
2. **Put it into an empty folder** of your choice — on your disk, a USB stick
   or a network share.
3. **Start it.** The first start downloads the latest
   [Visual Studio Code](https://code.visualstudio.com/) into that folder and
   opens it. A window shows the progress.

From then on you start VS Code with `CodePortable.exe`. That's it.

You need 64-bit Windows and, for the first start, an internet connection.

Visual Studio Code is not part of CodePortable. It is downloaded from
Microsoft and licensed by Microsoft: by using it you accept the
[license terms of Visual Studio Code](https://code.visualstudio.com/license).

## What you get

- **Everything in one folder.** VS Code, your settings, your extensions and
  your history. Nothing goes to `%APPDATA%`, the registry or `Program Files`.
- **Take it with you.** Move or copy the folder to another PC or a USB stick
  and carry on where you left off.
- **Always up to date.** Every start checks for a new VS Code version and
  offers the update with one click.
- **Updates you can undo.** The previous version is kept, together with its
  settings. Going back takes seconds.
- **Nothing to install.** One EXE of about 7 MB. No runtime, no DLLs, no
  console window.

## Using it

### Open a file or folder

Start `CodePortable.exe` with the file or folder as an argument, or drop it
onto the EXE. Everything you pass is handed on to VS Code:

```
CodePortable.exe C:\projects\my-app
CodePortable.exe notes.md
```

### Updates

When a newer VS Code is available, the launcher asks before it starts:

- **Yes** downloads and installs it, then starts VS Code. You can cancel the
  download at any time; your installation stays as it was.
- **No** starts the version you have. You are asked again at the next start.

Close the VS Code windows of this folder before you update: a running VS Code
cannot be replaced.

Without an internet connection VS Code simply starts. The check gives up after
5 seconds at most.

### Updates of the launcher

The launcher updates itself too. At every start it looks for a new release of
CodePortable on GitHub and asks before it installs one. The new version
replaces `CodePortable.exe` and goes on from there.

The dialog has a checkbox, **Check for updates of CodePortable automatically**.
Take the tick away to switch the check off; it is the setting `selfupdate` in
`config.ini`, where it can be switched on again.

### Go back to an older version

An update does not overwrite anything. The version you had is moved to
`old\<version>\`, **together with its settings and extensions**.

To go back:

1. Close VS Code.
2. Rename or delete the folder `current\`.
3. Rename the folder you want from `old\` to `current\`.

`old\` keeps the newest 5 versions; older ones are removed after an update. The
number can be changed, see [Settings](#settings).

### Move it or remove it

- **Move:** close VS Code and move the whole folder. Nothing else is needed.
- **Remove:** delete the folder.

## Settings

The first start creates `config.ini` next to the EXE. It explains every
setting; there are three:

| Setting        | What it does                                                    | Default |
|----------------|-----------------------------------------------------------------|---------|
| `keepversions` | How many previous versions `old\` keeps. `0` keeps none.        | `5`     |
| `loglevel`     | What is written to the logfile: `error`, `warn` or `info`.      | `warn`  |
| `selfupdate`   | Whether the launcher looks for a new version of itself: `yes` or `no`. | `yes` |

The logfile is `CodePortable.log` next to the EXE. It only appears when there
is something to report, so normally there is none. If an update or the start
does not work, set `loglevel = info` and start again: the file then lists every
step.

VS Code's own settings are not here. Change them in VS Code as usual; they are
stored in `current\data\`.

## What is in the folder

```
CodePortable.exe      <- start this
config.ini            <- the settings above
current\              <- the VS Code you are using
current\data\         <- your settings, extensions and history
old\1.120.0\          <- an earlier version, with its settings
old\1.121.0\
```

During a download there is also `install.tmp\`. It is removed afterwards.

## Is it safe?

- **The download comes from Microsoft.** The launcher only ever asks
  Microsoft's update server (`update.code.visualstudio.com`, over HTTPS) for
  the latest stable version. This cannot be changed in `config.ini`.
- **The download is checked.** It has to match the SHA-256 checksum the update
  server names, otherwise it is not installed.
- **Your data is never deleted.** A new version is prepared completely beside
  the one you use and swapped in at the end. If something goes wrong — a
  crash, a cancelled download, a power cut — the old version is still there,
  at worst in the newest folder of `old\`.
- **An update of the launcher is checked twice.** It has to match the SHA-256
  checksum of its release, and it has to carry the same signature as the
  launcher that is running. Otherwise it is not installed.
- **You can check the launcher itself.** Each release comes with
  `CodePortable.exe.sha256`; compare it with
  `(Get-FileHash .\CodePortable.exe).Hash`. Releases newer than 0.9.2 are also
  signed: right-click the EXE, *Properties*, *Digital Signatures*.

## Questions

**Nothing happens when I start it.**
Another VS Code on this PC is probably updating itself. While it does, no VS
Code can start, the portable one included. CodePortable notices this and shows
a dialog with **Try Again / Continue / Cancel**. Close the other VS Code so its
update can finish, then choose *Try Again*.

**Where are my settings and extensions?**
In `current\data\`, inside the folder of the EXE. They move with the folder
and are kept with every version in `old\`.

**Can I use an older VS Code, or the Insiders build?**
The launcher always installs the latest stable version. You can stay on your
version by answering *No* to the update, and return to a version you had
before as described under
[Go back to an older version](#go-back-to-an-older-version).

**Does it work without an internet connection?**
Yes, once VS Code is there. Only the first start and updates need a connection.

**Does it send data anywhere?**
The launcher contacts Microsoft's update server to look for a new VS Code and
to download it, and GitHub to look for a new version of itself; the second can
be switched off with `selfupdate = no`. Nothing else. What VS Code itself sends
is set in VS Code.

**Is this a Microsoft product?**
No. CodePortable is an independent open-source launcher. "Visual Studio Code"
and "VS Code" are products of Microsoft; this project downloads and starts the
official builds.

## For developers

CodePortable is a small launcher written in Go. All windows — progress, update
prompt, error dialogs — are drawn with the Windows API; at runtime it uses only
Windows system libraries (`user32`, `kernel32`, `gdi32`, `comctl32`,
`version`).

### Build from source

Requirements: [Go](https://go.dev/dl/) 1.26+ and Windows (the launcher targets
`GOOS=windows`). Then:

```
build.bat
```

The result is `out\CodePortable.exe`; everything that is built goes to the
folder `out\`, which Git ignores. `build.bat` starts `build.ps1`, which embeds
the icon (`icon/codeportable.ico`) and the application manifest (Common
Controls v6, DPI-aware) as a Windows resource, then builds a static GUI EXE
with `CGO_ENABLED=0` and `-H=windowsgui`, with the version of the file
`VERSION` inside.

Run the tests with:

```powershell
go test ./...
```

### How an update works

Download and extraction happen in the staging folder `install.tmp\`, where the
user data is copied to at the same time. Then `current\` is renamed to
`old\<version>\` and the staged build to `current\`: two renames. Renaming
`current\` doubles as a lock test and fails while VS Code is running. A crash
leaves either a leftover `install.tmp\` (removed at the next start) or a
`current\` without `Code.exe` (a fresh install at the next start).

The installed version is read from the version resource of `current\Code.exe`
and compared with the answer of the update server.

## License

[MIT](LICENSE) © Juri Boxberger

The EXE contains the Go runtime and standard library; their licence is in
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt), which comes with every
release.

Visual Studio Code is not part of this project. It is downloaded from
Microsoft's official distribution servers and licensed by Microsoft under its
own [license terms](https://code.visualstudio.com/license). Visual Studio Code
and VS Code are trademarks of Microsoft Corporation.
