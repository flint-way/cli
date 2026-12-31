package cli

import (
	"fmt"
	"strings"

	"github.com/flint-way/core/presenter"
)

// 本文件是终端薄渲染：全部纯函数，只读 presenter 投影
// （TurnView / PendingApproval / ErrorCard）拼文本，不持有
// 状态、不做状态机判断。plain 模式无 ANSI，格式与接入
// 投影前保持兼容；打断/错误等标记在 plain 下同样可见。

// queueLen 是终端展示的排队数：waiting + deferred（deferred
// 仍留在 core 队列里，与 core QueueLen 口径一致）。
func queueLen(view presenter.TurnView) int {
	n := 0
	for _, q := range view.Queue {
		if q.Status == presenter.QueuedWaiting || q.Status == presenter.QueuedDeferred {
			n++
		}
	}
	return n
}

func renderRunStateLine(view presenter.TurnView, plain bool) string {
	phase := string(view.Phase)
	if plain {
		return fmt.Sprintf("[run] phase=%s step=%d/%d queue=%d\n", phase, view.Step, view.MaxStep, queueLen(view))
	}
	return fmt.Sprintf("\x1b[36m[run]\x1b[0m phase=\x1b[33m%s\x1b[0m step=\x1b[33m%d/%d\x1b[0m queue=\x1b[33m%d\x1b[0m\n",
		phase, view.Step, view.MaxStep, queueLen(view))
}

func renderQueueLine(view presenter.TurnView, plain bool) string {
	if plain {
		return fmt.Sprintf("[queue] pending=%d\n", queueLen(view))
	}
	return fmt.Sprintf("\x1b[34m[queue]\x1b[0m pending=\x1b[33m%d\x1b[0m\n", queueLen(view))
}

// renderDeferredLine 渲染队列 deferred 出口：本轮结束仍有
// 未消费排队输入时出声，说明已保留待下一轮。
func renderDeferredLine(view presenter.TurnView, plain bool) string {
	deferred := view.DeferredQueue()
	if len(deferred) == 0 {
		return ""
	}
	reason := view.DeferredReason
	if reason == "" {
		reason = "completed"
	}
	line := fmt.Sprintf("[queue] 本轮结束，%d 条排队输入未消费（原因: %s），已保留待下一轮\n", len(deferred), reason)
	if plain {
		return line
	}
	return "\x1b[34m" + strings.TrimSuffix(line, "\n") + "\x1b[0m\n"
}

// renderPreemptLine 渲染主人打断态：即使半截回复被丢弃、
// 正文为空，也必须有 [已被打断] 标记，不出现无解释空气泡。
func renderPreemptLine(view presenter.TurnView, plain bool) string {
	p := view.Preempt
	if p == nil {
		return ""
	}
	next := ""
	consumed := make(map[string]bool, len(p.ConsumedIDs))
	for _, id := range p.ConsumedIDs {
		consumed[id] = true
	}
	for _, q := range view.Queue {
		if consumed[q.ID] && q.Mode == presenter.InputPreempt {
			next = q.Ref.DisplayPreview()
			break
		}
	}
	line := fmt.Sprintf("[preempt] step=%d cleared=%d next=%q [已被打断]", p.Step, p.ClearedQueueCount, next)
	if p.DiscardedPartial {
		line += " 半截回复已丢弃"
	}
	line += "\n"
	if plain {
		return line
	}
	return "\x1b[33m[preempt]\x1b[0m" + strings.TrimPrefix(line, "[preempt]")
}

// renderInterruptLine 渲染整轮中断标记。
func renderInterruptLine(view presenter.TurnView) string {
	reason := strings.TrimSpace(view.InterruptReason)
	if reason == "" || reason == "运行已中断" {
		return "\n[中断] 运行已停止。\n"
	}
	return fmt.Sprintf("\n[中断] 运行已停止。（%s）\n", reason)
}

// approvalPrompt 是审批渲染结果：正文 + 输入提示行。
type approvalPrompt struct {
	Body   string
	Prompt string
}

