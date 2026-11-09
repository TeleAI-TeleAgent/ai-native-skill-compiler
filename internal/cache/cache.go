// Package cache implements the compile cache (design doc §32). The cache key
// covers source hash, compiler version, model and optimization profile, so a
// skill is only recompiled when one of them changes.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Entry is one cached compile result.
type Entry struct {
	Key        string `json:"key"`
	Output     string `json:"output"`
	IR         string `json:"ir"`
	Report     string `json:"report"`
	UsedAtNano int64  `json:"used_at"`
}

// Cache is a per-skill compile cache stored in .skill-compiler/cache.json.
type Cache struct {
	path    string
	entries map[string]Entry
}

// Key computes the cache key from its parts. It must cover everything that
// can change the compile result: sources, compiler version, ALL stage models
// (parser/optimizer/validator, not just the primary model), the profile and
// a hash of the stage prompts (deploy feedback A: without the prompt hash,
// fixing prompts.go without bumping the version would silently serve stale
// cache entries).
func Key(sourceHash, compilerVersion, parserModel, optimizerModel, validatorModel, profile, promptHash string) string {
	h := sha256.New()
	for _, s := range []string{sourceHash, compilerVersion, parserModel, optimizerModel, validatorModel, profile, promptHash} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

// Open loads (or creates) the cache for a skill package root.
func Open(root string) (*Cache, error) {
	path := filepath.Join(root, ".skill-compiler", "cache.json")
	c := &Cache{path: path, entries: map[string]Entry{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return nil, err
	}
	_ = json.Unmarshal(data, &c.entries)
	return c, nil
}

// Get returns a cached entry and refreshes its LRU timestamp.
func (c *Cache) Get(key string) (Entry, bool) {
	e, ok := c.entries[key]
	if ok {
		e.UsedAtNano = time.Now().UnixNano()
		c.entries[key] = e
	}
	return e, ok
}

// Put stores an entry, evicting the oldest beyond 16 entries.
func (c *Cache) Put(e Entry) error {
	e.UsedAtNano = time.Now().UnixNano()
	c.entries[e.Key] = e
	if len(c.entries) > 16 {
		type kv struct {
			k string
			t int64
		}
		var kvs []kv
		for k, v := range c.entries {
			kvs = append(kvs, kv{k, v.UsedAtNano})
		}
		sort.Slice(kvs, func(i, j int) bool { return kvs[i].t > kvs[j].t })
		for _, item := range kvs[16:] {
			delete(c.entries, item.k)
		}
	}
	return c.Save()
}

// Save persists the cache to disk.
func (c *Cache) Save() error {
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c.entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.path, data, 0o644)
}
