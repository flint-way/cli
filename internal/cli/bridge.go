package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chzyer/readline"
	"github.com/flint-way/core/agent"
	"github.com/flint-way/core/presenter"
	"github.com/flint-way/core/tool"
)

// Bridge 把 Core Agent 暴露为 CLI 可调用的命令与事件订阅，完成 CLI 与 Core 的桥接。
type Bridge struct {
	ag                 *agent.Agent
	ver                string
	mu                 sync.RWMutex
	printMu            sync.Mutex
	inReasoning        bool
	in                 *bufio.Reader
	out                io.Writer
	pendingAttachments []agent.Attachment
	Plain              bool
	Glam               bool
	Quiet              bool
	// ShowReasoning 为 true 时把模型思考流原文打到终端；
	// 默认折叠为一行 [thinking] 标记，正文保持干净
	// （思考内容仍在 trace / stream-json 的 reasoning 事件里）。
	ShowReasoning  bool
	NonInteractive bool
	AllowShell     bool
	TurnTimeout    time.Duration
	StreamJSON     bool

	rlMu         sync.Mutex
	activeRL     *readline.Instance
	spinner      *cliSpinner
	lastReply    string
	turnTools    atomic.Int64
	turnGotChunk atomic.Bool

	// proj 是 presenter 投影持有者：审批/排队/打断/步骤/错误
	// 的终端渲染全部读它（见 projection*.go）。
	proj *projection

	interviewCompleter interviewCompleter
	interviewExecute   func(ctx context.Context, prompt string) error
	captureMu          sync.Mutex
	capturing          bool
	captureTools       []string
}

// New 创建桥接层，订阅 Core 事件总线并把运行状态实时推到终端。
func New(ag *agent.Agent, version string) *Bridge {
	return NewWithIO(ag, version, os.Stdin, os.Stdout)
}

// NewWithIO 创建带自定义输入输出流的桥接层，便于测试与嵌入式调用。
func NewWithIO(ag *agent.Agent, version string, r io.Reader, w io.Writer) *Bridge {
	if r == nil {
		r = os.Stdin
	}
	if w == nil {
		w = os.Stdout
	}
	b := &Bridge{
		ag:          ag,
		ver:         version,
		in:          bufio.NewReader(r),
		out:         w,
		Glam:        isTTYWriter(w),
		AllowShell:  true,
		TurnTimeout: 10 * time.Minute,
		proj:        newProjection(),
	}

	// 启用 presenter 产生端并订阅投影增量：审批/排队/打断/
	// 步骤/错误的终端渲染全部读投影（见 projection*.go）。
	// 已由 runtime 启用时幂等返回既有桥（快照落盘配置不变）。
	ag.EnablePresenter(agent.PresenterConfig{})
	ag.SubscribePresenter(b.onPresenterUpdate)

	// 订阅 Core 事件：工具/思考/容灾等热路径与运维信号仍走
	// 事件总线；离散语义状态不再在此重复渲染。
	ag.Subscribe(func(ev agent.Event) {
		switch ev.Type {
		case agent.EventRunState:
			if st, ok := ev.Data.(agent.RunStatus); ok {
				phase := string(st.Phase)
				if phase != "idle" && phase != "done" && phase != "error" && !b.turnGotChunk.Load() {
					b.mu.RLock()
					sp := b.spinner
					b.mu.RUnlock()
					if sp != nil {
						sp.Start("思考中...")
					}
				}
			}
		case agent.EventTool:
			if d, ok := ev.Data.(agent.ToolEventData); ok {
				if d.Phase == "start" {
					b.turnTools.Add(1)
					b.captureMu.Lock()
					if b.capturing {
						b.captureTools = append(b.captureTools, d.Call.Function.Name)
					}
					b.captureMu.Unlock()
				}
				b.printToolEvent(d)
				b.mu.RLock()
				sp := b.spinner
				b.mu.RUnlock()
				if sp != nil {
					if d.Phase == "start" {
						sp.Start("运行 " + d.Call.Function.Name + "...")
					} else if d.Phase == "end" {
						sp.Start("思考中...")
					}
				}
			}
		case agent.EventSubAgent:
			if d, ok := ev.Data.(map[string]interface{}); ok {
				b.printSubAgent(d)
			}
		case agent.EventReasoning:
			if t, ok := ev.Data.(string); ok {
				b.printReasoning(t)
			}
		case agent.EventFailover:
			if d, ok := ev.Data.(agent.FailoverEvent); ok {
				b.printFailover(d)
			}
		case agent.EventLesson:
			if d, ok := ev.Data.(map[string]interface{}); ok {
				if lesson, _ := d["lesson"].(string); lesson != "" {
					b.printNotice(fmt.Sprintf("已自动沉淀经验：%s", lesson))
				}
			}
		}
	})

	return b
}

