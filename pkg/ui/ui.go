package ui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/mapir"
)

// Options configures the Ube Lens HTTP server and handler.
type Options struct {
	Headless bool   // Disable the built-in web UI and serve API routes only.
	CORS     string // Access-Control-Allow-Origin value (defaults to "*" in headless mode; "none" disables).
	Addr     string // Listen address for ServeWithOptions.
}

type apiEndpoint struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Query       string `json:"query,omitempty"`
	Description string `json:"description"`
}

type apiIndex struct {
	Name       string        `json:"name"`
	Version    string        `json:"version"`
	Philosophy string        `json:"philosophy"`
	Headless   bool          `json:"headless"`
	World      string        `json:"world,omitempty"`
	Counts     apiCounts     `json:"counts"`
	Endpoints  []apiEndpoint `json:"endpoints"`
}

type apiCounts struct {
	Contracts int `json:"contracts"`
	Units     int `json:"units"`
}

type sourceResponse struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Package    string `json:"package,omitempty"`
	File       string `json:"file"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
	TotalLines int    `json:"total_lines"`
	Language   string `json:"language"`
	Code       string `json:"code"`
}

type sliceResponse struct {
	Unit    string `json:"unit"`
	Step    string `json:"step,omitempty"`
	Content string `json:"content"`
}

type storyResponse struct {
	Unit          string `json:"unit,omitempty"`
	Fn            string `json:"fn,omitempty"`
	WithContracts bool   `json:"with_contracts"`
	Story         string `json:"story"`
}

var endpointsCatalog = []apiEndpoint{
	{Method: "GET", Path: "/api", Description: "API metadata, project counts, and endpoint catalog"},
	{Method: "GET", Path: "/api/health", Description: "Server health status and mode"},
	{Method: "GET", Path: "/api/map", Description: "Full Glass-Box IR (*.ubemap.json)"},
	{Method: "GET", Path: "/api/world", Description: "World declaration, uses, exports, entry, and bindings"},
	{Method: "GET", Path: "/api/units", Query: "pkg,tag,implements", Description: "List visible units (root + exported dependencies)"},
	{Method: "GET", Path: "/api/units/{name}", Description: "Single unit by name or pkg::name"},
	{Method: "GET", Path: "/api/contracts", Query: "pkg,tag,foreign", Description: "List visible contracts (root + exported dependencies)"},
	{Method: "GET", Path: "/api/contracts/{name}", Description: "Single contract by name or pkg::name"},
	{Method: "GET", Path: "/api/story", Query: "unit,fn,with_contracts,format=json|text", Description: "Comments-only narrative storyboard"},
	{Method: "GET", Path: "/api/search", Query: "q,kind", Description: "Search summaries, intents, steps, contracts, units, and #tags"},
	{Method: "GET", Path: "/api/slice", Query: "unit,step,format=json|text", Description: "Minimal contract-bounded AI context slice"},
	{Method: "GET", Path: "/api/source", Query: "unit|contract,pkg,line,end,format=json|text", Description: "Source code snippet for a visible unit or contract"},
}

// Serve launches the embedded Ube Lens web server (single binary, zero deps).
func Serve(proj *ast.Project, m *mapir.Map, addr string) error {
	return ServeWithOptions(proj, m, Options{Addr: addr})
}

// ServeWithOptions launches Ube Lens with configurable headless and CORS options.
func ServeWithOptions(proj *ast.Project, m *mapir.Map, opts Options) error {
	addr := opts.Addr
	if addr == "" {
		addr = "127.0.0.1:7777"
	}
	h := NewHandler(proj, m, opts)
	corsOrigin := effectiveCORS(opts)
	if opts.Headless {
		fmt.Printf("Ube Lens (headless API) listening at http://%s/api\n", addr)
	} else {
		fmt.Printf("Ube Lens listening at http://%s\n", addr)
	}
	if corsOrigin != "" {
		fmt.Printf("CORS enabled: Access-Control-Allow-Origin: %s\n", corsOrigin)
	}
	return http.ListenAndServe(addr, h)
}

// NewHandler constructs an http.Handler serving Ube Lens API routes and,
// when opts.Headless is false, the built-in web explorer UI.
func NewHandler(proj *ast.Project, m *mapir.Map, opts Options) http.Handler {
	mux := http.NewServeMux()
	version := m.Version
	if version == "" {
		version = "0.0.1-alpha"
	}

	writeIndex := func(w http.ResponseWriter) {
		worldName := ""
		if m.World != nil {
			worldName = m.World.Name
		}
		writeJSON(w, http.StatusOK, apiIndex{
			Name:       "Ube Lens API",
			Version:    version,
			Philosophy: "Never let a codebase become a black box for humans — keep code readable in the age of AI.",
			Headless:   opts.Headless,
			World:      worldName,
			Counts:     apiCounts{Contracts: len(m.Contracts), Units: len(m.Units)},
			Endpoints:  endpointsCatalog,
		})
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if opts.Headless {
				writeJSONError(w, http.StatusNotFound, "built-in UI disabled in headless mode; GET /api for available endpoints")
				return
			}
			http.NotFound(w, r)
			return
		}
		if opts.Headless {
			writeIndex(w)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(indexHTML))
	})

	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		writeIndex(w)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/" {
			writeIndex(w)
			return
		}
		writeJSONError(w, http.StatusNotFound, "unknown API endpoint: "+r.URL.Path)
	})

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "ok",
			"version":  version,
			"headless": opts.Headless,
		})
	})

	mux.HandleFunc("/api/map", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, m)
	})

	mux.HandleFunc("/api/world", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, m.World)
	})

	handleUnitsList := func(w http.ResponseWriter, r *http.Request) {
		pkgFilter := strings.TrimSpace(r.URL.Query().Get("pkg"))
		tagFilter := strings.TrimSpace(r.URL.Query().Get("tag"))
		implFilter := strings.TrimSpace(r.URL.Query().Get("implements"))
		out := make([]mapir.UnitInfo, 0, len(m.Units))
		for _, u := range m.Units {
			if pkgFilter != "" && !strings.EqualFold(u.Package, pkgFilter) {
				continue
			}
			if implFilter != "" && !strings.EqualFold(u.Implements, implFilter) {
				continue
			}
			if tagFilter != "" && !hasTag(u.Tags, tagFilter) {
				continue
			}
			out = append(out, u)
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.HandleFunc("/api/units", handleUnitsList)
	mux.HandleFunc("/api/units/", func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimPrefix(r.URL.Path, "/api/units/")
		if raw == "" {
			handleUnitsList(w, r)
			return
		}
		name, err := url.PathUnescape(raw)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid unit identifier")
			return
		}
		u, ok := findUnit(m, "", name)
		if !ok {
			writeJSONError(w, http.StatusNotFound, "unknown unit: "+name)
			return
		}
		writeJSON(w, http.StatusOK, u)
	})

	handleContractsList := func(w http.ResponseWriter, r *http.Request) {
		pkgFilter := strings.TrimSpace(r.URL.Query().Get("pkg"))
		tagFilter := strings.TrimSpace(r.URL.Query().Get("tag"))
		foreignParam := strings.TrimSpace(r.URL.Query().Get("foreign"))
		hasForeignFilter := foreignParam != ""
		wantForeign := false
		if hasForeignFilter {
			b, err := strconv.ParseBool(foreignParam)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid 'foreign' boolean parameter")
				return
			}
			wantForeign = b
		}
		out := make([]mapir.ContractInfo, 0, len(m.Contracts))
		for _, c := range m.Contracts {
			if pkgFilter != "" && !strings.EqualFold(c.Package, pkgFilter) {
				continue
			}
			if tagFilter != "" && !hasTag(c.Tags, tagFilter) {
				continue
			}
			if hasForeignFilter && c.IsForeign != wantForeign {
				continue
			}
			out = append(out, c)
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.HandleFunc("/api/contracts", handleContractsList)
	mux.HandleFunc("/api/contracts/", func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimPrefix(r.URL.Path, "/api/contracts/")
		if raw == "" {
			handleContractsList(w, r)
			return
		}
		name, err := url.PathUnescape(raw)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid contract identifier")
			return
		}
		c, ok := findContract(m, "", name)
		if !ok {
			writeJSONError(w, http.StatusNotFound, "unknown contract: "+name)
			return
		}
		writeJSON(w, http.StatusOK, c)
	})

	mux.HandleFunc("/api/story", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		unitFilter := strings.TrimSpace(q.Get("unit"))
		fnFilter := strings.TrimSpace(q.Get("fn"))
		withContracts := true
		if wc := strings.TrimSpace(q.Get("with_contracts")); wc != "" {
			if b, err := strconv.ParseBool(wc); err == nil {
				withContracts = b
			} else {
				writeJSONError(w, http.StatusBadRequest, "invalid 'with_contracts' boolean parameter")
				return
			}
		}
		story := mapir.RenderStoryASCII(m, unitFilter, fnFilter, withContracts)
		if strings.EqualFold(q.Get("format"), "json") {
			writeJSON(w, http.StatusOK, storyResponse{
				Unit:          unitFilter,
				Fn:            fnFilter,
				WithContracts: withContracts,
				Story:         story,
			})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(story))
	})

	mux.HandleFunc("/api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		kind := strings.TrimSpace(r.URL.Query().Get("kind"))
		hits := mapir.Search(m, q)
		if kind != "" {
			filtered := make([]mapir.SearchHit, 0, len(hits))
			for _, h := range hits {
				if strings.EqualFold(h.Kind, kind) {
					filtered = append(filtered, h)
				}
			}
			hits = filtered
		}
		if hits == nil {
			hits = []mapir.SearchHit{}
		}
		writeJSON(w, http.StatusOK, hits)
	})

	mux.HandleFunc("/api/slice", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		unit := strings.TrimSpace(q.Get("unit"))
		step := strings.TrimSpace(q.Get("step"))
		out, err := mapir.SliceForAI(proj, m, unit, step)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.EqualFold(q.Get("format"), "json") {
			writeJSON(w, http.StatusOK, sliceResponse{
				Unit:    unit,
				Step:    step,
				Content: out,
			})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(out))
	})

	mux.HandleFunc("/api/source", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		unitName := strings.TrimSpace(q.Get("unit"))
		contractName := strings.TrimSpace(q.Get("contract"))
		pkg := strings.TrimSpace(q.Get("pkg"))
		lineStr := strings.TrimSpace(q.Get("line"))
		endStr := strings.TrimSpace(q.Get("end"))

		var (
			kind     string
			name     string
			resolved string
			file     string
		)
		// Resolve strictly through mapir.Map so private dependency files stay encapsulated.
		if contractName != "" {
			c, ok := findContract(m, pkg, contractName)
			if !ok {
				writeJSONError(w, http.StatusNotFound, "unknown contract")
				return
			}
			kind, name, resolved, file = "contract", c.Name, c.Package, c.File
		} else if unitName != "" {
			u, ok := findUnit(m, pkg, unitName)
			if !ok {
				writeJSONError(w, http.StatusNotFound, "unknown unit")
				return
			}
			kind, name, resolved, file = "unit", u.Name, u.Package, u.File
		} else {
			writeJSONError(w, http.StatusBadRequest, "missing 'unit' or 'contract' query parameter")
			return
		}

		raw, err := os.ReadFile(file)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		lines := strings.Split(string(raw), "\n")
		total := len(lines)
		var s, e int
		if lineStr != "" {
			_, _ = fmt.Sscanf(lineStr, "%d", &s)
		}
		if endStr != "" {
			_, _ = fmt.Sscanf(endStr, "%d", &e)
		}
		if s < 1 {
			s = 1
		}
		if s > total {
			s = total
		}
		if e < s || e > total {
			e = total
		}
		snippet := ""
		if total > 0 && s <= e {
			snippet = strings.Join(lines[s-1:e], "\n")
		}
		if strings.EqualFold(q.Get("format"), "json") {
			writeJSON(w, http.StatusOK, sourceResponse{
				Kind:       kind,
				Name:       name,
				Package:    resolved,
				File:       file,
				StartLine:  s,
				EndLine:    e,
				TotalLines: total,
				Language:   "ube",
				Code:       snippet,
			})
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(snippet))
	})

	return withCORS(mux, effectiveCORS(opts))
}

func effectiveCORS(opts Options) string {
	v := strings.TrimSpace(opts.CORS)
	if strings.EqualFold(v, "none") || strings.EqualFold(v, "off") {
		return ""
	}
	if v != "" {
		return v
	}
	if opts.Headless {
		return "*"
	}
	return ""
}

func withCORS(next http.Handler, origin string) http.Handler {
	if origin == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
		if origin != "*" {
			w.Header().Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func splitQualified(pkg, name string) (string, string) {
	if pkg == "" {
		if idx := strings.Index(name, "::"); idx >= 0 {
			return name[:idx], name[idx+2:]
		}
	}
	return pkg, name
}

func findUnit(m *mapir.Map, pkg, name string) (mapir.UnitInfo, bool) {
	pkg, name = splitQualified(pkg, name)
	if pkg != "" {
		for _, u := range m.Units {
			if u.Package == pkg && u.Name == name {
				return u, true
			}
		}
		return mapir.UnitInfo{}, false
	}
	for _, u := range m.Units {
		if u.Package == "" && u.Name == name {
			return u, true
		}
	}
	for _, u := range m.Units {
		if u.Name == name {
			return u, true
		}
	}
	return mapir.UnitInfo{}, false
}

func findContract(m *mapir.Map, pkg, name string) (mapir.ContractInfo, bool) {
	pkg, name = splitQualified(pkg, name)
	if pkg != "" {
		for _, c := range m.Contracts {
			if c.Package == pkg && c.Name == name {
				return c, true
			}
		}
		return mapir.ContractInfo{}, false
	}
	for _, c := range m.Contracts {
		if c.Package == "" && c.Name == name {
			return c, true
		}
	}
	for _, c := range m.Contracts {
		if c.Name == name {
			return c, true
		}
	}
	return mapir.ContractInfo{}, false
}

func hasTag(tags []string, want string) bool {
	if !strings.HasPrefix(want, "#") {
		want = "#" + want
	}
	for _, t := range tags {
		if strings.EqualFold(t, want) {
			return true
		}
	}
	return false
}
