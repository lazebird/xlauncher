//! 与 Go 宿主共用 `scenarios.txt` 的解析器。
//!
//! 解析规则、字段顺序与 `Fields()` 输出与 Go 侧 `scenario` 包严格一致，
//! 从而保证「同一份业务逻辑」在两端得到相同的窗口配置。

use std::fs;
use std::path::Path;

/// 单个程序定义；`cmd` 为逻辑名，由宿主解析为实际二进制路径。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Program {
    pub id: String,
    pub cmd: String,
    pub url: String,
    pub args: String,
}

/// 一个完整用例。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Scenario {
    pub name: String,
    pub title: String,
    pub homepage: String,
    pub log_dir: String,
    pub detail: String,
    pub note: String,
    pub programs: Vec<Program>,
}

impl Scenario {
    /// 规范字段序列，用于与 Go 宿主逐行对比解析结果。
    #[must_use]
    pub fn fields(&self) -> Vec<String> {
        let mut fields = vec![
            format!("name={}", self.name),
            format!("title={}", self.title),
            format!("homepage={}", self.homepage),
            format!("log_dir={}", self.log_dir),
            format!("detail={}", self.detail),
            format!("note={}", self.note),
        ];
        for p in &self.programs {
            fields.push(format!("program={}|{}|{}|{}", p.id, p.cmd, p.url, p.args));
        }
        fields
    }
}

/// 读取 `path` 中名为 `name` 的场景；`name` 为空时取第一个。
///
/// # Errors
///
/// 文件不可读、行格式非法或场景不存在时返回错误文本。
pub fn load(path: &Path, name: &str) -> Result<Scenario, String> {
    let text =
        fs::read_to_string(path).map_err(|e| format!("open scenario {}: {e}", path.display()))?;
    let mut all: Vec<Scenario> = Vec::new();
    for raw in text.lines() {
        let line = raw.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        if line.starts_with('[') && line.ends_with(']') {
            let section = line[1..line.len() - 1].trim().to_string();
            all.push(Scenario {
                name: section,
                title: String::new(),
                homepage: String::new(),
                log_dir: String::new(),
                detail: String::new(),
                note: String::new(),
                programs: Vec::new(),
            });
            continue;
        }
        let (key, value) = line
            .split_once('=')
            .ok_or_else(|| format!("invalid line: {line}"))?;
        let key = key.trim();
        let value = value.trim();
        let cur = all
            .last_mut()
            .ok_or_else(|| format!("key outside scenario: {line}"))?;
        match key {
            "title" => cur.title = value.to_string(),
            "homepage" => cur.homepage = value.to_string(),
            "log_dir" => cur.log_dir = value.to_string(),
            "detail" => cur.detail = value.to_string(),
            "note" => cur.note = value.to_string(),
            "program" => {
                let parts: Vec<&str> = value.split('|').collect();
                if parts.len() != 4 {
                    return Err(format!("program line needs 4 fields: {line}"));
                }
                cur.programs.push(Program {
                    id: parts[0].trim().to_string(),
                    cmd: parts[1].trim().to_string(),
                    url: parts[2].trim().to_string(),
                    args: parts[3].trim().to_string(),
                });
            }
            other => return Err(format!("unknown key: {other}")),
        }
    }
    let found = if name.is_empty() {
        all.into_iter().next()
    } else {
        all.into_iter().find(|s| s.name == name)
    };
    found.ok_or_else(|| format!("scenario {name:?} not found in {}", path.display()))
}

/// 返回文件中全部场景名（按出现顺序）。
///
/// # Errors
///
/// 文件不可读时返回错误文本。
#[cfg(test)]
pub fn names(path: &Path) -> Result<Vec<String>, String> {
    let text = fs::read_to_string(path).map_err(|e| e.to_string())?;
    Ok(text
        .lines()
        .map(str::trim)
        .filter(|line| line.starts_with('[') && line.ends_with(']'))
        .map(|line| line[1..line.len() - 1].trim().to_string())
        .collect())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn path() -> &'static Path {
        Path::new("../../examples/scenarios.txt")
    }

    #[test]
    fn load_node_service() {
        let s = load(path(), "node-service").unwrap();
        assert_eq!(s.title, "xlauncher - Node Service");
        assert_eq!(s.homepage, "http://localhost:4101");
        assert_eq!(s.programs.len(), 1);
        assert_eq!(s.programs[0].args, "server/index.js");
    }

    #[test]
    fn load_multi_app() {
        let s = load(path(), "multi-app").unwrap();
        assert_eq!(s.programs.len(), 2);
        assert_eq!(s.programs[0].id, "backend");
        assert_eq!(s.programs[1].id, "frontend");
    }

    #[test]
    fn names_match_contract() {
        assert_eq!(
            names(path()).unwrap(),
            vec!["node-service", "go-service", "multi-app"]
        );
    }

    #[test]
    fn shared_fields_contract() {
        let joined = load(path(), "multi-app").unwrap().fields().join("\n");
        for want in [
            "name=multi-app",
            "title=xlauncher - Multi App",
            "homepage=http://localhost:4104",
            "log_dir=data",
            "program=backend|backend|http://localhost:4103|",
            "program=frontend|web|http://localhost:4104|",
        ] {
            assert!(joined.contains(want), "missing {want} in:\n{joined}");
        }
    }
}
