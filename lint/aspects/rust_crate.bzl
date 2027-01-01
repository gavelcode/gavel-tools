"""Crate facts the Rust aspects read from rule attributes.

Mirrors how rules_rust picks the crate root and names a crate, without loading
rules_rust or reading its providers, so the same code serves rules_rust, rules_rs
and any other redistribution of those rules.
"""

def rust_sources(ctx):
    """The .rs files a Rust target compiles, its crate root included.

    Args:
        ctx: the aspect context of a Rust target.

    Returns:
        A list of the .rs Files of its `srcs` and of its `crate_root`.
    """
    sources = []
    if hasattr(ctx.rule.attr, "srcs"):
        for src in ctx.rule.attr.srcs:
            sources.extend([file for file in src.files.to_list() if file.extension == "rs"])
    declared = getattr(ctx.rule.file, "crate_root", None)
    if declared and declared not in sources:
        sources.append(declared)
    return sources

def _shortest(sources, basename):
    shortest = None
    for source in sources:
        if source.basename == basename and (not shortest or len(source.dirname) < len(shortest.dirname)):
            shortest = source
    return shortest

def _is_binary(ctx):
    if ctx.rule.kind == "rust_binary":
        return True
    return ctx.rule.kind == "rust_test" and not getattr(ctx.rule.attr, "use_libtest_harness", True)

def rust_crate_root(ctx):
    """The root file of a Rust target, chosen as rules_rust chooses it.

    Args:
        ctx: the aspect context of a Rust target.

    Returns:
        The crate root File, or None when the target has no sources to choose from.
    """
    declared = getattr(ctx.rule.file, "crate_root", None)
    if declared:
        return declared
    sources = rust_sources(ctx)
    if len(sources) == 1:
        return sources[0]
    name = ctx.rule.attr.name
    crate_name = getattr(ctx.rule.attr, "crate_name", "") or name
    default = "main.rs" if _is_binary(ctx) else "lib.rs"
    for basename in [default, name + ".rs", crate_name + ".rs"]:
        found = _shortest(sources, basename)
        if found:
            return found
    return None

def rust_crate_name(ctx):
    """The name `use` paths refer to: the explicit crate_name, else the target name.

    Args:
        ctx: the aspect context of a Rust target.

    Returns:
        The crate name, with `-` and `/` of the target name turned into `_`.
    """
    explicit = getattr(ctx.rule.attr, "crate_name", "")
    if explicit:
        return explicit
    return ctx.label.name.replace("-", "_").replace("/", "_")
