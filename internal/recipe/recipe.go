// Package recipe 实现 E1 声明式自动化配方的 cli 侧解析与校验。
//
// 定位（架构 v4 阶段2）：cli 只手动运行配方，无后台主动（无 cron/webhook
// 触发）；只读为默认 scope，配方自身不能提权。core 的 E1 引擎由并行任务
// 开发中，本包先落地格式与校验，执行经 Engine 接口对接（见 run.go）。
//
// 格式天花板：触发器 + 静态参数绑定 + 受限指令 + 工具白名单。禁止表达式
// 求值：指令里只允许 {{param}} 形式的静态参数占位，不支持函数/运算/分支。
package recipe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
)

// SchemaVersion 是当前支持的配方格式版本。
const SchemaVersion = 1

const (
	maxFileBytes       = 256 * 1024
	maxNameRunes       = 64
	maxDescRunes       = 500
	maxInstructionRune = 8000
	maxTools           = 64
	maxParams          = 32
	maxParamValueRunes = 2000
)

// Trigger 描述配方触发方式。cli 仅支持 manual。
type Trigger struct {
	Type string `json:"type"`
}

// Notify 是预留占位（阶段3 模板外发）。当前执行时降级为本地结果输出，
// 不外发任何内容；字段先入 Schema，避免日后改格式破坏已导入配方。
type Notify struct {
	Channel string `json:"channel,omitempty"` // 仅接受 "" 或 "bell"（降级草稿）
}

// Recipe 是一份 E1 声明式配方。
type Recipe struct {
	Version     int               `json:"version"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Trigger     Trigger           `json:"trigger"`
	Instruction string            `json:"instruction"`
	Tools       []string          `json:"tools,omitempty"`    // 工具白名单；空=不额外收窄（仍受只读 scope 约束）
	Params      map[string]string `json:"params,omitempty"`   // 静态参数绑定，指令中以 {{key}} 引用
	ReadOnly    *bool             `json:"readonly,omitempty"` // nil=默认 true；false 也不单独生效，需用户显式放行
	Notify      *Notify           `json:"notify,omitempty"`
}

// IsReadOnly 返回配方声明的只读意图（默认 true）。
func (r *Recipe) IsReadOnly() bool { return r.ReadOnly == nil || *r.ReadOnly }

var (
	toolNameRe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.\-]{0,63}$`)
	paramKeyRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,31}$`)
	placeholder = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
)

// LoadFile 读取并校验配方文件。
func LoadFile(path string) (*Recipe, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("读取配方失败: %w", err)
	}
	defer f.Close()
	return Parse(f)
}

// Parse 严格解析（未知字段报错，防拼写错误静默失效）并校验。
func Parse(rd io.Reader) (*Recipe, error) {
	raw, err := io.ReadAll(io.LimitReader(rd, maxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取配方失败: %w", err)
	}
	if len(raw) > maxFileBytes {
		return nil, fmt.Errorf("配方文件过大（上限 %d 字节）", maxFileBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var r Recipe
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("配方 JSON 无效: %w", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("配方 JSON 无效: 文件含多余内容")
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

// Validate 校验配方语义。所有错误都是人话，可直接展示给用户。
func (r *Recipe) Validate() error {
	if r.Version != SchemaVersion {
		return fmt.Errorf("配方 version=%d 不受支持（当前仅支持 %d）", r.Version, SchemaVersion)
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("配方缺少 name")
	}
	if len([]rune(r.Name)) > maxNameRunes {
		return fmt.Errorf("配方 name 过长（上限 %d 字）", maxNameRunes)
	}
	if len([]rune(r.Description)) > maxDescRunes {
		return fmt.Errorf("配方 description 过长（上限 %d 字）", maxDescRunes)
	}
	switch r.Trigger.Type {
	case "manual", "":
		// cli 手动运行；空按 manual 处理。
	default:
		return fmt.Errorf("触发器 %q 不受 cli 支持：cli 无后台主动，仅可手动运行（manual）；定时/事件触发请在桌面端配置", r.Trigger.Type)
	}
	if strings.TrimSpace(r.Instruction) == "" {
		return fmt.Errorf("配方缺少 instruction（受限指令）")
	}
	if len([]rune(r.Instruction)) > maxInstructionRune {
		return fmt.Errorf("配方 instruction 过长（上限 %d 字）", maxInstructionRune)
	}
	if len(r.Tools) > maxTools {
		return fmt.Errorf("工具白名单过长（上限 %d 个）", maxTools)
	}
	seen := map[string]bool{}
	for _, t := range r.Tools {
		if !toolNameRe.MatchString(t) {
			return fmt.Errorf("工具名 %q 无效（仅允许字母/数字/下划线/点/连字符）", t)
		}
		if seen[t] {
			return fmt.Errorf("工具白名单重复: %s", t)
		}
		seen[t] = true
	}
	if len(r.Params) > maxParams {
		return fmt.Errorf("params 过多（上限 %d 个）", maxParams)
	}
	for k, v := range r.Params {
		if !paramKeyRe.MatchString(k) {
			return fmt.Errorf("参数名 %q 无效（仅允许字母/下划线开头）", k)
		}
		if len([]rune(v)) > maxParamValueRunes {
			return fmt.Errorf("参数 %s 的值过长（上限 %d 字）", k, maxParamValueRunes)
		}
	}
	// 占位符只能引用已声明参数，且必须是裸参数名（禁表达式）。
	for _, m := range placeholder.FindAllStringSubmatch(r.Instruction, -1) {
		key := strings.TrimSpace(m[1])
		if !paramKeyRe.MatchString(key) {
			return fmt.Errorf("指令占位符 {{%s}} 无效：E1 不支持表达式，仅允许 {{参数名}} 静态绑定", m[1])
		}
		if _, ok := r.Params[key]; !ok {
			return fmt.Errorf("指令引用了未声明的参数 {{%s}}，请在 params 中声明", key)
		}
	}
	if strings.Contains(r.Instruction, "{{") && placeholder.FindString(r.Instruction) == "" {
		return fmt.Errorf("指令含未闭合的 {{ 占位符")
	}
	if r.Notify != nil && r.Notify.Channel != "" && r.Notify.Channel != "bell" {
		return fmt.Errorf("notify.channel=%q 暂不支持（外发在阶段3，当前仅 bell 草稿降级）", r.Notify.Channel)
	}
	return nil
}

// RenderInstruction 做静态参数替换，得到最终指令文本。
func (r *Recipe) RenderInstruction() string {
	return placeholder.ReplaceAllStringFunc(r.Instruction, func(m string) string {
		key := strings.TrimSpace(placeholder.FindStringSubmatch(m)[1])
		return r.Params[key]
	})
}

// SortedParamKeys 返回排序后的参数名（输出稳定）。
func (r *Recipe) SortedParamKeys() []string {
	keys := make([]string, 0, len(r.Params))
	for k := range r.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
