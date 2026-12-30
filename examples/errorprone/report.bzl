"""Test harness: exposes what `--output_groups=gavel_submissions` yields for the Error Prone aspect."""

load("@gavel_tools_java//lint/aspects:defs.bzl", "java_error_prone_submission_aspect")

def _report_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [
        dep[OutputGroupInfo].gavel_submissions
        for dep in ctx.attr.deps
    ]))]

error_prone_report = rule(
    implementation = _report_impl,
    attrs = {"deps": attr.label_list(aspects = [java_error_prone_submission_aspect])},
)
