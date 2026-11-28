// File: cmd/ube/mod.go
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	"github.com/JohnEsleyer/ube/pkg/modcache"
)

func findUbeModDir() (string, error) {
	curr, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(curr, "ube.mod")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return curr, nil
		}
		parent := filepath.Dir(curr)
		if parent == curr || parent == "" {
			break
		}
		curr = parent
	}
	return "", fmt.Errorf("ube.mod not found in current directory or any parent (run 'ube init' first)")
}

func readProjectManifest(modDir string) (compiler.ModuleManifest, error) {
	modPath := filepath.Join(modDir, "ube.mod")
	data, err := os.ReadFile(modPath)
	if err != nil {
		return compiler.ModuleManifest{}, err
	}
	return compiler.ParseUbeMod(string(data)), nil
}

func writeProjectManifest(modDir string, manifest compiler.ModuleManifest) error {
	modPath := filepath.Join(modDir, "ube.mod")
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("module %s\n\n", manifest.Module))

	sb.WriteString("require (\n")
	var reqKeys []string
	for k := range manifest.Require {
		reqKeys = append(reqKeys, k)
	}
	sort.Strings(reqKeys)
	for _, k := range reqKeys {
		sb.WriteString(fmt.Sprintf("    %s %s\n", k, manifest.Require[k]))
	}
	sb.WriteString(")\n")

	if len(manifest.Replace) > 0 {
		sb.WriteString("\nreplace (\n")
		var replKeys []string
		for k := range manifest.Replace {
			replKeys = append(replKeys, k)
		}
		sort.Strings(replKeys)
		for _, k := range replKeys {
			sb.WriteString(fmt.Sprintf("    %s => %s\n", k, manifest.Replace[k]))
		}
		sb.WriteString(")\n")
	}

	return os.WriteFile(modPath, []byte(sb.String()), 0644)
}

func runGet(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ube get <package>[@version]")
	}
	target := args[0]
	var pkgPath, version string
	if idx := strings.Index(target, "@"); idx != -1 {
		pkgPath = target[:idx]
		version = target[idx+1:]
	} else {
		pkgPath = target
		version = "main" // default to main branch / latest
	}

	modDir, err := findUbeModDir()
	if err != nil {
		return err
	}

	manifest, err := readProjectManifest(modDir)
	if err != nil {
		return err
	}

	fmt.Printf("Fetching %s@%s...\n", pkgPath, version)
	cachedPath, err := modcache.DownloadModule(pkgPath, version)
	if err != nil {
		return fmt.Errorf("failed to get %s@%s: %w", pkgPath, version, err)
	}

	if manifest.Require == nil {
		manifest.Require = make(map[string]string)
	}
	manifest.Require[pkgPath] = version

	if err := writeProjectManifest(modDir, manifest); err != nil {
		return fmt.Errorf("failed to update ube.mod: %w", err)
	}

	fmt.Printf("✓ Added %s %s to ube.mod (cached in %s)\n", pkgPath, version, cachedPath)
	return nil
}

func runMod(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ube mod <download|tidy>")
	}
	switch args[0] {
	case "download":
		return runModDownload()
	case "tidy":
		return runModTidy()
	default:
		return fmt.Errorf("unknown subcommand 'ube mod %s' (expected download, tidy)", args[0])
	}
}

func runModDownload() error {
	modDir, err := findUbeModDir()
	if err != nil {
		return err
	}
	manifest, err := readProjectManifest(modDir)
	if err != nil {
		return err
	}

	if len(manifest.Require) == 0 {
		fmt.Println("No dependencies to download.")
		return nil
	}

	for mod, ver := range manifest.Require {
		// If replaced locally, download is not strictly needed, but let's check or download
		if repl, ok := manifest.Replace[mod]; ok {
			fmt.Printf("Note: %s is replaced by %s\n", mod, repl)
			continue
		}
		fmt.Printf("Downloading %s@%s...\n", mod, ver)
		p, err := modcache.DownloadModule(mod, ver)
		if err != nil {
			return fmt.Errorf("downloading %s@%s: %w", mod, ver, err)
		}
		fmt.Printf("✓ %s@%s -> %s\n", mod, ver, p)
	}
	return nil
}

func runModTidy() error {
	modDir, err := findUbeModDir()
	if err != nil {
		return err
	}
	manifest, err := readProjectManifest(modDir)
	if err != nil {
		return err
	}

	// Scan all .ube files in modDir to find imported packages
	usedImports := make(map[string]bool)
	err = filepath.Walk(modDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if info.Name() == ".git" || info.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(info.Name(), ".ube") {
			content, rErr := os.ReadFile(path)
			if rErr == nil {
				for _, line := range strings.Split(string(content), "\n") {
					trimmed := strings.TrimSpace(line)
					if strings.HasPrefix(trimmed, "import \"") {
						rest := strings.TrimPrefix(trimmed, "import \"")
						if end := strings.Index(rest, "\""); end != -1 {
							usedImports[rest[:end]] = true
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Filter require: keep require if any imported path starts with the require module
	newRequire := make(map[string]string)
	for reqMod, reqVer := range manifest.Require {
		isUsed := false
		for imp := range usedImports {
			if imp == reqMod || strings.HasPrefix(imp, reqMod+"/") {
				isUsed = true
				break
			}
		}
		if isUsed {
			newRequire[reqMod] = reqVer
		}
	}

	// Filter replace: keep replace if the replaced module is in newRequire or still used
	newReplace := make(map[string]string)
	for replMod, replTarget := range manifest.Replace {
		if _, ok := newRequire[replMod]; ok {
			newReplace[replMod] = replTarget
		} else {
			for imp := range usedImports {
				if imp == replMod || strings.HasPrefix(imp, replMod+"/") {
					newReplace[replMod] = replTarget
					break
				}
			}
		}
	}

	manifest.Require = newRequire
	manifest.Replace = newReplace

	if err := writeProjectManifest(modDir, manifest); err != nil {
		return fmt.Errorf("failed to write ube.mod: %w", err)
	}

	fmt.Println("✓ ube.mod is tidy")
	return nil
}
