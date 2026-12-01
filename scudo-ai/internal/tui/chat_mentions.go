package tui

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxMentionSuggestions = 8
	maxIndexedEntries     = 5000
	maxInjectedFileBytes  = 32 * 1024
	maxInjectedDirEntries = 100
)

var (
	ignoredDirs = map[string]bool{
		".git":         true,
		".hg":          true,
		".svn":         true,
		"node_modules": true,
		"vendor":       true,
		".next":        true,
		".nuxt":        true,
		"dist":         true,
		"build":        true,
		"__pycache__":  true,
		".venv":        true,
		"venv":         true,
		"target":       true,
	}
	mentionTokenRe = regexp.MustCompile(`(?:^|\s)@(?:"([^"]+)"|([^\s]+))`)
)

type workspaceEntry struct {
	relPath string
	isDir   bool
}

type mentionMatch struct {
	entry workspaceEntry
	score int
}

func indexWorkspace(root string) []workspaceEntry {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	var entries []workspaceEntry
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == root {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if ignoredDirs[name] || (strings.HasPrefix(name, ".") && name != ".github") {
				return filepath.SkipDir
			}
		} else if strings.HasPrefix(name, ".") && name != ".env.example" && name != ".gitignore" {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			rel += "/"
		}
		entries = append(entries, workspaceEntry{relPath: rel, isDir: d.IsDir()})
		if len(entries) >= maxIndexedEntries {
			return fs.SkipAll
		}
		return nil
	})

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].relPath < entries[j].relPath
	})
	return entries
}

func (m *chatModel) updateMentionState() {
	if m.mentionDismissed || len(m.entries) == 0 {
		m.mentionActive = false
		m.mentionMatches = nil
		return
	}

	runes := []rune(m.input)
	cursor := max(0, min(m.cursor, len(runes)))

	atIdx := -1
	for i := cursor - 1; i >= 0; i-- {
		if unicode.IsSpace(runes[i]) {
			break
		}
		if runes[i] == '@' {
			if i == 0 || unicode.IsSpace(runes[i-1]) {
				atIdx = i
			}
			break
		}
	}

	if atIdx == -1 {
		m.mentionActive = false
		m.mentionMatches = nil
		return
	}

	query := string(runes[atIdx+1 : cursor])
	m.mentionActive = true
	m.mentionStart = atIdx
	m.mentionQuery = query
	m.mentionMatches = filterEntries(m.entries, query, maxMentionSuggestions)
	if m.mentionIdx >= len(m.mentionMatches) {
		m.mentionIdx = max(0, len(m.mentionMatches)-1)
	}
}

func filterEntries(entries []workspaceEntry, query string, limit int) []mentionMatch {
	q := strings.ToLower(strings.TrimSpace(query))
	var matches []mentionMatch

	for _, e := range entries {
		if q == "" {
			depth := strings.Count(strings.TrimSuffix(e.relPath, "/"), "/")
			score := 100 - depth*10
			if e.isDir {
				score += 2
			}
			matches = append(matches, mentionMatch{entry: e, score: score})
			continue
		}
		if score, ok := fuzzyScore(q, strings.ToLower(e.relPath)); ok {
			matches = append(matches, mentionMatch{entry: e, score: score})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if len(matches[i].entry.relPath) != len(matches[j].entry.relPath) {
			return len(matches[i].entry.relPath) < len(matches[j].entry.relPath)
		}
		return matches[i].entry.relPath < matches[j].entry.relPath
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	return matches
}

func fuzzyScore(pattern, candidate string) (int, bool) {
	pRunes := []rune(pattern)
	cRunes := []rune(candidate)
	if len(pRunes) == 0 {
		return 1, true
	}
	if len(pRunes) > len(cRunes) {
		return 0, false
	}

	score := 0
	pIdx := 0
	prevMatch := -2

	if strings.HasPrefix(candidate, pattern) {
		score += 50
	}
	baseName := filepath.Base(strings.TrimSuffix(candidate, "/"))
	if strings.HasPrefix(baseName, pattern) {
		score += 35
	}

	for i, c := range cRunes {
		if pIdx < len(pRunes) && c == pRunes[pIdx] {
			score += 10
			if i == prevMatch+1 {
				score += 15
			}
			if i == 0 || cRunes[i-1] == '/' || cRunes[i-1] == '_' || cRunes[i-1] == '-' || cRunes[i-1] == '.' {
				score += 12
			}
			prevMatch = i
			pIdx++
		}
	}

	if pIdx != len(pRunes) {
		return 0, false
	}

	score -= len(cRunes) / 4
	return score, true
}

func (m *chatModel) applySelectedMention() {
	if !m.mentionActive || len(m.mentionMatches) == 0 {
		return
	}
	selected := m.mentionMatches[m.mentionIdx].entry
	runes := []rune(m.input)
	cursor := max(0, min(m.cursor, len(runes)))

	insertion := selected.relPath
	if strings.ContainsRune(insertion, ' ') {
		insertion = `"` + insertion + `"`
	}

	if !selected.isDir {
		insertion += " "
	}

	insRunes := []rune(insertion)
	updated := make([]rune, 0, m.mentionStart+1+len(insRunes)+(len(runes)-cursor))
	updated = append(updated, runes[:m.mentionStart+1]...)
	updated = append(updated, insRunes...)
	updated = append(updated, runes[cursor:]...)

	m.input = string(updated)
	m.cursor = m.mentionStart + 1 + len(insRunes)

	if selected.isDir {
		m.updateMentionState()
	} else {
		m.mentionActive = false
		m.mentionMatches = nil
		m.mentionIdx = 0
	}
}

func (m chatModel) resolveMentions(prompt string) (resolvedPrompt string, resolvedCount int, warnings []string) {
	if m.workspace == "" {
		return prompt, 0, nil
	}

	matches := mentionTokenRe.FindAllStringSubmatch(prompt, -1)
	if len(matches) == 0 {
		return prompt, 0, nil
	}

	seen := make(map[string]bool)
	var contextBlocks []string

	for _, match := range matches {
		rawRef := match[1]
		if rawRef == "" {
			rawRef = match[2]
		}

		cleanRef := strings.TrimRight(rawRef, ",;:!?)")
		if cleanRef == "" || seen[cleanRef] {
			continue
		}
		seen[cleanRef] = true

		targetAbs, err := resolveSafePath(m.workspace, cleanRef)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("@%s : %v", cleanRef, err))
			continue
		}

		info, err := os.Stat(targetAbs)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("@%s: not found", cleanRef))
			continue
		}

		relDisplay, err := filepath.Rel(m.workspace, targetAbs)
		if err != nil {
			relDisplay = cleanRef
		}
		relDisplay = filepath.ToSlash(relDisplay)

		if info.IsDir() {
			listing, err := renderDirectoryContext(targetAbs, relDisplay)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("@%s: directory read error (%v)", relDisplay, err))
				continue
			}
			contextBlocks = append(contextBlocks, listing)
			resolvedCount++
		} else {
			fileCtx, err := renderFileContext(targetAbs, relDisplay)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("@%s: file read error (%v)", relDisplay, err))
				continue
			}
			contextBlocks = append(contextBlocks, fileCtx)
			resolvedCount++
		}
	}

	if len(contextBlocks) == 0 {
		return prompt, 0, warnings
	}

	var sb strings.Builder
	sb.WriteString(prompt)
	sb.WriteString("\n\n<referenced_context>\n")
	sb.WriteString(strings.Join(contextBlocks, "\n"))
	sb.WriteString("</referenced_context>")
	return sb.String(), resolvedCount, warnings
}

