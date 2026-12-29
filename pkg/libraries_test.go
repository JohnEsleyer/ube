package pkg_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/loader"
	"github.com/ube-lang/ube-native/pkg/manifest"
	"github.com/ube-lang/ube-native/pkg/mapir"
	"github.com/ube-lang/ube-native/pkg/targets/nativec"
	"github.com/ube-lang/ube-native/pkg/targets/rustgen"
	"github.com/ube-lang/ube-native/pkg/targets/witgen"
	"github.com/ube-lang/ube-native/pkg/typecheck"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestManifestParse(t *testing.T) {
	src := `
[package]
name = "shop"
version = "0.1.0"

[dependencies]
money = { path = "../libs/money" }
http  = { version = "0.2.0", source = "registry" }

[foreign.nativec]
sources = ["native/shim.c"]
cflags  = ["-O2"]
ldflags = ["-lm"]

[foreign.rustgen]
crate  = "my_shim"
module = "ffi"

[foreign.witgen]
package = "wasi:io@0.2.0"
import  = true
`
	m, err := manifest.Parse("ube.toml", src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Name != "shop" || m.Version != "0.1.0" {
		t.Fatalf("unexpected package header: %+v", m)
	}
	if m.Dependencies["money"].Path != "../libs/money" {
		t.Fatalf("unexpected money dep: %+v", m.Dependencies["money"])
	}
	if m.Dependencies["http"].Source != "registry" || m.Dependencies["http"].Version != "0.2.0" {
		t.Fatalf("unexpected http dep: %+v", m.Dependencies["http"])
	}
	if !m.Foreign.HasAny() || len(m.Foreign.NativeC.Sources) != 1 || !m.Foreign.WIT.Import {
		t.Fatalf("unexpected foreign config: %+v", m.Foreign)
	}
}

func TestPureLibraryEncapsulationAndNativeC(t *testing.T) {
	tmp := t.TempDir()
	libDir := filepath.Join(tmp, "libs", "money")
	appDir := filepath.Join(tmp, "app")

	// Category 1: Pure Ube library with internal private contract & unit.
	writeFile(t, filepath.Join(libDir, "ube.toml"), `
[package]
name = "money"
version = "0.1.0"
`)
	writeFile(t, filepath.Join(libDir, "world.ube"), `
world MoneyLib {
    summary "Exact fixed-point money arithmetic."
    export contract Money
    export unit DecimalMoney

    unit BankersRound implements RoundingHelper
    unit DecimalMoney implements Money needs { RoundingHelper: BankersRound }
}
`)
	writeFile(t, filepath.Join(libDir, "contracts", "money.ube"), `
contract Money {
    summary "Public money scaling contract."
    fn scale_cents(amount: i64, pct: i64) -> i64 {
        intent "Scale cents by percentage using internal rounding helper."
        require amount >= 0 "amount must be non-negative"
        ensure  result >= 0 "scaled amount must be non-negative"
        uses    pure
    }
}
`)
	writeFile(t, filepath.Join(libDir, "contracts", "internal_round.ube"), `
contract RoundingHelper {
    summary "Private rounding helper contract."
    fn round_div(num: i64, den: i64) -> i64 {
        intent "Divide with integer rounding."
        require den > 0 "denominator must be positive"
        uses    pure
    }
}
`)
	writeFile(t, filepath.Join(libDir, "units", "bankers_round.ube"), `
unit BankersRound {
    summary "Private integer rounding implementation."
    implements RoundingHelper
}
fn round_div(num: i64, den: i64) -> i64 {
    intent "Compute num / den."
    uses pure
    entry div
    step div "Divide numerator by denominator" (num: i64, den: i64) {
        done num / den
    }
}
`)
	writeFile(t, filepath.Join(libDir, "units", "decimal_money.ube"), `
unit DecimalMoney {
    summary "Default Money implementation using private RoundingHelper."
    implements Money
    requires RoundingHelper
}
fn scale_cents(amount: i64, pct: i64) -> i64 {
    intent "Scale cents by pct."
    uses pure
    entry calc
    step calc "Call internal RoundingHelper" (amount: i64, pct: i64) {
        done call RoundingHelper::round_div(amount * pct, 100)
    }
}
`)

	// Consumer app using `money` library across the wall.
	writeFile(t, filepath.Join(appDir, "ube.toml"), `
[package]
name = "shop"
version = "0.1.0"

[dependencies]
money = { path = "../libs/money" }
`)
	writeFile(t, filepath.Join(appDir, "world.ube"), `
world Shop {
    summary "Shop billing application."
    use money as cash

    unit Checkout implements Billing needs {
        Money: cash::DecimalMoney,
    }
    entry Checkout::fee
}
`)
	writeFile(t, filepath.Join(appDir, "contracts", "billing.ube"), `
contract Billing {
    summary "Checkout fee calculation."
    fn fee(amount: i64) -> i64 {
        intent "Compute 10% platform fee."
        uses pure
    }
}
`)
	writeFile(t, filepath.Join(appDir, "units", "checkout.ube"), `
unit Checkout {
    summary "Computes platform fees without importing libraries."
    implements Billing
    requires Money
}
fn fee(amount: i64) -> i64 {
    intent "Ask Money contract for 10% of amount."
    uses pure
    entry run
    step run "Delegate to Money wall" (amount: i64) {
        done call Money::scale_cents(amount, 10)
    }
}
verify "computes 10% fee through library wall" {
    assert fee(500) == 50 "expected 50 cents fee"
}
`)

	proj, err := loader.Load(appDir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	cp, diags := typecheck.Check(proj)
	if len(diags) > 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	// Encapsulation: private RoundingHelper & BankersRound MUST be hidden from mapir & slice.
	m := mapir.Build(cp)
	for _, c := range m.Contracts {
		if c.Name == "RoundingHelper" {
			t.Fatalf("private contract RoundingHelper leaked into consumer map")
		}
	}
	for _, u := range m.Units {
		if u.Name == "BankersRound" {
			t.Fatalf("private unit BankersRound leaked into consumer map")
		}
	}
	slice, err := mapir.SliceForAI(proj, m, "Checkout", "")
	if err != nil {
		t.Fatalf("SliceForAI failed: %v", err)
	}
	if strings.Contains(slice, "RoundingHelper") || strings.Contains(slice, "DecimalMoney") {
		t.Fatalf("SliceForAI leaked private helper or dependency unit implementation:\n%s", slice)
	}
	if !strings.Contains(slice, "contract Money") {
		t.Fatalf("SliceForAI missing exported Money contract wall:\n%s", slice)
	}

	// Verify C11 compilation & execution via cc if available.
	cc, err := exec.LookPath("cc")
	if err == nil {
		cOut := nativec.Emit(cp, nativec.Options{Verify: true})
		cFile := filepath.Join(tmp, "out.c")
		binFile := filepath.Join(tmp, "out_bin")
		writeFile(t, cFile, cOut.SourceCode)
		if out, err := exec.Command(cc, "-std=c11", "-o", binFile, cFile).CombinedOutput(); err != nil {
			t.Fatalf("C compile failed: %v\n%s\nCODE:\n%s", err, string(out), cOut.SourceCode)
		}
		if out, err := exec.Command(binFile).CombinedOutput(); err != nil {
			t.Fatalf("verify binary failed: %v\n%s", err, string(out))
		}
	}

	// Verify private access is rejected.
	badUnit := filepath.Join(appDir, "units", "checkout.ube")
	writeFile(t, badUnit, `
unit Checkout {
    summary "Tries to reach private contract."
    implements Billing
    requires RoundingHelper
}
fn fee(amount: i64) -> i64 {
    intent "Should fail."
    uses pure
    entry run
    step run "Call private contract" (amount: i64) {
        done call RoundingHelper::round_div(amount, 2)
    }
}
`)
	badProj, err := loader.Load(appDir)
	if err != nil {
		t.Fatalf("unexpected load error: %v", err)
	}
	_, badDiags := typecheck.Check(badProj)
	if len(badDiags) == 0 {
		t.Fatalf("expected diagnostic when referencing private contract RoundingHelper")
	}
	foundPrivate := false
	for _, d := range badDiags {
		if strings.Contains(d.Message, "private") {
			foundPrivate = true
		}
	}
	if !foundPrivate {
		t.Fatalf("expected private contract diagnostic, got: %v", badDiags)
	}
}

func TestForeignLibraryAllBackends(t *testing.T) {
	tmp := t.TempDir()
	clockDir := filepath.Join(tmp, "libs", "clock")
	appDir := filepath.Join(tmp, "app")

	// Category 3: Foreign / capability library (contract-only + native C11 shim + Rust/WIT metadata).
	writeFile(t, filepath.Join(clockDir, "ube.toml"), `
[package]
name = "clock"
version = "0.1.0"

[foreign.nativec]
sources = ["native/clock.c"]

[foreign.rustgen]
crate  = "host_clock"
module = "shim"

[foreign.witgen]
package = "wasi:clocks@0.2.0"
import  = true
`)
	writeFile(t, filepath.Join(clockDir, "contracts", "clock.ube"), `
contract Clock {
    summary "Monotonic clock host capability."
    fn add_ms(base: i64, delta: i64) -> i64 {
        intent "Add non-negative delta ms to base timestamp."
        require delta >= 0 "delta must be non-negative"
        ensure  result >= base "clock must be monotonic"
        uses    clock
    }
}
`)
	writeFile(t, filepath.Join(clockDir, "native", "clock.c"), `
#include <stdint.h>
int64_t ube_foreign_clock_Clock_add_ms(int64_t base, int64_t delta) {
    return base + delta;
}
`)

	writeFile(t, filepath.Join(appDir, "ube.toml"), `
[package]
name = "timer_app"
version = "0.1.0"

[dependencies]
clock = { path = "../libs/clock" }
`)
	writeFile(t, filepath.Join(appDir, "world.ube"), `
world TimerApp {
    summary "Uses foreign Clock capability."
    use clock

    unit Timer implements TimerAPI needs {
        Clock: clock::Clock,
    }
    entry Timer::advance
}
`)
	writeFile(t, filepath.Join(appDir, "contracts", "timer.ube"), `
contract TimerAPI {
    summary "Timer advancement API."
    fn advance(base: i64) -> i64 {
        intent "Advance timer by 25ms."
        uses clock
    }
}
`)
	writeFile(t, filepath.Join(appDir, "units", "timer.ube"), `
unit Timer {
    summary "Advances timers through Clock contract."
    implements TimerAPI
    requires Clock
}
fn advance(base: i64) -> i64 {
    intent "Advance base by 25ms."
    uses clock
    entry step1
    step step1 "Call foreign Clock capability" (base: i64) {
        done call Clock::add_ms(base, 25)
    }
}
verify "calls C11 foreign shim through trapped contract vtable" {
    assert advance(100) == 125 "expected 125"
}
`)

	proj, err := loader.Load(appDir)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	cp, diags := typecheck.Check(proj)
	if len(diags) > 0 {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}

	// WIT backend maps foreign contract to WASI Preview 2 import.
	wit := witgen.Emit(cp)
	if !strings.Contains(wit, "import wasi:clocks@0.2.0/clock;") {
		t.Fatalf("expected WASI Preview 2 import in WIT output:\n%s", wit)
	}

	// Rust backend generates isolated foreign adapter wrapper struct with debug_assert!.
	rs := rustgen.Emit(cp)
	if !strings.Contains(rs, "pub struct ClockForeign;") || !strings.Contains(rs, "host_clock::shim::add_ms") {
		t.Fatalf("expected Rust foreign wrapper in rustgen output:\n%s", rs)
	}

	// NativeC backend compiles and links shim with require/ensure wrapper traps.
	cc, err := exec.LookPath("cc")
	if err == nil {
		cOut := nativec.Emit(cp, nativec.Options{Verify: true})
		cFile := filepath.Join(tmp, "out.c")
		hFile := filepath.Join(tmp, "ube_types.h")
		binFile := filepath.Join(tmp, "out_bin")
		writeFile(t, cFile, cOut.SourceCode)
		writeFile(t, hFile, cOut.TypesHeader)
		args := []string{"-std=c11", "-I" + tmp, "-o", binFile, cFile, filepath.Join(clockDir, "native", "clock.c")}
		if out, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
			t.Fatalf("C compile with foreign shim failed: %v\n%s\nCODE:\n%s", err, string(out), cOut.SourceCode)
		}
		if out, err := exec.Command(binFile).CombinedOutput(); err != nil {
			t.Fatalf("verify binary failed: %v\n%s", err, string(out))
		}
	}
}
