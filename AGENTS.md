# AGENT INSTRUCTIONS

**Last Updated:** November 2026 (CI, Nix, and WinGet preparation) | **For:** pvetui - Proxmox TUI

## Table of Contents
- [Initial Setup](#initial-setup)
- [Development Workflow](#development-workflow)
- [Quick Reference](#quick-reference)
- [Code Quality Standards](#code-quality-standards)
- [Style Guidelines](#style-guidelines)
- [Documentation Requirements](#documentation-requirements)
- [Commit Standards](#commit-standards)
- [Security and Performance](#security-and-performance)
- [Tools and Environment](#tools-and-environment)
- [Testing Strategy](#testing-strategy)
- [Project Context](#project-context)
  - [Overview](#overview)
  - [Architecture](#architecture)
  - [Recent Code Quality Improvements](#recent-code-quality-improvements)
  - [Key Files](#key-files)
  - [Authentication](#authentication)
  - [Caching Strategy](#caching-strategy)
  - [Testing](#testing)
  - [Plugin Architecture](#plugin-architecture)
  - [Plugin Development Guidelines](#plugin-development-guidelines)
  - [Architectural Decision Log](#architectural-decision-log)
- [Common Pitfalls](#common-pitfalls)
- [Troubleshooting](#troubleshooting)
- [Maintaining This Document](#maintaining-this-document)

---

The following conventions must be followed for any changes in this repository.

## Initial Setup

1. Run development setup: `make dev-setup` (installs required tools and validates environment).
2. The embedded noVNC client lives in a git subtree; sync it with upstream when needed via `make update-novnc`.
3. For enhanced development experience (optional):
   - Install direnv: `sudo pacman -S direnv` or equivalent
   - Copy `.envrc.example` to `.envrc` and configure as needed
   - Install pre-commit hooks: `pre-commit install`

## Development Workflow

1. Confirm the application builds with `make build`.
2. Run comprehensive code quality checks with `make code-quality` (includes `go vet` and `golangci-lint`).
3. Execute all tests with `make test`.
4. For integration tests: `make test-integration` (requires Proxmox environment).
5. Keep the working tree clean before finishing.

## Quick Reference

| Task | Command |
|------|---------|
| Build | `make build` |
| Run all checks | `make code-quality && make test` |
| Fast iteration | `make test-quick` |
| Integration tests | `PVETUI_INTEGRATION_TEST=true make test-integration` |
| Install hooks | `pre-commit install` |
| View logs | `tail -f ~/.cache/pvetui/pvetui.log` |
| Clean build | `make clean && make build` |
| Development setup | `make dev-setup` |

## Code Quality Standards

- All code must pass `make code-quality` without errors (includes go vet and golangci-lint).
- Maintain test coverage; add tests for new functionality.
- Use table-driven tests where appropriate.
- Mock external dependencies in unit tests.

## Style Guidelines

- Follow idiomatic Go and clean architecture practices.
- Apply Clean Architecture: handlers → services → repositories → domain models.
- Prefer small, focused interfaces and dependency injection via constructors.
- Use interface-driven development; public functions should accept interfaces, not concrete types.
- Document all exported identifiers with comprehensive GoDoc comments including:
  - Package-level documentation explaining purpose and usage patterns
  - Function documentation with parameter descriptions and examples
  - Type documentation with use cases and thread safety considerations
- Handle errors explicitly; wrap errors with context using `fmt.Errorf("context: %w", err)`.

  **Example:**
  ```go
  // Good
  if err := client.StartVM(vmid); err != nil {
      return fmt.Errorf("failed to start VM %d: %w", vmid, err)
  }

  // Bad - no context
  if err := client.StartVM(vmid); err != nil {
      return err
  }
  ```

- Use context propagation for request-scoped values, deadlines, and cancellations.

## Documentation Requirements

- Update `CHANGELOG.md` under **[Unreleased]** section with user-visible changes.
  - **Important**: Only document changes from the previous release, not intermediate development steps
  - Example: If you change a timeout from 5min → 10min → 3min during development, only document the final change (5min → 3min)
  - Focus on user-visible bug fixes, features, and breaking changes
  - Avoid documenting internal refactorings or temporary fixes made during development
- Add GoDoc examples for complex public APIs.
- Update relevant documentation files when changing behavior.

## Commit Standards

- Write concise commit messages (imperative mood, present tense).
- Use simple, descriptive messages stating what was done.
- Include relevant emojis when appropriate.
- Ask about committing after successfully implementing features.

## Security and Performance

- Validate and sanitize all external inputs (especially VM names, IDs, and user commands).
- **Never log credentials**: Passwords, API tokens, or CSRF tokens should never appear in logs.
- Implement proper error handling and timeouts for external calls (default: 30s).
- Use secure defaults for authentication and configuration.
- **File permissions**: Config files with secrets must be 0o600, cache directories 0o700.
- Profile and benchmark performance-critical code paths.
- Always validate array indices and map keys before access.
- Use prepared statements or proper escaping for any dynamic command construction.

## Tools and Environment

- Go version is pinned in `.go-version` file for consistency.
- Use `golangci-lint` for comprehensive linting (config auto-migrated to v2 format).
- Environment variables can be configured via `.env` file (see `.env.example`).
- Consider using direnv for automatic environment loading (`.envrc.example` provided).
- Pre-commit hooks available for automated code quality checks.

## Testing Strategy

- **Unit tests**: Fast, isolated, mocked dependencies
- **Integration tests**: Real system interactions (separate from unit tests)
  - Set environment variable: `PVETUI_INTEGRATION_TEST=true`
  - Configure test Proxmox instance in `.env.test` (see `.env.example`)
  - Alternatively, use mock Proxmox server from `test/testutils/integration_helpers.go`
- Use `make test-quick` for fast feedback during development
- Ensure tests are deterministic and can run in parallel
- Table-driven tests are preferred for testing multiple scenarios
- Mock external dependencies using interfaces

---

## Project Context

### Overview

**pvetui** is a Terminal User Interface (TUI) for Proxmox Virtual Environment, written in Go. It provides a fast, keyboard-driven interface for managing VMs, containers, nodes, and clusters without requiring the web UI.

### Architecture

#### Key Packages

- **`pkg/api/`** - Proxmox API client with authentication, caching, and HTTP communication
  - `client.go` - Main API client with methods for all Proxmox operations
  - `auth.go` - Authentication manager supporting both password and API token auth
  - `http.go` - HTTP client with retry logic and timeout handling
  - `guest_agent_exec.go` - QEMU guest agent command execution with polling
  - Constants: `DefaultAPITimeout = 30s`, `DefaultRetryCount = 3`
  - **Important**: Proxmox returns boolean-like fields as integers (0/1), not JSON booleans - parse as `float64` and convert

- **`internal/cache/`** - Caching layer with BadgerDB and in-memory implementations
  - `badger_cache.go` - Persistent cache using BadgerDB with proper goroutine cleanup
  - `cache.go` - In-memory FileCache with LRU eviction (using `container/list`)
  - CacheItem stores data as `json.RawMessage` to avoid double marshaling
  - Supports configurable size limits for memory management

- **`internal/cli/`** - Non-interactive CLI subcommands (nodes, guests, tasks, storage)
  - `cli_helpers.go` - `cliSession` abstraction, SSH helpers, output utilities, task polling (`waitForTask`), `--no-wait` pattern, content-type inference helpers
  - `guests.go` - Guest list/show/lifecycle/exec/shell/create (VM+LXC)/migrate
  - `nodes.go` - Node list/show/shell
  - `tasks.go` - Task list
  - `storage.go` - Storage list/show, content list/delete, download (url/template/oci), restore
  - `community_scripts.go` - Community Scripts search/show/plan/install/deploy CLI commands, gated by `plugins.enabled: ["community-scripts"]`
  - All subcommands work with single-profile and aggregate group profiles transparently

- **`internal/stacks/`** - Manifest validation, planning, and lifecycle logic for the built-in LXC stacks CLI. This package is not part of plugin loading or enablement.

- **`internal/ui/`** - TUI components using tview library
  - Main interface with tabbed navigation (Nodes, Guests, Tasks)
  - Context menus, dialogs, forms, and detail panels
  - VNC integration with embedded noVNC client

- **`internal/logger/`** - Unified logging system
  - All components log to single file in cache directory
  - Debug/Info/Warn/Error levels

#### Design Patterns

- **Clean Architecture**: Dependency injection via constructors, interfaces over concrete types
- **Adapter Pattern**: Config and logger adapters bridge internal and pkg interfaces
- **Thread Safety**: All cache operations protected with RWMutex, auth manager uses mutex for token access
- **LRU Eviction**: FileCache uses doubly-linked list for efficient cache management

### Recent Code Quality Improvements

**Note:** For changes older than 6 months, see [CHANGELOG.md](CHANGELOG.md).

Comprehensive code review resulted in these fixes (Oct 2025):

1. **Security**: Removed password logging, fixed race condition in auth token retrieval, improved file permissions
2. **Performance**: Eliminated double JSON marshaling, implemented LRU cache with size limits
3. **Reliability**: Added HTTP timeouts, fixed BadgerDB goroutine leak, configurable retry count
4. **Lock File Handling**: Proper PID validation prevents stale lock file issues

### Key Files

- **`cmd/pvetui/main.go`** - Entry point, CLI setup with Cobra
- **`internal/config/config.go`** - Configuration management with SOPS/age encryption support
- **`pkg/api/interfaces/interfaces.go`** - Core interfaces for Logger, Cache, Config
- **`pkg/api/guest_agent_exec.go`** - QEMU guest agent command execution
- **`test/testutils/integration_helpers.go`** - Integration test utilities with mock Proxmox server

### Authentication

- Supports both password-based (tickets/CSRF) and API token authentication
- AuthManager handles token caching, expiration, and automatic refresh
- Thread-safe token access with proper locking patterns

### Caching Strategy

- BadgerDB for persistent cache (background GC with proper cleanup)
- FileCache for in-memory with optional persistence
- LRU eviction when cache exceeds maxSize (0 = unlimited)
- Namespaced caches for plugins (separate storage per plugin)

### Testing

- Unit tests with mocked dependencies
- Integration tests require Proxmox environment (controlled by `PVETUI_INTEGRATION_TEST=true`)
- Mock Proxmox server in test utilities for offline testing
- Pre-commit hooks ensure code quality (go vet, golangci-lint, formatting)

### Plugin Architecture

- Recently added pluggable architecture for UI extensions
- Plugins disabled by default, opt-in via `plugins.enabled` config
- Community Scripts extracted to plugin
- Community Scripts metadata is no longer repo-backed JSON; the current live source is the public PocketBase API at `https://db.community-scripts.org/api/collections/script_scripts/records`, while install scripts still come from `community-scripts/ProxmoxVE` and script paths are derived from PocketBase `type` + `slug`
- Ansible Toolkit plugin (`ansible`) provides inventory generation + playbook execution flows from node/guest context menus
- Namespaced cache support for plugin isolation

### Plugin Development Guidelines

When developing new plugins:

1. **Location**: Place plugins in `internal/plugins/<plugin-name>/` (core logic) and `internal/ui/plugins/<plugin-name>/` (UI integration)
2. **Interface**: Implement the plugin interface defined in `internal/ui/components/plugins.go`
3. **Registration**: Register plugin in `internal/ui/plugins/loader.go` factory map
4. **Caching**: Use namespaced cache: `cache.GetNamespaced("plugin:<plugin-name>")`
5. **Documentation**: Document plugin configuration in `README.md` and `.env.example`
6. **Testing**: Test plugin independently with mocked dependencies
7. **Graceful degradation**: Plugins must gracefully handle being disabled
8. **Configuration**: All plugin settings should have reasonable defaults
9. **Error handling**: Return errors rather than panicking; let the host handle display
10. **Modal Pages**: Implement `ModalPageNames() []string` to declare plugin modal pages for proper keyboard event handling
11. **UI Display**: Use color tags for keyboard shortcuts in UI text: `[primary]ESC[-]` not `[[ESC]]`
12. **Input Handling**: Set `SetInputCapture()` on the focused element (not container) to properly consume events
13. **Global Actions**: For plugin entries in the Global Menu, implement `components.GlobalActionPlugin` and keep core menu code plugin-agnostic.

### Architectural Decision Log

Key architectural decisions and rationale:

- **BadgerDB over BoltDB**: Chosen for better concurrent read performance and automatic garbage collection
- **tview over bubbletea**: More mature widget system for complex TUI layouts with better documentation
- **Clean Architecture enforcement**: Enables easier testing and future API changes without affecting business logic
- **Plugin opt-in model**: Disabled by default to maintain security and performance baselines; users explicitly enable
- **Interface-driven design**: All public APIs accept interfaces for maximum testability and flexibility
- **Namespaced plugin caching**: Prevents cache key collisions and allows per-plugin cache management
- **Plugin modal page registration**: Plugins declare modal pages via `ModalPageNames()` method instead of modifying core keyboard handler; maintains separation of concerns and enables self-contained plugins
- **CLI subcommands via `cliSession`**: Non-interactive CLI shares all auth/config/group logic with the TUI through a `cliSession` struct that wraps either `*api.Client` (single profile) or `*api.GroupClientManager` (group/aggregate). Subcommand handlers call methods on `cliSession` without knowing which mode they're in. `BootstrapOptions.Quiet = true` suppresses TUI banners; `SilenceUsage: true` on the Cobra root prevents runtime errors from printing the full help menu.
- **LXC exec via SSH + pct exec**: LXC containers have no API exec equivalent (unlike QEMU guest agent). Use `SSHClientImpl.ExecuteContainerCommandDetailed` from the command-runner package to run `pct exec <ctid> -- <cmd>` over SSH to the Proxmox node. SSH credentials are resolved per-VM via `vm.SourceProfile` → global config fallback.
- **Agent skill packaging**: Skills for the skills.sh ecosystem live in `skills/<skill-name>/SKILL.md` at the repo root. Install via `npx skills add owner/repo`. The `skills/` path is auto-discovered; `docs/skills/` is not.
- **Cloudsmith DEB/RPM publishing**: GitHub release workflows publish nfpm-generated `.deb` and `.rpm` artifacts through `scripts/publish-cloudsmith.sh` to `devnullvoid/pvetui`. CI authentication uses the `CLOUDSMITH_API_KEY` repository secret; local seeding can use an authenticated Cloudsmith CLI. Keep the README Cloudsmith attribution and link in place to satisfy the OSS hosting policy.
- **Nix dependency validation**: Keep the explicit Go toolchain in `flake.nix` aligned with `.go-version` and `go.mod`, including the development shell. Refresh the pinned `nixpkgs` input when the required compiler is unavailable, preserving all advertised systems: the 26.05 stable branch retains Intel macOS support removed in 26.11 unstable. Run `nix flake check --all-systems --no-build` and `bash scripts/update-nix-hash.sh` after dependency changes; the helper repairs only pvetui Go-module hash mismatches and verifies the rebuilt binary before emitting `updated=true`. Fork PRs use `--check` and must commit their own hash updates. Never suppress unexpected Nix errors or commit an unverified hash. Helper regression tests live in `internal/tools/nixhash` and run with `make test`; ordinary PR CI must cover both `master` and `develop`.

## Common Pitfalls

- **OCI stack plans**: The preview uses inventory from one explicitly selected profile and node. Never infer ownership from a hostname alone. Image tags in the plan compare recorded references, not registry content digests or full guest configuration. Keep environment values and entrypoints out of plan output and diagnostics.

- **OCI stack rollback**: Bind both guests to the same trial tag derived from the stack, service, source VMID, and candidate VMID. Stop and recheck both guests, move the data mount with both config digests, and verify both configs before clearing the source's parked tag. A volume move is not a data snapshot.

- **OCI stack promotion**: Keep both guests stopped. Retire the source hostname and ownership together with a digest-guarded update before assigning ownership to the candidate. Retain the source's trial and retired-owner tags so an interrupted handoff blocks ordinary deployment and can be resumed with the original manifest.

- **OCI stack teardown**: A volume reassigned to a carrier's unused slot is owned by the carrier, not backed up. The slot loses the original mount options. Retention syncs a private journal before moves and seals the resulting config digests. Deletion requires a complete matching journal, live carrier volume ownership, root-only source inventory, and no snapshots. Never force or purge teardown; Proxmox DELETE has no digest precondition, so concurrent changes are unsupported. An interrupted operation requires inspection, not a blind retry.

- **OCI stack restore**: Create the destination stopped with no data disk and a journal-specific restore tag. Keep normal stack startup blocked until the volume has left the carrier and the destination config and storage inventory confirm the original mount options. Interrupted restores may reuse only the matching staged guest.

- **OCI LXC runtime configuration**: Proxmox can replace create-time environment values with the imported image defaults. Create the guest stopped, read and merge the native NUL-separated runtime environment with a config digest, then update it before startup. Do not log overrides or API error bodies that may echo their values. A managed mount surviving a restart does not establish that it can safely survive guest replacement.

- **WinGet packaging status**: Initial x64 manifests live in `packaging/winget/manifests/d/devnullvoid/pvetui/<version>/`; see `docs/WINGET.md`. Keep the three files aligned, use actual version-specific ZIP checksums and a root `pvetui.exe` portable alias, and preserve package identity. Omit `Scope` for portable installers: native WinGet rejects it even though JSON Schema permits it; request user scope with `--scope user` instead. Offline/schema checks do not prove native install/upgrade/uninstall behavior. Native per-user install, real 1.4.3-to-1.4.4 upgrade, and reinstall/uninstall passed; interactive checks remain. Local unpublished packages may list only by name/ARP identity, not public package ID; verify the exact owned registration before product-code uninstall. Portable installs may use a package-directory PATH fallback rather than a Links symlink; WinGet left a stale PATH entry in testing, so verify cleanup without disturbing other installations. Complete Windows testing before submitting upstream and wait for upstream acceptance before advertising public availability. Keep #170 open for the remaining testing, submission, and release-automation work; additional architectures are a separate follow-up.
- **CI after bot hash commits**: `GITHUB_TOKEN` pushes do not reliably start ordinary CI. After an actual verified hash commit, the Nix workflow uses an API-only job (no checkout) to publish `Nix / Verified hash` and a pending `CI / Final commit` on that exact SHA, then dispatch `ci.yml` on the unchanged branch. Dispatched job checks may be absent from the PR rollup, so keep the API-only reporting job that resolves the pending status from all test/lint/build results (including failures/skips). Keep `workflow_dispatch` enabled in `ci.yml` on both development and default branches; GitHub requires default-branch registration. Do not use `pull_request_target` to execute PR code, dispatch the hash updater recursively, or grant refresh permissions to fork validation.
- **Do not push without explicit approval**: Always ask for confirmation before pushing to any remote, even after committing locally.
- BadgerDB requires proper cleanup channel to prevent goroutine leaks
- Test files should use 0o600 permissions for sensitive data
- All API methods should have timeouts to prevent indefinite hangs
- Lock file validation must check PID to avoid corruption from stale locks
- Never log sensitive information (passwords, tokens, API keys)
- Always defer Close() calls immediately after successful resource acquisition
- Use context.WithTimeout() for all external calls, not context.Background()
- **Proxmox API responses**: Boolean-like fields return as integers (0/1), not JSON booleans - parse as `float64` and convert to `bool`
- **Proxmox task completion**: Use the `EndTime` field to detect completion (EndTime > 0 means done), not status string matching - status can be empty while running
- **Plugin modals**: Always implement `ModalPageNames()` in plugins to prevent global keybindings from firing in plugin modals
- **Keyboard events**: Use `SetInputCapture()` on focused elements (e.g., input fields, text views) not flex containers to properly consume events
- **UI text**: Use tview color tags `[primary]text[-]` for colored text; brackets need escaping as `[[` or use color tags instead
- **Form label readability**: Use `newStandardForm()` (in `internal/ui/components/form_helpers.go`) instead of raw `tview.NewForm()` so form labels consistently use `theme.Colors.HeaderText`; avoid relying on default secondary text for labels. For plugin code outside `internal/ui/components`, use `components.NewStandardForm()` (exported wrapper).
- **tview QueueUpdateDraw deadlocks**: Never call functions that use `QueueUpdateDraw` from within another `QueueUpdateDraw` callback - this creates nested calls that deadlock tview. Always separate UI updates into sequential, non-nested calls.
- **UI callback re-entrancy**: Treat modal/button callbacks, `SetDoneFunc`, and input handlers as UI-thread contexts. Prefer `go func() { ... }` for background work and keep callback bodies non-blocking.
- **TaskManager/UI notify path**: If a background manager notifies UI code that uses `QueueUpdateDraw`, dispatch the notifier asynchronously (e.g. `go notify()`) to avoid blocking UI event handlers.
- **Long-running plugin commands**: If a plugin starts external processes (e.g., ansible), wire modal cancel actions to `context.CancelFunc`; hiding the modal alone does not stop the process.
- **Pre-PR deadlock scan**: Before merging UI changes, scan for risky call sites with `rg -n "QueueUpdateDraw|SetDoneFunc|SetInputCapture" internal/ui/components internal/taskmanager` and verify no nested `QueueUpdateDraw` chains were introduced.
- **Pending state and refreshes**: Always clear pending state BEFORE calling refresh functions (`manualRefresh`, `refreshVMData`), as these functions check for pending operations and will block if any exist
- **Guest advanced filter persistence**: When checking whether Guests filters are active, use `SearchState.HasActiveVMFilter()` (not only `SearchState.Filter != ""`) so structured filters (status/type/node/tag) persist across manual refresh, auto-refresh, and VM refresh paths.
- **Header loading animation**: Multiple overlapping `ShowLoading` calls can spawn concurrent animations and make the spinner appear too fast; ensure loading state is serialized (single animation, cancelable ticker).
- **Context menu anchoring**: Anchor node/guest context menus to their source list primitives (`nodeList`/`vmList`), not the currently focused pane; focus can be in details and produce inconsistent placement.
- **Context-menu shell targets**: Pass the guest captured when opening the menu to `openVMShellForVM`; do not re-read `GetSelectedVM()` after closing the menu. Refreshes or filters may have changed the list selection. Direct keyboard shell actions should still read the current selection. Test SSH targeting with a local mock executable and simulation screen, never live guests.
- **Context menu geometry**: Compute/clamp modal placement against the `pages` container rect (not `mainLayout`) to avoid low/clipped menus on smaller terminals.
- **Template guests are not ordinary stopped guests**: Proxmox templates often surface with `status=stopped`, but lifecycle UX must treat `VM.Template` as authoritative: label templates explicitly in guest list/details, do not offer start actions, and exclude them from batch lifecycle actions.
- **Node detail guest counts**: `Node.VMs` contains both QEMU VMs and LXCs. Filter by `VM.Type`, count templates separately from lifecycle states, and match both node name and `SourceProfile` when resolving inventory in aggregate views. Unknown statuses must not silently count as stopped.
- **Keybind unsetting semantics**: Treat empty string keybinds (for example `global_menu: ""`) as explicit unbinds; do not silently reapply default keys.
- **TUI preferences**: Global `confirm_quit`, `startup_page`, `quiet_startup`, and `auto_refresh` settings must survive `Config.MarshalYAML` and file merging. Use pointer fields in merge input to preserve explicit false values. YAML startup page names are lowercase while API page constants are title case; initial keyboard focus must match the selected page. Use the configured refresh interval for all countdown resets.
- **Back navigation consistency**: For non-input views, support both `Esc` and `Backspace` for back navigation; avoid adding `Backspace` handlers on input-focused views where it must remain text editing.
- **Cobra `SilenceUsage`**: Set `SilenceUsage: true` on the root command so runtime errors (API failures, not-found, wrong guest type) don't print the full help menu. Without it, any `RunE` error dumps usage, which is confusing for CLI consumers.
- **CLI group mode detection**: Check `result.InitialGroup != ""` (from `bootstrap.Bootstrap`) to determine group mode; build a `GroupClientManager` with one `api.Client` per profile using `cfg.GetProfileNamesInGroup()`. Don't rely on single-client code paths when group mode is active — they only see one node's data.
- **CLI guest name targeting**: Resolve exact names through `resolveGuestTarget` using lightweight inventory, rejecting duplicates and incomplete group inventory. Numeric targets remain IDs; preserve discovery-free numeric lifecycle/resize paths. Name-based `--node` lookup infers type unless explicitly filtered, and must retain `SourceProfile` for subsequent API and SSH credential selection. Completion allows 30 seconds and caches suggestions for one minute, scoped to profile/API identity and node; never use that advisory cache for target resolution.
- **CLI SSH credential resolution**: For operations that need SSH to a node (e.g., LXC exec), resolve credentials with: source profile from `vm.SourceProfile` → active profile → global config `SSHUser`/`SSHJumpHost`. The same pattern is in `internal/ui/plugins/commandrunner/plugin.go:resolveSSHUser`.
- **SSH keyfile precedence**: Treat explicit `ssh_keyfile` / `vm_ssh_keyfile` configuration as higher priority than SSH agent or default key paths in both CLI and TUI paths. OpenSSH-based shell helpers should pass `-i <keyfile> -o IdentitiesOnly=yes` when a keyfile is configured.
- **SSH agent signer lifetime**: Agent-backed signers make signing requests over the original agent socket. Return a cleanup function with signers/configuration, keep the socket open through target and jump-host authentication, and close it on every handshake success/failure path. Tests must actually sign data or complete a local SSH handshake; listing public keys alone misses premature socket closure.
- **Community Scripts core package**: Shared Community Scripts metadata/search/install logic lives in `internal/plugins/communityscripts`. The TUI plugin wraps it from `internal/ui/plugins/communityscripts`; CLI code should depend on the core package, not UI plugin code. For unattended CLI provisioning, use `community-scripts plan` before `community-scripts deploy --yes --set var_name=value`; only allowlisted Community Scripts `var_*` overrides should be passed through. Include `var_container_storage` and `var_template_storage` for unattended LXC installs so upstream scripts do not open a storage picker. When both storage overrides are provided, pvetui seeds `/usr/local/community-scripts/default.vars` before invoking upstream scripts and must restore or remove that file afterward; keep this behavior intact because upstream first-run defaults can prompt even with storage env vars set. `--yes` should keep upstream default-mode and host-update prompts suppressed, and external installer success should clear target profile cluster inventory cache before detecting created guests.
- **Shell quoting for pct exec**: When building `pct exec <ctid> -- <cmd>` as a shell string for `session.Run()`, shell-quote each argument with single quotes and escape embedded single quotes as `'\''`. Passing unquoted arguments silently mis-parses commands with spaces or special characters.
- **Degraded cluster recovery**: During node/storage outages, cluster-wide guest discovery can hang even when node-local APIs still work. Prefer `pvetui guests list --node <node>` for emergency inventory; it uses node-local listing by default. Use direct targeting (`--node <node> --type qemu|lxc`) for show, exec, lifecycle, and resize operations when the guest's location is already known. Pass `--cluster-scan` only when enriched cluster-wide inventory is explicitly needed.

## Troubleshooting

### Stale Lock File Error

**Symptoms:** Application fails to start with "lock file already exists" error

**Root cause:** Lock file PID validation failing or previous unclean shutdown

**Fix:**
1. Check if pvetui is actually running: `ps aux | grep pvetui`
2. If not running, manually remove: `rm ~/.cache/pvetui/pvetui.lock`
3. If recurring, ensure `LockFile.Unlock()` is properly deferred in all code paths

### BadgerDB Goroutine Leak

**Symptoms:** Increasing goroutine count, memory growth over time

**Root cause:** Missing cleanup channel or improper shutdown sequence

**Fix:**
1. Ensure `badgerCache.Close()` is deferred in all initialization code paths
2. Check that cleanup channel is being listened to and properly closed
3. Use `defer` immediately after successful cache initialization

### UI Deadlock During Actions

**Symptoms:** TUI freezes immediately after confirming an action (for example Start/Stop/Shutdown), keyboard input stops responding, and no further redraw occurs

**Root cause:** Nested or re-entrant `QueueUpdateDraw` usage, or synchronous UI notification from code running in a UI callback path

**Fix:**
1. Check recent changes for nested update paths:
   - `rg -n "QueueUpdateDraw|SetDoneFunc|SetInputCapture" internal/ui/components internal/taskmanager`
2. Ensure UI callbacks do not perform blocking work; move long-running work into goroutines.
3. If a manager/background worker triggers UI refreshes, call notifier callbacks asynchronously (`go notify()`), then use `QueueUpdateDraw` inside the notifier.
4. Re-run `make test-quick` after the fix and manually verify the action flow that froze.

### Context Menu Positioned Incorrectly

**Symptoms:** Context menu appears too low/clipped, or appears on the right when opened while details pane has focus

**Root cause:** Menu placement anchored to current focus instead of source list, or placement math using the wrong container rect

**Fix:**
1. Ensure node menus pass `a.nodeList` and guest menus pass `a.vmList` as explicit anchors.
2. Keep global menu centered; only context menus should use anchored placement.
3. Calculate and clamp coordinates using the `pages` rect, then verify on smaller terminal sizes.

### Keybinding Validation and Back Navigation Confusion

**Symptoms:** Startup keybinding error suggests interactive editor for keybind issues, or back keys behave inconsistently across screens

**Root cause:** Messaging assumes editor can fix keybinds; navigation handlers diverge across non-input views

**Fix:**
1. For keybinding validation errors, direct users to manual config edits (interactive editor does not edit keybinds).
2. Keep `Esc` as the reserved global fallback.
3. Standardize non-input "back" handling to accept both `Esc` and `Backspace`.

### Test Timeouts

**Symptoms:** Tests hang indefinitely or timeout after long wait

**Root cause:** Missing context deadline in API calls

**Fix:**
1. Always pass context with timeout (use `DefaultAPITimeout` constant)
2. Example: `ctx, cancel := context.WithTimeout(context.Background(), api.DefaultAPITimeout)`
3. Don't forget to `defer cancel()`

### Integration Tests Failing

**Symptoms:** Integration tests fail with connection errors

**Root cause:** Missing or incorrect Proxmox test environment setup

**Fix:**
1. Ensure `PVETUI_INTEGRATION_TEST=true` is set
2. Configure `.env.test` with valid Proxmox credentials
3. Alternatively, use the mock server: check `test/testutils/integration_helpers.go`

### Code Quality Check Failures

**Symptoms:** `make code-quality` reports linting errors

**Root cause:** Code doesn't meet golangci-lint standards

**Fix:**
1. Run `golangci-lint run` to see detailed errors
2. Many issues can be auto-fixed: `golangci-lint run --fix`
3. For persistent issues, check `.golangci.yml` configuration
4. Ensure your editor is using the project's Go version (see `.go-version`)

### Cache Permission Errors

**Symptoms:** Application crashes with permission denied on cache operations

**Root cause:** Incorrect file permissions on cache directory or files

**Fix:**
1. Cache directory should be 0o700: `chmod 700 ~/.cache/pvetui`
2. Sensitive config files should be 0o600: `chmod 600 ~/.config/pvetui/config.yaml`
3. Check that the application is creating files with correct permissions in the first place

---

## Maintaining This Document

**When to Update:** After completing significant work on the codebase, update this document with lessons learned and patterns discovered.

**What to Add:**
- New patterns discovered in the codebase
- Common pitfalls encountered during development
- Architectural decisions and their rationale
- Troubleshooting steps for new classes of issues
- Updates to development workflows or tooling

**Format:**
- Add concrete, actionable information
- Include examples where helpful
- Keep entries concise but complete
- Update the "Last Updated" date at the top
- Update the Table of Contents if adding new sections

**For Future Agents:**
After completing your work session, review your changes and add relevant learnings to the appropriate sections above. This ensures institutional knowledge is preserved and future development is more efficient.
