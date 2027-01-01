package ui_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/loader"
	"github.com/ube-lang/ube-native/pkg/mapir"
	"github.com/ube-lang/ube-native/pkg/typecheck"
	"github.com/ube-lang/ube-native/pkg/ui"
)

func loadShop(t *testing.T) (*mapir.Map, http.Handler, http.Handler) {
	t.Helper()
	proj, err := loader.Load(filepath.Join("..", "..", "examples", "shop"))
	if err != nil {
		t.Fatalf("load shop: %v", err)
	}
	cp, diags := typecheck.Check(proj)
	if len(diags) > 0 {
		t.Fatalf("typecheck shop: %v", diags)
	}
	m := mapir.Build(cp)
	headless := ui.NewHandler(proj, m, ui.Options{Headless: true})
	builtIn := ui.NewHandler(proj, m, ui.Options{Headless: false})
	return m, headless, builtIn
}

func TestHeadlessModeAndAPI(t *testing.T) {
	_, headless, builtIn := loadShop(t)

	// Built-in UI serves HTML with Ube syntax highlighter.
	rec := httptest.NewRecorder()
	builtIn.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("built-in /: got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("built-in / content-type: %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "highlightUbe") {
		t.Fatalf("expected highlightUbe syntax highlighter in built-in UI")
	}

	// Headless root serves JSON API index with default CORS.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("headless /: got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("headless / content-type: %q", ct)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("headless CORS header: got %q, want '*'", got)
	}
	var idx struct {
		Philosophy string `json:"philosophy"`
		Headless   bool   `json:"headless"`
		Endpoints  []any  `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &idx); err != nil {
		t.Fatalf("decode index: %v", err)
	}
	if !idx.Headless || len(idx.Endpoints) == 0 || !strings.Contains(idx.Philosophy, "black box") {
		t.Fatalf("unexpected api index: %+v", idx)
	}

	// OPTIONS preflight returns 204.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/api/map", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight: got %d, want 204", rec.Code)
	}

	// Health, world, units, contracts.
	for _, path := range []string{"/api/health", "/api/world", "/api/units", "/api/units/PricingEngine", "/api/contracts", "/api/contracts/Pricing"} {
		rec = httptest.NewRecorder()
		headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d (%s)", path, rec.Code, rec.Body.String())
		}
	}

	// Empty search returns [] rather than null.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q=definitely_no_such_symbol_xyz", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty search: got %d %q, want 200 []", rec.Code, rec.Body.String())
	}

	// Source JSON for unit line range and contract.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/source?unit=PricingEngine&line=1&end=6&format=json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("source unit json: got %d (%s)", rec.Code, rec.Body.String())
	}
	var srcResp struct {
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		StartLine int    `json:"start_line"`
		EndLine   int    `json:"end_line"`
		Language  string `json:"language"`
		Code      string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &srcResp); err != nil {
		t.Fatalf("decode source response: %v", err)
	}
	if srcResp.Kind != "unit" || srcResp.Name != "PricingEngine" || srcResp.Language != "ube" || !strings.Contains(srcResp.Code, "unit PricingEngine") {
		t.Fatalf("unexpected source response: %+v", srcResp)
	}

	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/source?contract=Pricing&format=json", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "contract Pricing") {
		t.Fatalf("source contract json: got %d %s", rec.Code, rec.Body.String())
	}

	// Slice JSON.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/slice?unit=PricingEngine&format=json", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PricingEngine") {
		t.Fatalf("slice json: got %d %s", rec.Code, rec.Body.String())
	}

	// Story JSON.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/story?unit=PricingEngine&format=json", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PricingEngine") {
		t.Fatalf("story json: got %d %s", rec.Code, rec.Body.String())
	}

	// Unknown route in headless returns 404 JSON.
	rec = httptest.NewRecorder()
	headless.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("headless 404: got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestHeadlessHidesPrivateLibrarySource(t *testing.T) {
	tmp := t.TempDir()
	libDir := filepath.Join(tmp, "libs", "secret")
	appDir := filepath.Join(tmp, "app")
	write := func(p, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(libDir, "ube.toml"), "[package]\nname = \"secret\"\nversion = \"0.1.0\"\n")
	write(filepath.Join(libDir, "world.ube"), `
world SecretLib {
    summary "Lib with private helper."
    export contract PubAPI
    export unit PubUnit
    unit PrivUnit implements PrivHelper
    unit PubUnit implements PubAPI needs { PrivHelper: PrivUnit }
}
`)
	write(filepath.Join(libDir, "contracts", "pub.ube"), `
contract PubAPI {
    summary "Public contract."
    fn ping() -> i32 { intent "Return 1." uses pure }
}
`)
	write(filepath.Join(libDir, "contracts", "priv.ube"), `
contract PrivHelper {
    summary "Private contract."
    fn one() -> i32 { intent "Return 1." uses pure }
}
`)
	write(filepath.Join(libDir, "units", "priv.ube"), `
unit PrivUnit {
    summary "Private unit."
    implements PrivHelper
}
fn one() -> i32 {
    intent "Return 1."
    uses pure
    entry go
    step go "Return constant" { done 1 }
}
`)
	write(filepath.Join(libDir, "units", "pub.ube"), `
unit PubUnit {
    summary "Public unit."
    implements PubAPI
    requires PrivHelper
}
fn ping() -> i32 {
    intent "Delegate to private helper."
    uses pure
    entry go
    step go "Call helper" { done call PrivHelper::one() }
}
`)
	write(filepath.Join(appDir, "ube.toml"), "[package]\nname = \"app\"\nversion = \"0.1.0\"\n[dependencies]\nsecret = { path = \"../libs/secret\" }\n")
	write(filepath.Join(appDir, "world.ube"), `
world App {
    summary "Consumer app."
    use secret
    unit Main implements AppAPI needs { PubAPI: secret::PubUnit }
    entry Main::run
}
`)
	write(filepath.Join(appDir, "contracts", "app.ube"), `
contract AppAPI {
    summary "App API."
    fn run() -> i32 { intent "Run." uses pure }
}
`)
	write(filepath.Join(appDir, "units", "main.ube"), `
unit Main {
    summary "Main unit."
    implements AppAPI
    requires PubAPI
}
fn run() -> i32 {
    intent "Call library."
    uses pure
    entry go
    step go "Call PubAPI" { done call PubAPI::ping() }
}
`)

	proj, err := loader.Load(appDir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	cp, diags := typecheck.Check(proj)
	if len(diags) > 0 {
		t.Fatalf("check: %v", diags)
	}
	h := ui.NewHandler(proj, mapir.Build(cp), ui.Options{Headless: true, CORS: "none"})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/source?unit=PrivUnit", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("private unit source should be 404, got %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("CORS should be disabled when CORS='none'")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/source?contract=PrivHelper", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("private contract source should be 404, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/source?contract=PubAPI&pkg=secret", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("exported contract source should be 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}
