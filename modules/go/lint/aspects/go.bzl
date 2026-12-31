"""Go submission aspects: golangci-lint, archtest and dddcheck.

golangci-lint runs **hermetic**, as a persistent worker that exposes only declared
inputs — it loads the package graph through a gavel-owned static `GOPACKAGESDRIVER`
fed the `pkg.json` + export data that rules_go's `go_pkg_info_aspect` emits, so no
host `go` and no network are needed (see docs/tier-model.md). archtest and dddcheck
are pure source-parsing wrappers.
"""

load(
    "@gavel_tools//lint/aspects:common.bzl",
    "GAVEL_LINT_TOOLCHAIN_TYPE",
    "gavel_lint_binary",
    _collect_dep_submissions = "collect_dep_submissions",
    _empty_output_groups = "empty_output_groups",
    _lint_config_files = "lint_config_files",
    _safe_output_name = "safe_output_name",
    _submission_output_groups = "submission_output_groups",
)
load("@rules_go//go:def.bzl", "GoArchive", "GoLibrary")
load("@rules_go//go/private:providers.bzl", "GoStdLib")
load(
    "@rules_go//go/tools/gopackagesdriver:aspect.bzl",
    "GoPkgInfo",
    "go_pkg_info_aspect",
)

def _collect_srcs(ctx):
    srcs = []
    if hasattr(ctx.rule.attr, "srcs"):
        for src in ctx.rule.attr.srcs:
            srcs.extend(src.files.to_list())
    return [src for src in srcs if src.extension == "go"]

def _is_go_main_package(target, ctx):
    return GoLibrary not in target and GoArchive in target and ctx.rule.kind != "go_test"

def _is_cross_compiled(target, go_sdk):
    mode = target[GoArchive].source.mode
    return mode.goos != go_sdk.goos or mode.goarch != go_sdk.goarch

def _is_go_source_target(target, ctx):
    return GoLibrary in target or _is_go_main_package(target, ctx)

def _is_go_lint_target(target, ctx):
    if _is_go_source_target(target, ctx):
        return True
    if ctx.rule.kind == "go_test":
        return True
    return False

def _go_golangci_lint_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if not _is_go_lint_target(target, ctx):
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]
    if "/node_modules/" in ctx.label.package:
        return [_empty_output_groups(transitive)]

    srcs = _collect_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    if GoPkgInfo not in target:
        return [_empty_output_groups(transitive)]
    pkg_info = target[GoPkgInfo]

    is_test = ctx.rule.kind == "go_test"
    go_sdk = ctx.toolchains["@rules_go//go:toolchain"].sdk
    if _is_go_main_package(target, ctx) and _is_cross_compiled(target, go_sdk):
        return [_empty_output_groups(transitive)]

    pkg_json_files = pkg_info.pkg_json_files.to_list()
    manifest_paths = [f.path for f in pkg_json_files]
    if pkg_info.stdlib_json_file:
        manifest_paths.append(pkg_info.stdlib_json_file.path)
    manifest = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".golangci.manifest")
    ctx.actions.write(manifest, "\n".join(manifest_paths) + "\n")

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".golangci.sarif")

    stdlib = ctx.attr._go_stdlib[GoStdLib]
    stdlib_libs = stdlib.libs.to_list()
    stdlib_pkg_dir = ""
    for stdlib_lib in stdlib_libs:
        if stdlib_lib.is_directory:
            stdlib_pkg_dir = stdlib_lib.path + "/" + go_sdk.goos + "_" + go_sdk.goarch
            break
        elif not stdlib_pkg_dir or len(stdlib_lib.dirname) < len(stdlib_pkg_dir):
            stdlib_pkg_dir = stdlib_lib.dirname

    args = ctx.actions.args()
    args.use_param_file("@%s", use_always = True)
    args.set_param_file_format("multiline")
    args.add("--golangci-lint", ctx.file._golangci_lint)
    args.add("--manifest", manifest)
    args.add("--go", go_sdk.go)
    args.add("--stdlib-pkg-dir", stdlib_pkg_dir)
    args.add("--package", ctx.label.package)
    args.add("--out", output)
    if _is_go_main_package(target, ctx):
        args.add_all(srcs, format_each = "--only-file=%s")
    if not is_test:
        args.add("--skip-tests")

    stdlib_json = [pkg_info.stdlib_json_file] if pkg_info.stdlib_json_file else []

    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = depset(
            direct = [
                manifest,
                ctx.file._go_mod,
                ctx.file._go_sum,
                go_sdk.go,
                go_sdk.root_file,
                go_sdk.package_list,
            ] + stdlib_json + _lint_config_files(ctx),
            transitive = [
                pkg_info.pkg_json_files,
                pkg_info.export_files,
                pkg_info.compiled_go_files,
                pkg_info.stdlib_cache_dir,
                stdlib.libs,
                go_sdk.srcs,
                go_sdk.libs,
                go_sdk.tools,
                go_sdk.headers,
            ],
        ),
        outputs = [output],
        arguments = ["golangci", args],
        mnemonic = "GavelGoGolangCILintSARIF",
        execution_requirements = {
            "supports-workers": "1",
            "supports-multiplex-workers": "1",
            "requires-worker-protocol": "json",
        },
        progress_message = "Generating golangci-lint submission for %s" % ctx.label,
        tools = [ctx.file._golangci_lint],
    )

    return [_submission_output_groups(output, transitive)]

