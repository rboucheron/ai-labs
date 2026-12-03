package tools

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultTreeDepth = 3
	maxTreeDepth     = 10
	maxTreeEntries   = 1000
)

var ignoredTreeDirs = map[string]bool{
	".git": true, "node_modules": true, "target": true, "vendor": true, ".ticket-ai": true,
}

func parseTreeDepth(value any) (int, error) {
	if value == nil {
		return defaultTreeDepth, nil
	}
	var depth int
	switch number := value.(type) {
	case int:
		depth = number
	case int64:
		depth = int(number)
	case float64:
		if number != float64(int(number)) {
			return 0, fmt.Errorf("max_depth must be an integer")
		}
		depth = int(number)
	default:
		return 0, fmt.Errorf("max_depth must be an integer")
	}
	if depth < 0 || depth > maxTreeDepth {
		return 0, fmt.Errorf("max_depth must be between 0 and %d", maxTreeDepth)
	}
	return depth, nil
}

func (e *OrchestratorExecutor) listProjectTree(subpath string, maxDepth int) (string, error) {
	root := e.root
	if strings.TrimSpace(subpath) != "" && subpath != "." {
		cleaned := filepath.Clean(filepath.FromSlash(subpath))
		if strings.Contains(subpath, "\\") || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("subpath must stay within the workspace")
		}
		for _, component := range strings.Split(filepath.ToSlash(cleaned), "/") {
			if ignoredTreeDirs[component] {
				return "", fmt.Errorf("subpath targets an ignored directory")
			}
		}
		target := filepath.Join(root, cleaned)
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil {
			return "", fmt.Errorf("resolve subpath: %w", err)
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("subpath resolves outside the workspace")
		}
		for _, component := range strings.Split(filepath.ToSlash(relative), "/") {
			if ignoredTreeDirs[component] {
				return "", fmt.Errorf("subpath resolves to an ignored directory")
			}
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return "", fmt.Errorf("inspect subpath: %w", err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("subpath is not a directory")
		}
		root = resolved
	}

	var lines []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		if entry.IsDir() && ignoredTreeDirs[entry.Name()] {
			return filepath.SkipDir
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		depth := strings.Count(relative, string(filepath.Separator)) + 1
		if depth > maxDepth {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}
		lines = append(lines, strings.Repeat("  ", depth-1)+name)
		if len(lines) >= maxTreeEntries {
			return fs.SkipAll
		}
		if entry.IsDir() && depth >= maxDepth {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("list project tree: %w", err)
	}
	return strings.Join(lines, "\n"), nil
}
