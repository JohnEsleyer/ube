package pkg_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/loader"
	"github.com/ube-lang/ube-native/pkg/targets/nativec"
	"github.com/ube-lang/ube-native/pkg/targets/rustgen"
	"github.com/ube-lang/ube-native/pkg/typecheck"
)

func loadChecked(t *testing.T, dir, label string) *typecheck.CheckedProject {
	t.Helper()
	proj, err := loader.Load(dir)
	if err != nil {
		t.Fatalf("[%s] load: %v", label, err)
	}
	cp, diags := typecheck.Check(proj)
	if len(diags) > 0 {
		t.Fatalf("[%s] check diagnostics: %+v", label, diags)
	}
	return cp
}

func runCVerify(t *testing.T, cp *typecheck.CheckedProject, label string) {
	t.Helper()
	cOut := nativec.Emit(cp, nativec.Options{Verify: true})
	tmp := t.TempDir()
	cPath := filepath.Join(tmp, "verify.c")
	cBin := filepath.Join(tmp, "verify_c")
	if err := os.WriteFile(cPath, []byte(cOut.SourceCode), 0o644); err != nil {
		t.Fatalf("[%s] write C: %v", label, err)
	}
	if out, err := exec.Command("gcc", "-std=c11", "-O1", "-o", cBin, cPath).CombinedOutput(); err != nil {
		t.Fatalf("[%s] gcc failed: %v\n%s\n--- C ---\n%s", label, err, out, cOut.SourceCode)
	}
	if out, err := exec.Command(cBin).CombinedOutput(); err != nil {
		t.Fatalf("[%s] C verify failed: %v\n%s", label, err, out)
	}
}

