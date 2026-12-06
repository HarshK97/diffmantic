package treesitter

import (
	"reflect"
	"slices"
	"testing"
)

func TestASTIndexMatchesRecursiveTraversal(t *testing.T) {
	samples := []struct {
		name     string
		filename string
		src      string
	}{
		{
			name:     "c",
			filename: "test.c",
			src:      "#include <stdio.h>\n\n// Sum positive values\nint sum(const int *vals, int n) {\n\tint total = 0;\n\tfor (int i = 0; i < n; i++) {\n\t\tif (vals[i] > 0) {\n\t\t\ttotal += vals[i];\n\t\t}\n\t}\n\treturn total;\n}\n",
		},
		{
			name:     "cpp",
			filename: "test.cpp",
			src:      "#include <vector>\n\nnamespace calc {\nclass Accumulator {\npublic:\n\tint add(int x) {\n\t\titems_.push_back(x);\n\t\treturn static_cast<int>(items_.size());\n\t}\nprivate:\n\tstd::vector<int> items_;\n};\n}\n",
		},
		{
			name:     "go",
			filename: "test.go",
			src:      "package main\n\nimport \"fmt\"\n\n// Greet prints a message.\nfunc Greet(name string, count int) string {\n\tif count <= 0 {\n\t\treturn \"\"\n\t}\n\treturn fmt.Sprintf(\"hi %s (%d)\", name, count)\n}\n",
		},
		{
			name:     "java",
			filename: "test.java",
			src:      "package demo;\n\nimport java.util.List;\n\npublic class Counter {\n\t// Count non-empty strings\n\tpublic int count(List<String> items) {\n\t\tint n = 0;\n\t\tfor (String s : items) {\n\t\t\tif (!s.isEmpty()) {\n\t\t\t\tn++;\n\t\t\t}\n\t\t}\n\t\treturn n;\n\t}\n}\n",
		},
		{
			name:     "js",
			filename: "test.js",
			src:      "export function formatUser(user) {\n\tif (!user) {\n\t\treturn \"guest\";\n\t}\n\tconst tags = [user.role, \"active\"];\n\treturn `${user.name}:${tags.join(\",\")}`;\n}\n",
		},
		{
			name:     "jsx",
			filename: "test.jsx",
			src:      "export function Badge({ label, active }) {\n\treturn (\n\t\t<div className=\"badge\">\n\t\t\t{/* render label */}\n\t\t\t<span>{active ? label : \"off\"}</span>\n\t\t</div>\n\t);\n}\n",
		},
		{
			name:     "lua",
			filename: "test.lua",
			src:      "local M = {}\n\n-- Compute factorial\nfunction M.fact(n)\n\tif n <= 1 then\n\t\treturn 1\n\tend\n\treturn n * M.fact(n - 1)\nend\n\nreturn M\n",
		},
		{
			name:     "py",
			filename: "test.py",
			src:      "from typing import List\n\ndef filter_positive(nums: List[int]) -> List[int]:\n    \"\"\"Keep positive numbers.\"\"\"\n    result = []\n    for x in nums:\n        if x > 0:\n            result.append(x)\n    return result\n",
		},
		{
			name:     "rust",
			filename: "test.rs",
			src:      "pub struct Pair { pub a: i32, pub b: i32 }\n\nimpl Pair {\n    pub fn sum(&self) -> i32 {\n        self.a + self.b\n    }\n}\n",
		},
		{
			name:     "ts",
			filename: "test.ts",
			src:      "export interface Config {\n\tretries: number;\n\ttimeoutMs: number;\n}\n\nexport function withDefaults(cfg?: Partial<Config>): Config {\n\treturn { retries: cfg?.retries ?? 3, timeoutMs: cfg?.timeoutMs ?? 1000 };\n}\n",
		},
		{
			name:     "tsx",
			filename: "test.tsx",
			src:      "type Props = { title: string; count: number };\n\nexport function Card({ title, count }: Props) {\n\treturn (\n\t\t<section data-count={count}>\n\t\t\t<h2>{title}</h2>\n\t\t</section>\n\t);\n}\n",
		},
		{
			name:     "zig",
			filename: "test.zig",
			src:      "const std = @import(\"std\");\n\npub fn clamp(val: i32, lo: i32, hi: i32) i32 {\n    if (val < lo) return lo;\n    if (val > hi) return hi;\n    return val;\n}\n",
		},
	}

	for _, sample := range samples {
		t.Run(sample.name, func(t *testing.T) {
			root, err := Parse([]byte(sample.src), sample.filename)
			if err != nil {
				t.Fatalf("parsing %s: %v", sample.filename, err)
			}
			assertIndexedTreeMatchesRecursive(t, root)
		})
	}
}

