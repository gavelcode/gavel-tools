---
title: The hermetic analyzer driver
type: explanation
description: Why every analyzer runs sandboxed, and the two contracts — golangci-lint's driver and ESLint's pnpm store — that custom code holds in place.
resource: https://github.com/gavelcode/gavel-tools/tree/main/lint/aspects
tags: [hermeticity, sandbox, golangci-lint, eslint, maintenance-contract]
---

# The hermetic analyzer driver

## Helper binaries are prebuilt

All of gavel's own Go helpers (wrappers, converters, the packages driver) are one
multi-call binary, `gavel-lint <tool>` ([`lint/cmd/gavel-lint`](../lint/cmd/gavel-lint)).
Aspects obtain it through the gavel-owned toolchain type
[`//lint/toolchain:toolchain_type`](../lint/toolchain/BUILD.bazel). Published
releases resolve it to a per-platform binary attached to the GitHub release, so a
consumer never compiles Go for gavel; development builds resolve it to a source
build. The switch is `IS_RELEASE` in [`MODULE.bazel`](../MODULE.bazel), flipped only
in the release archive ([releasing](releasing.md)). The pieces are in
[`lint/toolchain/`](../lint/toolchain).

Every analyzer in gavel-tools sees **only its declared inputs** — hermetic, cacheable,
offline, no host access. The principle that got them all there:

> Before reaching for `no-sandbox`, ask whether the environment the tool needs is
> already a Bazel artifact you can declare as an input.

Most analyzers read source in isolation and were sandboxed from the start. Two
looked like they *forced* `no-sandbox` and did not — but each costs a little
custom code and a standing maintenance contract:

- **golangci-lint** needs the whole package graph; rules_go's `go_pkg_info_aspect`
  emits it, and a static driver reads it.
- **ESLint** needs the consumer's flat-config plugin closure **and** a pnpm store
  that resolves inside the sandbox; `JsInfo` carries the closure, and the wrapper
  repairs the store.

There is no `no-sandbox` left anywhere in `lint/aspects/`. The two contracts
below are the price — and both fail the same treacherous way: **not at build
time, but at lint time**, surfacing as `could not import …` or `Cannot find
module …` long after the build goes green.

## The hermetic golangci-lint

golangci-lint loads and type-checks the whole package graph through
`go/packages`. That looks like it forces `no-sandbox` — until you notice
go/packages accepts a **`GOPACKAGESDRIVER`**, and rules_go's
`go_pkg_info_aspect` already emits the entire graph as Bazel artifacts (one
`pkg.json` per package, plus compiled `export` data for deps; the stdlib archives come from the `GoStdLib`
provider). We declare all of those as action inputs and point golangci-lint at a **static driver**
(`lint/lang/go/golangci_lint/packagesdriver`, run as `gavel-lint packagesdriver`:
the wrapper re-executes itself through a symlink named for the driver, because
`GOPACKAGESDRIVER` must be a plain executable path) that reads them and never shells
out to Bazel or the network. The result is fully sandboxed: no host `go`, no
module fetches, every input declared, cache-correct.

