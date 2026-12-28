package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/flint-way/core/agent"
)

type fakeCompleter struct{ calls int }

func (f *fakeCompleter) Complete(_ context.Context, system, _ string) (string, error) {
	f.calls++
	if strings.Contains(system, "需求摸底") {
		return `{"points":[
			{"id":"scope","question":"范围多大？","why":"定边界","importance":20,"options":[{"id":"mvp","label":"最小版","description":"先能用"},{"id":"full","label":"完整版","description":"做齐"}],"terms":{"MVP":"最小可用版"},"default":"mvp"},
			{"id":"audience","question":"给谁用？","why":"定表达","importance":10,"options":[{"id":"self","label":"自己"},{"id":"public","label":"公开"}],"default":"self"}
		]}`, nil
	}
	return `{"goal":"做个工具","in_scope":["核心功能"],"steps":[{"title":"实现","detail":"写代码","acceptance":"能跑"}],"acceptance":["可用"]}`, nil
}

func TestRunInterviewFlow(t *testing.T) {
	ag := agent.NewAgent()
	var out strings.Builder
	b := NewWithIO(ag, "test", strings.NewReader("2\n自己团队用\ny\n"), &out)
	b.Plain = true
	b.interviewCompleter = &fakeCompleter{}
	var executed string
	b.interviewExecute = func(_ context.Context, prompt string) error { executed = prompt; return nil }
	if err := b.RunInterview(context.Background(), "做个工具"); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"[问题 1/2]", "为什么问", "MVP", "2) 完整版", "需求单", "实施计划"} {
		if !strings.Contains(s, want) {
			t.Fatalf("output missing %q:\n%s", want, s)
		}
	}
	if !strings.Contains(executed, "完整版") || !strings.Contains(executed, "自己团队用") {
		t.Fatalf("executed prompt missing answers: %s", executed)
	}
}

func TestRunInterviewEscapeAndAbort(t *testing.T) {
	ag := agent.NewAgent()
	var out strings.Builder
	b := NewWithIO(ag, "test", strings.NewReader("直接做\nn\n"), &out)
	b.Plain = true
	b.interviewCompleter = &fakeCompleter{}
	called := false
	b.interviewExecute = func(_ context.Context, _ string) error { called = true; return nil }
	if err := b.RunInterview(context.Background(), "做个工具"); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("aborted plan must not execute")
	}
	if !strings.Contains(out.String(), "已放弃") {
		t.Fatalf("missing abort notice: %s", out.String())
	}
}
