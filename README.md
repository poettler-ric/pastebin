# pastebin

Small command line tool that posts files or stdin as a GitHub gist and prints
the URL of the created gist.

## Installation

```
$ go install github.com/poettler-ric/pastebin@latest
```

Requires Go 1.26 or newer.

## Configuration

The tool needs a GitHub api token with the `gist` scope. It can be given on the
command line or in a config file `pastebin.<ext>` (any format
supported by [viper](https://github.com/spf13/viper), e.g. toml, yaml or json):

```toml
# ~/.config/pastebin/pastebin.toml
token = "ghp_..."
public = false
```

The file is searched in these directories, the first one containing a config
wins:

1. the user config directory: `$XDG_CONFIG_HOME/pastebin/` (usually
   `~/.config/pastebin/` on linux, `~/Library/Application Support/pastebin/` on
   macOS, `%AppData%\pastebin\` on windows)
2. `~/.pastebin/` (legacy location, still supported)

Command line flags take precedence over the config file.

## Usage

```
$ pastebin --help
Usage of pastebin:
  -p, --public         create public gist
  -t, --token string   github api token to use
```

Post one or more files (they must be in the current directory, the gist keeps
the file names):

```
$ pastebin main.go README.md
https://gist.github.com/...
```

Post stdin (stored as file `stdin` in the gist):

```
$ echo hello | pastebin
https://gist.github.com/...
```

Gists are secret unless `--public` is given.

## Tests

```
$ go test ./...
```

The tests cover the gist assembly (files, stdin, error cases). The call to the
GitHub api itself is not tested.