// MountInteractiveHooks 挂载终端交互式审批、结构化提问与规划审批回调。
// 非交互模式下仅保留默认拒绝高风险钩子，不挂载 AskUser（沿用 Core 文本提问降级）。
func (b *Bridge) MountInteractiveHooks() {
	funcs := agent.InteractionFuncs{
		OnConfirmTool: func(ctx context.Context, call agent.ToolCall) (bool, string) {
			// 审批先入 presenter 投影，终端 Y/N 只读投影渲染；
			// 参数全文由本回调持有（投影只存截断预览）。
			dec := b.ag.EvaluateToolRisk(call)
			item, view, local := b.ensureApproval(presenter.PendingApproval{
				ID:       call.ID,
				Kind:     presenter.ApprovalTool,
				ToolName: call.Function.Name,
				Title:    call.Function.Name,
				Summary:  dec.Reason,
				ArgsRef: presenter.Ref{
					Kind:    presenter.RefToolArgs,
					Preview: call.Function.Arguments,
				},
				RiskTier:     presenter.RiskTier(dec.Tier),
				Rememberable: dec.AllowSessionTrust && dec.Tier == agent.RiskL1Elevated,
			})

			if b.NonInteractive {
				// 非交互（-p/-plain 管道，stdin 可能已关闭）绝不
				// 读 stdin 等确认：投影里落拒绝结局，行为不变。
				reason := "非交互模式默认拒绝高风险操作（请使用 -mode auto，注意 L2 极高危操作仍需交互确认）"
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalRejected, false, reason)
				return false, reason
			}
			if ctx.Err() != nil {
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalCancelled, false, "运行已中断")
				return false, "运行已中断"
			}
			mode := b.ag.GetPermissionMode()
			fastGrant := mode == agent.PermissionFast && !b.ag.IsFastL1Granted()
			rendered := renderApproval(view, item, call.Function.Arguments, fastGrant)
			b.printMu.Lock()
			b.stopSpinnerLocked()
			b.resetReasoningLocked()
			fmt.Fprint(b.out, rendered.Body)
			b.printMu.Unlock()
			line, _ := b.readInteractiveLine(rendered.Prompt)
			if ctx.Err() != nil {
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalCancelled, false, "运行已中断")
				return false, "运行已中断"
			}
			ans := strings.TrimSpace(strings.ToLower(line))
			switch ans {
			case "y", "yes":
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalApproved, false, "")
				return true, ""
			case "f", "fast":
				if dec.Tier == agent.RiskL1Elevated && mode == agent.PermissionFast {
					b.ag.GrantFastL1ForSession()
					b.resolveLocalApproval(local, item.ID, presenter.ApprovalApproved, true, "")
					return true, ""
				}
				reason := "当前非快速模式或属于 L2 极高危操作"
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalRejected, false, reason)
				return false, reason
			case "a", "always":
				if dec.AllowSessionTrust {
					if dec.ScopeKey != "" {
						b.ag.AllowScopeForSession(dec.ScopeKey)
					} else {
						b.ag.AllowToolForSession(call.Function.Name)
					}
					b.resolveLocalApproval(local, item.ID, presenter.ApprovalApproved, true, "")
					return true, ""
				}
				reason := "L2 极高危操作禁止记住，请重新输入 y 单次允许"
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalRejected, false, reason)
				return false, reason
			default:
				reason := "用户在终端拒绝执行"
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalRejected, false, reason)
				return false, reason
			}
		},
	}

	if !b.NonInteractive {
		funcs.OnAskUser = func(ctx context.Context, req agent.AskUserRequest) (agent.AskUserResponse, error) {
			answers := make(map[string]string, len(req.Questions))
			for idx, q := range req.Questions {
				if ctx.Err() != nil {
					return agent.AskUserResponse{}, ctx.Err()
				}
				modeLabel := "单选"
				hint := "请输入编号或自定义内容，回车默认第 1 项"
				if q.MultiSelect {
					modeLabel = "多选"
					hint = "可输入多个编号(逗号/空格分隔)或自定义内容，回车默认第 1 项"
				}
				b.printMu.Lock()
				b.stopSpinnerLocked()
				b.resetReasoningLocked()
				fmt.Fprintf(b.out, "\n[需要确认 %d/%d · %s] %s\n", idx+1, len(req.Questions), modeLabel, q.Question)
				for i, opt := range q.Options {
					fmt.Fprintf(b.out, "  %d) %s\n", i+1, opt)
				}
				b.printMu.Unlock()
				line, _ := b.readInteractiveLine(fmt.Sprintf("(%s) > ", hint))
				if ctx.Err() != nil {
					return agent.AskUserResponse{}, ctx.Err()
				}
				answers[q.Question] = ParseAskAnswer(line, q)
			}
			return agent.AskUserResponse{Answers: answers}, nil
		}

		funcs.OnApprovePlan = func(ctx context.Context, plan string) (bool, string) {
			// 计划审批与工具审批共用投影队列（Kind=plan）；
			// 计划全文由本回调持有，投影只存截断预览。
			item, view, local := b.ensureApproval(presenter.PendingApproval{
				Kind:  presenter.ApprovalPlan,
				Title: "规划审批",
				ArgsRef: presenter.Ref{
					Kind:    presenter.RefPlan,
					Preview: plan,
				},
			})
			rendered := renderApproval(view, item, plan, false)
			b.printMu.Lock()
			b.stopSpinnerLocked()
			b.resetReasoningLocked()
			fmt.Fprint(b.out, rendered.Body)
			b.printMu.Unlock()
			line, _ := b.readInteractiveLine(rendered.Prompt)
			if ctx.Err() != nil {
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalCancelled, false, "运行已中断")
				return false, "运行已中断"
			}
			raw := strings.TrimSpace(line)
			switch strings.ToLower(raw) {
			case "y", "yes":
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalApproved, false, "")
				return true, ""
			case "", "n", "no":
				reason := "用户在终端拒绝了当前计划"
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalRejected, false, reason)
				return false, reason
			default:
				b.resolveLocalApproval(local, item.ID, presenter.ApprovalRejected, false, raw)
				return false, raw
			}
		}
	}

	b.ag.SetInteractionHandler(funcs)
}

