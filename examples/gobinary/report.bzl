load(
    "@gavel_tools_go//lint/aspects:defs.bzl",
    "go_archtest_submission_aspect",
    "go_dddcheck_submission_aspect",
    "go_golangci_lint_submission_aspect",
)

def _report_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [
        target[OutputGroupInfo].gavel_submissions
        for target in ctx.attr.targets
    ]))]

go_report = rule(
    implementation = _report_impl,
    attrs = {
        "targets": attr.label_list(aspects = [
            go_archtest_submission_aspect,
            go_dddcheck_submission_aspect,
            go_golangci_lint_submission_aspect,
        ]),
    },
)
