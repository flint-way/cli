package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	agent2 "github.com/flint-way/core/agent"
	"github.com/flint-way/core/localtools"
	"github.com/flint-way/core/tool"

	"github.com/charmbracelet/log"
	"github.com/joho/godotenv"
)

type Options struct {
	WorkDir          string
	EnableMemory     bool
	EnableRAG        bool
	EnableMultiAgent bool
	EnableMCP        bool
	AllowShell       bool
	UnrestrictedFS   bool
}

func DefaultOptions() Options {
	return Options{
		EnableMemory:     true,
		EnableRAG:        false,
		EnableMultiAgent: true,
		EnableMCP:        true,
		AllowShell:       true,
		UnrestrictedFS:   true,
	}
}

func parseEnvIntDefault(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func loadEnvFiles(workDir string) {
	if workDir != "" {
		workEnv := filepath.Join(workDir, ".env")
		if _, err := os.Stat(workEnv); err == nil {
			_ = godotenv.Load(workEnv)
		}
	}
	_ = godotenv.Load()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		homeEnv := filepath.Join(home, ".flintway", ".env")
		if _, err := os.Stat(homeEnv); err == nil {
			_ = godotenv.Load(homeEnv)
		}
	}
}

func NewAgent(ctx context.Context, opts Options) (*agent2.Agent, error) {
	loadEnvFiles(opts.WorkDir)

	ag := agent2.NewAgent()
	ag.Profile = "cli"
	if v := parseEnvIntDefault("SUBAGENT_MAX_CONCURRENT", 4); v > 0 {
		ag.SubAgentConcurrent = v
	}
	if v := parseEnvIntDefault("SUBAGENT_MAX_DEPTH", 2); v >= 0 {
		ag.SubAgentMaxDepth = v
	}
	allowPrivateNet := strings.TrimSpace(os.Getenv("HTTP_ALLOW_PRIVATE_NETWORK")) == "1"
	if err := ag.EnableModelStore(""); err != nil {
		log.Warn("模型持久化配置加载失败，将仅使用环境变量模型配置", "err", err)
	}
	if opts.WorkDir != "" {
		ag.WorkDir = opts.WorkDir
	}
	if os.Getenv("SYSTEM_PROMPT") == "" {
		_ = ag.SetSystemPrompt(agent2.ComposeSystemPrompt(ag.WorkDir))
	}

	toolsCfg := LoadToolsConfig(ag.WorkDir, os.Getenv("TOOLS_CONFIG"))
	if opts.EnableMemory {
		if err := ag.EnableMemorySupport(""); err != nil {
			log.Warn("记忆功能初始化失败，将以无记忆模式运行", "err", err)
		}
	}
	if opts.EnableRAG || strings.TrimSpace(os.Getenv("ENABLE_RAG")) == "1" {
		go func() {
			ragCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if err := ag.EnableRAGSupport(ragCtx, ""); err != nil {
				log.Warn("RAG 后台异步初始化失败，将以无知识库模式运行", "err", err)
			}
		}()
	}
	if opts.EnableMCP {
		if cmd := os.Getenv("MCP_COMMAND"); cmd != "" {
			args := strings.Fields(os.Getenv("MCP_ARGS"))
			if err := ag.EnableMCP(cmd, args...); err != nil {
				log.Warn("MCP 接入失败，将以无 MCP 工具模式运行", "err", err)
			}
		}
		if cfgs := agent2.LoadMCPConfigs(ag.WorkDir); len(cfgs) > 0 {
			ag.EnableMCPServers(cfgs)
		}
	}

	sandbox := localtools.NewFileSandbox(ag.WorkDir)
	sandbox.Unrestricted = opts.UnrestrictedFS
	ag.UndoLastFileChange = sandbox.History.UndoLast
	ag.FileHistoryMark = sandbox.History.Mark
	ag.FileHistoryUndoTo = sandbox.History.UndoTo

	ag.ReloadVerifier = func() bool {
		cfg := agent2.LoadVerifyConfig(ag.WorkDir)
		if cfg == nil {
			ag.Verifier = nil
			return false
		}
		ag.Verifier = &agent2.CommandVerifier{Config: *cfg}
		return true
	}
	ag.ReloadVerifier()

	runCmd := localtools.NewRunCommand(ag.WorkDir)
	runCmd.AllowShell = opts.AllowShell
	runCmd.Unrestricted = sandbox.Unrestricted

	gitInspect := &localtools.GitInspect{WorkDir: ag.WorkDir}
	sysInspect := &localtools.SysInspect{WorkDir: ag.WorkDir}

	ag.ChangeWorkDir = func(dir string) (string, error) {
		target := strings.TrimSpace(dir)
		if target == "" {
			return "", fmt.Errorf("目录不能为空")
		}
		if target == "~" || strings.HasPrefix(target, "~/") || strings.HasPrefix(target, `~\`) {
			if home, err := os.UserHomeDir(); err == nil && home != "" {
				if target == "~" {
					target = home
				} else {
					target = filepath.Join(home, target[2:])
				}
			}
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(ag.WorkDir, target)
		}
		abs, err := filepath.Abs(target)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("目标不是有效目录: %s", abs)
		}
		ag.WorkDir = abs
		sandbox.WorkDir = abs
		runCmd.WorkDir = abs
		gitInspect.WorkDir = abs
		sysInspect.WorkDir = abs
		if os.Getenv("SYSTEM_PROMPT") == "" {
			_ = ag.SetSystemPrompt(agent2.ComposeSystemPrompt(abs))
		}
		ag.EnableExperiences("", abs)
		ag.EnableSkills()
		if ag.ReloadVerifier != nil {
			ag.ReloadVerifier()
		}
		if ag.ToolCache != nil {
			ag.ToolCache.InvalidateAll("chdir")
		}
		return abs, nil
	}

	standardTools := []tool.Tool{
		&localtools.Time{},
		&localtools.ListDir{FileSandbox: sandbox},
		&localtools.ReadFile{FileSandbox: sandbox},
		&localtools.WriteFile{FileSandbox: sandbox},
		&localtools.EditFile{FileSandbox: sandbox},
		&localtools.MultiEdit{FileSandbox: sandbox},
		&localtools.MoveFile{FileSandbox: sandbox},
		&localtools.CopyFile{FileSandbox: sandbox},
		&localtools.DeleteFile{FileSandbox: sandbox},
		&localtools.Mkdir{FileSandbox: sandbox},
		&localtools.FileInfo{FileSandbox: sandbox},
		&localtools.GrepSearch{FileSandbox: sandbox},
		&localtools.FindFiles{FileSandbox: sandbox},
		gitInspect,
		agent2.NewUpdateStepsTool(ag),
		agent2.NewTodoWriteTool(ag),
		agent2.NewExitPlanModeTool(ag),
		agent2.NewAskUserTool(ag),
		&localtools.HttpClient{AllowPrivateNetwork: allowPrivateNet},
		&localtools.HttpRequest{AllowPrivateNetwork: allowPrivateNet},
		&localtools.Search{},
		runCmd,
		sysInspect,
		&localtools.Clipboard{},
		&localtools.OpenTarget{},
	}
	if runCmd.AllowShell {
		standardTools = append(standardTools,
			agent2.NewRunBackgroundTaskTool(ag),
			agent2.NewManageTaskTool(ag),
		)
	}
	for _, t := range standardTools {
		if toolsCfg.IsDisabled(t.Definition().Name) {
			continue
		}
		_ = ag.Register(t)
	}
	if toolsCfg.Risky != nil {
		ag.SetRiskyTools(*toolsCfg.Risky)
	}
	if opts.EnableMultiAgent {
		_ = ag.EnableMultiAgent()
	}
	ag.EnableSkills()
	ag.EnableExperiences("", ag.WorkDir)
	ag.EnableModelFailover(60 * time.Second)
	ag.EnableOTLPFromEnv()
	ag.Hooks = agent2.NewHookEngine(ag.WorkDir, agent2.LoadHooksConfig(ag.WorkDir))
	return ag, nil
}
