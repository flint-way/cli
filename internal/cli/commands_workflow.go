package cli

import (
	"github.com/flint-way/core/agent"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (b *Bridge) printHelp() {
	fmt.Fprintln(b.out, "flintway 命令列表：")
	fmt.Fprintln(b.out, "  /help                显示此帮助")
	fmt.Fprintln(b.out, "  /exit                退出 CLI")
	fmt.Fprintln(b.out, "  /status              查看当前运行态与权限模式")
	fmt.Fprintln(b.out, "  /mode [readonly|ask|fast|auto]  查看或切换权限模式")
	fmt.Fprintln(b.out, "  /session <list|new|switch|rename|delete|id>  会话管理")
	fmt.Fprintln(b.out, "  /config <get|set> [k v]  查看/设置运行配置")
	fmt.Fprintln(b.out, "  /prompt [get|set <内容>] 查看/设置 System Prompt")
	fmt.Fprintln(b.out, "  /monitor             查看指标与模型健康")
	fmt.Fprintln(b.out, "  /trace <list|read>   运行轨迹管理")
	fmt.Fprintln(b.out, "  /audit [n|replay]   查看安全审计日志；replay 用当前策略重放历史判定（策略回归）")
	fmt.Fprintln(b.out, "  /steps               查看当前任务步骤清单")
	fmt.Fprintln(b.out, "  /tasks [list|status <id>|kill <id>]  后台任务管理")
	fmt.Fprintln(b.out, "  /lessons [add|del|关键词]  跨会话经验记忆管理")
	fmt.Fprintln(b.out, "  /rag [dir]           查看或重载本地知识库")
	fmt.Fprintln(b.out, "  /cache [clear]       查看或清空只读工具缓存")
	fmt.Fprintln(b.out, "  /summarize           上下文压缩（软着陆总结）")
	fmt.Fprintln(b.out, "  /rewind [n]          回退对话到第 n 轮之前")
	fmt.Fprintln(b.out, "  /undo                撤销最近一次磁盘文件改动")
	fmt.Fprintln(b.out, "  /interrupt           中断当前运行")
	fmt.Fprintln(b.out, "  /master [on|off]     查看或切换主人模式（立即抢占打断）")
	fmt.Fprintln(b.out, "  /preempt <msg>       立即抢占打断当前回答并转向新指令")
	fmt.Fprintln(b.out, "  /queue [list|add <msg>|clear]  插队队列管理")
	fmt.Fprintln(b.out, "  /attach [<path>|list|clear]    附加图片/文件附件")
	fmt.Fprintln(b.out, "  /pipeline <json>     运行 DAG 质检流水线")
	fmt.Fprintln(b.out, "  /whitelist <add|list|clear> <scope>  会话白名单管理")
	fmt.Fprintln(b.out, "  /mcp <enable|close>  MCP 接入管理")
	fmt.Fprintln(b.out, "  /multiagent <enable> 多智能体开关")
	fmt.Fprintln(b.out, "  /tool list           工具列表")
	fmt.Fprintln(b.out, "  /events              查看最近事件订阅状态")
	fmt.Fprintln(b.out, "  /model <list|use|add|remove|remote|fetch|sync|store|health>  模型管理与持久化")
	fmt.Fprintln(b.out, "  /cd <path>           切换工作区")
	fmt.Fprintln(b.out, "  /diff [path]         查看工作区 Git 差异")
	fmt.Fprintln(b.out, "  /ckpt <save|restore|list|fork>  检查点时间旅行")
	fmt.Fprintln(b.out, "  /dryrun <get|set|list|commit|discard|verify>  预演模式（commit 自动验证并回滚）")
	fmt.Fprintln(b.out, "  /replay <list|run|diff> [run_id] [--model m] [--prompt p] [--tools a,b] [--max n] [--worktree] [--keep]  轨迹回放与对比")
	fmt.Fprintln(b.out, "  /plan <on|off|status|submit> [计划]  规划模式管理")
	fmt.Fprintln(b.out, "  /ask submit <问题>   结构化提问测试")
	fmt.Fprintln(b.out, "  /skills              技能注册表状态")
	fmt.Fprintln(b.out, "  /version             版本信息")
	fmt.Fprintln(b.out, "其余输入作为普通消息转发给 Core 流式聊天。")
}

// printStatus 打印当前运行态与权限模式。

func (b *Bridge) handlePipeline(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/pipeline <json> —— JSON 为 PipelineNode 数组")
		return
	}
	var nodes []agent.PipelineNode
	if err := json.Unmarshal([]byte(strings.Join(args, " ")), &nodes); err != nil {
		fmt.Fprintf(b.out, "解析 pipeline JSON 失败: %v\n", err)
		return
	}
	result, err := b.ag.RunPipeline(ctx, nodes)
	if err != nil {
		fmt.Fprintf(b.out, "流水线执行失败: %v\n", err)
		return
	}
	data, _ := json.MarshalIndent(result, "", "  ")
	fmt.Fprintln(b.out, string(data))
}

