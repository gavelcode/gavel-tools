---
title: Releasing
type: how-to
description: One command tags a version; a registry entry then makes it available to consumers.
resource: https://github.com/gavelcode/gavel-tools/blob/main/.github/ci/release.sh
tags: [release, versioning, registry]
---

# Releasing

A release is one command, from `main`:

```bash
bash .github/ci/release.sh X.Y.Z
```

It bumps the version of every module (the root `MODULE.bazel` and each
`modules/<lang>/MODULE.bazel`, which share one version), pushes it, waits for CI to pass on that
exact commit, then tags `vX.Y.Z`. The tag drives
[`publish.yaml`](../.github/workflows/publish.yaml), which uploads a stable
release-asset tarball to the GitHub release: GitHub does not guarantee that the
checksum of its own `/archive/refs/tags/` URLs stays the same. A published archive is
never replaced. `RELEASE_YES=1` skips the confirmation before tagging.

Consumers see the version once it is in the
[gavel registry](https://github.com/gavelcode/registry), the one `gavel init` writes
to `.bazelrc`. Add one entry per module there, following the previous version: the
`MODULE.bazel` as shipped in the release archive, a `source.json` with the archive's
checksum, and the version in `metadata.json`.

## What a release contains

Besides the source archive, a release carries the prebuilt `gavel-lint-<os>_<arch>`
helper binaries, so consumers never compile Go for gavel. Both are produced by
[`release_prep.sh`](../.github/ci/release_prep.sh), which [`publish.yaml`](../.github/workflows/publish.yaml) runs.

The archive carries a **stamp**: `IS_RELEASE` is on in `MODULE.bazel`, and
`lint/toolchain/integrity.bzl` holds the version and the checksum of each binary, so the
archive and its binaries are one unit. Every other byte is the one in git, and nothing
depends on the build time, so the same source gives the same checksum. The script fails
if a module is not at the tag's version.

Run `bash .github/ci/release_prep.sh vX.Y.Z [OUT_DIR]` to rehearse a release: the stamp is
applied to the archive only, never to git. `GAVEL_RELEASE_TREEISH` archives something other
than the tag, and `GAVEL_RELEASE_STAMP_VERSION=1` writes the version into every module
instead of requiring it to match. To try a rehearsal against a consumer, point
`--repo_env=GAVEL_LINT_BASE_URL` at the directory holding the binaries
(`file://…` works) and `local_path_override` at the extracted archive and at each
`modules/<lang>` inside it.

## Why the tag drives everything

The version lives in the `MODULE.bazel` files — all bumped together by the release script,
which is the only thing that edits them (`//lint:lint_test` fails if they ever differ) — so the tag and the module version can never
disagree.

## Bazel Central Registry

The central registry only has `gavel_tools` up to `0.3.11`: the pull requests that add
the language modules have not been accepted. Running
[`publish.yaml`](../.github/workflows/publish.yaml) by hand with a tag still opens one.
It needs a `PUBLISH_TO_BCR_TOKEN` secret, a classic PAT that can push to
`gavelcode/bazel-central-registry` and open pull requests; the module roots and
templates are in [`.bcr/`](../.bcr/config.yml), read from the branch the workflow runs on
rather than from the tag. The presubmits build only what a consumer loads: in a release the
Go dependencies are gone, so `@gavel_tools//...` would not load.
