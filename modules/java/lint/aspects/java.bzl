"""Java/Kotlin submission aspects: PMD, CPD, SpotBugs, Error Prone and archtest.

archtest is a pure source-parsing wrapper and runs sandboxed. The four analyzers
are JVM tools; they are hermetized one by one by threading the Bazel JDK
toolchain onto each action (see the per-aspect notes) instead of relying on a
host java/JAVA_HOME.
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
load("@rules_java//java/common:java_info.bzl", "JavaInfo")
load("@rules_java//java/common:java_plugin_info.bzl", "JavaPluginInfo")

def _collect_java_srcs(ctx):
    srcs = []
    if hasattr(ctx.rule.attr, "srcs"):
        for src in ctx.rule.attr.srcs:
            srcs.extend(src.files.to_list())
    return [src for src in srcs if src.extension == "java"]

def _collect_srcjars(ctx):
    srcjars = []
    if hasattr(ctx.rule.attr, "srcs"):
        for src in ctx.rule.attr.srcs:
            srcjars.extend(src.files.to_list())
    return [src for src in srcjars if src.extension == "srcjar"]

def _java_runtime_output_jars(target):
    return [jar for jar in target[JavaInfo].runtime_output_jars if jar.extension == "jar"]

def _annotation_processors(ctx):
    plugin_data = []
    for plugin in getattr(ctx.rule.attr, "plugins", []):
        if JavaPluginInfo in plugin:
            plugin_data.append(plugin[JavaPluginInfo].plugins)
    for dep in getattr(ctx.rule.attr, "deps", []):
        if JavaPluginInfo in dep:
            plugin_data.append(dep[JavaPluginInfo].plugins)
        if JavaInfo in dep:
            plugin_data.append(dep[JavaInfo].plugins)
    jars = depset(transitive = [data.processor_jars for data in plugin_data])
    data_files = depset(transitive = [data.processor_data for data in plugin_data])
    classes = depset(transitive = [data.processor_classes for data in plugin_data])
    return struct(jars = jars, data = data_files, classes = classes)

def _jvm_env(java_runtime):
    return {
        "JAVA_HOME": java_runtime.java_home,
        "PATH": "/usr/bin:/bin",
    }

def _java_pmd_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if JavaInfo not in target:
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]

    srcs = _collect_java_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    java_runtime = ctx.toolchains["@bazel_tools//tools/jdk:runtime_toolchain_type"].java_runtime

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".pmd.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = depset(
            direct = srcs + _lint_config_files(ctx),
            transitive = [java_runtime.files],
        ),
        outputs = [output],
        arguments = [
            "pmd",
            "--pmd",
            ctx.file._pmd.path,
            "--out",
            output.path,
        ] + [src.path for src in srcs],
        mnemonic = "GavelJavaPMDSARIF",
        progress_message = "Generating PMD submission for %s" % ctx.label,
        env = _jvm_env(java_runtime),
        tools = [ctx.file._pmd],
    )

    return [_submission_output_groups(output, transitive)]

java_pmd_submission_aspect = aspect(
    implementation = _java_pmd_aspect_impl,
    attr_aspects = [
        "deps",
    ],
    toolchains = ["@bazel_tools//tools/jdk:runtime_toolchain_type", GAVEL_LINT_TOOLCHAIN_TYPE],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        "_pmd": attr.label(
            default = Label("@pmd//:bin/pmd"),
            allow_single_file = True,
            cfg = "exec",
        ),
    },
)

def _java_cpd_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if JavaInfo not in target:
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]

    srcs = _collect_java_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    java_runtime = ctx.toolchains["@bazel_tools//tools/jdk:runtime_toolchain_type"].java_runtime

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".cpd.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = depset(
            direct = srcs + _lint_config_files(ctx),
            transitive = [java_runtime.files],
        ),
        outputs = [output],
        arguments = [
            "cpd",
            "--pmd",
            ctx.file._pmd.path,
            "--out",
            output.path,
        ] + [src.path for src in srcs],
        mnemonic = "GavelJavaCPDSARIF",
        progress_message = "Generating CPD submission for %s" % ctx.label,
        env = _jvm_env(java_runtime),
        tools = [ctx.file._pmd],
    )

    return [_submission_output_groups(output, transitive)]

java_cpd_submission_aspect = aspect(
    implementation = _java_cpd_aspect_impl,
    attr_aspects = [
        "deps",
    ],
    toolchains = ["@bazel_tools//tools/jdk:runtime_toolchain_type", GAVEL_LINT_TOOLCHAIN_TYPE],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        "_pmd": attr.label(
            default = Label("@pmd//:bin/pmd"),
            allow_single_file = True,
            cfg = "exec",
        ),
    },
)

def _java_spotbugs_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if JavaInfo not in target:
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]
    if not _collect_java_srcs(ctx):
        return [_empty_output_groups(transitive)]

    jars = _java_runtime_output_jars(target)
    if not jars:
        return [_empty_output_groups(transitive)]

    java_runtime = ctx.toolchains["@bazel_tools//tools/jdk:runtime_toolchain_type"].java_runtime
    compile_jars = target[JavaInfo].transitive_compile_time_jars

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".spotbugs.sarif")
    arguments = ["spotbugs", "--spotbugs", ctx.file._spotbugs.path, "--out", output.path]
    for src in _collect_java_srcs(ctx):
        arguments.extend(["--src", src.path])
    arguments.extend(["--auxclasspath", ":".join([jar.path for jar in compile_jars.to_list()])])

    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = depset(
            direct = jars + _lint_config_files(ctx),
            transitive = [java_runtime.files, compile_jars],
        ),
        outputs = [output],
        arguments = arguments + [jar.path for jar in jars],
        mnemonic = "GavelJavaSpotBugsSARIF",
        progress_message = "Generating SpotBugs submission for %s" % ctx.label,
        env = _jvm_env(java_runtime),
        tools = [ctx.file._spotbugs],
    )

    return [_submission_output_groups(output, transitive)]

java_spotbugs_submission_aspect = aspect(
    implementation = _java_spotbugs_aspect_impl,
    attr_aspects = [
        "deps",
    ],
    toolchains = ["@bazel_tools//tools/jdk:runtime_toolchain_type", GAVEL_LINT_TOOLCHAIN_TYPE],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        "_spotbugs": attr.label(
            default = Label("@spotbugs//:bin/spotbugs"),
            allow_single_file = True,
            cfg = "exec",
        ),
    },
)

def _java_error_prone_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if JavaInfo not in target:
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]

    srcs = _collect_java_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    compilation = target[JavaInfo].compilation_info
    if compilation:
        classpath_jars = compilation.compilation_classpath.to_list()
    else:
        classpath_jars = target[JavaInfo].transitive_compile_time_jars.to_list()
    java_runtime = ctx.toolchains["@bazel_tools//tools/jdk:runtime_toolchain_type"].java_runtime

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".errorprone.sarif")

    classpath_str = ":".join([jar.path for jar in classpath_jars])

    args = [
        "--error-prone-jar",
        ctx.file._error_prone_jar.path,
        "--dataflow-jar",
        ctx.file._dataflow_jar.path,
        "--javac",
        java_runtime.java_home + "/bin/javac",
        "--out",
        output.path,
    ]
    if classpath_str:
        args.extend(["--classpath", classpath_str])
    processors = _annotation_processors(ctx)
    processor_jars = [ctx.file._checker_qual_jar] + processors.jars.to_list()
    args.extend(["--processor-path", ":".join([jar.path for jar in processor_jars])])
    processor_classes = processors.classes.to_list()
    if processor_classes:
        args.extend(["--processors", ",".join(processor_classes)])
    srcjars = _collect_srcjars(ctx)
    if srcjars:
        args.extend(["--srcjars", ":".join([srcjar.path for srcjar in srcjars])])
    args.extend([src.path for src in srcs])

    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = depset(
            direct = srcs + srcjars + classpath_jars + [ctx.file._error_prone_jar, ctx.file._dataflow_jar, ctx.file._checker_qual_jar] + _lint_config_files(ctx),
            transitive = [java_runtime.files, processors.jars, processors.data],
        ),
        outputs = [output],
        arguments = ["error-prone"] + args,
        mnemonic = "GavelJavaErrorProneSARIF",
        progress_message = "Generating Error Prone submission for %s" % ctx.label,
        env = _jvm_env(java_runtime),
    )

    return [_submission_output_groups(output, transitive)]

java_error_prone_submission_aspect = aspect(
    implementation = _java_error_prone_aspect_impl,
    attr_aspects = [
        "deps",
    ],
    toolchains = ["@bazel_tools//tools/jdk:runtime_toolchain_type", GAVEL_LINT_TOOLCHAIN_TYPE],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
        "_error_prone_jar": attr.label(
            default = Label("@error_prone//:error_prone.jar"),
            allow_single_file = True,
            cfg = "exec",
        ),
        "_dataflow_jar": attr.label(
            default = Label("@error_prone//:dataflow_errorprone.jar"),
            allow_single_file = True,
            cfg = "exec",
        ),
        "_checker_qual_jar": attr.label(
            default = Label("@error_prone//:checker_qual.jar"),
            allow_single_file = True,
            cfg = "exec",
        ),
    },
)

def _java_archtest_aspect_impl(target, ctx):
    transitive = _collect_dep_submissions(ctx)
    if JavaInfo not in target:
        return [_empty_output_groups(transitive)]
    if ctx.label.workspace_name:
        return [_empty_output_groups(transitive)]

    srcs = _collect_java_srcs(ctx)
    if not srcs:
        return [_empty_output_groups(transitive)]

    output = ctx.actions.declare_file(_safe_output_name(ctx.label) + ".archtest.sarif")
    ctx.actions.run(
        executable = gavel_lint_binary(ctx),
        inputs = srcs + _lint_config_files(ctx),
        outputs = [output],
        arguments = [
            "java-archtest",
            "--config",
            ".gavel/architecture.yml",
            "--out",
            output.path,
        ] + [src.path for src in srcs],
        mnemonic = "GavelJavaArchTest",
        progress_message = "Checking Java architecture for %s" % ctx.label,
    )

    return [_submission_output_groups(output, transitive)]

java_archtest_submission_aspect = aspect(
    implementation = _java_archtest_aspect_impl,
    toolchains = [GAVEL_LINT_TOOLCHAIN_TYPE],
    attr_aspects = [
        "deps",
    ],
    attrs = {
        "_lint_config": attr.label(default = Label("@@//:gavel_lint_config")),
    },
)
