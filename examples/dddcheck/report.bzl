load("@gavel_tools_go//lint/aspects:defs.bzl", "go_dddcheck_submission_aspect")

def _report_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [
        dep[OutputGroupInfo].gavel_submissions
        for dep in ctx.attr.deps
    ]))]

dddcheck_report = rule(
    implementation = _report_impl,
    attrs = {"deps": attr.label_list(aspects = [go_dddcheck_submission_aspect])},
)
