load(
    ":go.bzl",
    _go_archtest_submission_aspect = "go_archtest_submission_aspect",
    _go_dddcheck_submission_aspect = "go_dddcheck_submission_aspect",
    _go_golangci_lint_submission_aspect = "go_golangci_lint_submission_aspect",
)

go_golangci_lint_submission_aspect = _go_golangci_lint_submission_aspect

go_archtest_submission_aspect = _go_archtest_submission_aspect

go_dddcheck_submission_aspect = _go_dddcheck_submission_aspect
