package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/chzyer/readline"
)

const (
	maxAtFileBytes      = 64 * 1024
	maxAtFileTotalBytes = 128 * 1024
	maxHistoryLimit     = 1000
)

var errMultilineCanceled = errors.New("multiline input canceled")

type linePromptReader interface {
	SetPrompt(string)
	Readline() (string, error)
}

func hasTrailingBackslash(s string) bool {
	cnt := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		cnt++
	}
	return cnt%2 == 1
}

// readMultilineInput 支持行尾 `\` 续行与 `"""` 多行块输入，Ctrl+C 仅取消当前多行输入。
func readMultilineInput(rl linePromptReader, primaryPrompt string) (string, error) {
	line, err := rl.Readline()
	if err != nil {
		return "", err
	}

	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, `"""`) {
		rest := trimmed[3:]
		if strings.HasSuffix(rest, `"""`) && len(rest) >= 3 {
			return rest[:len(rest)-3], nil
		}
		var block []string
		if rest != "" {
			block = append(block, rest)
		}
		rl.SetPrompt("... ")
		defer rl.SetPrompt(primaryPrompt)
		for {
			next, err := rl.Readline()
			if err != nil {
				if errors.Is(err, readline.ErrInterrupt) {
					return "", errMultilineCanceled
				}
				return strings.Join(block, "\n"), err
			}
			nt := strings.TrimSpace(next)
			if nt == `"""` {
				return strings.Join(block, "\n"), nil
			}
			rightTrimmed := strings.TrimRight(next, " \t")
			if strings.HasSuffix(rightTrimmed, `"""`) {
				block = append(block, strings.TrimSuffix(rightTrimmed, `"""`))
				return strings.Join(block, "\n"), nil
			}
			block = append(block, next)
		}
	}

	if !hasTrailingBackslash(line) {
		return line, nil
	}

	var lines []string
	lines = append(lines, line[:len(line)-1])
	rl.SetPrompt("... ")
	defer rl.SetPrompt(primaryPrompt)
	for {
		next, err := rl.Readline()
		if err != nil {
			if errors.Is(err, readline.ErrInterrupt) {
				return "", errMultilineCanceled
			}
			return strings.Join(lines, "\n"), err
		}
		if hasTrailingBackslash(next) {
			lines = append(lines, next[:len(next)-1])
			continue
		}
		lines = append(lines, next)
		return strings.Join(lines, "\n"), nil
	}
}

func defaultHistoryPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	dir := filepath.Join(home, ".flintway")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return ""
	}
	return filepath.Join(dir, "history")
}

func shouldSaveHistory(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "/model add ") {
		return false
	}
	if strings.HasPrefix(lower, "/") {
		for _, kw := range []string{"api_key", "apikey", "secret", "password", "token", "sk-"} {
			if strings.Contains(lower, kw) {
				return false
			}
		}
	}
	return true
}

func sanitizeHistoryEntry(line string) string {
	s := strings.ReplaceAll(line, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// runLocalShell 在工作区目录直接执行 `!cmd` 本地命令，不经过 LLM。
func (b *Bridge) runLocalShell(ctx context.Context, cmdStr string) {
	if !b.AllowShell {
		fmt.Fprintln(b.out, "[shell] 已通过 -no-shell 禁用本地 Shell 执行。")
		return
	}
	cmdStr = strings.TrimSpace(cmdStr)
	if cmdStr == "" {
		fmt.Fprintln(b.out, "用法：!<command>")
		return
	}

	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	defer signal.Stop(sigCh)
	go func() {
		select {
		case <-sigCh:
			cancel()
		case <-cmdCtx.Done():
		}
	}()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		if ps, err := exec.LookPath("powershell"); err == nil && ps != "" {
			cmd = exec.CommandContext(cmdCtx, ps, "-NoProfile", "-Command", cmdStr)
		} else {
			cmd = exec.CommandContext(cmdCtx, "cmd", "/C", cmdStr)
		}
	} else {
		cmd = exec.CommandContext(cmdCtx, "sh", "-c", cmdStr)
	}
	if b.ag != nil && b.ag.WorkDir != "" {
		cmd.Dir = b.ag.WorkDir
	}
	cmd.Stdout = b.out
	cmd.Stderr = b.out

	if err := cmd.Run(); err != nil {
		if cmdCtx.Err() != nil {
			fmt.Fprintln(b.out, "\n[shell] 已中断。")
			return
		}
		fmt.Fprintf(b.out, "[shell] 命令退出: %v\n", err)
	}
}

func maskCodeSpans(text string) []bool {
	masked := make([]bool, len(text))
	i := 0
	inFence := false
	inInline := false
	for i < len(text) {
		if !inInline && strings.HasPrefix(text[i:], "```") {
			inFence = !inFence
			for j := 0; j < 3 && i+j < len(text); j++ {
				masked[i+j] = true
			}
			i += 3
			continue
		}
		if !inFence && text[i] == '`' {
			inInline = !inInline
			masked[i] = true
			i++
			continue
		}
		if inFence || inInline {
			masked[i] = true
		}
		i++
	}
	return masked
}

func isAtBoundaryBefore(text string, idx int) bool {
	if idx == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[:idx])
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case '(', '[', '{', '<', '"', '\'', '（', '【', '「', '，', '。', '：', '；', '、':
		return true
	default:
		return false
	}
}