No published integration manages this. Aspect's `rules_lint` shipped a golangci
aspect, hit the same transitive-sources problem, declared it a *fatal bug* and
[removed golangci-lint support entirely](https://github.com/aspect-build/rules_lint/pull/207).
rules_go's built-in `nogo` runs at compile time with correct caching but only
executes `go/analysis` analyzers, not the full golangci suite; the
proofs-of-concept that port golangci's linters into nogo warn against production
use, and golangci-lint's
[own tracking issue for Bazel support](https://github.com/golangci/golangci-lint/issues/1473)
has sat open since 2020. Every attempt gives up one of three things —
golangci-lint itself, correct caching, or the sandbox. The static driver is how
gavel keeps all three.

It runs as a **persistent worker**, the one analyzer outside Bazel's own sandbox.
golangci-lint re-analyses the whole dependency closure of a package unless its cache
already holds it, and the cache key contains the absolute path of every source file. A
sandbox gives each action a new path, so the cache never hits and every target pays for
the full closure again: about seven seconds each, hundreds of times. The worker keeps
one cache and one stable root for the length of the build, and builds that root from the
inputs Bazel declares for each action, so an undeclared file stays invisible. Library
and test runs use separate caches; with a single one, a target's report would depend on
which action ran first. Where workers are unavailable (remote execution,
`--strategy=GavelGoGolangCILintSARIF=sandboxed`) the same action runs sandboxed, only
slower. Each worker locks its own directory; the next one to start removes the
directories nobody holds, left behind by workers that were killed.

The driver lists as roots only the widest package of each import path in a directory
query. A `go_test` with `embed` holds the library and a test variant of the same files;
golangci-lint recognises test variants by `go list` IDs, not Bazel labels, so with a
shared cache it reports the library's findings twice when one variant comes from the
cache and the other is re-analysed. The generated `testmain.go` package is dropped on
load: merged by ID, it would give the test package the import path `testmain` and hide
that the variant contains the library.

The driver mirrors rules_go's own (build-tag filtering, stdlib import linking,
test-file splitting) but adds what a sandboxed run needs: it collapses the three
Bazel path placeholders to the exec root, merges the entries that share an ID, and
gives each stdlib package the compiled archive from `go_sdk.libs` (`<pkg>.a`) as
its export data — rules_go leaves that field empty, and without it golangci-lint
cannot load export data for anything that imports the stdlib.

Two choices look like mistakes and are not:

- **Build tags come from the SDK being linted**, not from the Go that built the
  driver: an older one drops files guarded by a newer version or experiment.
- **golangci-lint gets a copy of its config, never a symlink.** It resolves the
  link and makes every SARIF path relative to the directory it finds there.

> [!WARNING]
> **Maintenance contract — read before bumping `rules_go` or `golangci-lint`.**
>
> The Go path is the only analyzer where gavel carries code that *shadows* an
> upstream: the static driver reimplements the JSON half of rules_go's
> `gopackagesdriver` because the shipped one shells out to `bazel` and cannot run
> inside a sandbox. That buys full hermeticity, but couples us to **three
> contracts that are not stable public APIs**:
>
> 1. **rules_go's `pkg.json` format** — the `__BAZEL_*__` path placeholders and
>    `FlatPackage` field names.
> 2. **rules_go's `GoPkgInfo` provider**, loaded from the *internal* path
>    `@rules_go//go/tools/gopackagesdriver:aspect.bzl`, plus the `GoStdLib`
>    provider for the stdlib archives; no build setting is required.
> 3. **golangci-lint's `GOPACKAGESDRIVER` protocol**, which upstream documents as
>    *best-effort / unsupported*.
>
> None of these break at build time. **So when you upgrade `rules_go` or
> `golangci-lint`, re-run the driver end-to-end** — build the golangci aspect over
> a real Go target and confirm a clean SARIF — before trusting the gate. This is
> the recurring tax for keeping golangci-lint *and* a closed sandbox; the
> alternatives — `nogo` (lose golangci-lint and `.golangci.yml`) or `no-sandbox`
> (lose hermeticity) — were judged worse. Contrast Rust, which pays only SARIF
> conversion because `rules_rust` ships a hermetic Clippy aspect; nobody ships one
> for golangci-lint, so gavel owns the adapter.

## The hermetic ESLint

ESLint resolves the consumer's plugins from `JsInfo.npm_sources` and its own
runtime from the pinned tool — both are Bazel artifacts, so the run is sandboxed
with no host `node_modules`. One wrinkle needs custom code: when a **downstream
module** consumes gavel-tools, rules_js materializes the pnpm store without its
`s/` layer, so every `../../s/<pkg>` symlink inside the store dangles and ESLint
cannot load even its own dependencies. The wrapper
(`lint/lang/typescript/eslint/wrapper`) reconstructs the `s/` store across the
runfiles and keeps the rules_js Node fs-patch on (`JS_BINARY__PATCH_NODE_FS=1`),
so Node resolves *within* the runfiles instead of following symlinks out to the
raw, unrepaired output tree.

> [!WARNING]
> **Maintenance contract — read before bumping `rules_js` or ESLint.**
>
> The store repair couples us to **two things that are not stable public APIs**:
> the rules_js pnpm store layout (the `s/` directory and the `../../s/<pkg>`
> symlink shape) and the `JS_BINARY__PATCH_NODE_FS` fs-patch behaviour.
>
> Two properties make this uniquely easy to break *silently*:
>
> 1. **It fails at lint time, not build time** — a drift surfaces as
>    `executionSuccessful: false` / `Cannot find module …`, which gavel records as
>    a failed tool execution, not a build error.
> 2. **It only reproduces cross-module.** In gavel-tools' *own* build the store is
>    materialized correctly, so no native unit or e2e test can catch it — only a
>    **downstream consumer running the aspect** can. That consumer is gavel's
>    `gavel judge` dogfooding gate in CI.
>
> **So when you bump `rules_js` or ESLint, run the ESLint aspect end-to-end from a
> downstream consumer** — build the aspect over a real TypeScript target and
> confirm the SARIF is `executionSuccessful` — before trusting the gate. A stale
> path in this repair once shipped broken for months precisely because nothing
> exercised it end-to-end.

## What the other analyzers need

- **Error Prone** compiles with the target's own javac classpath
  (`compilation_info`). `transitive_compile_time_jars` is what others compile
  against the target, and it is empty for leaf targets such as `java_test`, so
  every symbol would be reported as missing.
- **Error Prone replays what the target's own compile does.** The processors of the
  target (its `plugins`, and the `JavaInfo.plugins` of its `deps`, which carries
  `exported_plugins`) go on `-processorpath` and `-processor` next to Error Prone, and the
  sources in a `srcjar` are unpacked onto `-sourcepath`, their own findings dropped.
  `checker-qual` goes on the processor path too: without it, dataflow checks crash.
  `examples/errorprone` holds the cases.
- **Error Prone failures are of two kinds.** If javac cannot start, or ends in
  error without a compile error or a finding of level error (an unknown plug-in,
  a crash, out of memory), the run failed. If it starts but hits compilation
  errors, usually because the annotation processors cannot be replayed, the run
  is complete with a warning: a clean repository must not fail for using Lombok.
- **SpotBugs** exits non-zero when there is nothing to analyse, so targets without Java
  sources, whose jar has no classes, are skipped.
- **Bandit and pycompile** run under the interpreter of the consumer's rules_python
  toolchain, never the `python3` on `PATH`; Bandit needs Python 3.10 or later.
- **Clippy** diagnostics come from the output group `clippy_output` or
  `clippy_checks`, depending on the rules_rust version and settings of the consumer.
  The aspect accepts both and prefers the first, which is structured.
