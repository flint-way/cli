package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/flint-way/cli/internal/cli"
	"github.com/flint-way/cli/internal/recipe"
	"github.com/flint-way/cli/internal/runtime"
	"github.com/flint-way/core/agent"
)

var version = "dev"

type multiStringFlag []string

func (m *multiStringFlag) String() string {
	return strings.Join(*m, ",")
}

func (m *multiStringFlag) Set(val string) error {
	for _, part := range strings.Split(val, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			*m = append(*m, p)
		}
	}
	return nil
}

func readPipedStdin() (string, bool) {
	info, err := os.Stdin.Stat()
	if err != nil || (info.Mode()&os.ModeCharDevice) != 0 {
		return "", false
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 512*1024))
	if err != nil {
		return "", false
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "", false
	}
	return s, true
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)

	var (
		workDir        = flag.String("workdir", "", "工作区目录（默认当前目录）")
		noMemory       = flag.Bool("no-memory", false, "禁用记忆")
		noRAG          = flag.Bool("no-rag", false, "禁用 RAG")
		noMCP          = flag.Bool("no-mcp", false, "禁用 MCP")
		noMulti        = flag.Bool("no-multi", false, "禁用多智能体")
		noShell        = flag.Bool("no-shell", false, "禁用系统 Shell")
		plain          = flag.Bool("plain", false, "关闭 ANSI 颜色与样式")
		jsonOut        = flag.Bool("json", false, "以结构化 JSON 输出执行结果（适用于 CI/管道）")
		streamJSON     = flag.Bool("stream-json", false, "以 NDJSON 实时事件流输出执行过程（需配合 -p 或管道）")
		resume         = flag.Bool("resume", false, "启动时自动恢复最近一次持久化会话")
		sessionFlag    = flag.String("session", "", "启动时恢复指定会话 ID（优先级高于 -resume）")
		timeoutFlag    = flag.Duration("timeout", 10*time.Minute, "单轮推理超时时间（例如 5m、30m）")
		maxStepsFlag   = flag.Int64("max-steps", 0, "非交互模式步数上限（0=不限，弄完才结束；>0 显式设上限）")
		showReasoning  = flag.Bool("show-reasoning", false, "显示模型思考过程原文（默认折叠为 [thinking] 标记）")
		initFlag       = flag.Bool("init", false, "运行项目初始化向导（配置全局 .env 与工作区 verify.json）")
		master         = flag.Bool("master", false, "启用主人模式（运行中支持立即抢占打断）")
		completionFlag = flag.String("completion", "", "输出 Shell 自动补全脚本: bash | zsh | fish | pwsh")
		prompt         = flag.String("p", "", "单次非交互指令（执行完毕后直接退出）")
		interviewFlag  = flag.String("interview", "", "反问式需求摸底目标（交互模式逐题确认后执行，不可与 -p 同用）")
		recipeFlag     = flag.String("recipe", "", "手动运行 E1 声明式配方 JSON 文件（只读默认，无后台主动）")
		recipeWrite    = flag.Bool("recipe-allow-write", false, "放行配方写入（仅当配方声明 readonly=false 时生效，配方不能自提权）")
		recipeDryRun   = flag.Bool("recipe-dry-run", false, "仅校验配方并打印执行计划，不调用模型（需配合 -recipe）")
		modeFlag       = flag.String("mode", "", "初始权限模式: readonly | ask | fast | auto")
		modelFlag      = flag.String("model", "", "覆盖当前推理模型名称")
		version_       = flag.Bool("version", false, "打印版本并退出")
	)
	var attachFlags multiStringFlag
	flag.Var(&attachFlags, "attach", "预挂载文件或图片附件（可重复或逗号分隔）")
	flag.Parse()

	if *version_ {
		fmt.Printf("flintway %s\n", version)
		os.Exit(0)
	}
	if *completionFlag != "" {
		script, err := cli.CompletionScript(*completionFlag)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Print(script)
		os.Exit(0)
	}

	var e1Recipe *recipe.Recipe
	if *recipeDryRun && *recipeFlag == "" {
		fmt.Fprintln(os.Stderr, "参数错误：-recipe-dry-run 需配合 -recipe 使用")
		os.Exit(2)
	}
	if *recipeFlag != "" {
		if *prompt != "" || *interviewFlag != "" || *streamJSON {
			fmt.Fprintln(os.Stderr, "参数冲突：-recipe 不能与 -p/-interview/-stream-json 同用")
			os.Exit(2)
		}
		r, err := recipe.LoadFile(*recipeFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "配方无效: %v\n", err)
			os.Exit(2)
		}
		e1Recipe = r
		if *recipeDryRun {
			res, _ := recipe.LocalEngine{}.Run(context.Background(), r, recipe.RunOptions{AllowWrite: *recipeWrite, DryRun: true})
			if *jsonOut {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(res)
			} else {
				fmt.Println(res.Answer)
				for _, n := range res.Notes {
					fmt.Fprintln(os.Stderr, "注:", n)
				}
			}
			os.Exit(0)
		}
	}

	if *workDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			log.Fatalf("获取当前目录失败: %v", err)
		}
		*workDir = wd
	}

	if *initFlag {
		reader := bufio.NewReader(os.Stdin)
		readLine := func(p string) (string, error) {
			fmt.Print(p)
			return reader.ReadString('\n')
		}
		if err := cli.RunInitWizard(*workDir, readLine, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "初始化失败: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	if *jsonOut && *streamJSON {
		fmt.Fprintln(os.Stderr, "参数冲突：-json 与 -stream-json 不能同时使用")
		os.Exit(2)
	}
	if *jsonOut || *streamJSON {
		log.SetOutput(os.Stderr)
	}

	pipedText, hasPiped := readPipedStdin()
	effectivePrompt := strings.TrimSpace(*prompt)
	if hasPiped {
		if effectivePrompt != "" {
			effectivePrompt = effectivePrompt + "\n\n<stdin>\n" + pipedText + "\n</stdin>"
		} else {
			effectivePrompt = pipedText
		}
	}

	if *interviewFlag != "" && effectivePrompt != "" {
		fmt.Fprintln(os.Stderr, "参数冲突：-interview 是交互流程，不能与 -p/管道同用")
		os.Exit(2)
	}
	if *streamJSON && effectivePrompt == "" {
		fmt.Fprintln(os.Stderr, "参数错误：-stream-json 仅支持配合 -p 或标准输入管道使用")
		os.Exit(2)
	}

	opts := runtime.DefaultOptions()
	opts.WorkDir = *workDir
	opts.EnableMemory = !*noMemory
	opts.EnableRAG = !*noRAG
	opts.EnableMultiAgent = !*noMulti
	opts.EnableMCP = !*noMCP
	opts.AllowShell = !*noShell

	ag, err := runtime.NewAgent(context.Background(), opts)
	if err != nil {
		log.Fatalf("初始化 Agent 失败: %v", err)
	}
	defer func() {
		if err := ag.Close(); err != nil {
			log.Printf("关闭 Agent 失败: %v", err)
		}
	}()

	if *modeFlag != "" {
		if err := ag.SetPermissionMode(*modeFlag); err != nil {
			fmt.Fprintf(os.Stderr, "无效权限模式: %v\n", err)
			os.Exit(2)
		}
	}
	if *modelFlag != "" {
		if err := ag.SetModel(*modelFlag); err != nil {
			log.Fatalf("设置模型失败: %v", err)
		}
	}
	if *master {
		ag.SetMasterMode(true)
	}

	if effectivePrompt != "" {
		cli.ApplyNonInteractiveBudget(ag, *maxStepsFlag, *timeoutFlag)
	}

	b := cli.New(ag, version)
	b.ShowReasoning = *showReasoning
	b.Plain = *plain || *jsonOut || *streamJSON
	b.Quiet = *jsonOut || *streamJSON
	b.Glam = b.Glam && !b.Plain && !b.Quiet
	b.AllowShell = !*noShell
	b.TurnTimeout = *timeoutFlag
	b.StreamJSON = *streamJSON
	b.NonInteractive = effectivePrompt != "" || e1Recipe != nil
	b.MountInteractiveHooks()

	if *sessionFlag != "" {
		if err := ag.SwitchSession(*sessionFlag); err != nil {
			fmt.Fprintf(os.Stderr, "恢复指定会话失败 (%s): %v\n", *sessionFlag, err)
			os.Exit(2)
		}
		if !b.Quiet {
			fmt.Fprintf(os.Stderr, "已恢复会话: %s\n", *sessionFlag)
		}
	} else if *resume {
		if title, ok := b.ResumeLatestSession(); ok && !b.Quiet {
			fmt.Fprintf(os.Stderr, "已恢复最近会话: %s\n", title)
		}
	}

	for _, p := range attachFlags {
		if _, err := b.AttachFile(p); err != nil {
			fmt.Fprintf(os.Stderr, "预挂载附件失败 (%s): %v\n", p, err)
			os.Exit(2)
		}
	}

	if e1Recipe != nil {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		opts := recipe.RunOptions{AllowWrite: *recipeWrite}
		// 只读默认 scope 硬兜底：覆盖 -mode，配方与用户任一未放行即只读。
		if recipe.EffectiveReadOnly(e1Recipe, opts) {
			if err := ag.SetPermissionMode("readonly"); err != nil {
				fmt.Fprintf(os.Stderr, "设置只读模式失败: %v\n", err)
				os.Exit(1)
			}
		}
		cli.ApplyNonInteractiveBudget(ag, *maxStepsFlag, *timeoutFlag)
		if !*jsonOut {
			for _, line := range recipe.Plan(e1Recipe, opts) {
				fmt.Fprintln(os.Stderr, line)
			}
		}
		eng := recipe.LocalEngine{Exec: func(ctx context.Context, prompt string) (string, error) {
			res := b.SendMessageCapture(ctx, prompt)
			if !res.OK {
				return "", errors.New(res.Error)
			}
			return res.Answer, nil
		}}
		res, err := eng.Run(ctx, e1Recipe, opts)
		if *jsonOut {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(res)
		} else if res.OK {
			fmt.Println(res.Answer)
		}
		for _, n := range res.Notes {
			fmt.Fprintln(os.Stderr, "注:", n)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "配方运行失败: %v\n", err)
			if agent.IsInterrupted(err) || errors.Is(ctx.Err(), context.Canceled) {
				os.Exit(130)
			}
			os.Exit(1)
		}
		return
	}

	if effectivePrompt != "" {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		if *streamJSON {
			if err := b.SendMessageStreamJSON(ctx, effectivePrompt); err != nil {
				if agent.IsInterrupted(err) || errors.Is(ctx.Err(), context.Canceled) {
					os.Exit(130)
				}
				os.Exit(1)
			}
			return
		}
		if *jsonOut {
			res := b.SendMessageCapture(ctx, effectivePrompt)
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(res)
			if !res.OK {
				if strings.Contains(res.Error, agent.ErrInterrupted.Error()) || errors.Is(ctx.Err(), context.Canceled) {
					os.Exit(130)
				}
				os.Exit(1)
			}
			return
		}
		if err := b.SendMessage(ctx, effectivePrompt); err != nil {
			if agent.IsInterrupted(err) || errors.Is(ctx.Err(), context.Canceled) {
				os.Exit(130)
			}
			log.Fatalf("执行指令失败: %v", err)
		}
		return
	}

	replCtx, cancelRepl := context.WithCancel(context.Background())
	defer cancelRepl()
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		for {
			select {
			case <-replCtx.Done():
				return
			case sig := <-sigCh:
				if sig == syscall.SIGTERM {
					ag.Interrupt("收到终止信号")
					cancelRepl()
					return
				}
				if ag.IsRunning() {
					ag.Interrupt("用户按 Ctrl+C 中断当前回答")
				}
			}
		}
	}()

	if *interviewFlag != "" {
		if err := b.RunInterview(replCtx, *interviewFlag); err != nil {
			log.Printf("反问流程失败: %v", err)
		}
	}
	if err := b.RunREPL(replCtx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("CLI 退出异常: %v", err)
	}
}
