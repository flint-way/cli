package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

type verifyFilePayload struct {
	Command string `json:"command"`
	Args    string `json:"args"`
	Timeout string `json:"timeout"`
}

// DetectProjectVerifyConfig 根据工作区特征文件自动探测推荐的测试校验配置。
func DetectProjectVerifyConfig(workDir string) (command, args, timeout, framework string, ok bool) {
	if strings.TrimSpace(workDir) == "" {
		return "", "", "", "", false
	}
	exists := func(name string) bool {
		info, err := os.Stat(filepath.Join(workDir, name))
		return err == nil && !info.IsDir()
	}
	switch {
	case exists("go.mod"):
		return "go", "test ./... -count=1", "120s", "Go", true
	case exists("package.json"):
		return "npm", "test", "120s", "Node.js", true
	case exists("pyproject.toml") || exists("pytest.ini"):
		return "pytest", "-q", "120s", "Python", true
	case exists("Cargo.toml"):
		return "cargo", "test", "180s", "Rust", true
	default:
		return "", "", "", "", false
	}
}

func defaultGlobalEnvPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法获取用户主目录: %w", err)
	}
	return filepath.Join(home, ".flintway", ".env"), nil
}

// RunInitWizard 交互式初始化全局 ~/.flintway/.env 与工作区 .flintway/verify.json。
func RunInitWizard(workDir string, readLine func(prompt string) (string, error), out io.Writer) error {
	envPath, err := defaultGlobalEnvPath()
	if err != nil {
		return err
	}
	return runInitWizardWithEnvPath(workDir, envPath, readLine, out)
}

func runInitWizardWithEnvPath(workDir, envPath string, readLine func(prompt string) (string, error), out io.Writer) error {
	fmt.Fprintln(out, "=== flintway 初始化向导 ===")

	// 1. 全局 ~/.flintway/.env 配置
	existingEnv := map[string]string{}
	envExists := false
	if _, err := os.Stat(envPath); err == nil {
		envExists = true
		if m, err := godotenv.Read(envPath); err == nil {
			existingEnv = m
		}
	}

	needEnvWrite := true
	if envExists && existingEnv["BASE_URL"] != "" && existingEnv["API_KEY"] != "" && existingEnv["MODEL"] != "" {
		ans, _ := readLine(fmt.Sprintf("检测到全局配置已存在 (%s)，是否更新覆盖? [y/N]: ", envPath))
		ans = strings.TrimSpace(strings.ToLower(ans))
		if ans != "y" && ans != "yes" {
			needEnvWrite = false
			fmt.Fprintln(out, "[init] 保留现有全局 .env 配置。")
		}
	} else if envExists {
		fmt.Fprintf(out, "[init] 检测到 %s 字段不完整，将引导补充。\n", envPath)
	}

	if needEnvWrite {
		promptField := func(name, def string) string {
			label := fmt.Sprintf("请输入 %s", name)
			if def != "" {
				label += fmt.Sprintf(" [当前: %s]", def)
			}
			val, _ := readLine(label + ": ")
			val = strings.TrimSpace(val)
			if val == "" {
				return def
			}
			return val
		}
		baseURL := promptField("BASE_URL", existingEnv["BASE_URL"])
		apiKey := promptField("API_KEY", existingEnv["API_KEY"])
		model := promptField("MODEL", existingEnv["MODEL"])

		existingEnv["BASE_URL"] = baseURL
		existingEnv["API_KEY"] = apiKey
		existingEnv["MODEL"] = model

		if err := os.MkdirAll(filepath.Dir(envPath), 0755); err != nil {
			return fmt.Errorf("创建目录失败: %w", err)
		}
		var envBuf strings.Builder
		for _, k := range []string{"BASE_URL", "API_KEY", "MODEL"} {
			if v := strings.TrimSpace(existingEnv[k]); v != "" {
				fmt.Fprintf(&envBuf, "%s=%s\n", k, v)
			}
		}
		if err := os.WriteFile(envPath, []byte(envBuf.String()), 0600); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", envPath, err)
		}
		fmt.Fprintf(out, "[init] 已写入全局配置: %s\n", envPath)
	}

	// 2. 工作区 .flintway/verify.json 配置
	verifyPath := filepath.Join(workDir, ".flintway", "verify.json")
	if _, err := os.Stat(verifyPath); err == nil {
		ans, _ := readLine(fmt.Sprintf("检测到 %s 已存在，是否重新生成? [y/N]: ", verifyPath))
		ans = strings.TrimSpace(strings.ToLower(ans))
		if ans != "y" && ans != "yes" {
			fmt.Fprintln(out, "[init] 保留现有 verify.json。")
			return nil
		}
	}

	cmd, args, timeout, framework, ok := DetectProjectVerifyConfig(workDir)
	if ok {
		fmt.Fprintf(out, "[init] 探测到 %s 项目，推荐校验命令: %s %s (timeout=%s)\n", framework, cmd, args, timeout)
		ans, _ := readLine("是否写入 .flintway/verify.json? [Y/n]: ")
		ans = strings.TrimSpace(strings.ToLower(ans))
		if ans == "n" || ans == "no" {
			fmt.Fprintln(out, "[init] 已跳过 verify.json 生成。")
			return nil
		}
	} else {
		fmt.Fprintln(out, "[init] 未自动探测到已知项目类型，可手动配置 verify.json（直接回车跳过）。")
		cmdIn, _ := readLine("校验命令 (例如 go / npm / pytest): ")
		cmd = strings.TrimSpace(cmdIn)
		if cmd == "" {
			fmt.Fprintln(out, "[init] 已跳过 verify.json 生成。")
			return nil
		}
		argsIn, _ := readLine("命令参数 (例如 test ./...): ")
		args = strings.TrimSpace(argsIn)
		toIn, _ := readLine("超时时间 [默认 120s]: ")
		timeout = strings.TrimSpace(toIn)
		if timeout == "" {
			timeout = "120s"
		}
	}

	payload := verifyFilePayload{
		Command: cmd,
		Args:    args,
		Timeout: timeout,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(verifyPath), 0755); err != nil {
		return fmt.Errorf("创建 .flintway 目录失败: %w", err)
	}
	if err := os.WriteFile(verifyPath, append(raw, '\n'), 0644); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", verifyPath, err)
	}
	fmt.Fprintf(out, "[init] 已写入校验配置: %s\n", verifyPath)
	return nil
}

func (b *Bridge) handleInit() {
	if err := RunInitWizard(b.ag.WorkDir, b.readInteractiveLine, b.out); err != nil {
		fmt.Fprintf(b.out, "[init] 初始化失败: %v\n", err)
		return
	}
	if b.ag.ReloadVerifier != nil {
		if b.ag.ReloadVerifier() {
			fmt.Fprintf(b.out, "[init] 校验配置已热加载: %s\n", b.ag.DescribeVerifier())
		}
	}
	fmt.Fprintln(b.out, "[init] 若更新了全局 .env，请重启 flintway 使新环境变量生效。")
}