func resolveSafePath(workspaceRoot, ref string) (string, error) {
	cleaned := filepath.FromSlash(strings.TrimSpace(ref))
	var candidate string
	if filepath.IsAbs(cleaned) {
		candidate = filepath.Clean(cleaned)
	} else {
		candidate = filepath.Clean(filepath.Join(workspaceRoot, cleaned))
	}

	rel, err := filepath.Rel(workspaceRoot, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("access denied outside the workspace")
	}
	return candidate, nil
}

func renderFileContext(absPath, relPath string) (string, error) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "### File: %s\n", relPath)

	sample := data
	if len(sample) > 512 {
		sample = sample[:512]
	}
	if bytes.IndexByte(sample, 0) != -1 {
		sb.WriteString("[Binary file omitted]\n")
		return sb.String(), nil
	}

	truncated := false
	if len(data) > maxInjectedFileBytes {
		data = data[:maxInjectedFileBytes]
		for len(data) > 0 && !utf8.Valid(data) {
			data = data[:len(data)-1]
		}
		truncated = true
	}

	sb.WriteString("```\n")
	sb.Write(data)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		sb.WriteByte('\n')
	}
	sb.WriteString("```\n")
	if truncated {
		fmt.Fprintf(&sb, "[Truncated at %d bytes]\n", maxInjectedFileBytes)
	}
	return sb.String(), nil
}

func renderDirectoryContext(absPath, relPath string) (string, error) {
	dirEntries, err := os.ReadDir(absPath)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	displayDir := relPath
	if displayDir == "." {
		displayDir = "./"
	} else if !strings.HasSuffix(displayDir, "/") {
		displayDir += "/"
	}
	fmt.Fprintf(&sb, "### Directory: %s\n", displayDir)

	if len(dirEntries) == 0 {
		sb.WriteString("(empty directory)\n")
		return sb.String(), nil
	}

	count := 0
	for _, entry := range dirEntries {
		if count >= maxInjectedDirEntries {
			fmt.Fprintf(&sb, "... (%d more entries)\n", len(dirEntries)-count)
			break
		}
		name := entry.Name()
		if entry.IsDir() {
			fmt.Fprintf(&sb, "- %s/\n", name)
		} else {
			if info, err := entry.Info(); err == nil {
				fmt.Fprintf(&sb, "- %s (%d B)\n", name, info.Size())
			} else {
				fmt.Fprintf(&sb, "- %s\n", name)
			}
		}
		count++
	}
	return sb.String(), nil
}

func (m chatModel) renderMentionPopup(width int) string {
	if !m.mentionActive {
		return ""
	}
	innerWidth := max(20, width-4)
	title := mutedStyle.Render(fmt.Sprintf("@ mention (%q) — Tab/Enter select · ↑/↓ navigate · Esc close", m.mentionQuery))

	if len(m.mentionMatches) == 0 {
		body := title + "\n" + mutedStyle.Render("  No matches in the workspace")
		return mentionBoxStyle.Width(innerWidth).Render(body)
	}

	var rows []string
	rows = append(rows, title)
	for i, match := range m.mentionMatches {
		icon := "- "
		if match.entry.isDir {
			icon = ">"
		}
		line := icon + match.entry.relPath
		if len([]rune(line)) > innerWidth-2 {
			r := []rune(line)
			line = string(r[:max(1, innerWidth-3)]) + "…"
		}
		if i == m.mentionIdx {
			rows = append(rows, mentionSelectedStyle.Render(" › "+line+" "))
		} else {
			rows = append(rows, mentionItemStyle.Render("   "+line))
		}
	}
	return mentionBoxStyle.Width(innerWidth).Render(strings.Join(rows, "\n"))
}
