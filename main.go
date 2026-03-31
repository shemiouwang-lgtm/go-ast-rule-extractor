// main.go
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"strings"
)

type Rule struct {
	Condition string   `json:"condition"`
	Action    string   `json:"action"`
	Calls     []string `json:"calls"`
}

type FunctionRules struct {
	Name  string `json:"name"`
	File  string `json:"file"`
	Rules []Rule `json:"rules"`
}

var (
	fileFlag = flag.String("file", "", "Go 源文件路径 (必需)")
	funcFlag = flag.String("func", "", "要分析的函数名 (必需)")
	jsonFlag = flag.Bool("json", false, "输出 JSON 格式")
)

func main() {
	flag.Parse()

	if *fileFlag == "" || *funcFlag == "" {
		fmt.Fprintf(os.Stderr, "用法: go run main.go --file xxx.go --func FuncName [--json]\n")
		os.Exit(1)
	}

	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, *fileFlag, nil, parser.ParseComments)
	if err != nil {
		log.Fatalf("解析文件失败: %v", err)
	}

	var result *FunctionRules

	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok && fn.Name.Name == *funcFlag {
			result = &FunctionRules{
				Name:  fn.Name.Name,
				File:  *fileFlag,
				Rules: extractRulesFromFunc(fn),
			}
			return false
		}
		return true
	})

	if result == nil {
		log.Fatalf("未找到函数 %s", *funcFlag)
	}

	if *jsonFlag {
		output, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(output))
	} else {
		fmt.Printf("✅ 提取函数: %s (来自 %s)\n", result.Name, result.File)
		for i, r := range result.Rules {
			fmt.Printf("\n规则 %d:\n", i+1)
			fmt.Printf("  条件: %s\n", r.Condition)
			fmt.Printf("  动作: return %s\n", r.Action)
			if len(r.Calls) > 0 {
				fmt.Printf("  调用: %v\n", r.Calls)
			}
		}
	}
}

// extractRulesFromFunc 安全提取规则（无递归爆栈）
func extractRulesFromFunc(fn *ast.FuncDecl) []Rule {
	var rules []Rule
	var allCalls []string // 收集函数体内所有调用

	// 第一步：遍历整个函数体，收集所有 CallExpr（用于顶层 return）
	collectCalls := func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if callStr := callExprToString(call); callStr != "" {
				allCalls = append(allCalls, callStr)
			}
		}
		return true
	}
	ast.Inspect(fn.Body, collectCalls)

	// 第二步：专门提取 if 和 return
	var handleStmt func(ast.Stmt, []string)
	handleStmt = func(stmt ast.Stmt, parentCalls []string) {
		switch s := stmt.(type) {
		case *ast.IfStmt:
			condStr := exprToString(s.Cond)
			callsInBranch := make([]string, len(parentCalls))
			copy(callsInBranch, parentCalls)

			// 收集当前 if 分支内的调用
			ast.Inspect(s.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if callStr := callExprToString(call); callStr != "" {
						callsInBranch = append(callsInBranch, callStr)
					}
				}
				return true
			})

			// 提取 return 值
			action := "unknown"
			if ret, has := extractReturnFromBlock(s.Body); has {
				action = ret
			}

			rules = append(rules, Rule{
				Condition: condStr,
				Action:    action,
				Calls:     dedup(callsInBranch),
			})

			// 处理 else（简单处理，不深入 else-if）
			if s.Else != nil {
				elseCalls := make([]string, len(parentCalls))
				copy(elseCalls, parentCalls)
				ast.Inspect(s.Else, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok {
						if callStr := callExprToString(call); callStr != "" {
							elseCalls = append(elseCalls, callStr)
						}
					}
					return true
				})
				elseAction := "unknown"
				if block, ok := s.Else.(*ast.BlockStmt); ok {
					if ret, has := extractReturnFromBlock(block); has {
						elseAction = ret
					}
				}
				rules = append(rules, Rule{
					Condition: fmt.Sprintf("NOT (%s)", condStr),
					Action:    elseAction,
					Calls:     dedup(elseCalls),
				})
			}

		case *ast.BlockStmt:
			for _, inner := range s.List {
				handleStmt(inner, parentCalls)
			}
		}
	}

	// 遍历顶层语句，if 交给 handleStmt，return 作为 default fallback
	for _, stmt := range fn.Body.List {
		switch s := stmt.(type) {
		case *ast.IfStmt:
			handleStmt(s, nil)
		case *ast.ReturnStmt:
			if len(s.Results) > 0 {
				retVal := exprToString(s.Results[0])
				rules = append(rules, Rule{
					Condition: "default (unconditional)",
					Action:    retVal,
					Calls:     dedup(allCalls),
				})
			}
		}
	}

	return rules
}

func extractReturnFromBlock(block *ast.BlockStmt) (string, bool) {
	for _, stmt := range block.List {
		if ret, ok := stmt.(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
			return exprToString(ret.Results[0]), true
		}
	}
	return "", false
}

func callExprToString(call *ast.CallExpr) string {
	funStr := exprToString(call.Fun)
	if funStr == "<expr>" {
		return ""
	}
	return funStr + "(...)"
}

// exprToString：增强版，避免递归过深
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
	case *ast.IndexExpr:
		return fmt.Sprintf("%s[%s]", exprToString(v.X), exprToString(v.Index))
	case *ast.SliceExpr:
		low := ""
		high := ""
		max := ""
		if v.Low != nil {
			low = exprToString(v.Low)
		}
		if v.High != nil {
			high = exprToString(v.High)
		}
		if v.Max != nil {
			max = exprToString(v.Max)
		}
		if max != "" {
			return fmt.Sprintf("%s[%s:%s:%s]", exprToString(v.X), low, high, max)
		} else if high != "" {
			return fmt.Sprintf("%s[%s:%s]", exprToString(v.X), low, high)
		} else {
			return fmt.Sprintf("%s[%s:]", exprToString(v.X), low)
		}
	case *ast.TypeAssertExpr:
		typeStr := "interface{}"
		if v.Type != nil {
			typeStr = exprToString(v.Type)
		}
		return fmt.Sprintf("%s.(%s)", exprToString(v.X), typeStr)
	case *ast.CompositeLit:
		var elts []string
		for _, e := range v.Elts {
			elts = append(elts, exprToString(e))
		}
		if v.Type != nil {
			return fmt.Sprintf("%s{%s}", exprToString(v.Type), strings.Join(elts, ", "))
		}
		return fmt.Sprintf("{%s}", strings.Join(elts, ", "))
	case *ast.CallExpr:
		return callExprToString(v)
	case *ast.ParenExpr:
		return "(" + exprToString(v.X) + ")"
	default:
		return "<expr>"
	}
}

func dedup(items []string) []string {
	seen := make(map[string]bool)
	var res []string
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			res = append(res, item)
		}
	}
	return res
}
