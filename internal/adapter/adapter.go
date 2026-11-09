// Package adapter loads skill packages from different ecosystems into a
// normalized source model. Adding a new ecosystem means adding an adapter here.
package adapter

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"asc/internal/model"
	"asc/internal/parser"
)

// Detect loads a skill package from a directory (or a single markdown file).
// It auto-detects the entry file among well-known names.
func Detect(path string) (*model.SkillPackage, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	root := path
	var entry string
	if !info.IsDir() {
		root = filepath.Dir(path)
		entry = filepath.Base(path)
	} else {
		entry, err = findEntry(root)
		if err != nil {
			return nil, err
		}
	}
	if _, err := os.Stat(filepath.Join(root, entry)); err != nil {
		return nil, fmt.Errorf("entry file %s: %w", entry, err)
	}

	pkg := &model.SkillPackage{Root: root, Format: "standard", EntryFile: entry}
	entryRaw, err := os.ReadFile(filepath.Join(root, entry))
	if err != nil {
		return nil, err
	}
	pkg.EntryRaw = string(entryRaw)
	pkg.SourceRaw = string(entryRaw)
	// If the entry was already produced by this compiler, recover the human
	// source from the newest backup so recompiles are idempotent and the
	// cache key stays stable (design doc §32).
	if strings.Contains(pkg.EntryRaw, compilerMarker) {
		pkg.Compiled = true
		if backup := newestBackup(root); backup != "" {
			if data, rerr := os.ReadFile(backup); rerr == nil {
				pkg.SourceRaw = string(data)
				pkg.SourceBackup = backup
			}
		}
	}
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".skill-compiler" || name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		// The entry contributes its *human source* bytes to the source hash.
		if rel == filepath.ToSlash(entry) {
			data = []byte(pkg.SourceRaw)
		}
		ref := model.FileRef{Path: rel, Size: int64(len(data)), Hash: hashBytes(data)}
		pkg.AllFiles = append(pkg.AllFiles, ref)
		switch {
		case strings.HasPrefix(rel, "scripts/"):
			pkg.Scripts = append(pkg.Scripts, ref)
		case strings.HasPrefix(rel, "references/"):
			pkg.References = append(pkg.References, ref)
		case strings.HasPrefix(rel, "assets/"):
			pkg.Assets = append(pkg.Assets, ref)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(pkg.AllFiles) == 0 {
		return nil, fmt.Errorf("no source files found in %s", root)
	}

	pkg.FrontMatter, pkg.Body = parser.SplitFrontMatter(pkg.SourceRaw)
	if v, ok := pkg.FrontMatter["__raw__"].(string); ok {
		pkg.RawFrontMatter = v
		delete(pkg.FrontMatter, "__raw__")
	}
	return pkg, nil
}

const compilerMarker = "compiled by ai-skill-compiler"

func newestBackup(root string) string {
	dir := filepath.Join(root, ".skill-compiler", "source")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var newest os.DirEntry
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if newest == nil {
			newest = e
			continue
		}
		ni, _ := newest.Info()
		ei, _ := e.Info()
		if ni != nil && ei != nil && ei.ModTime().After(ni.ModTime()) {
			newest = e
		}
	}
	if newest == nil {
		return ""
	}
	return filepath.Join(dir, newest.Name())
}

func findEntry(root string) (string, error) {
	candidates := []string{"SKILL.md", "skill.md", "Skill.md", "README.md"}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(root, c)); err == nil {
			return c, nil
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".md") {
			return e.Name(), nil
		}
	}
	return "", fmt.Errorf("no SKILL.md / README.md found in %s", root)
}

func hashBytes(b []byte) string {
	const digits = "0123456789abcdef"
	sum := sha256.Sum256(b)
	out := make([]byte, len(sum)*2)
	for i, v := range sum {
		out[i*2] = digits[v>>4]
		out[i*2+1] = digits[v&0x0f]
	}
	return string(out)
}
