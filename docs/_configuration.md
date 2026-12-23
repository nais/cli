# Configuration

The CLI uses values from the configuration file as defaults for matching flags.

## Configuration file location

| Platform | Default path |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/nais/config.yaml` or `~/.config/nais/config.yaml` if `XDG_CONFIG_HOME` is unset |
| macOS | `~/Library/Application Support/nais/config.yaml` |
| Windows | `%AppData%\nais\config.yaml` |

`nais defaults list` shows the path to the active file. The global `--config <path>` flag overrides the default path:

```sh
nais defaults list --config /path/to/config.yaml
```
