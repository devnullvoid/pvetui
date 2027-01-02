# External plugin API

External plugins are independently built executables. They declare actions in a JSON manifest and exchange JSON messages with pvetui over standard input and output. The same package can contribute to both the TUI and CLI.

Protocol 1 is experimental ahead of the public rollout. Develop and test against the pvetui revisions you intend to support.

The manifest and JSON protocol are the public integration surface. Plugins in their own repositories can implement them using their language's JSON library. The complete wire contract is described in [docs/schemas/plugin-protocol-v1.schema.json](schemas/plugin-protocol-v1.schema.json). First-party plugin sources live in [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins/tree/main) and use a shared dependency-free wire package rather than importing pvetui host packages. The installed executables run independently of the source tree.

The first public rollout includes all four first-party packages and follows native verification. See [building release archives](#building-and-installing-local-packages) and [registry submission checks](#registry-submission-checks).

## Build a minimal plugin

Save this manifest as `manifest.json`:

```json
{
  "protocol_version": 1,
  "id": "hello",
  "name": "Hello",
  "actions": [
    {"id": "show", "label": "Show greeting", "scope": "global"}
  ]
}
```

Save the executable source as `main.go`:

```go
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	var request struct {
		ProtocolVersion int    `json:"protocol_version"`
		Action          string `json:"action"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if request.ProtocolVersion != 1 || request.Action != "show" {
		os.Exit(1)
	}
	table := map[string]any{
		"title":   "Greeting",
		"columns": []string{"Message"},
		"rows":    [][]string{{"Hello from an external plugin"}},
	}
	if err := json.NewEncoder(os.Stdout).Encode(table); err != nil {
		os.Exit(1)
	}
}
```

Run `go build -o pvetui-plugin-hello main.go`. On Windows, use `go build -o pvetui-plugin-hello.exe main.go`. Copy the executable and manifest into the `plugins/hello/` directory below the default pvetui configuration directory:

| Platform | Default pvetui configuration directory |
| --- | --- |
| Linux and macOS | `$XDG_CONFIG_HOME/pvetui` if set, otherwise `~/.config/pvetui` |
| Windows | `%APPDATA%\pvetui` |

Use `pvetui-plugin-<id>` as the executable name and append `.exe` on Windows. Existing packages can still use `plugin` or `plugin.exe`. When both exist, pvetui selects the named executable.

The install directory is independent of the configuration file selected with `--config`. Add `hello` to your existing `plugins.enabled` list and restart pvetui. Run `pvetui plugin list` to check discovery. Run `pvetui plugin run hello show` or choose **Show greeting** in the TUI Global Actions menu.

The [Guest Insights source](https://github.com/devnullvoid/pvetui-plugins/tree/main/cmd/pvetui-guest-insights) adds a node target, a host request, progress, and guest-linked table rows. Native packages need an executable for each supported OS and architecture. A plugin may use any language that can implement the protocol.

### Standalone greetings example

The [greetings example](../examples/plugin-greetings/) is a complete plugin that uses only the Go standard library and the JSON protocol. It does not import pvetui packages, so it can be copied into its own directory outside a pvetui checkout, built there, and installed as an ordinary package. It exercises global and node menu actions, an interactive `ui.prompt` request, a scoped `node.guests` host request, persistent settings in `data_dir`, a CLI namespace with an alias, subcommand alias, boolean flag, completion, and structured results.

From the example directory outside pvetui:

```sh
go build -o pvetui-plugin-greetings .
mkdir -p "${XDG_CONFIG_HOME:-$HOME/.config}/pvetui/plugins/greetings"
cp manifest.json pvetui-plugin-greetings "${XDG_CONFIG_HOME:-$HOME/.config}/pvetui/plugins/greetings/"
```

Add `greetings` to `plugins.enabled` and restart pvetui. In the TUI, **Global Actions → Compose greeting** prompts for a name, **Greeting template** saves a new `%s` template, and **Count node guests** in a node menu requests the node inventory. From the CLI, `pvetui plugin run greetings compose --set name=Ada` avoids prompting, and the manifest registers:

- `pvetui greetings show NAME [--shout]` and its aliases `pvetui greet show NAME` / `pvetui greet get NAME`.
- `pvetui greetings template TEMPLATE`, which saves the template used by later greetings.

Shell completion for `pvetui greetings show` asks the executable for candidates. Verify with `pvetui __complete greetings show Gr`. The sample stores `settings.json` under `plugin-data/greetings/` with `0600` file permissions. Restart any open TUI after installing or updating the executable. The sample is a reference implementation, not a request to add a Go SDK: a plugin in another repository or language can implement the same frames with any JSON library. A Python standard-library example is also available at [examples/plugin-python-greetings](../examples/plugin-python-greetings/).

## Manifest reference

Manifests use one JSON object up to 64 KiB. Unknown fields are rejected. Package, action, and field IDs match `^[a-z][a-z0-9]*(-[a-z0-9]+)*$`. The package ID matches the directory name. Action IDs must be unique within a package.

| Action field | Meaning |
| --- | --- |
| `id`, `label` | Required action identifier and menu label |
| `scope` | Required. `global`, `node`, or `guest` places the action in the corresponding menu and controls its CLI target |
| `shortcut` | Optional case-sensitive ASCII letter other than lowercase `h`. Existing menu entries take precedence on conflicts |
| `fields` | Optional list of up to 20 text inputs with unique `id`, a `label`, and optional `required` or `cli_only`. A CLI-only input must be optional |
| `host_operations` | Optional list of host operations the action may request. Operations include `node.guests`, `target.exec`, and `ui.prompt` |
| `legacy_profile_key` | Optional legacy YAML mapping to import from the selected connection profile |
| `local_tools` | Optional boolean that runs an action in the caller’s working directory with a restricted environment for invoking local tools |
| `cluster_inventory` | Optional boolean for a global table action to receive the active connection’s node and guest snapshot |
| `node_guests` | Optional boolean that supplies the node inventory directly in the first message |
| `guest_agent_status` | Optional boolean that augments node inventory with bounded, read-only QEMU agent checks |

Inventory options require node scope. Agent status requires either the inventory operation or direct node inventory. Each text value can be up to 4,096 bytes. The CLI accepts repeated `--set ID=VALUE` flags. Node actions take `--node NAME`. Guest actions take `--guest ID_OR_NAME` with optional node and type selectors. Use the existing pvetui profile options to disambiguate targets.

## Process and message lifecycle

pvetui starts one process per invocation in the installed package directory, with an intentionally restricted environment. It forwards `HOME` and `USERPROFILE` when set so plugins can resolve user-configured home-relative paths. Use newline-delimited UTF-8 JSON and flush each outgoing message. Keep stdout dedicated to protocol messages. The host does not surface child stderr as action output.

1. Read the initial host request. It contains `protocol_version`, `action`, `data_dir`, and an `input` object. The absolute `data_dir` is the package’s persistent directory under `plugin-data/<id>` beside the plugins directory. The plugin creates it as needed and owns its contents. Input can include `source_profile`, `node`, `guest`, `guests`, and `values` according to the selected target and manifest.
2. Optionally send progress such as `{"type":"progress","message":"Reading inventory"}`. The TUI displays this during the run. The CLI writes it to stderr.
3. To retrieve granted node inventory, send `{"type":"host_request","id":"inventory","operation":"node.guests"}` and read the next host message. It contains `type: "host_response"`, the same `id`, and either a `result` array or an `error` string. The operation is bound to the selected node and profile. Request IDs are nonempty and at most 128 bytes.
4. Send either a bare table as shown above or `{"type":"result","result":{...}}` and exit successfully. The host closes stdin upon receiving the result. A plugin can report failure with `{"type":"error","message":"Description"}`. Output after the terminal result, malformed frames, missing results, and unsuccessful process exits fail the action.

Command Runner supplies its catalog and validates templates inside the plugin.
Its picker sends `choices` and optional `descriptions` keyed by choice value.
It requests one `target.exec` operation with the resulting command. The host
resolves the target and credentials and returns the exit status and captured
output. Command Runner owns saved-command storage. It supplies the picker
labels and delete actions and offers a save action after a successful custom run.

From a [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins) checkout, build [Command Runner](https://github.com/devnullvoid/pvetui-plugins/tree/main/cmd/pvetui-command-runner) with `go build -o pvetui-plugin-command-runner ./cmd/pvetui-command-runner` and install it with its manifest under `plugins/command-runner`. Use `pvetui-plugin-command-runner.exe` on Windows. The existing `command-runner` setting enables the plugin after installation.

From the TUI, choose **Run Command** on a node or guest and select an approved command. The picker shows the target and command descriptions. It restores your selected command when you return from a result. Templates open a second prompt for the parameter. Use Back or Escape from the parameter form, or dismiss the result, to return to the picker. From the CLI, use `pvetui plugin run command-runner run-node --node NODE --set command=uptime` or `pvetui plugin run command-runner run-guest --guest NAME --set command=uptime` for a target whose catalog includes uptime. Use `--set parameter=VALUE` when the template includes a placeholder. Select **Custom Command…** and enter a single command line to run it on the selected target. In the CLI, use `--set command=custom --set custom-command=LINE`. Command Runner uses the custom text entered in the picker or supplied on the CLI. Custom commands run with the same target permissions as approved commands. After a successful TUI custom run, press `w` to save the exact command for the same target type. Saved commands appear below **Custom Command…** and persist between runs. Highlight a saved command and press **Delete**, then confirm to remove it from storage. The private command files live under `plugin-data/command-runner/` beside the plugins directory. Command lines are stored as text. Keep secrets out of commands you save. Escape cancels the local wait. A command already accepted by a remote target may finish there.

Guest inventory includes `id`, `name`, `type`, `status`, and available values such as `template`, `cpu` (fraction), `mem` and `max_mem` (bytes), `uptime` (seconds), `ip`, and `tags`. When requested and available, `agent_status` is `running`, `enabled`, `disabled`, or `unknown`. LXC entries omit agent status.

The executable has at most 30 seconds, and callers may impose a shorter deadline. Escape cancels an active TUI run. The initial message must fit within 4 MiB. Plugin output and host replies share a separate 4 MiB session budget, with at most 1,024 plugin frames.

To migrate old profile settings, declare `legacy_profile_key` using a
lowercase YAML key of up to 64 letters, digits, or underscores, starting with a
letter. Only mappings outside pvetui’s built-in profile schema are eligible.
The host sends that mapping as YAML text, keyed by profile name in
`input.legacy_profiles`. A TUI action can receive the resolved profile and
the profiles it requested with `profiles: true`. A registered CLI command
with a resolved target receives only that profile’s mapping in
`input.target.legacy_profile`. Use existing settings in `data_dir` when
present. The plugin owns validation, import, and updates.

### Persistent storage

`data_dir` in the initial request is the package’s per-user persistent
directory: `plugin-data/<id>` beside the plugins directory. It is based on the
default pvetui configuration directory regardless of the configuration file
passed with `--config`. The plugin owns the directory contents and creates it
when needed; use `0700` for the directory and `0600` for files that contain
private values. Removing or updating the package directory leaves `data_dir`
intact. The host stores encrypted legacy-setting snapshots under
`legacy-settings/` inside it when `settings.legacy` is used. Keep secrets out
of progress messages, result tables, and diagnostics; the host does not
redact values stored by the plugin.

### Migrating package settings

A table action can declare `settings.legacy` in `host_operations` to
import a former `plugins.<package-id>` mapping. The request takes no
arguments and returns a YAML string, or an empty string when the config file
has no legacy settings for that package. The manifest may declare
`legacy_setting_secrets` with dot-separated field paths such as
`["default_password", "bootstrap.password"]`. pvetui opens legacy age
values for those fields using the selected configuration’s age identity.
The host already handles SOPS decryption when it loads a configuration.

On first import, pvetui stores the mapping as an encrypted snapshot under
`legacy-settings/` in the requesting package’s `data_dir`. It reads that
snapshot on subsequent runs with the same config path. Other packages and
other config paths have separate snapshots. The protocol response carries
the decoded settings. Treat them as secrets and keep them out of progress
messages and diagnostics. Plugins can layer their own stored settings on
top without rewriting the legacy mapping or copying credentials to
plaintext files.

### Local tools

An action with `local_tools: true` inherits the caller’s working directory
and a small environment for binary lookup, home and temporary directories,
locale, terminal type, and the SSH agent socket. pvetui allows up to 30 minutes
for these actions. After prompts finish, an executable can wait for EOF on
stdin to cancel its subprocesses and clean up. pvetui gives it up to three
seconds before force terminating it. Plugins may also report
`"failed": true` in a result table to preserve output and return a nonzero
CLI status.

A global table action with `local_tools: true` can declare
`profile.connection` in `host_operations` to read the effective Proxmox
connection. A `host_request` for that operation returns `address`, `user`,
`realm`, and optional `token_id` and `insecure` fields. Setting
`include_credentials: true` on the request also returns either
`token_secret` or `password` for that connection. The operation has no
profile selector. Only request credentials for a tool that will use them
with the same server and identity. Keep credentials out of progress,
results, and exported files.

A table action with `local_tools: true` can also declare `local.terminal`.
Send a `host_request` with a `terminal` object containing `executable`,
optional `args` and `env`, and `timeout_ms` between 1 and 1,800,000.
pvetui starts the program directly in the caller’s directory and attaches
terminal input and output. The CLI requires a TTY on stdin and sends tool
output to stderr. The TUI suspends until the tool exits and the user returns.
Each invocation can request one terminal or target command. The reply
contains `exit_code` and an optional `failure` message. Ctrl+C interrupts
the foreground run. The terminal operation forwards program output directly
and does not retain it in the plugin result.

### Inventory script execution

A global table action declaring `cluster_inventory: true` and
`local_tools: true` can request `inventory.script`. The request runs a POSIX shell script and includes an
`inventory_script` object with `script`, `targets` (up to 32),
`parallelism` (1–16), and `timeout_ms` (1–1,800,000). Each target uses
`source_profile` and `node` from the action snapshot, plus `guest_type` and
`guest_id` for a guest. The host resolves profile credentials and validates
the entire batch before execution. Nodes use SSH, containers use `pct exec`,
and QEMU guests use the guest agent. Set `guest_ssh: true` to use guest SSH
addresses from the snapshot. Set `elevated: true` to use noninteractive sudo
for non-root SSH users.

The result contains one entry per target, in request order, with
`transport`, optional `output` and `error`, and `unsupported: true` when a
guest agent was unavailable before execution. Output is bounded to 16 KiB
per target. Keep script contents and sensitive output out of result tables
and diagnostics. Cancellation stops the host from waiting and prevents
queued targets from starting. A remote command already dispatched may finish.

### Cluster inventory

A global table action with `cluster_inventory: true` receives a read-only
snapshot in `input.inventory`. It contains `nodes`, `guests`,
`node_ssh_user`, and `guest_ssh_user`. Node entries include `name`,
`online`, and available `ip` and `source_profile`. Guest entries use the
existing guest projection and also include `node` and available
`source_profile`. Keep the source profile with resource identifiers in
aggregate connections. The TUI supplies the current application snapshot.
The CLI loads inventory for the current connection. A TUI snapshot can also
include `selected_node` or `selected_guest`. API and SSH secrets are
excluded from this snapshot.

[The Ansible Toolkit executable](https://github.com/devnullvoid/pvetui-plugins/tree/main/cmd/pvetui-ansible) uses this capability
to generate static inventory. In a development installation, use
`pvetui plugin run ansible toolkit --set mode=preview` or pass
`--set mode=save --set path=/absolute/inventory.yml` to export it. The
executable defaults to compact YAML. It reads `settings.yml` in its
`data_dir` for optional settings such as `inventory_format` (`yaml` or
`ini`), `inventory_style` (`compact` or `expanded`), and `default_user`.
The same action accepts `--set mode=ping`, `--set mode=adhoc --set module=NAME`,
or `--set mode=playbook --set playbook=PATH`. Use `--set limit=PATTERN` or
`--set scope=nodes` or `guests` to narrow the run. Optional values include
`timeout`, `extra-args`, `module-args`, and `check=true` for playbooks.
The plugin streams command output and returns the captured result.
Set `inventory_source: community_proxmox` in the plugin’s settings or
pass `--set inventory-source=community_proxmox` for one invocation. Preview
resolves the inventory with `ansible-inventory --list`. Export writes the
source YAML and leaves active profile passwords and token secrets out of
the file. Explicit endpoint and identity overrides use credentials from the
plugin’s settings, if supplied. In the TUI, the plugin’s General Settings
form edits the inventory source, format, style, default user, key file, and
default limit in its own settings file. The Ask SSH Password and Ask Become
Password settings open the terminal automatically, as do supported password
and vault prompt flags. Use `--set terminal=true` for other interactive
playbooks or ad hoc commands. Noninteractive runs continue to stream captured
output. Open **SSH Setup Guide** in the toolkit or use `--set mode=setup-guide`.
The external toolkit imports the existing `plugins.ansible` mapping on
first use. Plugin-owned entries in `settings.yml` take precedence over imported
values. A bootstrap mapping can override individual bootstrap fields. Inventory preview masks the configured
default password. Export retains inventory variables needed by Ansible,
including a configured guest password.
The external editor encrypts saved passwords, environment variables, inventory
variables, and extra arguments using an age identity under the plugin’s data
directory. Leave a new password blank to keep the current value or select
the matching clear option. Leave the environment editor blank to keep the
current mapping. Enter `{}` to clear it.
The external toolkit’s **Bootstrap Access** action offers direct execution
and a generated Ansible playbook. Enable it in **Bootstrap Settings** and
use the `pvetui` inventory source. The TUI asks for confirmation before
applying changes. Use `--set mode=bootstrap-direct` for direct execution or
`--set mode=bootstrap` for a playbook. Both CLI modes default to dry run.
Pass `--set check=false` to apply changes. Direct bootstrap can fall back
to guest SSH during dry run. During apply it only attempts fallback when
the guest agent is unavailable before execution, which avoids replaying a
possibly partial change.
Install and enable the `ansible` package to open **Ansible Toolkit** with `A` in Global Actions.

## Community Scripts reference plugin

From a [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins) checkout, build the Community Scripts plugin with `go build -o pvetui-plugin-community-scripts ./cmd/pvetui-community-scripts`. Install the executable and manifest in `plugins/community-scripts` under the default pvetui configuration directory and enable that ID. Add the `.exe` suffix on Windows.

Open **Install Community Script** from the node or LXC context menu with `i`. The selector supports categories, live filtering by name or reference, and explicit path inspection. Press Esc from details to return to the filtered list, then Esc again to return to categories. LXC targets only show addon scripts. Fallback catalog results retain their exact repository paths. From script details, press Enter to select **Install**. Press Tab to focus and scroll the preview, then Tab again to return to the actions. The preview identifies the target and shows the redacted settings applied by **Install with profile defaults**. The defaults action appears when a compatible node installer has usable profile defaults. The TUI verifies the exact upstream file and hands the terminal to SSH. The existing `community-scripts` CLI commands and `scripts` alias use the installed plugin for search, details, installer resolution, command previews, and slug completion. The host resolves targets and handles SSH execution and inventory. The CLI requires the installed Community Scripts package.

The **Community Scripts Defaults** global action (`d`) and the CLI and TUI installers read settings from `plugin-data/community-scripts/profiles` inside the configuration directory. Existing profile defaults are copied on first use. Subsequent edits and resets are saved to the plugin store.

Actions with guest scope may declare `guest_type` as `lxc` or `qemu`. The host filters context menu entries and checks the resolved CLI target against this constraint.

## Interactive input

An action that declares `ui.prompt` can request values from the TUI during the session. A request has the form `{"type":"host_request","id":"choose","operation":"ui.prompt","field":"command"}`. The field must appear in the manifest and must be available to the TUI. Optional `choices` displays a picker. A request without choices displays a text field. Set `allow_back: true` to make Esc return an empty string and clear the field. Text forms also offer a Back button and a separate Cancel button. Optional `filter: true` enables a live filter for the picker and raises the choice limit from 256 to 2,048. Optional `preview` shows up to 32 KiB of scrollable plain text and requires `allow_back: true` and can include choices beneath the preview. The plugin may reissue a picker after a preview to restore the selected item and filter for that field in the current session. The response carries a string value, which pvetui records before processing subsequent host requests. Without `allow_back`, Escape cancels the TUI session.

A picker may provide `labels` and one-character ASCII `shortcuts`, keyed by
choice value. To offer deletion on a choice, add it to `delete_actions` with
a value such as `{"action":"remove-preset","values":{"id":"daily"}}`.
The TUI invokes that action after Delete and confirmation, then removes the
choice from the current picker on success. Rebuild choices from storage when
prompting again.

An output table with `output_view: true` may include a `save` object in the
same format. Pressing `w` invokes the action. In both cases the action must
be declared in the same package with `scope: "global"`,
`structured_result: true`, and no host operations or profile access. The
host passes `input.values` and the package’s usual `data_dir` in a fresh
process. Return `{"type":"result","result":true}` to acknowledge success.

CLI invocations supply values with `--set` and receive an error if a plugin tries to open a prompt. The executable should check the initial input and skip prompts for fields the caller already supplied. Prompt-enabled invocations can wait up to five minutes in the TUI.

A form field with `checkbox: true` uses a checkbox and exchanges `"true"` or `"false"` as a string. A dropdown may declare `fill_field` with the ID of a plain text field and `fill_values` with a map from choices to replacement text. A user selection updates the text field, which stays editable. A dropdown may also declare `submit_choice` to return all current values as soon as the user selects that choice. The plugin can use this to open a separate picker, then send the form again with the updated values.

A table with `repeat_on_close: true` can also supply `repeat_fields` naming action fields to carry forward. The next invocation receives the last values for those fields through `input.values`. Use this for workflows that reopen their forms from results.

## Result tables

A table has 1–32 column labels and a `rows` array of up to 10,000 rows. Each row consists of strings and must contain one cell per column. Use `[]` for an empty table. Optional fields:

| Field | Meaning |
| --- | --- |
| `title` | Title of the report |
| `column_styles` | One style per column. Supported values are empty, `primary`, `secondary`, `info`, `status`, `usage`, `uptime`, `agent`, and `memory` |
| `toggle` | An exact-match TUI filter described by zero-based `column`, `value`, `label`, and optional `default_on` |
| `sort_keys` | TUI sort shortcuts with zero-based `column`, lowercase `key`, and optional `descending` and `default`. Either letter case activates the shortcut. Keys are unique. Only one may be the default. The host reserves `a`, `s`, `r`, and `g`. Unassigned `q` closes the table |
| `total_columns` | Zero-based usage and memory columns to total across the rows visible in the TUI |
| `output_view` | Display the result in a scrollable TUI text view |
| `repeat_on_close` | For a prompt-enabled action, restart the TUI action when the result is dismissed. This opens a fresh picker in Command Runner |
| `row_guests` | One entry per row, either null or an object with `id` and `type`. References must identify non-template guests within the invocation's inventory |

Use raw numeric strings for sortable numeric cells. The `uptime` style formats raw seconds for human-readable output. The `usage` style takes a percentage from 0 to 100. A `memory` cell contains `used/total` in bytes and sorts by utilization. The CLI JSON output retains the raw table and metadata. In the TUI, users can filter and sort locally. Enter on a guest-linked row selects that guest when it is visible in pvetui.

## Host operations and limits

Host operations are granted only when declared in the action’s `host_operations` list and the action has the required scope and manifest options. Undeclared or invalid combinations fail manifest discovery. Every request is scoped to the invocation’s resolved profile and target; a plugin cannot substitute another target or read API credentials outside the explicitly granted operations.

| Operation | Scope and declaration | Limits |
| --- | --- | --- |
| `node.guests` | Node action; also `node_guests: true` delivers the inventory in the initial message | Read-only guest projection for the selected node and profile; optional `guest_agent_status` bounded QEMU checks |
| `target.exec` | Node or guest action | One command per action; host resolves SSH or guest agent; no replacement target or credentials; bounded output |
| `target.terminal` | Node or LXC guest action | One interactive command; TUI suspends; CLI requires terminal stdin; output goes to stderr |
| `ui.prompt` | Action with declared fields; TUI only | Fields must be declared; CLI requires `--set` values and fails if a prompt is attempted; up to five minutes |
| `settings.legacy` | Table action | Imported per configuration path into an encrypted snapshot; only declared secret paths are decrypted |
| `settings.protect` | Table action | Encrypts one plugin-owned settings value with the plugin's `data_dir/keys` age identity; value and result limited to 64 KiB; existing `age1:` values remain readable |
| `settings.unprotect` | Table action | Decrypts one plugin-owned settings value with the plugin's `data_dir/keys` age identity; value and result limited to 64 KiB; secrets are never logged |
| `cache.get` | Any action | Reads a JSON value from the cache namespace derived from the plugin ID; key at most 256 safe bytes; returns `{found, value}` |
| `cache.set` | Any action | Writes a JSON value up to 1 MiB with optional `ttl_ms` (0–30 days) to the plugin's cache namespace; returns `true` |
| `cache.delete` / `cache.clear` | Any action | Deletes one key or clears the plugin's cache namespace; returns `true`; `cache.clear` needs no key |
| `log.write` | Any action | Writes a message up to 4 KiB to the unified pvetui log at `debug`, `info`, `warn`, or `error` level; returns `true` |
| `profile.connection` | Global table action with `local_tools: true` | Effective connection fields; credentials only when `include_credentials: true` |
| `local.terminal` | Table action with `local_tools: true` | One terminal or target command per invocation; TUI suspends; CLI requires terminal stdin; timeout 1–1,800,000 ms |
| `inventory.script` | Global table action with `cluster_inventory: true` and `local_tools: true` | Up to 32 targets, parallelism 1–16, bounded output per target; host resolves credentials and transport |
| `cli.ssh` | Global structured-result CLI action | One streamed SSH invocation; target is host-resolved and constrained to the command’s `target_guest_type` |
| `stack_installers` | Structured global action mapped by source | One enabled provider per source; preflight/apply metadata stays opaque; host keeps validation and adoption |

Shared host services replace the host utilities the original Go plugins imported directly. A `settings.protect` request sends `"value"` and receives an encrypted string; `settings.unprotect` sends the protected string and receives plaintext. A `cache.get` request sends `"key"`; `cache.set` sends `"key"`, `"value"`, and optional `"ttl_ms"`; `cache.delete` sends `"key"`. `log.write` sends `"level"` and `"message"`. Plugin-local concerns such as home-path expansion and VM type/status strings are implemented in the plugin rather than through host calls. See the [protocol schema](schemas/plugin-protocol-v1.schema.json) for all request and result fields.

For `local_tools: true`, the process has the caller’s working directory and a small allowlist environment (binary lookup, home and temporary directories, locale, terminal type, and SSH agent socket). Other environment variables are not inherited. The initial message must fit within 4 MiB; plugin output and host replies share a separate 4 MiB session budget with at most 1,024 plugin frames. Default execution allows 30 seconds; prompt-enabled actions can wait five minutes, and local-tool actions can wait 30 minutes, with shorter caller deadlines respected. Escape cancels an active TUI run; cancellation stops waiting and the host cleans up the process. A command already sent to a remote target may finish there.

## Compatibility and failures

- Protocol 1 is experimental ahead of the public rollout. Manifests require `protocol_version: 1`, reject unknown fields, and are limited to 64 KiB. The manifest ID must match the package directory name; action IDs must be unique; field and action definitions must remain unchanged after discovery.
- Invalid IDs, scopes, shortcuts, host-operation combinations, or option dependencies fail discovery without blocking pvetui startup or other packages. A disabled package is never launched. An enabled package with an unavailable or incomplete directory is reported and skipped.
- Plugin actions must emit exactly one terminal result (or a bare table) and exit successfully. A `{"type":"error","message":"..."}` frame, malformed or oversized frames, output after the result, a missing result, nonzero exit status, or timeout fails the action. The host does not surface child stderr as action output.
- `host_response` errors, denied operations, unavailable prompts, invalid values, or disconnected CLI targets fail the action while keeping the plugin process isolated. A plugin can report failure with an error frame or by setting `"failed": true` on a result table to preserve displayed output while returning a nonzero CLI status; the latter is useful after receiving a failed host command result.
- Table output must contain 1–32 columns and at most 10,000 rows with one string per column. `row_guests` must reference non-template guests from the invocation’s scoped inventory. Plain text is stripped of terminal control characters before display.
- Registry releases declare `min_pvetui` inclusively and optional `before_pvetui` exclusively. A pvetui build with version `dev` is not usable for registry compatibility selection; rebuild with a semantic version. Package installation validates archive digests, ZIP layout, manifest identity, and native executable headers for the declared platform before activation. Plugins outside the host’s declared platforms fail installation rather than being launched.

## Trust and testing

Install native plugins from sources you trust. They execute with the current user's privileges. The restricted environment and scoped host operations do not sandbox the process. pvetui passes projected data rather than API credentials through the protocol. Plugin fields and output are intended for ordinary display data.

Test discovery and invocation separately. Exercise successful and empty tables, disabled packages, unavailable host operations, nonzero exits, cancellation, and profile routing. Verify TUI and CLI behavior on the platforms you publish artifacts for. Cross-compilation checks portability at build time. Native tests verify launch, paths, timeouts, and cancellation.


Community Scripts verifies the exact installer URL and builds the command in
its executable after the user confirms the install. It uses `target.terminal`
to reach the selected node or LXC. The host supplies the scoped SSH username and
configuration directory, and retains the terminal, credentials, and inventory
refresh. The plugin reads and saves its own per-profile defaults using that
directory. Its manifest requests the legacy profile mapping for migration.


Actions marked `structured_result: true` return typed data through a `result` frame. A manifest can register them as [CLI commands](#manifest-cli-commands) or stack installer providers. These actions are hidden from TUI menus and `pvetui plugin run`. Community Scripts uses them for catalog search, inspection, installer resolution, command previews, and completion.


An action with `profiles: true` receives a sorted list of connection profile names in `input.profiles`. For a global action, `input.source_profile` carries the active profile name. A prompt may supply `selected` as its initial picker choice. A prompt may also supply a `title` and a `form` of up to 20 fields, each with an `id`, `label`, and initial `value`. Use `choices` for a drop-down, `multiline: true` for a text area, or `password: true` for masked input with an empty initial value. Each field accepts up to 4,096 bytes, and the JSON response for the form can be up to 64 KiB. The submitted prompt result is a JSON string containing a map of field IDs to values. With `allow_back`, Esc returns an empty string.

Plugin actions appear above **Help**, **About**, and **Quit**. A manifest may request a menu `shortcut`. The host suppresses shortcuts already assigned in the menu and reserves built-in and navigation keys so conflicting actions remain selectable with the arrow keys.

The guest **Community Scripts** menu offers **Update** for running LXCs tagged `community-script` or `community-scripts`. After confirmation, the host runs the container's own `/usr/bin/update` using an interactive SSH terminal. Upstream controls the update prompts and result. [Community Scripts update documentation](https://community-scripts.org/docs/misc/updates)


### Building and installing local packages

From a [pvetui-plugins](https://github.com/devnullvoid/pvetui-plugins) source checkout, run `make build-plugins` to build package directories under `bin/plugins/<GOOS>-<GOARCH>` and `make install-plugins` to build and copy the packages into the platform's plugin directory. Use `PLUGIN_DIR=/path/to/plugins` to stage them elsewhere. Enable packages separately in `plugins.enabled`.

Run `make package-plugins` with Info-ZIP `zip` installed to build a first-party bundle and one ZIP per plugin under `dist/plugins/`. For a different target, set `GOOS` and `GOARCH` as in `make package-plugins GOOS=windows GOARCH=amd64`. Each ZIP contains one or more plugin ID directories. A package may also include `LICENSE` and `THIRD_PARTY_LICENSES.md`. Use the verified install commands below for ZIP packages.

`make release-plugins VERSION=<version>` in the `pvetui-plugins` repository stages the full release matrix — one offline bundle and four single-plugin ZIPs for each of nine targets — under `bin/release-plugins/<version>`. Its release workflow checks out a pinned `pvetui-plugins` commit, runs tests and this target, verifies archive contents and embedded plugin revision/platform with `scripts/verify-plugin-release.py`, writes `checksums_<version>.txt` and `release-metadata.json`, and publishes them with the ZIPs. The pvetui host release and its checksum file exclude plugin ZIPs. The `linux-arm` ZIP targets ARMv6 and also runs with the ARMv7 host build.

To install a single-plugin ZIP using pvetui, obtain its SHA-256 digest from the publisher through a trusted source. Use `pvetui plugin install ID --file PACKAGE.zip --sha256 DIGEST`. The installer checks the digest and validates the manifest and native executable header. Installation requires a new package ID in the plugin directory. Enable it in `plugins.enabled` and restart any open TUI session to load it. `pvetui plugin remove ID` removes the installed package directory and preserves its plugin data and existing enablement setting.

For a first-party bundle, use `pvetui plugin install-bundle BUNDLE.zip --sha256 DIGEST`. Use the digest for the platform bundle from the matching `checksums_<version>.txt` in the [pvetui-plugins release](https://github.com/devnullvoid/pvetui-plugins/releases). The installer verifies the complete ZIP and stages every package before activation. If any ID is already installed, install the missing plugins from their individual ZIPs. Enablement and saved plugin data remain in the existing configuration and data directories.

### Registry index

Point `--registry`, `PVETUI_PLUGIN_REGISTRY`, or `plugins.registry` in the config file at a trusted HTTPS index; otherwise pvetui uses the official registry at `https://raw.githubusercontent.com/devnullvoid/pvetui-plugin-registry/main/index.json`. Run `pvetui plugin search [QUERY]` to see compatible stable releases for your pvetui version and platform. `pvetui plugin install ID` shows the selected version, publisher, source, and compatibility bounds. Add `--yes` to download and install the package. Use `--version VERSION` to select a specific release, including a prerelease. Registry downloads are checked using the same SHA-256 and package validation as local ZIPs. Registry entries vouch for the archive digest. Installed executables run with your privileges.

