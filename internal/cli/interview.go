package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flint-way/core/interview"
	"github.com/flint-way/core/provider"
	"github.com/flint-way/core/types"
)

// 反问式人格终端版：接 core/interview 状态机，逐题呈现、编号选项、
// 自由补充、「直接做」逃生口，问完输出需求单+实施计划，确认后执行。
// 仅交互模式触发；-p 非交互不走反问。

type interviewCompleter interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

type agentCompleter struct{ b *Bridge }

func (c agentCompleter) Complete(ctx context.Context, system, user string) (string, error) {
	ag := c.b.ag
	if ag == nil || strings.TrimSpace(ag.BaseUrl) == "" || strings.TrimSpace(ag.Model) == "" {
		return "", errors.New("未配置模型（Base URL / Model）")
	}
	base := strings.TrimRight(strings.TrimSpace(ag.BaseUrl), "/")
	if !strings.HasSuffix(strings.ToLower(base), "/v1") && !strings.HasSuffix(strings.ToLower(base), "/chat/completions") {
		base += "/v1"
	}
	prov := provider.NewOpenAI(provider.OpenAIConfig{BaseURL: base, APIKey: ag.ApiKey})
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	resp, err := prov.Complete(ctx, &provider.Request{
		Model:             ag.Model,
		SystemBlocks:      []provider.SystemBlock{{Text: system}},
		Messages:          []types.Message{{Role: "user", Message: user}},
		HistoryCacheIndex: -1, // 单轮补全无滚动缓存断点（零值 0 会打在首条消息）
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.Message.Message), nil
}

const decomposePrompt = `你是一个需求摸底助手。用户给出一个模糊目标，你要拆出真正影响结果的关键决策点，逐个向用户确认。
只输出 JSON，不要任何解释文字，格式：
{"points":[{"id":"英文小写下划线id","question":"问题","why":"为什么要问（一句话）","importance":10,"options":[{"id":"选项id","label":"选项文案","description":"选它意味着什么（通俗话）"}],"terms":{"术语":"通俗解释"},"default":"默认选项id"}]}
要求：3-6 个决策点，按重要性从高到低；每个问题 2-5 个选项；面向不熟悉该领域的用户，术语附通俗解释；default 必须是某个选项的 id。`

const planPrompt = `你是一个实施计划助手。根据需求单生成结构化实施计划，只输出 JSON，不要任何解释文字，格式：
{"goal":"目标","in_scope":["要做的事"],"out_of_scope":["明确不做的事"],"steps":[{"title":"步骤标题","detail":"怎么做","acceptance":"这一步怎么验收"}],"tradeoffs":["取舍说明"],"acceptance":["整体验收方式"],"risks":["风险"]}
要求：步骤 3-8 步、按执行顺序、每步可独立验收；默认值假设的决策要在 risks 里提示。`

func extractJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	start := strings.IndexAny(raw, "{[")
	if start < 0 {
		return ""
	}
	open, closeCh := raw[start], byte('}')
	if open == '[' {
		closeCh = ']'
	}
	depth, inStr, esc := 0, false, false
	for i := start; i < len(raw); i++ {
		ch := raw[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case ch == '\\':
				esc = true
			case ch == '"':
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case open:
			depth++
		case closeCh:
			depth--
			if depth == 0 {
				return raw[start : i+1]
			}
		}
	}
	return ""
}

func parseDecisionPoints(raw string) ([]interview.DecisionPoint, error) {
	raw = extractJSON(raw)
	if raw == "" {
		return nil, errors.New("模型输出中没有 JSON")
	}
	type optJSON struct {
		ID          string `json:"id"`
		Label       string `json:"label"`
		Description string `json:"description"`
		Explanation string `json:"explanation"`
	}
	type pointJSON struct {
		ID         string            `json:"id"`
		Question   string            `json:"question"`
		Why        string            `json:"why"`
		Importance int               `json:"importance"`
		Options    []optJSON         `json:"options"`
		Terms      map[string]string `json:"terms"`
		Default    string            `json:"default"`
	}
	var points []pointJSON
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &points); err != nil {
			return nil, err
		}
	} else {
		var wrap struct {
			Points    []pointJSON `json:"points"`
			Decisions []pointJSON `json:"decisions"`
		}
		if err := json.Unmarshal([]byte(raw), &wrap); err != nil {
			return nil, err
		}
		points = wrap.Points
		if len(points) == 0 {
			points = wrap.Decisions
		}
	}
	seen := map[string]bool{}
	var result []interview.DecisionPoint
	for _, p := range points {
		id, q := strings.TrimSpace(p.ID), strings.TrimSpace(p.Question)
		if id == "" || q == "" || seen[id] {
			continue
		}
		seen[id] = true
		dp := interview.DecisionPoint{ID: id, Question: q, Why: strings.TrimSpace(p.Why),
			Importance: p.Importance, Terms: p.Terms, Default: strings.TrimSpace(p.Default)}
		for _, o := range p.Options {
			if strings.TrimSpace(o.ID) == "" || strings.TrimSpace(o.Label) == "" {
				continue
			}
			expl := strings.TrimSpace(o.Description)
			if expl == "" {
				expl = strings.TrimSpace(o.Explanation)
			}
			dp.Options = append(dp.Options, interview.Option{ID: strings.TrimSpace(o.ID), Label: strings.TrimSpace(o.Label), Explanation: expl})
			if len(dp.Options) >= 5 {
				break
			}
		}
		if dp.Default == "" && len(dp.Options) > 0 {
			dp.Default = dp.Options[0].ID
		}
		result = append(result, dp)
		if len(result) >= 8 {
			break
		}
	}
	if len(result) == 0 {
		return nil, errors.New("模型未产出有效决策点")
	}
	return result, nil
}

