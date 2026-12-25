package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chzyer/readline"
	"github.com/flint-way/core/agent"
)

type fakeLinePromptReader struct {
	lines   []struct {
		text string
		err  error
	}
	idx     int
	prompts []string
}

func (f *fakeLinePromptReader) SetPrompt(p string) {
	f.prompts = append(f.prompts, p)
}

func (f *fakeLinePromptReader) Readline() (string, error) {
	if f.idx >= len(f.lines) {
		return "", io.EOF
	}
	item := f.lines[f.idx]
	f.idx++
	return item.text, item.err
}

func TestReadMultilineInput(t *testing.T) {
	// 1. 行尾 `\` 续行
	r1 := &fakeLinePromptReader{
		lines: []struct {
			text string
			err  error
		}{
			{text: `line1 \`},
			{text: `line2 \`},
			{text: `line3`},
		},
	}
	got, err := readMultilineInput(r1, "main> ")
	if err != nil || got != "line1 \nline2 \nline3" {
		t.Fatalf("unexpected backslash multiline: got=%q err=%v", got, err)
	}

	// 2. """ 块模式
	r2 := &fakeLinePromptReader{
		lines: []struct {
			text string
			err  error
		}{
			{text: `"""`},
			{text: `hello`},
			{text: `world`},
			{text: `"""`},
		},
	}
	got, err = readMultilineInput(r2, "main> ")
	if err != nil || got != "hello\nworld" {
		t.Fatalf("unexpected triple-quote block: got=%q err=%v", got, err)
	}

	// 3. 单行闭合 """abc"""
	r3 := &fakeLinePromptReader{
		lines: []struct {
			text string
			err  error
		}{
			{text: `"""single line"""`},
		},
	}
	got, err = readMultilineInput(r3, "main> ")
	if err != nil || got != "single line" {
		t.Fatalf("unexpected single-line triple-quote: got=%q err=%v", got, err)
	}

	// 4. Ctrl+C 取消块模式
	r4 := &fakeLinePromptReader{
		lines: []struct {
			text string
			err  error
		}{
			{text: `"""`},
			{text: `partial`},
			{err: readline.ErrInterrupt},
		},
	}
	_, err = readMultilineInput(r4, "main> ")
	if !errors.Is(err, errMultilineCanceled) {
		t.Fatalf("expected errMultilineCanceled, got %v", err)
	}
}

func TestExpandAtFileMentions(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "big.txt"), []byte(strings.Repeat("a", maxAtFileBytes+100)), 0644)
	_ = os.WriteFile(filepath.Join(dir, "bin.dat"), []byte{0x00, 0x01, 0x02, 0x03}, 0644)
	_ = os.WriteFile(filepath.Join(dir, "pic.png"), []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, 0644)

	var attachedPaths []string
	attachFn := func(p string) error {
		attachedPaths = append(attachedPaths, filepath.Base(p))
		return nil
	}

	msg := "请看 @main.go 和 @pic.png 以及 @bin.dat，忽略邮箱 user@main.go 和代码块 `@main.go`"
	expanded, injected, attached, notices := expandAtFileMentions(dir, msg, attachFn)

	if len(injected) != 1 || injected[0] != "main.go" {
		t.Fatalf("unexpected injected: %v", injected)
	}
	if len(attached) != 1 || attached[0] != "pic.png" || len(attachedPaths) != 1 {
		t.Fatalf("unexpected attached: %v / %v", attached, attachedPaths)
	}
	if !strings.Contains(expanded, `<file path="main.go">`) || !strings.Contains(expanded, "package main") {
		t.Fatalf("missing injected file content: %q", expanded)
	}
	if len(notices) == 0 || !strings.Contains(notices[0], "二进制") {
		t.Fatalf("expected binary skip notice, got %v", notices)
	}

	// 单文件截断测试
	expBig, injBig, _, notBig := expandAtFileMentions(dir, "check @big.txt", nil)
	if len(injBig) != 1 || !strings.Contains(expBig, "... [truncated]") || len(notBig) == 0 {
		t.Fatalf("expected big.txt truncation, got len=%d notices=%v", len(expBig), notBig)
	}
}

func TestRunLocalShellBoundary(t *testing.T) {
	ag := agent.NewAgent()
	ag.WorkDir = t.TempDir()
	ag.DisableTrace = true
	defer ag.Close()

	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.AllowShell = false
	b.runLocalShell(context.Background(), "echo hello")
	if !strings.Contains(out.String(), "禁用") {
		t.Fatalf("expected -no-shell block notice, got %q", out.String())
	}

	out.Reset()
	b.AllowShell = true
	b.runLocalShell(context.Background(), "echo flintway_shell_ok")
	if !strings.Contains(out.String(), "flintway_shell_ok") {
		t.Fatalf("expected shell output, got %q", out.String())
	}
}

func TestStreamMarkdownWriterAndFormatters(t *testing.T) {
	var out bytes.Buffer
	w := NewStreamMarkdownWriter(&out, false)
	w.WriteChunk("# Title\nHello **world** and `code`\n```go\nfmt.Println()\n```\nTail")
	w.Flush()

	res := out.String()
	if !strings.Contains(res, "\x1b[1;36m# Title\x1b[0m") ||
		!strings.Contains(res, "\x1b[1mworld\x1b[0m") ||
		!strings.Contains(res, "\x1b[96m`code`\x1b[0m") ||
		!strings.Contains(res, "\x1b[36mfmt.Println()\x1b[0m") ||
		!strings.HasSuffix(res, "Tail") {
		t.Fatalf("unexpected markdown render: %q", res)
	}

	var plainOut bytes.Buffer
	pw := NewStreamMarkdownWriter(&plainOut, true)
	pw.WriteChunk("# Title\n**bold**")
	pw.Flush()
	if plainOut.String() != "# Title\n**bold**" {
		t.Fatalf("plain mode should pass through raw text, got %q", plainOut.String())
	}

	ag := agent.NewAgent()
	ag.WorkDir = filepath.Join(t.TempDir(), "myproj")
	_ = os.MkdirAll(ag.WorkDir, 0755)
	ag.Model = "openai/gpt-4o-mini"
	ag.SetDryRun(true)
	ag.SetMasterMode(true)
	ag.EnterPlanMode()
	ag.DisableTrace = true
	defer ag.Close()

	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.Plain = true
	prompt := b.formatPrompt()
	if !strings.Contains(prompt, "gpt-4o-mini") ||
		!strings.Contains(prompt, "[dryrun]") ||
		!strings.Contains(prompt, "[plan]") ||
		!strings.Contains(prompt, "[master]") ||
		!strings.Contains(prompt, "myproj>") {
		t.Fatalf("unexpected prompt: %q", prompt)
	}

	summary := formatTurnSummary(2400*time.Millisecond, 3, 1240, 480, true)
	if summary != "── 2.4s · 3 tools · 1,240 in / 480 out ──" {
		t.Fatalf("unexpected summary: %q", summary)
	}
}

func TestDynamicCompleterAndSubcommands(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	_ = os.WriteFile(filepath.Join(dirA, "alpha.go"), []byte("package a"), 0644)
	_ = os.WriteFile(filepath.Join(dirB, "beta.go"), []byte("package b"), 0644)

	cur := dirA
	comp := NewDynamicCompleter(func() string { return cur })

	// 二级子命令补全
	m1, off1 := comp.Do([]rune("/mode re"), 8)
	if off1 != 2 || len(m1) != 1 || string(m1[0]) != "adonly" {
		t.Fatalf("unexpected /mode subcommand completion: %v off=%d", m1, off1)
	}

	// 切换目录后实时生效
	m2, _ := comp.Do([]rune("@al"), 3)
	if len(m2) != 1 || string(m2[0]) != "pha.go" {
		t.Fatalf("expected alpha.go in dirA, got %v", m2)
	}
	cur = dirB
	m3, _ := comp.Do([]rune("@be"), 3)
	if len(m3) != 1 || string(m3[0]) != "ta.go" {
		t.Fatalf("expected beta.go after chdir to dirB, got %v", m3)
	}
}

func TestCommandsExportClearMCPAndPipeline(t *testing.T) {
	ag := agent.NewAgent()
	ag.WorkDir = t.TempDir()
	ag.DisableTrace = true
	ag.Messages = []agent.Message{
		{Role: "system", Message: "sys"},
		{Role: "user", Message: "hello"},
		{Role: "assistant", Message: ""},
		{Role: "tool", Message: "tool raw"},
		{Role: "assistant", Message: "hi there"},
	}
	defer ag.Close()

	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)

	// /export
	exportPath := filepath.Join(ag.WorkDir, "out.md")
	handled, _ := b.handleCommand(context.Background(), "/export out.md")
	if !handled {
		t.Fatal("/export not handled")
	}
	raw, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatalf("read exported file failed: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, "## User\n\nhello") ||
		!strings.Contains(content, "## Assistant\n\nhi there") ||
		strings.Contains(content, "tool raw") ||
		strings.Contains(content, "sys") {
		t.Fatalf("unexpected exported markdown:\n%s", content)
	}

	// /clear
	out.Reset()
	b.Plain = false
	_, _ = b.handleCommand(context.Background(), "/clear")
	if !strings.Contains(out.String(), "\x1b[2J\x1b[H") {
		t.Fatalf("expected ANSI clear sequence, got %q", out.String())
	}

	// /mcp close should NOT close agent
	out.Reset()
	_, _ = b.handleCommand(context.Background(), "/mcp close")
	if !strings.Contains(out.String(), "热断开") {
		t.Fatalf("unexpected /mcp close output: %q", out.String())
	}

	// /pipeline removed from cliSlashCommands but still prints migration notice
	for _, cmd := range cliSlashCommands {
		if cmd == "/pipeline" {
			t.Fatal("/pipeline should be removed from cliSlashCommands")
		}
	}
	out.Reset()
	_, _ = b.handleCommand(context.Background(), "/pipeline")
	if !strings.Contains(out.String(), "废弃") {
		t.Fatalf("expected /pipeline deprecation notice, got %q", out.String())
	}
}

func TestSendMessageStreamJSONAndAttachFile(t *testing.T) {
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello \"},\"finish_reason\":null}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ndjson\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer llmSrv.Close()

	ag := agent.NewAgent()
	ag.WorkDir = t.TempDir()
	ag.BaseUrl = llmSrv.URL
	ag.ApiKey = "test-key"
	ag.Model = "test-model"
	ag.DisableTrace = true
	defer ag.Close()

	notePath := filepath.Join(ag.WorkDir, "note.txt")
	_ = os.WriteFile(notePath, []byte("attached body"), 0644)

	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.Plain = true
	b.Quiet = true
	b.StreamJSON = true

	if _, err := b.AttachFile("note.txt"); err != nil {
		t.Fatalf("AttachFile failed: %v", err)
	}
	if err := b.SendMessageStreamJSON(context.Background(), "say hi"); err != nil {
		t.Fatalf("SendMessageStreamJSON failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 NDJSON lines, got %d: %s", len(lines), out.String())
	}
	var types []string
	for _, ln := range lines {
		var ev StreamJSONEvent
		if err := json.Unmarshal([]byte(ln), &ev); err != nil {
			t.Fatalf("invalid JSON line %q: %v", ln, err)
		}
		types = append(types, ev.Type)
	}
	if types[0] != "start" || types[len(types)-1] != "done" {
		t.Fatalf("unexpected NDJSON event sequence: %v", types)
	}
}

func TestDetectProjectVerifyConfigAndInitWizard(t *testing.T) {
	cases := []struct {
		file string
		cmd  string
	}{
		{"go.mod", "go"},
		{"package.json", "npm"},
		{"pyproject.toml", "pytest"},
		{"Cargo.toml", "cargo"},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, tc.file), []byte("x"), 0644)
		cmd, _, _, _, ok := DetectProjectVerifyConfig(dir)
		if !ok || cmd != tc.cmd {
			t.Fatalf("DetectProjectVerifyConfig(%s) = (%q, %v), want %q", tc.file, cmd, ok, tc.cmd)
		}
	}

	workDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(workDir, "go.mod"), []byte("module demo"), 0644)
	envPath := filepath.Join(t.TempDir(), ".flintway", ".env")

	answers := []string{
		"https://api.example.com/v1",
		"sk-test-123",
		"gpt-4o",
		"y",
	}
	idx := 0
	var out bytes.Buffer
	err := runInitWizardWithEnvPath(workDir, envPath, func(prompt string) (string, error) {
		if idx >= len(answers) {
			return "", nil
		}
		v := answers[idx]
		idx++
		return v, nil
	}, &out)
	if err != nil {
		t.Fatalf("runInitWizardWithEnvPath failed: %v", err)
	}

	envRaw, err := os.ReadFile(envPath)
	if err != nil || !strings.Contains(string(envRaw), "API_KEY=sk-test-123") {
		t.Fatalf("unexpected .env file: err=%v content=%q", err, string(envRaw))
	}
	verifyRaw, err := os.ReadFile(filepath.Join(workDir, ".flintway", "verify.json"))
	if err != nil || !strings.Contains(string(verifyRaw), `"command": "go"`) {
		t.Fatalf("unexpected verify.json: err=%v content=%q", err, string(verifyRaw))
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func TestCLISpinnerStartStopRestart(t *testing.T) {
	var printMu sync.Mutex
	var out syncBuffer
	sp := newCLISpinner(&out, &printMu, true)

	sp.Start("思考中...")
	time.Sleep(110 * time.Millisecond)

	printMu.Lock()
	sp.StopAndClearLocked()
	printMu.Unlock()

	if !strings.Contains(out.String(), "思考中...") || !strings.Contains(out.String(), "\r\x1b[2K") {
		t.Fatalf("expected spinner output and clear sequence, got %q", out.String())
	}

	// 可安全重启与再次停止
	sp.Start("运行 read_file...")
	time.Sleep(110 * time.Millisecond)
	printMu.Lock()
	sp.StopAndClearLocked()
	printMu.Unlock()

	if !strings.Contains(out.String(), "运行 read_file...") {
		t.Fatalf("expected restarted spinner label, got %q", out.String())
	}
}
