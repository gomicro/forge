# Agent Instructions

<Overview>
`forge` is a Go CLI for running named project steps configured in `forge.yaml`. It gives developers and automation a shared entry point for project build, test, and maintenance tasks.
</Overview>

<TechStack>
- Go 1.26 (CI target in `.github/workflows/build.yml`; `go.mod` declares Go 1.23.3).
- Cobra for CLI commands, Viper for persistent flag access, and `gopkg.in/yaml.v3` for configuration.
- `github.com/gomicro/scribe` for structured output; `testify` for tests.
- Commands run through `bash -c`; GoReleaser builds release binaries and the `ghcr.io` image.
</TechStack>

<BuildValidate>
```sh
go fmt ./...
```

```sh
go vet ./...
```

```sh
go build ./...
```

```sh
go test ./...
```

```sh
golangci-lint run
```
</BuildValidate>

<RepositoryLayout>
- `cmd/` — Cobra CLI wiring, configuration commands, completion, and version.
- `confile/` — `forge.yaml` parsing, validation, formatting, and step execution.
- `vars/` — template variable storage and substitution.
- `vendor/` — vendored Go dependencies; update through `go mod vendor`, never by hand.
</RepositoryLayout>

<ArchitectureNotes>
- Forge reads only `./forge.yaml`. `confile.Parse` parses and validates it; `ResolveVars` separately reads Git metadata for built-in variables.
- Parsing requires a `project` block and validates the full step graph before execution, reporting invalid actions, undefined references, and cycles.
- A step runs `pre` hooks, exactly one of `steps`, `cmds`, or `cmd`, then `post` hooks. Hook-skip flags affect named steps; nested hooks are skipped only with `--recursive`.
- Commands and configured environment values pass through `vars.Vars.Process`; unknown variables remain unchanged. Child environment precedence is step, project, then inherited process environment. Inherited values are not templated.
- Each child receives the caller's context and shared run options. Runtime behavior in `confile/` does not read Viper globals.
- Verbose mode streams command output through `scribe`; quiet mode discards stdout and writes stderr to stderr. Commands inherit stdin.
- `config fmt` preserves YAML comments and writes keys and steps in canonical order with spacing between blocks.
</ArchitectureNotes>

<KeyConventions>
- Keep CLI wiring in `cmd/` and configuration/runtime behavior in `confile/`.
- Emit step output through `scribe.Scriber`; never call `fmt.Print*` outside `cmd/`.
- Preserve step execution order, hook-skip propagation, and child environment precedence unless intentionally changing config semantics.
- Preserve built-in template variable names; existing project `forge.yaml` files depend on them.
- Add focused tests beside the changed package.
- Never edit `vendor/` directly; update dependencies in `go.mod` and run `go mod vendor`.
</KeyConventions>

<UpdateProtocol>
When a change or conversation reveals a durable repository fact or convention, propose the exact addition, update, or removal and classify it as a hard rule or guideline. Wait for explicit approval before editing this file, and remove stale guidance only within the approved scope.
</UpdateProtocol>

<KnownLandmines>
- Running steps requires a Git repository with at least one commit; parsing, configuration commands, and completion do not.
- Invalid configuration blocks every step from running.
- `config fmt` rewrites the config in canonical order; review the resulting diff when comments or layout are important.
</KnownLandmines>