// ParseAskAnswer 解析终端用户输入为结构化回答，支持单选/多选序号（1-based）及自定义文本。
func ParseAskAnswer(input string, q agent.UserQuestion) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		if len(q.Options) > 0 {
			return q.Options[0]
		}
		return "已跳过"
	}
	if q.MultiSelect {
		parts := strings.FieldsFunc(trimmed, func(r rune) bool {
			return r == ',' || r == '，' || r == '、' || r == ' ' || r == '\t'
		})
		seen := make(map[string]bool, len(parts))
		picked := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			val := p
			if idx, err := strconv.Atoi(p); err == nil && idx >= 1 && idx <= len(q.Options) {
				val = q.Options[idx-1]
			}
			if !seen[val] {
				seen[val] = true
				picked = append(picked, val)
			}
		}
		if len(picked) > 0 {
			return strings.Join(picked, "、")
		}
	}
	if idx, err := strconv.Atoi(trimmed); err == nil && idx >= 1 && idx <= len(q.Options) {
		return q.Options[idx-1]
	}
	return trimmed
}

func (b *Bridge) resetReasoningLocked() {
	if b.inReasoning {
		if b.Plain && b.ShowReasoning {
			fmt.Fprint(b.out, "\n[/thinking]\n")
		} else if b.Plain || !b.ShowReasoning {
			fmt.Fprint(b.out, "\n")
		} else {
			fmt.Fprint(b.out, "\033[0m\n")
		}
		b.inReasoning = false
	}
}

func (b *Bridge) stopSpinnerLocked() {
	b.mu.RLock()
	sp := b.spinner
	b.mu.RUnlock()
	if sp != nil {
		sp.StopAndClearLocked()
	}
}

// ApplyNonInteractiveBudget 为非交互运行设置步数/时长预算：
//   - 步数默认不限（弄完才结束），仅 maxStepsFlag >0 时显式设上限，
//     <0 表示显式不限（覆盖环境 MAX_STEP）；
//   - 只留时间软着陆：时长预算取硬超时的 2/3（软着陆总结本身也要几十秒）
//     （环境显式设了 MAX_RUN_DURATION 时不覆盖），让 core 软着陆总结在
//     硬超时前完成，而不是被 ctx 取消整轮丢弃。
func ApplyNonInteractiveBudget(ag *agent.Agent, maxStepsFlag int64, hardTimeout time.Duration) {
	if ag == nil {
		return
	}
	switch {
	case maxStepsFlag > 0:
		ag.MaxStep = maxStepsFlag
	case maxStepsFlag < 0:
		ag.MaxStep = 0
	}
	if hardTimeout > 0 && os.Getenv("MAX_RUN_DURATION") == "" {
		soft := hardTimeout * 2 / 3
		if ag.MaxRunDuration <= 0 || ag.MaxRunDuration > soft {
			ag.MaxRunDuration = soft
		}
	}
}

func (b *Bridge) turnTimeout() time.Duration {
	if b.TurnTimeout > 0 {
		return b.TurnTimeout
	}
	return 10 * time.Minute
}

