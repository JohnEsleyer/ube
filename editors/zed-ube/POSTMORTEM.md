# Post-Mortem: Zed Dev Extension `compiling grammar 'ube'` Failure

**Date:** 2026-12-28  
**Component:** `editors/zed-ube` & `editors/tree-sitter-ube`  
**Status:** Resolved

## Summary

Installing `editors/zed-ube` as a dev extension in Zed failed with:

```text
Failed to install dev extension: compiling grammar 'ube'
```

Two separate issues were found and fixed:

1. **Grammar directory collision (primary install error):** Zed expected to clone the grammar repository into `editors/zed-ube/grammars/ube`, which already existed as a local non-clone repository.
2. **Tree-sitter precedence conflicts:** Running `tree-sitter generate` on `grammar.js` failed with unresolved shift/reduce conflicts on `done_stmt` and `assert_stmt`.

## Root Cause 1: Grammar Directory Collision

From `~/.local/share/zed/logs/Zed.log`:

```text
grammar directory ".../editors/zed-ube/grammars/ube" already exists,
but is not a git clone of 'file:///.../editors/zed-ube/grammars/ube'
```

When Zed installs a dev extension, it clones the `[grammars.ube]` Git repository into `<extension>/grammars/ube`. Keeping the source repository at that exact path caused Zed to abort before compiling.

### Fix
- Moved the grammar Git repository from `editors/zed-ube/grammars/ube` to `editors/tree-sitter-ube`.
- Removed the empty `editors/zed-ube/grammars` directory so Zed can clone into it cleanly.
- Updated `repository` in `editors/zed-ube/extension.toml` to `file:///.../editors/tree-sitter-ube`.

## Root Cause 2: Tree-sitter Precedence Conflicts

Running `tree-sitter generate` in `editors/tree-sitter-ube` reported two unresolved conflicts:

- **`done_stmt`:** `done` followed by `optional($._expr)` and `optional(';')` conflicted when the next token was `(`.
- **`assert_stmt`:** `assert _expr` followed by `optional($.string_literal)` and `optional(';')` conflicted when the next token was `"`.

### Fix
- Wrapped both rules in `prec.right(...)` in `editors/tree-sitter-ube/grammar.js`:
  - `done_stmt: ($) => prec.right(seq('done', optional($._expr), optional(';')))`
  - `assert_stmt: ($) => prec.right(seq('assert', $._expr, optional($.string_literal), optional(';')))`
- Re-ran `bun run generate` cleanly, generating `src/parser.c` and Tree-sitter headers.
- Committed the changes in `editors/tree-sitter-ube` (`87d6741af8fecc6d825d2cb2edeeef72f654404d`) and updated `commit` in `editors/zed-ube/extension.toml`.

## Follow-Up / Takeaways
- Never store a grammar's source repo inside `<extension>/grammars/<name>` — keep it in a separate directory or repository.
- Always run `tree-sitter generate` and commit the resulting grammar before bumping `extension.toml`'s commit SHA.
- Minor non-blocking cleanup remaining: two unnecessary conflict entries in `grammar.js` (`assign_stmt`/`_expr` and `_base_type`/`struct_literal`).
