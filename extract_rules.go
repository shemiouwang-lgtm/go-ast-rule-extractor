// extract_rules.go
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
)

// Rule 表示一个业务规则分支
type Rule struct {
	Condition string   `json:"condition"` // 条件表达式（字符串形式）
	Action    string   `json:"action"`    // 返回行为（如 "true", "false"）
	Calls     []string `json:"calls"`     // 此分支涉及的函数调用
}

// FunctionRules 表示一个函数的所有规则
type FunctionRules struct {
	Name  string `json:"name"`
	Rules []Rule `json:"rules"`
}

func main() {
	// 解析目标 Go 文件
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, "user_service.go", nil, parser.ParseComments)
	if err != nil {
		log.Fatal("解析 Go 文件失败:", err)
	}

	var extracted FunctionRules

	// 遍历 AST，查找目标函数（这里硬编码为 NeedCaptcha，可改为参数传入）
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok {
			// 可扩展：匹配多个函数，或通过 flag 指定
			if fn.Name.Name == "NeedCaptcha" {
				extracted.Name = fn.Name.Name
				extracted.Rules = extractRulesFromFunc(fn)
				return false // 找到后停止遍历
			}
		}
		return true
	})

	// 输出结果
	fmt.Printf("✅ 提取函数: %s\n", extracted.Name)
	for i, rule := range extracted.Rules {
		fmt.Printf("\n规则 %d:\n", i+1)
		fmt.Printf("  条件: %s\n", rule.Condition)
		fmt.Printf("  动作: return %s\n", rule.Action)
		if len(rule.Calls) > 0 {
			fmt.Printf("  依赖调用: %v\n", rule.Calls)
		}
	}
}

// extractRulesFromFunc 从函数体中提取规则
func extractRulesFromFunc(fn *ast.FuncDecl) []Rule {
	var rules []Rule
	var allCalls []string

	// 先收集所有调用
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if s := callExprToString(call); s != "" {
				allCalls = append(allCalls, s)
			}
		}
		return true
	})

	// 再遍历，找 if + 紧跟的 return
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if ifStmt, ok := n.(*ast.IfStmt); ok {
			// 检查 if 的 then 分支是否以 return 结尾
			if ret, hasRet := extractReturnFromBlock(ifStmt.Body); hasRet {
				rules = append(rules, Rule{
					Condition: exprToString(ifStmt.Cond),
					Action:    ret,
					Calls:     dedup(allCalls), // 简化：用全部调用
				})
			}
		}
		return true
	})

	// 添加最后的 return 作为 default
	if len(fn.Body.List) > 0 {
		if retStmt, ok := fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt); ok && len(retStmt.Results) > 0 {
			rules = append(rules, Rule{
				Condition: "default (unconditional)",
				Action:    exprToString(retStmt.Results[0]),
				Calls:     dedup(allCalls),
			})
		}
	}

	return rules
}

// extractReturnValue 从 block 中提取 return 值（仅第一个）
func extractReturnValue(block *ast.BlockStmt) (string, bool) {
	for _, stmt := range block.List {
		if ret, ok := stmt.(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
			return exprToString(ret.Results[0]), true
		}
	}
	return "", false
}

// exprToString 将表达式转为可读字符串（简化版）
func exprToString(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		return v.Value
	case *ast.Ident:
		return v.Name
	case *ast.BinaryExpr:
		return fmt.Sprintf("%s %s %s",
			exprToString(v.X),
			v.Op.String(),
			exprToString(v.Y))
	case *ast.UnaryExpr:
		return fmt.Sprintf("%s%s", v.Op.String(), exprToString(v.X))
	case *ast.SelectorExpr:
		return fmt.Sprintf("%s.%s", exprToString(v.X), v.Sel.Name)
	case *ast.CallExpr:
		return fmt.Sprintf("%s(...)", exprToString(v.Fun))
	case *ast.ParenExpr:
		return fmt.Sprintf("(%s)", exprToString(v.X))
	default:
		return "<expr>"
	}
}

// dedup 去重 slice
func dedup(items []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}
