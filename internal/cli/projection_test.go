package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/flint-way/core/agent"
	"github.com/flint-way/core/presenter"
)

func TestProjectionApprovalInteractive(t *testing.T) {
	ag := agent.NewAgent()
	ag.WorkDir = t.TempDir()
	_ = ag.SetPermissionMode(agent.PermissionAsk)

	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader("a\ny\n"), &out)
	b.Plain = true
	b.MountInteractiveHooks()
	ih := ag.GetInteractionHandler()

	ok, _ := ih.ConfirmTool(context.Background(), agent.ToolCall{
		ID:       "call-1",
		Function: agent.Function{Name: "write_file", Arguments: `{"path":"a.go"}`},
	})
	if !ok {
		t.Fatal("expected L1 always-allow approval")
	}
	ok, _ = ih.ConfirmTool(context.Background(), agent.ToolCall{
		ID:       "call-2",
		Function: agent.Function{Name: "delete_file", Arguments: `{"path":"a.go"}`},
	})
	if !ok {
		t.Fatal("expected L2 single approval")
	}

	got := out.String()
	for _, want := range []string{"[L1 风险审批]", "[a] 本会话记住此类操作", "[L2 极高危·不可记住]", "[y] 允许本次 / [N] 拒绝"} {
		if !strings.Contains(got, want) {
			t.Fatalf("approval output missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("plain approval output must not contain ANSI: %q", got)
	}

	view := b.TurnView()
	if len(view.Approvals) != 2 {
		t.Fatalf("expected 2 approvals in projection, got %+v", view.Approvals)
	}
	l1, l2 := view.Approvals[0], view.Approvals[1]
	if l1.Status != presenter.ApprovalApproved || !l1.Remembered || !l1.Rememberable {
		t.Fatalf("L1 should be approved+remembered, got %+v", l1)
	}
	if l2.Status != presenter.ApprovalApproved || l2.Remembered || l2.Rememberable {
		t.Fatalf("L2 must never be remembered, got %+v", l2)
	}
	if len(view.PendingApprovals()) != 0 {
		t.Fatalf("no approval should stay pending, got %+v", view.PendingApprovals())
	}
}

func TestProjectionApprovalNonInteractiveNoStdin(t *testing.T) {
	ag := agent.NewAgent()
	ag.WorkDir = t.TempDir()
	_ = ag.SetPermissionMode(agent.PermissionAsk)

	var out bytes.Buffer
	// stdin 已关闭（空 reader）：非交互绝不能阻塞等确认。
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.Plain = true
	b.NonInteractive = true
	b.MountInteractiveHooks()

	done := make(chan bool, 1)
	go func() {
		ok, _ := ag.GetInteractionHandler().ConfirmTool(context.Background(), agent.ToolCall{
			Function: agent.Function{Name: "delete_file", Arguments: `{"path":"a.go"}`},
		})
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("non-interactive must default-reject high risk")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("non-interactive approval blocked on stdin")
	}
	if strings.Contains(out.String(), "[L2") || strings.Contains(out.String(), "[y]") {
		t.Fatalf("non-interactive approval must not prompt, got %q", out.String())
	}
	view := b.TurnView()
	if len(view.Approvals) != 1 || view.Approvals[0].Status != presenter.ApprovalRejected {
		t.Fatalf("rejection should land in projection, got %+v", view.Approvals)
	}
}

func TestProjectionQueuePreemptDeferred(t *testing.T) {
	ag := agent.NewAgent()
	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.Plain = true

	// 入队经 core 产生端进投影，终端出队列行。
	ag.Enqueue(agent.EnqueueRequest{Message: "顺便看日志", Mode: agent.InputModeInject})
	ag.Enqueue(agent.EnqueueRequest{Message: "然后跑测试", Mode: agent.InputModeFollowUp})
	view := b.TurnView()
	if queueLen(view) != 2 {
		t.Fatalf("expected 2 queued in projection, got %+v", view.Queue)
	}
	if got := renderQueueLine(view, true); got != "[queue] pending=2\n" {
		t.Fatalf("unexpected queue line %q", got)
	}
	if !strings.Contains(out.String(), "[queue] pending=2") {
		t.Fatalf("queue line should be printed on enqueue, got %q", out.String())
	}

	// 主动清空：投影记 cleared，不误记消费。
	ag.ClearQueuedInputs()
	view = b.TurnView()
	for _, q := range view.Queue {
		if q.Status != presenter.QueuedCleared {
			t.Fatalf("cleared item mislabeled: %+v", q)
		}
	}

	// 打断态渲染：半截回复丢弃也必须有 [已被打断] 标记。
	preemptView := presenter.NewTurnView("s1", "turn-1")
	preemptView.Queue = []presenter.QueuedItem{{
		ID: "q-3", Mode: presenter.InputPreempt, Status: presenter.QueuedConsumed,
		ConsumedHow: presenter.ConsumedPreempted,
		Ref:         presenter.Ref{Kind: presenter.RefMessage, ID: "q-3:message", Preview: "停，先修这个"},
	}}
	preemptView.Preempt = &presenter.PreemptState{
		Step: 3, ConsumedIDs: []string{"q-3"}, DiscardedPartial: true, ClearedQueueCount: 1,
	}
	line := renderPreemptLine(preemptView, true)
	for _, want := range []string{"[preempt] step=3", "[已被打断]", "半截回复已丢弃", "停，先修这个"} {
		if !strings.Contains(line, want) {
			t.Fatalf("preempt line missing %q in %q", want, line)
		}
	}
	if strings.Contains(line, "\x1b[") {
		t.Fatalf("plain preempt line must not contain ANSI: %q", line)
	}
	// 同一打断态重复更新只出声一次。
	if d := b.proj.observe(preemptView); !d.preempt {
		t.Fatal("first preempt observation should print")
	}
	if d := b.proj.observe(preemptView); d.preempt {
		t.Fatal("duplicate preempt observation must not reprint")
	}

	// deferred 出口出声且保留待下一轮。
	deferredView := presenter.NewTurnView("s1", "turn-2")
	deferredView.DeferredReason = "interrupted"
	deferredView.Queue = []presenter.QueuedItem{{
		ID: "q-2", Mode: presenter.InputFollowUp, Status: presenter.QueuedDeferred,
	}}
	if got := renderDeferredLine(deferredView, true); !strings.Contains(got, "1 条排队输入未消费") || !strings.Contains(got, "已保留待下一轮") {
		t.Fatalf("unexpected deferred line %q", got)
	}
}

func TestProjectionStepsSummary(t *testing.T) {
	view := stepsFallbackView([]agent.TaskStep{
		{Title: "调研", Status: "done"},
		{Title: "实现", Status: "in_progress"},
		{Title: "验证", Status: "pending"},
		{Title: "旧方案", Status: "skipped"},
	})
	summary := renderStepsSummary(view)
	for _, want := range []string{"[steps] 1/3 已完成", "1. [done] 调研", "2. [in_progress] 实现"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("steps summary missing %q in %q", want, summary)
		}
	}
	if got := renderStepsLine(view); got != "[steps] 1/3 已完成 · 进行中: 实现\n" {
		t.Fatalf("unexpected steps line %q", got)
	}
	if got := renderStepsLine(presenter.NewTurnView("", "")); got != "" {
		t.Fatalf("empty steps must render nothing, got %q", got)
	}
}

