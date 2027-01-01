# Greetings example plugin

A standalone external plugin using only the Go standard library and the
manifest and newline-delimited JSON protocol. It does not import pvetui
packages or use the pvetui source tree.

It demonstrates:

- Global and node menu actions, including a `ui.prompt` request and a scoped
  `node.guests` host request.
- Persistent settings in the host-provided `data_dir` (`settings.json` created
  with `0600` permissions inside a `0700` directory).
- A manifest-declared CLI namespace with an alias, subcommand alias, boolean
  flag, positional arguments, and dynamic completion.
- Plugin-owned table and structured result frames, including an error frame.

Build and install into a pvetui configuration directory:

```sh
go build -o pvetui-plugin-greetings .
mkdir -p "${XDG_CONFIG_HOME:-$HOME/.config}/pvetui/plugins/greetings"
cp manifest.json pvetui-plugin-greetings "${XDG_CONFIG_HOME:-$HOME/.config}/pvetui/plugins/greetings/"
```

Enable `greetings` in `plugins.enabled` and restart pvetui. See the
[external plugin API guide](../../docs/EXTERNAL_PLUGIN_API.md) for the full
manifest and protocol reference.
