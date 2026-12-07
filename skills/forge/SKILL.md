---
name: forge
description: 'Use Forge to run, inspect, create, or update project tasks in forge.yaml. Use when asked to run project build, test, or maintenance steps, investigate Forge execution, or change a Forge configuration safely.'
---

# Forge

<EstablishScope>
1. Check that Forge is available and consult `forge --help` and relevant
   subcommand help for the installed version. Do not install tools without
   authorization.
2. Identify the intended working directory. Forge reads `forge.yaml` from the
   current directory, not from parent directories. Inspect the file and working
   tree before running or changing anything.
3. Before running steps, inspect their commands, referenced steps, pre/post
   hooks, environment, and side effects. Follow references recursively and
   confirm that the entire execution fits the user's requested scope and
   approval. Do not assume a step named "test" is read-only.
</EstablishScope>

<RunSteps>
- Forge validates the full configuration graph before execution, so an unrelated
  invalid step can block a requested step. Running steps also requires Git
  metadata from a repository with a commit.
- Steps run pre hooks, their command(s) or child steps, then post hooks. Consult
  help before changing hook or failure behavior. A failure can leave earlier
  side effects in place; there is no rollback.
- Commands run via the configured project shell (bash by default), with stdin
  inherited. Avoid operations requiring interactive input when it is unavailable.
  Forge substitutes built-in variables in commands and configured environment
  values; unknown variables remain unchanged. Step environment values override
  project values, which override inherited values.
- Use verbose output when command output is needed. Inspect the exit status and
  verify the resulting state; do not infer that no changes occurred from an error
  or blindly repeat a failed mutation.
- Built-in commands take precedence over a step of the same name when selected
  first, including `skills`. Check help and configuration before choosing a name.
</RunSteps>

<ChangeConfiguration>
- Before editing, inspect the existing configuration and preserve unrelated
  changes and comments. Follow the user's approval and destructive-action rules.
- Inspect the config schema in the installed Forge source or an existing working
  project configuration rather than inventing fields. Each step must select one
  action form; references must exist and the graph must not contain cycles.
- Use the installed config command help for initialization and formatting.
  Formatting rewrites the file in canonical order, so review the diff afterward.
  Verify the resulting configuration and run only checks the user authorized.
</ChangeConfiguration>

<UpdateProtocol>
If asked to change these conventions, propose the exact change and whether it is
required or conditional, then obtain confirmation before editing the source
skill. Update the versioned Forge source rather than an exported copy; exported
edits can be replaced by a later dump.
</UpdateProtocol>
