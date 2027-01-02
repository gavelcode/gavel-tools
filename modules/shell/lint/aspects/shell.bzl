"""Shell submission aspect: ShellCheck.

ShellCheck runs sandboxed on a copy of the target's own shell files plus the
shell files it may read to follow a `source`; only the target's own files are
reported. The binary is a gavel-owned download and no shell ruleset is loaded,
so the aspect works for `sh_*`, `filegroup`, `genrule` or any rule that lists
shell files in `srcs` or `data`.
"""

load(
    "@gavel_tools//lint/aspects:common.bzl",
    "GAVEL_LINT_TOOLCHAIN_TYPE",
    "gavel_lint_binary",
    _collect_dep_submissions = "collect_dep_submissions",
    _empty_output_groups = "empty_output_groups",
    _lint_config_files = "lint_config_files",
    _safe_output_name = "safe_output_name",
    _submission_output_groups = "submission_output_groups",
)

_SHELL_EXTENSIONS = ["sh", "bash", "dash", "ksh", "bats"]
_SHELL_RULE_KINDS = ["sh_binary", "sh_library", "sh_test"]
_FILE_ATTRIBUTES = ["srcs", "data"]
_CONFIG_PATH = ".shellcheckrc"

def _targets(value):
    if type(value) == "Target":
        return [value]
    if type(value) == "list":
        return [target for target in value if type(target) == "Target"]
    if type(value) == "dict":
        return [target for target in value if type(target) == "Target"]
    return []

def _files_of(ctx, attribute):
    files = []
    for target in _targets(getattr(ctx.rule.attr, attribute, None)):
        files.extend(target.files.to_list())
    return files

def _is_authored(file):
    return file.is_source and not file.path.startswith("external/")

def _is_shell(file, attribute, rule_kind):
    if file.extension in _SHELL_EXTENSIONS:
        return True
    return attribute == "srcs" and file.extension == "" and rule_kind in _SHELL_RULE_KINDS

def _by_path(files):
    return sorted({file.path: file for file in files}.values(), key = lambda file: file.path)

def _checked_and_generated(ctx):
    checked = []
    generated = []
    for attribute in _FILE_ATTRIBUTES:
        for file in _files_of(ctx, attribute):
            if _is_authored(file):
                if _is_shell(file, attribute, ctx.rule.kind):
                    checked.append(file)
            elif file.extension in _SHELL_EXTENSIONS:
                generated.append(file)
    return _by_path(checked), generated

def _dep_shell_files(ctx):
    files = []
    for dep in _targets(getattr(ctx.rule.attr, "deps", None)):
        files.extend(dep.files.to_list())
        files.extend(dep[DefaultInfo].default_runfiles.files.to_list())
    return [file for file in files if file.extension in _SHELL_EXTENSIONS]

def _context_files(ctx, checked, generated):
    own = {file.path: True for file in checked}
    return [file for file in _by_path(generated + _dep_shell_files(ctx)) if file.path not in own]

def _config_files(ctx):
    return [file for file in _lint_config_files(ctx) if file.path == _CONFIG_PATH]

def _shellcheck_aspect_impl(_target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]

    checked, generated = _checked_and_generated(ctx)
    if not checked:
        return [_empty_output_groups(transitive)]
    context = _context_files(ctx, checked, generated)
    config = _config_files(ctx)

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".shellcheck.sarif")
    arguments = ctx.actions.args()
    arguments.add("shellcheck")
    arguments.add("--shellcheck", ctx.file._shellcheck)
    arguments.add("--out", output)
    arguments.add_all(context, before_each = "--context")
    arguments.add_all(config, before_each = "--config")
    if ctx.rule.kind == "sh_library":
        arguments.add("--sourced-by-others")
    arguments.add("--")
    arguments.add_all(checked)
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = checked + context + _lint_config_files(ctx),
        outputs = [output],
        arguments = [arguments],
        mnemonic = "GavelShellCheckSARIF",
        progress_message = "Generating ShellCheck submission for %s" % ctx.label,
        tools = [ctx.file._shellcheck],
    )
    return [_submission_output_groups(output, transitive)]

shell_shellcheck_submission_aspect = aspect(
    implementation = _shellcheck_aspect_impl,
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE],
    attr_aspects = [
        "deps",
    ],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        "_shellcheck": attr.label(
            default = Label("@shellcheck//:shellcheck"),
            allow_single_file = True,
            cfg = "exec",
        ),
    },
)
