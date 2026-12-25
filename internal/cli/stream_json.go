package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/flint-way/core/agent"
)

// StreamJSONEvent 是 -stream-json 模式下每行输出到 stdout 的 NDJSON 事件封包。
type StreamJSONEvent struct {
	Type      string `json:"type"` // start | reasoning | delta | tool_start | tool_end | subagent | done | error
	Timestamp string `json:"ts"`
	Content   string `json:"content,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Detail    string `json:"detail,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Model     string `json:"model,omitempty"`
	Duration  int64  `json:"duration_ms,omitempty"`
	Error     string `json:"error,omitempty"`
}

// SendMessageStreamJSON 执行单次指令并以 NDJSON 格式实时输出事件流。
func (b *Bridge) SendMessageStreamJSON(ctx context.Context, text string) error {
	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, b.turnTimeout())
	defer cancel()

	text = b.prepareMessageWithAtFiles(text)

	var emitMu sync.Mutex
	enc := json.NewEncoder(b.out)
	emit := func(ev StreamJSONEvent) {
		if ev.Timestamp == "" {
			ev.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
		}
		emitMu.Lock()
		_ = enc.Encode(ev)
		emitMu.Unlock()
	}

	unsub := b.ag.Subscribe(func(ev agent.Event) {
		switch ev.Type {
		case agent.EventReasoning:
			if t, ok := ev.Data.(string); ok && t != "" {
				emit(StreamJSONEvent{Type: "reasoning", Content: t})
			}
		case agent.EventTool:
			if d, ok := ev.Data.(agent.ToolEventData); ok {
				evType := "tool_start"
				if d.Phase != "start" {
					evType = "tool_end"
				}
				emit(StreamJSONEvent{
					Type:   evType,
					Tool:   d.Call.Function.Name,
					Detail: d.Detail,
				})
			}
		case agent.EventSubAgent:
			if d, ok := ev.Data.(map[string]interface{}); ok {
				phase, _ := d["phase"].(string)
				role, _ := d["role"].(string)
				wt, _ := d["worktree"].(string)
				emit(StreamJSONEvent{
					Type:   "subagent",
					Detail: fmt.Sprintf("phase=%s role=%s worktree=%s", phase, role, wt),
				})
			}
		}
	})
	defer unsub()

	emit(StreamJSONEvent{
		Type:      "start",
		SessionID: b.ag.CurrentSessionID(),
		Model:     b.ag.Model,
	})

	b.mu.Lock()
	atts := b.pendingAttachments
	b.pendingAttachments = nil
	b.mu.Unlock()

	gotChunk := false
	reply, err := b.ag.RunStreamWithAttachments(runCtx, text, atts, func(chunk string) {
		if chunk == "" {
			return
		}
		gotChunk = true
		emit(StreamJSONEvent{Type: "delta", Content: chunk})
	})
	if err != nil {
		emit(StreamJSONEvent{
			Type:      "error",
			SessionID: b.ag.CurrentSessionID(),
			Model:     b.ag.Model,
			Duration:  time.Since(start).Milliseconds(),
			Error:     err.Error(),
		})
		return err
	}
	if !gotChunk && reply != "" {
		emit(StreamJSONEvent{Type: "delta", Content: reply})
	}
	emit(StreamJSONEvent{
		Type:      "done",
		SessionID: b.ag.CurrentSessionID(),
		Model:     b.ag.Model,
		Duration:  time.Since(start).Milliseconds(),
	})
	return nil
}
