package analyzer

import (
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
)

// Cache provides incremental analysis through file hashing
type Cache struct {
	dir    string
	hits   atomic.Int64
	misses atomic.Int64
}

// CacheEntry represents cached analysis results
type CacheEntry struct {
	Endpoints []Endpoint
	Schemas   map[string]*Schema
	Hash      string
}

// NewCache creates a new cache
func NewCache(dir string) *Cache {
	if err := os.MkdirAll(dir, 0755); err != nil {
		// Log the error but continue - cache will just miss
		// In a real application, you might want to log this
	}
	return &Cache{dir: dir}
}

// Get retrieves cached results if files haven't changed
func (c *Cache) Get(pkgPath string, files []string) (*CacheEntry, bool) {
	hash := c.hashFiles(files)
	if hash == "" {
		c.misses.Add(1)
		return nil, false
	}

	cacheFile := c.cacheFile(pkgPath)
	f, err := os.Open(cacheFile)
	if err != nil {
		c.misses.Add(1)
		return nil, false
	}
	defer f.Close()

	var entry CacheEntry
	if err := gob.NewDecoder(f).Decode(&entry); err != nil {
		c.misses.Add(1)
		return nil, false
	}

	if entry.Hash != hash {
		c.misses.Add(1)
		return nil, false
	}

	c.hits.Add(1)
	return &entry, true
}

// Set stores analysis results in cache
func (c *Cache) Set(pkgPath string, files []string, entry CacheEntry) error {
	hash := c.hashFiles(files)
	if hash == "" {
		return nil
	}

	entry.Hash = hash
	cacheFile := c.cacheFile(pkgPath)

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(cacheFile), 0755); err != nil {
		return err
	}

	f, err := os.Create(cacheFile)
	if err != nil {
		return err
	}
	defer f.Close()

	return gob.NewEncoder(f).Encode(&entry)
}

// Clear removes all cached data
func (c *Cache) Clear() error {
	return os.RemoveAll(c.dir)
}

// cacheFile returns the cache file path for a package
func (c *Cache) cacheFile(pkgPath string) string {
	// Use hash of package path to avoid path issues
	h := sha256.Sum256([]byte(pkgPath))
	name := hex.EncodeToString(h[:8]) + ".cache"
	return filepath.Join(c.dir, name)
}

// hashFiles computes a hash of all source files
func (c *Cache) hashFiles(files []string) string {
	if len(files) == 0 {
		return ""
	}

	// Sort files for consistent hashing
	sorted := make([]string, len(files))
	copy(sorted, files)
	sort.Strings(sorted)

	h := sha256.New()

	for _, file := range sorted {
		f, err := os.Open(file)
		if err != nil {
			return ""
		}

		// Include filename in hash
		h.Write([]byte(file))

		// Include file contents
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			return ""
		}
		f.Close()
	}

	return hex.EncodeToString(h.Sum(nil))
}

// Stats returns cache statistics
func (c *Cache) Stats() (hits, misses int) {
	return int(c.hits.Load()), int(c.misses.Load())
}