func trimTrailingPunct(s string) string {
	return strings.TrimRight(s, ",.;:!?)]}>，。；：！？）】」")
}

func isImageFile(path string, head []byte) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico":
		return true
	case ".svg":
		return false
	}
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" && len(head) > 0 {
		mimeType = http.DetectContentType(head)
	}
	return strings.HasPrefix(mimeType, "image/")
}

func isLikelyBinary(head []byte) bool {
	if len(head) == 0 {
		return false
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	ct := http.DetectContentType(head)
	if strings.HasPrefix(ct, "text/") {
		return false
	}
	switch {
	case strings.Contains(ct, "json"),
		strings.Contains(ct, "xml"),
		strings.Contains(ct, "javascript"),
		strings.Contains(ct, "x-sh"):
		return false
	}
	return !utf8.Valid(head)
}

// expandAtFileMentions 解析消息中的 @file 引用并注入文本上下文或挂载图片附件。
func expandAtFileMentions(workDir, text string, attachFn func(path string) error) (expanded string, injected []string, attached []string, notices []string) {
	if strings.TrimSpace(workDir) == "" || !strings.Contains(text, "@") {
		return text, nil, nil, nil
	}
	absWorkDir, err := filepath.Abs(workDir)
	if err != nil {
		return text, nil, nil, nil
	}

	masked := maskCodeSpans(text)
	seen := make(map[string]bool)
	var blocks []string
	totalBytes := 0

	for i := 0; i < len(text); i++ {
		if masked[i] || text[i] != '@' || !isAtBoundaryBefore(text, i) {
			continue
		}
		j := i + 1
		for j < len(text) && !masked[j] {
			r, size := utf8.DecodeRuneInString(text[j:])
			if unicode.IsSpace(r) || strings.ContainsRune(`"'<>|,;)]}!?,，。；：！？）】」、`, r) {
				break
			}
			j += size
		}
		rawToken := trimTrailingPunct(text[i+1 : j])
		i = j - 1
		if rawToken == "" || strings.Contains(rawToken, "@") {
			continue
		}

		candidate := filepath.FromSlash(rawToken)
		var absPath string
		if filepath.IsAbs(candidate) {
			absPath = filepath.Clean(candidate)
		} else {
			absPath = filepath.Clean(filepath.Join(absWorkDir, candidate))
		}
		rel, err := filepath.Rel(absWorkDir, absPath)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		relSlash := filepath.ToSlash(rel)
		if seen[relSlash] {
			continue
		}

		info, err := os.Stat(absPath)
		if err != nil || info.IsDir() {
			continue
		}
		seen[relSlash] = true

		data, err := os.ReadFile(absPath)
		if err != nil {
			notices = append(notices, fmt.Sprintf("[context] 读取 %s 失败: %v", relSlash, err))
			continue
		}
		head := data
		if len(head) > 512 {
			head = head[:512]
		}
		if isImageFile(absPath, head) {
			if attachFn != nil {
				if err := attachFn(absPath); err != nil {
					notices = append(notices, fmt.Sprintf("[context] 自动附加图片 %s 失败: %v", relSlash, err))
				} else {
					attached = append(attached, relSlash)
				}
			} else {
				notices = append(notices, fmt.Sprintf("[context] 图片 %s 请改用 /attach %s", relSlash, relSlash))
			}
			continue
		}
		if isLikelyBinary(head) {
			notices = append(notices, fmt.Sprintf("[context] 跳过二进制文件 %s，请改用 /attach %s", relSlash, relSlash))
			continue
		}

		if totalBytes >= maxAtFileTotalBytes {
			notices = append(notices, fmt.Sprintf("[context] 已达单轮注入上限 (%dKB)，跳过 %s", maxAtFileTotalBytes/1024, relSlash))
			continue
		}

		content := string(data)
		truncated := false
		if len(content) > maxAtFileBytes {
			content = content[:maxAtFileBytes]
			truncated = true
		}
		if totalBytes+len(content) > maxAtFileTotalBytes {
			remain := maxAtFileTotalBytes - totalBytes
			if remain <= 0 {
				notices = append(notices, fmt.Sprintf("[context] 已达单轮注入上限 (%dKB)，跳过 %s", maxAtFileTotalBytes/1024, relSlash))
				continue
			}
			content = content[:remain]
			truncated = true
		}
		totalBytes += len(content)
		if truncated {
			content += "\n... [truncated]"
			notices = append(notices, fmt.Sprintf("[context] 文件 %s 已按上限截断注入", relSlash))
		}

		injected = append(injected, relSlash)
		blocks = append(blocks, fmt.Sprintf("<file path=%q>\n%s\n</file>", relSlash, content))
	}

	if len(blocks) == 0 {
		return text, nil, attached, notices
	}
	return text + "\n\n" + strings.Join(blocks, "\n\n"), injected, attached, notices
}