func TestProjectionErrorCard(t *testing.T) {
	card := errorCardFor(&agent.ModelError{
		Category:   agent.ModelErrRateLimit,
		StatusCode: 429,
		Message:    "模型服务限流",
		Detail:     "HTTP 429: rate_limit_error",
		Retryable:  true,
	})
	if card.Category != presenter.ErrCatRateLimit || !card.Retryable {
		t.Fatalf("unexpected error card %+v", card)
	}
	got := renderErrorCard(card, true)
	for _, want := range []string{"[error] 模型服务限流", "额度不足或触发限流", "原始错误: HTTP 429"} {
		if !strings.Contains(got, want) {
			t.Fatalf("error card missing %q in %q", want, got)
		}
	}
	if got := errorCardFor(errors.New("boom")); got.Category != presenter.ErrCatInternal {
		t.Fatalf("plain error should map to internal card, got %+v", got)
	}
}

func TestSendMessageStepsLineFromProjection(t *testing.T) {
	var ag *agent.Agent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模拟模型在轮内 update_steps：步骤经产生端进投影。
		_, _ = ag.Presenter().Apply(presenter.Event{
			Kind: presenter.EventStepsSnapshot,
			StepNodes: []presenter.StepNode{
				{Title: "调研", Status: presenter.StepDone},
				{Title: "实现", Status: presenter.StepDone},
			},
		})
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"好\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	ag = agent.NewAgent()
	ag.BaseUrl, ag.ApiKey, ag.Model = srv.URL, "sk-test", "test-model"
	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.Plain = true
	b.NonInteractive = true
	if err := b.SendMessage(context.Background(), "hi"); err != nil {
		t.Fatalf("SendMessage failed: %v", err)
	}
	if !strings.Contains(out.String(), "[steps] 2/2 已完成") {
		t.Fatalf("expected steps summary line in plain output, got %q", out.String())
	}
	if view := b.TurnView(); !view.Finished() || view.Outcome != presenter.OutcomeCompleted {
		t.Fatalf("turn should finish completed in projection, got %+v", view.Outcome)
	}
}
