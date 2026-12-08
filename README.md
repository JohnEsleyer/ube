
# The Ube Programming Language

<div align="center">

<img src="editors/vscode/icons/ube.svg" width="128" height="128" alt="Ube Logo">

**The Component Systems Language for native WebAssembly components, games, and high-throughput backends.**
*100% WebAssembly Component Model Native • WASI 0.2 Default • Zero GC • Clean like Go*

[![Version](https://img.shields.io/badge/version-2.0.0-9333ea.svg)](https://github.com/JohnEsleyer/ube/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Target](https://img.shields.io/badge/target-wasm32--wasi-654ff0.svg)](https://wasi.dev)
[![Architecture](https://img.shields.io/badge/architecture-direct%20wasm%20binary-9333ea.svg)](https://github.com/JohnEsleyer/ube)

</div>

---

## Table of Contents

- [What Ube Is](#what-ube-is)
- [What Ube Is Not](#what-ube-is-not)
- [The Memory Model in One Page](#the-memory-model-in-one-page)
- [Installation & Toolchain](#installation--toolchain)
- [Language Tour & Syntax Reference](#language-tour--syntax-reference)
  - [1. Variables, Mutability & Types](#1-variables-mutability--types)
  - [2. Ownership: move Semantics & view Parameters](#2-ownership-move-semantics--view-parameters)
  - [3. Functions, Receivers & Methods](#3-functions-receivers--methods)
  - [4. Anonymous Struct Embedding](#4-anonymous-struct-embedding)
  - [5. Tagged Enums & Pattern Matching](#5-tagged-enums--pattern-matching)
  - [6. Error Handling & Optionals](#6-error-handling--optionals)
  - [7. Strings, Slicing & StringBuilder](#7-strings-slicing--stringbuilder)
  - [8. Arrays, Slices & Coercion](#8-arrays-slices--coercion)
  - [9. Regional Bump Arenas](#9-regional-bump-arenas)
  - [10. Generational Entity Pools](#10-generational-entity-pools)
  - [11. Concurrency, Tasks & Channels](#11-concurrency-tasks--channels)
  - [12. Generics & Trait Bounds](#12-generics--trait-bounds)
  - [13. Traits & Dynamic Dispatch](#13-traits--dynamic-dispatch)
  - [14. Sandboxed Host Imports](#14-sandboxed-host-imports)
- [Packages, Standard Library & Imports](#packages-standard-library--imports)
- [Developer CLI Toolchain](#developer-cli-toolchain)
- [Memory Profiling & Diagnostics (`--mem-trace`)](#memory-profiling--diagnostics---mem-trace)
- [Working With LLMs](#working-with-llms)
- [Editor Integration (VS Code & LSP)](#editor-integration-vs-code--lsp)
- [Running the Test Suite](#running-the-test-suite)
- [License](#license)

---

## What Ube Is

Ube is a statically typed, memory-safe systems language that compiles **directly to WebAssembly bytecode** with no external compiler toolchain — no Clang, LLVM, GCC, Zig, or Emscripten.

It borrows deliberately from three neighbours:

- **The concurrency model and surface syntax of Go** — `let`, `mut`, `spawn`, `Chan[T]`, `select`, receiver methods.
- **The memory determinism of C** — no garbage collector, no pauses, deterministic scope exit.
- **The safety guarantees of Rust** — single ownership, explicit `move` transfers, non-escaping read-only `view` loans, and use-after-move rejection, without lifetime annotations, borrow-checker diagnostics, or header/implementation splits.

Every language construct lowers to WebAssembly instructions directly. There is no intermediate C generation step and no text `.wat` representation:

| Language Feature | Native WebAssembly Implementation | Status |
| :--- | :--- | :---: |
| Arithmetic & Bitwise | Direct Wasm numeric opcodes (`i32.add`, `i64.mul`, `f32.sub`, …) | ✅ |
| Precision IEEE-754 Floats | Scientific/decimal formatting, `NaN`, `+Inf`, `-Inf`, `-0.0` sign-bit handling | ✅ |
| Structured Control Flow | `block`, `loop`, `br`, `br_if`, `if/else` | ✅ |
| Modular Wasm IR Pipeline | Linear intermediate representation + virtual scratch local allocator (`LocalPool`) | ✅ |
| Single-Threaded Concurrency | WASI cooperative microtasks, lock-free ring buffers (`Chan[T]`, `select`) | ✅ |
| Structs & Mut Receivers | Shadow stack & linear memory pointer offsets | ✅ |
| Ownership & Views | Compile-time affine `move` tracking + non-escaping `view` parameters | ✅ |
| Dynamic Slices (`[]T`) | Arena-backed fat pointer header `{ptr, len, cap}` | ✅ |
| Regional Arenas (`arena`) | Global `__arena_pointer` recorded on entry, unwound on exit | ✅ |
| Tagged Enums & Matching | Discriminant tag header + payload union + branch jump table | ✅ |
| Monomorphized Generics | Specialization into concrete zero-overhead Wasm functions | ✅ |
| Dynamic Trait Dispatch | Page 0 vtables + fat pointer `{vtable_ptr, data_ptr}` + `call_indirect` | ✅ |
| Optionals & Results | Discriminated memory wrappers `{has_val/is_ok, payload}` | ✅ |

## What Ube Is Not

Worth stating explicitly, because the surface syntax invites the wrong expectations:

- **Not a general-purpose replacement for Rust or C++.** If you need `unsafe`, raw pointers, SIMD intrinsics, or hand-tuned allocation, Ube deliberately forbids all of it. That is a design choice, not a gap.
- **Not a scripting language.** There is no REPL, no eval, no dynamic dispatch by name.

---

## The Memory Model in One Page

Ube has three storage tiers and no garbage collector. Every allocation belongs to exactly one tier, decided by its lexical position:

```
┌──────────────────────────────────────────────────────────────────────────┐
│  TIER 1 — STACK VALUES                                                   │
│  Primitives (i32, f32, bool), fixed-size arrays ([N]T).                  │
│  Push/pop with function frame activation on the Wasm stack.              │
├──────────────────────────────────────────────────────────────────────────┤
│  TIER 2 — REGIONAL BUMP ARENAS  (arena { ... })                          │
│  Dynamic slices ([]T), string concatenation, scratch buffers.            │
│  • O(1) bump allocation.                                                 │
│  • Scope exit reclaims the entire scratch region in one instruction.     │
│  • Escaping data must be rescued with promote().                         │
├──────────────────────────────────────────────────────────────────────────┤
│  TIER 3 — GENERATIONAL ENTITY POOLS  (Pool[T])                           │
│  Long-lived entities, game state, dynamic graphs.                        │
│  • O(1) slot allocation returning a generational Handle[T].              │
│  • Despawn invalidates stale handles; get() returns none.                │
└──────────────────────────────────────────────────────────────────────────┘
```

Two invariants fall out of this and are enforced at compile time:

1. **The upward reference invariant** — an inner arena cannot assign a slice or string to a variable declared in an outer region, cannot call mutating methods on outer slices, and cannot return unpromoted arena data. Data crosses the boundary only through `promote(x)`, which deep-copies into the parent arena.
2. **The flat invariant** — values crossing a `spawn` boundary or travelling through a `Chan[T]` must be *flat*: primitives, fixed arrays of flat types, or structs/enums whose fields are all flat. `string`, `[]T`, `StringBuilder`, and `Pool[T]` are rejected. This is what makes `spawn` data-race-free by construction — there is no shared mutable heap between tasks.

---

## Installation & Toolchain

### Option 1: Automated Shell Installer (macOS & Linux)

```sh
curl -sSL https://raw.githubusercontent.com/JohnEsleyer/ube/main/install.sh | bash
```

### Option 2: Build From Source (Requires Go 1.18+)

```sh
git clone https://github.com/JohnEsleyer/ube.git
cd ube
go build -o bin/ube ./cmd/ube
sudo cp bin/ube /usr/local/bin/ube
```

Verify your installation:

```sh
ube version
```

> **Note:** `ube run` embeds a Wasmtime runtime via Cranelift JIT. If the embedded runtime is unavailable on your platform, `run` falls back to a `wasmtime` binary on `$PATH`.

---

## Language Tour & Syntax Reference

### 1. Variables, Mutability & Types

Bindings are **strictly immutable by default**. Use `let mut` for mutable bindings:

```ube
package main

fn main() {
    // Immutable by default
    let year: i32 = 2026
    let pi: f32 = 3.14159
    let active: bool = true

    // Type inference
    let name = "Ube"

    // Mutable variable
    let mut score = 100
    score += 25
    score *= 2
    println(score) // 250
}
```

#### Sized Primitive Types

- **Signed Integers**: `i8`, `i16`, `i32`, `i64`
- **Unsigned Integers**: `u8`, `u16`, `u32`, `u64`
- **Floats**: `f32`, `f64`
- **Boolean**: `bool` (`true`, `false`)
- **String**: `string` (UTF-8 byte sequence, arena-allocated)
- **Void**: `void` (return type for procedures)

The literal `null` is forbidden — use `none` for optionals. The keyword `unsafe` is rejected by the lexer outright.

---

### 2. Ownership: move Semantics & view Parameters

Ube has two kinds of values:

- **Copy types** — primitives, `bool`, and fixed arrays of copy types. Assignment duplicates them; `move` is not required.
- **Affine types** — `string`, `[]T`, `StringBuilder`, `Pool[T]`, handles, and structs/enums containing affine fields. They have exactly one owner.

Ownership moves explicitly with the `move` keyword:

```ube
package main

fn main() {
    let a = "Sweet Roots"
    let b = move a    // Ownership of the string moves to 'b'
    // println(a)     // COMPILE ERROR: use of moved value 'a'
    println(b)        // OK

    let mut message = "hello"
    let old = move message // 'message' is moved
    message = "world"      // Reassignment reactivates 'message'
    println(old)           // hello
    println(message)       // world
}
```

`move` is a keyword, not a function: write `move value`, never `move(value)`. It is required at every ownership boundary: assignment, struct/tuple/collection construction, channel sends, pool insertion, and calls to consuming parameters.

The complete rule set:

1. **Explicit moves** — assigning a non-copy variable transfers ownership with `move`.
2. **Reactivation** — assigning a fresh value into a previously moved mutable variable makes it usable again.
3. **Move on argument pass** — passing a non-copy variable to a function parameter that takes ownership consumes it with `move`.
4. **Loans do not move** — `mut` parameters are temporary mutable loans, and `view` parameters are temporary read-only loans. The caller keeps ownership.
5. **Loop boundary invariant** — a variable declared outside a loop cannot be moved inside the loop body, preventing use-after-move on subsequent iterations.
6. **No projection consumption** — accessing a sub-field or index (`p.name`, `s[0]`) does not consume the root aggregate.

#### Read-only `view` parameters

A `view` parameter borrows an argument without consuming it or copying it. The caller keeps ownership and may use the value after the call:

```ube
package main

fn count_items(view tokens: []string) -> i32 {
    let mut total = 0
    for token in tokens {
        if token.len > 0 {
            total += 1
        }
    }
    return total
}

fn main() {
    let words = []string{"sys", "wasm", "ube"}
    println(count_items(words)) // 3
    println(words.len)          // 3: caller still owns the slice
    println(words[0])           // sys
}
```

Views can be forwarded to other `view` parameters. They are **second-class**, so they cannot escape or become stored aliases. A view cannot be:

- returned from the function,
- stored in a struct, slice, array, tuple, channel, or pool,
- moved, promoted, reassigned, or mutated through,
- captured by `spawn`,
- combined with `mut` (`mut view` is rejected),
- used on struct fields or `let` bindings.

```ube
package main

fn escape(view tokens: []string) -> []string {
    return tokens               // ERROR: cannot return view parameter
}

fn store(view tokens: []string) {
    let mut all = []string{}
    all.push(tokens)            // ERROR: cannot push view parameter
}

fn forward(view items: []string) -> i32 {
    return count_items(items)   // OK: nested view forwarding
}
```

Use `view` for read-only inspection of large structs, slices, and strings. Use `mut` when the callee must change the caller's value in place. Use `move` only when the callee becomes the new owner.

---

### 3. Functions, Receivers & Methods

```ube
package main

struct Rectangle {
    width: i32,
    height: i32
}

// Top-level function
fn add(a: i32, b: i32) -> i32 {
    return a + b
}

// Value receiver (copies the struct)
fn (r Rectangle) area() -> i32 {
    return r.width * r.height
}

// View receiver (read-only loan, no copy)
fn (view r Rectangle) perimeter() -> i32 {
    return 2 * (r.width + r.height)
}

// Mutable receiver (temporary mutable loan)
fn (mut r Rectangle) scale(factor: i32) {
    r.width *= factor
    r.height *= factor
}

fn main() {
    let mut rect = Rectangle{ width: 10, height: 5 }
    println(rect.area())      // 50
    println(rect.perimeter()) // 30

    rect.scale(2)
    println(rect.area())      // 200
}
```

A value receiver copies the struct; `mut` and `view` receivers borrow it without copying. `mut` allows mutation, while `view` is read-only. Both loans leave the caller as owner.

---

### 4. Anonymous Struct Embedding

```ube
package main

struct Position {
    x: f32,
    y: f32
}

struct Player {
    id: i32,
    Position // Embedded anonymously
}

fn main() {
    let p = Player{
        id: 1,
        Position: Position{ x: 10.0, y: 20.0 }
    }

    // Promoted field access:
    println(p.x)          // 10.0
    println(p.Position.y) // 20.0
}
```

Promoted field access works through arbitrary embedding depth and is resolved statically.

**Methods on embedded structs are also promoted**, mirroring Go's behavior:
`player.translate(...)` dispatches to `Transform3D.translate` with the embedded
field's storage as receiver, so mutations land in the outer struct's inline
`Transform3D` slot rather than the outer struct's first bytes. If two embedded
structs both declare the same method name, the call is rejected as ambiguous —
qualify the call (`player.Transform3D.translate(...)`) to disambiguate.

**Float presentation:** string interpolation of `f32`/`f64` values formats with
full decimal precision, dispatched directly to `__f64_to_str` with IEEE-754
support for `NaN`, `+Inf`, `-Inf`, and `-0.0` sign-bit preservation.

---

### 5. Tagged Enums & Pattern Matching

Enums are tagged unions carrying arbitrary payloads. Pattern matching is verified for exhaustiveness at compile time:

```ube
package main

enum Action {
    Move(f32, f32),
    Attack(i32),
    UseItem(string),
    Idle
}

fn handle_action(act: Action) {
    match act {
        Move(x, y) => println(f"Moving to {x}, {y}"),
        Attack(dmg) => println(f"Attacking with damage {dmg}"),
        UseItem(name) => println(f"Used item: {name}"),
        Idle => println("Player is idle")
    }
}
```

---

### 6. Error Handling & Optionals

No exceptions and no hidden runtime panics. Errors and absence are both first-class values:

```ube
package main

// Result type: T ! E
fn parse_port(code: i32) -> i32 ! string {
    if code < 1024 || code > 65535 {
        return error("port must be between 1024 and 65535")
    }
    return code
}

// Optional type: T?
fn find_user(id: i32) -> string? {
    if id == 42 {
        return "Aria"
    }
    return none
}

fn boot() -> i32 ! string {
    let port = parse_port(8080)?
    return port
}

fn main() {
    let port = parse_port(-1) or_else 3000
    println(port) // 3000

    if let user = find_user(42) {
        println(f"Found user: {user}")
    } else {
        println("User not found")
    }
}
```

`?` propagates a `Result` error to the caller. `or_else` unwraps either an optional or a result to a fallback value. `if let` unwraps either into a scoped binding.

---

### 7. Strings, Slicing & StringBuilder

```ube
package main

fn main() {
    let title = "WebAssembly"
    let slice = title[0:4] // "WebA"
    println(slice)

    // Formatted interpolation
    let frame = 60
    println(f"Rendered: {title} at {frame} FPS")

    // Dynamic builder
    let mut sb = StringBuilder.new(32)
    sb.append_str("Score: ")
    sb.append_int(100)
    sb.append_char(33) // '!'
    println(sb.to_string()) // "Score: 100!"
}
```

`StringBuilder` is arena-backed. Its growth and conversion are compiled to direct Wasm instructions rather than library calls.

---

### 8. Arrays, Slices & Coercion

- **Fixed Arrays (`[N]T`)**: stack-allocated, fixed length, copyable if the element type is copyable.
- **Dynamic Slices (`[]T`)**: arena-backed, dynamically grown via geometric resizing.
- **Coercion**: fixed arrays coerce automatically to dynamic slice parameters.

```ube
package main

fn sum_slice(vals: []i32) -> i32 {
    let mut total = 0
    for v in vals {
        total += v
    }
    return total
}

fn main() {
    let arr = [3]i32{10, 20, 30}
    println(sum_slice(arr)) // Coerces [3]i32 -> []i32: prints 60
    let mut s = []i32{}
    s.push(1)
    s.push(2)
    s.push(3)
    println(s.len) // 3

    if let popped = s.pop() {
        println(popped) // 3
    }
}
```

---

### 9. Regional Bump Arenas

Allocations inside an `arena` block are wiped instantly by unwinding the arena pointer on scope exit:

```ube
package main

fn main() {
    let mut persistent = []i32{}

    arena {
        let mut scratch = []i32{}
        scratch.push(10)
        scratch.push(20)

        // Rescues data from the scratch arena into the parent arena:
        persistent = promote(scratch)
    } // Entire child arena reclaimed in 1 instruction

    println(persistent.len) // 2
    println(persistent[0])  // 10
}
```

Assigning `scratch` directly to `persistent` without `promote` is a compile error — that is the upward reference invariant from the memory model above. `promote` performs a deep copy into the parent arena.

#### Loop Arenas & Per-Iteration Arena Unwinding

Tier-2 allocations (dynamic strings, interpolated strings, slice headers, and slice buffers) are allocated in bump arenas. When Tier-2 allocations occur inside loops without an arena scope, memory continuously grows until the enclosing function finishes.

To solve this, Ube implements:
1. **Explicit Arena Loops (`arena for`, `arena while`, `arena while let`)**: Programmers can annotate loops whose iteration scratch memory should be reclaimed at the end of each iteration.
2. **The Zero-Escape Auto-Arena (Compiler Automation)**: The typechecker analyzes loop bodies. If a loop performs Tier-2 allocations but none of the allocated data escapes into an outer scope (e.g., pure scratch computations, formatted string parsing, logging), the compiler automatically promotes the loop to an arena loop (`IsArena = true`).
3. **Loop Arena Safety & Static Promotion Rejection**: Because each iteration reclaims its scratch arena, values cannot be safely preserved using `promote(...)` across iterations without parent re-allocation. The typechecker statically rejects `promote(...)` calls inside arena loops.
4. **Wasm Codegen & Per-Iteration Unwinding**: WebAssembly codegen saves the arena pointer (`global 0`) at the start of each iteration and restores it at iteration completion, as well as on early exits via `break` or `continue`.
5. **Static & Runtime Diagnostic Classifier**: Added the diagnostic classification for `unscoped_loop_alloc` in `cmd/ube/diagnostic.go`.

##### Grammar and AST Changes

- **AST (`pkg/compiler/ast.go`)**: Added `IsArena bool` to loop statements (`WhileStmt.IsArena`, `WhileLetStmt.IsArena`, `ForStmt.IsArena`).
- **Parser (`pkg/compiler/parser_stmt.go`)**: Extended `parseStmt` to look ahead when encountering `TokenArena`:
```go
case TokenArena:
    arenaTok := p.advance()
    if p.check(TokenFor) {
        return p.parseForStmt(true)
    }
    if p.check(TokenWhile) {
        return p.parseWhileStmt(true)
    }
    return &ArenaStmt{At: arenaTok.Loc, Body: p.parseBlock()}
```
Supports:
- `arena for item in collection { ... }`
- `arena for i in start..end { ... }`
- `arena while condition { ... }`
- `arena while let item = opt { ... }`

##### Typechecker & Safety (`pkg/compiler/typechecker_stmt.go`)

- **Auto-Arena Escape Analysis**: When checking `*WhileStmt`, `*WhileLetStmt`, or `*ForStmt`, if the loop is not already explicitly marked `IsArena`, the typechecker runs `canAutoArenaLoop`:
  - `stmtHasTier2Alloc(body)`: Detects if any statements or sub-expressions allocate Tier-2 data (interpolated strings, slice initializations, string conversions, slice appends).
  - `loopBodyEscapes(body, loopDepth, env)`: Analyzes whether allocated data escapes to an outer scope: outer variable assignments (`s.LHS` rooted outside the loop), non-view external function call escapes / mutations, returns from inside the loop, and spawns / nested uncontained arenas.
  If Tier-2 allocations exist and no escapes occur, `s.IsArena` is automatically set to `true`.
- **Prohibiting `promote(...)`**: Iterating an arena loop resets the arena pointer per-iteration. Thus, standard `promote(val)` cannot promote into an enclosing frame without cross-arena copies. The typechecker checks:
```go
if s.IsArena && hasPromoteInBlock(s.Body) {
    return fmt.Errorf("[%s] cannot use 'promote' inside an arena loop (loop iterations are reclaimed each iteration)", s.At)
}
```
- **Scope Depth Tracking**: For arena loops, the body's environment increments `ScopeDepth` (`loopEnv.ScopeDepth = env.ScopeDepth + 1`), enforcing that inner allocations cannot escape into outer variables unless permitted by the type system.

##### WebAssembly Code Generation (`pkg/compiler/wasm_stmt.go`)

Each loop maintains a local to preserve the initial arena watermark per iteration:
1. **Entry**:
   ```wasm
   ;; At the start of the iteration
   global.get 0
   local.set $saved_arena
   ```
2. **Normal Iteration End**:
   ```wasm
   ;; At the end of the iteration body
   local.get $saved_arena
   global.set 0
   ```
3. **Loop Control Statements (`break` and `continue`)**:
   `ctx.loopArenaLocals` tracks active loop arena locals. When compiling `*LoopControlStmt`, if `len(ctx.loopArenaLocals) > 0`, it emits:
   ```wasm
   local.get $saved_arena
   global.set 0
   ```
   prior to emitting the target `br` branch.
4. **Loop Exit**:
   When the loop condition evaluates to false / exits, the arena pointer is restored to ensure no leaked allocations remain past loop exit.

##### Diagnostics (`cmd/ube/diagnostic.go`)

Mapped `unscoped_loop_alloc` in `classifyMessage`:
```go
case strings.Contains(msg, "unscoped loop allocation") || strings.Contains(msg, "runaway bump") || strings.Contains(msg, "unscoped_loop_alloc"):
    if m := reQuotedVar.FindStringSubmatch(msg); m != nil {
        return "unscoped_loop_alloc", "var:" + m[1]
    }
    return "unscoped_loop_alloc", ""
```

##### Verification & Testing

- **Compiler Unit Tests (`pkg/compiler/compiler_unit_test.go`)**:
  - `TestParser_ArenaLoops`: Validates lexing, parsing, and typechecking for `arena for` and `arena while`.
  - `TestTypechecker_ArenaLoopRejectsPromote`: Verifies compile-time error when calling `promote(...)` inside an arena loop.
- **Diagnostic Unit Tests (`cmd/ube/diagnostic_test.go`)**:
  - `TestClassifyUnscopedLoopAlloc`: Validates diagnostic code and variable field extraction.
- **End-to-End Integration Tests (`tests/test_arena_loops.ube`)**:
  - `test_arena_for_range`: Tests arena for with range iterations.
  - `test_arena_for_slice`: Tests arena for over string slices.
  - `test_arena_while`: Tests arena while with string interpolation per iteration.
  - `test_arena_for_break`: Tests loop arena unwinding on early break.
  - `test_arena_while_break_and_continue`: Tests loop arena unwinding across break and continue statements.
  - `test_auto_arena_zero_escape`: Tests zero-escape auto-arena optimization for unannotated loops.

---

### 10. Generational Entity Pools

```ube
package main

struct Enemy {
    id: i32,
    hp: i32
}

fn main() {
    let mut pool = Pool[Enemy].new(64)
    let h1 = pool.spawn(Enemy{ id: 1, hp: 100 })

    if let e = pool.get(h1) {
        println(e.hp) // 100
    }

    pool.despawn(h1) // h1 is now stale; get(h1) returns none
}
```

Handles carry a generation counter, so a stale handle can never read a recycled slot.

---

### 11. Concurrency, Tasks & Channels

```ube
package main

struct Packet {
    id: i32,
    code: i32
}

fn worker(inbox: Chan[Packet], done: Chan[bool]) {
    while let pkt = inbox.recv() {
        println(f"Processed packet {pkt.id} with status {pkt.code}")
    }
    done.send(true)
}

fn main() {
    let inbox = Chan[Packet].new(8)
    let done = Chan[bool].new(1)

    spawn worker(inbox, done)

    inbox.send(Packet{ id: 101, code: 200 })
    inbox.send(Packet{ id: 102, code: 204 })
    inbox.close()

    select {
        ok = done => println("Worker completed all jobs"),
        default => println("Worker busy...")
    }
}
```

Note the flat invariant: `Packet` here contains only `i32` fields, so it is legal to send through `Chan[Packet]`. A struct holding a `string` would be rejected at compile time. That restriction is what removes locks and data races from the language rather than merely discouraging them.

> [!NOTE]
> **Single-Threaded Task Execution (`spawn` Model)**:
> In the current WebAssembly MVP / WASI 0.2 runtime target, `spawn` executes tasks cooperatively and synchronously on the single main execution thread (non-preemptive). Task arguments adhere to the flat-value rule combined with `Chan[T]` buffers so that code remains strictly data-race free and ready for multi-threaded WebAssembly threads when standard shared memory / threads runtimes are enabled.

---

### 12. Generics & Trait Bounds

Compile-time monomorphization into zero-overhead specialized Wasm code:

```ube
package main

struct Pair[A, B] {
    first: A,
    second: B
}

fn make_pair[A, B](a: A, b: B) -> Pair[A, B] {
    return Pair[A, B]{ first: a, second: b }
}

fn main() {
    let p = make_pair[i32, f32](42, 3.14)
    println(p.first)         // 42
    println(p.second as i32) // 3
}
```

Each distinct combination of type arguments produces a concrete specialized function and struct. There is no runtime type dictionary and no boxing.

---

### 13. Traits & Dynamic Dispatch

```ube
package main

trait Speaker {
    fn speak() -> string
}

struct Dog { name: string }
struct Robot { id: i32 }

fn (d Dog) speak() -> string { return f"{d.name} says Woof!" }
fn (r Robot) speak() -> string { return f"Robot #{r.id} beep!" }

fn announce(s: Speaker) {
    println(s.speak())
}

fn main() {
    announce(Dog{ name: "Buddy" })
    announce(Robot{ id: 9 })
}
```

Trait values are fat pointers `{vtable_ptr, data_ptr}` dispatched via `call_indirect`.

---

### 14. Sandboxed Host Imports

```ube
package main

extern fn time_now_ms() -> i64
extern fn host_print(s: string)

fn main() {
    let start = time_now_ms()
    host_print("Hello from WebAssembly!")
    println(time_now_ms() - start)
}
```

All host access is capability-driven and must be declared as a typed `extern fn` import. There is no ambient access to memory, file descriptors, or the environment.

For `--target=wasi2`, extern imports are lowered through the component-model canonical ABI. Host interfaces may use `list`/`string` parameters and returns; Ube emits the `(ptr, len)` pair and, for indirect returns, passes a return-pointer header automatically. This is what lets engine packages such as `platform3d` expose `get-bounds(id) -> []f32` without hand-written ABI glue.

---

## Packages, Standard Library & Imports

Ube uses Go's package model: **one directory is one package**, and every `.ube` file declares that package on its first line.

```ube
package main

fn main() {
    println("hello from the main package")
}
```

The rules are deliberately explicit:

- Every `.ube` file must declare `package <name>`. Comments and blank lines may come before the clause, but it is mandatory.
- Every `.ube` file in a directory must use the same package name. Mixing package names in one directory is a compile error.
- Files in the same package share one scope. Declarations do not need imports to see each other, and unexported declarations are visible across the whole package.
- `pub` exports a declaration outside its package. Unexported structs, fields, enums, traits, functions, and methods are private to the package.
- `package main` is the executable package. It must define `fn main()`. Importing a package that declares `package main` is rejected.
- Imports reference package directories, not files. `import "../geometry"` is valid; `import "../geometry/geometry.ube"` is rejected.
- The default qualifier is the imported package's declared name. `as` changes only the local alias. Relative imports resolve from the importing package's directory.

A library package and its consumer:

```ube
// geometry/geometry.ube
package geometry

pub struct Rect {
    pub width: i32,
    pub height: i32
}

pub fn area(r: Rect) -> i32 {
    return r.width * r.height
}

fn hidden_helper() -> i32 {
    return 0 // visible to every file in package geometry, invisible outside it
}
```

```ube
// main.ube
package main

import "../geometry" as geo

fn main() {
    let r = geo::Rect{ width: 10, height: 5 }
    println(geo::area(r)) // 50
}
```

The standard library uses the same rules. It is bundled directly into the compiler binary and resolved with the priority order `$UBE_PATH` → `./std/` → `std/` next to the entry file → embedded. Each `std/<name>` directory declares `package <name>`.

```ube
package main

import "std/math" as math
import "std/strings" as str
import "std/collections"
import "std/io"
import "std/wasi"

fn main() {
    let val = math::clamp(15, 0, 10) // 10
    println(val)

    let trimmed = str::str_trim("   systems   ")
    println(trimmed)

    let mut stack = collections::stack_new[i32]()
    stack.push(100)
    println(stack.pop() or_else 0) // 100
}
```

| Module | Description |
| :--- | :--- |
| `std/math` | Trigonometry, exponents, min/max, clamping, constants (`PI()`, `TAU()`, `E()`). |
| `std/strings` | Index-of, contains, prefix/suffix inspection, trimming, splitting, padding, repeating. |
| `std/bytes` | `ByteBuffer` with `write_u8`, `write_bytes`, `get`, `to_slice`. |
| `std/collections` | Generic `Stack[T]` (with `next()` iterator) and `SimpleMap[K, V]`. |
| `std/io` | `Reader`/`Writer`/`Seeker`/`Flusher` traits; `Stdin`, `Stdout`, `Stderr`, `File`, `BytesReader`, `StringReader`, `BufReader`, `BufWriter`, `BytesWriter`. |
| `std/fs` | `Path`, `OpenOptions`, `File`, `Metadata`, `DirEntry`; read/write/create/remove helpers, `dir_list`. Target-routed: resolves to `std/wasi2/fs` (default) or `std/wasi1/fs`. |
| `std/wasi` | Raw WASI bindings and fd/errno constants. Target-routed: resolves to `std/wasi2/wasi` (WASI 0.2 component-model bindings, default) or `std/wasi1/wasi` (Preview 1 syscalls). |
| `std/http` | Native WASI 0.2 HTTP client module (`http::get`, `Response`). |

---

## Developer CLI Toolchain

| Command | Example | Description |
| :--- | :--- | :--- |
| `ube build` | `ube build` / `ube build -o app.wasm` | Compiles the current package (or a directory/file target) into a standalone WebAssembly module or component. Directory targets default to `<dirname>.wasm`; file targets default to `<stem>.wasm`. Defaults to `--target=wasi2` (WASI 0.2 component model); use `--target=wasi1` for legacy WASI Preview 1. |
| `ube run` | `ube run` / `ube run path/to/pkg` | Compiles and executes a `package main` via Wasmtime (with native WASI 0.2 component model support by default). Bare `ube <dir>` is shorthand for `ube run <dir>`. Supports `--target=wasi2` (default), `--target=wasi1`, and `--mem-trace` for regional arena profiling. |
| `ube check` | `ube check` / `ube check path/to/pkg` | Static audit of syntax, types, affine moves, package imports, and arena invariants (features resilient parser recovery). Defaults to the current directory. |
| `ube check --ai` | `ube check --ai path/to/pkg` | Static audit with resilient recovery, outputting dense diagnostics across all errors. |
| `ube test` | `ube test` / `ube test ./...` | Runs `test_*` functions per package directory, including all `_test.ube` files in that package. `./...` walks nested packages. |
| `ube fmt` | `ube fmt -w .` | Canonical formatter with automatic struct field columnar alignment. |
| `ube doc` | `ube doc main.ube [sym]` | Prints signatures, fields, and method documentation. |
| `ube flow` | `ube flow main.ube` | Renders a visual call tree showing memory scopes, tasks, and callees (supports `--mem`). |
| `ube sig` | `ube sig` | Extracts a zero-body symbol map of the project. |
| `ube build --ai` | `ube build --ai main.ube` | Compiles, but emits dense one-line diagnostics on error. |
| `ube test --ai` | `ube test --ai tests/` | Runs tests, emitting dense one-line diagnostics for failing checks. |
| `ube lsp` | `ube lsp` | Starts the Language Server Protocol for VS Code and Zed. |

---

## Memory Profiling & Diagnostics (`--mem-trace`)

Ube's memory model relies on lexical regional bump arenas and generational entity pools rather than a GC or manual free. While safe from use-after-free and dangling pointers, bump-allocated regions can suffer from invisible performance pathologies: runaway bump loops without inner arena scopes, or dead buffer waste from slice resizing.

The `--mem-trace` flag injects zero-overhead compiler instrumentation linked to host callbacks, auditing arena churn, slice growth, and promotions upon exit:

```bash
ube run --mem-trace main.ube
```

### Sample Audit Output

```text
=========================== UBE MEMORY AUDIT ===========================
LINEAR MEMORY:
  Base Static Data:         1.2 KB
  Wasm Memory Pages:        3 pages (192 KB total committed)
  Peak Linear Memory Used:  84.6 KB (44.0% of committed)

REGIONAL ARENAS:
  Scope                             Peak Used   Promoted  Reclaimed  Efficiency
  -------------------------------------------------------------------------
  main.ube:34 [fn process]            48.2 KB     4.1 KB    44.1 KB       91.5%
    └─ :42 [arena scratch]            12.0 KB     1.2 KB    10.8 KB       90.0%
  main.ube:68 [fn render]             22.4 KB        0 B    22.4 KB      100.0%

  [!] WARNING: Runaway bump detected in loop at main.ube:51!
      Allocated 32.4 KB across 1,000 iterations without an inner arena.
      Suggestion: Wrap loop body in 'arena { ... }' or hoist allocations.

SLICING & RESIZE WASTE:
  Orphaned Buffer Waste:  18.4 KB (due to geometric capacity expansions)
  Largest uncompacted realloc: capacity grown 64 -> 128 elements (256 B dead)
========================================================================
```

Combining `--mem-trace` with `--ai` emits compact diagnostic streams for LLM agent loops:
```text
WARN|main.ube:51:1|runaway_arena_loop|allocated_bytes:331776|iterations:1000|hint:wrap loop body in arena block
PERF|mem_trace|slice_geometric_waste|wasted_bytes:18840|hint:preallocate capacity
```

---

## Working With LLMs

Ube's compiler includes two interfaces specifically useful when a model is navigating or fixing a codebase.

### Zero-body orientation: `ube sig`

`ube sig` emits a symbol map of structs, enums, traits, receiver methods, and externs — no function bodies, comments, or constants. Typically a few hundred tokens for an entire project. This gives a model the project's shape before it reads implementation files.

### Dense diagnostics: `--ai`

`ube check --ai`, `ube build --ai`, and `ube test --ai` emit one-line-per-error diagnostics in the form:

```
ERR|file.ube:LINE:COL|class|k=v|k=v
```

Example: `ERR|player.ube:45:12|type_mismatch|expected:i32|got:string`. Thanks to statement-level and block-level parser recovery, multiple syntax and type errors are reported concurrently without terminating on the first failure. Class and key-value fields are inferred from the compiler message; unrecognized messages fall back to `class=error`. Twenty to forty tokens replace a hundred-line trace dump.

### Suggested loop

1. **Orient.** Run `ube sig` and provide the symbol map to the model as project context.
2. **Provide context.** Include the relevant source files or excerpts for the task.
3. **Edit.** Apply the model's changes using your normal review and editing workflow.
4. **Verify.** Run `ube check --ai`, `ube build --ai`, or `ube test --ai`. The dense diagnostic names the offending variable and the compiler's hint.

The dense diagnostic format is the one interface Ube promises to keep stable. If a diagnostic is unrecognized, it degrades to `class=error` with no fields, which is worse than the verbose form for a model but still better than a raw stack trace.

---

## Editor Integration (VS Code & LSP)

Official VS Code language support is in `editors/vscode/`:

- **Syntax Highlighting**: keywords, affine decorators, format strings, tagged enums.
- **LSP Integration**: hover tooltips, go-to-definition, document symbols, signature help, completion, and diagnostics powered by `ube lsp`.
- **On-Save Formatting**: integrated with `ube fmt` and struct field column alignment.
- **Icon Theme**: a purple Ube jam jar icon for `.ube` files.

The extension directory contains step-by-step installation instructions for the symlink, copy, and `.vsix` methods, including the Snap and Flatpak caveats.

---

## Running the Test Suite

```sh
# Compiler unit tests (Go test suite)
go test -v ./...

# Ube language integration tests via the CLI runner
ube test tests/
```

---

## License

Distributed under the MIT License. See [LICENSE](LICENSE) for details.
