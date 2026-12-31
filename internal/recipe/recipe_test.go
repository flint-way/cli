package recipe

import (
	"context"
	"strings"
	"testing"
)

const valid = `{
  "version": 1,
  "name": "晨间简报",
  "trigger": {"type": "manual"},
  "instruction": "汇总 {{topic}} 的最新动态，只读不写。",
  "tools": ["web_search", "read_file"],
  "params": {"topic": "flint-way"},
  "notify": {"channel": "bell"}
}`

func TestParseValidAndRender(t *testing.T) {
	r, err := Parse(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	if !r.IsReadOnly() {
		t.Fatal("readonly 应默认 true")
	}
	if got := r.RenderInstruction(); !strings.Contains(got, "flint-way") || strings.Contains(got, "{{") {
		t.Fatalf("渲染错误: %s", got)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string]string{
		"未知字段":     `{"version":1,"name":"x","instruction":"hi","bogus":1}`,
		"版本不支持":    `{"version":2,"name":"x","instruction":"hi"}`,
		"cron触发":   `{"version":1,"name":"x","trigger":{"type":"cron"},"instruction":"hi"}`,
		"缺指令":      `{"version":1,"name":"x"}`,
		"表达式占位":    `{"version":1,"name":"x","instruction":"{{a+b}}","params":{"a":"1"}}`,
		"未声明参数":    `{"version":1,"name":"x","instruction":"{{nope}}"}`,
		"工具重复":     `{"version":1,"name":"x","instruction":"hi","tools":["a","a"]}`,
		"工具名非法":    `{"version":1,"name":"x","instruction":"hi","tools":["rm -rf"]}`,
		"notify外发": `{"version":1,"name":"x","instruction":"hi","notify":{"channel":"email"}}`,
		"尾随内容":     `{"version":1,"name":"x","instruction":"hi"} {}`,
	}
	for name, src := range cases {
		if _, err := Parse(strings.NewReader(src)); err == nil {
			t.Errorf("%s: 应报错", name)
		}
	}
}

func TestEffectiveReadOnlyIntersection(t *testing.T) {
	f := false
	writable := &Recipe{Version: 1, Name: "x", Instruction: "hi", ReadOnly: &f}
	if !EffectiveReadOnly(writable, RunOptions{}) {
		t.Fatal("配方声明可写但用户未放行，应仍只读（禁自提权）")
	}
	if EffectiveReadOnly(writable, RunOptions{AllowWrite: true}) {
		t.Fatal("配方声明可写且用户放行，应可写")
	}
	ro := &Recipe{Version: 1, Name: "x", Instruction: "hi"}
	if !EffectiveReadOnly(ro, RunOptions{AllowWrite: true}) {
		t.Fatal("只读配方不因用户放行变可写（取交集）")
	}
}

func TestRunDryRunAndExec(t *testing.T) {
	r, _ := Parse(strings.NewReader(valid))
	res, err := LocalEngine{}.Run(context.Background(), r, RunOptions{DryRun: true})
	if err != nil || !res.OK || !res.ReadOnly || !strings.Contains(res.Answer, "只读") {
		t.Fatalf("dry-run 错误: %+v %v", res, err)
	}
	var gotPrompt string
	eng := LocalEngine{Exec: func(_ context.Context, p string) (string, error) {
		gotPrompt = p
		return "完成", nil
	}}
	res, err = eng.Run(context.Background(), r, RunOptions{})
	if err != nil || res.Answer != "完成" {
		t.Fatalf("执行错误: %+v %v", res, err)
	}
	for _, want := range []string{"只读", "web_search", "flint-way"} {
		if !strings.Contains(gotPrompt, want) {
			t.Errorf("prompt 缺 %q:\n%s", want, gotPrompt)
		}
	}
	if len(res.Notes) == 0 {
		t.Error("notify 降级应有注记，不静默")
	}
}

func TestRunExecErrorSurfaces(t *testing.T) {
	r, _ := Parse(strings.NewReader(valid))
	eng := LocalEngine{Exec: func(context.Context, string) (string, error) {
		return "", context.DeadlineExceeded
	}}
	res, err := eng.Run(context.Background(), r, RunOptions{})
	if err == nil || res.OK || res.Error == "" {
		t.Fatalf("错误应上抛且写入 Result: %+v %v", res, err)
	}
}
