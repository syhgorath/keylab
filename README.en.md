<p align="center"><img src="img/logo.jpg" alt="sshpocket" width="140"></p>

# KeyLab

> **KeyLab**, formerly **sshpocket**. Command and file names (sshpocket.conf, the `sshpocket` binary, the signing namespace) have not changed yet.

[![ci](https://github.com/syhgorath/sshpocket/actions/workflows/ci.yml/badge.svg)](https://github.com/syhgorath/sshpocket/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/syhgorath/sshpocket)](https://github.com/syhgorath/sshpocket/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/syhgorath/sshpocket/total)](https://github.com/syhgorath/sshpocket/releases)
[![Stars](https://img.shields.io/github/stars/syhgorath/sshpocket?style=flat)](https://github.com/syhgorath/sshpocket/stargazers)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

🇹🇷 [Türkçe](README.md) · 🇬🇧 English

A **single-file** SSH server manager for macOS that you can carry on a USB drive (or run from any folder): a local web UI plus a command line.
Every server is a folder under `servers/<name>/`; the passphrase stays in the macOS Keychain.
Signed **packages** (currently **linux-hardening**: server hardening; **utility**: time zone/language/NTP setup and installing applications such as Docker, nginx, MariaDB and Redis) can manage the server.

> **Since version 4, sshpocket (now KeyLab) is rewritten in Go.** The original bash engine has been removed from the repository; its last state lives in git history and the `kabuk-referansi` tag.
> The Go version was verified against it with side-by-side differential tests; the engine's recorded outputs are kept as golden files under `testdata/`.

> **Status: raw / early stage.** 🛠️
> This grew out of a personal HomeLab tool. It was reworked together with
> [Claude](https://claude.com/claude-code) and is much better than where it started, but there is
> still plenty to improve: rough edges, missing tests and unwritten features are expected.
> Any problems are down to the project being unfinished, so please be kind 😄 — issues and PRs are
> very welcome. Tested as a client on macOS only (what was tried on the server side: [docs/en/tested-environments.md](docs/en/tested-environments.md)). Read the code before using it on your own servers;
> you use it at your own risk (see [LICENSE](LICENSE)).

> **It does not auto-start.** macOS, Linux and modern Windows do not run scripts when a USB drive is plugged in (a security measure).
> Start it by hand: double-click `start.command` in Finder, or run `./sshpocket`.

## Requirements

| What | Note |
|---|---|
| macOS 27 or later, Apple Silicon (arm64) | Only current macOS and Apple Silicon are supported |
| `ssh`, `ssh-keygen`, `ssh-add`, `ssh-copy-id`, `security`, `osascript`, `diskutil` | All ship with macOS; `./sshpocket doctor` tells you what is missing (it installs nothing) |
| **Python ≥ 3.12** | Only for **packages** (Ansible); `brew install python@3.13`. sshpocket creates the virtual environment it needs. If no suitable Python is found, KeyLab shows a window before starting a package action telling you what to install; it neither installs nor bundles Python or Ansible |

Signature verification, downloading, archive handling and port probing are built into the binary; `curl`, `tar`, `shasum`, `nc` and `bash` are not needed.

## Quick start

```bash
./sshpocket                         # starts the local web UI (127.0.0.1, tokenised address)
./sshpocket doctor                  # prerequisite check (read-only)
./sshpocket components list         # packages: lock ↔ installed state
./sshpocket components run utility durum ubuntutest   # run a package action from the command line
./sshpocket version
```

The UI covers adding a server (name, address, user, port), key steps (generate, send to the server, add to the agent),
rename, delete, variable editing and package actions (preview → confirm → apply).
The UI binds to `127.0.0.1` only and requires a session cookie.

## Layout (USB / folder)

```
sshpocket          the binary (the darwin-arm64 file from the Release, named like this)
start.command      double-click launcher
release_signers    update trust anchor (signer public key)
index_signers      package-index trust anchor
components.lock    package lock;  components/ installed packages
servers/<name>/    server.env + id_ed25519_<name>   (user data, never committed)
```

## Features

- **One folder per server**, passphrase in the Keychain (never written to disk), adding the key to the agent with the Keychain passphrase (asks to re-save it if it is wrong).
- **Sending the key to the server** (`ssh-copy-id`): does nothing if the key is already authorised; the password is typed only into ssh's own prompt; `PasswordAuthentication no` is deliberately not automatic.
- **Packages:** signed and locked (`components.lock`). Every action passes preview, prerequisite and confirmation gates; the sudo password comes from Ansible's own prompt; logs are `0600` and archived with secrets masked. Details: [docs/en/packages.md](docs/en/packages.md) · hardening (Turkish): [docs/hardening-kullanim.md](docs/hardening-kullanim.md).
- **Updates:** **Settings > Update > "Check for updates"** (KeyLab never goes online by itself; you start it) shows the new version and its GitHub release notes; "Update and restart" downloads the package, **verifies its signature**, replaces `KeyLab.app` as a whole (the old one is backed up under `.keylab-update-backup/`) and relaunches. The app's folder must be writable and it must run as an `.app`; if not, the card says why. Updating from USB (exFAT/FAT) is supported from 4.0.13 on; older versions need one manual switch. Also `./sshpocket update` (see below) for the bare binary and `components update | upgrade` for packages.
- **Report:** `components report` shows "what changed and which of my servers is affected" after a package version change.
- **Eject:** `./sshpocket eject` (removes the USB's keys from the agent, then ejects).
- **Tested:** [docs/en/tested-environments.md](docs/en/tested-environments.md) lists what was tried **and what was not**.

- **Importing from `~/.ssh/config`:** `./sshpocket servers import-ssh-config [file]` (private keys are not copied; the `IdentityFile` path is written as `KEY`).
- **Port knocking (client side):** from the UI's server steps or `./sshpocket servers knock <name>`; the sequence stays in the Keychain and "Open in Terminal" sends it automatically before connecting. The server side (knockd) is not part of this tool; classic knocking is not encrypted.
- **Keychain passphrase:** `./sshpocket servers keychain <name>` (save/update/delete, then verifies by unlocking the key).
- **Settings:** `sshpocket.conf` (`STATUS=on|off`, `STATUS_TIMEOUT=1-5`; the `SSHPOCKET_STATUS` environment variable wins). `./sshpocket settings` shows the values, `settings set STATUS_TIMEOUT 3` writes one.
- **Embedded terminal:** the server page's "Embedded terminal" opens an `ssh -tt` session in the browser; up to 4 sessions, minimizing the window keeps them open in a bar at the bottom (macOS and Linux; not on Windows yet). No local shell is opened, only a registered server is reached; opening/closing is logged to `terminal-audit.log` in the state folder.
- **Server comparison and reports:** the "Compare" page puts servers side by side and flags rows that differ (Markdown/CSV/JSON export; CSV cells are protected against formula injection). "Reports" builds a printable report from four templates (fleet, server audit, Lynis findings, drift) as visual, Markdown or JSON. Values of variables with password/token/secret in their name are masked.
- **`~/.ssh/config` import (UI):** from the "Add server" page; the browser sends only the alias, and address/user/port are re-read from the file and validated on the server.
- **Inventory backup:** Settings > Inventory backup. The backup contains no secrets (no private key path, knock or password/token-named variables) but does contain server addresses. Import shows a preview first; existing servers change only if you select them, and every write goes through the app's own validation.
- **Job monitor:** a running action can be sent to the background; the job button in the top bar shows time/result and re-attaches to the running job even after a page reload. No other action can be started while one runs.
- **Privacy lock:** the `L` key or an idle timeout in Settings hides the screen. It is NOT a password lock, only a screen to keep a neighbour from reading it; off by default.
- **Accent color:** 8 accent colors in Settings (WCAG AA contrast verified in light and dark).
- **Application catalog:** in the `utility` package (and packages that declare `items`) the server page shows application cards (Docker, nginx, MariaDB, Redis; installed/installable filter); installing is done from "General actions"; a **Time and NTP** card on top reads/sets NTP. For packages that declare `items`, per-item Preview/Install/Upgrade/Remove work and the prerequisite gate is scoped per item and mode (docs/package-standard.md); utility's card buttons are still disabled.
- **Encrypted vault:** opened with a master password (PBKDF2-HMAC-SHA256 + AES-256-GCM); holds key passphrases and the port-knocking sequence and loads them into the private ssh-agent. Login screen on start, locks when idle (default 15 min, `KEYLAB_VAULT_IDLE_MIN`) or by hand; wrong passwords are throttled. **Trust this Mac** (Settings): with the marker file `~/.keylab/keychain-ok`, even a portable run uses the Keychain and your own ssh-agent.
- **Guest mode (portable runs, automatic):** KeyLab starts its own ssh-agent and does not touch this computer's Keychain or your ssh-agent; the embedded window's WebKit data under `~/Library/WebKit/…` and `~/Library/Caches/…` is deleted when the window closes and on every start. KeyLab deletes only **its own** folder (`KeyLab.app`: the bundle ID `io.github.syhgorath.keylab`, shared by the USB and the installed copy; a bare binary: its file name, only if it starts with `keylab`, so a renamed binary's data is not deleted).
- **Resources page:** KeyLab's own CPU/RAM/disk use and running processes (like Activity Monitor, KeyLab only).
- **Language:** the UI is available in Turkish and English (TR/EN button in the top bar).

### Not in the Go version (the shell reference had them)

The terminal menu (including fzf) was **deliberately not ported**; server **migration** (`--migrate`, the old `sistem/Modules` layout) was not ported.
The status indicator shows 🔒 "knock needed" when the port is closed and knocking is enabled; "copy ssh command" gives a single command that sends the knock first when knocking is enabled. Maintainer tool: `./sshpocket components lock <package> <version> [--repo owner/repo] [--write]` (builds the `components.lock` entry after verifying the signature; without `--write` it only shows it).

## Updating

Never automatic; you start it: `./sshpocket update --check` (look only) and `./sshpocket update` (download → **verify the signature** → confirm the version → install if you agree).
Updates install only a binary downloaded over HTTPS from this repo's GitHub Releases and **signed with the maintainer's key**; nothing is installed if the signature does not verify, if the version the binary reports differs from the tag, or if it would be a downgrade; with no signing key configured, updating is **disabled**.
The swap is atomic, the old binary is backed up under `.update-backup/`; `servers/`, `components/` and your keys are never touched. Details: [go/YAYIN.md](go/YAYIN.md).

### Verifying the first download
`update` verifies signatures itself, but it cannot verify the **first copy** (the file you downloaded from the Releases page): your trust in it rests on GitHub and HTTPS.
You can verify it yourself before running it (OpenSSH ≥ 8.0, ready on macOS). The key's fingerprint is `SHA256:0gjAyj8b7VlmtHIFbwmgAmKjK06sw/a5wdEoE8UECwU`;
confirming it with the maintainer **through another channel** is better than trusting the file in the repo blindly.

```bash
# after downloading keylab-X.Y.Z-darwin-arm64 and its .sig from the Release:
cat > /tmp/sshpocket_signers <<'EOF'
sshpocket-release namespaces="sshpocket-release" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKVJS3mGlCaOT/l8XfR0TxuKxqLUs6PpVDa9TYqm0fLn
EOF
ssh-keygen -Y verify -f /tmp/sshpocket_signers -I sshpocket-release -n sshpocket-release \
  -s keylab-X.Y.Z-darwin-arm64.sig < keylab-X.Y.Z-darwin-arm64      # must print "Good ... signature"
```

## Security model

- **The passphrase is never written to disk.** It lives in the Keychain (`USBMonitor_<PREFIX>_Passphrase`)
  and is passed straight to `ssh-add` via `SSH_ASKPASS`.
- `server.env` holds only IP, user, port (and optionally a key path and knock settings). It must **not** hold secrets; the knock sequence is in the Keychain too.
- **Do not store** TOTP/2FA secrets in this folder; keep them in your phone's authenticator app.
- `servers/`, `id_ed25519*` and logs are kept out of git by `.gitignore`.
- Updates and packages are signed; updating is started by hand (see above). The self-updating binary is bound to the same signing key. Package actions pass preview and confirmation gates before writing to a server.
- IP/user/port values are validated before any command runs (a user name cannot start with `-`).
- The server's host key is asked about on first connection (no automatic acceptance).
- If you carry your private key on a USB drive, encrypt the drive (an encrypted APFS volume).
- To report a vulnerability: [SECURITY.md](SECURITY.md).

## Structure

```
go/                          Go source (the main product): main + internal/{manifest,trust,runner,servers,cli,report,findings,selfupdate,eject,doctor,settings}
go/web/                      embedded web UI
go/YAYIN.md                  release format and release steps (Turkish)
go/scripts/build-release.sh  builds the arm64 binary and SIGNS it (maintainer tool)
components.lock              package lock file;  components/ installed packages (not committed)
servers/<name>/              server.env, id_ed25519_<name>   (user data)
docs/                        detailed docs (packages, updating, tested environments, standard)
```

## Development

```bash
cd go
go vet ./... && go test ./... -short       # drop -short for the long differential tests
go build -o keylab .
bash go/scripts/keylabtest.sh           # updates the local test folder (~/Developer/keylabtest) and starts KeyLab from there
```

The old shell/Python engine is retired: CI no longer runs live comparisons against it. The differential tests compare Go's result against frozen recordings in `testdata/*.json` (outputs of the old engine recorded once, messages rewritten to say KeyLab); no shell engine is needed. These recordings are regression protection, no longer a reference behaviour: if behaviour changes on purpose, update the affected recording by hand.
Recording mode (`KEYLAB_KAYIT_KABUK=1`) is kept for historical use only: restore the old engine with `git archive kabuk-referansi referans | tar -x` (see `go/internal/shellgold`).

See [CONTRIBUTING.md](CONTRIBUTING.md) to contribute and [ROADMAP.md](ROADMAP.md) for what is planned.

## Support

sshpocket will stay free and MIT-licensed. If you find it useful you can support it through [GitHub Sponsors](https://github.com/sponsors/syhgorath); stars, bug reports and contributions are just as valuable.

## License

MIT, see [LICENSE](LICENSE).