// handleWhitelist 处理会话白名单命令。

func (b *Bridge) handleMCP(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/mcp <enable|close> [command] [args...]")
		return
	}
	switch args[0] {
	case "enable":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/mcp enable <command> [args...]")
			return
		}
		if err := b.ag.EnableMCP(args[1], args[2:]...); err != nil {
			fmt.Fprintf(b.out, "启用 MCP 失败: %v\n", err)
		} else {
			fmt.Fprintf(b.out, "MCP 已接入：%s\n", args[1])
		}
	case "close":
		if err := b.ag.Close(); err != nil {
			fmt.Fprintf(b.out, "关闭 Agent 失败: %v\n", err)
		} else {
			fmt.Fprintln(b.out, "[mcp] Agent 已关闭，MCP 连接已断开。")
		}
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleMultiAgent 处理多智能体开关命令。
func (b *Bridge) handleMultiAgent(args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/multiagent <enable|disable>")
		return
	}
	switch args[0] {
	case "enable":
		if err := b.ag.EnableMultiAgent(); err != nil {
			fmt.Fprintf(b.out, "启用多智能体失败: %v\n", err)
		} else {
			fmt.Fprintln(b.out, "[multiagent] 已启用。")
		}
	case "disable":
		fmt.Fprintln(b.out, "[multiagent] 禁用：Core 当前不暴露禁用接口，重启生效。")
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleTool 处理工具列表命令。

func (b *Bridge) handleDryRun(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/dryrun <get|set|list|commit|discard|verify> [参数...]")
		return
	}
	switch args[0] {
	case "get":
		fmt.Fprintf(b.out, "预演模式：%v\n", b.ag.IsDryRun())
	case "set":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/dryrun set <on|off>")
			return
		}
		on := args[1] == "on"
		b.ag.SetDryRun(on)
		fmt.Fprintf(b.out, "预演模式已设为：%v\n", on)
	case "list":
		staged := b.ag.ListStaged()
		if len(staged) == 0 {
			fmt.Fprintln(b.out, "[dryrun] 暂存队列为空。")
			return
		}
		for _, a := range staged {
			fmt.Fprintf(b.out, "  %s %-30s %s\n", a.ID, a.Tool, a.Summary)
		}
	case "commit":
		outcome, err := b.ag.CommitStagedVerified(ctx)
		if err != nil {
			fmt.Fprintf(b.out, "[dryrun] 提交失败: %v\n", err)
			return
		}
		if outcome == nil || len(outcome.Results) == 0 {
			fmt.Fprintln(b.out, "[dryrun] 暂存队列为空，无可提交。")
			return
		}
		fmt.Fprintf(b.out, "[dryrun] 已执行 %d 个暂存操作。\n", len(outcome.Results))
		for _, r := range outcome.Results {
			switch {
			case r.Error != "":
				fmt.Fprintf(b.out, "  %s %s err=%s\n", r.ID, r.Tool, r.Error)
			case r.RolledBack:
				fmt.Fprintf(b.out, "  %s %s rolled-back\n", r.ID, r.Tool)
			default:
				fmt.Fprintf(b.out, "  %s %s ok\n", r.ID, r.Tool)
			}
		}
		if v := outcome.Verify; v != nil {
			status := "通过"
			if !v.OK {
				status = "失败"
				if v.TimedOut {
					status = "超时"
				}
			}
			fmt.Fprintf(b.out, "[verify] %s → %s (%dms)%s\n", v.Command, status, v.DurationMs, ternaryCLI(v.Err != "", " "+v.Err, ""))
			if outcome.RolledBack {
				fmt.Fprintf(b.out, "[verify] 验证失败已回滚 %d 个文件，工作区恢复到提交前。\n", len(outcome.RollbackDetails))
				for _, d := range outcome.RollbackDetails {
					fmt.Fprintf(b.out, "  %s\n", d)
				}
			} else if !v.OK && len(outcome.RollbackErrors) == 0 {
				fmt.Fprintln(b.out, "[verify] 验证失败（on_fail=keep，未回滚）。")
			}
			for _, e := range outcome.RollbackErrors {
				fmt.Fprintf(b.out, "  [rollback-error] %s\n", e)
			}
			if v.Output != "" && !v.OK {
				fmt.Fprintf(b.out, "[verify] 输出尾部:\n%s\n", tailLinesCLI(v.Output, 30))
			}
		} else {
			fmt.Fprintln(b.out, "[verify] 未配置 .flintway/verify.json，跳过验证。")
		}
	case "verify":
		if len(args) >= 2 && args[1] == "reload" && b.ag.ReloadVerifier != nil {
			ok := b.ag.ReloadVerifier()
			if ok {
				fmt.Fprintf(b.out, "[verify] 已重新加载: %s\n", b.ag.DescribeVerifier())
			} else {
				fmt.Fprintln(b.out, "[verify] 未找到 .flintway/verify.json，验证已关闭。")
			}
			return
		}
		if b.ag.VerifierConfig() == nil {
			fmt.Fprintln(b.out, "[verify] 未配置。在工作区创建 .flintway/verify.json，例如：")
			fmt.Fprintln(b.out, `  {"command":"go","args":"test ./... -count=1","timeout":"120s"}`)
			return
		}
		fmt.Fprintf(b.out, "[verify] %s\n", b.ag.DescribeVerifier())
	case "discard":
		n := b.ag.DiscardStaged()
		fmt.Fprintf(b.out, "[dryrun] 丢弃 %d 个暂存操作。\n", n)
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleReplay 处理 /replay：轨迹回放与对比。
//
//	/replay list                         列出最近轨迹与已存回放
//	/replay run <run_id> [flags]         回放一条轨迹（真跑），落盘并打印指标
//	/replay show <replay_id>             查看已存回放详情
//	/replay diff <replay_id> [replay_b]  对比回放 vs 原始 run，或回放 vs 回放
//	/replay compare <run_id> [flags]     原样回放 + 变体回放，直接给 diff
//
// flags：--model m  --prompt "..."  --tools a,b,c  --max n  --worktree  --keep
func (b *Bridge) handleReplay(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/replay <list|run|show|diff|compare> [run_id] [--model m] [--prompt p] [--tools a,b] [--max n] [--worktree] [--keep]")
		return
	}
	switch args[0] {
	case "list":
		runs, err := b.ag.ListRecentTraces(10)
		if err != nil {
			fmt.Fprintf(b.out, "[replay] 读取轨迹失败: %v\n", err)
			return
		}
		fmt.Fprintln(b.out, "[replay] 最近轨迹：")
		if len(runs) == 0 {
			fmt.Fprintln(b.out, "  （无）")
		}
		for _, r := range runs {
			fmt.Fprintf(b.out, "  %s\n", r)
		}
		ids := b.ag.ListReplays(10)
		fmt.Fprintln(b.out, "[replay] 已存回放：")
		if len(ids) == 0 {
			fmt.Fprintln(b.out, "  （无）")
		}
		for _, id := range ids {
			res, ok := b.ag.GetReplay(id)
			if !ok {
				continue
			}
			fmt.Fprintf(b.out, "  %s  origin=%s  model=%s  steps=%d  tokens=%d  cost=%.6f  %s\n",
				res.ReplayID, res.OriginRun, res.Model, res.Steps, res.Tokens, res.CostUSD, res.StopReason)
		}
	case "run":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/replay run <run_id> [--model m] [--prompt p] [--tools a,b] [--max n] [--worktree] [--keep]")
			return
		}
		opt := parseReplayFlags(args[2:])
		res, err := b.ag.ReplayTrace(ctx, args[1], opt)
		if err != nil {
			fmt.Fprintf(b.out, "[replay] 失败: %v\n", err)
			return
		}
		b.printReplay(res)
	case "compare":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/replay compare <run_id> [--model m] [--prompt p] [--tools a,b] [--max n] [--worktree] [--keep]")
			return
		}
		opt := parseReplayFlags(args[2:])
		base, variant, diff, err := b.ag.ReplayAndCompare(ctx, args[1], opt)
		if err != nil {
			fmt.Fprintf(b.out, "[replay] 对比失败: %v\n", err)
			if base != nil {
				b.printReplay(base)
			}
			return
		}
		fmt.Fprintln(b.out, "[replay] ===== 基线（原参数）=====")
		b.printReplay(base)
		fmt.Fprintln(b.out, "[replay] ===== 变体 =====")
		b.printReplay(variant)
		b.printReplayDiff(*diff)
		b.printReplayCompareTable(base, variant, *diff)
	case "show":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/replay show <replay_id>")
			return
		}
		res, ok := b.ag.GetReplay(args[1])
		if !ok {
			fmt.Fprintf(b.out, "[replay] 未找到回放 %s\n", args[1])
			return
		}
		b.printReplay(&res)
		if res.WorktreeDiff != "" {
			fmt.Fprintf(b.out, "[replay] worktree diff:\n%s\n", tailLinesCLI(res.WorktreeDiff, 60))
		}
	case "diff":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/replay diff <replay_id> [replay_id_b]")
			return
		}
		x, ok := b.ag.GetReplay(args[1])
		if !ok {
			fmt.Fprintf(b.out, "[replay] 未找到回放 %s\n", args[1])
			return
		}
		if len(args) >= 3 {
			y, ok := b.ag.GetReplay(args[2])
			if !ok {
				fmt.Fprintf(b.out, "[replay] 未找到回放 %s\n", args[2])
				return
			}
			b.printReplayDiff(agent.DiffReplays(x, y))
			return
		}
		diff, err := b.ag.ReplayDiffOrigin(x)
		if err != nil {
			fmt.Fprintf(b.out, "[replay] 读取原始轨迹失败: %v\n", err)
			return
		}
		b.printReplayDiff(diff)
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// parseReplayFlags 解析 /replay 的 --flag 参数。
func parseReplayFlags(args []string) agent.ReplayOptions {
	var opt agent.ReplayOptions
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--model":
			if i+1 < len(args) {
				i++
				opt.Model = args[i]
			}
		case "--prompt":
			if i+1 < len(args) {
				i++
				opt.SystemPrompt = args[i]
			}
		case "--tools":
			if i+1 < len(args) {
				i++
				for _, t := range strings.Split(args[i], ",") {
					if t = strings.TrimSpace(t); t != "" {
						opt.ToolSet = append(opt.ToolSet, t)
					}
				}
			}
		case "--max":
			if i+1 < len(args) {
				i++
				if n, err := strconv.Atoi(args[i]); err == nil {
					opt.MaxSteps = n
				}
			}
		case "--worktree":
			opt.Worktree = true
		case "--keep":
			opt.KeepWorktree = true
		}
	}
	return opt
}

