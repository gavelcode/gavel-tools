"""Test harness: exposes what `--output_groups=gavel_submissions` yields for the ShellCheck aspect."""

load("@gavel_tools_shell//lint/aspects:defs.bzl", "shell_shellcheck_submission_aspect")

def _report_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [
        dep[OutputGroupInfo].gavel_submissions
        for dep in ctx.attr.deps
    ]))]

shellcheck_report = rule(
    implementation = _report_impl,
    attrs = {"deps": attr.label_list(aspects = [shell_shellcheck_submission_aspect])},
)

def _nothing_impl(_ctx):
    return []

single_label = rule(
    implementation = _nothing_impl,
    attrs = {
        "deps": attr.label(allow_files = True),
        "srcs": attr.label(allow_files = True),
    },
)

unset_and_string = rule(
    implementation = _nothing_impl,
    attrs = {
        "data": attr.string(default = "not a label"),
        "srcs": attr.label(allow_files = True),
    },
)

keyed_data = rule(
    implementation = _nothing_impl,
    attrs = {"data": attr.label_keyed_string_dict(allow_files = True)},
)