func fallbackDecisionPoints(goal string) []interview.DecisionPoint {
	return []interview.DecisionPoint{
		{ID: "scope", Question: fmt.Sprintf("「%s」这次想做到什么范围？", goal),
			Why: "范围决定工作量和交付形态，先定边界避免做过头或不够用", Importance: 40,
			Options: []interview.Option{
				{ID: "mvp", Label: "先做最小可用版", Explanation: "只做核心功能，尽快看到能用的结果"},
				{ID: "full", Label: "一次做完整", Explanation: "把想到的功能都做齐，周期更长"},
				{ID: "prototype", Label: "先出方案/原型确认", Explanation: "先产出方案，你认可后再正式动手"},
			},
			Terms: map[string]string{"最小可用版": "只包含最核心功能、能实际使用的第一版"}, Default: "mvp"},
		{ID: "audience", Question: "这个成果主要是给谁用/看？",
			Why: "使用对象决定表达方式和细节取舍", Importance: 30,
			Options: []interview.Option{
				{ID: "self", Label: "我自己用", Explanation: "按你的习惯来"},
				{ID: "team", Label: "团队/同事", Explanation: "考虑协作规范与可读性"},
				{ID: "public", Label: "对外公开", Explanation: "考虑完整性与观感"},
			}, Default: "self"},
		{ID: "constraints", Question: "有没有必须遵守的约束？（时间、预算、已有工具/格式等）",
			Why: "约束会直接排除一部分做法，提前知道能少走弯路", Importance: 20,
			Options: []interview.Option{
				{ID: "none", Label: "没有硬约束", Explanation: "按效果最优的方式来"},
				{ID: "fast", Label: "越快越好", Explanation: "优先速度，接受细节粗糙"},
				{ID: "existing", Label: "要贴合现有工具/格式", Explanation: "沿用已有工具链或风格规范"},
			}, Default: "none"},
		{ID: "acceptance", Question: "做到什么程度你会觉得「可以了」？",
			Why: "验收标准决定什么时候停、验证到多细", Importance: 10,
			Options: []interview.Option{
				{ID: "usable", Label: "能用就行", Explanation: "核心路径跑通即可"},
				{ID: "verified", Label: "验证通过", Explanation: "测试/检查全部通过才算完"},
				{ID: "polished", Label: "打磨到位", Explanation: "细节、文档、观感都处理好"},
			}, Default: "verified"},
	}
}

// interviewPlanner 组装 Planner：模型拆解/计划，失败时兜底（degraded 提示）。
func (b *Bridge) interviewPlanner(feedback *string) interview.Planner {
	comp := b.interviewCompleter
	if comp == nil {
		comp = agentCompleter{b: b}
	}
	return interview.PlannerFuncs{
		OnDecompose: func(ctx context.Context, goal string) ([]interview.DecisionPoint, error) {
			out, err := comp.Complete(ctx, decomposePrompt, "目标："+goal)
			if err == nil {
				var pts []interview.DecisionPoint
				if pts, err = parseDecisionPoints(out); err == nil {
					return pts, nil
				}
			}
			fmt.Fprintf(b.out, "[反问] 模型拆解不可用（%v），改用通用决策点继续。\n", err)
			return fallbackDecisionPoints(goal), nil
		},
		OnMakePlan: func(ctx context.Context, sheet *interview.RequirementSheet) (*interview.Plan, error) {
			user := sheet.Markdown()
			if feedback != nil && strings.TrimSpace(*feedback) != "" {
				user += "\n用户对上一版计划的反馈（请据此调整）：" + strings.TrimSpace(*feedback)
			}
			out, err := comp.Complete(ctx, planPrompt, user)
			if err != nil {
				return interview.DefaultPlan(sheet), nil
			}
			raw := extractJSON(out)
			var plan interview.Plan
			if raw == "" || json.Unmarshal([]byte(raw), &plan) != nil || len(plan.Steps) == 0 {
				return interview.DefaultPlan(sheet), nil
			}
			if strings.TrimSpace(plan.Goal) == "" {
				plan.Goal = sheet.Goal
			}
			return &plan, nil
		},
	}
}

