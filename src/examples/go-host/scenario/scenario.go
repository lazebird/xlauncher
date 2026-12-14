// Package scenario 解析 Go 与 Rust 宿主共用的场景定义文件（scenarios.txt）。
//
// 该文件是两端样例的单一事实来源：标题、主页、日志目录、补充信息、提示行与
// 程序列表都在此定义。两端解析器遵循同一套规则，测试断言可确保解析结果一致。
package scenario

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Program 是场景中的一个程序定义。Cmd 为逻辑名，由宿主解析为实际二进制路径。
type Program struct {
	ID   string
	Cmd  string
	URL  string
	Args string
}

// Scenario 是一个完整用例。
type Scenario struct {
	Name     string
	Title    string
	Homepage string
	LogDir   string
	Detail   string
	Note     string
	Programs []Program
}

// Fields 返回场景的规范字段序列，便于与 Rust 宿主对比解析结果是否一致。
func (s Scenario) Fields() []string {
	fields := []string{
		"name=" + s.Name,
		"title=" + s.Title,
		"homepage=" + s.Homepage,
		"log_dir=" + s.LogDir,
		"detail=" + s.Detail,
		"note=" + s.Note,
	}
	for _, p := range s.Programs {
		fields = append(fields, fmt.Sprintf("program=%s|%s|%s|%s", p.ID, p.Cmd, p.URL, p.Args))
	}
	return fields
}

// Load 读取 path 中名为 name 的场景；name 为空时取第一个场景。
func Load(path, name string) (Scenario, error) {
	f, err := os.Open(path)
	if err != nil {
		return Scenario{}, fmt.Errorf("open scenario file %q: %w", path, err)
	}
	defer f.Close()

	var all []Scenario
	var cur *Scenario
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			all = append(all, Scenario{Name: strings.TrimSpace(line[1 : len(line)-1])})
			cur = &all[len(all)-1]
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || cur == nil {
			return Scenario{}, fmt.Errorf("invalid line %q in %q", line, path)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "title":
			cur.Title = value
		case "homepage":
			cur.Homepage = value
		case "log_dir":
			cur.LogDir = value
		case "detail":
			cur.Detail = value
		case "note":
			cur.Note = value
		case "program":
			parts := strings.Split(value, "|")
			if len(parts) != 4 {
				return Scenario{}, fmt.Errorf("program line needs 4 fields: %q", line)
			}
			cur.Programs = append(cur.Programs, Program{
				ID: strings.TrimSpace(parts[0]), Cmd: strings.TrimSpace(parts[1]),
				URL: strings.TrimSpace(parts[2]), Args: strings.TrimSpace(parts[3]),
			})
		default:
			return Scenario{}, fmt.Errorf("unknown key %q in %q", key, path)
		}
	}
	if err := scanner.Err(); err != nil {
		return Scenario{}, err
	}
	if len(all) == 0 {
		return Scenario{}, fmt.Errorf("no scenario in %q", path)
	}
	if name == "" {
		return all[0], nil
	}
	for _, s := range all {
		if s.Name == name {
			return s, nil
		}
	}
	return Scenario{}, fmt.Errorf("scenario %q not found in %q", name, path)
}

// Names 返回文件中全部场景名（按出现顺序）。
func Names(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var names []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			names = append(names, strings.TrimSpace(line[1:len(line)-1]))
		}
	}
	return names, scanner.Err()
}
