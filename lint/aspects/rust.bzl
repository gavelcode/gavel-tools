"""Rust architecture submission aspect.

Pure source parsing: its only inputs (the .rs sources and .gavel/architecture.yml)
are declared on the action, and it loads no Rust ruleset, which is why it lives
in the core module and serves consumers on rules_rust and rules_rs alike. The
Clippy aspect, which does need a ruleset, is published by gavel_tools_rust and
gavel_tools_rust_rs (both built from rust_clippy.bzl).
"""

load(
    ":common.bzl",
    "GAVEL_LINT_TOOLCHAIN_TYPE",
    "gavel_lint_binary",
    _collect_dep_submissions = "collect_dep_submissions",
    _empty_output_groups = "empty_output_groups",
    _lint_config_files = "lint_config_files",
    _safe_output_name = "safe_output_name",
    _submission_output_groups = "submission_output_groups",
)
load(":rust_crate.bzl", "rust_crate_name", "rust_crate_root", "rust_sources")

GavelRustCrateInfo = provider(
    doc = "The crates a Rust target makes available to the targets that depend on it.",
    fields = {
        "crates": "List of structs (name, directory, label): the crate name written in `use` paths, the directory of its root file and the label of the target it belongs to, which is what `aliases` is keyed by. Several for a rust_library_group, none for targets outside this repository.",
    },
)

def _own_crates(ctx, root):
    if not root:
        return []
    return [struct(name = rust_crate_name(ctx), directory = root.dirname, label = ctx.label)]

def _forwarded_crates(ctx):
    crates = []
    for dep in getattr(ctx.rule.attr, "deps", []):
        if GavelRustCrateInfo in dep:
            crates.extend(dep[GavelRustCrateInfo].crates)
    return crates

def _aliases(ctx):
    aliases = getattr(ctx.rule.attr, "aliases", {})
    return {dep.label: alias for dep, alias in aliases.items()}

def _dep_crate_flags(ctx):
    """Builds repeated `--crate name=directory` flags for the direct dependencies.

    A crate renamed through `aliases` is known by its alias alone, and the alias
    is looked up by the label of the crate itself, also when it arrives through a
    rust_library_group (which is never renamed as such).
    """
    flags = []
    seen = {}
    aliases = _aliases(ctx)
    for attr_name in ["deps", "proc_macro_deps"]:
        for dep in getattr(ctx.rule.attr, attr_name, []):
            if GavelRustCrateInfo not in dep:
                continue
            for crate in dep[GavelRustCrateInfo].crates:
                name = aliases.get(crate.label, crate.name)
                if name in seen:
                    continue
                seen[name] = True
                flags.extend(["--crate", "%s=%s" % (name, crate.directory)])
    return flags

def _rust_archtest_aspect_impl(_target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive), GavelRustCrateInfo(crates = [])]

    if not hasattr(ctx.rule.attr, "srcs"):
        return [_empty_output_groups(transitive), GavelRustCrateInfo(crates = _forwarded_crates(ctx))]

    root = rust_crate_root(ctx)
    crate_info = GavelRustCrateInfo(crates = _own_crates(ctx, root))

    srcs = rust_sources(ctx)
    if not srcs:
        return [_empty_output_groups(transitive), crate_info]

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".archtest.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = srcs + _lint_config_files(ctx),
        outputs = [output],
        arguments = [
            "rust-archtest",
            "--config",
            ".gavel/architecture.yml",
            "--out",
            output.path,
            "--package",
            ctx.label.package,
        ] + (["--root", root.path] if root else []) + _dep_crate_flags(ctx) + [src.path for src in srcs],
        mnemonic = "GavelRustArchTest",
        progress_message = "Checking Rust architecture for %s" % ctx.label,
    )

    return [_submission_output_groups(output, transitive), crate_info]

rust_archtest_submission_aspect = aspect(
    implementation = _rust_archtest_aspect_impl,
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE],
    provides = [GavelRustCrateInfo],
    attr_aspects = [
        "deps",
        "proc_macro_deps",
        "script",
    ],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
    },
)
