package tools

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

// Action describes exactly what the agent is asking the user to authorize.
type Action struct {
	Tool      string `json:"tool"`
	Summary   string `json:"summary"`
	Command   string `json:"command,omitempty"`
	Target    string `json:"target,omitempty"`
	Workspace string `json:"workspace"`
	Risk      string `json:"risk"`
	Reason    string `json:"reason"`
	Preview   string `json:"preview,omitempty"`
}

func (a Action) String() string {
	var lines []string
	lines = append(lines, "ACTION: "+a.Summary, "TOOL: "+a.Tool, "RISK: "+strings.ToUpper(a.Risk), "WORKSPACE: "+a.Workspace)
	if a.Target != "" {
		lines = append(lines, "TARGET: "+a.Target)
	}
	if a.Command != "" {
		lines = append(lines, "COMMAND: "+a.Command)
	}
	if a.Reason != "" {
		lines = append(lines, "WHY: "+a.Reason)
	}
	if a.Preview != "" {
		lines = append(lines, "CONTENT PREVIEW:\n"+a.Preview)
	}
	return strings.Join(lines, "\n")
}

var allowedCommands = map[string]bool{
	"pwd": true, "ls": true, "cat": true, "head": true, "tail": true,
	"grep": true, "rg": true, "wc": true, "sort": true, "uniq": true, "diff": true,
	"file": true, "which": true, "git": true, "go": true, "npm": true, "bun": true,
	"pnpm": true, "yarn": true, "pytest": true, "make": true,
}

var blockedCommands = map[string]string{
	"sh":        "shell interpreters are disabled; shell syntax is not accepted",
	"bash":      "shell interpreters are disabled",
	"zsh":       "shell interpreters are disabled",
	"fish":      "shell interpreters are disabled",
	"dash":      "shell interpreters are disabled",
	"sudo":      "privilege escalation is forbidden",
	"su":        "user switching is forbidden",
	"doas":      "privilege escalation is forbidden",
	"rm":        "deleting files is forbidden",
	"rmdir":     "deleting directories is forbidden",
	"dd":        "raw disk operations are forbidden",
	"mkfs":      "filesystem formatting is forbidden",
	"diskutil":  "disk management is forbidden",
	"chmod":     "permission changes are forbidden",
	"chown":     "ownership changes are forbidden",
	"chgrp":     "ownership changes are forbidden",
	"curl":      "network transfer commands are disabled",
	"wget":      "network transfer commands are disabled",
	"nc":        "network socket utilities are disabled",
	"ncat":      "network socket utilities are disabled",
	"netcat":    "network socket utilities are disabled",
	"ssh":       "remote shell access is disabled",
	"scp":       "remote file transfer is disabled",
	"sftp":      "remote file transfer is disabled",
	"osascript": "AppleScript automation is disabled",
	"security":  "macOS Keychain access is disabled",
	"launchctl": "macOS service management is disabled",
	"defaults":  "macOS system preference changes are disabled",
	"python":    "general-purpose interpreters are disabled for shell execution",
	"python3":   "general-purpose interpreters are disabled for shell execution",
	"node":      "general-purpose JavaScript execution is disabled",
	"perl":      "general-purpose interpreters are disabled",
	"ruby":      "general-purpose interpreters are disabled",
}

func parseCommandLine(command string) ([]string, error) {
	if strings.TrimSpace(command) == "" {
		return nil, fmt.Errorf("command cannot be empty")
	}
	if strings.ContainsAny(command, ";|&<>$`\n\r") {
		return nil, fmt.Errorf("shell operators, substitutions, redirections and escapes are forbidden; request one simple command at a time")
	}
	var args []string
	var current strings.Builder
	var quote rune
	inToken := false
	for _, r := range command {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote, inToken = r, true
		case unicode.IsSpace(r):
			if inToken {
				args = append(args, current.String())
				current.Reset()
				inToken = false
			}
		default:
			current.WriteRune(r)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unclosed quote in command")
	}
	if inToken {
		args = append(args, current.String())
	}
	if len(args) == 0 || args[0] == "" {
		return nil, fmt.Errorf("command cannot be empty")
	}
	return args, nil
}