func assertIndexedTreeMatchesRecursive(t *testing.T, root *ASTNode) {
	t.Helper()
	idx := root.Index
	if idx == nil {
		t.Fatal("parsed tree has no ASTIndex")
	}

	refPre := recursivePreOrder(root)
	refPost := recursivePostOrder(root)
	if got := root.PreOrder(); !sameNodes(got, refPre) {
		t.Fatal("root PreOrder differs from recursive traversal")
	}
	if got := root.PostOrder(); !sameNodes(got, refPost) {
		t.Fatal("root PostOrder differs from recursive traversal")
	}

	for _, n := range refPre {
		if n.Index != idx {
			t.Fatalf("node %s has wrong index pointer", n.Type)
		}
		refDesc := recursiveDescendants(n)
		if got := n.Descendants(); !sameNodes(got, refDesc) {
			t.Fatalf("%s descendants differ", n.Type)
		}
		if got := n.Size() - 1; got != len(refDesc) {
			t.Fatalf("%s descendant count = %d, want %d", n.Type, got, len(refDesc))
		}
		if got := n.Size(); got != len(refDesc)+1 {
			t.Fatalf("%s Size = %d, want %d", n.Type, got, len(refDesc)+1)
		}
		if got := n.PreOrder(); !sameNodes(got, recursivePreOrder(n)) {
			t.Fatalf("%s PreOrder differs", n.Type)
		}
		if got := n.PostOrder(); !sameNodes(got, recursivePostOrder(n)) {
			t.Fatalf("%s PostOrder differs", n.Type)
		}

		descSet := make(map[*ASTNode]bool, len(refDesc))
		for _, d := range refDesc {
			descSet[d] = true
		}
		for _, candidate := range refPre {
			if got, want := n.Contains(candidate), descSet[candidate]; got != want {
				t.Fatalf("%s Contains(%s) = %v, want %v", n.Type, candidate.Type, got, want)
			}
		}

		refLabels := recursiveLeafLabels(n)
		for label, want := range refLabels {
			if got := n.FrequencyInSubtree(label); got != want {
				t.Fatalf("%s FrequencyInSubtree(%q) = %d, want %d", n.Type, label, got, want)
			}
		}
		for label := range idx.LabelIndex {
			if _, ok := refLabels[label]; !ok {
				if got := n.FrequencyInSubtree(label); got != 0 {
					t.Fatalf("%s FrequencyInSubtree(%q) = %d, want 0", n.Type, label, got)
				}
			}
		}
		if got := n.LeafLabels(); !reflect.DeepEqual(got, refLabels) {
			t.Fatalf("%s LeafLabels = %#v, want %#v", n.Type, got, refLabels)
		}
	}
}

func sameNodes(a, b []*ASTNode) bool {
	return slices.Equal(a, b)
}

func recursivePreOrder(n *ASTNode) []*ASTNode {
	var out []*ASTNode
	var walk func(*ASTNode)
	walk = func(curr *ASTNode) {
		out = append(out, curr)
		for _, child := range curr.Children {
			walk(child)
		}
	}
	walk(n)
	return out
}

func recursivePostOrder(n *ASTNode) []*ASTNode {
	var out []*ASTNode
	var walk func(*ASTNode)
	walk = func(curr *ASTNode) {
		for _, child := range curr.Children {
			walk(child)
		}
		out = append(out, curr)
	}
	walk(n)
	return out
}

