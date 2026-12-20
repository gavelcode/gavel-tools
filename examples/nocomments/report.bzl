"""Test harness: exposes what `--output_groups=gavel_submissions` yields for the nocomments aspect."""

load("//lint/aspects:defs.bzl", "nocomments_submission_aspect")

def _report_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [
        dep[OutputGroupInfo].gavel_submissions
        for dep in ctx.attr.deps
    ]))]

nocomments_report = rule(
    implementation = _report_impl,
    attrs = {"deps": attr.label_list(aspects = [nocomments_submission_aspect])},
)
