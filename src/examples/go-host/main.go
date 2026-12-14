// Go 统一样例宿主：读取 Go/Rust 共用的 scenarios.txt，构造配置后调用
// xlauncher.Run。进程池、健康检查与退出清理由 Go 库提供。
//
// 用法：
//
//		go-host [--print] [--services <dir>] [scenario] [scenarios.txt]
//
//	  --print      仅打印解析后的规范字段（用于与 Rust 宿主对比逻辑一致性）
//	  --services   服务二进制目录，默认取环境变量 XLAUNCHER_SERVICES_DIR 或 dist/services
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lazebird/xlauncher-examples/src/examples/go-host/scenario"
	xlauncher "github.com/lazebird/xlauncher/src/lib"
	"github.com/lazebird/xlauncher/src/lib/config"
)

func defaultScenarioFile() string {
	if env := os.Getenv("XLAUNCHER_SCENARIOS"); env != "" {
		return env
	}
	// build-all.sh 把 scenarios.txt 复制到 dist/，二进制也在 dist/，故默认取同目录。
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "scenarios.txt")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "scenarios.txt"
}

func servicesDir() string {
	if env := os.Getenv("XLAUNCHER_SERVICES_DIR"); env != "" {
		return env
	}
	return "dist/services"
}

func resolveCmd(cmd, dir string) string {
	if cmd == "" || filepath.IsAbs(cmd) || strings.ContainsAny(cmd, `/\\`) {
		return cmd
	}
	return filepath.Join(dir, cmd)
}

func buildConfig(s scenario.Scenario, binDir string) config.LauncherConfig {
	progs := make([]config.ProgramDef, 0, len(s.Programs))
	for _, p := range s.Programs {
		progs = append(progs, config.ProgramDef{
			ID: p.ID, Cmd: resolveCmd(p.Cmd, binDir),
			Args: strings.Fields(p.Args), URL: p.URL,
		})
	}
	return config.LauncherConfig{
		WindowTitle: s.Title,
		HomePageURL: s.Homepage,
		LogDir:      s.LogDir,
		Detail:      s.Detail,
		Note:        s.Note,
		Programs:    progs,
	}
}

func printFields(s scenario.Scenario) {
	for _, f := range s.Fields() {
		fmt.Println(f)
	}
}

func main() {
	var printOnly bool
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "--print" {
		printOnly = true
		args = args[1:]
	}
	binDir := servicesDir()
	if len(args) > 0 && args[0] == "--services" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "--services needs a directory")
			os.Exit(2)
		}
		binDir = args[1]
		args = args[2:]
	}
	path := defaultScenarioFile()
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	if len(args) > 1 {
		path = args[1]
	}

	s, err := scenario.Load(path, name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load scenario: %v\n", err)
		os.Exit(1)
	}
	if printOnly {
		printFields(s)
		return
	}
	cfg := buildConfig(s, binDir)
	if err := xlauncher.Run(cfg); err != nil {
		// 所有退出路径记录原因。
		fmt.Fprintf(os.Stderr, "exit reason: xlauncher.Run failed: %v\n", err)
		os.Exit(1)
	}
}
