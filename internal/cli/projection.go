package cli

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/flint-way/core/agent"
	"github.com/flint-way/core/presenter"
)

// projection 是 cli 侧的 presenter 投影消费状态：core 产生端
// （agent.EnablePresenter）把审批/排队/打断/步骤/错误归约成
// presenter.TurnView 并经 SubscribePresenter 广播增量，cli 只
// 保存最新视图并决定哪些变化值得在终端出声（去重签名），
// 渲染全部走 projection_render.go 的纯函数读投影。
//
// 假设（与 core 产生端对接面）：
//   - 工具/计划审批在交互回调阻塞前已由 core 钩子入投影，
//     回调返回后由 core 钩子落结局；cli 只读投影渲染 Y/N。
//     回调被直接调用（无 core 钩子）时 cli 自行补入/收口，
//     保证投影完整，见 ensureApproval。
//   - 工具参数/计划全文不进投影（引用制 + 截断预览），终端
//     审批渲染时由回调持有原文传入。
//   - 流式 token/reasoning delta 是热路径，永不进投影；
//     思考折叠态在开轮时按 -show-reasoning 同步一次。
type projection struct {
	mu      sync.Mutex
	view    presenter.TurnView
	hasView bool

	turnID          string
	lastRunSig      string
	lastQueueLen    int
	lastPreemptKey  string
	lastDeferredKey string
	idSeq           int64
}

func newProjection() *projection {
	return &projection{view: presenter.NewTurnView("", "")}
}

func (p *projection) snapshot() presenter.TurnView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.view.Clone()
}

func (p *projection) nextID(prefix string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.idSeq++
	return fmt.Sprintf("%s-%d", prefix, p.idSeq)
}

// printDecisions 是一次投影更新后终端应出声的行类别。
type printDecisions struct {
	run      bool
	queue    bool
	preempt  bool
	deferred bool
}

// observe 记录最新视图并按变化签名决定打印什么：运行态
// 签名变化、排队数增加、新的打断、新的 deferred 出口才
// 出声，同一状态的重复 Patch 不刷屏。
func (p *projection) observe(view presenter.TurnView) printDecisions {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.view = view.Clone()
	p.hasView = true

	var d printDecisions
	if view.TurnID != p.turnID {
		// 新一轮：重置签名，排队数以跨轮携带后的视图为基线，
		// 不把回放的旧队列当新入队刷一行。
		p.turnID = view.TurnID
		p.lastRunSig = ""
		p.lastQueueLen = queueLen(view)
		p.lastPreemptKey = ""
		p.lastDeferredKey = ""
	}
	if view.Preempt != nil {
		key := fmt.Sprintf("%d|%d|%s", view.Preempt.At.UnixNano(), view.Preempt.Step,
			strings.Join(view.Preempt.ConsumedIDs, ","))
		if key != p.lastPreemptKey {
			p.lastPreemptKey = key
			d.preempt = true
		}
	}
	if deferred := view.DeferredQueue(); len(deferred) > 0 {
		ids := make([]string, 0, len(deferred))
		for _, q := range deferred {
			ids = append(ids, q.ID)
		}
		key := view.TurnID + "|" + strings.Join(ids, ",")
		if key != p.lastDeferredKey {
			p.lastDeferredKey = key
			d.deferred = true
		}
	}
	if n := queueLen(view); n > p.lastQueueLen {
		d.queue = true
	}
	p.lastQueueLen = queueLen(view)

	runSig := fmt.Sprintf("%s|%d|%d|%d", view.Phase, view.Step, view.MaxStep, queueLen(view))
	if runSig != p.lastRunSig {
		p.lastRunSig = runSig
		if view.Phase != "" && view.Phase != presenter.PhaseIdle {
			d.run = true
		}
	}
	return d
}

