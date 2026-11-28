package modcache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetCacheDir(t *testing.T) {
	orig := os.Getenv("UBE_CACHE")
	defer os.Setenv("UBE_CACHE", orig)

	tempDir := t.TempDir()
	os.Setenv("UBE_CACHE", tempDir)

	expected := filepath.Join(tempDir, "pkg", "mod")
	if dir := GetCacheDir(); dir != expected {
		t.Fatalf("expected %s, got %s", expected, dir)
	}

	modDir := ModuleDir("github.com/foo/bar", "v1.0.0")
	expectedMod := filepath.Join(expected, "github.com", "foo", "bar@v1.0.0")
	if modDir != expectedMod {
		t.Fatalf("expected %s, got %s", expectedMod, modDir)
	}
}
