package cli

import (
	"github.com/flint-way/core/agent"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (b *Bridge) printStatus() {
	st := b.ag.GetRunStatus()
	fmt.Fprintf(b.out, "运行态：phase=%s step=%d/%d queue=%d\n", st.Phase, st.Step, st.MaxStep, st.QueueLen)
	if st.LastInterruptReason != "" {
		fmt.Fprintf(b.out, "  最后中断原因：%s\n", st.LastInterruptReason)
	}
	fmt.Fprintf(b.out, "权限模式：%s (runMode=%s)\n", b.ag.GetPermissionMode(), b.ag.GetRunMode())
	fmt.Fprintf(b.out, "主人模式：%v\n", st.MasterMode)
	fmt.Fprintf(b.out, "白名单工具：%v\n", b.ag.GetSessionAllowed())
	fmt.Fprintf(b.out, "工作区：%s\n", b.ag.WorkDir)
	fmt.Fprintf(b.out, "会话：%s\n", b.ag.CurrentSessionID())
}

// handleSession 处理会话管理命令（直连 Core 会话 API）。

func (b *Bridge) handleConfig(args []string) {
	if len(args) == 0 {
		fmt.Fprintf(b.out, "权限模式：%s\n", b.ag.GetPermissionMode())
		fmt.Fprintf(b.out, "最大步数：%d\n", b.ag.MaxStep)
		fmt.Fprintf(b.out, "最大运行时长：%v\n", b.ag.MaxRunDuration)
		fmt.Fprintf(b.out, "Token 预算：%d\n", b.ag.TokenBudget)
		return
	}
	switch args[0] {
	case "get":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/config get <key>")
			return
		}
		switch args[1] {
		case "permission":
			fmt.Fprintln(b.out, b.ag.GetPermissionMode())
		case "max_step":
			fmt.Fprintln(b.out, b.ag.MaxStep)
		case "max_run_duration":
			fmt.Fprintln(b.out, b.ag.MaxRunDuration)
		case "token_budget":
			fmt.Fprintln(b.out, b.ag.TokenBudget)
		default:
			fmt.Fprintf(b.out, "未知配置项: %s\n", args[1])
		}
	case "set":
		if len(args) < 3 {
			fmt.Fprintln(b.out, "用法：/config set <key> <value>")
			return
		}
		switch args[1] {
		case "permission":
			if err := b.ag.SetPermissionMode(args[2]); err != nil {
				fmt.Fprintf(b.out, "设置权限模式失败: %v\n", err)
			} else {
				fmt.Fprintf(b.out, "权限模式已设为：%s\n", args[2])
			}
		case "max_step":
			v, err := strconv.ParseInt(args[2], 10, 64)
			if err != nil {
				fmt.Fprintf(b.out, "解析 max_step 失败: %v\n", err)
				return
			}
			b.ag.MaxStep = v
			fmt.Fprintf(b.out, "max_step 已设为：%d\n", v)
		case "max_run_duration":
			d, err := time.ParseDuration(args[2])
			if err != nil {
				fmt.Fprintf(b.out, "解析 max_run_duration 失败: %v\n", err)
				return
			}
			b.ag.MaxRunDuration = d
			fmt.Fprintf(b.out, "max_run_duration 已设为：%v\n", d)
		case "token_budget":
			v, err := strconv.ParseInt(args[2], 10, 64)
			if err != nil {
				fmt.Fprintf(b.out, "解析 token_budget 失败: %v\n", err)
				return
			}
			b.ag.TokenBudget = v
			fmt.Fprintf(b.out, "token_budget 已设为：%d\n", v)
		default:
			fmt.Fprintf(b.out, "未知配置项: %s\n", args[1])
		}
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// printMonitor 打印指标与模型健康。
func (b *Bridge) printMonitor() {
	m := b.ag.GetMetrics()
	fmt.Fprintf(b.out, "指标：总请求=%d 失败=%d 提示词=%d 完成=%d 总计=%d 缓存命中率=%.2f%% 最后延迟=%dms 平均延迟=%.1fms\n",
		m.TotalRequests, m.FailedRequests, m.PromptTokens, m.CompletionTokens, m.TotalTokens,
		m.CacheHitRate*100, m.LastLatencyMs, m.AvgLatencyMs)
	if len(m.Tools) > 0 {
		fmt.Fprintln(b.out, "工具统计：")
		for name, st := range m.Tools {
			fmt.Fprintf(b.out, "  %-20s 调用=%d 成功=%d 失败=%d 平均耗时=%.1fms\n", name, st.Calls, st.Success, st.Failures, st.AvgDurationMs)
		}
	}
	health := b.ag.GetModelHealth()
	if len(health) > 0 {
		fmt.Fprintln(b.out, "模型健康：")
		for _, h := range health {
			fmt.Fprintf(b.out, "  %-20s 健康=%v 熔断=%v\n", h.Model, !h.CircuitOpen, h.CircuitOpen)
		}
	}
}

// handleTrace 处理运行轨迹命令。
func (b *Bridge) handleTrace(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/trace <list|read|clear> [参数...]")
		return
	}
	switch args[0] {
	case "list":
		limit := 20
		if len(args) > 1 {
			if v, err := strconv.Atoi(args[1]); err == nil {
				limit = v
			}
		}
		traces, err := b.ag.ListRecentTraces(limit)
		if err != nil {
			fmt.Fprintf(b.out, "列出轨迹失败: %v\n", err)
			return
		}
		for _, t := range traces {
			fmt.Fprintln(b.out, t)
		}
	case "read":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/trace read <runID>")
			return
		}
		events, err := b.ag.ReadTrace(args[1])
		if err != nil {
			fmt.Fprintf(b.out, "读取轨迹失败: %v\n", err)
			return
		}
		for _, e := range events {
			fmt.Fprintf(b.out, "%s [%s] %s\n", e.Timestamp.Format("15:04:05"), e.Type, e.Detail)
		}
	case "clear":
		fmt.Fprintln(b.out, "[trace] 清空轨迹：由 Core 内部管理，CLI 当前不暴露清空接口。")
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handlePipeline 运行 DAG 质检流水线。

func (b *Bridge) handleWhitelist(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/whitelist <add|list|clear> [scope]")
		return
	}
	switch args[0] {
	case "add":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/whitelist add <scope>")
			return
		}
		b.ag.AllowScopeForSession(args[1])
		fmt.Fprintf(b.out, "白名单已加入：%s\n", args[1])
	case "list":
		fmt.Fprintf(b.out, "白名单：%v\n", b.ag.GetSessionAllowed())
	case "clear":
		b.ag.ClearSessionAllowed()
		fmt.Fprintln(b.out, "白名单已清空。")
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleMCP 处理 MCP 接入管理命令。

func (b *Bridge) handleTool(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/tool list")
		return
	}
	switch args[0] {
	case "list":
		defs := b.ag.GetAllToolDefinitions()
		for _, d := range defs {
			fmt.Fprintf(b.out, "  %-30s %s\n", d.Function.Name, d.Function.Description)
		}
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// printEvents 打印最近事件订阅状态。
func (b *Bridge) printEvents() {
	fmt.Fprintln(b.out, "事件订阅：已订阅 Core 事件总线（run_state / queue / tool / reasoning / failover）")
}

// handleModel 处理模型管理与故障转移命令。
func (b *Bridge) handleModel(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/model <list|use|add|remove|sync|health> [参数...]")
		return
	}
	switch args[0] {
	case "list":
		for _, m := range b.ag.GetModels() {
			mark := " "
			if m == b.ag.Model {
				mark = "*"
			}
			fmt.Fprintf(b.out, "%s %s\n", mark, m)
		}
	case "use":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/model use <name>")
			return
		}
		if err := b.ag.SetModel(args[1]); err != nil {
			fmt.Fprintf(b.out, "切换模型失败: %v\n", err)
		} else {
			fmt.Fprintf(b.out, "当前模型已切换为：%s\n", b.ag.Model)
		}
	case "add":
		if len(args) < 3 {
			fmt.Fprintln(b.out, "用法：/model add <name> <base_url> [api_key]")
			return
		}
		ep := agent.ModelEndpoint{Model: args[1], BaseURL: args[2]}
		if len(args) > 3 {
			ep.APIKey = args[3]
		}
		if err := b.ag.AddModel(ep); err != nil {
			fmt.Fprintf(b.out, "添加模型失败: %v\n", err)
		} else {
			fmt.Fprintf(b.out, "模型已添加：%s -> %s\n", args[1], args[2])
		}
	case "remove":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/model remove <name>")
			return
		}
		if b.ag.RemoveModel(args[1]) {
			fmt.Fprintf(b.out, "模型已移除：%s\n", args[1])
		} else {
			fmt.Fprintf(b.out, "模型不存在或为当前使用模型：%s\n", args[1])
		}
	case "remote":
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := b.ag.FetchRemoteModels(ctx)
		if err != nil {
			fmt.Fprintf(b.out, "拉取远端模型失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "远端可用模型 (%d):\n", len(models))
		for _, m := range models {
			fmt.Fprintf(b.out, "  %s\n", m)
		}
	case "fetch":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/model fetch <base_url> [api_key]")
			return
		}
		apiKey := ""
		if len(args) > 2 {
			apiKey = args[2]
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := b.ag.FetchRemoteModelsFrom(ctx, args[1], apiKey)
		if err != nil {
			fmt.Fprintf(b.out, "拉取指定端点模型失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "端点 %s 可用模型 (%d):\n", args[1], len(models))
		for _, m := range models {
			fmt.Fprintf(b.out, "  %s\n", m)
		}
	case "store":
		if err := b.ag.EnableModelStore(""); err != nil {
			fmt.Fprintf(b.out, "启用模型持久化失败: %v\n", err)
			return
		}
		fmt.Fprintln(b.out, "模型持久化已启用（~/.flintway/models.json）。")
	case "sync":
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := b.ag.SyncRemoteModels(ctx)
		if err != nil {
			fmt.Fprintf(b.out, "同步远端模型失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "远端模型已同步，共 %d 个可用模型。\n", len(models))
	case "health":
		for _, h := range b.ag.GetModelHealth() {
			fmt.Fprintf(b.out, "  %-20s 健康=%v 熔断=%v\n", h.Model, !h.CircuitOpen, h.CircuitOpen)
		}
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleCD 处理工作区切换命令。

func (b *Bridge) handleMode(args []string) {
	if len(args) == 0 {
		fmt.Fprintf(b.out, "当前权限模式：%s (runMode=%s)\n", b.ag.GetPermissionMode(), b.ag.GetRunMode())
		return
	}
	if err := b.ag.SetPermissionMode(args[0]); err != nil {
		fmt.Fprintf(b.out, "[mode] 切换失败: %v\n", err)
		return
	}
	fmt.Fprintf(b.out, "[mode] 权限模式已切换为：%s\n", b.ag.GetPermissionMode())
}

func (b *Bridge) handleAudit(args []string) {
	// /audit replay：把历史审计重过一遍当前策略（策略回归）
	if len(args) > 0 && strings.EqualFold(args[0], "replay") {
		rep, err := b.ag.ReplayPolicyHistory()
		if err != nil {
			fmt.Fprintf(b.out, "[audit] 策略回放失败: %v\n", err)
			return
		}
		fmt.Fprint(b.out, agent.FormatPolicyReplayReport(rep))
		return
	}
	limit := 10
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
			limit = n
		}
	}
	entries, err := b.ag.ReadRecentAudits(limit)
	if err != nil {
		fmt.Fprintf(b.out, "[audit] 读取失败: %v\n", err)
		return
	}
	if len(entries) == 0 {
		fmt.Fprintln(b.out, "[audit] 暂无安全审计记录。")
		return
	}
	fmt.Fprintf(b.out, "=== 最近 %d 条安全审计 ===\n", len(entries))
	for _, e := range entries {
		fmt.Fprintf(b.out, "[%s] %-11s %-10s %-14s %s\n",
			e.Timestamp.Format("15:04:05"), e.Tier, e.Decision, e.Tool, e.Reason)
	}
}

func (b *Bridge) handlePrompt(args []string) {
	if len(args) == 0 || args[0] == "get" {
		fmt.Fprintln(b.out, b.ag.SystemPrompt)
		return
	}
	if args[0] == "set" {
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/prompt set <系统提示词>")
			return
		}
		if err := b.ag.SetSystemPrompt(strings.Join(args[1:], " ")); err != nil {
			fmt.Fprintf(b.out, "[prompt] 设置失败: %v\n", err)
			return
		}
		fmt.Fprintln(b.out, "[prompt] System Prompt 已更新。")
		return
	}
	fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
}