// pendingApproval 在投影里找与本次回调对应的待处理审批：
// 先按 ID 精确匹配，再按类型+工具名取队首。
func pendingApproval(view presenter.TurnView, kind presenter.ApprovalKind, id, toolName string) (presenter.PendingApproval, bool) {
	for _, item := range view.PendingApprovals() {
		if id != "" && item.ID == id {
			return item, true
		}
	}
	for _, item := range view.PendingApprovals() {
		if item.Kind == kind && (kind == presenter.ApprovalPlan || item.ToolName == toolName) {
			return item, true
		}
	}
	return presenter.PendingApproval{}, false
}

// activeErrorCard 取投影里最近一张活跃错误卡（core 轮次
// 出口钩子产生）。
func activeErrorCard(view presenter.TurnView) (presenter.ErrorCard, bool) {
	for i := len(view.Errors) - 1; i >= 0; i-- {
		if view.Errors[i].Status == presenter.ErrorActive {
			return view.Errors[i], true
		}
	}
	return presenter.ErrorCard{}, false
}

// errorCardFor 在投影无错误卡时（失败发生在开轮前等）本地
// 构造一张：分类/人话标题/原始细节优先取 core ModelError。
func errorCardFor(err error) presenter.ErrorCard {
	card := presenter.ErrorCard{
		Category:  presenter.ErrCatInternal,
		Title:     "运行失败",
		DetailRef: presenter.Ref{Kind: presenter.RefErrorRaw, Preview: err.Error()},
		Retryable: true,
		Status:    presenter.ErrorActive,
	}
	var modelErr *agent.ModelError
	if errors.As(err, &modelErr) && modelErr != nil {
		card.Category = presenter.ErrorCategory(modelErr.Category)
		card.Title = modelErr.Message
		card.StatusCode = modelErr.StatusCode
		card.Retryable = modelErr.Retryable
		if modelErr.Detail != "" {
			card.DetailRef.Preview = modelErr.Detail
		}
	}
	card.Suggestion = errorSuggestion(card.Category)
	return card
}

func errorSuggestion(cat presenter.ErrorCategory) string {
	switch cat {
	case presenter.ErrCatConnection, presenter.ErrCatTimeout, presenter.ErrCatServer:
		return "检查网络或稍后重试；持续失败可换一个模型端点。"
	case presenter.ErrCatAuth:
		return "检查 API Key 是否有效、是否已过期。"
	case presenter.ErrCatForbidden:
		return "当前账号或地区无权访问该模型，换模型或检查账号权限。"
	case presenter.ErrCatQuota, presenter.ErrCatRateLimit:
		return "额度不足或触发限流，稍后再试或换一个模型。"
	case presenter.ErrCatNotFound:
		return "检查模型名与接口地址配置。"
	case presenter.ErrCatBadRequest:
		return "请求参数不被支持，检查附件格式或换一个模型。"
	case presenter.ErrCatEmptyResponse, presenter.ErrCatTruncated:
		return "模型没有返回完整内容，直接重试一次。"
	default:
		return "可以直接重试；持续失败请查看原始错误。"
	}
}

// stepsFallbackView 在投影无步骤时（桥接启用前/恢复会话
// 带入的清单）用 core 当前步骤构造等价视图供渲染。
func stepsFallbackView(steps []agent.TaskStep) presenter.TurnView {
	view := presenter.NewTurnView("", "")
	for i, s := range steps {
		view.Steps = append(view.Steps, presenter.StepNode{
			ID:     fmt.Sprintf("step-%d", i),
			Title:  s.Title,
			Status: stepStatus(s.Status),
		})
	}
	return view
}

func stepStatus(s string) presenter.StepStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "done", "completed", "complete":
		return presenter.StepDone
	case "in_progress", "running":
		return presenter.StepInProgress
	case "failed", "error":
		return presenter.StepFailed
	case "skipped":
		return presenter.StepSkipped
	default:
		return presenter.StepPending
	}
}

// capReason 截断投影里记录的结局原因（原文仍由调用方
// 返回 core，投影只留速览长度）。
func capReason(s string) string {
	const maxRunes = 280
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}