func (b *Bridge) readInteractiveLine(prompt string) (string, error) {
	b.rlMu.Lock()
	rl := b.activeRL
	b.rlMu.Unlock()
	if rl != nil {
		rl.SetPrompt(prompt)
		defer rl.SetPrompt(b.formatPrompt())
		return rl.Readline()
	}
	b.printMu.Lock()
	fmt.Fprint(b.out, prompt)
	b.printMu.Unlock()
	return b.in.ReadString('\n')
}

func (b *Bridge) prepareMessageWithAtFiles(text string) string {
	if b.ag == nil {
		return text
	}
	expanded, injected, attached, notices := expandAtFileMentions(b.ag.WorkDir, text, func(path string) error {
		_, err := b.AttachFile(path)
		return err
	})
	if !b.Quiet && !b.StreamJSON {
		b.printMu.Lock()
		b.stopSpinnerLocked()
		if len(injected) > 0 {
			fmt.Fprintf(b.out, "[context] 已注入 %d 个文件 (%s)\n", len(injected), strings.Join(injected, ", "))
		}
		if len(attached) > 0 {
			fmt.Fprintf(b.out, "[context] 已自动附加图片 (%s)\n", strings.Join(attached, ", "))
		}
		for _, n := range notices {
			fmt.Fprintln(b.out, n)
		}
		b.printMu.Unlock()
	}
	return expanded
}

// newRepl 创建基于 readline 的 REPL 实例。
func newRepl(workDirFn func() string, prompt string) (*readline.Instance, error) {
	return readline.NewEx(&readline.Config{
		Prompt:                 prompt,
		InterruptPrompt:        "^C",
		EOFPrompt:              "bye",
		HistoryFile:            defaultHistoryPath(),
		HistoryLimit:           maxHistoryLimit,
		DisableAutoSaveHistory: true,
		HistorySearchFold:      true,
		AutoComplete:           NewDynamicCompleter(workDirFn),
	})
}

// readlineInterrupt 返回 readline 的中断错误，供 RunREPL 判断使用。
func readlineInterrupt() error {
	return readline.ErrInterrupt
}

// TurnView 返回当前 presenter 投影快照（终端渲染与测试
// 的唯一状态来源；历史直读同口径）。
func (b *Bridge) TurnView() presenter.TurnView {
	if view, ok := b.ag.PresenterView(); ok {
		return view
	}
	return b.proj.snapshot()
}

// stepsView 返回带步骤的视图：投影已有步骤直接用，投影
// 无步骤时以 core 当前清单构造等价视图（桥接启用前/恢复
// 会话带入的步骤不在投影里）。
func (b *Bridge) stepsView(view presenter.TurnView) presenter.TurnView {
	if len(view.Steps) > 0 {
		return view
	}
	if steps := b.ag.GetSteps(); len(steps) > 0 {
		return stepsFallbackView(steps)
	}
	return view
}

// onPresenterUpdate 消费 core 产生端的投影增量：保存最新
// 视图，按变化签名把运行态/队列/打断/deferred 薄渲染到
// 终端。回调在产生端 goroutine 同步调用，只做打印。
func (b *Bridge) onPresenterUpdate(upd agent.PresenterUpdate) {
	view, ok := b.ag.PresenterView()
	if !ok && upd.View != nil {
		view, ok = *upd.View, true
	}
	if !ok {
		return
	}
	d := b.proj.observe(view)
	if upd.Err != "" && !b.Quiet {
		b.printMu.Lock()
		b.stopSpinnerLocked()
		fmt.Fprintf(b.out, "[projection] 投影归约/落盘失败: %s\n", upd.Err)
		b.printMu.Unlock()
	}
	if d.preempt {
		b.printPreempt(view)
	}
	if d.deferred {
		b.printDeferred(view)
	}
	if d.queue {
		b.printQueue(view)
	}
	if d.run {
		b.printRunState(view)
	}
	// 开轮时同步思考折叠态（-show-reasoning 时展开）。
	if upd.Reset && b.ShowReasoning && view.Reasoning.Folded {
		if bridge := b.ag.Presenter(); bridge != nil {
			folded := false
			_, _ = bridge.Apply(presenter.Event{Kind: presenter.EventReasoningFold, Folded: &folded})
		}
	}
}

