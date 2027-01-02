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

`catalog.yaml` lists, per language, every tool gavel-tools can run. It is the single
source of truth for the entries; this page documents what their [fields](#fields)
mean and shows only a taste of the file:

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
sit in a top-level `common` list of the same shape. A consumer runs each of them at
most once per project, never once per language, so a tool is listed either under
`common` or under a language, never both. Common tools take no `variants`.

### Fields

There is one Bazel module per language, so a consumer's module graph only holds the
rulesets and linters of the languages it lints. Each tool therefore names the module
that publishes its aspect.

| Field | Meaning | When absent |
|-------|---------|-------------|
| `module` | the Bazel module the consumer must depend on to use the aspect | the core `gavel_tools`, for aspects that load no language ruleset (e.g. the Rust archtest) |
| `aspects_bzl` | module-relative label of the file holding the aspect | the top-level `aspects_bzl` |
| `aspect` | the aspect name in that file | required |
| `sarif_suffix` | suffix of the SARIF file the aspect emits | required |
| `binary` | the repo the tool's binary comes from | the tool needs none |
| `build_flags` | Bazel flags the aspect needs | the tool needs none |
| `variants` | alternative aspects for other rulesets | the entry always applies |

The label a consumer passes to `--aspects` is `@<module><aspects_bzl>%<aspect>`, e.g.
`@gavel_tools_java//lint/aspects:defs.bzl%java_pmd_submission_aspect`.

### Variants

gavel-tools never imposes a ruleset: the default entry uses the consumer's
`rules_rust`, and a variant swaps in another aspect when the consumer builds with
something else (today: Clippy for rules_rs, in the separate `gavel_tools_rust_rs`
module). `when_bazel_dep` names a module; the variant applies when the consumer's
`MODULE.bazel` declares it. The variant's `module`, `aspects_bzl` and `aspect` replace
the entry's, `aspects_bzl` being resolved under the variant's own `module`, and so do
its `build_flags` when it has any.

The rules_rs variant exists because rules_rs compiles with its own `rules_rust` repo,
which the default aspect never matches. Its flags use that repo's canonical name: the
apparent `@rules_rust` is not visible from a consumer's root module unless it
`use_repo()`s the rules_rs extension itself, whereas the canonical name resolves in
every consumer.

### Rust

The Rust archtest reads every `.rs` file of a crate as tokens, not lines, and follows
`use` trees, `mod` declarations and `#[path]` attributes, `extern crate`, globs,
aliases, `$crate`, `crate::`/`self::`/`super::` paths, and plain paths written in
code (`infra::db::connect()`). Crate roots and dependency names are those of the
rules: `crate_root`, `aliases`, proc-macro and build-script dependencies, and
`rust_library_group`. Its limits: macros are not expanded, re-exports (`pub use`) are
not followed, and paths inside strings (e.g. serde's `with = "…"`) are not read.

Clippy keeps the level the code asked for, although rules_rust caps everything at
warning: `#![deny]`, `-D`/`-F` flags and the lints Clippy denies by default come out
as errors. The defaults come from the toolchain's own `clippy-driver`. A target tagged
`no-clippy` (or `noclippy`, `no-lint`, `nolint`) is skipped by rules_rust itself, so
the aspect fails loudly on it; removing the tag is the way out.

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
| `.shellcheckrc` | ShellCheck | the tool's own defaults |
| `pmd-ruleset.xml` | PMD (Java) | the embedded gavel ruleset: every category enabled |
| `.gavel/architecture.yml` | archtest, dddcheck (its `ddd:` section) | no architecture constraints; no `ddd:` section means no domain declared, so no findings |

golangci-lint always reports the whole list. The wrapper passes `--max-issues-per-linter=0` and
`--max-same-issues=0`, and command-line options win over `.golangci.yml`, so the `issues.max-*` keys
of a project are ignored: the tool's defaults (50 per linter, 3 per text) would cut the list without
saying so, and a new problem past the cut would pass the gate. A project that was over those limits
sees the findings they hid. The tool still reports one issue for each line (`issues.uniq-by-line`),
unless the project turns that off.

A project whose house style conflicts with PMD's defaults (say, javadoc-on-everything
or one-assert-per-test) writes a standard [PMD ruleset](https://pmd.github.io/pmd/pmd_userdocs_making_rulesets.html)
excluding those rules, drops it at the workspace root as `pmd-ruleset.xml`, and adds it
to the filegroup — no fork or module override needed.

### Which Go targets the Go aspects check

golangci-lint, archtest and dddcheck check every `go_library`, and golangci-lint also the
`go_test`. They also check a `go_binary` (or any target that compiles Go and is not a library or a
test) for the Go files it lists in its own `srcs`: code written directly in a binary has no library
to be reached through. The examples in `examples/gobinary` are the reference.

- **Only the files the target lists.** A binary that only has `embed` lists none and is skipped,
  because its library is checked already. With `srcs` and `embed` together the binary's own files
  are checked there and the library's once, by the library: the golangci-lint run sees the whole
  package (it has to, to type-check it) and the wrapper keeps the findings of the listed files
  (`--only-file`). dddcheck, which reads files and not the package, sees only the binary's files.
- **Module prefix.** A binary usually has no `importpath`, and rules_go then invents one from the
  directory. The prefix that archtest and dddcheck strip from imports is taken from the binary's
  `importpath` when it has one, and otherwise from the `go_library` it embeds or depends on in the
  same repository, which any import of the module has to go through.
- **Another platform.** A binary built for a `goos`/`goarch` other than the toolchain's is checked
  by archtest and dddcheck, which read source and do not care, and not by golangci-lint: the type
  information of the standard library for that platform is not read correctly by the static driver, and
  the run would only report a type-check error.
- **Not covered:** `go_cross_binary` lists no source (the binary it points to is checked as itself),
  and golangci-lint does not check cgo packages, library or binary (`context loading failed`).

### ShellCheck

One aspect, `shell_shellcheck_submission_aspect` in `gavel_tools_shell`, with no shell ruleset behind
it: it reads `srcs` and `data` of any rule kind. The examples in `examples/shellcheck` run the pinned
binary and are the reference; the code is `lint/lang/shell/shellcheck/wrapper` and
`modules/shell/lint/aspects/shell.bzl`. Choices the code cannot say:

- **Which files a target owns.** Authored source files of the main repository, listed in `srcs` or
  `data`, with the extension `sh`, `bash`, `dash`, `ksh` or `bats`; and files without extension in
  the `srcs` of `sh_binary`, `sh_library` and `sh_test`. An extensionless file in a `filegroup` is not
  taken: it cannot be told from a `README`. Generated and external shell files are never owned.
- **Context.** ShellCheck can only follow a `source` to a file it is given, so the shell files
  reached through `deps` (their files and default runfiles, with the extension rule above) and the
  generated or external ones in `srcs`/`data` travel with the run. Their findings belong to the target
  that owns them and are dropped, so nothing is reported twice. An extensionless script reached only
  through `deps` is not context, and a `source` of it stays an SC1091 note.
- **Isolation, and why.** ShellCheck looks for `.shellcheckrc` and, since 0.12, for `shellcheck.*` keys
  in `.editorconfig` in every parent directory and in the home directory, and on Linux Bazel's output
  base lives under the home directory: a run on the real tree would read whatever the machine has.
  So the wrapper copies the files to a temporary tree at their workspace path (a generated file loses
  its `bazel-out/<cfg>/bin/` prefix, so it sits where its neighbours source it), runs there with an
  empty home and only `HOME` and `XDG_CONFIG_HOME` in the environment (no `SHELLCHECK_OPTS`), and
  deletes everything afterwards. `--norc` turns off both kinds of file; with a config, `--rcfile` does
  not, and a `.editorconfig` in the parent directories of the temporary directory would still apply,
  so the tree holds a `.editorconfig` with `root = true`, which ends that search (verified).
- **Never `-x`, and `external-sources` is turned off.** Without `-x` ShellCheck follows only the
  files it is given; with it, it reads the host (`/etc/profile`, for one). A `source` to a file that
  is not in the run is an SC1091 note, which is true: the aspect did not see it. For the same reason an
  `external-sources=...` pair in the configuration is rewritten to `external-sources=false` in the
  copy, after every occurrence of `external-sources=` in the file, comments and quoted text
  included. Telling them apart takes ShellCheck's own parser, and a mistake there would open the host
  (verified with a quoted `#` and a key glued to a quote); a rewrite too many can only close access or
  make the rc fail. The other pairs and the line count are kept. The `.editorconfig` of the project is not
  read either; its ShellCheck keys belong in `.shellcheckrc`.
- **Attribute shapes.** gavel applies the aspect to every target of a project, so a rule whose `srcs`
  or `data` is a single label, a dictionary, a string or unset must not break the build: labels are
  read in any of those shapes and anything else is ignored.
- **One `.shellcheckrc`, at the root.** The aspect passes the file of `//:gavel_lint_config` whose path
  is exactly `.shellcheckrc`. There are no per-directory files, because a run has one configuration.
  ShellCheck ignores a key it does not know (SC1107) or cannot parse (SC1134) and keeps going, which
  hides a misspelt rule; the wrapper fails the run instead, naming `.shellcheckrc:<line>`.
- **Scripts without a shebang** get SC2148, and that is a real finding: ShellCheck cannot tell which
  shell's rules to apply. `shell=bash` in `.shellcheckrc` answers it for all of them, but, verified,
  it also overrides a `#!/bin/sh` shebang, so those scripts lose the POSIX-only warnings. The per-file
  answer is a shebang or a `# shellcheck shell=...` directive.
- **Files ShellCheck could not analyse.** Codes 1070, 1072, 1088 and 1089 (parsing stopped) and 1071
  (a shell it does not support, such as zsh) stay as findings, and the run is also marked degraded
  with a count and the first one, like Ruff's syntax errors: the rest of that file was not checked.
- **SC2034 ("appears unused") is mostly a false alarm for library scripts.** ShellCheck analyses each
  file alone, so a variable a script defines for the scripts that source it is reported (27 of 39
  findings on one real repository). The wrapper takes the name from the message and drops the finding
  when another file of the run, checked or context, mentions it as a whole word other than as an
  assignment (`NAME=`, `NAME+=`). On a `sh_library` every SC2034 is dropped, because the aspect cannot
  see who sources the library. No other code is filtered. Doubt makes the rule quieter, never louder,
  and it has blind sides:
  - a mention in a comment or a string counts as a use;
  - `NAME[0]=x` and `read NAME` count as uses, and `NAME==` counts as an assignment;
  - declaring the same name in another file (`local NAME`, `for NAME in`) also counts as a use;
  - a script outside this target's `srcs`, `data` and `deps` that uses the variable is not seen,
    so the finding stays: list both files in the same target, or accept it;
  - on a `sh_library` a variable that really is unused is not reported either.

### dddcheck: tactical-DDD rules for the domain layer

dddcheck holds its rules (`D1`–`D23`) once, in a language-neutral engine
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

`D10`–`D22` look outside the domain layer and between bounded contexts. Each one runs
only when the `ddd:` keys it needs are declared (`application`, `infrastructure`,
`userinterface`, `contexts`, `published`, `context_free`, `messages`, `entry_methods`
and the existing `roles`), so a consumer that declares none of them sees no new
finding from D10–D14. D15–D18 need the `aggregates`, `valueobjects` or `services`
roles, D19 the `repositories` role and `application`, D20 `application`, D21
`userinterface` and `application`, D22 `infrastructure`. D23 needs only the domain, and
reads the optional key `loaders` (the name prefixes of the functions that build an
object again from what the database holds; default `Reconstitute`, `reconstitute`,
`Restore`, `restore`, `Rehydrate`, `rehydrate`). The keys are in
`lint/dddcheck/config.go`, the rules in `rules_application.go`, `rules_contexts.go`,
`rules_aggregates.go`, `rules_services.go`, `rules_interface.go`, `rules_loading.go` and
`writes.go`.
Choices the code cannot say:

- **D10 follows a message into its package, no further.** A raw identifier in a
  struct a command or query reaches (through fields, slices, arrays, maps and
  pointers) is reported on that field, once; structs no message reaches keep text,
  and types of other packages are not followed because the wrapper reads one
  package at a time.
- **Facts, not verdicts.** The model an extractor fills holds imports (relative to
  the module, so the Go wrapper takes `--module-prefix` or reads `go.mod`), the
  tables named in string literals, what a method assigns and returns, and the types
  of fields and call receivers. The rules decide; `TablesNamed` (`lint/dddcheck/sql.go`)
  is the only SQL reader and every language reuses it.
- **SQL is read from string literals one at a time.** A literal counts only when it
  starts like a statement (or, in capitals, like a `FROM`/`JOIN` fragment), so a
  query assembled from pieces is seen piece by piece and prose that merely starts
  with "select" or "delete from" can still be misread; `allow` is the way out.
  Receiver types of calls (D16) are resolved from the receiver, the parameters and
  the fields of types declared in the same package.
- **A setter only stores what it is given.** D15 flags a public method that returns
  nothing and whose every statement assigns a parameter or a constant to a field of
  its receiver. Assigning `nil` or a composite value is a reset, which is business
  (`Forget`, `ClearEvents`), and anything computed or guarded is out.
- **D18–D21 are Vernon's "one transaction, one aggregate" made checkable.** An
  aggregate that imports another holds its type, and from there its state; a use case
  that writes through two repositories, a query that writes, and a request that runs two
  use cases each hold more than one aggregate in one change. Only what the code states
  is decided, so each rule has a blind side:
  - D18 reads imports. A package and its own sub-package are one aggregate; two
    sub-packages side by side under a root are two. An aggregate reached through an
    interface declared elsewhere is not seen.
  - D19 and D20 count calls whose receiver the extractor can type: the receiver, the
    parameters, the fields of types of the same package, and local variables built with
    a constructor (`pkg.NewX(...)` is read as type `X`, because the wrapper reads one
    package and cannot look the constructor up), a composite literal or a declared type.
    A name declared twice with two types is not resolved. A writing name is `Save`,
    `Delete`, `Remove`, `Update`, `Store`, `Insert` or `Add`, alone or followed by a
    capital (D16 uses the same list); a repository method named `Persist` or `Put` is not
    seen. D20 reports a writing name only on a type of the role `repositories`, a type of
    the role `aggregates`, or an interface declared in the package of the query (its
    gateway or store): `total.Add(other)` on a value object that returns a new one, or on
    a struct of the query that accumulates figures, is right code in a query. The kind of
    a type of another application package is unknown to the wrapper, which reads one
    package, so a gateway declared there is not seen. D19 takes the repository of the first writing call, in the order of file and
    line, as the one the use case is for, and reports every writing call on another.
  - D21 starts from the entry method (`Execute` or `Handle`; `entry_methods` changes
    it) of a type in `application` and follows plain calls and calls on types of the
    same package. A closure is a function of its own, unless it is called where it is
    written, because a function that builds two cobra commands runs no request itself;
    so a closure handed to a goroutine helper or kept in a package variable is not
    followed. The join is reported once, on the lowest function that holds more than one
    use case. What cannot be resolved (a function value, an interface method) is not
    reported, which is also why a handler fetched from a variable of function type is
    not seen.
- **D22 reads SQL from the text alone.** A literal is SQL when it is a statement with the
  parts of its kind (a `SELECT` with `FROM`, an `UPDATE` with `SET`) or a fragment that
  is nothing but conditions (`"f.status = 'new'"`), so prose that quotes a state is not
  read. It reports `CASE ... WHEN ... END` and a column compared with a word through `=`,
  `<>`, `!=` or `IN`; the assignments of a `SET` are not comparisons. A word starts with
  a letter; an empty text, a number, an escape, a separator and a JSON path are not words
  of the business. SQL assembled from pieces is read piece by piece, so a piece that is
  not a whole condition is not seen.
- **D23 compares a stored object with a new one, field by field.** An object that is
  loaded from a row and checked less than the same object when created becomes one the
  domain says cannot exist, and nobody notices until the row is bad. For a type `T`, when
  a function that creates `T` can fail because of a field, the function that loads `T`
  must be able to fail because of that field too, if it sets it from what it receives.
  The loader is laxer on purpose when an old row must still be read (a longer name than
  today's limit), so the rule compares fields and not conditions: one check of any kind on
  the field is enough, and a limit that is looser is a check. A field the loader does not
  receive is not compared, and neither is a parameter of the creator that ends in no field
  (the moment of an event). It is reported once per field, on the line of the loader. A
  creator is any function of the package without receiver that returns `T` and is not a
  loader, so `FilePleading`, `Compose` or a helper that builds (`buildEvidence`) count.
  Choices the code cannot say:
  - A branch that repairs the value (`startedAt = createdAt`) or leaves with `nil` is not a
    check; a call counts only when its error is passed on, and what the extractor writes
    of each function is in `lint/dddcheck/model.go`. A helper that cannot return an error
    and only panics checks whether or not the call is tested.
  - A helper of the package checks only what it does with the argument it receives, so
    `validate(userID, hash, changedAt)` is a check of those three and of nothing else; a
    method called on the object already built (`created.check()`) checks the fields it
    reads.
  - The two sides take the opposite care. In the creator, doubt means "not checked", so
    that a check the extractor does not recognise only makes the rule quieter. In the
    loader, doubt means "checked", because a check that is not recognised there would be a
    false alarm on right code: an argument given to a function of another package or to a
    function value whose error is passed on, a `return` of a call inside a branch, a
    bare `return` or an assignment to a named error result (also in a deferred closure),
    and a value that is set inside a branch on a condition (`ok = false`,
    `errs = append(errs, ...)`) all count as a check on what the condition reads. The
    extractor writes those as `maybe` names, and only the loader reads them.
  - A reassigned error keeps every call it was bound to (`err = validateB(b)` inside an
    `if err == nil`), and a call that takes a call as its only argument
    (`must(NewName(name))`) checks the argument when it checks any of its parameters.
  - What is not seen on the creator side is never reported. On the loader side these can
    still be a false alarm on right code, and `allow` is the way out: a check written in a
    closure that is kept in a variable and called later, a check that reads state outside
    the parameters (a package variable, a clock), a check made by a goroutine, and a
    field that the loader sets from a parameter through a call the extractor cannot
    follow back to the parameter. The creator can also be read as stricter than it is when
    an error that was never tested is replaced by another one before the test.
  - It does not see, and so never reports, a field set by an option or any closure, a
    literal without keys, a type that is not a struct (`type Slug string` has no field to
    compare), a call that is only reached through an interface. The last result of a call
    of another package that is not an error (`v, ok := f(x)`) carries the call and not its
    argument, which still counts as a check when `ok` is tested. A field that the creator
    sets from a constant is not compared.
- **`allow` entries need a `reason`** and apply to every rule, D1–D9 included: a
  rule id, a path pattern (a directory or a file), optionally the symbol of the
  finding. An unknown rule or a blank reason is a configuration error.

The report is deterministic: findings are ordered by path, line and rule, contexts
by name, and `lint/dddcheck/determinism_test.go` shuffles the input to prove it.

### What archtest refuses in its configuration

`.gavel/architecture.yml` is decoded strictly, so a mistake fails the run instead
of leaving a configuration that checks nothing.

- **An unknown key.** `deny_rules:` for `rules:` or `detect_cycle:` for
  `detect_cycles:` used to leave layers without rules, and everything passed.
  The error names the key and its line. The `ddd:` section is validated by
  dddcheck, not by archtest.
- **A rule without `name`, `source` or `deny`.** A missing name produced findings
  with an empty `ruleId`, which the platform rejects; a missing or empty `deny`
  produced a rule that could never fire; a missing source was already refused,
  but with a message about an undefined layer `""`.
- **dddcheck reads the same file** and refuses the same unknown top-level keys
  (the list is `archtest.KnownTopLevelKeys`), because a misspelt `ddd:` would
  otherwise read as "no domain declared" and report nothing.
- **`generic.no_circular_deps`** is an alias of `detect_cycles` in every file, not
  only in `version: 1` files.
- **With `detect_cycles` on, every layer counts for ambiguity.** A path that two
  layers claim equally is an error even when no rule names either of them, since
  the dependency list needs a layer for every import. The SARIF property it
  enables is described in [the SARIF boundary](sarif-boundary.md#layer-dependencies-archtest).

### How archtest resolves layers

Layer patterns in `.gavel/architecture.yml` are matched against the package or
directory path of the file under analysis and of each import.

- **Most specific wins.** When patterns of several layers match the same path, the
  one with the most literal (non-`**`, non-`...`) segments wins. The result never
  depends on map order.
- **A tie is an error, not a coin toss.** When two layers claim a path with the same
  highest specificity, the file (or the import) is reported as one archtest could not
  analyse, in every language: the invocation fails and its message names the path, the
  layers and their patterns. Make one pattern more specific. A tie between layers that
  no rule names as a source or a denied target is harmless and is not reported. One
  layer matching through several patterns is not a tie. See `lint/archtest/layer.go`.
- **Java matches in package space.** Both the importing file's directory and each
  import are reduced to the package path (`com/acme/users/domain`), so cross-module
  imports in multi-module layouts (one `src/main/java` per module) are checked.
  Write patterns as `com/acme/users/...` or `**/com/acme/users/...`. Legacy
  patterns carrying a `<module>/src/main/java/` or `<module>/src/test/java/`
  prefix are still accepted: the prefix is stripped before matching. Because
  prefixes collapse, legacy patterns from different modules can now overlap and
  are then resolved by the specificity rule above (a tie is an error).
- **Module-only Java patterns are rejected.** A pattern that is just a module
  source root (e.g. `core/app/src/main/java/...`) selects no package, so the run
  fails with an error naming the layer and pattern instead of passing silently.
- **A violation names packages and layers.** The SARIF result carries
  `sourcePkg` and `targetPkg` (the directory of the source file, with any
  `bazel-out/<configuration>/bin/` prefix dropped, and the import path as
  archtest received it) next to `sourceLayer` and `targetLayer`. A consumer that
  remembers known violations must tell apart two between the same layers, which
  the layers alone cannot do. The `gavel/v1` fingerprint still hashes the rule,
  the source file and the target layer, so no fingerprint changed.
