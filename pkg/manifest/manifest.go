package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
)

const FileName = "ube.toml"

// Load reads and parses ube.toml from dir. If ube.toml does not exist, returns (nil, nil).
func Load(dir string) (*ast.PackageManifest, error) {
	p := filepath.Join(dir, FileName)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return Parse(p, string(data))
}

// Parse parses a subset of TOML sufficient for ube.toml manifests.
func Parse(file, src string) (*ast.PackageManifest, error) {
	m := &ast.PackageManifest{
		Dependencies: make(map[string]ast.DependencySpec),
	}
	section := ""
	lines := strings.Split(src, "\n")

	for idx, rawLine := range lines {
		lineNo := idx + 1
		line := strings.TrimSpace(stripComment(rawLine))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			if strings.HasPrefix(section, "dependencies.") {
				depName := strings.TrimSpace(strings.TrimPrefix(section, "dependencies."))
				if depName == "" {
					return nil, fmt.Errorf("%s:%d: empty dependency name in section header", file, lineNo)
				}
				if _, ok := m.Dependencies[depName]; !ok {
					m.Dependencies[depName] = ast.DependencySpec{Name: depName}
				}
			}
			continue
		}

		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, fmt.Errorf("%s:%d: expected key = value, got %q", file, lineNo, line)
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" {
			return nil, fmt.Errorf("%s:%d: empty key", file, lineNo)
		}

		switch {
		case section == "package":
			s, err := parseString(val)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
			}
			switch key {
			case "name":
				m.Name = s
			case "version":
				m.Version = s
			default:
				return nil, fmt.Errorf("%s:%d: unknown [package] key %q", file, lineNo, key)
			}

		case section == "dependencies":
			spec, err := parseDepSpec(key, val)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: dependency %q: %v", file, lineNo, key, err)
			}
			m.Dependencies[key] = spec

		case strings.HasPrefix(section, "dependencies."):
			depName := strings.TrimSpace(strings.TrimPrefix(section, "dependencies."))
			spec := m.Dependencies[depName]
			spec.Name = depName
			s, err := parseString(val)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
			}
			switch key {
			case "path":
				spec.Path = s
			case "version":
				spec.Version = s
			case "source":
				spec.Source = s
			default:
				return nil, fmt.Errorf("%s:%d: unknown dependency key %q", file, lineNo, key)
			}
			m.Dependencies[depName] = spec

		case section == "foreign.nativec":
			switch key {
			case "sources":
				arr, err := parseStringArray(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
				}
				m.Foreign.NativeC.Sources = arr
			case "cflags":
				arr, err := parseStringArray(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
				}
				m.Foreign.NativeC.CFlags = arr
			case "ldflags":
				arr, err := parseStringArray(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
				}
				m.Foreign.NativeC.LDFlags = arr
			case "header":
				s, err := parseString(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
				}
				m.Foreign.NativeC.Header = s
			default:
				return nil, fmt.Errorf("%s:%d: unknown [foreign.nativec] key %q", file, lineNo, key)
			}

		case section == "foreign.rustgen":
			s, err := parseString(val)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
			}
			switch key {
			case "crate":
				m.Foreign.Rust.Crate = s
			case "path":
				m.Foreign.Rust.Path = s
			case "module":
				m.Foreign.Rust.Module = s
			default:
				return nil, fmt.Errorf("%s:%d: unknown [foreign.rustgen] key %q", file, lineNo, key)
			}

		case section == "foreign.witgen":
			switch key {
			case "package":
				s, err := parseString(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %v", file, lineNo, err)
				}
				m.Foreign.WIT.Package = s
			case "import":
				b, err := strconv.ParseBool(val)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: expected bool for 'import', got %q", file, lineNo, val)
				}
				m.Foreign.WIT.Import = b
			default:
				return nil, fmt.Errorf("%s:%d: unknown [foreign.witgen] key %q", file, lineNo, key)
			}

		case section == "":
			return nil, fmt.Errorf("%s:%d: key %q must be inside a [section]", file, lineNo, key)

		default:
			return nil, fmt.Errorf("%s:%d: unknown section [%s]", file, lineNo, section)
		}
	}

	return m, nil
}

func stripComment(s string) string {
	inStr := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inStr {
			escaped = true
			continue
		}
		if c == '"' {
			inStr = !inStr
			continue
		}
		if c == '#' && !inStr {
			return s[:i]
		}
	}
	return s
}

func parseString(val string) (string, error) {
	val = strings.TrimSpace(val)
	if len(val) < 2 || val[0] != '"' || val[len(val)-1] != '"' {
		return "", fmt.Errorf("expected quoted string, got %q", val)
	}
	s, err := strconv.Unquote(val)
	if err != nil {
		return "", fmt.Errorf("invalid string literal %q: %v", val, err)
	}
	return s, nil
}

func parseStringArray(val string) ([]string, error) {
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "[") || !strings.HasSuffix(val, "]") {
		return nil, fmt.Errorf("expected string array [...], got %q", val)
	}
	inner := strings.TrimSpace(val[1 : len(val)-1])
	if inner == "" {
		return nil, nil
	}
	parts := splitTopLevel(inner, ',')
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		s, err := parseString(p)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func parseDepSpec(name, val string) (ast.DependencySpec, error) {
	spec := ast.DependencySpec{Name: name}
	val = strings.TrimSpace(val)
	if strings.HasPrefix(val, "\"") {
		ver, err := parseString(val)
		if err != nil {
			return spec, err
		}
		spec.Version = ver
		return spec, nil
	}
	if !strings.HasPrefix(val, "{") || !strings.HasSuffix(val, "}") {
		return spec, fmt.Errorf("expected inline table { ... } or version string, got %q", val)
	}
	inner := strings.TrimSpace(val[1 : len(val)-1])
	if inner == "" {
		return spec, fmt.Errorf("empty dependency specification")
	}
	for _, pair := range splitTopLevel(inner, ',') {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		eq := strings.IndexByte(pair, '=')
		if eq < 0 {
			return spec, fmt.Errorf("expected key = value in inline table, got %q", pair)
		}
		k := strings.TrimSpace(pair[:eq])
		v := strings.TrimSpace(pair[eq+1:])
		s, err := parseString(v)
		if err != nil {
			return spec, err
		}
		switch k {
		case "path":
			spec.Path = s
		case "version":
			spec.Version = s
		case "source":
			spec.Source = s
		default:
			return spec, fmt.Errorf("unknown dependency attribute %q", k)
		}
	}
	return spec, nil
}

func splitTopLevel(s string, sep byte) []string {
	var parts []string
	start := 0
	inStr := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inStr {
			escaped = true
			continue
		}
		if c == '"' {
			inStr = !inStr
			continue
		}
		if c == sep && !inStr {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	return parts
}