func (b *Bridge) printReplay(r *agent.ReplayResult) {
	fmt.Fprintf(b.out, "[replay] %s  origin=%s\n", r.ReplayID, r.OriginRun)
	fmt.Fprintf(b.out, "  model=%s  steps=%d  tokens=%d  cost=%.6f  %s  %dms\n",
		r.Model, r.Steps, r.Tokens, r.CostUSD, r.StopReason, r.DurationMs)
	if len(r.ToolSet) > 0 {
		fmt.Fprintf(b.out, "  tools=%s\n", strings.Join(r.ToolSet, ","))
	}
	if len(r.ToolSeq) > 0 {
		fmt.Fprintf(b.out, "  seq=%s\n", strings.Join(r.ToolSeq, " → "))
	}
	if len(r.FilesTouched) > 0 {
		fmt.Fprintf(b.out, "  files=%s\n", strings.Join(r.FilesTouched, ", "))
	}
	if r.WorktreeBranch != "" {
		fmt.Fprintf(b.out, "  worktree=%s (%s)\n", r.WorktreePath, r.WorktreeBranch)
	}
	if r.Error != "" {
		fmt.Fprintf(b.out, "  error=%s\n", r.Error)
	}
	if r.Answer != "" {
		fmt.Fprintf(b.out, "  answer: %s\n", tailLinesCLI(r.Answer, 8))
	}
}

