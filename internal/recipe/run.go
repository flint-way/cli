package recipe

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Executor 是把一条指令交给 agent 执行的回调（cli 侧接 Bridge）。
// 对接点：core E1 引擎就绪后，改为调用 core 的配方运行接口，由 core
// 统一做工具白名单的硬过滤与审计；在此之前白名单以指令约束形式下发，
// 只读 scope 由 cli 强制设置权限模式兜底（见 EffectiveReadOnly）。
type Executor func(ctx context.Context, prompt string) (answer string, err error)

// Engine 是配方执行引擎接口，预留给 core E1 引擎实现。
type Engine interface {
	Run(ctx context.Context, r *Recipe, opts RunOptions) (*Result, error)
}

// RunOptions 是单次手动运行的选项。
type RunOptions struct {
	// AllowWrite 是用户在命令行显式放行写入。权限取交集、禁止提权：
	// 配方声明 readonly=false 本身不生效，必须同时有用户放行。
	AllowWrite bool
	// DryRun 只校验并生成执行计划，不调用模型。
	DryRun bool
}

// EffectiveReadOnly 计算本次运行实际生效的只读 scope。
func EffectiveReadOnly(r *Recipe, opts RunOptions) bool {
	return r.IsReadOnly() || !opts.AllowWrite
}

// Result 是一次配方运行的结果（-json 输出同构）。
type Result struct {
	OK         bool     `json:"ok"`
	Name       string   `json:"name"`
	ReadOnly   bool     `json:"readonly"`
	Tools      []string `json:"tools,omitempty"`
	DryRun     bool     `json:"dry_run,omitempty"`
	Answer     string   `json:"answer,omitempty"`
	Notes      []string `json:"notes,omitempty"`
	Error      string   `json:"error,omitempty"`
	DurationMs int64    `json:"duration_ms"`
}

// LocalEngine 是 core E1 引擎就绪前的 cli 本地执行骨架。
type LocalEngine struct{ Exec Executor }

var _ Engine = LocalEngine{}

// Plan 生成执行计划说明（dry-run 与运行前展示共用）。
func Plan(r *Recipe, opts RunOptions) []string {
	ro := EffectiveReadOnly(r, opts)
	lines := []string{
		fmt.Sprintf("配方: %s", r.Name),
		fmt.Sprintf("触发: manual（cli 手动运行，无后台主动）"),
	}
	if ro {
		lines = append(lines, "权限: 只读（readonly scope）")
	} else {
		lines = append(lines, "权限: 可写（配方声明 + 用户显式放行）")
	}
	if len(r.Tools) > 0 {
		lines = append(lines, "工具白名单: "+strings.Join(r.Tools, ", "))
	} else {
		lines = append(lines, "工具白名单: 未声明（不额外收窄，仍受权限 scope 约束）")
	}
	if r.Notify != nil {
		lines = append(lines, "notify: 已降级为本地结果输出，不外发（阶段3 前）")
	}
	return lines
}

// BuildPrompt 组装下发给 agent 的指令：约束头 + 渲染后的配方指令。
func BuildPrompt(r *Recipe, opts RunOptions) string {
	var b strings.Builder
	b.WriteString("[E1 配方手动运行] 你正在执行一份声明式自动化配方，严格按指令完成，不要扩展范围。\n")
	if EffectiveReadOnly(r, opts) {
		b.WriteString("权限约束: 只读。不得写入、修改、删除任何文件，不得执行有副作用的命令；需要写操作时停下来说明。\n")
	}
	if len(r.Tools) > 0 {
		b.WriteString("工具白名单: 仅可使用以下工具: " + strings.Join(r.Tools, ", ") + "。白名单外工具一律不用。\n")
	}
	b.WriteString("\n指令:\n")
	b.WriteString(r.RenderInstruction())
	return b.String()
}

// Run 校验后执行配方。校验失败或执行失败都收进 Result.Error，不静默。
func (e LocalEngine) Run(ctx context.Context, r *Recipe, opts RunOptions) (*Result, error) {
	start := time.Now()
	res := &Result{Name: r.Name, ReadOnly: EffectiveReadOnly(r, opts), Tools: r.Tools, DryRun: opts.DryRun}
	defer func() { res.DurationMs = time.Since(start).Milliseconds() }()
	if err := r.Validate(); err != nil {
		res.Error = err.Error()
		return res, err
	}
	if r.Notify != nil {
		res.Notes = append(res.Notes, "notify 已降级为本地结果输出，未外发")
	}
	if !r.IsReadOnly() && !opts.AllowWrite {
		res.Notes = append(res.Notes, "配方声明可写，但用户未显式放行，本次仍按只读运行（禁止配方自提权）")
	}
	if opts.DryRun {
		res.OK = true
		res.Answer = strings.Join(append(Plan(r, opts), "", "指令:", r.RenderInstruction()), "\n")
		return res, nil
	}
	if e.Exec == nil {
		err := fmt.Errorf("配方执行器未接通（core E1 引擎对接点）")
		res.Error = err.Error()
		return res, err
	}
	answer, err := e.Exec(ctx, BuildPrompt(r, opts))
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	res.OK = true
	res.Answer = answer
	return res, nil
}