go_golangci_lint_submission_aspect = aspect(
    implementation = _go_golangci_lint_aspect_impl,
    attr_aspects = [
        "deps",
        "embed",
    ],
    requires = [go_pkg_info_aspect],
    toolchains = ["@rules_go//go:toolchain", GAVEL_LINT_TOOLCHAIN_TYPE],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        "_go_stdlib": attr.label(
            default = Label("@rules_go//:stdlib"),
            providers = [GoStdLib],
        ),
        "_go_mod": attr.label(
            default = Label("@gavel_tools//:go.mod"),
            allow_single_file = True,
        ),
        "_go_sum": attr.label(
            default = Label("@gavel_tools//:go.sum"),
            allow_single_file = True,
        ),
        "_golangci_lint": attr.label(
            default = Label("@golangci_lint//:golangci-lint"),
            allow_single_file = True,
            cfg = "exec",
        ),
    },
)

def _go_importpath(target):
    if GoLibrary in target:
        return getattr(target[GoLibrary], "importpath", "")
    if target[GoArchive].data.pathtype == "inferred":
        return ""
    return target[GoArchive].data.importpath

def _module_prefix_of(importpath, package):
    if not importpath:
        return ""
    if not package:
        return importpath
    suffix = "/" + package
    if importpath.endswith(suffix):
        return importpath[:-len(suffix)]
    return ""

def _go_module_prefix(target, ctx):
    prefix = _module_prefix_of(_go_importpath(target), ctx.label.package)
    if prefix or GoLibrary in target:
        return prefix
    for attr in ["embed", "deps"]:
        for dep in getattr(ctx.rule.attr, attr, []):
            if GoLibrary in dep and not dep.label.workspace_name:
                prefix = _module_prefix_of(getattr(dep[GoLibrary], "importpath", ""), dep.label.package)
                if prefix:
                    return prefix
    return ""

def _go_archtest_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if not _is_go_source_target(target, ctx):
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]
    if "/node_modules/" in ctx.label.package:
        return [_empty_output_groups(transitive)]

    srcs = _collect_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".archtest.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = srcs + _lint_config_files(ctx),
        outputs = [output],
        arguments = [
            "go-archtest",
            "--config",
            ".gavel/architecture.yml",
            "--module-prefix",
            _go_module_prefix(target, ctx),
            "--out",
            output.path,
        ] + [src.path for src in srcs],
        mnemonic = "GavelGoArchTest",
        progress_message = "Checking Go architecture for %s" % ctx.label,
    )

    return [_submission_output_groups(output, transitive)]

go_archtest_submission_aspect = aspect(
    implementation = _go_archtest_aspect_impl,
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE],
    attr_aspects = [
        "deps",
        "embed",
    ],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
    },
)

def _go_dddcheck_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if not _is_go_source_target(target, ctx):
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]
    if "/node_modules/" in ctx.label.package:
        return [_empty_output_groups(transitive)]

    srcs = _collect_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".dddcheck.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = srcs + _lint_config_files(ctx),
        outputs = [output],
        arguments = [
            "go-dddcheck",
            "--config",
            ".gavel/architecture.yml",
            "--module-prefix",
            _go_module_prefix(target, ctx),
            "--out",
            output.path,
        ] + [src.path for src in srcs],
        mnemonic = "GavelGoDddCheck",
        progress_message = "Checking Go domain design for %s" % ctx.label,
    )

    return [_submission_output_groups(output, transitive)]

go_dddcheck_submission_aspect = aspect(
    implementation = _go_dddcheck_aspect_impl,
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE],
    attr_aspects = [
        "deps",
        "embed",
    ],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
    },
)
