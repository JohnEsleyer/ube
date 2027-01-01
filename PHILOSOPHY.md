# Ube Philosophy: Never a Black Box

> **A codebase must never become a black box for humans. Code should remain readable in the age of AI.**

AI can write code far faster than humans can type it. That does not remove the human's job—it sharpens it. Humans still own correctness, boundaries, security, and the decision to change a system.

If the only way to understand a repository is to ask an AI to summarize thousands of lines of tangled imports and implicit state, the codebase has already become a **black box**.

Ube is designed so that human comprehension is a **compiler-enforced property**, not a best-effort convention.

---

## Core Principles

### 1. Plain English Is the First Layer
Documentation written in separate files or free-form comments drifts out of date the moment AI edits the code. In Ube, plain-English intent is part of the AST itself:

- Every `world`, `contract`, and `unit` requires a `summary`.
- Every function requires an `intent`.
- Every `step` requires a description.
- Missing narratives are compile errors (`E0601`).

These narratives directly power `ube map`, `ube story`, `ube search`, and **Ube Lens**—so the human-readable story cannot quietly diverge from the machine-executed code.

### 2. Sealed Walls, Explicit Doors
Black boxes grow when any file can silently pull in any other file.

- **One file = one sealed `world`, `contract`, or `unit`.**
- Units are import-free and cannot reach into arbitrary helpers.
- Libraries cross the **contract wall**, never the file—all `use` and `needs` wiring lives in one place (`world.ube`).
- Only explicitly declared `export contract` and `export unit` symbols are visible outside a library. Internal implementation details stay encapsulated and hidden from consumers' maps, slices, and generated symbols.

### 3. Execution Flow You Can Trace at a Glance
Hidden control flow, deep helper chains, and implicit variable mutation make AI-generated code exhausting to audit.

- Functions are explicit, forward-only typed step graphs (`step`, `next`, `branch`, `route`, `repeat`, `done`, `fail`).
- The compiler verifies that every step is reachable (`E0701`), acyclic (`E0702`), properly terminated (`E0703`), and isolated to its declared input ports (`E0705`).
- Loops are explicit, state-typed `repeat` nodes with their own summaries.

### 4. Honest Boundaries and Visible Effects
A reader should never have to read a unit's entire body—or a C shim—just to know what it expects, guarantees, or touches.

- Formal `require` and `ensure` clauses sit on the contract wall and compile to runtime traps across both Ube units and foreign adapters.
- Capabilities are explicit: `uses pure` cannot silently call side-effecting contracts (`E0704`).

### 5. Context Sized for Humans — and AI
Feeding an entire repository into an AI prompt invites confusion and unintended edits. `ube slice` emits minimal, contract-bounded context: the target unit plus only the contract walls it implements or requires. Dependency internals are intentionally omitted.

### 6. Glass-Box Tooling and Zero Lock-In
You should be able to see how a project fits together before reading a single implementation line:

- `ube map` shows the world graph and sealed walls.
- `ube story` prints the comments-only narrative storyboard.
- `ube ui` (**Ube Lens**, plus `--headless` API) lets you explore steps, contracts, tags, and highlighted source interactively—or build your own explorer.
- `ube eject` (safe Rust) and `ube emit-wit` (WASI Preview 2) ensure the language itself never traps your code in a black box.

---

## The Design Test

Every feature, syntax proposal, and compiler change in Ube should pass three questions:

1. Does this make an unfamiliar codebase **easier** or **harder** for a human to read?
2. Does it introduce hidden control flow, invisible imports, or implicit side effects?
3. Can `ube map`, `ube story`, and **Ube Lens** still explain it clearly without executing the code?

If a feature makes code faster to write at the cost of making it harder to understand, it does not belong in Ube.
