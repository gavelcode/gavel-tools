"""Ruleset-agnostic factory for the Rust Clippy submission aspect.

Deliberately does NOT load @rules_rust: gavel_tools must not impose a Rust
ruleset on consumers, so the upstream Clippy aspect is injected by whoever binds
it to the ruleset that actually builds the consumer's targets (core binds
rules_rust; @gavel_tools_rust_rs binds the rules_rs facade).
"""

load(
    ":common.bzl",
    "GAVEL_LINT_TOOLCHAIN_TYPE",
    "gavel_lint_binary",
    _collect_dep_submissions = "collect_dep_submissions",
    _empty_output_groups = "empty_output_groups",
    _safe_output_name = "safe_output_name",
    _submission_output_groups = "submission_output_groups",
)
load(":rust_crate.bzl", "rust_crate_root", "rust_sources")

_SKIP_TAGS = ["no_clippy", "noclippy", "no_lint", "nolint"]

_MISSING_OUTPUT = (
    "clippy output was not produced for {label}: the Rust Clippy aspect may be " +
    "bound to a different Rust ruleset than the one building the target. " +
    "Use the default rust_clippy_submission_aspect (@gavel_tools, built on " +
    "rules_rust) for rules_rust targets, or the rules_rs variant " +
    "(@gavel_tools_rust_rs, built on rules_rs) for rules_rs targets."
)

_SKIPPED_BY_TAG = (
    "clippy did not run on {label}: its tag `{tag}` tells the Rust rules to skip Clippy, " +
    "so none of its findings can be reported. Remove the tag to have the target checked."
)

def _skip_tag(ctx):
    for tag in getattr(ctx.rule.attr, "tags", []):
        if tag.replace("-", "_").lower() in _SKIP_TAGS:
            return tag
    return None

def _fail_loudly(ctx, transitive, reason):
    """Emits a failed-execution SARIF (shape of sarif.WriteFailed) instead of silence."""
    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".clippy.sarif")
    ctx.actions.write(output, json.encode_indent({
        "version": "2.1.0",
        "$schema": "https://json.schemastore.org/sarif-2.1.0.json",
        "runs": [{
            "tool": {"driver": {"name": "clippy"}},
            "results": [],
            "invocations": [{
                "executionSuccessful": False,
                "toolExecutionNotifications": [{
                    "level": "error",
                    "message": {"text": reason},
                }],
            }],
        }],
    }) + "\n")
    return [_submission_output_groups(output, transitive)]

def _skipped(ctx, transitive):
    """Skips quietly unless a Rust target in the main repo should have had output."""
    if ctx.label.workspace_name or not ctx.rule.kind.startswith("rust_") or not rust_sources(ctx):
        return [_empty_output_groups(transitive)]
    tag = _skip_tag(ctx)
    if tag:
        return _fail_loudly(ctx, transitive, _SKIPPED_BY_TAG.format(label = str(ctx.label), tag = tag))
    return _fail_loudly(ctx, transitive, _MISSING_OUTPUT.format(label = str(ctx.label)))

def _diagnostics_file(target):
    if OutputGroupInfo not in target:
        return None
    output_groups = target[OutputGroupInfo]
    for group in ["clippy_output", "clippy_checks"]:
        if hasattr(output_groups, group):
            files = getattr(output_groups, group).to_list()
            return files[0] if files else None
    return None

def _driver_arguments(ctx, rust_toolchain_type):
    toolchain = ctx.toolchains[rust_toolchain_type] if rust_toolchain_type else None
    driver = getattr(toolchain, "clippy_driver", None)
    if not driver:
        return [], depset()
    return ["--clippy-driver", driver.path], depset([driver], transitive = [toolchain.all_files])

def _crate_sources(target, providers):
    """The sources of the crate as the ruleset sees them: a rust_test(crate = ...) compiles those of the crate, not of its `srcs`."""
    groups = []
    for provider, unwrap in [(providers.crate_info, False), (providers.test_crate_info, True)]:
        if not provider or provider not in target:
            continue
        info = target[provider].crate if unwrap else target[provider]
        groups.append(info.srcs)
        if info.root:
            groups.append(depset([info.root]))
    return depset(transitive = groups)

def _impl(target, ctx, providers):
    transitive = _collect_dep_submissions(ctx)
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]
    diagnostics_file = _diagnostics_file(target)
    if not diagnostics_file:
        return _skipped(ctx, transitive)
    root = rust_crate_root(ctx)
    driver_arguments, driver_files = _driver_arguments(ctx, providers.toolchain_type)
    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".clippy.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = depset([diagnostics_file], transitive = [driver_files, _crate_sources(target, providers)]),
        outputs = [output],
        arguments = [
            "clippy-convert",
            "--in",
            diagnostics_file.path,
            "--out",
            output.path,
            "--root",
            root.path if root else "",
        ] + driver_arguments,
        mnemonic = "GavelRustClippySARIF",
        progress_message = "Converting Clippy output to SARIF for %s" % ctx.label,
    )

    return [_submission_output_groups(output, transitive)]

def make_rust_clippy_submission_aspect(upstream_clippy_aspect, rust_toolchain_type = None, crate_info = None, test_crate_info = None):
    """Builds the Clippy submission aspect on top of a ruleset's upstream aspect.

    Args:
        upstream_clippy_aspect: the `rust_clippy_aspect` of the Rust ruleset that
            builds the consumer's targets (rules_rust or the rules_rs facade).
        rust_toolchain_type: the `toolchain_type` of that ruleset's Rust toolchain.
            When given, the conversion asks the toolchain's own clippy-driver for
            the default level of every lint, which is how lints Clippy denies by
            default get their error level back: rules_rust reports them as
            warnings. The toolchain is optional; without it the levels stay as
            the ruleset reported them.
        crate_info: the ruleset's `CrateInfo` provider.
        test_crate_info: the ruleset's `TestCrateInfo` provider. Together they
            give the converter the sources of the crate as action inputs, so it
            can read the attribute that sets a lint's level when the compiler's
            note shows only one line of it; a rust_test(crate = ...) compiles
            the sources of its crate, not its own `srcs`.

    Returns:
        An aspect converting that ruleset's Clippy diagnostics to SARIF, failing
        loudly when a Rust target yields none.
    """
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE]
    if rust_toolchain_type:
        toolchains.append(config_common.toolchain_type(rust_toolchain_type, mandatory = False))
    providers = struct(toolchain_type = rust_toolchain_type, crate_info = crate_info, test_crate_info = test_crate_info)
    return aspect(
        implementation = lambda target, ctx: _impl(target, ctx, providers),
        toolchains = toolchains,
        requires = [upstream_clippy_aspect],
        attr_aspects = [
            "deps",
            "proc_macro_deps",
            "script",
        ],
        attrs = {
            "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        },
    )
