# mpm Touch ID unlock design spec

Date: 2026-11-28

## Purpose

Let a macOS user unlock a repository with Touch ID instead of typing its password, on laptops at home and at work. Typing the password must remain available at all times.

Touch ID never replaces the vault password. It unlocks a copy of the vault password stored in the user's login Keychain; mpm then uses that password exactly as if it had been typed. Repository files, encryption, and secrets are unchanged.

Success criteria:
- After `mpm repo touchid enable --repo work`, opening `work` from the CLI or TUI shows a Touch ID dialog instead of a password prompt.
- Cancelling Touch ID, pressing "Enter vault password", or having no Touch ID available falls back to the typed prompt.
- No paid Apple Developer account, entitlements, or provisioning profile is required.
- Homebrew release binaries for macOS include Touch ID support; Linux builds are unaffected.
- `make all` passes on Linux (CI) and macOS.

Non-goals: biometry-bound Keychain items (need entitlements); a TUI key for enabling/disabling; one shared Keychain item for all vaults; Touch ID on Linux.

## Decisions (agreed with user)

- Approach "B": an ordinary generic-password item in the login (file-based) Keychain, gated by an in-process LocalAuthentication check. The Keychain protects the item by the reading app's code signature; because mpm builds are not signed with a stable identity, each rebuild/upgrade triggers a one-time macOS dialog per vault ("mpm wants to use your confidential information…", macOS login password, **Always Allow**). Accepted.
- One Keychain item per vault; Touch ID asked at most once per vault per process.
- Releases move to a macOS GitHub runner so darwin builds can use cgo.

## Units

### internal/touchid

`Keyring` stores vault passwords for one repository root.

```go
func New(root string) *Keyring
func (k *Keyring) Available() bool                // Touch ID (or Watch) usable on this machine/build
func (k *Keyring) Enabled(repo string) bool       // a Keychain item exists (no auth, no dialog)
func (k *Keyring) Get(repo string) (string, error) // Touch ID dialog, then Keychain read
func (k *Keyring) Set(repo, password string) error // create or replace the item
func (k *Keyring) Remove(repo string) error        // delete the item; nil if absent
```

Errors: `ErrUnavailable` (no hardware, no GUI session, unsupported build), `ErrCancelled` (user cancelled or pressed the fallback button), `ErrNotFound` (no item). Callers treat all `Get` errors as "fall back to the prompt".

Keychain item: class generic password, service `mpm`, account = absolute path of the repository root joined with the repo name (so different `MPM_ROOT`s never collide), label `mpm: <repo>`. Not marked synchronizable.

Authentication: `LAContext` with policy `LAPolicyDeviceOwnerAuthenticationWithBiometricsOrWatch`, reason "unlock mpm repository <repo>", `localizedFallbackTitle` "Enter vault password". Touch ID is evaluated **before** the Keychain is read, so a fallback never touches the Keychain.

Files:
- `touchid_darwin.go` (`//go:build darwin && cgo`): thin cgo wrapper over Security.framework (`SecItemAdd`/`SecItemUpdate`/`SecItemCopyMatching`/`SecItemDelete`) and LocalAuthentication.framework. Passwords cross C→Go only in memory; the C buffer is zeroed after copying. Never argv or env.
- `touchid_other.go` (`//go:build !darwin || !cgo`): `Available` and `Enabled` return false; `Get`/`Set` return `ErrUnavailable`; `Remove` returns nil.

Consumers depend on a small interface (`Enabled`, `Get`, `Remove`, plus `Available`/`Set` for the enable command) so tests inject a fake.

### Password lookup (internal/cli, internal/tui)

Order for an existing repository, identical in CLI and TUI:

1. `MPM_PASSWORD` (when set, Touch ID is never asked)
2. in-memory per-process cache
3. Touch ID, only if `Enabled(repo)`; success is cached like a typed password
4. typed prompt (CLI hidden TTY prompt; TUI password input)

