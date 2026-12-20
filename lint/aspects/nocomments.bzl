"""Comment-free source aspect: reports every comment in authored source files.

Pure source scanning, so it loads no language ruleset and lives in the core
module. Only files a target lists in `srcs`, `data` or `compile_data` are read,
and only source files of the main repository (generated outputs and external
repositories are skipped).
"""

load("//lint:bridge.bzl", "GAVEL_ATTR_ASPECTS", "gavel_forward", "gavel_output_name", "gavel_submission")
load(":common.bzl", "GAVEL_LINT_TOOLCHAIN_TYPE", "gavel_lint_binary")

_FILE_ATTRIBUTES = ["srcs", "data", "compile_data"]

def _authored_sources(ctx):
    sources = {}
    for attribute in _FILE_ATTRIBUTES:
        for target in getattr(ctx.rule.attr, attribute, []):
            if type(target) != "Target":
                continue
            for file in target.files.to_list():
                if file.is_source and not file.path.startswith("external/"):
                    sources[file.path] = file
    return sorted(sources.values(), key = lambda file: file.path)

def _nocomments_impl(_target, ctx):
    if ctx.label.workspace_name:
        return gavel_forward(ctx)
    sources = _authored_sources(ctx)
    if not sources:
        return gavel_forward(ctx)

    output = ctx.actions.declare_file(gavel_output_name(ctx.label, ".nocomments.sarif"))
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = sources,
        outputs = [output],
        arguments = ["nocomments", "--out", output.path] + [source.path for source in sources],
        mnemonic = "GavelNoComments",
        progress_message = "Looking for comments in %s" % ctx.label,
    )
    return gavel_submission(ctx, output)

nocomments_submission_aspect = aspect(
    implementation = _nocomments_impl,
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE],
    attr_aspects = GAVEL_ATTR_ASPECTS,
)
