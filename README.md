# Forge

[![Build](https://github.com/gomicro/forge/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/gomicro/forge/actions/workflows/build.yml?query=branch%3Amain)
[![Go Reference](https://pkg.go.dev/badge/github.com/gomicro/forge.svg)](https://pkg.go.dev/github.com/gomicro/forge)
[![Release](https://img.shields.io/github/v/release/gomicro/forge)](https://github.com/gomicro/forge/releases/latest)
[![License](https://img.shields.io/github/license/gomicro/forge)](LICENSE.md)

Forge gives developers and automation a consistent way to run project build, test, and maintenance steps.

## Primary Use Case

Define common project tasks once in `forge.yaml` so developers and CI can run
the same named steps instead of maintaining separate commands.

## Usage

Run `forge --help` for CLI details. The [`forge.yaml`](./forge.yaml) in this
repository shows a working project configuration.

## Docker Image

The published `ghcr.io/gomicro/forge` image is built `FROM scratch` and contains
only the statically linked `forge` binary. Use it as a binary carrier in a
multi-stage Docker build with `COPY --from`; it does not include the `bash` or
`git` executables required to run project steps.

## License

See [LICENSE.md](./LICENSE.md) for more information.
