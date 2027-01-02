_VERSION = "0.12.0"

_SHA256 = {
    "darwin.aarch64": "c014f7e5f766d68c9ce6f2cd322f8c2b7e531dc7ad7f008b30ec76b6d606a307",
    "darwin.x86_64": "5d7d970bb3b1f4bbc085bb832931732628969873df9e13678cd0204ab540fc65",
    "linux.aarch64": "67c620344c90f87fe229844d537bc45499c9e6bb93efeb136d0ccf05b6f51aed",
    "linux.x86_64": "11b3672390576d2dc9d7172d52d51a90f917100b07e0f840a1a96bcc6bc9294e",
}

def _shellcheck_binary_impl(repository_ctx):
    version = repository_ctx.attr.version
    platform = _platform(repository_ctx)
    if platform not in _SHA256:
        fail("unsupported shellcheck host platform: %s" % platform)

    repository_ctx.download_and_extract(
        url = "https://github.com/koalaman/shellcheck/releases/download/v%s/shellcheck-v%s.%s.tar.gz" % (version, version, platform),
        sha256 = _SHA256[platform],
        stripPrefix = "shellcheck-v%s" % version,
    )
    repository_ctx.file(
        "BUILD.bazel",
        """
exports_files(["shellcheck"], visibility = ["//visibility:public"])
""",
    )

def _platform(repository_ctx):
    os_name = repository_ctx.os.name.lower()
    arch = repository_ctx.os.arch.lower()

    if os_name.startswith("mac os"):
        os_name = "darwin"
    elif os_name.startswith("linux"):
        os_name = "linux"

    if arch in ["x86_64", "amd64"]:
        arch = "x86_64"
    elif arch in ["aarch64", "arm64"]:
        arch = "aarch64"

    return "%s.%s" % (os_name, arch)

shellcheck_binary = repository_rule(
    implementation = _shellcheck_binary_impl,
    attrs = {
        "version": attr.string(default = _VERSION),
    },
)