func (b *Bridge) printReplayDiff(d agent.ReplayDiff) {
	fmt.Fprintf(b.out, "[replay] diff %s vs %s\n", d.A, d.B)
	if d.DivergeStep < 0 {
		fmt.Fprintln(b.out, "  工具序列：完全一致")
	} else {
		fmt.Fprintf(b.out, "  工具序列：从第 %d 步开始分叉\n", d.DivergeStep)
	}
	if len(d.ToolSeqOnlyA) > 0 {
		fmt.Fprintf(b.out, "  仅 A 使用: %s\n", strings.Join(d.ToolSeqOnlyA, ", "))
	}
	if len(d.ToolSeqOnlyB) > 0 {
		fmt.Fprintf(b.out, "  仅 B 使用: %s\n", strings.Join(d.ToolSeqOnlyB, ", "))
	}
	fmt.Fprintf(b.out, "  文件集合：%s\n", ternaryCLI(d.SameFiles, "一致", "不同"))
	if len(d.FilesOnlyA) > 0 {
		fmt.Fprintf(b.out, "  仅 A 改动: %s\n", strings.Join(d.FilesOnlyA, ", "))
	}
	if len(d.FilesOnlyB) > 0 {
		fmt.Fprintf(b.out, "  仅 B 改动: %s\n", strings.Join(d.FilesOnlyB, ", "))
	}
	fmt.Fprintf(b.out, "  Δsteps=%+d  Δtokens=%+d  Δcost=%+.6f  同停止原因=%v  答案相似度=%.2f\n",
		d.StepsDelta, d.TokensDelta, d.CostDelta, d.SameStopReason, d.AnswerSimilarity)
}

