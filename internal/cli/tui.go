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
	"/queue", "/attach", "/copy", "/export", "/clear", "/init",
	"/whitelist", "/mcp", "/multiagent", "/tool", "/events",
	"/model", "/cd", "/diff", "/ckpt", "/dryrun", "/replay",
	"/plan", "/ask", "/interview", "/skills", "/version",
}

var slashSubcommands = map[string][]string{
	"/mode":    {"readonly", "ask", "fast", "auto"},
	"/session": {"list", "new", "switch", "rename", "delete", "id"},
	"/dryrun":  {"get", "set", "list", "commit", "discard", "verify"},
	"/model":   {"list", "use", "add", "remove", "remote", "fetch", "sync", "store", "health"},
	"/ckpt":    {"save", "restore", "list", "fork"},
	"/replay":  {"list", "run", "show", "diff", "compare"},
	"/plan":    {"on", "off", "status", "submit"},
	"/master":  {"on", "off"},
	"/tasks":   {"list", "status", "kill"},
	"/attach":  {"list", "clear"},
}

// NewCompleter 为 REPL 提供斜杠命令与 @工作区文件 路径自动补全。
func NewCompleter(workDir string) readline.AutoCompleter {
	return NewDynamicCompleter(func() string { return workDir })
}

// NewDynamicCompleter 为 REPL 提供动态工作区路径的自动补全（支持 /cd 切换后实时生效）。
func NewDynamicCompleter(workDirFn func() string) readline.AutoCompleter {
	return &cliAutoCompleter{workDirFn: workDirFn}
}

type cliAutoCompleter struct {
	workDirFn func() string
}

func (c *cliAutoCompleter) currentWorkDir() string {
	if c.workDirFn != nil {
		return c.workDirFn()
	}
	return ""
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

	// 2. 二级子命令补全（如 "/mode re" 或 "/attach main"）
	if strings.HasPrefix(prefix, "/") {
		fields := strings.Fields(prefix)
		if len(fields) >= 1 {
			cmd := strings.ToLower(fields[0])
			trailingSpace := strings.HasSuffix(prefix, " ") || strings.HasSuffix(prefix, "\t")
			if len(fields) == 1 && trailingSpace {
				return c.completeSubcommand(cmd, "")
			}
			if len(fields) == 2 && !trailingSpace {
				return c.completeSubcommand(cmd, fields[1])
			}
		}
	}

	// 3. @file 工作区相对路径补全
	atIdx := strings.LastIndex(prefix, "@")
	if atIdx >= 0 && (atIdx == 0 || prefix[atIdx-1] == ' ' || prefix[atIdx-1] == '\t') {
		partial := prefix[atIdx+1:]
		if !strings.ContainsAny(partial, " \t") {
			files := collectWorkspaceFiles(c.currentWorkDir(), 200)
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

func (c *cliAutoCompleter) completeSubcommand(cmd, partial string) ([][]rune, int) {
	subs, ok := slashSubcommands[cmd]
	var candidates []string
	if ok {
		candidates = append(candidates, subs...)
	}
	if cmd == "/attach" {
		candidates = append(candidates, collectWorkspaceFiles(c.currentWorkDir(), 200)...)
	}
	if len(candidates) == 0 {
		return nil, 0
	}
	var matches [][]rune
	for _, cand := range candidates {
		if strings.HasPrefix(cand, partial) {
			matches = append(matches, []rune(cand[len(partial):]))
		}
	}
	return matches, len(partial)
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
  local flags="-workdir -p -mode -model -attach -session -timeout -plain -json -stream-json -resume -master -init -completion -no-memory -no-rag -no-mcp -no-multi -no-shell -version"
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
    '*-attach[Attach file or image]:file:_files' \
    '-session[Resume specific session ID]:session:' \
    '-timeout[Single turn timeout]:duration:' \
    '-plain[Disable ANSI styling]' \
    '-json[Structured JSON output]' \
    '-stream-json[NDJSON realtime event stream]' \
    '-resume[Resume latest session]' \
    '-master[Enable Master Mode immediate preempt]' \
    '-init[Run interactive initialization wizard]' \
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
complete -c flintway -l attach -d "Attach file or image" -r
complete -c flintway -l session -d "Resume specific session ID" -r
complete -c flintway -l timeout -d "Single turn timeout" -r
complete -c flintway -l plain -d "Disable ANSI colors"
complete -c flintway -l json -d "Structured JSON output"
complete -c flintway -l stream-json -d "NDJSON realtime event stream"
complete -c flintway -l resume -d "Resume latest session"
complete -c flintway -l master -d "Enable Master Mode"
complete -c flintway -l init -d "Run initialization wizard"
complete -c flintway -l completion -d "Print completion script" -xa "bash zsh fish pwsh"
complete -c flintway -l version -d "Print version"
`, nil
	case "pwsh", "powershell":
		return `Register-ArgumentCompleter -Native -CommandName flintway -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  @('-workdir','-p','-mode','-model','-attach','-session','-timeout','-plain','-json','-stream-json','-resume','-master','-init','-completion','-no-memory','-no-rag','-no-mcp','-no-multi','-no-shell','-version') |
    Where-Object { $_ -like "$wordToComplete*" } |
    ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterName', $_) }
}
`, nil
	default:
		return "", fmt.Errorf("不支持的 shell: %q（可选: bash | zsh | fish | pwsh）", shell)
	}
}
