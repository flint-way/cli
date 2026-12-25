package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/flint-way/core/agent"
)

// StreamMarkdownWriter 是零重依赖的流式逐行 Markdown 着色器。
type StreamMarkdownWriter struct {
	out         io.Writer
	plain       bool
	inCodeBlock bool
	buf         strings.Builder
}

func NewStreamMarkdownWriter(out io.Writer, plain bool) *StreamMarkdownWriter {
	return &StreamMarkdownWriter{
		out:   out,
		plain: plain,
	}
}

func (w *StreamMarkdownWriter) WriteChunk(s string) {
	if s == "" {
		return
	}
	if w.plain {
		_, _ = io.WriteString(w.out, s)
		return
	}
	for {
		idx := strings.IndexByte(s, '\n')
		if idx < 0 {
			w.buf.WriteString(s)
			return
		}
		w.buf.WriteString(s[:idx])
		line := strings.TrimSuffix(w.buf.String(), "\r")
		w.buf.Reset()
		_, _ = io.WriteString(w.out, w.renderLine(line)+"\n")
		s = s[idx+1:]
		if s == "" {
			return
		}
	}
}

func (w *StreamMarkdownWriter) Flush() {
	if w.plain {
		return
	}
	if w.buf.Len() > 0 {
		line := strings.TrimSuffix(w.buf.String(), "\r")
		w.buf.Reset()
		_, _ = io.WriteString(w.out, w.renderLine(line))
	}
	if w.inCodeBlock {
		w.inCodeBlock = false
		_, _ = io.WriteString(w.out, "\x1b[0m")
	}
}

func (w *StreamMarkdownWriter) renderLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "```") {
		w.inCodeBlock = !w.inCodeBlock
		return "\x1b[90m" + line + "\x1b[0m"
	}
	if w.inCodeBlock {
		return "\x1b[36m" + line + "\x1b[0m"
	}
	if strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "## ") ||
		strings.HasPrefix(trimmed, "### ") || strings.HasPrefix(trimmed, "#### ") {
		return "\x1b[1;36m" + line + "\x1b[0m"
	}
	return renderInlineMarkdown(line)
}

func renderInlineMarkdown(line string) string {
	if !strings.ContainsRune(line, '`') && !strings.Contains(line, "**") {
		return line
	}
	var out strings.Builder
	i := 0
	for i < len(line) {
		if line[i] == '`' {
			end := strings.IndexByte(line[i+1:], '`')
			if end >= 0 {
				code := line[i : i+1+end+1]
				out.WriteString("\x1b[96m")
				out.WriteString(code)
				out.WriteString("\x1b[0m")
				i = i + 1 + end + 1
				continue
			}
		}
		if strings.HasPrefix(line[i:], "**") {
			end := strings.Index(line[i+2:], "**")
			if end > 0 {
				bold := line[i+2 : i+2+end]
				out.WriteString("\x1b[1m")
				out.WriteString(bold)
				out.WriteString("\x1b[0m")
				i = i + 2 + end + 2
				continue
			}
		}
		out.WriteByte(line[i])
		i++
	}
	return out.String()
}

func shortModelName(model string) string {
	m := strings.TrimSpace(model)
	if m == "" {
		return "default"
	}
	if idx := strings.LastIndex(m, "/"); idx >= 0 && idx < len(m)-1 {
		m = m[idx+1:]
	}
	if len(m) > 20 {
		return m[:19] + "…"
	}
	return m
}

func (b *Bridge) formatPrompt() string {
	if b.ag == nil {
		if b.Plain {
			return "flintway> "
		}
		return "\x1b[1;37mflintway>\x1b[0m "
	}

	mode := string(b.ag.GetPermissionMode())
	model := shortModelName(b.ag.Model)
	dirName := filepath.Base(b.ag.WorkDir)
	if dirName == "" || dirName == "." || dirName == string(filepath.Separator) {
		dirName = "flintway"
	}

	var badges []string
	if b.ag.IsDryRun() {
		badges = append(badges, "[dryrun]")
	}
	if b.ag.GetRunMode() == agent.ModePlan {
		badges = append(badges, "[plan]")
	}
	if b.ag.IsMasterMode() {
		badges = append(badges, "[master]")
	}
	badgeStr := ""
	if len(badges) > 0 {
		badgeStr = " " + strings.Join(badges, "")
	}

	if b.Plain {
		return fmt.Sprintf("[%s|%s]%s %s> ", mode, model, badgeStr, dirName)
	}
	coloredBadges := ""
	if badgeStr != "" {
		coloredBadges = " \x1b[33m" + strings.Join(badges, "") + "\x1b[0m"
	}
	return fmt.Sprintf("\x1b[90m[\x1b[36m%s\x1b[90m|\x1b[35m%s\x1b[90m]\x1b[0m%s \x1b[1;37m%s>\x1b[0m ",
		mode, model, coloredBadges, dirName)
}

func formatCommaInt64(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

func formatTurnSummary(elapsed time.Duration, toolCount int, inTokens, outTokens int64, plain bool) string {
	var parts []string
	secs := elapsed.Seconds()
	if secs >= 0.1 {
		parts = append(parts, fmt.Sprintf("%.1fs", secs))
	} else {
		parts = append(parts, fmt.Sprintf("%dms", elapsed.Milliseconds()))
	}
	if toolCount > 0 {
		unit := "tools"
		if toolCount == 1 {
			unit = "tool"
		}
		parts = append(parts, fmt.Sprintf("%d %s", toolCount, unit))
	}
	if inTokens > 0 || outTokens > 0 {
		parts = append(parts, fmt.Sprintf("%s in / %s out", formatCommaInt64(inTokens), formatCommaInt64(outTokens)))
	}
	line := "── " + strings.Join(parts, " · ") + " ──"
	if plain {
		return line
	}
	return "\x1b[90m" + line + "\x1b[0m"
}