func runRustWithHarness(t *testing.T, rsSrc, harness, label string) string {
	t.Helper()
	tmp := t.TempDir()
	rsPath := filepath.Join(tmp, "main.rs")
	binPath := filepath.Join(tmp, "out_rs")
	full := rsSrc + "\n" + harness + "\n"
	if err := os.WriteFile(rsPath, []byte(full), 0o644); err != nil {
		t.Fatalf("[%s] write Rust: %v", label, err)
	}
	if out, err := exec.Command("rustc", "--edition=2021", "-A", "warnings", "-o", binPath, rsPath).CombinedOutput(); err != nil {
		t.Fatalf("[%s] rustc failed: %v\n%s\n--- Rust ---\n%s", label, err, out, full)
	}
	out, err := exec.Command(binPath).CombinedOutput()
	if err != nil {
		t.Fatalf("[%s] Rust binary failed: %v\n%s", label, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestParityBranchAndArithmetic(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "world.ube"), `
world ParityBranch {
    summary "Verifies branch and arithmetic parity between C and Rust."
    unit Calc implements MathOps
    entry Calc::score
}
`)
	writeFile(t, filepath.Join(tmp, "contracts", "math.ube"), `
contract MathOps {
    summary "Simple branching arithmetic contract."
    fn score(x: i64) -> i64 {
        intent "Compute a score based on whether x is negative or non-negative."
        uses pure
    }
}
`)
	writeFile(t, filepath.Join(tmp, "units", "calc.ube"), `
unit Calc {
    summary "Implements branching arithmetic."
    implements MathOps
}

fn score(x: i64) -> i64 {
    intent "Return doubled value when non-negative, otherwise negated value."
    uses pure
    entry decide

    step decide "Branch on sign of x" (x: i64) {
        branch x < 0 {
            true  => done 0 - x
            false => done x * 2 + 1
        }
    }
}

verify "parity test cases" {
    assert score(0) == 1 "zero case"
    assert score(5) == 11 "positive case"
    assert score(-7) == 7 "negative case"
}
`)
	cp := loadChecked(t, tmp, "ParityBranch")
	runCVerify(t, cp, "ParityBranch")

	rsSrc := rustgen.Emit(cp)
	rsOut := runRustWithHarness(t, rsSrc, `
fn main() {
    let unit = calc::Calc;
    println!("{} {} {}", unit.score(0), unit.score(5), unit.score(-7));
}
`, "ParityBranch")
	if rsOut != "1 11 7" {
		t.Fatalf("Rust output mismatch: got %q, want %q", rsOut, "1 11 7")
	}
}

func TestParityRepeatLoop(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "world.ube"), `
world ParityLoop {
    summary "Verifies repeat loop parity between C and Rust."
    unit Summer implements LoopOps
    entry Summer::sum_to
}
`)
	writeFile(t, filepath.Join(tmp, "contracts", "loop.ube"), `
contract LoopOps {
    summary "Loop accumulation contract."
    fn sum_to(n: i64) -> i64 {
        intent "Sum integers from 1 to n inclusive."
        require n >= 0 "n must be non-negative"
        ensure result >= 0 "sum must be non-negative"
        uses pure
    }
}
`)
	writeFile(t, filepath.Join(tmp, "units", "summer.ube"), `
unit Summer {
    summary "Implements sum_to with an explicit repeat node."
    implements LoopOps
}

fn sum_to(n: i64) -> i64 {
    intent "Accumulate 1..=n using a repeat loop."
    uses pure
    entry loop_step

    step loop_step "Sum integers from 1 to n" (n: i64) {
        let total = repeat add_next "Add current index to running sum"
            (acc: i64 = 0, i: i64 = 1) -> i64
        {
            branch i > n {
                true  => finish acc
                false => again(acc + i, i + 1)
            }
        }
        done total
    }
}

verify "sum_to matches Gauss formula" {
    assert sum_to(0) == 0 "empty sum"
    assert sum_to(10) == 55 "sum to 10"
}
`)
	cp := loadChecked(t, tmp, "ParityLoop")
	runCVerify(t, cp, "ParityLoop")

	rsSrc := rustgen.Emit(cp)
	rsOut := runRustWithHarness(t, rsSrc, `
fn main() {
    let unit = summer::Summer;
    println!("{} {}", unit.sum_to(0), unit.sum_to(10));
}
`, "ParityLoop")
	if rsOut != "0 55" {
		t.Fatalf("Rust output mismatch: got %q, want %q", rsOut, "0 55")
	}
}

func TestParityContractTrapRustAndC(t *testing.T) {
	tmp := t.TempDir()
	writeFile(t, filepath.Join(tmp, "world.ube"), `
world ParityTrap {
    summary "Verifies require contract traps fire in both C and Rust."
    unit Guarded implements PositiveOnly
    entry Guarded::inc
}
`)
	writeFile(t, filepath.Join(tmp, "contracts", "pos.ube"), `
contract PositiveOnly {
    summary "Requires positive input."
    fn inc(x: i64) -> i64 {
        intent "Increment a positive integer."
        require x > 0 "x must be positive"
        ensure result > 1 "result must exceed 1"
        uses pure
    }
}
`)
	writeFile(t, filepath.Join(tmp, "units", "guarded.ube"), `
unit Guarded {
    summary "Increments input after contract check."
    implements PositiveOnly
}

fn inc(x: i64) -> i64 {
    intent "Add one to x."
    uses pure
    entry add_one

    step add_one "Add one to x" (x: i64) {
        done x + 1
    }
}
`)
	cp := loadChecked(t, tmp, "ParityTrap")

	rsSrc := rustgen.Emit(cp)
	cOut := nativec.Emit(cp, nativec.Options{})
	cSrc := cOut.SourceCode

	for _, msg := range []string{"x must be positive", "result must exceed 1"} {
		if !strings.Contains(cSrc, msg) {
			t.Errorf("C output missing contract trap message %q", fmt.Sprint(msg))
		}
		if !strings.Contains(rsSrc, msg) {
			t.Errorf("Rust output missing contract trap message %q", fmt.Sprint(msg))
		}
	}
}
