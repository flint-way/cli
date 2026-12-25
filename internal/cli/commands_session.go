package cli

import (
	"context"
	"encoding/base64"
	"fmt"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/flint-way/core/agent"
	"github.com/flint-way/core/platform"
)

func (b *Bridge) handleSession(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/session <list|new|switch|rename|delete|id> [参数...]")
		return
	}
	switch args[0] {
	case "list":
		sessions := b.ag.ListSessions()
		if len(sessions) == 0 {
			fmt.Fprintln(b.out, "暂无持久化会话（未启用 Memory 或尚无会话）。")
			return
		}
		cur := b.ag.CurrentSessionID()
		for _, s := range sessions {
			mark := " "
			if s.ID == cur {
				mark = "*"
			}
			fmt.Fprintf(b.out, "%s %-20s %-24s msgs=%d (%s)\n", mark, s.ID, s.Title, len(s.Messages), s.UpdatedAt.Format("01-02 15:04"))
		}
	case "new":
		title := strings.TrimSpace(strings.Join(args[1:], " "))
		if err := b.ag.NewSession(title); err != nil {
			fmt.Fprintf(b.out, "[session] 新建失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "[session] 已新建并切换至：%s\n", b.ag.CurrentSessionID())
	case "switch":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/session switch <id>")
			return
		}
		if err := b.ag.SwitchSession(args[1]); err != nil {
			fmt.Fprintf(b.out, "[session] 切换失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "[session] 已切换至：%s\n", b.ag.CurrentSessionID())
	case "rename":
		if len(args) < 3 {
			fmt.Fprintln(b.out, "用法：/session rename <id> <new_title>")
			return
		}
		if !b.ag.EnableMemory || b.ag.MemoryStore == nil {
			fmt.Fprintln(b.out, "[session] 记忆功能未启用，无法重命名。")
			return
		}
		title := strings.Join(strings.Fields(strings.TrimSpace(strings.Join(args[2:], " "))), " ")
		if title == "" {
			fmt.Fprintln(b.out, "[session] 会话标题不能为空。")
			return
		}
		if runes := []rune(title); len(runes) > 60 {
			title = string(runes[:60])
		}
		se, ok := b.ag.MemoryStore.Get(args[1])
		if !ok {
			fmt.Fprintf(b.out, "[session] 会话不存在：%s\n", args[1])
			return
		}
		se.Title = title
		if err := b.ag.MemoryStore.Save(se); err != nil {
			fmt.Fprintf(b.out, "[session] 重命名失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "[session] 已重命名 %s -> %s\n", se.ID, title)
	case "delete":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/session delete <id>")
			return
		}
		if err := b.ag.DeleteSession(args[1]); err != nil {
			fmt.Fprintf(b.out, "[session] 删除失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "[session] 已删除：%s（当前会话：%s）\n", args[1], b.ag.CurrentSessionID())
	case "id":
		fmt.Fprintf(b.out, "会话 ID：%s\n", b.ag.CurrentSessionID())
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleConfig 处理运行配置命令。

func (b *Bridge) handleCD(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(b.out, "用法：/cd <path>")
		return
	}
	abs, err := b.ag.ChangeWorkDir(args[0])
	if err != nil {
		fmt.Fprintf(b.out, "切换工作区失败: %v\n", err)
		return
	}
	fmt.Fprintf(b.out, "工作区已切换：%s\n", abs)
}

// handleDiff 查看当前工作区 Git 变更。
func (b *Bridge) handleDiff(ctx context.Context, args []string) {
	gitArgs := []string{"diff", "--stat"}
	if len(args) > 0 {
		gitArgs = append([]string{"diff", "--"}, args...)
	}
	cmd := exec.CommandContext(ctx, "git", gitArgs...)
	cmd.Dir = b.ag.WorkDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(b.out, "[diff] 执行失败: %v\n%s\n", err, strings.TrimSpace(string(out)))
		return
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		fmt.Fprintln(b.out, "[diff] 工作区无变更。")
		return
	}
	fmt.Fprintln(b.out, text)
}

// handleCheckpoint 处理检查点命令。
func (b *Bridge) handleCheckpoint(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/ckpt <save|restore|list|fork> [参数...]")
		return
	}
	switch args[0] {
	case "save":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/ckpt save <label>")
			return
		}
		cp := b.ag.SaveCheckpoint(args[1])
		fmt.Fprintf(b.out, "检查点已保存：id=%s label=%s turn=%d tokens=%d\n", cp.ID, cp.Label, cp.TurnCount, cp.TokensUsed)
	case "restore":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/ckpt restore <id>")
			return
		}
		cp, err := b.ag.RestoreCheckpoint(args[1])
		if err != nil {
			fmt.Fprintf(b.out, "恢复检查点失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "检查点已恢复：id=%s label=%s\n", cp.ID, cp.Label)
	case "list":
		cps := b.ag.ListCheckpoints()
		for _, c := range cps {
			fmt.Fprintf(b.out, "  %s %s (turn=%d tokens=%d)\n", c.ID, c.Label, c.TurnCount, c.TokensUsed)
		}
	case "fork":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/ckpt fork <from_id> [new_title]")
			return
		}
		fromID := args[1]
		title := ""
		if len(args) > 2 {
			title = strings.Join(args[2:], " ")
		}
		newID, err := b.ag.ForkFromCheckpoint(fromID, title)
		if err != nil {
			fmt.Fprintf(b.out, "分叉检查点失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "检查点已分叉：new_id=%s\n", newID)
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleDryRun 处理预演模式命令（直连 Core DryRun 管理器）。

func (b *Bridge) handleUndo() {
	if b.ag.UndoLastFileChange == nil {
		fmt.Fprintln(b.out, "[undo] 未启用文件快照功能。")
		return
	}
	msg, err := b.ag.UndoLastFileChange()
	if err != nil {
		fmt.Fprintf(b.out, "[undo] 撤销失败: %v\n", err)
		return
	}
	fmt.Fprintf(b.out, "[undo] %s\n", msg)
}

func (b *Bridge) handleRewind(args []string) {
	idx := 0
	if len(args) > 0 {
		n, err := strconv.Atoi(args[0])
		if err != nil {
			fmt.Fprintln(b.out, "用法：/rewind <turn_index(0-based)>")
			return
		}
		idx = n
	}
	rolled, err := b.ag.RollbackToUserTurn(idx)
	if err != nil {
		fmt.Fprintf(b.out, "[rewind] 回退失败: %v\n", err)
		return
	}
	fmt.Fprintf(b.out, "[rewind] 已回退到第 %d 轮之前，被撤回内容：%s\n", idx, rolled)
}

func (b *Bridge) AttachFile(path string) (agent.Attachment, error) {
	target := strings.TrimSpace(path)
	if target == "" {
		return agent.Attachment{}, fmt.Errorf("附件路径不能为空")
	}
	if !filepath.IsAbs(target) && b.ag != nil && b.ag.WorkDir != "" {
		target = filepath.Join(b.ag.WorkDir, target)
	}
	info, err := os.Stat(target)
	if err != nil {
		return agent.Attachment{}, fmt.Errorf("无法读取文件 %s: %w", target, err)
	}
	if info.IsDir() {
		return agent.Attachment{}, fmt.Errorf("%s 是目录，不能作为附件", target)
	}
	const maxAttachBytes = 10 << 20
	if info.Size() > maxAttachBytes {
		return agent.Attachment{}, fmt.Errorf("文件过大（最大 10MB）：%d bytes", info.Size())
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return agent.Attachment{}, fmt.Errorf("读取失败: %w", err)
	}
	mimeType := mime.TypeByExtension(filepath.Ext(target))
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	att := agent.Attachment{
		Name:   filepath.Base(target),
		Mime:   mimeType,
		Path:   target,
		Base64: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data),
	}
	b.mu.Lock()
	b.pendingAttachments = append(b.pendingAttachments, att)
	b.mu.Unlock()
	return att, nil
}

func (b *Bridge) handleAttach(args []string) {
	if len(args) == 0 || args[0] == "list" {
		b.mu.RLock()
		atts := b.pendingAttachments
		b.mu.RUnlock()
		if len(atts) == 0 {
			fmt.Fprintln(b.out, "[attach] 当前无待发送附件。")
			return
		}
		for i, a := range atts {
			fmt.Fprintf(b.out, "  %d. %s (%s)\n", i+1, a.Name, a.Mime)
		}
		return
	}
	if args[0] == "clear" {
		b.mu.Lock()
		b.pendingAttachments = nil
		b.mu.Unlock()
		fmt.Fprintln(b.out, "[attach] 已清空待发送附件。")
		return
	}
	target := strings.Join(args, " ")
	att, err := b.AttachFile(target)
	if err != nil {
		fmt.Fprintf(b.out, "[attach] %v\n", err)
		return
	}
	b.mu.RLock()
	cnt := len(b.pendingAttachments)
	b.mu.RUnlock()
	fmt.Fprintf(b.out, "[attach] 已添加附件 %s (%s)，待发送共 %d 项。\n", att.Name, att.Mime, cnt)
}

func (b *Bridge) handleCopy(ctx context.Context) {
	b.mu.RLock()
	reply := b.lastReply
	b.mu.RUnlock()
	if strings.TrimSpace(reply) == "" {
		fmt.Fprintln(b.out, "[copy] 暂无可复制的回复。")
		return
	}
	if err := platform.WriteClipboard(ctx, reply); err != nil {
		fmt.Fprintf(b.out, "[copy] 写入剪贴板失败: %v\n", err)
		return
	}
	fmt.Fprintf(b.out, "[copy] 已复制最近回复到剪贴板 (%d bytes)。\n", len(reply))
}

func (b *Bridge) handleExport(args []string) {
	sid := ""
	title := "当前会话"
	var msgs []agent.Message
	if b.ag != nil {
		sid = b.ag.CurrentSessionID()
		if b.ag.MemoryStore != nil && sid != "" {
			if se, ok := b.ag.MemoryStore.Get(sid); ok && se != nil {
				if se.Title != "" {
					title = se.Title
				}
				msgs = se.Messages
			}
		}
		if len(msgs) == 0 {
			msgs = b.ag.Messages
		}
	}

	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", title)
	if sid != "" {
		fmt.Fprintf(&md, "- Session ID: `%s`\n", sid)
	}
	fmt.Fprintf(&md, "- Exported At: %s\n\n---\n\n", time.Now().Format("2006-01-02 15:04:05"))

	exportedCount := 0
	for _, m := range msgs {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		content := strings.TrimSpace(m.Message)
		if content == "" {
			continue
		}
		if m.Role == "user" {
			md.WriteString("## User\n\n")
		} else {
			md.WriteString("## Assistant\n\n")
		}
		md.WriteString(content)
		md.WriteString("\n\n")
		exportedCount++
	}

	outPath := strings.TrimSpace(strings.Join(args, " "))
	if outPath == "" {
		name := "flintway-session.md"
		if sid != "" {
			name = fmt.Sprintf("flintway-session-%s.md", sid)
		}
		outPath = name
	}
	if !filepath.IsAbs(outPath) && b.ag != nil && b.ag.WorkDir != "" {
		outPath = filepath.Join(b.ag.WorkDir, outPath)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		fmt.Fprintf(b.out, "[export] 创建目录失败: %v\n", err)
		return
	}
	if err := os.WriteFile(outPath, []byte(md.String()), 0644); err != nil {
		fmt.Fprintf(b.out, "[export] 写入失败: %v\n", err)
		return
	}
	fmt.Fprintf(b.out, "[export] 已导出 %d 条对话到 %s\n", exportedCount, outPath)
}

func (b *Bridge) handleClear() {
	if b.Plain {
		fmt.Fprintln(b.out, "[clear] plain 模式下已忽略清屏。")
		return
	}
	fmt.Fprint(b.out, "\x1b[2J\x1b[H")
}