At startup, if `plugins.enabled` lists a package that is not installed, pvetui attempts to install it from the configured registry after verifying its archive digest and package metadata. Failures are reported as warnings on stderr and do not block startup; disabled or unknown IDs are never installed and existing packages are not overwritten. Set `plugins.auto_install: false` to disable this behavior. A prerelease host may select a compatible prerelease plugin when no compatible stable release exists. During development, `PVETUI_PLUGIN_REGISTRY` and `plugins.registry` override the official index.

Use `pvetui plugin update ID --yes` to install a newer compatible release from the original registry and repository. You can pin the new release with `--version VERSION`. Registry installs record their origin and version in the package directory. For a package installed from a ZIP or an earlier development build that lacks this record, remove the package and reinstall it from the registry. Its settings and data carry over.

Updates verify and stage the new package before moving the installed directory. If activation fails, pvetui restores the previous directory. If the process is interrupted during the directory swap, the next package mutation can recover the backup. Restart any open TUI session after an update to refresh its plugin menus.

In the TUI, open **Global Actions → Manage Plugins**. **Browse Registry** accepts an HTTPS index URL and a search term. Set `PVETUI_PLUGIN_REGISTRY` to prefill the URL. Select a result to review its publisher, source, and compatibility before installing or updating. **Installed Plugins** lists installed packages and offers update and removal actions. Use **Enable or Disable Plugins** to change which packages load on startup, then restart pvetui to apply those choices.

