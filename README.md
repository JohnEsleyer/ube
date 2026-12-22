# Ube Native

An easier, faster-compiling systems/game prototyping language with a **hybrid two-output architecture**:

- **Primary backend (`ube build` / `ube run`):** Emits C99/C11 (one `.c` + `.h` per package) with `#line` directives, content-addressed `.o` caching, and optional `--lib` (`.so`/`.dylib`/`.dll`) for native hot reload with a Rust host.
- **Graduation tool (`ube eject`):** Emits clean, idiomatic, dependency-free Rust directly from the **pre-monomorphization** typed AST.

## Design Principles

- **Native value layout:** Stack structs by default, contiguous inline `[]Struct` slices, 64-bit native pointers, C-compatible ABI layout.
- **Easy Rust ownership:** Default immutable `let`, explicit `move x`, keyword loans (`view T`, `mut T`), deterministic RAII `Drop`, `T?`, `T ! E`, `?`, `or_else`, exhaustive `match` — no `'a` lifetime sigils.
- **Zero-friction Rust ejection:**
  - Named fields + optional `forward` method list (no anonymous struct embedding)
  - `Enum::Variant` with `::` everywhere
  - `thread::spawn` + `channel[T]()` (`Sender[T]`, `Receiver[T]`) + `try_recv()`
  - Explicit `Arena` value with `.reset()` (no implicit auto-arena loop magic)
  - `Pool[T]` / `Handle[T]` as a plain generic library type in `std/pool`
  - RAII `Drop` first, minimal `defer` fallback
  - `view s: string` -> `&str`, `view xs: []T` -> `&[T]`, `mut xs: []T` -> `&mut Vec<T>`

## Quick Start

```bash
go build -o ube ./cmd/ube
./ube check examples/game.ube
./ube build examples/game.ube -o game
./ube run examples/game.ube
./ube build --lib examples/hotlib.ube -o libhot.so
./ube eject examples/game.ube -o game.rs
```
