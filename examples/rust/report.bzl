load("@gavel_tools_rust//lint/aspects:defs.bzl", "rust_clippy_submission_aspect")
load("//lint/aspects:defs.bzl", "rust_archtest_submission_aspect")

_CAPTURE = "@rules_rust//rust/settings:capture_clippy_output"
_DIAGNOSTICS = "@rules_rust//rust/settings:clippy_output_diagnostics"

def _capture_clippy_impl(_settings, _attr):
    return {_CAPTURE: True, _DIAGNOSTICS: True}

_capture_clippy = transition(
    implementation = _capture_clippy_impl,
    inputs = [],
    outputs = [_CAPTURE, _DIAGNOSTICS],
)

def _report_impl(ctx):
    return [DefaultInfo(files = depset(transitive = [
        target[OutputGroupInfo].gavel_submissions
        for target in ctx.attr.targets
    ]))]

rust_report = rule(
    implementation = _report_impl,
    attrs = {
        "targets": attr.label_list(
            cfg = _capture_clippy,
            aspects = [
                rust_archtest_submission_aspect,
                rust_clippy_submission_aspect,
            ],
        ),
    },
)