func recursiveDescendants(n *ASTNode) []*ASTNode {
	out := recursivePreOrder(n)
	return slices.Delete(out, 0, 1)
}

func recursiveLeafLabels(n *ASTNode) map[string]int {
	labels := make(map[string]int)
	var walk func(*ASTNode)
	walk = func(curr *ASTNode) {
		if len(curr.Children) == 0 && curr.Label != "" {
			labels[curr.Label]++
			return
		}
		for _, child := range curr.Children {
			walk(child)
		}
	}
	walk(n)
	return labels
}

func TestIsMutuallyExclusiveField(t *testing.T) {
	mutuallyExclusive := [][2]string{
		{"name", "value"},
		{"name", "parameters"},
		{"name", "body"},
		{"pattern", "value"},
		{"key", "value"},
		{"function", "arguments"},
		{"function", "argument"},
		{"condition", "consequence"},
		{"condition", "alternative"},
		{"condition", "body"},
		{"consequence", "alternative"},
		{"body", "alternative"},
		{"consequence", "body"},
	}

	for _, pair := range mutuallyExclusive {
		f1, f2 := pair[0], pair[1]
		if !IsMutuallyExclusiveField(f1, f2) {
			t.Errorf("expected IsMutuallyExclusiveField(%q, %q) = true, got false", f1, f2)
		}
		if !IsMutuallyExclusiveField(f2, f1) {
			t.Errorf("expected symmetric IsMutuallyExclusiveField(%q, %q) = true, got false", f2, f1)
		}
	}

	compatible := [][2]string{
		{"", ""},
		{"name", ""},
		{"", "value"},
		{"name", "name"},
		{"value", "value"},
		{"left", "left"},
		{"left", "right"},
		{"name", "type"},
		{"condition", "condition"},
	}

	for _, pair := range compatible {
		f1, f2 := pair[0], pair[1]
		if IsMutuallyExclusiveField(f1, f2) {
			t.Errorf("expected IsMutuallyExclusiveField(%q, %q) = false, got true", f1, f2)
		}
	}
}

func TestASTNode_ChildByFieldName(t *testing.T) {
	t.Run("nil receiver", func(t *testing.T) {
		var nilNode *ASTNode
		if got := nilNode.ChildByFieldName("condition"); got != nil {
			t.Errorf("expected nil for nil receiver, got %v", got)
		}
	})

	t.Run("empty field", func(t *testing.T) {
		root, err := Parse([]byte("package main\nfunc f() {}"), "test.go")
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		if got := root.ChildByFieldName(""); got != nil {
			t.Errorf("expected nil for empty field name, got %v", got)
		}
	})

	t.Run("matched and missing field", func(t *testing.T) {
		src := `package main

func f(x int) {
	if x > 0 {
		return
	}
}
`
		root, err := Parse([]byte(src), "test.go")
		if err != nil {
			t.Fatalf("parse failed: %v", err)
		}
		var ifNode *ASTNode
		for _, n := range root.Descendants() {
			if n.Type == "if_statement" {
				ifNode = n
				break
			}
		}
		if ifNode == nil {
			t.Fatal("failed to find if_statement in parsed AST")
		}

		cond := ifNode.ChildByFieldName("condition")
		if cond == nil {
			t.Fatalf("expected non-nil condition child on if_statement")
		}
		if cond.FieldName() != "condition" {
			t.Errorf("expected condition child FieldName() = %q, got %q", "condition", cond.FieldName())
		}

		cons := ifNode.ChildByFieldName("consequence")
		if cons == nil {
			t.Fatalf("expected non-nil consequence child on if_statement")
		}
		if cons.FieldName() != "consequence" {
			t.Errorf("expected consequence child FieldName() = %q, got %q", "consequence", cons.FieldName())
		}

		if missing := ifNode.ChildByFieldName("non_existent_field"); missing != nil {
			t.Errorf("expected nil for non-existent field, got %v", missing)
		}
	})
}