`cli.PasswordSource` gains an optional `Keyring` field and remembers which repos' passwords came from the Keychain. New method `Rejected(repo)`: forgets the cached password and, if it came from the Keychain, removes the Keychain item and returns a notice. `app.open` (and other password users such as `repo delete`/`copy`) call it on `crypt.ErrBadPassword` and include the notice in the error: `stored Touch ID password for <repo> was rejected and has been removed; re-enable with: mpm repo touchid enable --repo <repo>`.

TUI: `Deps` gains `Keyring`. `withPassword` tries Touch ID after `knownPassword` and before `ask`. The Touch ID call is synchronous inside `Update` (the system dialog is modal; input is buffered meanwhile). On `ErrBadPassword` for a Keychain-sourced password, the item is removed, the notice is shown in the message line, and the existing re-prompt runs.

`GetNew` (repo create, copy target) never uses Touch ID.

### Commands (cmd/mpm)

- `mpm repo touchid enable [--repo]`: errors `Touch ID is not available on this machine or build` if `!Available()`. Obtains the password via `MPM_PASSWORD` or the typed prompt (never Touch ID), verifies it by opening the repo, then `Set`. Replaces an existing item.
- `mpm repo touchid disable [--repo]`: `Remove`; no password needed; succeeds whether or not Touch ID was on.
- `repo show`: adds `touchid: on|off` (text) / `"touchid": true|false` (JSON).
- `repo delete`: after a successful delete, `Remove` the item.
- `repo copy`: the new repo is not enrolled.
- `--repo` falls back to the default repository, as for `repo show`.

### Build and release

- `Makefile`: unchanged (cgo is on by default for native macOS builds; needs Xcode Command Line Tools).
- `.goreleaser.yaml`: split builds — `darwin` with `CGO_ENABLED=1` (arm64 native; amd64 via `CC=clang -arch x86_64` / matching `CGO_CFLAGS`/`CGO_LDFLAGS`), `linux` with `CGO_ENABLED=0`. Archive/brew config unchanged.
- `.github/workflows/release.yml`: `runs-on: macos-latest`.
- `.github/workflows/ci.yml`: add a `macos-latest` job running `make all` alongside the Ubuntu job.

## Testing

Red/green unit and e2e tests with a fake keyring:
- `internal/cli`: lookup order; `MPM_PASSWORD` skips Touch ID; disabled repo prompts without calling `Get`; `Get` error falls back to prompt; success cached (one `Get` per repo); `Rejected` removes only Keychain-sourced items and returns the notice.
- `internal/tui`: enabled repo opens without a prompt; Touch ID failure shows the prompt; rejected Keychain password removes the item, shows the notice, and re-prompts.
- `cmd/mpm` e2e: `repo touchid enable` (unavailable error, wrong password rejected and nothing stored, success stores), `disable`, `repo show` touchid line/JSON, `repo delete` removes the item, `open` with a stale stored password reports the notice.
- `internal/touchid` stub: behavior on non-cgo builds.

The darwin cgo layer is not exercised by automated tests (it would use the developer's real login Keychain and need a finger). Manual checklist on a Mac:
1. `make build`; `./build/mpm repo touchid enable --repo <r>`; `repo show` reports on.
2. `./build/mpm secret list --repo <r>` → Touch ID dialog → output, no typed prompt.
3. Repeat and press "Enter vault password" / Cancel → typed prompt.
4. TUI: enter `<r>` → Touch ID; enter another enabled repo → its own Touch ID once.
5. Rebuild → first access shows the Keychain "Always Allow" dialog once per vault.
6. `repo touchid disable` → typed prompt again; item gone from Keychain Access.

## Documentation

README: new "Touch ID (macOS)" section under Passwords (what is stored, enable/disable, fallback, one-time Keychain dialog after upgrades, MPM_PASSWORD precedence); update the Passwords paragraph and command list.
