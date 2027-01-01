load("@gavel_tools//lint/aspects:rust_clippy.bzl", "make_rust_clippy_submission_aspect")
load("@rules_rust//rust:defs.bzl", _rust_clippy_aspect_upstream = "rust_clippy_aspect")
load("@rules_rust//rust:rust_common.bzl", "CrateInfo", "TestCrateInfo")

rust_clippy_submission_aspect = make_rust_clippy_submission_aspect(
    _rust_clippy_aspect_upstream,
    Label("@rules_rust//rust:toolchain_type"),
    CrateInfo,
    TestCrateInfo,
)