The index is a public JSON document. Releases use full semantic versions. `min_pvetui` is inclusive and the optional `before_pvetui` is exclusive. Artifact keys use Go's `GOOS-GOARCH` pairs, such as `darwin-arm64`. Each artifact URL points to a single-plugin ZIP. Redirects must also use HTTPS. A pvetui binary built as unversioned `dev` needs to be rebuilt with a semantic version for compatibility selection.

```json
{
  "schema_version": 1,
  "plugins": [{
    "id": "hello",
    "name": "Hello",
    "publisher": "example",
    "repository": "https://github.com/example/hello",
    "description": "Show a greeting",
    "releases": [{
      "version": "1.0.0",
      "min_pvetui": "1.5.0",
      "before_pvetui": "2.0.0",
      "artifacts": {
        "linux-amd64": {
          "url": "https://github.com/example/hello/releases/download/v1.0.0/hello-linux-amd64.zip",
          "sha256": "0000000000000000000000000000000000000000000000000000000000000000"
        }
      }
    }]
  }]
}
```

Replace the example digest with the release archive's SHA-256. Publish an artifact entry for each platform you build and test. The official registry is the default for registry commands and auto-install; use an explicit registry override for development or private staging.

Each plugin entry's `repository` is its public source repository. Release archive URLs must point to GitHub release assets in that repository. When a publisher hosts archives in a separate release repository, the entry may declare `release_repository` with a public github.com repository URL whose GitHub owner matches the source repository. Every artifact URL must then point to a release ZIP in that declared repository. First-party entries use `repository: https://github.com/devnullvoid/pvetui-plugins` for both source and release assets; split source/release hosting with `release_repository` remains available for other publishers. The declared source repository remains the package's origin in install and update receipts, so updates still require the original registry and source repository.