// renderApproval 渲染审批 Y/N：文案全部来自投影的
// PendingApproval（等级/可记住/队列位置）；fullText 是工具
// 参数或计划原文——投影里只有截断预览，审批决策必须看
// 全文，由调用方持有并传入。fastGrant 为真时提供 [f]
// 放行本会话全部非高危（cli 快速模式特有，投影外语义）。
func renderApproval(view presenter.TurnView, a presenter.PendingApproval, fullText string, fastGrant bool) approvalPrompt {
	pending := view.PendingApprovals()
	queueNote := ""
	if len(pending) > 1 {
		for i, item := range pending {
			if item.ID == a.ID && i > 0 {
				queueNote = fmt.Sprintf("（审批队列 %d/%d）", i+1, len(pending))
			}
		}
		if queueNote == "" {
			queueNote = fmt.Sprintf("（队列中还有 %d 个待审批）", len(pending)-1)
		}
	}

	if a.Kind == presenter.ApprovalPlan {
		return approvalPrompt{
			Body:   fmt.Sprintf("\n[规划审批]%s\n%s\n", queueNote, fullText),
			Prompt: "[y] 批准并执行 / [N] 拒绝（或直接输入修改意见）: ",
		}
	}

	var head, prompt string
	switch {
	case a.RiskTier == presenter.RiskL2Critical || !a.Rememberable:
		head = fmt.Sprintf("\n[L2 极高危·不可记住] %s (%s)%s\n参数: %s\n", a.ToolName, a.Summary, queueNote, fullText)
		prompt = "[y] 允许本次 / [N] 拒绝: "
	case fastGrant:
		head = fmt.Sprintf("\n[L1 风险审批·快速模式] %s (%s)%s\n参数: %s\n", a.ToolName, a.Summary, queueNote, fullText)
		prompt = "[y] 允许本次 / [f] 放行本会话全部非高危 / [a] 记住此类 / [N] 拒绝: "
	default:
		head = fmt.Sprintf("\n[L1 风险审批] %s (%s)%s\n参数: %s\n", a.ToolName, a.Summary, queueNote, fullText)
		prompt = "[y] 允许本次 / [a] 本会话记住此类操作 / [N] 拒绝: "
	}
	return approvalPrompt{Body: head, Prompt: prompt}
}

// renderStepsSummary 渲染步骤树摘要（/steps 用）：完成度
// 口径走 presenter StepProgress（skipped 不计入总数），
// 子步骤缩进，悬空父节点按根渲染。
func renderStepsSummary(view presenter.TurnView) string {
	if len(view.Steps) == 0 {
		return ""
	}
	done, total := view.StepProgress()
	var b strings.Builder
	fmt.Fprintf(&b, "[steps] %d/%d 已完成\n", done, total)
	seq := 0
	var walk func(nodes []presenter.StepNode, depth int)
	walk = func(nodes []presenter.StepNode, depth int) {
		for _, node := range nodes {
			seq++
			fmt.Fprintf(&b, "%s%d. [%s] %s\n", strings.Repeat("  ", depth), seq, node.Status, node.Title)
			walk(view.ChildSteps(node.ID), depth+1)
		}
	}
	walk(view.RootSteps(), 0)
	return b.String()
}

// renderStepsLine 渲染一轮结束时的步骤一行摘要；无步骤
// 时返回空串（不打扰普通对话与 plain 管道）。
func renderStepsLine(view presenter.TurnView) string {
	if len(view.Steps) == 0 {
		return ""
	}
	done, total := view.StepProgress()
	line := fmt.Sprintf("[steps] %d/%d 已完成", done, total)
	for _, s := range view.Steps {
		if s.Status == presenter.StepInProgress {
			line += " · 进行中: " + s.Title
			break
		}
	}
	failed := 0
	for _, s := range view.Steps {
		if s.Status == presenter.StepFailed {
			failed++
		}
	}
	if failed > 0 {
		line += fmt.Sprintf(" · %d 步失败", failed)
	}
	return line + "\n"
}

// renderErrorCard 渲染错误卡：人话标题 + 建议 + 原始错误
// （引用预览，终端无折叠控件时以缩进行呈现，不静默吞掉）。
func renderErrorCard(card presenter.ErrorCard, plain bool) string {
	title := card.Title
	if title == "" {
		title = "运行失败"
	}
	var b strings.Builder
	if plain {
		fmt.Fprintf(&b, "[error] %s\n", title)
	} else {
		fmt.Fprintf(&b, "\x1b[31m[error]\x1b[0m %s\n", title)
	}
	if card.Suggestion != "" {
		fmt.Fprintf(&b, "  %s\n", card.Suggestion)
	}
	if raw := card.DetailRef.DisplayPreview(); raw != "" && raw != title {
		fmt.Fprintf(&b, "  原始错误: %s\n", raw)
	}
	return b.String()
}
