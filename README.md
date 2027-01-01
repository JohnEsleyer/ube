# Ube (`0.0.1-alpha`)

A contract-walled, typed-flow programming language built so a codebase never becomes a black box for humans in the age of AI.

> Every file is a single sealed `world`, `contract`, or `unit`. Units communicate only across formal contracts (`require`, `ensure`, `uses`), execution flow is a statically typed forward DAG (`step`, `next`, `branch`, `route`, `repeat`, `call`, `done`, `fail`), and plain-English narratives (`summary`, `intent`, `#tags`) are first-class AST nodes.

## Philosophy: Never a Black Box

AI can generate code rapidly, but humans still own correctness, boundaries, and change. Ube treats **human readability as a compiler-enforced property**:

- **Plain English is Layer 1** — mandatory `summary`, `intent`, and `step` descriptions (`E0601`) live inside the AST and drive maps, storyboards, search, and **Ube Lens** so narratives never drift from code.
- **Sealed walls, explicit doors** — no free-form file imports; units stay import-free and dependencies cross formal contracts wired in `world.ube`.
- **Visible execution flow** — explicit forward-only typed step DAGs checked for reachability, cycles, closed paths, and port isolation.
- **Honest effects and boundaries** — `require`/`ensure` contract traps and explicit `uses pure` vs named capabilities.
- **No lock-in** — eject to safe Rust (`ube eject`) or emit WASI Preview 2 interfaces (`ube emit-wit`).

Read the full manifesto in [PHILOSOPHY.md](PHILOSOPHY.md).

## Features

- **Sealed Contract Walls (`contract` + `world`)** — explicit types, signatures, `require`/`ensure` clauses, and `uses` capabilities (`pure` or named effects). Wired together in a single `world.ube`.
- **One File = One Unit (`unit`)** — no free-form file imports or shared helper sprawl; embedded `verify` tests live right inside each unit.
- **Libraries Cross the Wall, Not the File** — packages are declared in `ube.toml`, pulled in only by `world.ube` via `use <pkg> [as <alias>]`, and bound to contracts across the wall with `needs { Contract: alias::Unit }`. Units remain 100% import-free.
- **Explicit Encapsulation (`export`)** — libraries expose only `export contract <Name>` / `export unit <Name>`. Internal helper contracts and units stay private and invisible to consumers' maps, slices, and generated symbols. Contract-only libraries without a `world.ube` export all contracts automatically.
- **Three Library Categories** — pure Ube libraries (`contracts/` + `units/`), contract-only interfaces (`contracts/` only), and foreign/capability libraries (`.ube` contract + target-specific adapters).
- **Foreign Adapters** — `[foreign.nativec]`, `[foreign.rustgen]`, and `[foreign.witgen]` configure C11 shim compilation/linking, Rust wrapper delegation, and WASI Preview 2 WIT imports. Contract `require`/`ensure` traps wrap the foreign boundary automatically.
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
| `ube ui <dir\|file> [--addr :7777] [--headless] [--cors origin]` | Launch **Ube Lens** web explorer or headless JSON/text API |
| `ube explain <E0xxx>` | Explain a diagnostic code |

## Headless Ube Lens API

Run `ube ui <dir|file> --headless` to serve only the **Ube Lens** API (with CORS defaulting to `*`; pass `--cors <origin>` to restrict or `--cors none` to disable) so you can build your own UI. You can also embed it from Go via `ui.NewHandler(proj, m, ui.Options{Headless: true})`.

| Endpoint | Description |
|---|---|
| `GET /api` (and `GET /` in headless mode) | API metadata, counts, and endpoint catalog |
| `GET /api/health` | Health status and mode |
| `GET /api/map` | Full Glass-Box IR (`*.ubemap.json`) |
| `GET /api/world` | World metadata, `uses`, `exports`, `entry`, and bindings |
| `GET /api/units[?pkg=&tag=&implements=]` | List visible units (`[]` when empty) |
| `GET /api/units/{name}` | Single unit by name or `pkg::name` |
| `GET /api/contracts[?pkg=&tag=&foreign=]` | List visible contracts (`[]` when empty) |
| `GET /api/contracts/{name}` | Single contract by name or `pkg::name` |
| `GET /api/story[?unit=&fn=&with_contracts=&format=json\|text]` | Narrative storyboard |
| `GET /api/search?q=<query>[&kind=]` | Search narratives, steps, units, contracts, and `#tags` |
| `GET /api/slice?unit=<name>[&step=&format=json\|text]` | Contract-bounded AI slice |
| `GET /api/source?unit=\|contract=<name>[&pkg=&line=&end=&format=json\|text]` | Source snippet (encapsulation-safe; private library files are hidden) |

## Libraries & Packages

Every library is just another Ube project with a `ube.toml` manifest, contracts, optional units, and a world surface. Units never import anything; all package resolution and wiring happens in `world.ube`.

```toml
[package]
name = "shop"
version = "0.1.0"

[dependencies]
money = { path = "../libs/money" }

[foreign.nativec]
sources = ["native/shim.c"]
cflags  = ["-O2"]
ldflags = ["-lm"]

[foreign.rustgen]
crate  = "host_clock"
module = "shim"

[foreign.witgen]
package = "wasi:clocks@0.2.0"
import  = true
```

A library world declares its public wall and keeps internal helpers private:

```ube
world MoneyLib {
    summary "Exact fixed-point money arithmetic."
    export contract Money
    export unit DecimalMoney

    unit BankersRound implements RoundingHelper
    unit DecimalMoney implements Money needs { RoundingHelper: BankersRound }
}
```

An app world pulls in packages and binds their exported implementations or foreign contracts:

```ube
world Shop {
    summary "Shop billing application."
    use money as cash

    unit Checkout implements Billing needs {
        Money: cash::DecimalMoney,
    }
    entry Checkout::fee
}
```

Supported library categories:

1. **Pure Ube libraries** — `contracts/` + `units/` compiled directly to C11 and Rust.
2. **Contract-only interfaces** — `contracts/` only, ready for swappable implementations.
3. **Foreign / capability libraries** — a `.ube` contract backed by a target-specific adapter (C11 shim, Rust wrapper module, or WASI Preview 2 import). `nativec` generates vtable wrappers with runtime `require`/`ensure` traps around the foreign calls.

Path dependencies are resolved recursively with cycle detection. Registry dependencies are rejected until registry support lands.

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