### Registry submission checks

Build and test your plugin for each platform you list. Create single-plugin ZIPs in the package layout above, upload them to a public GitHub release in the plugin's source repository, and submit the index entry in a registry pull request. Use the release asset's `browser_download_url` and the SHA-256 of the exact ZIP. Publishers with first-party or split release hosting may declare `release_repository` as described above; its owner must match the source repository owner. Registry maintainers should confirm the publisher's relationship to the source repository and any declared release repository, review changes to existing entries, and inspect the plugin's requested capabilities. See the [registry JSON schema](schemas/plugin-registry-v1.schema.json) and [GitHub release asset reference](https://docs.github.com/en/rest/releases/assets#get-a-release-asset).

From a trusted pvetui checkout, run `go run ./cmd/pvetui-registry-check /path/to/index.json`. The checker validates the index, downloads the public release ZIPs, and verifies their digests, directory contents, manifest IDs, protocol versions, and executable headers for the declared targets. It accepts release ZIP URLs in the listed GitHub source repository, or in the entry's declared same-owner `release_repository`, and restricts redirects to GitHub release asset storage. For unpublished artifacts, use `-assets /path/to/staging` before the index argument. Put each staged archive at `ID/VERSION/PLATFORM.zip` under that directory, with the same digest it will have in the release.

In registry CI, run the checker from a pinned trusted pvetui revision and pass the proposed index as data. Use read-only permissions and public asset URLs. Archive checks read package files and never execute the downloaded binaries. Platform behavior and source provenance still need reviewer verification.

### Target execution

A node or guest action can declare `target.exec` and send a host request with a single-line `command` string. The action may run one command against its resolved target. The host uses SSH for nodes and LXCs or the QEMU guest agent for QEMU guests. The response uses the command result rows (command, duration, exit code, and optional error and output rows). The plugin cannot supply a replacement target or obtain connection credentials through this operation. Request this capability only for actions that intentionally execute commands on managed systems.


A TUI or CLI action may also declare `target.terminal` for a node or LXC target. The TUI suspends its screen and attaches the terminal over SSH. The CLI requires terminal stdin and routes the terminal display to stderr, leaving stdout available for the action result. For an LXC, the command runs inside that container and the host supplies the container ID. The response is `true` on a zero exit status or an error otherwise. The action should present its confirmation before sending the request. For example, `pvetui plugin run community-scripts install-guest --guest 101 --set update=yes` runs the interactive updater for a tagged, running LXC.


### Manifest CLI commands

An installed, enabled package may declare a `cli` namespace with a `name`, optional `aliases`, a `summary`, and a list of `commands`. Each command declares its `name`, `summary`, positional `arguments`, and a structured global `action`. A command with `complete: true` receives completion requests containing the typed prefix. pvetui registers the declarations with Cobra and skips names that collide. The manifest can also declare subcommand aliases and local flags of type `string`, `strings` (repeatable), or `boolean`. Changed flag values are sent to the action as a map of string arrays.

This manifest registers `pvetui greetings show NAME` and the alias `pvetui greet show NAME`.

```json
{
  "protocol_version": 1,
  "id": "greetings",
  "name": "Greetings",
  "actions": [{
    "id": "lookup",
    "label": "Look up a greeting",
    "scope": "global",
    "structured_result": true
  }],
  "cli": {
    "name": "greetings",
    "aliases": ["greet"],
    "summary": "Look up greetings",
    "commands": [{
      "name": "show",
      "summary": "Show a greeting",
      "arguments": ["name"],
      "action": "lookup",
      "complete": true
    }]
  }
}
```

The `lookup` action receives `input.command` and `input.args`. For a regular invocation it can return `{"type":"result","result":{"columns":["Greeting"],"rows":[["Hello, Ada"]],"json":{"greeting":"Hello, Ada"}}}`. `columns` and `rows` supply table output, while `json` supplies machine-readable output.

For completion, `input.complete` is `true`, `input.args` contains the positionals already entered, and `input.prefix` is the partial value. Return `{"type":"result","result":{"candidates":["Ada","Grace\tShow Grace's greeting"]}}`. pvetui keeps candidates matching the prefix and passes the optional tab-separated description to the shell. Completion should be quick and avoid side effects.

Community Scripts declares the full command namespace, aliases, subcommands, and flags. The plugin handles `plan`. A command declaring `target_guest_type` receives a host-resolved node or running guest, the SSH username, and selected profile identity. The plugin also handles `install` and requests one streamed SSH invocation through `cli.ssh`. The host supplies the selected target, constrains guest requests to the selected LXC, and returns exit status and the guest inventory delta. Stack preflight asks the installed package to resolve installer references and keeps applying the host's LXC and adoption checks.

The Community Scripts catalog action distinguishes `plan` from `prepare`.
The former returns a display command with sensitive installer overrides
redacted. The latter builds the execution command for an already resolved
target. The host sends that command directly to its SSH runner and keeps it
out of plan output and host logs. CLI installs and stack provisioning use
`prepare`. Stack provisioning still verifies the VMID and pending ownership
tag and adopts the guest in pvetui.

A stack installer advertises a structured global action in
`stack_installers`, keyed by the stack manifest's source field. The current
source is `community_script`. The host requires exactly one enabled provider.
The action receives the source reference during preflight and returns opaque
metadata. To apply, the host sends that metadata, the SSH username, and
typed guest identity, storage and network settings, and user overrides back to
the same provider. The provider validates overrides and converts the guest
settings into installer-specific variables before returning an unattended SSH
command. A validation-only request checks user overrides during stack planning. The host checks VMID availability immediately before
execution and retains inventory refresh, validation, and guest adoption.

For standalone Community Scripts installs, the catalog action's `settings`
mode resolves CLI overrides, profile defaults, and the installer preset in the
plugin process. The host supplies installer flags, the resolved profile, and
the legacy defaults needed for migration. The host redacts effective values
before displaying them in CLI output.
