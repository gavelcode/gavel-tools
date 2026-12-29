---
title: The SARIF boundary
type: reference
description: How findings flow from aspects to the platform — SARIF files on disk, carrying the ruleId the parser requires.
tags: [sarif, findings, boundary, platform]
---

# The SARIF boundary

Every analyzer emits **SARIF on disk**; the platform ingests SARIF and is
agnostic to which analyzer produced it.

| Aspect label | Output group | File |
|--------------|--------------|------|
| `@<module>//lint/aspects:defs.bzl%<lang>_<tool>_submission_aspect` (`<module>` per [`catalog.yaml`](../lint/catalog.yaml)) | `gavel_submissions` | `*.sarif` |

Each aspect produces SARIF with a proper `ruleId`, severity and location —
**natively** where the tool ships a SARIF emitter that resolves in the sandbox
(e.g. `ruff --output-format=sarif`, golangci-lint's SARIF output), or through a
small gavel **converter** where it does not. ESLint runs `--format json` piped
through a Go converter (`lint/lang/typescript/eslint/converter`) because the npm
SARIF formatter will not resolve inside the sandbox; Clippy is converted from its
JSON the same way.

A wrapper never reports a run it could not complete as clean: a tool that failed is
`executionSuccessful: false`, and one that skipped a file or cut its output is
`true` with a warning-level notification, as in the
[SARIF contract](bridge.md#sarif-contract).

## What the platform's parser requires

The per-result contract (non-empty `ruleId`, location, message, level, failed-run
reporting) is specified once in [bridge](bridge.md#sarif-contract) and applies to
gavel-tools' own aspects and to project-written bridges alike. gavel computes its
own stable fingerprint, so it does not depend on tool fingerprints — but it
**does** depend on `ruleId` being present.

That non-empty-`ruleId` requirement is why gavel-tools wraps each linter itself
rather than delegating to
[aspect-build/rules_lint](https://github.com/aspect-build/rules_lint), whose
reviewdog-based SARIF leaves `ruleId` empty and gets rejected. For a tool
gavel-tools does not wrap, rules_lint stays a valid breadth option to wire on the
side.

For a tool gavel-tools does not wrap, write a [bridge](bridge.md) instead: an aspect
returning the same output group through a stable API.

## Layer dependencies (archtest)

With `detect_cycles: true` (or its alias `generic.no_circular_deps`) every
archtest report carries `layerDependencies` in the `properties` of its run: the
imports that go from one layer to another, denied or not, one entry per pair of
packages with the first file and line, in a stable order. The fields are those of
`LayerDependency` in `lint/archtest/analyze.go`.

- **Why the aspect does not decide.** An aspect sees one target, and a cycle
  between layers needs the imports of all of them (`a1` imports `b1` in one
  target, `b2` imports `a2` in another). archtest reports what it sees and the
  consumer, which holds every report, builds the graph and decides.
- **An empty list is not an absent property.** `[]` means the target was looked
  at and had no cross-layer import; no property means `detect_cycles` was off and
  the report is the same as before.
- **"First" is deterministic.** The entry of a pair keeps the lowest file path and
  line, whatever order the files arrived in, so the same sources give the same
  bytes.
