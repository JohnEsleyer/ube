# Post-Mortem: Zed Highlighting Disappeared After `use`/`export` Grammar Update

**Date:** 2026-12-29  
**Component:** `editors/zed-ube`  
**Status:** Resolved

## Summary

After adding `use` and `export` support to the Ube lexer/parser and Tree-sitter grammar, syntax highlighting for all `.ube` files disappeared in Zed.

The root cause was a version mismatch: `editors/zed-ube/languages/ube/highlights.scm` referenced the new `use` and `export` tokens, but `editors/zed-ube/extension.toml` still pinned Zed to the old grammar commit `87d6741`, which did not define those tokens. Zed rejected the entire highlights query when it encountered the unknown token, so no highlighting loaded at all.

## Symptoms

- `.ube` files opened without any syntax highlighting.
- Tree-sitter parsing still appeared to work, but the language failed to load.
- Zed log (`~/.local/share/zed/logs/Zed.log`) showed repeated errors:

```text
ERROR [language::language_registry] failed to load language Ube:
Error loading highlights.scm
    Query error at 23:4. Invalid node type "use"
```

## Root Cause

1. The new grammar commit added `$.use_clause`, `$.export_clause`, and the anonymous keyword tokens `"use"` and `"export"`.
2. `editors/zed-ube/grammars/ube` was created from the new grammar commit (`9974471`) by the update script, but Zed checked out the grammar repository at the commit listed in `extension.toml` (`87d6741`).
3. `highlights.scm` was updated in the same change to highlight `"use"` and `"export"`.
4. In Tree-sitter highlight queries, unknown node/token names are fatal query errors. Since the query failed at line 23, the whole `highlights.scm` file was rejected, removing highlighting for every Ube construct.

## Fix

- Updated `editors/zed-ube/extension.toml`:

```diff
-commit = "87d6741af8fecc6d825d2cb2edeeef72f654404d"
+commit = "9974471500e03f17e462624dd31a467283dda820"
```

- Checked out the same grammar commit locally in `editors/zed-ube/grammars/ube` so the working tree matches the extension manifest.
- Committed in the main repository as `29ea6d7` (`Update Zed extension grammar to use/export commit`).

## Verification

After reloading/reinstalling the dev extension, Zed loads `highlights.scm` against the grammar containing `use`/`export`, and highlighting is restored.

## Prevention

- Whenever a grammar change adds new tokens or changes node types, update `extension.toml`'s `commit` in the same commit as the `highlights.scm`/outline/fold query changes.
- Keep the grammar source commit, the grammar checkout under `grammars/<name>`, and the `commit` field in `extension.toml` aligned.
- After changing Zed queries or grammar, check `~/.local/share/zed/logs/Zed.log` for `failed to load language` / `Query error` messages before assuming the extension loaded.
- Prefer adding new query tokens only after the corresponding grammar commit exists and is referenced by the extension.
