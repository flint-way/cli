package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/flint-way/core/agent"
)

func TestFormatDiffANSI(t *testing.T) {
	diff := "--- a/main.go\n+++ b/main.go\n@@ -1,2 +1,2 @@\n-old\n+new"
	colored := FormatDiffANSI(diff, false)
	if !strings.Contains(colored, "\x1b[32m+new\x1b[0m") || !strings.Contains(colored, "\x1b[31m-old\x1b[0m") || !strings.Contains(colored, "\x1b[36m@@ -1,2 +1,2 @@\x1b[0m") {
		t.Fatalf("expected ANSI colors in diff, got %q", colored)
	}
	if plain := FormatDiffANSI(diff, true); plain != diff {
		t.Fatalf("plain mode should not modify diff")
	}
	if normal := FormatDiffANSI("plain text without diff", false); normal != "plain text without diff" {
		t.Fatalf("non-diff text should remain unchanged")
	}
}

func TestCompletionScript(t *testing.T) {
	for _, sh := range []string{"bash", "zsh", "fish", "pwsh"} {
		out, err := CompletionScript(sh)
		if err != nil || !strings.Contains(out, "flintway") {
			t.Fatalf("CompletionScript(%q) failed: err=%v out=%q", sh, err, out)
		}
	}
	if _, err := CompletionScript("unknown_sh"); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
}

func TestNewCompleterSlashAndAtFile(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0644)
	_ = os.MkdirAll(filepath.Join(dir, "internal"), 0755)
	_ = os.WriteFile(filepath.Join(dir, "internal", "app.go"), []byte("package internal"), 0644)

	comp := NewCompleter(dir)
	matches, off := comp.Do([]rune("/mas"), 4)
	if off != 4 || len(matches) != 1 || string(matches[0]) != "ter" {
		t.Fatalf("unexpected slash completion: matches=%v off=%d", matches, off)
	}

	fMatches, fOff := comp.Do([]rune("check @int"), 10)
	if fOff != 3 || len(fMatches) != 1 || string(fMatches[0]) != "ernal/app.go" {
		t.Fatalf("unexpected @file completion: matches=%v off=%d", fMatches, fOff)
	}
}

func TestSendMessageCaptureQuietJSONAndMasterSlashCommand(t *testing.T) {
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"ci-json-ok\"},\"finish_reason\":\"stop\"}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer llmSrv.Close()

	ag := agent.NewAgent()
	ag.BaseUrl = llmSrv.URL
	ag.ApiKey = "test-key"
	ag.Model = "test-model"
	ag.DisableTrace = true
	defer ag.Close()

	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	b.Quiet = true

	res := b.SendMessageCapture(context.Background(), "run ci check")
	if !res.OK || res.Answer != "ci-json-ok" {
		t.Fatalf("unexpected SendMessageCapture result: %+v", res)
	}
	if out.Len() != 0 {
		t.Fatalf("expected Quiet=true to suppress stdout, got %q", out.String())
	}

	b.Quiet = false
	handled, stop := b.handleCommand(context.Background(), "/master on")
	if !handled || stop || !ag.IsMasterMode() {
		t.Fatalf("expected /master on to enable MasterMode")
	}
	handled, stop = b.handleCommand(context.Background(), "/master off")
	if !handled || stop || ag.IsMasterMode() {
		t.Fatalf("expected /master off to disable MasterMode")
	}
}

func TestPrintReplayCompareTable(t *testing.T) {
	ag := agent.NewAgent()
	ag.DisableTrace = true
	defer ag.Close()

	var out bytes.Buffer
	b := NewWithIO(ag, "test", strings.NewReader(""), &out)
	base := &agent.ReplayResult{Model: "gpt-4o-mini", Steps: 3, Tokens: 1000, CostUSD: 0.001, StopReason: "stop", FilesTouched: []string{"a.go"}}
	variant := &agent.ReplayResult{Model: "claude-sonnet", Steps: 2, Tokens: 800, CostUSD: 0.002, StopReason: "stop", FilesTouched: []string{"a.go"}}
	diff := agent.ReplayDiff{StepsDelta: -1, TokensDelta: -200, CostDelta: 0.001, SameStopReason: true, AnswerSimilarity: 0.92}

	b.printReplayCompareTable(base, variant, diff)
	table := out.String()
	if !strings.Contains(table, "Baseline") || !strings.Contains(table, "Variant") || !strings.Contains(table, "0.92") {
		t.Fatalf("unexpected replay compare table:\n%s", table)
	}
}