func isEscapeInput(s string) bool {
	switch strings.TrimSpace(strings.ToLower(s)) {
	case "直接做", "别问了", "直接做，别问了", "!go", "justdoit", "just do it":
		return true
	}
	return false
}

// RunInterview 执行一次终端反问：逐题确认 → 需求单+计划 → 确认后交给执行。
func (b *Bridge) RunInterview(ctx context.Context, goal string) error {
	goal = strings.TrimSpace(goal)
	if goal == "" {
		return errors.New("用法: /interview <目标>")
	}
	feedback := ""
	sess := interview.NewSession(fmt.Sprintf("cli-%d", time.Now().Unix()), goal, nil,
		interview.Config{Planner: b.interviewPlanner(&feedback), MaxQuestions: 8})
	fmt.Fprintf(b.out, "\n[反问] 先问清再做：%s\n（输入编号选选项，直接打字自由补充，回车用默认，输入「直接做」跳过追问）\n", goal)
	if err := sess.Start(ctx); err != nil {
		return err
	}
	for {
		q, err := sess.Next(ctx)
		if err != nil {
			return err
		}
		if q == nil {
			break
		}
		d := q.Decision
		fmt.Fprintf(b.out, "\n[问题 %d/%d] %s\n", q.Index, q.Total, d.Question)
		if d.Why != "" {
			fmt.Fprintf(b.out, "  为什么问：%s\n", d.Why)
		}
		for term, expl := range d.Terms {
			fmt.Fprintf(b.out, "  「%s」：%s\n", term, expl)
		}
		for i, o := range d.Options {
			mark := ""
			if o.ID == d.Default {
				mark = "（默认）"
			}
			fmt.Fprintf(b.out, "  %d) %s%s", i+1, o.Label, mark)
			if o.Explanation != "" {
				fmt.Fprintf(b.out, " — %s", o.Explanation)
			}
			fmt.Fprintln(b.out)
		}
		line, err := b.readInteractiveLine("> ")
		if err != nil && strings.TrimSpace(line) == "" {
			sess.Abort()
			return err
		}
		line = strings.TrimSpace(line)
		if isEscapeInput(line) {
			if err := sess.JustDoIt(ctx); err != nil {
				return err
			}
			break
		}
		value := line
		if value == "" {
			value = d.Default
		} else if idx, err := strconv.Atoi(value); err == nil && idx >= 1 && idx <= len(d.Options) {
			value = d.Options[idx-1].ID
		}
		if err := sess.Answer(value); err != nil {
			return err
		}
	}
	// 计划确认（可反馈重规划）
	for {
		if sess.Sheet != nil {
			fmt.Fprintf(b.out, "\n%s", sess.Sheet.Markdown())
		}
		if sess.Plan != nil {
			fmt.Fprintf(b.out, "\n%s", sess.Plan.Markdown())
		}
		line, _ := b.readInteractiveLine("\n[y] 确认并执行 / [N] 放弃 / 直接输入修改意见重规划: ")
		raw := strings.TrimSpace(line)
		switch strings.ToLower(raw) {
		case "y", "yes", "":
			if err := sess.ConfirmPlan(); err != nil {
				return err
			}
			prompt := fmt.Sprintf("目标：%s\n\n%s\n%s\n请按以上需求单与实施计划执行。", goal, sess.Sheet.Markdown(), sess.Plan.Markdown())
			if b.interviewExecute != nil {
				return b.interviewExecute(ctx, prompt)
			}
			return b.SendMessage(ctx, prompt)
		case "n", "no":
			sess.Abort()
			fmt.Fprintln(b.out, "[反问] 已放弃，未执行。")
			return nil
		default:
			feedback = raw
			if err := sess.RejectPlan(ctx, raw, true); err != nil {
				return err
			}
		}
	}
}

func (b *Bridge) handleInterview(ctx context.Context, args []string) {
	if b.NonInteractive {
		fmt.Fprintln(b.out, "[反问] 非交互模式不触发反问。")
		return
	}
	if err := b.RunInterview(ctx, strings.Join(args, " ")); err != nil {
		fmt.Fprintf(b.out, "[反问] %v\n", err)
	}
}
