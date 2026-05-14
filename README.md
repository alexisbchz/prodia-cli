# prodia

[![CI](https://github.com/alexisbchz/prodia-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/alexisbchz/prodia-cli/actions/workflows/ci.yml)
[![Release](https://github.com/alexisbchz/prodia-cli/actions/workflows/release.yml/badge.svg)](https://github.com/alexisbchz/prodia-cli/actions/workflows/release.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](./LICENSE)

A friendly terminal client for [Prodia](https://prodia.com)'s v2 image-generation API.
Go port of the official [`prodia-js`](https://github.com/prodialabs/prodia-js) library, wrapped in a CLI built with [`urfave/cli/v3`](https://github.com/urfave/cli) and [Charm](https://charm.sh) (`huh`, `lipgloss`).

```
                     ___
   ___  _______  ___/ (_)__ _
  / _ \/ __/ _ \/ _  / / _ `/
 / .__/_/  \___/\_,_/_/\_,_/
/_/
```

## install

### with curl

```sh
curl -fsSL https://raw.githubusercontent.com/alexisbchz/prodia-cli/main/install.sh | sh
```

Downloads the right prebuilt binary for your platform from the latest GitHub release, verifies the SHA-256 against `checksums.txt`, drops it in `~/.prodia/bin`, and wires it onto your `PATH` (preferring a symlink in `~/.local/bin`, falling back to your shell profile). See [`install.sh`](./install.sh) for the script itself.

Environment knobs:

| variable            | effect                                                     |
| ------------------- | ---------------------------------------------------------- |
| `PRODIA_HOME`       | install root (default `~/.prodia`)                         |
| `PRODIA_VERSION`    | pin to a release tag (default `latest`)                    |
| `PRODIA_NO_SYMLINK` | skip the `~/.local/bin` symlink step                       |
| `PRODIA_NO_MODIFY`  | never touch shell profiles; print the export command instead |

### with Go

```sh
go install github.com/alexisbchz/prodia-cli@latest
```

…or from a checkout:

```sh
git clone https://github.com/alexisbchz/prodia-cli && cd prodia-cli
make build && ./bin/prodia --help
```

Requires **Go 1.26.3** or newer.

## quickstart

```sh
# 1. sign in (interactive; token is stored at $XDG_CONFIG_HOME/prodia/config.json with 0600 perms)
prodia auth login

# 2. generate, interactively
prodia generate

# …or non-interactively
prodia generate \
  --type inference.flux-fast.schnell.txt2img.v2 \
  --prompt "puppies in a cloud, 4k" \
  --steps 1 \
  --output puppies.jpg
```

## commands

| command                       | what it does                                                          |
| ----------------------------- | --------------------------------------------------------------------- |
| `prodia generate` (`gen`, `g`)| submit a job; interactive form when fields are missing                |
| `prodia auth login`           | save your v2 token (masked prompt)                                    |
| `prodia auth logout`          | delete the saved token                                                |
| `prodia auth whoami`          | show the masked token + where it came from (file or env)              |
| `prodia types` (`models`)     | list curated job types (also `--json`)                                |
| `prodia config show`          | print resolved config                                                 |
| `prodia config path`          | print the absolute config path                                        |
| `prodia config set-base-url`  | override the API base URL (advanced)                                  |

## `generate` flags

```
--type, -t              Prodia job type (see `prodia types`)
--prompt, -p            text prompt — pass "-" to read from stdin
--negative-prompt, -n   optional negative prompt
--steps, -s             inference steps (model-dependent)
--cfg-scale             classifier-free guidance scale
--seed                  random seed (for reproducibility)
--output, -o            output path; extension picks the format (.jpg .png .webp .mp4)
                        use "-" to write to stdout
--accept                force a specific Accept media type
--config                raw JSON config object, merged over flag-derived config
--input                 path to an input file (img2img / inpainting); may repeat
--max-retries           429 retry budget (default 10)
--max-errors            non-2xx error budget (default 1)
--yes, -y               require all flags, never prompt — good for scripts/CI
--open                  open the saved file in the OS viewer when done
```

### piping & scripting

```sh
echo "a neon city at dusk" | prodia generate --type inference.flux-fast.schnell.txt2img.v2 --prompt - -o city.jpg -y
prodia generate -t inference.flux-fast.schnell.txt2img.v2 -p "moss on stone" -o - > moss.jpg
```

### power-user config

The `--config` flag merges raw JSON over the flag-derived job config, so you can reach any model parameter that doesn't have a dedicated flag yet:

```sh
prodia generate \
  -t inference.flux.dev.txt2img.v1 \
  -p "an astronaut riding a horse" \
  --config '{"width": 1024, "height": 1024, "guidance": 3.5}'
```

## environment

| variable           | overrides                                              |
| ------------------ | ------------------------------------------------------ |
| `PRODIA_TOKEN`     | the saved token (env wins over the config file)        |
| `PRODIA_BASE_URL`  | the API base URL                                       |
| `PRODIA_NO_BANNER` | suppresses the ASCII banner on interactive commands    |

Get a v2 token from <https://app.prodia.com/api>. v2 currently requires a Pro+ or Enterprise subscription.

## library use

The `internal/prodia` package is a 1:1 port of the JS client. It's `internal/` because this repo is primarily a CLI — if you want it as a public library, open an issue.

## releases & CI

Two GitHub Actions workflows live in [`.github/workflows/`](./.github/workflows):

- **[`ci.yml`](./.github/workflows/ci.yml)** — on every push to `main` and every PR: `gofmt`, `go vet`, `shellcheck install.sh`, a native `go build` + `go test` matrix on **ubuntu / macOS / windows**, and a cross-compile dry-run (`make release`) that uploads the binaries as a build artifact you can grab from the run page.
- **[`release.yml`](./.github/workflows/release.yml)** — on a pushed tag matching `v*.*.*`: runs `make release VERSION=<tag>`, then publishes a GitHub Release with all five binaries + `checksums.txt` attached and auto-generated release notes. This is what the curl installer pulls from.

To cut a release:

```sh
make tag V=0.1.0   # validates, tags v0.1.0, pushes — fires the release workflow
```

The tag drives both the binary names and the `cmd.Version` baked into the build (via `-ldflags` in the Makefile), so `prodia --version` after install matches the tag.