func (b *Bridge) printReplayCompareTable(base, variant *agent.ReplayResult, d agent.ReplayDiff) {
	if base == nil || variant == nil {
		return
	}
	fmt.Fprintln(b.out, "\n+------------------+------------------------+------------------------+------------------+")
	fmt.Fprintln(b.out, "| Metric           | Baseline               | Variant                | Delta / Match    |")
	fmt.Fprintln(b.out, "+------------------+------------------------+------------------------+------------------+")
	fmt.Fprintf(b.out, "| %-16s | %-22s | %-22s | %-16s |\n", "Model", truncTableCell(base.Model, 22), truncTableCell(variant.Model, 22), ternaryCLI(base.Model == variant.Model, "same", "changed"))
	fmt.Fprintf(b.out, "| %-16s | %-22d | %-22d | %-+16d |\n", "Steps", base.Steps, variant.Steps, d.StepsDelta)
	fmt.Fprintf(b.out, "| %-16s | %-22d | %-22d | %-+16d |\n", "Tokens", base.Tokens, variant.Tokens, d.TokensDelta)
	fmt.Fprintf(b.out, "| %-16s | $%-21.6f | $%-21.6f | %-+16.6f |\n", "Cost (USD)", base.CostUSD, variant.CostUSD, d.CostDelta)
	fmt.Fprintf(b.out, "| %-16s | %-22s | %-22s | %-16s |\n", "Stop Reason", truncTableCell(base.StopReason, 22), truncTableCell(variant.StopReason, 22), ternaryCLI(d.SameStopReason, "same", "diff"))
	fmt.Fprintf(b.out, "| %-16s | %-22d | %-22d | %-16.2f |\n", "Files / Sim", len(base.FilesTouched), len(variant.FilesTouched), d.AnswerSimilarity)
	fmt.Fprintln(b.out, "+------------------+------------------------+------------------------+------------------+")
}

func truncTableCell(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}

