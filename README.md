# go-ast-rule-extractor

基于 Go AST（抽象语法树）的函数业务规则提取工具。给定一个 `.go` 源文件和函数名，自动分析该函数的条件分支，输出结构化的规则列表（条件 / 动作 / 依赖调用）。

---

## 功能特性

- 自动解析 Go 源文件，无需编译
- 提取函数内所有 `if` 分支的条件表达式和 `return` 值
- 收集每个分支内涉及的函数调用
- 支持顶层 `return`（default 规则）
- 支持 JSON 和纯文本两种输出格式

---

## 快速开始

### 前置要求

- Go 1.18+

### 运行

```bash
go run main.go --file <源文件.go> --func <函数名> [--json]
```

---

## 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--file` | ✅ | 要分析的 Go 源文件路径 |
| `--func` | ✅ | 要提取规则的函数名 |
| `--json` | ❌ | 以 JSON 格式输出（默认为纯文本） |

---

## 使用示例

### 示例文件 `service.go`

```go
func CheckAccess(userID int, roles []string) bool {
    if userID <= 0 {
        return false
    }
    user, _ := repo.GetUser(userID)
    if user != nil && user.VIP {
        return true
    }
    if len(roles) > 0 && roles[0] == "admin" {
        return true
    }
    return false
}
```

### 运行命令

```bash
go run main.go --file service.go --func CheckAccess --json
```

### 输出结果

```json
{
  "name": "CheckAccess",
  "file": "service.go",
  "rules": [
    {
      "condition": "userID <= 0",
      "action": "false",
      "calls": null
    },
    {
      "condition": "user != nil && user.VIP",
      "action": "true",
      "calls": null
    },
    {
      "condition": "len(...) > 0 && roles[0] == \"admin\"",
      "action": "true",
      "calls": null
    },
    {
      "condition": "default (unconditional)",
      "action": "false",
      "calls": ["repo.GetUser(...)", "len(...)"]
    }
  ]
}
```

### 纯文本输出

```bash
go run main.go --file service.go --func CheckAccess
```

```
✅ 提取函数: CheckAccess (来自 service.go)

规则 1:
  条件: userID <= 0
  动作: return false

规则 2:
  条件: user != nil && user.VIP
  动作: return true

规则 3:
  条件: len(...) > 0 && roles[0] == "admin"
  动作: return true

规则 4:
  条件: default (unconditional)
  动作: return false
  调用: [repo.GetUser(...) len(...)]
```

---

## 项目结构

```
go-ast-rule-extractor/
├── main.go          # 主程序：CLI 入口 + 规则提取逻辑
├── extract_rules.go # 备用/参考实现（早期版本）
├── service.go       # 示例文件：CheckAccess 函数
├── user_service.go  # 示例文件：NeedCaptcha 函数
└── README.md        # 本文档
```

---

## 已知限制

- 目前仅处理顶层 `if` 语句，不递归分析嵌套 `if`（如 `if` 内的 `if`）
- `else` 分支会生成 `NOT (<条件>)` 规则，但不支持 `else if` 链的展开
- 函数调用表达式统一简化为 `func(...)` 形式（不展示实参）
