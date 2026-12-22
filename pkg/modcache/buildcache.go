package modcache

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// PackageCacheKey computes a content-addressed SHA-256 key for a package's
// source bytes, compiler version, and build flags.
func PackageCacheKey(compilerVersion string, flags string, sources ...[]byte) string {
	h := sha256.New()
	h.Write([]byte(compilerVersion))
	h.Write([]byte{0})
	h.Write([]byte(flags))
	for _, src := range sources {
		h.Write([]byte{0})
		h.Write(src)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CacheDir returns the directory used to store cached `.o` files.
func CacheDir() string {
	if d := os.Getenv("UBE_CACHE"); d != "" {
		return filepath.Join(d, "obj")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "ube-native-cache", "obj")
	}
	return filepath.Join(home, ".ube-native", "cache", "obj")
}

// ObjectPath returns the cached `.o` path for a given cache key.
func ObjectPath(key string) string {
	return filepath.Join(CacheDir(), key+".o")
}
