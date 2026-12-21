---
title: The catalog — two-layer tool config
type: reference
description: catalog.yaml is the published menu of what gavel-tools can lint per language; a consumer's gavel.yaml selects from it per project.
resource: https://github.com/gavelcode/gavel-tools/blob/main/lint/catalog.yaml
tags: [catalog, configuration, gavel.yaml]
---

# The catalog — two-layer tool config

Two layers keep *what a tool is* separate from *which tools a project runs*:

| Layer | File | Owned by | Answers |
|-------|------|----------|---------|
| 1 — the menu | `@gavel_tools//lint:catalog.yaml` | gavel-tools | what exists per language, and how to run it |
| 2 — the selection | a consumer's `gavel.yaml` | the consumer | which of those a project runs |

A consumer never redefines what a tool *is* — it only selects from the menu. The
guiding rule: **gavel cannot have a capability gavel-tools does not publish.**

## Layer 1 — the published menu

`catalog.yaml` lists, per language, every tool gavel-tools can run — for each: the
`aspect` that runs it, the `sarif_suffix` it emits, and (only when needed) its
`build_flags` and tool `binary` repo. It is the single source of truth, and its
own header comment documents every field, so this page shows only a taste rather
than copying it:

```yaml
languages:
  go:
    - name: golangci-lint
      aspect: go_golangci_lint_submission_aspect
      sarif_suffix: .golangci.sarif
      binary: golangci_lint_binary
  typescript:
    - name: eslint
      aspect: typescript_eslint_submission_aspect
      sarif_suffix: .eslint.sarif
  # java, python, rust …
```

Tools that apply to any project regardless of its languages (today: `nocomments`)
sit in a top-level `common` list of the same shape, which a consumer runs at most once
per project; the yaml header is the source of truth for how it differs.

A tool may also carry `variants`: an alternative aspect for consumers that build
with a different ruleset (today: Clippy for rules_rs, shipped by the separate
`gavel_tools_rust_rs` module so gavel-tools never imposes a ruleset). Every tool
names the Bazel `module` that publishes its aspect — one module per language —
so a consumer only depends on the languages it lints. The header
of `catalog.yaml` documents the fields.

> [!NOTE]
> The catalog can't drift from the aspects it names: `catalog_test`
> (`//lint:lint_test`) fails if any listed `aspect` is missing from
> its module's `defs.bzl` (the tool's `module`, default `gavel_tools`), or if an
> aspect ships without a catalog entry, or if a `binary` repo is not declared by
> the tool's own module. Variants are checked the same way.

## Layer 2 — the per-project selection

A consumer's `gavel.yaml` picks tools per language with a `tooling` map:

```yaml
projects:
  - name: payment-service
    tooling:
      java: [error-prone, spotbugs]   # a subset of the java menu
      typescript: [eslint, archtest]
```

> [!IMPORTANT]
> Selection is **explicit, never implicit**. A language with no tools listed is an
> error — not a silent "run everything" default; gavel refuses to guess. Listing a
> tool the catalog does not publish for that language is likewise an error.

## How a consumer loads it

The consumer reads `@gavel_tools//lint:catalog.yaml` through Bazel runfiles at
runtime; the `aspects_bzl` label in the file tells it where the aspects live under
whatever name it binds gavel-tools. In gavel this replaced hardcoded per-language
maps with a loader, so the menu is owned in exactly one place — here.

## Tool config files — the `//:gavel_lint_config` convention

Tools that accept a project-level config discover it by conventional filename.
The consumer exposes those files through a root filegroup, which every lint
aspect threads into its actions (cache-correct and sandbox-safe):

```python
filegroup(
    name = "gavel_lint_config",
    srcs = glob([".golangci.yml", "pmd-ruleset.xml", ".gavel/architecture.yml"], allow_empty = True),
    visibility = ["//visibility:public"],
)
```

| File | Tool | When absent |
|------|------|-------------|
| `.golangci.yml` | golangci-lint | the tool's own defaults |
| `pmd-ruleset.xml` | PMD (Java) | the embedded gavel ruleset: every category enabled |
| `.gavel/architecture.yml` | archtest, dddcheck (its `ddd:` section) | no architecture constraints; no `ddd:` section means no domain declared, so no findings |

A project whose house style conflicts with PMD's defaults (say, javadoc-on-everything
or one-assert-per-test) writes a standard [PMD ruleset](https://pmd.github.io/pmd/pmd_userdocs_making_rulesets.html)
excluding those rules, drops it at the workspace root as `pmd-ruleset.xml`, and adds it
to the filegroup — no fork or module override needed.

### dddcheck: tactical-DDD rules for the domain layer

dddcheck holds its rules (`D1`–`D9`) once, in a language-neutral engine
(`lint/dddcheck`) that works on a small declaration model; each language brings
only an extractor that turns source into that model (today Go, in
`lint/lang/go/dddcheck/extractor`), so a new language never touches the rules. It
reads the optional `ddd:` section of the same `.gavel/architecture.yml`; the
section's fields, defaults and validation are in `lint/dddcheck/config.go`, and
the rule ids and messages in `lint/dddcheck/check.go` and the `rules_*.go` files.
The optional `kernel:` key lists patterns for a Shared Kernel: those files are still
domain code (D2, D6–D9 apply) but sit outside the role directories, so they are exempt
from D1 and the role-based rules (D3–D5). D8 does not fire for factories of primitive
wrappers (aliases, enums, single-field structs, anything under a `valueobjects`
directory), because a value object's own constructor is where a raw primitive is
legitimately wrapped.

### How archtest resolves layers

Layer patterns in `.gavel/architecture.yml` are matched against the package or
directory path of the file under analysis and of each import.

- **Most specific wins.** When patterns of several layers match the same path, the
  one with the most literal (non-`**`, non-`...`) segments wins; equal specificity
  goes to the lexically smallest layer name. The result never depends on map order.
- **Java matches in package space.** Both the importing file's directory and each
  import are reduced to the package path (`com/acme/users/domain`), so cross-module
  imports in multi-module layouts (one `src/main/java` per module) are checked.
  Write patterns as `com/acme/users/...` or `**/com/acme/users/...`. Legacy
  patterns carrying a `<module>/src/main/java/` or `<module>/src/test/java/`
  prefix are still accepted: the prefix is stripped before matching. Because
  prefixes collapse, legacy patterns from different modules can now overlap and
  are then resolved by the specificity rule above.
- **Module-only Java patterns are rejected.** A pattern that is just a module
  source root (e.g. `core/app/src/main/java/...`) selects no package, so the run
  fails with an error naming the layer and pattern instead of passing silently.
