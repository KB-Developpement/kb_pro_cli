# kb — KB-Developpement Frappe App Manager

An interactive CLI for installing, managing, upgrading, and licensing KB-Developpement Frappe apps. Setup commands (**`kb init`**, **`kb config`**) work from any machine and store settings in `~/.config/kb`; bench commands (**`kb`**, **`kb install`**, **`kb add`**, **`kb site-install`**, **`kb manage`**, **`kb upgrade`**, **`kb status`**, **`kb adopt`**) require a Frappe bench container (`ffm shell`).

## Requirements

- A running Frappe bench managed by [ffm](https://github.com/nasroykh/foxmayn_frappe_manager)
- Access to the bench container via `ffm shell`
- A reachable **KB Pro license server** that implements `POST /activate`, `POST /heartbeat`, and **`GET /download/{app}`** (the server uses a stored **GitHub PAT** to pull archives from GitHub — clients do not clone private repos for app installs)
- Go **1.26+** only if you build `kb` from source

## Installation

Run this from inside the bench container (`ffm shell <bench-name>`):

```sh
curl -fsSL https://raw.githubusercontent.com/KB-Developpement/kb_pro_cli/main/install.sh | sh
```

Detects OS and architecture, downloads the latest release binary, verifies the SHA256 checksum, and installs to `/usr/local/bin` (or `~/.local/bin` if the former is not writable).

### Build from source

```bash
git clone https://github.com/KB-Developpement/kb_pro_cli
cd kb_pro_cli
make build   # → bin/kb (linux/amd64)
```

## Usage

### First-time setup

Persistent settings live in **`~/.config/kb/config.json`** (mode `0600`). The first time you run **`kb`** with no arguments, or the first time you run **`kb install`**, **`kb add`**, **`kb site-install`**, **`kb manage`**, or **`kb upgrade`** in an interactive terminal, an **init wizard** asks for:

- **License server URL** — base URL for activation, heartbeat, and **app tarball downloads** (`GET /download/...`). Defaults to the production server.
- **GitHub Personal Access Token** — optional; stored for compatibility. **`kb install`**, **`kb add`**, and **`kb upgrade`** fetch app archives **through the license server** with your JWT, not with a client-side PAT.

You can run the same wizard anytime with **`kb init`**, or edit values with **`kb config`** (also under **Settings** in the main menu). **`kb init`** and **`kb config`** do **not** require a bench container — only the interactive **`kb`** menu and the **`install` / `add` / `site-install` / `manage` / `upgrade`** commands need `ffm shell` and a detected site.

If you cancel the wizard before saving, the bare **`kb`** menu does not open until setup is complete.

Setup is also considered complete when **`KB_LICENSE_SERVER`** is set, so containers and CI can run **`kb install --no-input`** with no `config.json` on disk.

**`kb activate`**, **`kb license`**, and **`kb update --check`** do **not** require `config.json`. Activation uses the stored license server URL (or the built-in default) unless you set **`KB_LICENSE_SERVER`**.

**`KB_BENCH_ROOT`** — optional. `kb install` / `kb add` / `kb upgrade` run `bench` with working directory **`/workspace/frappe-bench`** by default (the path inside the standard dev container). If your bench root differs, set **`KB_BENCH_ROOT`** to that absolute path.

### Main menu (inside the bench)

Open a shell in your bench container and run **`kb`**:

```bash
ffm shell <bench-name>
kb
```

The main menu lists every top-level action. After each action you return here — press **`Esc`** or **`Ctrl+C`** to exit to the shell. Nested menus (**Manage**, **License**) use the same keys to go back.

Above the list a header shows, from local files only (no network request): the `kb` version, the cached license state, the bench root and the site. It adds a warning line for an unfinished transaction in `.kb/journal.json`, for a `.kb/lock` that names another running process, and for a newer `kb` release known from the cached background check (choose **Update kb**).

On a **fresh bench** where `apps/frappe` is still the stock `frappe/frappe` repo, the menu shows a reduced set of options until the KB Frappe fork is in place — **License** and **Settings** are always available so you can activate your license before running Init KB Frappe:

```
KB — What would you like to do?
  > Init KB Frappe        — replace stock Frappe with KB fork
    Status                — provenance, journal, lock holder (read-only)
    License               — status, activate, deactivate locally
    Update kb             — check GitHub, replace this binary
    Settings              — license server URL, GitHub token
```

Once the fork is installed the full menu appears:

```
KB — What would you like to do?
  > Install apps          — download and install on this site
    Add apps to bench     — download only, skip site install
    Site-install apps     — install already-downloaded apps on site
    Manage apps           — uninstall / remove from bench
    Upgrade apps          — pull latest changes and migrate
    Check for updates     — compare installed apps with the newest releases
    Upgrade to a release  — install one exact published tag of an app
    Status                — provenance, journal, lock holder (read-only)
    Adopt                 — match installed apps to releases, write receipts
    License               — status, activate, deactivate locally
    Update kb             — check GitHub, replace this binary
    Settings              — license server URL, GitHub token
```

- **Check for updates** (full menu only) runs `kb updates` behind a spinner and shows the table. When at least one app has an *update available* it opens a multi-select with those apps ticked, asks to confirm and then runs the same upgrade as **Upgrade apps** for the ones you keep. Nothing changes without the confirmation. A license server that predates the version check is reported as an error ("license server does not support version check") and the menu keeps working.
- **Upgrade to a release** (full menu only) lists the KB apps present in the bench, asks for an exact release tag, confirms, then runs `kb upgrade --to <app>=<tag>` for that app: the server must confirm the tag is a published release. With no KB app in the bench it shows a note instead of a list.
- **Status** runs `kb status` and waits for Enter.
- **Adopt** (full menu only) runs `kb adopt --check` and shows its output. When at least one app would be adopted and the check was not refused, it asks to confirm and then runs `kb adopt` (which takes the bench lock). Nothing is written without the confirmation.
- **Update kb** runs the same GitHub check as `kb update --check` and shows the result. If a newer release exists it needs an active license, asks to confirm, then replaces the binary the way `kb update` does. After a successful update the menu closes: restart `kb` to run the new version.

### Init KB Frappe

Available as the **Init KB Frappe** menu entry — shown **only** when `apps/frappe` is the stock `frappe/frappe` repo (detected via the git remote) — and as the `kb init-kb-frappe` subcommand, which needs no TTY and so works in scripts, CI, and `ffm shell --exec`. If your license does not include `kb_frappe`, an error is shown and the menu exits — contact KB to update your license.

```bash
kb init-kb-frappe                      # Refuses to run unless apps/frappe is stock frappe/frappe
kb init-kb-frappe --force              # Replace apps/frappe anyway (unrecognised or missing git remote)
kb init-kb-frappe --force --no-input   # Scripted / CI usage
```

An `apps/frappe` that holds a `.git` is converted only if it is a **clean stock `frappe/frappe` checkout**, checked offline: `.git` is a directory; every remote is GitHub `frappe/frappe` as `https://github.com/frappe/frappe`, `git@github.com:frappe/frappe` or `ssh://git@github.com/frappe/frappe` (host case-insensitive, `.git` suffix and trailing slash optional, path exact); no tracked change or untracked file, except unstaged edits of the three files ffm patches on a fresh bench (`frappe/www/app.html`, `realtime/middlewares/authenticate.js`, `realtime/utils.js`); no stash; one worktree; no merge/rebase/cherry-pick in progress; exactly one local branch with an upstream and no local commit. Anything else (including a Git clone of the KB fork) is refused, **with or without `--force`**, before anything is touched; the converted stock tree is not kept (every commit is upstream). Without a `.git` of its own `apps/frappe` needs `--force` (kb cannot tell what it is). The download always asks for release line 1 (`major=1`). Then:

1. Downloads the private `kb_frappe` tarball from the license server (`GET /download/kb_frappe?major=1`) and checks the source-identity headers (`X-KB-Repository`, `X-KB-Ref`, `X-KB-Commit`); a server that does not send them is refused before anything changes
2. Replaces `apps/frappe` in-place — the directory remains named `frappe`
3. Runs `bench setup requirements --python/--node frappe`, `pip install -e apps/frappe`, `bench build --app frappe`, and `bench migrate`
4. Writes the receipt `.kb/apps/frappe.json` and updates `sites/apps.json` with the new version
5. Restarts the dev server, or starts it again if replacing `apps/frappe` took it down (see [Install apps](#install-apps))

After this completes the full menu is available on the next iteration. `kb_frappe` is a private fork of `frappe/frappe`; its Python package name and on-disk directory remain `frappe` — nothing in any installed app needs to change.

> **Note:** The operation has a 90-minute ceiling (the download itself 10 minutes) — `bench build` and `bench migrate` on a fresh Frappe install can take 15+ minutes.

### Install apps

Combines **Add apps to bench** and **Site-install apps** in one step. For each selected app, downloads the tarball, performs the full bench-side setup, then runs `bench install-app` on the active site. Apps already installed on the site are excluded from the picker; an app **already present in the bench** but not yet on the site stays in the list (marked *already downloaded — will install on site*) and skips straight to `bench install-app`, so **`kb install --apps <app>`** completes it instead of refusing it. Naming an app that is unknown, missing from your license, or already installed on the site still fails, now with a message saying which of the three it is.

**Safety rules (every bench mutation).** `kb install|add|site-install|upgrade|manage|init-kb-frappe|adopt` first check that you run as the bench root's owner (not as root or another user), take a non-blocking bench lock (`.kb/lock`; a second `kb` fails at once and names the holder's PID) and resolve any interrupted earlier transaction (see [Bench state](#bench-state-lock-journal-receipts)). **Git checkouts are never replaced or deleted:** if any selected app directory holds a `.git` (a clone, or a linked-worktree `.git` file), `install`, `add`, `upgrade` and `manage` removal refuse the whole selection before touching anything. `kb site-install` is not Git-guarded.

**Stock Frappe guard.** Refuses to run when `apps/frappe` is still the stock `frappe/frappe` repo — KB apps need the KB Frappe fork — and tells you to run **`kb init-kb-frappe`** first. The check happens before any download or bench change, and only a positive stock match blocks: an unreadable or unrecognised git remote does not. Pass **`--skip-frappe-check`** to run anyway.

You need **`kb activate`** first so a JWT is available. If downloads fail with HTTP 402/403 or upstream errors, ensure the license server has a **GitHub PAT** configured (`github_pat` / `kbls config`) and that the app is in your JWT **`allowed_apps`** list.

**Dev server.** Whether the dev server (`bench start` / honcho) is running is sampled **before** the first download, because writing into `apps/` crashes the werkzeug reloader inside `bench serve` and honcho then exits as soon as that child dies. If the server is still up at the end it is restarted; if it was up at the start but is gone by the end, **`kb`** starts it again and prints *"Dev server was stopped by the update — started again."*; on a prod bench (gunicorn, no honcho) you get the usual reminder to restart the bench services yourself. The same applies to **`kb add`**, **`kb site-install`**, **`kb upgrade`**, and **`kb init-kb-frappe`**.

### Add apps to bench

Downloads app archives from the license server and performs the **full bench get-app equivalent**:

1. Extracts the tarball into **`apps/<app>/`**
2. Adds the app to **`sites/apps.txt`**
3. **`bench setup requirements --python <app>`** — installs Python dependencies from `requirements.txt` (uses pip/uv; avoids `bench get-app` which opens `git.Repo` and crashes on archives without `.git`)
4. **`bench setup requirements --node <app>`** — installs Node dependencies
5. **`pip install -e apps/<app>`** — registers the app as an editable package in the bench venv (uv preferred, pip fallback)
6. **`bench build --app <app>`** — compiles JS/CSS assets
7. Writes the receipt **`.kb/apps/<app>.json`** and updates **`sites/apps.json`** with the app version (a failure here is no longer a warning: the journal stays pending and the next mutating command replays it)

Downloads run **in parallel** (up to 3 at a time, into the OS temp directory); steps 1–7 then run **sequentially, one app at a time, in command-line order**, each as one journal transaction. Without a ref, **`kb`** asks the license server for the newest release on the app's release line (`?major=1`). When you pick **exactly one** app, **`kb`** asks for an optional **version or tag** (`?v=` on the license server: tag, branch, or commit). From the shell: **`kb add --apps <one_app> --version <ref>`**; **`--version`** with more than one app is refused before any download. Apps already present in the bench are excluded from the picker. Use **`kb site-install`** to install downloaded apps on a site.

Like **`kb install`**, **`kb add`** refuses to run while `apps/frappe` is still stock `frappe/frappe` and points you at **`kb init-kb-frappe`**; **`--skip-frappe-check`** overrides that.

### Site-install apps

Installs already-downloaded apps onto the active Frappe site. Equivalent to running **`bench install-app`** directly. Performs all Frappe site-level setup: DocType sync, fixture imports, module definitions, hook execution (before/after install, after sync), scheduled job registration, portal settings sync, customisation sync, dashboards sync, and patch log creation. Apps not yet present in the bench are excluded — use **`kb add`** first.

```bash
kb site-install                        # Interactive — pick from downloaded apps
kb site-install --apps kb_app          # Non-interactive
kb site-install --no-input --apps kb_app  # CI usage
```

It also refuses to run while `apps/frappe` is still stock `frappe/frappe` — run **`kb init-kb-frappe`** first, or pass **`--skip-frappe-check`**.

### Manage apps

Select one of two actions:

| Action | What it does |
|--------|-------------|
| Uninstall from site | `bench uninstall-app` — removes from site, source stays in bench |
| Remove from bench | `bench remove-app` — uninstalls from site if needed, then moves the source folder to `archived/apps/` (Bench 5.31.0 default) |

To install already-downloaded apps on a site, use **`kb site-install`** (or **Site-install apps** in the main menu).

### Upgrade apps

For each selected app already in the bench, **`kb`** downloads the newest release on the app's release line from the license server (`GET /download/{app}?major=1`, same flow as install) and runs the full upgrade sequence:

1. Replaces the app directory (the previous source becomes `apps/<app>.kb-old`)
2. **`bench setup requirements --python/--node <app>`** — refreshes Python and Node dependencies
3. **`pip install -e apps/<app>`** — re-registers the editable package in the bench venv
4. **`bench build --app <app>`** — recompiles JS/CSS assets
5. **`bench migrate`** — applies any schema changes
6. Writes the receipt `.kb/apps/<app>.json` and the **`sites/apps.json`** entry, then retires the previous source (see below)

Upgrades run **sequentially** (one app at a time). All apps are attempted even if one fails (but not after one leaves the journal pending); a summary is printed at the end.

If any step before `bench migrate` fails, the new directory is removed, the previous source is restored in place, `pip install -e` is re-run on it, and the error says the previous version was restored. If `bench migrate` itself fails nothing is rolled back (the schema may be half-applied): `apps/<app>.kb-old` is kept, its path is printed, the journal stays at step `swapped`, and every mutating `kb` command refuses (naming `.kb/journal.json` and the old and new paths) until you recover by hand and delete the journal.

**Leftovers are never deleted.** An existing `apps/<app>.kb-old` or `apps/<app>.kb-new` is moved to `.kb/recovery/legacy/<app>-<kb-old|kb-new>-<UTC>` before the swap. After a successful upgrade the previous source is deleted only if the app had a valid receipt; otherwise (installed before receipts existed, or a damaged receipt) it is kept at `.kb/recovery/<app>-pre-receipt-<UTC>` and listed by `kb status`. Deleting retained copies is your decision.

```bash
kb upgrade                          # Interactive — pick from apps currently in bench
kb upgrade --apps kb_pro,kb_compta  # Non-interactive upgrade
kb upgrade --no-input --apps kb_pro # Scripted / CI usage
kb upgrade --to kb_pro=v1.2.0       # Deploy exactly the published release v1.2.0 (repeatable)
```

`--to <app>=<tag>` sends `?v=<tag>&release=1`: the server must confirm the tag is a published release (not a draft, prerelease, branch or bare commit) and say so in `X-KB-Release-Tag`, otherwise nothing changes. With `--to` and no `--apps`, only the `--to` apps are upgraded. A downgrade does not undo migrations.

**`kb upgrade`** refuses to run while `apps/frappe` is still stock `frappe/frappe` (run **`kb init-kb-frappe`** first, or pass **`--skip-frappe-check`**) — the same guard as **`kb install`**, **`kb add`**, and **`kb site-install`**.

Per app, download and preparation share **15 minutes**; migration then gets its
own **10-minute** step budget. The original caller cancellation/deadline still
applies to both phases. A migration timeout keeps the journal pending and both
source trees in place; it never automatically rolls back schema changes. Use **`--verbose`** for more bench output.

Replacing an app directory takes a running dev server down with it, so **`kb upgrade`** records whether one was running before the first download and — once at least one app has upgraded — restarts it, or starts it again if the upgrade killed it. See [Install apps](#install-apps) for the full rule.

### Check for updates

```bash
kb updates            # table: installed vs newest release on the app's line
kb updates --json     # the same rows as JSON
```

`kb updates` is read-only: no bench lock, nothing written under the bench, no archive downloaded. It reads the receipt of every KB app in the bench (tag and commit) and asks the license server for the newest published release on each line (`GET /apps`, with your license token; `kb` never calls GitHub for this). It uses the normal license check, so an expired or missing license stops it. One row per app:

| State | Meaning |
|---|---|
| `up to date` | the installed commit is the newest release on the line |
| `update available` | the newest release has a higher semver tag, or the same tag now points at another commit (`tag moved`) |
| `ahead` | the installed tag is a higher version than the newest release on the line |
| `differs` | the tags cannot be ordered (not both valid semver, or equal versions with different tag names), or the receipt's line is not the registry line that `kb upgrade` installs |
| `unknown` | no valid receipt (run `kb adopt`), the app is missing from the server's answer, or the server reports an error for its line (the error key is shown, for example `line_not_found` or `upstream_error`) |
| `not archive-managed` | the app is a Git checkout or its receipt comes from a maintenance source, so kb does not compare it |

The line is the one in the app's receipt (the registry line when the receipt has none). The table shows the tag with the first 12 characters of the commit for both sides, plus the provenance; `--json` carries the full 40-character commits. The command exits `0` whether or not updates exist and non-zero when the check itself fails (network, license, or a server without `GET /apps`). Apply updates with `kb upgrade --apps ...`, or choose **Check for updates** in the menu.

### Bench state: lock, journal, receipts

`kb` keeps its own state under `<bench>/.kb/` (mode `0700`; files `0600`; every JSON file carries a `schema_version`, and a `kb` that meets a newer version refuses to change the bench):

| Path | Meaning |
|------|---------|
| `.kb/lock` | The bench lock (`flock`). Never deleted; released by the kernel when the process exits or is killed. |
| `.kb/journal.json` | The current or last transaction (`planned` → `downloaded` → `staged` → `swapped` → `migrated` (upgrade only) → `finalized`). `finalized` means nothing is pending. |
| `.kb/apps/<dir>.json` | Receipt: repository, release line, resolved ref, full commit, release tag when verified, SHA-256 of the archive, provenance (`installed` or `adopted`). It is provenance, not a signature. |
| `.kb/recovery/` | Copies kb keeps and never deletes (moved leftovers, pre-receipt copies). |

An interrupted run is handled by the next mutating command: before the swap, only the paths the journal recorded are discarded; for `add`, `install` and `init-kb-frappe` an interrupted run is replayed and finalized; for `upgrade` an interruption before `bench migrate` finished is left to you. If a replay fails, every mutating command refuses and names the journal path.

**`kb status`** is read-only (no lock, no network): bench root, per-app provenance (`installed`, `adopted`, `unknown`), receipt tag and commit, the journal step, retained copies with sizes, and the PID named in `.kb/lock`.

**`kb adopt`** gives an archive bench installed before receipts existed its first receipt. For each installed app (and the framework) without a `.git` or a receipt it downloads the candidate release `v<version>` (version from the package or `sites/apps.json`, a hint only), compares the entire installed tree with it (file set, SHA-256, type, executable bit, symlink target; generated files such as `__pycache__/`, `*.egg-info/`, `node_modules/` that the release does not contain are ignored) and writes a receipt only on a unique full match. `--tag <app>=<tag>` (repeatable) names the release when the hint is missing or wrong; `--check` compares without the lock and creates nothing under the bench. It never changes `apps/`, sites or the database. Exit codes: `0` adopted or nothing to do, `2` mismatch (paths listed, never content), `3` ambiguous, `4` refused or stopped (Git checkout, licence/outage, unfinished journal). `kb_distri` is excluded for now.

### License

From the main menu, **License** opens a submenu where you can:

- **View status** — same output as **`kb license`** (tier, expiry, allowed apps; hits the license server to reflect any revocations or bans before displaying).
- **Activate / reactivate** — same flow as **`kb activate`** (saved key, interactive prompt, or paste a new key).
- **Deactivate locally** — after confirmation, deletes **`~/.config/kb/license.json`**, **`license.jwt`**, **`license_key`**, and **`previous-fingerprint`** (the installation id in **`machine-id`** is kept, so re-activating reuses the same seat). The license server is not contacted; an activation may still count on the server until removed there. There is no separate **`kb deactivate`** subcommand — use this menu action or delete those files manually.

Equivalent shell commands:

```bash
kb activate                 # Saved key, or masked prompt on a terminal
kb activate --prompt        # Enter a different key, ignoring the saved key
kb activate --key-file /run/secrets/kb-license-key --no-input
kb license                  # Print current license status (hits server to verify)
```

Positional keys (`kb activate KEY`) are no longer accepted. Update scripts to
use `--key-file <path>` with a regular file readable only by its owner (for
example mode `0600`), or `--key-file -` with redirected stdin:

```sh
kb activate --key-file - --no-input < /run/secrets/kb-license-key
```

A supplied file or stdin source takes precedence over the saved key; invalid
input never falls back to it. `--prompt` and `--key-file` are mutually exclusive.
With no explicit source, the saved key is reused, or a terminal is required for
the masked prompt. Do not put a literal key in shell commands or environment
variables. Activation-limit errors use a key placeholder, not the stored key.

#### License enforcement

On most commands, the CLI loads the cached JWT and verifies the Ed25519 signature **offline** before continuing.

Every request to the license server carries `X-KB-CLI-Version` (`dev` for a dev build). A **blocking** `POST /heartbeat` (5-second timeout) runs before **`kb install`**, **`kb add`**, **`kb upgrade`**, and **`kb update`** when actually replacing the binary (not with **`kb update --check`**). **`kb site-install`** does not perform a heartbeat sync — it only checks the locally cached JWT (the app is already on disk). **`kb license`** also performs this sync check so the printed status reflects revocations and bans.

- **Server reachable** — revocations, contract expiry, and machine bans take effect immediately on those paths.
- **Server unreachable** — the sync check is skipped silently and the cached JWT is used until it **expires** (tokens are issued with a **21-day** lifetime).

Separately, on commands that run the normal startup license hook, if **`last_check`** in `~/.config/kb/license.json` is older than **24 hours**, a **background** heartbeat refreshes the JWT without blocking the command.

#### Upgrading from 0.7.x

**Identity is now per installation, not per host.** Up to 0.7.x the machine fingerprint was derived from `/etc/machine-id` and the CPU model. A container image bakes `/etc/machine-id` into the image and arm64 has no `model name` in `/proc/cpuinfo`, so every container started from the same image produced the *same* fingerprint and all of them counted as one machine — `max_activations` did not limit container deployments at all. The fingerprint now also mixes in a random 128-bit id created once per installation at `~/.config/kb/machine-id`.

What this means in practice:

- **Every installation must run `kb activate` once after upgrading.** Its fingerprint changed, so the cached token no longer matches; the first command after the upgrade deletes the cached token and prints `this machine's identity changed (kb now identifies each installation separately) — run: kb activate`.
- **Administrators may need to release stale activations.** The pre-upgrade fingerprint still holds a seat on the server, so re-activation can fail with `activation limit reached`. Release the old one with `kbls remove-activation --key <key> --fingerprint <old>` (the error message prints the old fingerprint when kb still knows it), or raise that key's `--max-activations`.
- **Reinstalling kb, or recreating a container, now consumes a seat** — the new installation gets a new id. That is the intended trade-off: a seat limit that actually binds is worth an occasional release by an administrator.

### Configuration & credentials

**Where the files live.** The configuration directory is, first match wins:

1. `KB_CONFIG_DIR` when set;
2. `<bench>/.kb/config` when that directory exists (`<bench>` is `KB_BENCH_ROOT`, default `/workspace/frappe-bench`);
3. `~/.config/kb`.

In a container bench the home directory belongs to one container: it is lost when the container is recreated (the new installation would cost an activation seat) and the worker and scheduler containers do not see it. The bench directory is a mount they share. From 0.11.0 a **first** `kb activate` run inside a bench creates `<bench>/.kb/config` and writes there; an installation already activated from `~/.config/kb` stays where it is until you run **`kb license relocate`**, which moves the files (the machine id moves with them, so the activation is unchanged). KB Frappe reads `<bench>/.kb/config/license.jwt` from 1.0.11; kb checks the installed KB Frappe and keeps `~/.config/kb` on an older one (and `kb license relocate` refuses).

The directory stores:

| File | Meaning |
|------|---------|
| `config.json` | Persistent settings (mode `0600`) — see fields below. |
| `license.json` | Cached JWT and last-check timestamp (written by activation / heartbeat). |
| `license.jwt` | Raw JWT mirrored for the Frappe app. |
| `license_key` | Stored license key (0600; replaced only after successful activation). |
| `machine-id` | Random 128-bit id identifying this installation (mode `0600`, created once, never rewritten). Deleting it changes the fingerprint and costs an activation seat. |
| `previous-fingerprint` | Fingerprint of the activation superseded when this installation's identity changed; only used to print the `kbls remove-activation` hint. Cleared on the next successful activation. |
| `catalog.json` | The app list last read from the license server, and when (see **Available apps**). Safe to delete. |
| `error.log` | Timestamped log of every error shown to the user (mode `0600`, capped at ~512 KB). |

`config.json` fields:

| Field | Meaning |
|-------|---------|
| `license_server_url` | Base URL for activation, heartbeat, and **`GET /download/{app}`** (no trailing path). |
| `github_token` | Optional; kept in config for compatibility. App tarballs are **not** fetched with this token — the **license server** uses its own **GitHub PAT** (`kbls config`). |

**License server URL — precedence (highest wins):**

1. `KB_LICENSE_SERVER` environment variable  
2. `license_server_url` in `config.json`  
3. Built-in default: `https://license.kbdev.co`

**GitHub token — precedence (highest wins):**

1. `KB_GITHUB_TOKEN` environment variable  
2. `github_token` in `config.json`

The wizard may still collect a PAT for historical reasons; it is **not** used for **`kb install` / `kb add` / `kb upgrade`** in the current release. If you rely on server-side downloads, configure the PAT on the **license server** instead.

## Available apps

**The list of apps is held by the license server**, not by this program. `GET /apps` returns the server's app catalogue (identifier, title, tier, repository, Python package, older names); kb stores it in `catalog.json`, reads it at start, and reads it again from the server after `kb activate`, on `kb updates`, and before an install or upgrade when the stored copy is more than an hour old. A new app, or a renamed repository, therefore needs no kb release. Until the catalogue has been read once, and against a server older than 0.12.0, kb uses the list compiled into it, shown below.

Rules kb applies to a catalogue:

- For an app kb installs, the identifier is the Python package name and the directory under `apps/`. An entry where they differ is left out and logged in `error.log` (only `kb_frappe`, which installs as `frappe`, is the exception and is handled by `kb init-kb-frappe`).
- An app may have older identifiers (`HR2025` for `kb_rh`, `AchatsExtern` for `kb_impexp`). kb accepts them on the command line and on a license; it always writes the current one.
- The release line kb installs by default is the one of this kb build (line 1), whatever the server's default is.

What you may install is always the **`allowed_apps`** claim of your license.

| App | Repository | Default tier | Notes |
|-----|------------|--------------|-------|
| `kb_frappe` | KB-Developpement/kb_frappe | standard | Replaces stock `frappe` via **Init KB Frappe** / `kb init-kb-frappe` — not selectable in normal install/upgrade pickers |
| `kb_pro` | KB-Developpement/kb_pro | standard | |
| `kb_compta` | KB-Developpement/kb_compta | standard | |
| `kb_cheque` | KB-Developpement/kb_cheque | standard | |
| `kb_facilite` | KB-Developpement/kb_facilite | standard | |
| `kb_print` | KB-Developpement/kb_print | standard | |
| `kb_rh` | KB-Developpement/kb_rh | full | Formerly `HR2025` |
| `kb_distri` | KB-Developpement/kb_distri | full | |
| `kb_commercial` | KB-Developpement/kb_commercial | full | |
| `kb_impexp` | KB-Developpement/kb_impexp | full | Formerly `AchatsExtern` |
| `kb_lending` | KB-Developpement/kb_lending | full | |

## Commands

All subcommands accept the global flags listed below unless noted.

```
kb                         Interactive main menu (init wizard if ~/.config/kb/config.json is missing)
kb init                    First-time setup wizard — same fields as Settings (TTY; no --no-input)
kb license relocate        Move the license files from ~/.config/kb to <bench>/.kb/config
kb config                  Edit ~/.config/kb/config.json interactively (TTY; no --no-input)
kb add                     Download apps into bench: extract, pip install -e, build assets (--apps, optional --version when one app, --skip-frappe-check)
kb site-install            Install already-downloaded apps on this site via bench install-app (--apps, --skip-frappe-check)
kb install  (alias: i)     Download and install apps on this site — combines kb add + kb site-install (--apps, optional --version when one app, --skip-frappe-check)
kb init-kb-frappe          Replace stock apps/frappe with the licensed KB Frappe fork (--force)
kb manage   (alias: m)     Interactive manage submenu (uninstall from site / remove from bench)
kb upgrade  (alias: up)    Download the line's newest release, rebuild assets, and migrate KB apps already in bench (--apps, --to <app>=<tag>, --skip-frappe-check)
kb status                  Read-only report: provenance, journal step, retained copies, lock holder
kb updates                 Read-only version check: installed receipts vs the newest release per line (--json)
kb adopt                   Match an archive bench against releases and write receipts (--tag <app>=<tag>, --check)
kb activate (alias: a)     Activate this machine with a KB Pro license key
kb license                 Show current license status (live server check)
kb update   (alias: u)     Check GitHub and optionally replace the kb binary (see Self-update)
kb completion <shell>      Print shell completion script (bash, zsh, fish, powershell)
```

License **deactivate** (remove local JWT + key files) is available from the main menu under **License**, not as a separate `kb` subcommand.

### Global flags

| Flag | Short | Description |
|------|-------|-------------|
| `--no-input` | | Disable interactive prompts — requires explicit flags for all inputs |
| `--quiet` | `-q` | Suppress informational output |
| `--verbose` | | Print raw bench output on success |
| `--no-color` | | Disable colours (also honoured via `NO_COLOR` env var) |
| `--version` | `-v` | Print **`kb`** binary version, commit, and build date (not the same as **`kb install --version`**, which sets the download Git ref when one app is selected) |
| `--help` | `-h` | Show help |

### Non-interactive / CI usage

**`kb init`** and **`kb config`** require a TTY and cannot be used with **`--no-input`**.

**`kb install`**, **`kb add`**, **`kb site-install`**, **`kb manage`**, **`kb upgrade`**, and **`kb init-kb-frappe`** require **`~/.config/kb/config.json`** to exist when you use **`--no-input`** (the file marks "setup complete"). Create it once on the image or runner (for example by copying from a template machine). A minimal file needs at least **`license_server_url`** (or set **`KB_LICENSE_SERVER`**); `github_token` can be omitted.

Example `config.json` with stored credentials (typical for CI):

```json
{
  "license_server_url": "https://license.kbdev.co"
}
```

Use **`--no-input`** with explicit **`--apps`** where applicable:

```bash
kb install      --no-input --apps kb_pro,kb_compta
kb install      --no-input --apps kb_pro --version v1.4.0
kb add          --no-input --apps kb_cheque
kb site-install --no-input --apps kb_cheque
kb upgrade      --no-input --apps kb_pro,kb_compta
kb upgrade      --no-input --to kb_pro=v1.2.0
kb adopt        --check
kb updates      --json
kb init-kb-frappe --force --no-input
kb activate --key-file /run/secrets/kb-license-key --no-input
kb update  --no-input --yes        # or just --no-input (implies --yes)
```

### Shell completion

```bash
kb completion bash   >> ~/.bashrc
kb completion zsh    >> ~/.zshrc
kb completion fish   >  ~/.config/fish/completions/kb.fish
```

### Self-update

When the startup hooks run (skipped for example on **`kb activate`**, **`kb init`**, **`kb config`**, **`kb completion`**, and **`kb license`**), `kb` may fetch the latest release in the background; results are cached for 24 hours. When an update is available it prints a one-line notice to stderr:

```
Update available: v0.1.0 → v0.2.0  (run: kb update)
```

```bash
kb update           # Download and replace the binary (asks for confirmation; needs active license)
kb update --check   # Only check — no license required, does not install
kb update --yes     # Update without confirmation (--no-input implies --yes)
```

Installing a new binary with **`kb update`** (without **`--check`**) requires an **active, non-expired license** (`kb activate`). Checking only (`--check`) does not.

## Building from source

```bash
make build    # → ./bin/kb (linux/amd64)
make install  # install to $GOPATH/bin
make test     # go test -race ./...
make test-fault  # go test -race -tags kbfault ./... (crash-recovery tests that SIGKILL a child kb at named kill points)
make vet      # go vet
make fmt      # gofmt
make tidy     # go mod tidy
make clean    # remove binary
make help     # list all targets
```

## Releasing

Push a version tag to trigger the GitHub Actions release workflow:

```bash
git tag v0.1.0
git push origin v0.1.0
```

GoReleaser builds linux and darwin binaries (amd64 + arm64), creates a GitHub release with a `checksums.txt` file, and makes the binaries available to `install.sh` and `kb update`.
