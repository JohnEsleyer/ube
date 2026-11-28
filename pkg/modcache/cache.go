// File: pkg/modcache/cache.go
package modcache

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GetCacheDir returns the root cache directory for remote modules.
// Defaults to ~/.ube/pkg/mod unless $UBE_CACHE is set (yielding $UBE_CACHE/pkg/mod).
func GetCacheDir() string {
	if cacheEnv := os.Getenv("UBE_CACHE"); cacheEnv != "" {
		return filepath.Join(cacheEnv, "pkg", "mod")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.TempDir()
	}
	return filepath.Join(home, ".ube", "pkg", "mod")
}

// ModuleDir returns the local filesystem directory for a given module path and version.
func ModuleDir(modulePath, version string) string {
	baseDir := GetCacheDir()
	// Sanitize and construct path: e.g. baseDir/github.com/JohnEsleyer/groot@v0.1.0
	cleanMod := filepath.Clean(filepath.FromSlash(modulePath))
	target := cleanMod
	if version != "" {
		target = target + "@" + version
	}
	return filepath.Join(baseDir, target)
}

// DownloadModule downloads a remote Git repository for the given module path and version/tag/commit.
// It stores it into the centralized cache directory.
func DownloadModule(modulePath, version string) (string, error) {
	destDir := ModuleDir(modulePath, version)

	// Check if already cached
	if info, err := os.Stat(destDir); err == nil && info.IsDir() {
		return destDir, nil
	}

	if err := os.MkdirAll(filepath.Dir(destDir), 0755); err != nil {
		return "", fmt.Errorf("failed to create module cache directory: %w", err)
	}

	// Determine git repo URL
	// E.g. github.com/user/repo -> https://github.com/user/repo.git
	repoURL := "https://" + modulePath + ".git"

	// Temporary directory for cloning before atomic rename/move
	tempDir, err := os.MkdirTemp(filepath.Dir(destDir), "download-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	gitPath, err := exec.LookPath("git")
	if err != nil {
		return "", fmt.Errorf("git executable not found in PATH: %w", err)
	}

	// Try cloning with depth 1 if version is specified
	cloneArgs := []string{"clone"}
	if version != "" {
		cloneArgs = append(cloneArgs, "--depth", "1", "-b", version)
	}
	cloneArgs = append(cloneArgs, repoURL, tempDir)

	cmd := exec.Command(gitPath, cloneArgs...)
	if out, err := cmd.CombinedOutput(); err != nil {
		// If clone by branch/tag failed (e.g. version is a commit hash), try cloning full and checkout
		if version != "" {
			_ = os.RemoveAll(tempDir)
			_ = os.MkdirAll(tempDir, 0755)
			cmdFull := exec.Command(gitPath, "clone", repoURL, tempDir)
			if fullOut, fullErr := cmdFull.CombinedOutput(); fullErr != nil {
				return "", fmt.Errorf("git clone %s failed: %w (output: %s)", repoURL, fullErr, strings.TrimSpace(string(fullOut)))
			}
			cmdCheckout := exec.Command(gitPath, "-C", tempDir, "checkout", version)
			if chkOut, chkErr := cmdCheckout.CombinedOutput(); chkErr != nil {
				return "", fmt.Errorf("git checkout %s in %s failed: %w (output: %s)", version, repoURL, chkErr, strings.TrimSpace(string(chkOut)))
			}
		} else {
			return "", fmt.Errorf("git clone %s failed: %w (output: %s)", repoURL, err, strings.TrimSpace(string(out)))
		}
	}

	// Remove .git directory to save space and mark as immutable package cache
	_ = os.RemoveAll(filepath.Join(tempDir, ".git"))

	// Rename tempDir to destDir
	if err := os.Rename(tempDir, destDir); err != nil {
		// If rename fails (e.g., cross-device or already exists), check if destDir exists now
		if info, statErr := os.Stat(destDir); statErr == nil && info.IsDir() {
			return destDir, nil
		}
		return "", fmt.Errorf("failed to move downloaded module to %s: %w", destDir, err)
	}

	return destDir, nil
}

// ResolveModule returns the path on disk where modulePath with version is located.
// If it is not present in the local cache, it downloads it via Git.
func ResolveModule(modulePath, version string) (string, error) {
	dir := ModuleDir(modulePath, version)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir, nil
	}
	return DownloadModule(modulePath, version)
}