// ensureApproval 返回投影中与本次回调对应的待处理审批。
// core 钩子通常已入投影（local=false，结局由 core 落）；
// 回调被直接调用时 cli 自行补入（local=true，结局由 cli
// 经 resolveLocalApproval 落），保证投影完整不悬空。
func (b *Bridge) ensureApproval(candidate presenter.PendingApproval) (item presenter.PendingApproval, view presenter.TurnView, local bool) {
	view = b.TurnView()
	if found, ok := pendingApproval(view, candidate.Kind, candidate.ID, candidate.ToolName); ok {
		return found, view, false
	}
	if candidate.ID == "" {
		candidate.ID = b.proj.nextID("approval")
	}
	if candidate.ArgsRef.Kind != "" && candidate.ArgsRef.ID == "" {
		candidate.ArgsRef.ID = candidate.ID + "-args"
	}
	if bridge := b.ag.Presenter(); bridge != nil {
		_, _ = bridge.Apply(presenter.Event{Kind: presenter.EventApprovalRequested, Approval: &candidate})
	}
	view = b.TurnView()
	if found, ok := pendingApproval(view, candidate.Kind, candidate.ID, candidate.ToolName); ok {
		return found, view, true
	}
	return candidate, view, true
}

// resolveLocalApproval 收口 cli 自行补入的审批（core 钩子
// 入投影的审批不在此处理，避免与 core 结局双写）。
func (b *Bridge) resolveLocalApproval(local bool, id string, status presenter.ApprovalStatus, remember bool, reason string) {
	if !local {
		return
	}
	if bridge := b.ag.Presenter(); bridge != nil {
		_, _ = bridge.Apply(presenter.Event{
			Kind:           presenter.EventApprovalResolved,
			ApprovalID:     id,
			ApprovalStatus: status,
			Remembered:     remember,
			Reason:         capReason(reason),
		})
	}
}

