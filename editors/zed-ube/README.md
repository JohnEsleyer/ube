# Ube Extension for Zed

Native Tree-sitter extension for **Ube `0.0.1-alpha`** (`.ube`), including:

- Syntax highlighting for `world`, `contract`, `unit`, typed `step` flows, `require`/`ensure`, `uses`, `view`/`mut`/`move`, `#tags`, and `call Contract::fn`
- Code folding (`folds.scm`) so every `step` folds cleanly to its plain-English summary
- Symbol Outline (`outline.scm`) surfacing `world`, `contract`, `unit`, `fn`, `step`, and `verify`
- Auto-indentation & bracket matching (`indents.scm`, `brackets.scm`, `config.toml`)

## Test the Tree-sitter Grammar Locally
```bash
cd editors/zed-ube/grammars/ube
bun install
bun run generate
```

## Install as a Dev Extension in Zed
1. Publish `editors/zed-ube/grammars/ube` as a Git repository (e.g. `tree-sitter-ube`) and update `repository` + `commit` in `editors/zed-ube/extension.toml`.
2. Open Zed → Command Palette → **`zed: install dev extension`**.
3. Select the `editors/zed-ube` directory.