// ternaryCLI 简单三元助手（仅 CLI 展示用）。
func ternaryCLI(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// tailLinesCLI 返回字符串最后 n 行（CLI 展示验证输出用）。
func tailLinesCLI(s string, n int) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

// handlePlan 处理规划模式控制命令（直连 Core RunMode / ExitPlanMode）。
func (b *Bridge) handlePlan(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/plan <on|off|status|submit> [计划内容]")
		return
	}
	switch args[0] {
	case "on", "enter":
		b.ag.EnterPlanMode()
		fmt.Fprintln(b.out, "[plan] 已进入只读规划模式（Plan Mode）。")
	case "off", "exit":
		if err := b.ag.SetRunMode(agent.ModeExecute); err != nil {
			fmt.Fprintf(b.out, "[plan] 退出失败: %v\n", err)
			return
		}
		fmt.Fprintln(b.out, "[plan] 已切换为执行模式（Execute Mode）。")
	case "status":
		fmt.Fprintf(b.out, "[plan] 当前运行模式：%s\n", b.ag.GetRunMode())
		if b.ag.LastPlan != "" {
			fmt.Fprintf(b.out, "最近计划：\n%s\n", b.ag.LastPlan)
		}
	case "submit":
		plan := strings.TrimSpace(strings.Join(args[1:], " "))
		if plan == "" {
			plan = b.ag.LastPlan
		}
		if plan == "" {
			fmt.Fprintln(b.out, "用法：/plan submit <计划内容>")
			return
		}
		approved, msg := b.ag.ExitPlanMode(ctx, plan)
		fmt.Fprintf(b.out, "[plan] approved=%v msg=%s\n", approved, msg)
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleAsk 处理问答测试命令。
func (b *Bridge) handleAsk(ctx context.Context, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(b.out, "用法：/ask submit <问题>")
		return
	}
	switch args[0] {
	case "submit":
		question := strings.Join(args[1:], " ")
		if question == "" {
			fmt.Fprintln(b.out, "用法：/ask submit <问题>")
			return
		}
		if ih := b.ag.GetInteractionHandler(); ih != nil {
			if caps, ok := ih.(agent.InteractionCapabilities); ok && !caps.SupportsAskUser() {
				fmt.Fprintln(b.out, "[ask] 问答回调未设置（非交互模式已禁用）。")
				return
			}
			req := agent.AskUserRequest{
				Questions: []agent.UserQuestion{{Question: question}},
			}
			resp, err := ih.AskUser(ctx, req)
			if err != nil {
				fmt.Fprintf(b.out, "问答提交失败: %v\n", err)
				return
			}
			data, _ := json.Marshal(resp)
			fmt.Fprintf(b.out, "[ask] 回答：%s\n", string(data))
		} else {
			fmt.Fprintln(b.out, "[ask] 问答回调未设置（非交互模式已禁用）。")
		}
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

// handleSkills 处理技能注册表状态命令。
func (b *Bridge) handleSkills(args []string) {
	if len(args) == 0 {
		n := b.ag.EnableSkills()
		fmt.Fprintf(b.out, "技能注册表：已启用 %d 个技能\n", n)
		return
	}
	fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
}

func (b *Bridge) handleLessons(args []string) {
	if b.ag.ExperienceStore == nil {
		fmt.Fprintln(b.out, "[lessons] 经验记忆功能未启用。")
		return
	}
	if len(args) == 0 {
		items := b.ag.ExperienceStore.List("")
		if len(items) == 0 {
			fmt.Fprintln(b.out, "[lessons] 暂无历史经验记忆。")
			return
		}
		fmt.Fprintf(b.out, "=== 跨会话经验记忆 (%d) ===\n", len(items))
		for _, it := range items {
			fmt.Fprintf(b.out, "- [%s] (%s/%s hits=%d) %s\n", it.ID, it.Scope, it.Category, it.Hits, it.Lesson)
		}
		return
	}
	switch args[0] {
	case "add":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/lessons add <经验内容>")
			return
		}
		saved, err := b.ag.ExperienceStore.Remember(agent.Experience{
			Lesson:   strings.Join(args[1:], " "),
			Category: "fact",
		})
		if err != nil {
			fmt.Fprintf(b.out, "[lessons] 保存失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "[lessons] 已记住经验 [%s]: %s\n", saved.ID, saved.Lesson)
	case "del", "rm":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/lessons del <id>")
			return
		}
		if !b.ag.ExperienceStore.Forget(args[1]) {
			fmt.Fprintf(b.out, "[lessons] 未找到经验 ID: %s\n", args[1])
			return
		}
		fmt.Fprintf(b.out, "[lessons] 已删除经验: %s\n", args[1])
	default:
		matched := b.ag.ExperienceStore.Recall(strings.Join(args, " "), 5)
		if len(matched) == 0 {
			fmt.Fprintln(b.out, "[lessons] 未找到匹配的历史经验。")
			return
		}
		for _, it := range matched {
			fmt.Fprintf(b.out, "- [%s] (%s/%s) %s\n", it.ID, it.Scope, it.Category, it.Lesson)
		}
	}
}

func (b *Bridge) handleRAG(ctx context.Context, args []string) {
	if len(args) > 0 {
		ragCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if err := b.ag.EnableRAGSupport(ragCtx, strings.Join(args, " ")); err != nil {
			fmt.Fprintf(b.out, "[rag] 加载知识库失败: %v\n", err)
			return
		}
	}
	st := b.ag.RAGStatus()
	fmt.Fprintf(b.out, "RAG 状态: enable=%v dir=%v chunks=%v\n", st["enable"], st["dir"], st["chunks"])
}

func (b *Bridge) handleCache(args []string) {
	if b.ag.ToolCache == nil {
		fmt.Fprintln(b.out, "[cache] 工具缓存未启用。")
		return
	}
	if len(args) > 0 && args[0] == "clear" {
		b.ag.ToolCache.InvalidateAll("cli")
		fmt.Fprintln(b.out, "[cache] 已清空只读工具缓存。")
		return
	}
	st := b.ag.ToolCache.Stats()
	fmt.Fprintf(b.out, "工具缓存: entries=%d hits=%d misses=%d invalidations=%d\n", st.Entries, st.Hits, st.Misses, st.Invalidations)
}

func (b *Bridge) handleSteps() {
	steps := b.ag.GetSteps()
	if len(steps) == 0 {
		fmt.Fprintln(b.out, "[steps] 当前暂无任务步骤清单。")
		return
	}
	for i, s := range steps {
		fmt.Fprintf(b.out, "%d. [%s] %s\n", i+1, s.Status, s.Title)
	}
}

func (b *Bridge) handleTasks(args []string) {
	if b.ag.Tasks == nil {
		fmt.Fprintln(b.out, "[tasks] 后台任务管理器未启用。")
		return
	}
	if len(args) == 0 || args[0] == "list" {
		tasks := b.ag.Tasks.List()
		if len(tasks) == 0 {
			fmt.Fprintln(b.out, "[tasks] 暂无后台任务。")
			return
		}
		for _, tk := range tasks {
			fmt.Fprintf(b.out, "  %-16s %-10s daemon=%v cmd=%s\n", tk.ID, tk.State, tk.IsDaemon, tk.Command)
		}
		return
	}
	switch args[0] {
	case "status":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/tasks status <id>")
			return
		}
		info, logText, err := b.ag.Tasks.Status(args[1], 4096)
		if err != nil {
			fmt.Fprintf(b.out, "[tasks] 查询失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "任务 %s: state=%s exit=%d cmd=%s\n", info.ID, info.State, info.ExitCode, info.Command)
		if strings.TrimSpace(logText) != "" {
			fmt.Fprintln(b.out, logText)
		}
	case "kill":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/tasks kill <id>")
			return
		}
		if err := b.ag.Tasks.Kill(args[1]); err != nil {
			fmt.Fprintf(b.out, "[tasks] 终止失败: %v\n", err)
			return
		}
		fmt.Fprintf(b.out, "[tasks] 已终止任务：%s\n", args[1])
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}

func (b *Bridge) handleQueue(args []string) {
	if len(args) == 0 || args[0] == "list" {
		q := b.ag.ListQueuedInputs()
		if len(q) == 0 {
			fmt.Fprintln(b.out, "[queue] 当前无排队消息。")
			return
		}
		for i, item := range q {
			fmt.Fprintf(b.out, "  %d. [%s] %s\n", i+1, item.ID, item.Message)
		}
		return
	}
	switch args[0] {
	case "add":
		if len(args) < 2 {
			fmt.Fprintln(b.out, "用法：/queue add <插队消息>")
			return
		}
		n := b.ag.EnqueueInput(strings.Join(args[1:], " "), nil)
		fmt.Fprintf(b.out, "[queue] 已加入队列，当前排队数：%d\n", n)
	case "clear":
		b.ag.ClearQueuedInputs()
		fmt.Fprintln(b.out, "[queue] 已清空插队队列。")
	default:
		fmt.Fprintf(b.out, "未知子命令: %s\n", args[0])
	}
}
