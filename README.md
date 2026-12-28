# Ube (`0.0.1-alpha`)

A contract-walled, typed-flow programming language built for human clarity in the AI coding era.

> Every file is a single sealed `world`, `contract`, or `unit`. Units communicate only across formal contracts (`require`, `ensure`, `uses`), execution flow is a statically typed forward DAG (`step`, `next`, `branch`, `route`, `repeat`, `call`, `done`, `fail`), and plain-English narratives (`summary`, `intent`, `#tags`) are first-class AST nodes.

## Features

- **Sealed Contract Walls (`contract` + `world`)** — explicit types, signatures, `require`/`ensure` clauses, and `uses` capabilities (`pure` or named effects). Wired together in a single `world.ube`.
- **One File = One Unit (`unit`)** — no free-form file imports or shared helper sprawl; embedded `verify` tests live right inside each unit.
- **Statically Typed Execution Flow** — functions are explicit forward-only step graphs checked for reachability (`E0701`), cycles (`E0702`), closed paths (`E0703`), effect purity (`E0704`), and port isolation (`E0705`).
- **First-Layer Narratives** — mandatory `summary`, `intent`, and `step` descriptions (`E0601`) power terminal maps, storyboards, tag search, and **Ube Lens**.
- **Multiple Targets** — C11 native (`ube build` / `run` / `verify` with `--trace`), Safe Rust (`ube eject`), and WASI Preview 2 WIT (`ube emit-wit`).

## Quick Start

```bash
go build -o ube ./cmd/ube

./ube check examples/shop
./ube map examples/shop
./ube story examples/shop
./ube search examples/shop "#billing"
./ube slice examples/shop PricingEngine
./ube verify examples/shop
./ube emit-wit examples/shop
./ube eject examples/shop -o shop.rs
./ube ui examples/shop
```

## CLI Commands

| Command | Description |
|---|---|
| `ube check <dir\|file>` | Parse and verify contracts, effects, and typed step DAGs |
| `ube map <dir\|file> [--json]` | Print the world graph and contract walls |
| `ube story <dir\|file> [unit]` | Print the comments-only narrative storyboard |
| `ube search <dir\|file> <query>` | Search summaries, intents, steps, and `#tags` |
| `ube slice <dir\|file> <unit>` | Emit minimal contract-bounded context for AI |
| `ube verify <dir\|file> [--trace]` | Compile and run embedded `verify` tests with contract traps |
| `ube build <dir\|file> [-o out]` | Compile project to a native binary via C11 |
| `ube run <dir\|file> [--trace]` | Compile and execute the world entry |
| `ube emit-wit <dir\|file> [-o out]` | Emit WASI Preview 2 `.wit` interfaces |
| `ube eject <dir\|file> [-o out]` | Eject project to safe Rust traits and modules |
| `ube ui <dir\|file> [--addr :7777]` | Launch the embedded **Ube Lens** web explorer |
| `ube explain <E0xxx>` | Explain a diagnostic code |

## Example Layout (`examples/shop/`)

```text
examples/shop/
├── world.ube                 # Wires units to contracts
├── contracts/
│   ├── pricing.ube           # Sealed Pricing contract (require/ensure/uses)
│   └── tax_table.ube         # Sealed TaxTable contract
└── units/
    ├── pricing.ube           # PricingEngine unit + verify test
    └── tax_service.ube       # TaxService unit + verify test
```

## Editor Extensions

- **VS Code:** run `./install_vscode.sh` (`editors/vscode-ube-native/`).
- **Zed:** install as a dev extension from `editors/zed-ube/` (includes Tree-sitter grammar, folding, outline, and minimal `UBE` file icon).

## Version

`0.0.1-alpha`