func validateCommand(command string) ([]string, error) {
	args, err := parseCommandLine(command)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(args[0])
	if reason, blocked := blockedCommands[name]; blocked {
		return nil, fmt.Errorf("blocked command %q: %s", name, reason)
	}
	if strings.Contains(args[0], "/") || !allowedCommands[name] {
		return nil, fmt.Errorf("command %q is not in the allowed command list", args[0])
	}
	for _, arg := range args[1:] {
		candidate := arg
		if index := strings.Index(candidate, "="); index >= 0 {
			candidate = candidate[index+1:]
		}
		if isSensitivePath(candidate) {
			return nil, fmt.Errorf("access to sensitive path %q is blocked", arg)
		}
		if filepath.IsAbs(candidate) || hasParentTraversal(candidate) {
			return nil, fmt.Errorf("absolute paths and paths outside the workspace are forbidden: %q", arg)
		}
	}
	if name == "find" {
		for _, arg := range args[1:] {
			if arg == "-delete" || arg == "-exec" || arg == "-execdir" {
				return nil, fmt.Errorf("find %s is blocked because it can modify or execute files", arg)
			}
		}
	}
	if name == "rg" {
		for _, arg := range args[1:] {
			if arg == "--hidden" || strings.HasPrefix(arg, "--no-ignore") ||
				(strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(strings.TrimLeft(arg, "-"), "u")) {
				return nil, fmt.Errorf("searching hidden or ignored files is blocked to protect local secrets")
			}
		}
	}
	if name == "grep" {
		for _, arg := range args[1:] {
			shortFlags := strings.TrimLeft(arg, "-")
			if strings.HasPrefix(arg, "--recursive") || (strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && (strings.Contains(shortFlags, "r") || strings.Contains(shortFlags, "R"))) {
				return nil, fmt.Errorf("recursive grep is blocked because it could read hidden credentials")
			}
		}
	}
	if name == "git" && len(args) > 1 {
		switch args[1] {
		case "-c", "--config-env":
			return nil, fmt.Errorf("git configuration overrides are blocked")
		case "status", "diff", "log", "show", "branch", "rev-parse", "ls-files", "tag":
			// Read-only inspection commands are allowed after approval.
		default:
			return nil, fmt.Errorf("git subcommand %q is not in the read-only allowlist", args[1])
		}
		switch args[1] {
		case "push", "reset", "clean", "checkout", "switch", "restore", "config", "remote", "submodule", "worktree", "gc", "prune", "rebase", "filter-branch":
			return nil, fmt.Errorf("git %s is blocked because it can alter repositories or affect remote data", args[1])
		case "branch":
			for _, arg := range args[2:] {
				switch arg {
				case "-a", "-r", "-v", "-vv", "--all", "--remotes", "--verbose", "--list", "--show-current":
				default:
					return nil, fmt.Errorf("git branch mutations and unsupported branch filters are blocked")
				}
			}
		case "tag":
			for _, arg := range args[2:] {
				if arg != "-l" && arg != "--list" {
					return nil, fmt.Errorf("git tag mutations and unsupported tag filters are blocked")
				}
			}
		case "stash":
			if len(args) > 2 && (args[2] == "drop" || args[2] == "clear") {
				return nil, fmt.Errorf("deleting Git stashes is blocked")
			}
		}
		for _, arg := range args[1:] {
			if arg == "-C" || strings.HasPrefix(arg, "--git-dir") || strings.HasPrefix(arg, "--work-tree") {
				return nil, fmt.Errorf("git directory override flags are blocked")
			}
		}
	}
	if name == "npm" || name == "pnpm" || name == "yarn" || name == "bun" {
		if len(args) < 2 {
			return nil, fmt.Errorf("package-manager command must specify an approved subcommand")
		}
		switch args[1] {
		case "run", "test", "build", "list", "ls", "version":
			// Project scripts are still executed only after explicit approval.
		default:
			return nil, fmt.Errorf("package-manager subcommand %q is not in the allowlist", args[1])
		}
	}
	if name == "go" {
		if len(args) < 2 {
			return nil, fmt.Errorf("go command must specify an approved subcommand")
		}
		switch args[1] {
		case "test", "vet", "build", "list", "version", "env":
			// Go tests and builds may execute project-defined code; approval remains mandatory.
		default:
			return nil, fmt.Errorf("go subcommand %q is not in the allowlist", args[1])
		}
		for _, arg := range args[2:] {
			if arg == "-w" || arg == "-u" || strings.HasPrefix(arg, "-exec") || strings.HasPrefix(arg, "-toolexec") {
				return nil, fmt.Errorf("go environment mutation and custom execution hooks are blocked")
			}
		}
	}
	return args, nil
}

func hasParentTraversal(value string) bool {
	for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		if part == ".." {
			return true
		}
	}
	return false
}

func isSensitivePath(value string) bool {
	value = strings.Trim(value, "\"'")
	if value == "" {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(value), "/") {
		lower := strings.ToLower(part)
		if index := strings.LastIndex(lower, ":"); index >= 0 {
			lower = lower[index+1:]
		}
		if lower == ".ssh" || lower == ".aws" || lower == ".gnupg" || lower == ".kube" || lower == ".config" || lower == ".docker" || lower == ".azure" || lower == ".gcloud" || lower == ".terraform" ||
			lower == ".netrc" || lower == ".npmrc" || lower == ".pypirc" ||
			lower == "credentials" || lower == "credentials.json" || lower == "service-account.json" || lower == "secrets" || lower == "secrets.json" ||
			strings.HasPrefix(lower, ".env") ||
			strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") ||
			strings.HasSuffix(lower, ".p12") || strings.HasSuffix(lower, ".pfx") ||
			lower == "id_rsa" || lower == "id_ed25519" {
			return true
		}
	}
	return false
}