// printRunState 把投影运行态推到终端。
func (b *Bridge) printRunState(view presenter.TurnView) {
	if b.Quiet {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	fmt.Fprint(b.out, renderRunStateLine(view, b.Plain))
}

// printQueue 把投影队列变化推到终端。
func (b *Bridge) printQueue(view presenter.TurnView) {
	if b.Quiet || queueLen(view) == 0 {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	fmt.Fprint(b.out, renderQueueLine(view, b.Plain))
}

// printDeferred 把队列 deferred 出口推到终端（未消费排队
// 输入已保留，不静默消失）。
func (b *Bridge) printDeferred(view presenter.TurnView) {
	if b.Quiet {
		return
	}
	line := renderDeferredLine(view, b.Plain)
	if line == "" {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	b.resetReasoningLocked()
	fmt.Fprint(b.out, line)
}

// printToolEvent 把工具执行事件推到终端。
func (b *Bridge) printToolEvent(d agent.ToolEventData) {
	if b.Quiet {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	b.resetReasoningLocked()
	detail := FormatDiffANSI(d.Detail, b.Plain)
	if b.Plain {
		fmt.Fprintf(b.out, "[tool:%s] %s %s\n", d.Phase, d.Call.Function.Name, detail)
		return
	}
	fmt.Fprintf(b.out, "\x1b[35m[tool:%s]\x1b[0m \x1b[1m%s\x1b[0m %s\n", d.Phase, d.Call.Function.Name, detail)
}

// printReasoning 把思考流推到终端。默认折叠：每段思考只打一行
// [thinking] 标记，思考原文不进正文流（此前 plain 模式原样打印，
// 英文思考过程与正文混排无法区分）。-show-reasoning 时原文呈现：
// plain 模式用 [thinking]…[/thinking] 包裹，TTY 下灰色显示。
func (b *Bridge) printReasoning(t string) {
	if b.Quiet || t == "" {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	if !b.ShowReasoning {
		if !b.inReasoning {
			fmt.Fprint(b.out, "[thinking]")
			b.inReasoning = true
		}
		return
	}
	if b.Plain {
		if !b.inReasoning {
			fmt.Fprint(b.out, "[thinking]\n")
			b.inReasoning = true
		}
		fmt.Fprint(b.out, t)
		return
	}
	if !b.inReasoning {
		fmt.Fprint(b.out, "\x1b[90m")
		b.inReasoning = true
	}
	fmt.Fprint(b.out, t)
}

// printFailover 把模型容灾切流推到终端。
func (b *Bridge) printFailover(d agent.FailoverEvent) {
	if b.Quiet {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	b.resetReasoningLocked()
	if b.Plain {
		fmt.Fprintf(b.out, "[failover] %s -> %s reason=%s cooldown=%ds\n", d.FromModel, d.ToModel, d.Reason, d.CooldownSec)
		return
	}
	fmt.Fprintf(b.out, "\x1b[31m[failover]\x1b[0m \x1b[1m%s\x1b[0m -> \x1b[1m%s\x1b[0m reason=%s cooldown=%ds\n", d.FromModel, d.ToModel, d.Reason, d.CooldownSec)
}

// printNotice 输出一行系统提示（经验自动沉淀等低优先级通知）。
func (b *Bridge) printNotice(msg string) {
	if b.Quiet {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	if b.Plain {
		fmt.Fprintf(b.out, "[notice] %s\n", msg)
		return
	}
	fmt.Fprintf(b.out, "\x1b[2m[notice]\x1b[0m %s\n", msg)
}

func (b *Bridge) printPreempt(view presenter.TurnView) {
	if b.Quiet {
		return
	}
	line := renderPreemptLine(view, b.Plain)
	if line == "" {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	b.resetReasoningLocked()
	fmt.Fprint(b.out, line)
}

func (b *Bridge) printSubAgent(d map[string]interface{}) {
	if b.Quiet {
		return
	}
	b.printMu.Lock()
	defer b.printMu.Unlock()
	b.stopSpinnerLocked()
	b.resetReasoningLocked()
	phase, _ := d["phase"].(string)
	role, _ := d["role"].(string)
	wt, _ := d["worktree"].(string)
	if b.Plain {
		fmt.Fprintf(b.out, "[subagent:%s] role=%s worktree=%s\n", phase, role, wt)
		return
	}
	fmt.Fprintf(b.out, "\x1b[36m[subagent:%s]\x1b[0m role=\x1b[1m%s\x1b[0m worktree=%s\n", phase, role, wt)
}

// ResumeLatestSession 恢复最近一次非空（或最近更新）的持久化会话。
func (b *Bridge) ResumeLatestSession() (string, bool) {
	if b.ag == nil || b.ag.MemoryStore == nil {
		return "", false
	}
	sessions := b.ag.MemoryStore.List()
	if len(sessions) == 0 {
		return "", false
	}
	curID := b.ag.CurrentSessionID()
	for _, s := range sessions {
		if s.ID == curID || len(s.Messages) == 0 {
			continue
		}
		if err := b.ag.SwitchSession(s.ID); err == nil {
			return s.Title, true
		}
	}
	return "", false
}

// SendMessageCapture 执行单次非交互指令并捕获结构化结果（供 -json 模式输出）。
func (b *Bridge) SendMessageCapture(ctx context.Context, text string) CLIJSONResult {
	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, b.turnTimeout())
	defer cancel()

	text = b.prepareMessageWithAtFiles(text)

	b.captureMu.Lock()
	b.capturing = true
	b.captureTools = nil
	b.captureMu.Unlock()
	defer func() {
		b.captureMu.Lock()
		b.capturing = false
		b.captureMu.Unlock()
	}()

	b.mu.Lock()
	atts := b.pendingAttachments
	b.pendingAttachments = nil
	b.mu.Unlock()

	reply, err := b.ag.RunWithAttachments(runCtx, text, atts)

	b.captureMu.Lock()
	toolsCopy := append([]string(nil), b.captureTools...)
	b.captureMu.Unlock()

	res := CLIJSONResult{
		OK:         err == nil,
		Answer:     reply,
		SessionID:  b.ag.CurrentSessionID(),
		Model:      b.ag.Model,
		DurationMs: time.Since(start).Milliseconds(),
		ToolCalls:  toolsCopy,
	}
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

// RunREPL 运行交互式 REPL，阻塞直到 /exit 或信号。
func (b *Bridge) RunREPL(ctx context.Context) error {
	rl, err := newRepl(func() string { return b.ag.WorkDir }, b.formatPrompt())
	if err != nil {
		return fmt.Errorf("创建 readline 失败: %w", err)
	}
	b.rlMu.Lock()
	b.activeRL = rl
	b.rlMu.Unlock()
	defer func() {
		b.rlMu.Lock()
		b.activeRL = nil
		b.rlMu.Unlock()
		_ = rl.Close()
	}()

	fmt.Fprintf(b.out, "flintway %s — 工作区: %s （输入 /help 查看命令，/exit 退出）\n", b.ver, b.ag.WorkDir)

	for {
		select {
		case <-ctx.Done():
			fmt.Fprintln(b.out, "\n收到信号，退出。")
			return nil
		default:
		}

		primaryPrompt := b.formatPrompt()
		rl.SetPrompt(primaryPrompt)
		line, err := readMultilineInput(rl, primaryPrompt)
		if err != nil {
			if errors.Is(err, errMultilineCanceled) {
				fmt.Fprintln(b.out, "\n已取消当前多行输入。")
				continue
			}
			if err == readlineInterrupt() {
				fmt.Fprintln(b.out, "\n^C，继续。")
				continue
			}
			if err == io.EOF {
				fmt.Fprintln(b.out, "bye")
				return nil
			}
			log.Printf("readline 读取失败: %v", err)
			continue
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if shouldSaveHistory(line) {
			_ = rl.SaveHistory(sanitizeHistoryEntry(line))
		}

		// `!cmd` 直接在本地 Shell 执行，不经过 LLM。
		if strings.HasPrefix(line, "!") {
			b.runLocalShell(ctx, line[1:])
			continue
		}

		// 命令以 / 开头，否则当作普通消息转发给 Core。
		if strings.HasPrefix(line, "/") {
			if handled, stop := b.handleCommand(ctx, line); handled {
				if stop {
					return nil
				}
				continue
			}
		}

		if err := b.SendMessage(ctx, line); err != nil {
			log.Printf("发送消息失败: %v", err)
		}
	}
}

// SendMessage 把普通消息转发给 Core 的流式聊天入口（避免重复打印 chunk 与最终汇总文本）。
func (b *Bridge) SendMessage(ctx context.Context, text string) error {
	runCtx, cancel := context.WithTimeout(ctx, b.turnTimeout())
	defer cancel()

	text = b.prepareMessageWithAtFiles(text)

	start := time.Now()
	metricsBefore := b.ag.GetMetrics()
	b.turnTools.Store(0)
	b.turnGotChunk.Store(false)

	sp := newCLISpinner(b.out, &b.printMu, !b.Plain && !b.Quiet && !b.NonInteractive && isTTYWriter(b.out))
	b.mu.Lock()
	b.spinner = sp
	b.mu.Unlock()
	defer func() {
		b.printMu.Lock()
		sp.StopAndClearLocked()
		b.printMu.Unlock()
		b.mu.Lock()
		b.spinner = nil
		b.mu.Unlock()
	}()
	sp.Start("思考中...")

	mdWriter := NewStreamMarkdownWriter(b.out, b.Plain || !b.Glam)
	var chunkBuf strings.Builder
	gotChunk := false
	onChunk := func(chunk string) {
		if chunk == "" {
			return
		}
		b.printMu.Lock()
		b.stopSpinnerLocked()
		b.resetReasoningLocked()
		b.turnGotChunk.Store(true)
		gotChunk = true
		chunkBuf.WriteString(chunk)
		mdWriter.WriteChunk(chunk)
		b.printMu.Unlock()
	}
	b.mu.Lock()
	atts := b.pendingAttachments
	b.pendingAttachments = nil
	b.mu.Unlock()

	reply, err := b.ag.RunStreamWithAttachments(runCtx, text, atts, onChunk)
	b.printMu.Lock()
	b.stopSpinnerLocked()
	b.resetReasoningLocked()
	mdWriter.Flush()
	b.printMu.Unlock()
	if err != nil {
		// 失败必须出声：打断标记/错误卡/步骤摘要全部读投影
		// 渲染（core 轮次出口钩子已落投影；无卡时本地构造）。
		view := b.TurnView()
		if agent.IsInterrupted(err) {
			if view.InterruptReason == "" {
				view.InterruptReason = b.ag.GetRunStatus().LastInterruptReason
			}
			if !b.Quiet {
				fmt.Fprint(b.out, renderInterruptLine(view))
				fmt.Fprint(b.out, renderStepsLine(b.stepsView(view)))
			}
			return nil
		}
		card, ok := activeErrorCard(view)
		if !ok {
			card = errorCardFor(err)
		}
		if !b.Quiet {
			fmt.Fprint(b.out, renderErrorCard(card, b.Plain))
			fmt.Fprint(b.out, renderStepsLine(b.stepsView(view)))
		}
		return err
	}
	if !gotChunk && reply != "" {
		b.printMu.Lock()
		mdWriter.WriteChunk(reply)
		mdWriter.Flush()
		b.printMu.Unlock()
	}
	finalReply := reply
	if finalReply == "" {
		finalReply = chunkBuf.String()
	}
	b.mu.Lock()
	b.lastReply = finalReply
	b.mu.Unlock()

	fmt.Fprintln(b.out)
	if !b.Quiet {
		metricsAfter := b.ag.GetMetrics()
		inDelta := metricsAfter.PromptTokens - metricsBefore.PromptTokens
		outDelta := metricsAfter.CompletionTokens - metricsBefore.CompletionTokens
		fmt.Fprintln(b.out, formatTurnSummary(time.Since(start), int(b.turnTools.Load()), inDelta, outDelta, b.Plain))
		fmt.Fprint(b.out, renderStepsLine(b.stepsView(b.TurnView())))
	}
	return nil
}

// handleCommand 处理 / 开头的 CLI 命令。handled 表示已处理；stop 表示 REPL 应退出。
func (b *Bridge) handleCommand(ctx context.Context, line string) (handled, stop bool) {
	parts := strings.Fields(line)
	cmd := strings.ToLower(parts[0])
	args := parts[1:]

	switch cmd {
	case "/exit", "/quit":
		return true, true
	case "/help":
		b.printHelp()
		return true, false
	case "/status":
		b.printStatus()
		return true, false
	case "/session":
		b.handleSession(args)
		return true, false
	case "/config":
		b.handleConfig(args)
		return true, false
	case "/monitor":
		b.printMonitor()
		return true, false
	case "/trace":
		b.handleTrace(args)
		return true, false
	case "/summarize":
		if err := b.ag.TrimWithSummary(ctx); err != nil {
			fmt.Fprintf(b.out, "summarize 失败: %v\n", err)
		} else {
			fmt.Fprintln(b.out, "[summarize] 上下文已压缩。")
		}
		return true, false
	case "/interrupt":
		ok := b.ag.Interrupt("用户通过 /interrupt 中断")
		fmt.Fprintf(b.out, "[interrupt] %v\n", ok)
		return true, false
	case "/master":
		if len(args) == 0 {
			fmt.Fprintf(b.out, "主人模式（立即抢占打断）：%v\n", b.ag.IsMasterMode())
			return true, false
		}
		switch strings.ToLower(args[0]) {
		case "on", "true", "1":
			b.ag.SetMasterMode(true)
			fmt.Fprintln(b.out, "已开启主人模式：运行中收到新指令将立即打断重答。")
		case "off", "false", "0":
			b.ag.SetMasterMode(false)
			fmt.Fprintln(b.out, "已关闭主人模式。")
		default:
			fmt.Fprintln(b.out, "用法: /master [on|off]")
		}
		return true, false
	case "/preempt":
		if len(args) == 0 {
			fmt.Fprintln(b.out, "用法: /preempt <新指令>")
			return true, false
		}
		msg := strings.Join(args, " ")
		if item, preempted := b.ag.Preempt(msg, nil); preempted {
			fmt.Fprintf(b.out, "已发送立即抢占 (%s): %s\n", item.ID, item.Message)
		} else {
			fmt.Fprintf(b.out, "已入队 (%s，当前空闲): %s\n", item.ID, item.Message)
		}
		return true, false
	case "/pipeline":
		b.handlePipeline(ctx, args)
		return true, false
	case "/whitelist":
		b.handleWhitelist(args)
		return true, false
	case "/mcp":
		b.handleMCP(args)
		return true, false
	case "/multiagent":
		b.handleMultiAgent(args)
		return true, false
	case "/tool":
		b.handleTool(args)
		return true, false
	case "/events":
		b.printEvents()
		return true, false
	case "/model":
		b.handleModel(args)
		return true, false
	case "/cd":
		b.handleCD(args)
		return true, false
	case "/diff":
		b.handleDiff(ctx, args)
		return true, false
	case "/ckpt":
		b.handleCheckpoint(args)
		return true, false
	case "/dryrun":
		b.handleDryRun(ctx, args)
		return true, false
	case "/replay":
		b.handleReplay(ctx, args)
		return true, false
	case "/plan":
		b.handlePlan(ctx, args)
		return true, false
	case "/interview":
		b.handleInterview(ctx, args)
		return true, false
	case "/ask":
		b.handleAsk(ctx, args)
		return true, false
	case "/skills":
		b.handleSkills(args)
		return true, false
	case "/mode":
		b.handleMode(args)
		return true, false
	case "/lessons":
		b.handleLessons(args)
		return true, false
	case "/rag":
		b.handleRAG(ctx, args)
		return true, false
	case "/cache":
		b.handleCache(args)
		return true, false
	case "/undo":
		b.handleUndo()
		return true, false
	case "/rewind":
		b.handleRewind(args)
		return true, false
	case "/audit":
		b.handleAudit(args)
		return true, false
	case "/steps":
		b.handleSteps()
		return true, false
	case "/tasks":
		b.handleTasks(args)
		return true, false
	case "/prompt":
		b.handlePrompt(args)
		return true, false
	case "/attach":
		b.handleAttach(args)
		return true, false
	case "/copy":
		b.handleCopy(ctx)
		return true, false
	case "/export":
		b.handleExport(args)
		return true, false
	case "/clear":
		b.handleClear()
		return true, false
	case "/init":
		b.handleInit()
		return true, false
	case "/queue":
		b.handleQueue(args)
		return true, false
	case "/version":
		fmt.Fprintf(b.out, "flintway %s\n", b.ver)
		return true, false
	default:
		fmt.Fprintf(b.out, "未知命令: %s （输入 /help 查看命令列表）\n", cmd)
		return true, false
	}
}

// printHelp 打印命令帮助。

// Compile-time interface check.
var _ = tool.Tool(nil)
