package cli

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"github.com/chzyer/readline"
)

// CLIJSONResult 是 -json 模式下输出到 stdout 的结构化结果。
type CLIJSONResult struct {
	OK         bool     `json:"ok"`
	Answer     string   `json:"answer,omitempty"`
	SessionID  string   `json:"session_id,omitempty"`
	Model      string   `json:"model,omitempty"`
	DurationMs int64    `json:"duration_ms"`
	ToolCalls  []string `json:"tool_calls,omitempty"`
	Error      string   `json:"error,omitempty"`
}

// FormatDiffANSI 为包含 Unified Diff 标记的文本着上终端 ANSI 颜色。
func FormatDiffANSI(text string, plain bool) string {
	if plain || text == "" {
		return text
	}
	if !strings.Contains(text, "\n@@ ") && !strings.HasPrefix(text, "@@ ") &&
		!strings.Contains(text, "\n--- ") && !strings.HasPrefix(text, "--- ") {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "--- "):
			lines[i] = "\x1b[90m" + line + "\x1b[0m"
		case strings.HasPrefix(line, "@@ "):
			lines[i] = "\x1b[36m" + line + "\x1b[0m"
		case strings.HasPrefix(line, "+"):
			lines[i] = "\x1b[32m" + line + "\x1b[0m"
		case strings.HasPrefix(line, "-"):
			lines[i] = "\x1b[31m" + line + "\x1b[0m"
		}
	}
	return strings.Join(lines, "\n")
}

var cliSlashCommands = []string{
	"/help", "/exit", "/quit", "/status", "/mode", "/session",
	"/config", "/prompt", "/monitor", "/trace", "/audit",
	"/steps", "/tasks", "/lessons", "/rag", "/cache",
	"/summarize", "/rewind", "/undo", "/interrupt", "/master", "/preempt",
	"/queue", "/attach", "/pipeline", "/whitelist", "/mcp",
	"/multiagent", "/tool", "/events", "/model", "/cd",
	"/diff", "/ckpt", "/dryrun", "/replay", "/plan",
	"/ask", "/skills", "/version",
}

// NewCompleter 为 REPL 提供斜杠命令与 @工作区文件 路径自动补全。
func NewCompleter(workDir string) readline.AutoCompleter {
	return &cliAutoCompleter{workDir: workDir}
}

type cliAutoCompleter struct {
	workDir string
}

func (c *cliAutoCompleter) Do(line []rune, pos int) ([][]rune, int) {
	if pos < 0 || pos > len(line) {
		pos = len(line)
	}
	prefix := string(line[:pos])

	// 1. 行首斜杠命令补全
	if strings.HasPrefix(prefix, "/") && !strings.ContainsAny(prefix, " \t") {
		var matches [][]rune
		for _, cmd := range cliSlashCommands {
			if strings.HasPrefix(cmd, prefix) {
				matches = append(matches, []rune(cmd[len(prefix):]))
			}
		}
		return matches, len(prefix)
	}

	// 2. @file 工作区相对路径补全
	atIdx := strings.LastIndex(prefix, "@")
	if atIdx >= 0 && (atIdx == 0 || prefix[atIdx-1] == ' ' || prefix[atIdx-1] == '\t') {
		partial := prefix[atIdx+1:]
		if !strings.ContainsAny(partial, " \t") {
			files := collectWorkspaceFiles(c.workDir, 200)
			var matches [][]rune
			for _, f := range files {
				if strings.HasPrefix(f, partial) {
					matches = append(matches, []rune(f[len(partial):]))
				}
			}
			return matches, len(partial)
		}
	}
	return nil, 0
}

func collectWorkspaceFiles(workDir string, maxFiles int) []string {
	if strings.TrimSpace(workDir) == "" {
		return nil
	}
	var out []string
	_ = filepath.WalkDir(workDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" || name == ".flintway" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(workDir, path)
		if err != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		if len(out) >= maxFiles {
			return fs.SkipAll
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// CompletionScript 生成主流 Shell 的自动补全脚本。
func CompletionScript(shell string) (string, error) {
	cmds := strings.Join(cliSlashCommands, " ")
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "bash":
		return fmt.Sprintf(`_flintway_completions() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local flags="-workdir -p -mode -model -plain -json -resume -master -completion -no-memory -no-rag -no-mcp -no-multi -no-shell -version"
  COMPREPLY=( $(compgen -W "${flags}" -- "${cur}") )
}
complete -F _flintway_completions flintway
`), nil
	case "zsh":
		return fmt.Sprintf(`#compdef flintway
_flintway() {
  _arguments \
    '-workdir[Workspace directory]:dir:_directories' \
    '-p[Single-shot prompt]:prompt:' \
    '-mode[Permission mode]:mode:(readonly ask fast auto)' \
    '-model[Override model]:model:' \
    '-plain[Disable ANSI styling]' \
    '-json[Structured JSON output]' \
    '-resume[Resume latest session]' \
    '-master[Enable Master Mode immediate preempt]' \
    '-completion[Print shell completion]:shell:(bash zsh fish pwsh)' \
    '-version[Print version]'
}
# Slash commands: %s
compdef _flintway flintway
`, cmds), nil
	case "fish":
		return `complete -c flintway -l workdir -d "Workspace directory" -r
complete -c flintway -s p -d "Single-shot prompt" -r
complete -c flintway -l mode -d "Permission mode" -xa "readonly ask fast auto"
complete -c flintway -l model -d "Override model" -r
complete -c flintway -l plain -d "Disable ANSI colors"
complete -c flintway -l json -d "Structured JSON output"
complete -c flintway -l resume -d "Resume latest session"
complete -c flintway -l master -d "Enable Master Mode"
complete -c flintway -l completion -d "Print completion script" -xa "bash zsh fish pwsh"
complete -c flintway -l version -d "Print version"
`, nil
	case "pwsh", "powershell":
		return `Register-ArgumentCompleter -Native -CommandName flintway -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  @('-workdir','-p','-mode','-model','-plain','-json','-resume','-master','-completion','-no-memory','-no-rag','-no-mcp','-no-multi','-no-shell','-version') |
    Where-Object { $_ -like "$wordToComplete*" } |
    ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterName', $_) }
}
`, nil
	default:
		return "", fmt.Errorf("不支持的 shell: %q（可选: bash | zsh | fish | pwsh）", shell)
	}
}
