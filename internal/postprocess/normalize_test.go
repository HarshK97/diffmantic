package postprocess

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

func TestNormalizeMovesByStructure(t *testing.T) {
	ms := engine.NewMapping()

	t.Run("demotes boilerplate if block across distant scope", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func f() {\n\tif err != nil {\n\t\treturn\n\t}\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 499) + "func g() {\n\tif err != nil {\n\t\treturn\n\t}\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcIf, err := testutil.FindNodeByText(srcTree, src, "if err != nil {\n\t\treturn\n\t}", "if_statement")
		if err != nil {
			t.Fatalf("find srcIf: %v", err)
		}
		dstIf, err := testutil.FindNodeByText(dstTree, dst, "if err != nil {\n\t\treturn\n\t}", "if_statement")
		if err != nil {
			t.Fatalf("find dstIf: %v", err)
		}

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcIf, DestNode: dstIf})

		result := normalizeMovesByStructure(es, ms)
		// Boilerplate if-block across 490 lines should be demoted to delete+insert
		if result.Size() != 2 {
			t.Fatalf("expected 2 actions (delete+insert) for demoted boilerplate, got %d", result.Size())
		}
		if result.Actions()[0].Type != actions.Delete || result.Actions()[1].Type != actions.Insert {
			t.Errorf("expected delete then insert, got %v and %v", result.Actions()[0].Type, result.Actions()[1].Type)
		}
	})

	t.Run("preserves declaration move", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func foo() {}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 499) + "func bar() {}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func foo() {}", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		dstFunc, err := testutil.FindNodeByText(dstTree, dst, "func bar() {}", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFunc: %v", err)
		}

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcFunc, DestNode: dstFunc})

		result := normalizeMovesByStructure(es, ms)
		if result.Size() != 1 || result.Actions()[0].Type != actions.Move {
			t.Errorf("expected declaration move to be preserved, got %d actions", result.Size())
		}
	})

	t.Run("suppresses orphaned update when paired move is demoted", func(t *testing.T) {
		// Chawathe emits Update + Move on the same node when labels differ.
		// When the Move is demoted, the Update must also be suppressed.
		src := []byte("const x = 'main';\n")
		dst := []byte(strings.Repeat("\n", 500) + "const y = '2.0.0';\n")
		srcTree, err := treesitter.Parse(src, "src.js")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.js")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcVal, err := testutil.FindNodeByText(srcTree, src, "'main'", "string")
		if err != nil {
			t.Fatalf("find srcVal: %v", err)
		}
		dstVal, err := testutil.FindNodeByText(dstTree, dst, "'2.0.0'", "string")
		if err != nil {
			t.Fatalf("find dstVal: %v", err)
		}

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Update, Node: srcVal, DestNode: dstVal})
		es.Add(actions.Action{Type: actions.Move, Node: srcVal, DestNode: dstVal})

		result := normalizeMovesByStructure(es, ms)
		for _, a := range result.Actions() {
			if a.Type == actions.Update {
				t.Error("expected orphaned Update to be suppressed when paired Move is demoted")
			}
		}
		// Should have Delete + Insert from the demoted Move, no Update.
		if result.Size() != 2 {
			t.Errorf("expected 2 actions (delete+insert), got %d", result.Size())
		}
	})

	t.Run("preserves sibling relocation within same parent", func(t *testing.T) {
		src := []byte("package main\nfunc f() {\n\tcall(argAlpha, argBeta)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}

		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		srcArg, err := testutil.FindNodeByText(srcTree, src, "argAlpha", "identifier")
		if err != nil {
			t.Fatalf("find srcArg: %v", err)
		}
		dstArg, err := testutil.FindNodeByText(srcTree, src, "argBeta", "identifier")
		if err != nil {
			t.Fatalf("find dstArg: %v", err)
		}
		parent := srcArg.Parent

		ms2 := engine.NewMapping()
		ms2.Add(srcFunc, srcFunc)
		ms2.Add(parent, parent)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcArg, DestNode: dstArg})

		result := normalizeMovesByStructure(es, ms2)
		if result.Size() != 1 || result.Actions()[0].Type != actions.Move {
			t.Errorf("expected sibling relocation to be preserved, got %d actions", result.Size())
		}
	})

	t.Run("preserves one-hop container-preserving reparent", func(t *testing.T) {
		// Value wrapped in a brand-new wrapper node, but the matched container is intact.
		src := []byte("package main\nfunc f() {\n\tcall(valItem)\n}\n")
		dst := []byte("package main\nfunc f() {\n\tcall((valItem))\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		dstFunc, err := testutil.FindNodeByText(dstTree, dst, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFunc: %v", err)
		}
		srcContainer, err := testutil.FindNodeByText(srcTree, src, "(valItem)", "argument_list")
		if err != nil {
			t.Fatalf("find srcContainer: %v", err)
		}
		dstContainer, err := testutil.FindNodeByText(dstTree, dst, "((valItem))", "argument_list")
		if err != nil {
			t.Fatalf("find dstContainer: %v", err)
		}
		srcVal, err := testutil.FindNodeByText(srcTree, src, "valItem", "identifier")
		if err != nil {
			t.Fatalf("find srcVal: %v", err)
		}
		dstVal, err := testutil.FindNodeByText(dstTree, dst, "valItem", "identifier")
		if err != nil {
			t.Fatalf("find dstVal: %v", err)
		}

		ms2 := engine.NewMapping()
		ms2.Add(srcFunc, dstFunc)
		ms2.Add(srcContainer, dstContainer)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcVal, DestNode: dstVal})

		result := normalizeMovesByStructure(es, ms2)
		if result.Size() != 1 || result.Actions()[0].Type != actions.Move {
			t.Errorf("expected one-hop reparent to be preserved, got %d actions", result.Size())
		}
	})

	t.Run("preserves intra-scope move with moderate drift", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func foo() {\n\tstmtA()\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 29) + "func foo() {\n\tstmtA()\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func foo()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		dstFunc, err := testutil.FindNodeByText(dstTree, dst, "func foo()", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFunc: %v", err)
		}
		srcStmt, err := testutil.FindNodeByText(srcTree, src, "stmtA()", "expression_statement")
		if err != nil {
			t.Fatalf("find srcStmt: %v", err)
		}
		dstStmt, err := testutil.FindNodeByText(dstTree, dst, "stmtA()", "expression_statement")
		if err != nil {
			t.Fatalf("find dstStmt: %v", err)
		}

		ms2 := engine.NewMapping()
		ms2.Add(srcFunc, dstFunc)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcStmt, DestNode: dstStmt})

		result := normalizeMovesByStructure(es, ms2)
		if result.Size() != 1 || result.Actions()[0].Type != actions.Move {
			t.Errorf("expected intra-scope move with drift=20 to be preserved, got %d actions", result.Size())
		}
	})

	t.Run("demotes cross-scope move with large drift and no mapped src decl", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func f1() {\n\tstmtA()\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 199) + "func f2() {\n\tstmtA()\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcStmt, err := testutil.FindNodeByText(srcTree, src, "stmtA()", "expression_statement")
		if err != nil {
			t.Fatalf("find srcStmt: %v", err)
		}
		dstStmt, err := testutil.FindNodeByText(dstTree, dst, "stmtA()", "expression_statement")
		if err != nil {
			t.Fatalf("find dstStmt: %v", err)
		}

		// No parent mapping: cross-scope with no mapped enclosing decl.
		ms2 := engine.NewMapping()

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcStmt, DestNode: dstStmt})

		result := normalizeMovesByStructure(es, ms2)
		if result.Size() == 1 && result.Actions()[0].Type == actions.Move {
			t.Error("expected cross-scope move with large drift and no mapped decl to be demoted")
		}
	})

	t.Run("demotes small inlined expression across different statements", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 18) + "func init() {\n\tpairCount := len(pairs)\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 23) + "func init() {\n\ts := len(pairs)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFn, err := testutil.FindNodeByText(srcTree, src, "func init()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFn: %v", err)
		}
		dstFn, err := testutil.FindNodeByText(dstTree, dst, "func init()", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFn: %v", err)
		}
		srcCall, err := testutil.FindNodeByText(srcTree, src, "len(pairs)", "call_expression")
		if err != nil {
			t.Fatalf("find srcCall: %v", err)
		}
		dstCall, err := testutil.FindNodeByText(dstTree, dst, "len(pairs)", "call_expression")
		if err != nil {
			t.Fatalf("find dstCall: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcFn, dstFn)
		ms.Add(srcCall, dstCall)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcCall, DestNode: dstCall})

		result := normalizeMovesByStructure(es, ms)
		if result.Size() != 2 {
			t.Fatalf("expected 2 actions (delete+insert) for small inlined expression, got %d", result.Size())
		}
		if result.Actions()[0].Type != actions.Delete || result.Actions()[1].Type != actions.Insert {
			t.Errorf("expected delete then insert, got %v and %v", result.Actions()[0].Type, result.Actions()[1].Type)
		}
	})

	t.Run("preserves substantial inlined call across different statements", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 18) + `func init() {
	v := format(
		a1, a2, a3, a4, a5,
		a6, a7, a8, a9, a10,
	)
}
`)
		dst := []byte("package main\n" + strings.Repeat("\n", 23) + `func init() {
	res := format(
		a1, a2, a3, a4, a5,
		a6, a7, a8, a9, a10,
	)
}
`)
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFn, err := testutil.FindNodeByText(srcTree, src, "func init()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFn: %v", err)
		}
		dstFn, err := testutil.FindNodeByText(dstTree, dst, "func init()", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFn: %v", err)
		}
		srcCall, err := testutil.FindNodeByText(srcTree, src, "format(\n\t\ta1, a2, a3, a4, a5,\n\t\ta6, a7, a8, a9, a10,\n\t)", "call_expression")
		if err != nil {
			t.Fatalf("find srcCall: %v", err)
		}
		dstCall, err := testutil.FindNodeByText(dstTree, dst, "format(\n\t\ta1, a2, a3, a4, a5,\n\t\ta6, a7, a8, a9, a10,\n\t)", "call_expression")
		if err != nil {
			t.Fatalf("find dstCall: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcFn, dstFn)
		ms.Add(srcCall, dstCall)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: srcCall, DestNode: dstCall})

		result := normalizeMovesByStructure(es, ms)
		if result.Size() != 1 || result.Actions()[0].Type != actions.Move {
			t.Fatalf("expected 1 Move action for substantial inlined call, got %d actions", result.Size())
		}
	})

	t.Run("non-move actions pass through unchanged", func(t *testing.T) {
		src := []byte("package main\nvar xVar int\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		node, err := testutil.FindNodeByText(srcTree, src, "xVar", "identifier")
		if err != nil {
			t.Fatalf("find node: %v", err)
		}

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Insert, Node: node})
		es.Add(actions.Action{Type: actions.Delete, Node: node})

		result := normalizeMovesByStructure(es, ms)
		if result.Size() != 2 {
			t.Errorf("expected non-move actions to pass through, got %d", result.Size())
		}
	})

	t.Run("nested move inside demoted ancestor move is suppressed", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func f() {\n\tvalFunc()\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 499) + "func g() {\n\tvalFunc()\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		parentSrc, err := testutil.FindNodeByText(srcTree, src, "valFunc()", "expression_statement")
		if err != nil {
			t.Fatalf("find parentSrc: %v", err)
		}
		childSrc, err := testutil.FindNodeByText(srcTree, src, "valFunc()", "call_expression")
		if err != nil {
			t.Fatalf("find childSrc: %v", err)
		}
		parentDst, err := testutil.FindNodeByText(dstTree, dst, "valFunc()", "expression_statement")
		if err != nil {
			t.Fatalf("find parentDst: %v", err)
		}
		childDst, err := testutil.FindNodeByText(dstTree, dst, "valFunc()", "call_expression")
		if err != nil {
			t.Fatalf("find childDst: %v", err)
		}

		msNested := engine.NewMapping()
		msNested.Add(parentSrc, parentDst)
		msNested.Add(childSrc, childDst)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: parentSrc, DestNode: parentDst})
		es.Add(actions.Action{Type: actions.Move, Node: childSrc, DestNode: childDst})

		result := normalizeMovesByStructure(es, msNested)
		if result.Size() != 2 {
			t.Fatalf("expected exactly 2 actions (Delete+Insert) after ancestor demotion, got %d", result.Size())
		}
		if idx := slices.IndexFunc(result.Actions(), func(a actions.Action) bool {
			return a.Type == actions.Move
		}); idx != -1 {
			a := result.Actions()[idx]
			t.Fatalf("expected no move actions to survive demotion of ancestor move, got %s on %s", a.Type, a.Node.Type)
		}
	})

	t.Run("nested move inside demoted ancestor wrapper is not suppressed and demotes to delete and insert", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func f() {\n\t_ = (checkNode)\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 499) + "func g() {\n\t_ = (checkNode)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		parentSrc, err := testutil.FindNodeByText(srcTree, src, "(checkNode)", "parenthesized_expression")
		if err != nil {
			t.Fatalf("find parentSrc: %v", err)
		}
		childSrc, err := testutil.FindNodeByText(srcTree, src, "checkNode", "identifier")
		if err != nil {
			t.Fatalf("find childSrc: %v", err)
		}
		parentDst, err := testutil.FindNodeByText(dstTree, dst, "(checkNode)", "parenthesized_expression")
		if err != nil {
			t.Fatalf("find parentDst: %v", err)
		}
		childDst, err := testutil.FindNodeByText(dstTree, dst, "checkNode", "identifier")
		if err != nil {
			t.Fatalf("find childDst: %v", err)
		}

		msNested := engine.NewMapping()
		msNested.Add(parentSrc, parentDst)
		msNested.Add(childSrc, childDst)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: parentSrc, DestNode: parentDst})
		es.Add(actions.Action{Type: actions.Move, Node: childSrc, DestNode: childDst})

		result := normalizeMovesByStructure(es, msNested)
		foundChildDelete := false
		foundChildInsert := false
		for _, a := range result.Actions() {
			if a.Node == childSrc && a.Type == actions.Delete {
				foundChildDelete = true
			}
			if a.Node == childDst && a.Type == actions.Insert {
				foundChildInsert = true
			}
		}
		if !foundChildDelete || !foundChildInsert {
			t.Errorf("expected childSrc to be demoted to delete and insert, got actions: %+v", result.Actions())
		}
	})

	t.Run("descendants without own move are evicted and demoted to full subtree delete and insert", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 99) + "func f() {\n" + strings.Repeat("\n", 9) + "\ttargetVar = min(v1, v2)\n" + strings.Repeat("\n", 39) + "}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 99) + "func f() {\n" + strings.Repeat("\n", 8) + "\tresVar := min(v1, v2)\n" + strings.Repeat("\n", 40) + "}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		declSrc, err := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find declSrc: %v", err)
		}
		declDst, err := testutil.FindNodeByText(dstTree, dst, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find declDst: %v", err)
		}
		parentSrc, err := testutil.FindNodeByText(srcTree, src, "min(v1, v2)", "expression_list")
		if err != nil {
			t.Fatalf("find parentSrc: %v", err)
		}
		parentDst, err := testutil.FindNodeByText(dstTree, dst, "min(v1, v2)", "expression_list")
		if err != nil {
			t.Fatalf("find parentDst: %v", err)
		}
		childSrc, err := testutil.FindNodeByText(srcTree, src, "min(v1, v2)", "call_expression")
		if err != nil {
			t.Fatalf("find childSrc: %v", err)
		}
		childDst, err := testutil.FindNodeByText(dstTree, dst, "min(v1, v2)", "call_expression")
		if err != nil {
			t.Fatalf("find childDst: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(declSrc, declDst)
		ms.Add(parentSrc, parentDst)
		ms.Add(childSrc, childDst)

		// Only parentSrc has a Move action in es (childSrc moves implicitly).
		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: parentSrc, DestNode: parentDst})

		result := normalizeMovesByStructure(es, ms)

		testutil.AssertUnmappedText(t, srcTree, src, ms.Src(), "min(v1, v2)", "call_expression")
		testutil.AssertUnmappedText(t, dstTree, dst, ms.Dst(), "min(v1, v2)", "call_expression")

		foundDeleteSubtree := false
		foundInsertSubtree := false
		for _, a := range result.Actions() {
			if a.Node == parentSrc && a.Type == actions.Delete && a.Subtree {
				foundDeleteSubtree = true
			}
			if a.Node == parentDst && a.Type == actions.Insert && a.Subtree {
				foundInsertSubtree = true
			}
			if a.Type == actions.Move {
				t.Errorf("unexpected move action survived: %+v", a)
			}
		}
		if !foundDeleteSubtree || !foundInsertSubtree {
			t.Errorf("expected parentSrc to demote with Subtree: true, got actions: %+v", result.Actions())
		}
	})
}

func TestShouldDemoteMove(t *testing.T) {
	r := rules.Get("go")

	t.Run("returns false for sibling relocation", func(t *testing.T) {
		src := []byte("package main\nfunc f() {\n\tcall(argAlpha, argBeta)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		srcNode, err := testutil.FindNodeByText(srcTree, src, "argAlpha", "identifier")
		if err != nil {
			t.Fatalf("find src: %v", err)
		}
		dstNode, err := testutil.FindNodeByText(srcTree, src, "argBeta", "identifier")
		if err != nil {
			t.Fatalf("find dst: %v", err)
		}
		parent := srcNode.Parent

		ms := engine.NewMapping()
		ms.Add(srcFunc, srcFunc)
		ms.Add(parent, parent)

		if shouldDemoteMove(srcNode, dstNode, ms, r) {
			t.Error("expected sibling relocation to not be demoted")
		}
	})

	t.Run("demotes sibling relocation across different enclosing scopes", func(t *testing.T) {
		src := []byte("package main\nfunc funcA() {\n\t_ = varAlpha + 1\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 499) + "func funcB() {\n\t_ = varBeta + 1\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		parent1, err := testutil.FindNodeByText(srcTree, src, "varAlpha + 1", "binary_expression")
		if err != nil {
			t.Fatalf("find parent1: %v", err)
		}
		srcNode, err := testutil.FindNodeByText(srcTree, src, "varAlpha", "identifier")
		if err != nil {
			t.Fatalf("find srcNode: %v", err)
		}
		parent2, err := testutil.FindNodeByText(dstTree, dst, "varBeta + 1", "binary_expression")
		if err != nil {
			t.Fatalf("find parent2: %v", err)
		}
		dstNode, err := testutil.FindNodeByText(dstTree, dst, "varBeta", "identifier")
		if err != nil {
			t.Fatalf("find dstNode: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(parent1, parent2)

		if !shouldDemoteMove(srcNode, dstNode, ms, r) {
			t.Error("expected sibling relocation across different enclosing functions to be demoted")
		}
	})

	t.Run("returns false for declaration move", func(t *testing.T) {
		src := []byte("package main\nfunc foo() {}\n")
		dst := []byte("package main\nfunc bar() {}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func foo() {}", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		dstFunc, err := testutil.FindNodeByText(dstTree, dst, "func bar() {}", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFunc: %v", err)
		}

		ms := engine.NewMapping()

		if shouldDemoteMove(srcFunc, dstFunc, ms, r) {
			t.Error("expected declaration move to not be demoted")
		}
	})

	t.Run("returns true for boilerplate if block across distant scope", func(t *testing.T) {
		src := []byte("package main\n" + strings.Repeat("\n", 9) + "func f() {\n\tif err != nil {\n\t\treturn\n\t}\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 499) + "func g() {\n\tif err != nil {\n\t\treturn\n\t}\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcIf, err := testutil.FindNodeByText(srcTree, src, "if err != nil {\n\t\treturn\n\t}", "if_statement")
		if err != nil {
			t.Fatalf("find srcIf: %v", err)
		}
		dstIf, err := testutil.FindNodeByText(dstTree, dst, "if err != nil {\n\t\treturn\n\t}", "if_statement")
		if err != nil {
			t.Fatalf("find dstIf: %v", err)
		}

		ms := engine.NewMapping()

		if !shouldDemoteMove(srcIf, dstIf, ms, r) {
			t.Error("expected boilerplate if block across distant scope to be demoted")
		}
	})

	t.Run("returns false for nil arguments", func(t *testing.T) {
		src := []byte("package main\nvar xVar int\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		node, err := testutil.FindNodeByText(srcTree, src, "xVar", "identifier")
		if err != nil {
			t.Fatalf("find node: %v", err)
		}

		ms := engine.NewMapping()
		if shouldDemoteMove(nil, node, ms, r) {
			t.Error("expected false for nil src")
		}
		if shouldDemoteMove(node, nil, ms, r) {
			t.Error("expected false for nil dst")
		}
		if shouldDemoteMove(node, node, nil, r) {
			t.Error("expected false for nil mapping")
		}
		if shouldDemoteMove(node, node, ms, nil) {
			t.Error("expected false for nil rules")
		}
	})

	t.Run("returns true for cross-scope move with asymmetric destination mass", func(t *testing.T) {
		// Large src call with 40 arguments, tiny dst call with 1 argument across distant scopes (line 10 vs 350)
		srcArgs := make([]string, 40)
		for i := range srcArgs {
			srcArgs[i] = fmt.Sprintf("arg%d", i)
		}
		src := []byte("package main\nfunc funcA() {\n\tbigCall(" + strings.Join(srcArgs, ", ") + ")\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 350) + "func funcB() {\n\tsmallCall(argX)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcCall, err := testutil.FindNodeByText(srcTree, src, "bigCall("+strings.Join(srcArgs, ", ")+")", "call_expression")
		if err != nil {
			t.Fatalf("find srcCall: %v", err)
		}
		dstCall, err := testutil.FindNodeByText(dstTree, dst, "smallCall(argX)", "call_expression")
		if err != nil {
			t.Fatalf("find dstCall: %v", err)
		}

		ms := engine.NewMapping()
		if !shouldDemoteMove(srcCall, dstCall, ms, r) {
			t.Error("expected cross-scope move with tiny destination to be demoted via bidirectional scoring")
		}
	})

	t.Run("returns false for cross-scope move with substantial mass on both ends", func(t *testing.T) {
		// Substantial mass (80 arguments across multiple lines) on both ends clears the cross-scope drift penalty.
		args := make([]string, 80)
		for i := range args {
			args[i] = fmt.Sprintf("arg%d", i)
		}
		src := []byte("package main\nfunc funcA() {\n\tbigCall(\n\t\t" + strings.Join(args, ",\n\t\t") + ",\n\t)\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 350) + "func funcB() {\n\tbigCall(\n\t\t" + strings.Join(args, ",\n\t\t") + ",\n\t)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcCall, err := testutil.FindNodeByText(srcTree, src, "bigCall(\n\t\t"+strings.Join(args, ",\n\t\t")+",\n\t)", "call_expression")
		if err != nil {
			t.Fatalf("find srcCall: %v", err)
		}
		dstCall, err := testutil.FindNodeByText(dstTree, dst, "bigCall(\n\t\t"+strings.Join(args, ",\n\t\t")+",\n\t)", "call_expression")
		if err != nil {
			t.Fatalf("find dstCall: %v", err)
		}

		ms := engine.NewMapping()
		if shouldDemoteMove(srcCall, dstCall, ms, r) {
			t.Error("expected cross-scope move with substantial mass on both ends to be preserved")
		}
	})

	t.Run("demotes wrapper/block moves when no child moves with them into destination", func(t *testing.T) {
		src := []byte("package main\nfunc f() {\n\t_ = (a && b)\n}\n")
		dst := []byte("package main\nfunc g() {\n\t_ = (c && d)\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcParen, err := testutil.FindNodeByText(srcTree, src, "(a && b)", "parenthesized_expression")
		if err != nil {
			t.Fatalf("find srcParen: %v", err)
		}
		dstParen, err := testutil.FindNodeByText(dstTree, dst, "(c && d)", "parenthesized_expression")
		if err != nil {
			t.Fatalf("find dstParen: %v", err)
		}
		srcBin, err := testutil.FindNodeByText(srcTree, src, "a && b", "binary_expression")
		if err != nil {
			t.Fatalf("find srcBin: %v", err)
		}
		dstBin, err := testutil.FindNodeByText(dstTree, dst, "c && d", "binary_expression")
		if err != nil {
			t.Fatalf("find dstBin: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcParen, dstParen)
		ms.Add(srcBin, dstBin)

		// Only the wrapper and internal binary_expression match, no leaf expressions/identifiers.
		if !shouldDemoteMove(srcParen, dstParen, ms, r) {
			t.Error("expected empty wrapper move with no substantive child to be demoted")
		}
	})

	t.Run("preserves wrapper move when substantive leaf moves with it into destination", func(t *testing.T) {
		src := []byte("package main\nfunc f() {\n\tcall((fooItem))\n}\n")
		dst := []byte("package main\nfunc f() {\n\tcall((fooItem))\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcFunc, err := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find srcFunc: %v", err)
		}
		dstFunc, err := testutil.FindNodeByText(dstTree, dst, "func f()", "function_declaration")
		if err != nil {
			t.Fatalf("find dstFunc: %v", err)
		}
		parent1, err := testutil.FindNodeByText(srcTree, src, "((fooItem))", "argument_list")
		if err != nil {
			t.Fatalf("find parent1: %v", err)
		}
		parent2, err := testutil.FindNodeByText(dstTree, dst, "((fooItem))", "argument_list")
		if err != nil {
			t.Fatalf("find parent2: %v", err)
		}
		srcParen, err := testutil.FindNodeByText(srcTree, src, "(fooItem)", "parenthesized_expression")
		if err != nil {
			t.Fatalf("find srcParen: %v", err)
		}
		dstParen, err := testutil.FindNodeByText(dstTree, dst, "(fooItem)", "parenthesized_expression")
		if err != nil {
			t.Fatalf("find dstParen: %v", err)
		}
		srcIdent, err := testutil.FindNodeByText(srcTree, src, "fooItem", "identifier")
		if err != nil {
			t.Fatalf("find srcIdent: %v", err)
		}
		dstIdent, err := testutil.FindNodeByText(dstTree, dst, "fooItem", "identifier")
		if err != nil {
			t.Fatalf("find dstIdent: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcFunc, dstFunc)
		ms.Add(parent1, parent2)
		ms.Add(srcParen, dstParen)
		ms.Add(srcIdent, dstIdent)

		if shouldDemoteMove(srcParen, dstParen, ms, r) {
			t.Error("expected wrapper move with surviving substantive child to be preserved")
		}
	})

	t.Run("demotes cross-scope container move with low retention", func(t *testing.T) {
		srcLines := make([]string, 20)
		dstLines := make([]string, 20)
		for i := range 20 {
			srcLines[i] = fmt.Sprintf("\t\t_ = src_%02d", i)
			dstLines[i] = fmt.Sprintf("\t\t_ = dst_%02d", i)
		}
		src := []byte("package main\nfunc f1() {\n\t{\n" + strings.Join(srcLines, "\n") + "\n\t}\n}\n")
		dst := []byte("package main\nfunc f2() {\n\t{\n" + strings.Join(dstLines, "\n") + "\n\t}\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBlock, err := testutil.FindNodeByText(srcTree, src, "{\n"+strings.Join(srcLines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find srcBlock: %v", err)
		}
		dstBlock, err := testutil.FindNodeByText(dstTree, dst, "{\n"+strings.Join(dstLines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find dstBlock: %v", err)
		}
		src0, err := testutil.FindNodeByText(srcTree, src, "src_00", "identifier")
		if err != nil {
			t.Fatalf("find src0: %v", err)
		}
		dst0, err := testutil.FindNodeByText(dstTree, dst, "dst_00", "identifier")
		if err != nil {
			t.Fatalf("find dst0: %v", err)
		}
		src1, err := testutil.FindNodeByText(srcTree, src, "src_01", "identifier")
		if err != nil {
			t.Fatalf("find src1: %v", err)
		}
		dst1, err := testutil.FindNodeByText(dstTree, dst, "dst_01", "identifier")
		if err != nil {
			t.Fatalf("find dst1: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcBlock, dstBlock)
		// Map only 2 out of 20 leaves (10% retention < 25%).
		ms.Add(src0, dst0)
		ms.Add(src1, dst1)

		if !shouldDemoteMove(srcBlock, dstBlock, ms, r) {
			t.Error("expected cross-scope container move with low retention (10%) to be demoted")
		}
	})

	t.Run("preserves cross-scope container move with high retention", func(t *testing.T) {
		lines := make([]string, 20)
		for i := range 20 {
			lines[i] = fmt.Sprintf("\t\tval_%02d++", i)
		}
		src := []byte("package main\nfunc f1() {\n\t{\n" + strings.Join(lines, "\n") + "\n\t}\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 25) + "func f2() {\n\t{\n" + strings.Join(lines, "\n") + "\n\t}\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBlock, err := testutil.FindNodeByText(srcTree, src, "{\n"+strings.Join(lines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find srcBlock: %v", err)
		}
		dstBlock, err := testutil.FindNodeByText(dstTree, dst, "{\n"+strings.Join(lines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find dstBlock: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcBlock, dstBlock)
		// Map 18 out of 20 leaves (90% retention >= 25%).
		for i := range 18 {
			sNode, err := testutil.FindNodeByText(srcTree, src, fmt.Sprintf("val_%02d", i), "identifier")
			if err != nil {
				t.Fatalf("find val_%02d: %v", i, err)
			}
			dNode, err := testutil.FindNodeByText(dstTree, dst, fmt.Sprintf("val_%02d", i), "identifier")
			if err != nil {
				t.Fatalf("find val_%02d: %v", i, err)
			}
			ms.Add(sNode, dNode)
		}

		if shouldDemoteMove(srcBlock, dstBlock, ms, r) {
			t.Error("expected cross-scope container move with high retention (90%) to be preserved")
		}
	})

	t.Run("anchor protection preserves high-value node despite cascade eviction", func(t *testing.T) {
		lines := make([]string, 20)
		for i := range 20 {
			lines[i] = fmt.Sprintf("\t\t_ = xVar_%02d", i)
		}
		src := []byte("package main\nfunc handlerA() {\n\t{\n" + strings.Join(lines, "\n") + "\n\t}\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 200) + "func handlerB() {\n\t{\n" + strings.Join(lines, "\n") + "\n\t}\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBlock, err := testutil.FindNodeByText(srcTree, src, "{\n"+strings.Join(lines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find srcBlock: %v", err)
		}
		dstBlock, err := testutil.FindNodeByText(dstTree, dst, "{\n"+strings.Join(lines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find dstBlock: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcBlock, dstBlock)
		srcLeaves := make([]*treesitter.ASTNode, 20)
		dstLeaves := make([]*treesitter.ASTNode, 20)
		for i := range 20 {
			sNode, err := testutil.FindNodeByText(srcTree, src, fmt.Sprintf("xVar_%02d", i), "identifier")
			if err != nil {
				t.Fatalf("find xVar_%02d: %v", i, err)
			}
			dNode, err := testutil.FindNodeByText(dstTree, dst, fmt.Sprintf("xVar_%02d", i), "identifier")
			if err != nil {
				t.Fatalf("find xVar_%02d: %v", i, err)
			}
			srcLeaves[i] = sNode
			dstLeaves[i] = dNode
			ms.Add(sNode, dNode)
		}

		// Evict 8 of 20 leaves: retention drops from 100% to 60%.
		evicted := make(map[*treesitter.ASTNode]struct{})
		for i := range 8 {
			evicted[srcLeaves[i]] = struct{}{}
			evicted[dstLeaves[i]] = struct{}{}
		}

		if shouldDemoteMove(srcBlock, dstBlock, ms, r, evicted) {
			t.Error("expected anchor move (score >= 30 with intrinsic retention 100%) to resist cascade demotion")
		}
	})

	t.Run("anchor protection does not exempt node when cascade caused no retention loss", func(t *testing.T) {
		lines := make([]string, 8)
		for i := range 8 {
			lines[i] = fmt.Sprintf("\t\t_ = xVal%d", i)
		}
		src := []byte("package main\nfunc handlerA() {\n\t{\n" + strings.Join(lines, "\n") + "\n\t}\n}\n")
		dst := []byte("package main\n" + strings.Repeat("\n", 200) + "func handlerB() {\n\t{\n" + strings.Join(lines, "\n") + "\n\t}\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBlock, err := testutil.FindNodeByText(srcTree, src, "{\n"+strings.Join(lines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find srcBlock: %v", err)
		}
		dstBlock, err := testutil.FindNodeByText(dstTree, dst, "{\n"+strings.Join(lines, "\n")+"\n\t}", "block")
		if err != nil {
			t.Fatalf("find dstBlock: %v", err)
		}

		ms := engine.NewMapping()
		ms.Add(srcBlock, dstBlock)
		for i := range 8 {
			sNode, err := testutil.FindNodeByText(srcTree, src, fmt.Sprintf("xVal%d", i), "identifier")
			if err != nil {
				t.Fatalf("find xVal%d: %v", i, err)
			}
			dNode, err := testutil.FindNodeByText(dstTree, dst, fmt.Sprintf("xVal%d", i), "identifier")
			if err != nil {
				t.Fatalf("find xVal%d: %v", i, err)
			}
			ms.Add(sNode, dNode)
		}

		unrelatedCode := []byte("package main\nvar unrelatedVar int\n")
		unrelatedTree, err := treesitter.Parse(unrelatedCode, "unrelated.go")
		if err != nil {
			t.Fatalf("parse unrelated: %v", err)
		}
		unrelatedNode, err := testutil.FindNodeByText(unrelatedTree, unrelatedCode, "unrelatedVar", "identifier")
		if err != nil {
			t.Fatalf("find unrelated: %v", err)
		}
		evicted := map[*treesitter.ASTNode]struct{}{unrelatedNode: {}}

		// Node had 0 cascade degradation (retention == preEvictionRetention == 1.0),
		// so anchor protection must not exempt it from score < threshold demotion.
		if !shouldDemoteMove(srcBlock, dstBlock, ms, r, evicted) {
			t.Error("expected move below threshold without cascade degradation to be demoted")
		}
	})

	t.Run("demotes hollow one-hop wrapper reparent with zero surviving payload leaves", func(t *testing.T) {
		oldSrc := []byte(`package main

type Node struct {
	Children []*Node
}

func check(isDecl bool, src, dst *Node, r, ms any) bool {
	if !isDecl && len(src.Children) > 0 && hasPayloadLeaves(src, r) && hasMappedDescendantIn(src, dst, ms) {
		return true
	}
	return false
}
`)
		newSrc := []byte(`package main

type Node struct {
	Children []*Node
}

func check(isDecl bool, src, dst *Node, r, ms any) bool {
	if len(src.Children) > 0 && (hasPayloadLeaves(src, r) || hasPayloadLeaves(dst, r)) && hasMappedDescendantIn(src, dst, ms) {
		return true
	}
	return false
}
`)
		srcTree, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil || srcTree.HasError || srcTree.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcTree.ParseErrorCount)
		}
		dstTree, err := treesitter.Parse(newSrc, "new.go")
		if err != nil || dstTree.HasError || dstTree.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstTree.ParseErrorCount)
		}

		mustFind := func(tree *treesitter.ASTNode, src []byte, text, typ string) *treesitter.ASTNode {
			t.Helper()
			n, err := testutil.FindNodeByText(tree, src, text, typ)
			if err != nil {
				t.Fatalf("find %s (%s): %v", text, typ, err)
			}
			return n
		}

		srcFunc := mustFind(srcTree, oldSrc, "func check(isDecl bool, src, dst *Node, r, ms any) bool", "function_declaration")
		dstFunc := mustFind(dstTree, newSrc, "func check(isDecl bool, src, dst *Node, r, ms any) bool", "function_declaration")
		srcParent := mustFind(srcTree, oldSrc, "!isDecl && len(src.Children) > 0 && hasPayloadLeaves(src, r)", "binary_expression")
		dstParent := mustFind(dstTree, newSrc, "len(src.Children) > 0 && (hasPayloadLeaves(src, r) || hasPayloadLeaves(dst, r))", "binary_expression")
		srcLeft := mustFind(srcTree, oldSrc, "!isDecl && len(src.Children) > 0", "binary_expression")
		dstInnerOr := mustFind(dstTree, newSrc, "hasPayloadLeaves(src, r) || hasPayloadLeaves(dst, r)", "binary_expression")
		srcLen := mustFind(srcTree, oldSrc, "len(src.Children) > 0", "binary_expression")
		dstLen := mustFind(dstTree, newSrc, "len(src.Children) > 0", "binary_expression")
		srcPayload := mustFind(srcTree, oldSrc, "hasPayloadLeaves(src, r)", "call_expression")
		dstPayload := mustFind(dstTree, newSrc, "hasPayloadLeaves(src, r)", "call_expression")

		ms := engine.NewMapping()
		ms.Add(srcTree.Root(), dstTree.Root())
		ms.Add(srcFunc, dstFunc)
		ms.Add(srcParent, dstParent)
		ms.Add(srcLeft, dstInnerOr)
		ms.Add(srcLen, dstLen)
		ms.Add(srcPayload, dstPayload)

		if !shouldDemoteMove(srcLeft, dstInnerOr, ms, r) {
			t.Fatalf("expected hollow one-hop wrapper reparent move (%s -> %s) with zero surviving payload leaves to be demoted",
				srcLeft.Type, dstInnerOr.Type)
		}
	})
}

func TestNormalizeMovesByStructure_ScopedEviction(t *testing.T) {
	// Container t1 moves across statements to dst1, but contains a substantial child call c1 mapped to c2 elsewhere.
	src := []byte("package main\n" + strings.Repeat("\n", 9) + `func f() {
	_ = (format(
		a1, a2, a3, a4, a5,
		a6, a7, a8, a9, a10,
	))
}
`)
	dst := []byte("package main\n" + strings.Repeat("\n", 49) + `func f() {
	_ = (empty())
` + strings.Repeat("\n", 50) + `	format(
		a1, a2, a3, a4, a5,
		a6, a7, a8, a9, a10,
	)
}
`)
	srcTree, err := treesitter.Parse(src, "src.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstTree, err := treesitter.Parse(dst, "dst.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	srcFunc, err := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
	if err != nil {
		t.Fatalf("find srcFunc: %v", err)
	}
	dstFunc, err := testutil.FindNodeByText(dstTree, dst, "func f()", "function_declaration")
	if err != nil {
		t.Fatalf("find dstFunc: %v", err)
	}

	callText := "format(\n\t\ta1, a2, a3, a4, a5,\n\t\ta6, a7, a8, a9, a10,\n\t)"
	c1, err := testutil.FindNodeByText(srcTree, src, callText, "call_expression")
	if err != nil {
		t.Fatalf("find c1: %v", err)
	}
	t1, err := testutil.FindNodeByText(srcTree, src, "("+callText+")", "parenthesized_expression")
	if err != nil {
		t.Fatalf("find t1: %v", err)
	}
	dst1, err := testutil.FindNodeByText(dstTree, dst, "(empty())", "parenthesized_expression")
	if err != nil {
		t.Fatalf("find dst1: %v", err)
	}
	c2, err := testutil.FindNodeByText(dstTree, dst, callText, "call_expression")
	if err != nil {
		t.Fatalf("find c2: %v", err)
	}

	ms := engine.NewMapping()
	ms.Add(srcFunc, dstFunc)
	ms.Add(t1, dst1)
	ms.Add(c1, c2)

	es := actions.NewEditScript()
	es.Add(actions.Action{Type: actions.Move, Node: t1, DestNode: dst1})
	es.Add(actions.Action{Type: actions.Move, Node: c1, DestNode: c2})

	result := normalizeMovesByStructure(es, ms)

	testutil.AssertMappedText(t, srcTree, dstTree, src, dst, ms.Src(), callText, callText)

	var c1Moved bool
	for _, a := range result.Actions() {
		if a.Node == c1 && a.Type == actions.Move {
			c1Moved = true
		}
		if a.Node == t1 && a.Type == actions.Delete && a.Subtree {
			t.Errorf("expected demoted container delete to have Subtree: false, got true")
		}
	}
	if !c1Moved {
		t.Errorf("expected survivor child Move action to be preserved")
	}
}

func TestNormalizeMovesByStructure_EmitsDeleteForEvictedDescendantsWhenNonSubtree(t *testing.T) {
	// Moving c1 out of t1 (and c0 into dst1) keeps the demoted container's Delete
	// and Insert non-subtree. Evicted children like opSrc/opDst that stayed inside
	// the container still need their own Delete and Insert actions.
	src := []byte("package main\n" + strings.Repeat("\n", 9) + `func f() {
	_ = survivorVar && true
}
func f0() {
	_ = survivor2Var
}
`)
	dst := []byte("package main\n" + strings.Repeat("\n", 49) + `func g() {
	_ = survivor2Var && true
}
func g2() {
` + strings.Repeat("\n", 29) + `	_ = survivorVar
}
`)
	srcTree, err := treesitter.Parse(src, "src.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstTree, err := treesitter.Parse(dst, "dst.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	t1, err := testutil.FindNodeByText(srcTree, src, "survivorVar && true", "binary_expression")
	if err != nil {
		t.Fatalf("find t1: %v", err)
	}
	c1, err := testutil.FindNodeByText(srcTree, src, "survivorVar", "identifier")
	if err != nil {
		t.Fatalf("find c1: %v", err)
	}
	opSrc, err := testutil.FindNodeByText(srcTree, src, "true", "true")
	if err != nil {
		t.Fatalf("find opSrc: %v", err)
	}
	c0, err := testutil.FindNodeByText(srcTree, src, "survivor2Var", "identifier")
	if err != nil {
		t.Fatalf("find c0: %v", err)
	}

	dst1, err := testutil.FindNodeByText(dstTree, dst, "survivor2Var && true", "binary_expression")
	if err != nil {
		t.Fatalf("find dst1: %v", err)
	}
	c3, err := testutil.FindNodeByText(dstTree, dst, "survivor2Var", "identifier")
	if err != nil {
		t.Fatalf("find c3: %v", err)
	}
	opDst, err := testutil.FindNodeByText(dstTree, dst, "true", "true")
	if err != nil {
		t.Fatalf("find opDst: %v", err)
	}
	c2, err := testutil.FindNodeByText(dstTree, dst, "survivorVar", "identifier")
	if err != nil {
		t.Fatalf("find c2: %v", err)
	}

	ms := engine.NewMapping()
	ms.Add(t1, dst1)
	ms.Add(opSrc, opDst)
	ms.Add(c1, c2)
	ms.Add(c0, c3)

	es := actions.NewEditScript()
	es.Add(actions.Action{Type: actions.Move, Node: t1, DestNode: dst1})
	es.Add(actions.Action{Type: actions.Move, Node: c1, DestNode: c2})
	es.Add(actions.Action{Type: actions.Move, Node: c0, DestNode: c3})

	result := normalizeMovesByStructure(es, ms)

	opDeleted := slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == opSrc && a.Type == actions.Delete
	})
	opInserted := slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == opDst && a.Type == actions.Insert
	})

	if !opDeleted {
		t.Errorf("normalizeMovesByStructure() missing Delete for opSrc; got actions = %+v", result.Actions())
	}
	if !opInserted {
		t.Errorf("normalizeMovesByStructure() missing Insert for opDst; got actions = %+v", result.Actions())
	}
	testutil.AssertUnmappedText(t, srcTree, src, ms.Src(), "true", "true")
}

func TestNormalizeMovesByStructure_TrivialJumpBlockDemoted(t *testing.T) {
	// A breakaway trivial jump block ({ return }) in another scope should not move on its own.
	src := []byte("package main\n" + strings.Repeat("\n", 9) + "func f() {\n\t{\n\t\treturn\n\t}\n}\n")
	dst := []byte("package main\n" + strings.Repeat("\n", 99) + "func g() {\n\t{\n\t\treturn\n\t}\n}\n")
	srcTree, err := treesitter.Parse(src, "src.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstTree, err := treesitter.Parse(dst, "dst.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	block1, err := testutil.FindNodeByText(srcTree, src, "{\n\t\treturn\n\t}", "block")
	if err != nil {
		t.Fatalf("find block1: %v", err)
	}
	retStmt1, err := testutil.FindNodeByText(srcTree, src, "return", "return_statement")
	if err != nil {
		t.Fatalf("find retStmt1: %v", err)
	}
	block2, err := testutil.FindNodeByText(dstTree, dst, "{\n\t\treturn\n\t}", "block")
	if err != nil {
		t.Fatalf("find block2: %v", err)
	}
	retStmt2, err := testutil.FindNodeByText(dstTree, dst, "return", "return_statement")
	if err != nil {
		t.Fatalf("find retStmt2: %v", err)
	}

	ms := engine.NewMapping()
	ms.Add(block1, block2)
	ms.Add(retStmt1, retStmt2)

	es := actions.NewEditScript()
	es.Add(actions.Action{Type: actions.Move, Node: block1, DestNode: block2})

	// Boilerplate penalty knocks the score to 1 (below the threshold of 20), forcing delete+insert.
	result := normalizeMovesByStructure(es, ms)

	hasMove := slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == block1 && a.Type == actions.Move
	})
	hasDelete := slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == block1 && a.Type == actions.Delete
	})
	hasInsert := slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == block2 && a.Type == actions.Insert
	})

	if hasMove {
		t.Errorf("expected breakaway trivial jump block move to be demoted, but Move action survived")
	}
	if !hasDelete || !hasInsert {
		t.Errorf("expected trivial jump block to be demoted to Delete+Insert, got delete=%v, insert=%v", hasDelete, hasInsert)
	}
}

func TestNormalizeMovesByStructure_HollowLoopDemotedAcrossScopes(t *testing.T) {
	// Even if the loop header matches across functions, drop the move if the body was completely wiped out.
	src := []byte("package main\n" + strings.Repeat("\n", 159) + "func f() {\n\tfor idxVar := range actList {\n\t\tdeadLogic()\n\t}\n}\n")
	dst := []byte("package main\n" + strings.Repeat("\n", 475) + "func g() {\n\tfor idxVar := range actList {\n\t\tbrandNewLogic()\n\t}\n}\n")
	srcTree, err := treesitter.Parse(src, "src.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstTree, err := treesitter.Parse(dst, "dst.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	forStmt1, err := testutil.FindNodeByText(srcTree, src, "for idxVar := range actList {\n\t\tdeadLogic()\n\t}", "for_statement")
	if err != nil {
		t.Fatalf("find forStmt1: %v", err)
	}
	rangeClause1, err := testutil.FindNodeByText(srcTree, src, "idxVar := range actList", "range_clause")
	if err != nil {
		t.Fatalf("find rangeClause1: %v", err)
	}
	srcA, err := testutil.FindNodeByText(srcTree, src, "idxVar", "identifier")
	if err != nil {
		t.Fatalf("find srcA: %v", err)
	}
	srcActions, err := testutil.FindNodeByText(srcTree, src, "actList", "identifier")
	if err != nil {
		t.Fatalf("find srcActions: %v", err)
	}

	forStmt2, err := testutil.FindNodeByText(dstTree, dst, "for idxVar := range actList {\n\t\tbrandNewLogic()\n\t}", "for_statement")
	if err != nil {
		t.Fatalf("find forStmt2: %v", err)
	}
	rangeClause2, err := testutil.FindNodeByText(dstTree, dst, "idxVar := range actList", "range_clause")
	if err != nil {
		t.Fatalf("find rangeClause2: %v", err)
	}
	dstA, err := testutil.FindNodeByText(dstTree, dst, "idxVar", "identifier")
	if err != nil {
		t.Fatalf("find dstA: %v", err)
	}
	dstActions, err := testutil.FindNodeByText(dstTree, dst, "actList", "identifier")
	if err != nil {
		t.Fatalf("find dstActions: %v", err)
	}

	ms := engine.NewMapping()
	ms.Add(forStmt1, forStmt2)
	ms.Add(rangeClause1, rangeClause2)
	ms.Add(srcA, dstA)
	ms.Add(srcActions, dstActions)
	// Only the loop header is mapped, body has 0% retention.

	es := actions.NewEditScript()
	es.Add(actions.Action{Type: actions.Move, Node: forStmt1, DestNode: forStmt2})

	result := normalizeMovesByStructure(es, ms)

	if slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == forStmt1 && a.Type == actions.Move
	}) {
		t.Errorf("expected hollow loop move with 0%% body retention to be demoted, but Move survived")
	}
}

func TestNormalizeMovesByStructure_LoopExtractionPreserved(t *testing.T) {
	// Moving a loop out to a helper function should stay a Move when its body logic survives.
	src := []byte(`package main
func f() {
	for idxVar := range listItems {
		stepOne()
		stepTwo()
		stepThree()
		stepFour()
		stepFive()
		stepSix()
	}
}
`)
	dst := []byte(`package main
func helper() {
	for idxVar := range listItems {
		stepOne()
		stepTwo()
		stepThree()
		stepFour()
		stepFive()
		stepSix()
	}
}
`)
	srcTree, err := treesitter.Parse(src, "src.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstTree, err := treesitter.Parse(dst, "dst.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	forStmt1, err := testutil.FindNodeByText(srcTree, src, "for idxVar := range listItems {\n\t\tstepOne()\n\t\tstepTwo()\n\t\tstepThree()\n\t\tstepFour()\n\t\tstepFive()\n\t\tstepSix()\n\t}", "for_statement")
	if err != nil {
		t.Fatalf("find forStmt1: %v", err)
	}
	forStmt2, err := testutil.FindNodeByText(dstTree, dst, "for idxVar := range listItems {\n\t\tstepOne()\n\t\tstepTwo()\n\t\tstepThree()\n\t\tstepFour()\n\t\tstepFive()\n\t\tstepSix()\n\t}", "for_statement")
	if err != nil {
		t.Fatalf("find forStmt2: %v", err)
	}

	ms := engine.NewMapping()
	ms.Add(forStmt1, forStmt2)
	srcNodes := forStmt1.Descendants()
	dstNodes := forStmt2.Descendants()
	for i := range min(len(srcNodes), len(dstNodes)) {
		ms.Add(srcNodes[i], dstNodes[i])
	}

	es := actions.NewEditScript()
	es.Add(actions.Action{Type: actions.Move, Node: forStmt1, DestNode: forStmt2})

	result := normalizeMovesByStructure(es, ms)

	if !slices.ContainsFunc(result.Actions(), func(a actions.Action) bool {
		return a.Node == forStmt1 && a.Type == actions.Move
	}) {
		t.Errorf("expected extracted loop with 100%% surviving body to be preserved as Move")
	}
}

func TestNormalizeMovesByStructure_DemotesHollowExpressionMoveWhenDescendantsEvicted(t *testing.T) {
	src := []byte(`package test
func isDeclarationHeader(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	enc := GetEnclosingDeclaration(n)
	if enc == nil {
		return false
	}
	body := findBodyBlock(enc, r)
	if body != nil && (body == n || body.Contains(n)) {
		return false
	}
	return true
}
`)

	dst := []byte(`package test
func isDeclarationHeader(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r == nil {
		r = rulesFor(n)
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		isContainer := (r != nil && r.IsContainerDeclaration(curr.Type)) ||
			(r == nil && rules.IsContainerDeclaration(curr.Type))
		if isContainer {
			body := findBodyBlock(curr, r)
			if body == nil {
				return false
			}
			return body != n && !body.Contains(n)
		}
	}
	return false
}
`)

	srcAST, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatalf("failed to parse src: %v", err)
	}
	dstAST, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatalf("failed to parse dst: %v", err)
	}

	part := engine.NewLinePartition(src, dst)
	matchResult := engine.Match(srcAST, dstAST, src, dst, part)
	script := actions.GenerateEditScript(srcAST, dstAST, matchResult.Mappings)
	normalized := Run(script, matchResult.Mappings, srcAST, dstAST)

	hasHollowMove := slices.ContainsFunc(normalized.Actions(), func(a actions.Action) bool {
		return a.Type == actions.Move && a.Node.Type == "binary_expression"
	})
	if hasHollowMove {
		t.Errorf("expected binary_expression move to be demoted after descendants were evicted, but found an active Move")
	}
}

func TestNormalizeMoves_DemotesHollowCallAndArgumentList(t *testing.T) {
	// When sort.SliceStable(...) falsely matches cmp.Or(...) and only their empty
	// argument lists get mapped, drop both moves so we don't leave an empty "()" move behind.
	src := []byte(`package main
func f() {
	sort.SliceStable(scored, func() bool { return true })
}
`)
	dst := []byte(`package main
func g() bool {
	return cmp.Or(xVar, yVar)
}
`)
	srcTree, err := treesitter.Parse(src, "src.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstTree, err := treesitter.Parse(dst, "dst.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	srcRoot, err := testutil.FindNodeByText(srcTree, src, "{\n\tsort.SliceStable(scored, func() bool { return true })\n}", "block")
	if err != nil {
		t.Fatalf("find srcRoot: %v", err)
	}
	dstRoot, err := testutil.FindNodeByText(dstTree, dst, "{\n\treturn cmp.Or(xVar, yVar)\n}", "block")
	if err != nil {
		t.Fatalf("find dstRoot: %v", err)
	}
	srcCall, err := testutil.FindNodeByText(srcTree, src, "sort.SliceStable(scored, func() bool { return true })", "call_expression")
	if err != nil {
		t.Fatalf("find srcCall: %v", err)
	}
	dstCall, err := testutil.FindNodeByText(dstTree, dst, "cmp.Or(xVar, yVar)", "call_expression")
	if err != nil {
		t.Fatalf("find dstCall: %v", err)
	}
	srcArgList, err := testutil.FindNodeByText(srcTree, src, "(scored, func() bool { return true })", "argument_list")
	if err != nil {
		t.Fatalf("find srcArgList: %v", err)
	}
	dstArgList, err := testutil.FindNodeByText(dstTree, dst, "(xVar, yVar)", "argument_list")
	if err != nil {
		t.Fatalf("find dstArgList: %v", err)
	}

	ms := engine.NewMapping()
	ms.Add(srcRoot, dstRoot)
	ms.Add(srcCall, dstCall)
	ms.Add(srcArgList, dstArgList)

	script := actions.GenerateEditScript(srcRoot, dstRoot, ms)
	normalized := Run(script, ms, srcRoot, dstRoot)

	for _, a := range normalized.Actions() {
		if a.Type == actions.Move && (a.Node == srcCall || a.Node == srcArgList) {
			t.Errorf("expected hollow %s move to be demoted, but Move survived", a.Node.Type)
		}
	}
	testutil.AssertUnmappedText(t, srcRoot, src, ms.Src(), "sort.SliceStable(scored, func() bool { return true })", "call_expression")
	testutil.AssertUnmappedText(t, srcRoot, src, ms.Src(), "(scored, func() bool { return true })", "argument_list")
}

func TestNormalizeMoves_ClosureCallAndArgumentList_FullEngine(t *testing.T) {
	// Full pipeline: migrating from sortSliceStable to sortStableFunc returning cmpOr.
	// Postprocess must not emit a Move action on the outer call or argument list.
	src := `package main

func sortItems(scored any) {
	sortSliceStable(scored, func(i, j int) bool {
		if a != b {
			return a > b
		}
		return dice > ancSim
	})
}
`
	dst := `package main

func sortItems(scored any) {
	sortStableFunc(scored, func(a, b any) int {
		return cmpOr(
			compare(dice),
			compare(ancSim),
		)
	})
}
`
	srcBytes := []byte(src)
	dstBytes := []byte(dst)

	srcAST, err := treesitter.Parse(srcBytes, "test.go")
	if err != nil {
		t.Fatalf("parse src: %v", err)
	}
	dstAST, err := treesitter.Parse(dstBytes, "test.go")
	if err != nil {
		t.Fatalf("parse dst: %v", err)
	}

	part := engine.NewLinePartition(srcBytes, dstBytes)
	mr := engine.Match(srcAST, dstAST, srcBytes, dstBytes, part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}

	script := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
	normalized := Run(script, mr.Mappings, srcAST, dstAST)

	for _, a := range normalized.Actions() {
		// 1. Zero move actions anywhere in the snippet
		if a.Type == actions.Move {
			t.Errorf("expected zero move actions across entire snippet, but found move on %s: %v", a.Node.Type, a)
		}
		// 2. Package and function declaration headers must remain untouched context
		if a.Node != nil && (a.Node.Type == "package_clause" || a.Node.Type == "function_declaration") {
			t.Errorf("expected context declaration %s to have no edit actions, got %v", a.Node.Type, a)
		}
	}
}

func TestDecomposedExpressionMoveDemotion(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`package test
func f(rawType string, fn Node) {
	startTimer()
	if rawType == "ERROR" || (fn.Flags&FlatNodeError != 0) || (fn.Flags&FlatNodeMissing != 0) {
		errCount++
	}
	logSummary()
}
`)
		dst := []byte(`package test
func f(rawType string, fn Node) {
	startTimer()
	if rawType == "ERROR" || (fn.Flags&FlatNodeError != 0) {
		errorCount++
	} else if (fn.Flags&FlatNodeMissing != 0) || strings.HasPrefix(rawType, "MISSING") {
		missingCount++
	}
	logSummary()
}
`)

		srcAST, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatalf("failed to parse dst: %v", err)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		script := actions.GenerateEditScript(srcAST, dstAST, matchResult.Mappings)
		normalized := Run(script, matchResult.Mappings, srcAST, dstAST)

		// Clauses that stayed on the outer if statement should stay as context.
		// Only the clause extracted into the else-if should be a Move.
		var moveActions []actions.Action
		for _, a := range normalized.Actions() {
			if a.Type == actions.Move {
				moveActions = append(moveActions, a)
			}
		}

		if len(moveActions) != 1 {
			t.Fatalf("expected exactly 1 move action for the extracted clause, got %d: %+v", len(moveActions), moveActions)
		}

		movedNode := moveActions[0].Node
		expectedMovedNode, err := testutil.FindNodeByText(srcAST, src, "(fn.Flags&FlatNodeMissing != 0)")
		if err != nil {
			t.Fatalf("find expected moved node: %v", err)
		}
		if movedNode.ID != expectedMovedNode.ID {
			t.Errorf("expected moved node ID %d, got %d", expectedMovedNode.ID, movedNode.ID)
		}

		// The moved clause shouldn't have any deleted children.
		for _, a := range normalized.Actions() {
			if a.Type == actions.Delete && movedNode.Contains(a.Node) {
				t.Errorf("unexpected Delete action on descendant of moved node: %s (id=%d)", a.Node.Type, a.Node.ID)
			}
		}
	})
}

func TestDecomposedExpressionMovePromotion_NestedClauseRecursed(t *testing.T) {
	src := []byte(`package test
func f(idx int) {
	initCount()
	if idx > 0 && idx+1 < len(t1.Children) && idx+1 < len(t2.Children) {
		foo()
	}
	finish()
}
`)
	dst := []byte(`package test
func f(idx int) {
	initCount()
	if idx > 0 && idx < len(t2.Children) {
		foo()
	}
	if idx+1 < len(t1.Children) && idx+1 < len(t2.Children) {
		bar()
	}
	finish()
}
`)

	srcAST, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatalf("failed to parse src: %v", err)
	}
	dstAST, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatalf("failed to parse dst: %v", err)
	}

	part := engine.NewLinePartition(src, dst)
	matchResult := engine.Match(srcAST, dstAST, src, dst, part)
	script := actions.GenerateEditScript(srcAST, dstAST, matchResult.Mappings)
	normalized := Run(script, matchResult.Mappings, srcAST, dstAST)

	// Both idx+1 < len(t1.Children) and idx+1 < len(t2.Children) should survive as moves.
	clause1, err := testutil.FindNodeByText(srcAST, src, "idx+1 < len(t1.Children)")
	if err != nil {
		t.Fatalf("find clause1: %v", err)
	}
	clause2, err := testutil.FindNodeByText(srcAST, src, "idx+1 < len(t2.Children)")
	if err != nil {
		t.Fatalf("find clause2: %v", err)
	}

	hasMoveForNode := func(node *treesitter.ASTNode) bool {
		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node != nil && a.Node.ID == node.ID {
				return true
			}
		}
		return false
	}

	if !hasMoveForNode(clause1) {
		t.Errorf("expected idx+1 < len(t1.Children) to be preserved as a move, actions: %+v", normalized.Actions())
	}
	if !hasMoveForNode(clause2) {
		t.Errorf("expected idx+1 < len(t2.Children) to be preserved as a move, actions: %+v", normalized.Actions())
	}
}

func TestNormalize_StationaryMoveProtection(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`function validate(annotation: any, node: any): boolean {
    const isReady = checkReady();
    if (annotation && getTypeFromTypeNode(node)) {
        return true;
    }
    return false;
}
`)
		dst := []byte(`function validate(annotation: any, node: any): boolean {
    const isReady = checkReady();
    if (annotation) {
        return true;
    }
    return false;
}
`)

		srcAST, err := treesitter.Parse(src, "test.ts")
		if err != nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.ts")
		if err != nil {
			t.Fatalf("failed to parse dst: %v", err)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		ms := matchResult.Mappings

		// 1. Enclosing function declaration mapped
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"function validate", "function validate", "function_declaration",
		)

		// 2. Surrounding statements mapped in place
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"const isReady = checkReady();", "const isReady = checkReady();", "lexical_declaration",
		)
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"return false;", "return false;", "return_statement",
		)
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"if (annotation", "if (annotation", "if_statement",
		)

		// 3. Target stationary operand mapped
		testutil.AssertMappedTextQuery(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			testutil.TextQuery{Text: "annotation", Occurrence: 2},
			testutil.TextQuery{Text: "annotation", Occurrence: 2},
		)

		srcAnnotation, err := testutil.FindNodeByTextQuery(srcAST.Root(), src, testutil.TextQuery{Text: "annotation", Occurrence: 2})
		if err != nil {
			t.Fatalf("failed to locate annotation identifier: %v", err)
		}

		// 4. Check that postprocessing keeps annotation as context instead of turning it into a delete/insert
		script := actions.GenerateEditScript(srcAST, dstAST, ms)
		normalized := Run(script, ms, srcAST, dstAST)

		for _, a := range normalized.Actions() {
			if a.Node != nil && a.Node.ID == srcAnnotation.ID {
				t.Errorf("expected annotation to be preserved as context without action, got %v", a.Type)
			}
		}
		testutil.AssertMappedTextQuery(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			testutil.TextQuery{Text: "annotation", Occurrence: 2},
			testutil.TextQuery{Text: "annotation", Occurrence: 2},
		)
	})
}

func TestNormalize_BinaryChainOperandStationaryProtection(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`function processTypes(type: any, host: any, context: any, typeNode: any, addUndefined: any): any {
    const originalType = type;
    if (clone) {
        if (addUndefined && !someType(getTypeFromTypeNode(context, typeNode), t => !!(t.flags & TypeFlags.Undefined))) {
            return factory.createUnionTypeNode([clone, factory.createKeywordTypeNode(SyntaxKind.UndefinedKeyword)]);
        }
        return clone;
    }
    return originalType;
}
`)
		dst := []byte(`function processTypes(type: any, host: any, context: any, typeNode: any, addUndefined: any): any {
    const originalType = type;
    if (clone) {
        // explicitly add | undefined if it is missing from input type nodes
        if (addUndefined && containsNonMissingUndefinedType(type) && !someType(getTypeFromTypeNode(context, typeNode), t => !!(t.flags & TypeFlags.Undefined))) {
            return factory.createUnionTypeNode([clone, factory.createKeywordTypeNode(SyntaxKind.UndefinedKeyword)]);
        }
        return clone;
    }
    return originalType;
}
`)

		srcAST, err := treesitter.Parse(src, "test.ts")
		if err != nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.ts")
		if err != nil {
			t.Fatalf("failed to parse dst: %v", err)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		ms := matchResult.Mappings

		// 1. Enclosing Context: Function declaration maps in place
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"function processTypes", "function processTypes", "function_declaration",
		)

		// 2. Surrounding Sequence: Preceding and succeeding statements map in place
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"const originalType = type;", "const originalType = type;", "lexical_declaration",
		)
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"return originalType;", "return originalType;", "return_statement",
		)
		testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			"if (clone)", "if (clone)", "if_statement",
		)

		// 3. Target stationary operand mapped
		testutil.AssertMappedTextQuery(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			testutil.TextQuery{Text: "addUndefined", Occurrence: 2},
			testutil.TextQuery{Text: "addUndefined", Occurrence: 2},
		)

		srcAddUndefined, err := testutil.FindNodeByTextQuery(srcAST.Root(), src, testutil.TextQuery{Text: "addUndefined", Occurrence: 2})
		if err != nil {
			t.Fatalf("failed to locate addUndefined identifier in src: %v", err)
		}
		dstAddUndefined, err := testutil.FindNodeByTextQuery(dstAST.Root(), dst, testutil.TextQuery{Text: "addUndefined", Occurrence: 2})
		if err != nil {
			t.Fatalf("failed to locate addUndefined identifier in dst: %v", err)
		}

		// 4. Check that postprocessing keeps addUndefined as context without delete/insert/move
		script := actions.GenerateEditScript(srcAST, dstAST, ms)
		normalized := Run(script, ms, srcAST, dstAST)

		for _, a := range normalized.Actions() {
			if a.Node == srcAddUndefined || a.Node == dstAddUndefined {
				t.Errorf("expected addUndefined to be preserved as context without action, got %v (%s)", a.Type, a.Node.Type)
			}
		}
		testutil.AssertMappedTextQuery(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
			testutil.TextQuery{Text: "addUndefined", Occurrence: 2},
			testutil.TextQuery{Text: "addUndefined", Occurrence: 2},
		)
	})
}

func TestAttributeMoveDemotion(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		r := rules.Get("rust")
		src := []byte(`#[allow(clippy::comparison_chain)]
fn foo() {}
`)
		dst := []byte(`#[derive(Debug)]
struct Bar;
`)
		srcAST, err := treesitter.Parse(src, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse dst: %v", err)
		}

		var srcAttr, dstAttr *treesitter.ASTNode
		for _, n := range srcAST.Root().PreOrder() {
			if r.IsAttribute(n.Type) {
				srcAttr = n
				break
			}
		}
		for _, n := range dstAST.Root().PreOrder() {
			if r.IsAttribute(n.Type) {
				dstAttr = n
				break
			}
		}
		if srcAttr == nil || dstAttr == nil {
			t.Fatalf("failed to locate attributes in ASTs")
		}

		ms := engine.NewMapping()
		ms.Add(srcAST.Root(), dstAST.Root())

		if !shouldDemoteMove(srcAttr, dstAttr, ms, r) {
			t.Errorf("expected cross-scope attribute move to be demoted by shouldDemoteMove")
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Rust_AttributeDoesNotMoveAcrossDeclarations", func(t *testing.T) {
			src := []byte(`pub struct Panel {
    pub width: usize,
}

#[allow(clippy::comparison_chain)]
fn helper_old(x: usize) -> usize {
    x + 1
}
`)
			dst := []byte(`#[derive(Debug)]
pub struct Panel {
    pub width: usize,
}

fn helper_new(y: usize) -> usize {
    y + 1
}
`)

			srcAST, err := treesitter.Parse(src, "test.rs")
			if err != nil {
				t.Fatalf("failed to parse src: %v", err)
			}
			dstAST, err := treesitter.Parse(dst, "test.rs")
			if err != nil {
				t.Fatalf("failed to parse dst: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			matchResult := engine.Match(srcAST, dstAST, src, dst, part)
			ms := matchResult.Mappings

			// 1. Surrounding context: Panel struct maps in place
			testutil.AssertMappedText(t, srcAST.Root(), dstAST.Root(), src, dst, ms.Src(),
				"pub struct Panel", "pub struct Panel", "struct_item",
			)

			srcAttr, err := testutil.FindNodeByText(srcAST.Root(), src, "#[allow(clippy::comparison_chain)]", "attribute_item")
			if err != nil {
				t.Fatalf("failed to locate src attribute: %v", err)
			}
			dstAttr, err := testutil.FindNodeByText(dstAST.Root(), dst, "#[derive(Debug)]", "attribute_item")
			if err != nil {
				t.Fatalf("failed to locate dst attribute: %v", err)
			}

			// 2. The attribute on helper_old must not move over to Panel
			script := actions.GenerateEditScript(srcAST, dstAST, ms)
			normalized := Run(script, ms, srcAST, dstAST)

			for _, a := range normalized.Actions() {
				if a.Type == actions.Move && (a.Node == srcAttr || a.Node == dstAttr) {
					t.Errorf("expected attribute NOT to be a move across declarations, got Move on %s", a.Node.Type)
				}
			}
		})
	})
}

func TestNormalizeMoves_RustLifetimeDoesNotMoveAcrossParameters(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`fn format_and_paint_line_number_field<'a>(
    format_data: &[LineNumberPlaceholderData<'a>],
    style: &Style,
    min_field_width: usize,
) -> usize {
    let mut ansi_strings = Vec::new();
    let mut suffix = "";
    ansi_strings.push(suffix);
    min_field_width
}
`)
		dst := []byte(`fn format_and_paint_line_number_field<'a>(
    line_numbers_data: &'a LineNumbersData,
    style: &Style,
    min_field_width: usize,
) -> usize {
    let mut ansi_strings = Vec::new();
    let mut suffix = "";
    ansi_strings.push(suffix);
    min_field_width
}
`)

		srcAST, err := treesitter.Parse(src, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		ms := matchResult.Mappings

		// 1. Enclosing Context: Function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"fn format_and_paint_line_number_field", "fn format_and_paint_line_number_field", "function_item",
		)

		// 2. Surrounding Sequence: style and min_field_width parameters map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"style: &Style", "style: &Style", "parameter",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"min_field_width: usize", "min_field_width: usize", "parameter",
		)

		// 3. Body statements map in place without order disruption
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"let mut ansi_strings = Vec::new();", "let mut ansi_strings = Vec::new();", "let_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			`let mut suffix = "";`, `let mut suffix = "";`, "let_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"ansi_strings.push(suffix);", "ansi_strings.push(suffix);", "expression_statement",
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, src, dst, ms.Src(),
			testutil.TextQuery{Text: "min_field_width", Occurrence: 2},
			testutil.TextQuery{Text: "min_field_width", Occurrence: 2},
		)

		// 4. Target: srcParam1Lifetime must NOT be emitted as a Move across rewritten parameters
		srcParam1Lifetime, err := testutil.FindNodeByTextQuery(srcAST, src, testutil.TextQuery{Text: "'a", Occurrence: 2})
		if err != nil {
			t.Fatalf("failed to locate src lifetime: %v", err)
		}

		script := actions.GenerateEditScript(srcAST, dstAST, ms)
		normalized := Run(script, ms, srcAST, dstAST)

		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node == srcParam1Lifetime {
				t.Fatalf("expected lifetime 'a NOT to be a spurious move across rewritten parameters, got Move on %s [%d-%d]",
					a.Node.Type, a.Node.StartByte, a.Node.EndByte)
			}
		}
	})
}

func TestNormalizeMoves_TypeScriptTypeDoesNotMoveAcrossParameters(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`function formatAndPaint(
    formatData: Array<string>,
    style: Style,
    minFieldWidth: number,
): number {
    let ansiStrings: string[] = [];
    let suffix = "";
    ansiStrings.push(suffix);
    return minFieldWidth;
}
`)
		dst := []byte(`function formatAndPaint(
    lineNumbersData: string,
    style: Style,
    minFieldWidth: number,
): number {
    let ansiStrings: string[] = [];
    let suffix = "";
    ansiStrings.push(suffix);
    return minFieldWidth;
}
`)

		srcAST, err := treesitter.Parse(src, "test.ts")
		if err != nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.ts")
		if err != nil {
			t.Fatalf("failed to parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		ms := matchResult.Mappings

		// 1. Enclosing Context: Function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"function formatAndPaint", "function formatAndPaint", "function_declaration",
		)

		// 2. Surrounding Sequence: style and minFieldWidth parameters map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"style: Style", "style: Style", "required_parameter",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"minFieldWidth: number", "minFieldWidth: number", "required_parameter",
		)

		// 3. Body statements map in place without order disruption
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"let ansiStrings: string[] = [];", "let ansiStrings: string[] = [];", "lexical_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			`let suffix = "";`, `let suffix = "";`, "lexical_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"ansiStrings.push(suffix);", "ansiStrings.push(suffix);", "expression_statement",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"return minFieldWidth;", "return minFieldWidth;", "return_statement",
		)

		// 4. Target: string type in parameter 1 must NOT be emitted as a Move across rewritten parameters
		srcParam1String, err := testutil.FindNodeByTextQuery(srcAST, src, testutil.TextQuery{Text: "string", Occurrence: 1})
		if err != nil {
			t.Fatalf("failed to locate string type in parameter 1: %v", err)
		}

		script := actions.GenerateEditScript(srcAST, dstAST, ms)
		normalized := Run(script, ms, srcAST, dstAST)

		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node == srcParam1String {
				t.Fatalf("expected type 'string' NOT to be a spurious move across rewritten parameters, got Move on %s [%d-%d]",
					a.Node.Type, a.Node.StartByte, a.Node.EndByte)
			}
		}
	})
}

func TestNormalizeMoves_JavaTypeDoesNotMoveAcrossParameters(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`class StatusHandler {
    void formatAndPaint(
        List<String> formatData,
        Style style,
        int minFieldWidth
    ) {
        String msg = "status";
        doInitial();
        finalize(msg);
    }
}
`)
		dst := []byte(`class StatusHandler {
    void formatAndPaint(
        String lineNumbersData,
        Style style,
        int minFieldWidth
    ) {
        String msg = "status";
        doInitial();
        finalize(msg);
    }
}
`)

		srcAST, err := treesitter.Parse(src, "test.java")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.java")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("failed to parse dst: %v", err)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		ms := matchResult.Mappings

		// 1. Enclosing Context: method declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"void formatAndPaint", "void formatAndPaint", "method_declaration",
		)

		// 2. Surrounding Sequence: style and minFieldWidth parameters map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"Style style", "Style style", "formal_parameter",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"int minFieldWidth", "int minFieldWidth", "formal_parameter",
		)

		// 3. Body statements map in place without order disruption
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			`String msg = "status";`, `String msg = "status";`, "local_variable_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"doInitial();", "doInitial();", "expression_statement",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"finalize(msg);", "finalize(msg);", "expression_statement",
		)

		// 4. Target: String type in parameter 1 must NOT be emitted as a Move across rewritten parameters
		srcParam1String, err := testutil.FindNodeByTextQuery(srcAST, src, testutil.TextQuery{Text: "String", Occurrence: 1})
		if err != nil {
			t.Fatalf("failed to locate String type in parameter 1: %v", err)
		}

		script := actions.GenerateEditScript(srcAST, dstAST, ms)
		normalized := Run(script, ms, srcAST, dstAST)

		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node == srcParam1String {
				t.Fatalf("expected type 'String' NOT to be a spurious move across rewritten parameters, got Move on %s [%d-%d]",
					a.Node.Type, a.Node.StartByte, a.Node.EndByte)
			}
		}
	})
}

func TestNormalizeMoves_ZigTypeDoesNotMoveAcrossParameters(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`pub fn formatAndPaint(
    format_data: []const u8,
    style: Style,
    min_field_width: usize,
) usize {
    const x = 1;
    doInitial();
    return min_field_width;
}
`)
		dst := []byte(`pub fn formatAndPaint(
    line_numbers_data: u8,
    style: Style,
    min_field_width: usize,
) usize {
    const x = 1;
    doInitial();
    return min_field_width;
}
`)

		srcAST, err := treesitter.Parse(src, "test.zig")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.zig")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("failed to parse dst: %v", err)
		}

		part := engine.NewLinePartition(src, dst)
		matchResult := engine.Match(srcAST, dstAST, src, dst, part)
		ms := matchResult.Mappings

		// 1. Enclosing Context: function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"pub fn formatAndPaint", "pub fn formatAndPaint", "function_declaration",
		)

		// 2. Surrounding Sequence: style and min_field_width parameters map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"style: Style", "style: Style", "parameter",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"min_field_width: usize", "min_field_width: usize", "parameter",
		)

		// 3. Body statements map in place without order disruption
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"const x = 1;", "const x = 1;", "variable_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"doInitial();", "doInitial();", "expression_statement",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, ms.Src(),
			"return min_field_width;", "return min_field_width;",
		)

		// 4. Target: u8 primitive type in parameter 1 must NOT be emitted as a Move across rewritten parameters
		srcParam1U8, err := testutil.FindNodeByText(srcAST, src, "u8", "builtin_type")
		if err != nil {
			t.Fatalf("failed to locate u8 type in parameter 1: %v", err)
		}

		script := actions.GenerateEditScript(srcAST, dstAST, ms)
		normalized := Run(script, ms, srcAST, dstAST)

		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node == srcParam1U8 {
				t.Fatalf("expected type 'u8' NOT to be a spurious move across rewritten parameters, got Move on %s [%d-%d]",
					a.Node.Type, a.Node.StartByte, a.Node.EndByte)
			}
		}
	})
}

func TestNormalizeMoves_DemotesHollowKeywordOnlyDeclAndClosure(t *testing.T) {
	t.Run("FullEngine_JS_HollowClosureBlock", func(t *testing.T) {
		pad := strings.Repeat("\n", 100)
		src := []byte("const helpers = require('h');\n" + pad + `describe('suite', function() {
  it('test', function() {
    const expected = 'x';
    helpers.expectf(function() {
      eq(expected, exec(function(root) {
        return system(['git', '-C', root, 'show', ':dummy.txt'], { text: false }).wait().stdout;
      }, helpers.scratch));
      eq(false, exec('return modified'));
    });
  });
});
`)
		dst := []byte(`const helpers = require('h');
function indexText() {
  return exec(function(root) {
    const result = system(['git', '-C', root, 'show', ':dummy.txt'], { text: false }).wait();
    assert(result.code === 0, result.stderr);
    return result.stdout;
  }, helpers.scratch);
}
` + pad + `describe('suite', function() {
  it('test', function() {
    const expected = 'x';
    helpers.expectf(function() {
      eq(expected, indexText());
    });
  });
});
`)

		srcAST, err := treesitter.Parse(src, "test.js")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.js")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		r := rules.Get("javascript")
		part := engine.NewLinePartition(src, dst)
		mr := engine.Match(srcAST, dstAST, src, dst, part)
		script := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
		normalized := Run(script, mr.Mappings, srcAST, dstAST)

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"const expected = 'x';", "const expected = 'x';",
		)

		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node != nil && (r.IsBlock(a.Node.Type) || r.IsClosure(a.Node.Type) || r.IsDeclaration(a.Node.Type)) {
				dstNode := mr.Mappings.Src()[a.Node]
				if dstNode != nil && !hasSurvivingMappedLeaves(a.Node, dstNode, mr.Mappings.Src(), nil, r) {
					t.Fatalf("unexpected hollow Move on %s [%d..%d] -> [%d..%d] with zero surviving payload leaves",
						a.Node.Type, a.Node.StartByte, a.Node.EndByte, dstNode.StartByte, dstNode.EndByte)
				}
			}
		}
	})

	t.Run("FullEngine_Go_NamedMovedFuncPreserved", func(t *testing.T) {
		pad := strings.Repeat("\n", 100)
		src := []byte("package main\nfunc keep1() { println(1) }\n" + pad + `func alpha() {
	oldOne()
	oldTwo()
	oldThree()
}
func keep2() { println(2) }
`)
		dst := []byte(`package main
func alpha() {
	newOne()
	newTwo()
	newThree()
}
func keep1() { println(1) }
` + pad + "func keep2() { println(2) }\n")

		srcAST, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		alphaSrc, err := testutil.FindNodeByText(srcAST, src, "func alpha()", "function_declaration")
		if err != nil {
			t.Fatalf("find alphaSrc: %v", err)
		}

		part := engine.NewLinePartition(src, dst)
		mr := engine.Match(srcAST, dstAST, src, dst, part)
		script := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
		normalized := Run(script, mr.Mappings, srcAST, dstAST)

		hasAlphaMove := slices.ContainsFunc(normalized.Actions(), func(a actions.Action) bool {
			return a.Type == actions.Move && a.Node == alphaSrc
		})
		if !hasAlphaMove {
			t.Fatalf("expected named moved function alpha to preserve its Move")
		}
	})
}

func TestNormalizeMoves_HeaderOnlyVarMoves(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Rust_CrossFn_GenericTypeDeletedRHS_DemotesHeaderMove", func(t *testing.T) {
			src := []byte(`fn fn1(items: &[String]) {
    let alpha: Vec<Config> = load_config(items);
    step1();
    step2();
}

fn fn2() {
    step3();
}
`)
			dst := []byte(`fn fn1(items: &[String]) {
    step1();
    step2();
}

fn fn2() {
    let beta: Vec<Config> = Vec::new();
    step3();
}
`)
			srcAST, err := treesitter.Parse(src, "old.rs")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.rs")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
				"let alpha: Vec<Config> = load_config(items);", "let_declaration")
			testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
				"let beta: Vec<Config> = Vec::new();", "let_declaration")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move actions when renamed let_declaration RHS was replaced, got %+v", a)
				}
			}
		})

		t.Run("Cpp_TemplateTypeDeletedRHS_DemotesHeaderMove", func(t *testing.T) {
			src := []byte(`void process(int items) {
    std::vector<Config> alpha = loadConfig(items);
    step1();
    step2();
    step3();
    useCfg(alpha);
}
`)
			dst := []byte(`void process(int items) {
    step1();
    step2();
    step3();
    std::vector<Config> beta = {};
    useCfg(beta);
}
`)
			srcAST, err := treesitter.Parse(src, "old.cpp")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.cpp")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
				"std::vector<Config> alpha = loadConfig(items);", "declaration")
			testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
				"std::vector<Config> beta = {};", "declaration")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move actions when renamed declaration RHS was replaced, got %+v", a)
				}
			}
		})

		t.Run("C_StructSpecifierTypeRefDeletedRHS_NoStructMove", func(t *testing.T) {
			src := []byte(`void process(int items) {
    struct Config *alpha = loadConfig(items);
    step1();
    step2();
    step3();
    useCfg(alpha);
}
`)
			dst := []byte(`void process(int items) {
    step1();
    step2();
    step3();
    struct Config *beta = NULL;
    useCfg(beta);
}
`)
			srcAST, err := treesitter.Parse(src, "old.c")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.c")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "struct Config", "struct_specifier")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move on bodyless struct_specifier type reference, got %+v", a)
				}
			}
		})

		t.Run("TypeScript_GenericTypeDeletedRHS_DemotesHeaderMove", func(t *testing.T) {
			src := []byte(`function processItems(items: string[]) {
    const alpha: Array<Config> = loadConfig(items);
    step1();
    step2();
    step3();
    useCfg(alpha);
}
`)
			dst := []byte(`function processItems(items: string[]) {
    step1();
    step2();
    step3();
    const beta: Array<Config> = [];
    useCfg(beta);
}
`)
			srcAST, err := treesitter.Parse(src, "old.ts")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.ts")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
				"const alpha: Array<Config> = loadConfig(items);", "lexical_declaration")
			testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
				"const beta: Array<Config> = [];", "lexical_declaration")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move actions when renamed lexical_declaration RHS was replaced, got %+v", a)
				}
			}
		})

		t.Run("TypeScript_AsymmetricDeletedRHS_DemotesDeclaratorMove", func(t *testing.T) {
			src := []byte(`function processItems(items: string[]) {
    let alpha: Array<Config> = loadConfig(items);
    step1();
    step2();
    step3();
    useCfg(alpha);
}
`)
			dst := []byte(`function processItems(items: string[]) {
    step1();
    step2();
    step3();
    let beta: Array<Config>;
    useCfg(beta);
}
`)
			srcAST, err := treesitter.Parse(src, "old.ts")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.ts")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
				"let alpha: Array<Config> = loadConfig(items);", "lexical_declaration")
			testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
				"let beta: Array<Config>;", "lexical_declaration")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move actions when renamed variable_declarator RHS was deleted, got %+v", a)
				}
			}
		})

		t.Run("Python_AnnotatedAssignDeletedRHS_DemotesHeaderMove", func(t *testing.T) {
			src := []byte(`def process(items: list[str]):
    alpha: list[Config] = load_config(items)
    step1()
    step2()
    step3()
    use_cfg(alpha)
`)
			dst := []byte(`def process(items: list[str]):
    step1()
    step2()
    step3()
    beta: list[Config] = []
    use_cfg(beta)
`)
			srcAST, err := treesitter.Parse(src, "old.py")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.py")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
				"alpha: list[Config] = load_config(items)", "assignment")
			testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
				"beta: list[Config] = []", "assignment")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move actions when renamed assignment RHS was replaced, got %+v", a)
				}
			}
		})

		t.Run("Zig_SliceTypeDeletedRHS_DemotesHeaderMove", func(t *testing.T) {
			src := []byte(`fn process(items: []const u8) void {
    const alpha: []const Config = loadConfig(items);
    step1();
    step2();
    step3();
    useCfg(alpha);
}
`)
			dst := []byte(`fn process(items: []const u8) void {
    step1();
    step2();
    step3();
    const beta: []const Config = &.{};
    useCfg(beta);
}
`)
			srcAST, err := treesitter.Parse(src, "old.zig")
			if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dst, "new.zig")
			if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(src, dst)
			mr := engine.Match(srcAST, dstAST, src, dst, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			normalized := Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
				"const alpha: []const Config = loadConfig(items);", "variable_declaration")
			testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
				"const beta: []const Config = &.{};", "variable_declaration")
			for _, a := range normalized.Actions() {
				if a.Type == actions.Move {
					t.Fatalf("expected no Move actions when renamed variable_declaration RHS was replaced, got %+v", a)
				}
			}
		})
	})
}

func TestNormalizeMoves_StolenMakeIfBlock(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`package main

type ASTNode struct{ Children []*ASTNode }

func splitMovedUpdates(actions []int, flag bool) int {
	out := 0
	var toUnmap map[*ASTNode]struct{}
	for _, a := range actions {
		if a > 0 {
			dstNode := &ASTNode{}
			if flag {
				out += a
				_ = append([]int(nil), a, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10)
				_ = append([]int(nil), a, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20)
				if toUnmap == nil {
					toUnmap = make(map[*ASTNode]struct{})
				}
				toUnmap[dstNode] = struct{}{}
				continue
			}
		}
		out++
	}
	if len(toUnmap) > 0 {
		return len(toUnmap)
	}
	return out
}
`)
		dst := []byte(`package main

type ASTNode struct{ Children []*ASTNode }

func splitMovedUpdates(actions []int, flag bool) int {
	toUnmap := make(map[*ASTNode]struct{})
	splitUpdates := make(map[*ASTNode]*ASTNode)
	var splitSrcSubtrees, splitDstSubtrees map[*ASTNode]struct{}
	for _, a := range actions {
		if a <= 0 {
			continue
		}
		dstNode := &ASTNode{}
		splitUpdates[dstNode] = dstNode
		toUnmap[dstNode] = struct{}{}
		if len(dstNode.Children) > 0 {
			if splitSrcSubtrees == nil {
				splitSrcSubtrees = make(map[*ASTNode]struct{})
			}
			splitSrcSubtrees[dstNode] = struct{}{}
		}
		if len(dstNode.Children) > 0 {
			if splitDstSubtrees == nil {
				splitDstSubtrees = make(map[*ASTNode]struct{})
			}
			splitDstSubtrees[dstNode] = struct{}{}
		}
	}
	if len(splitUpdates) == 0 {
		return 0
	}
	out := 0
	for _, a := range actions {
		out += a
	}
	return out
}
`)
		srcAST, err := treesitter.Parse(src, "old.go")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dst, "new.go")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(src, dst)
		mr := engine.Match(srcAST, dstAST, src, dst, part)
		es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
		Run(es, mr.Mappings, srcAST, dstAST)

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"func splitMovedUpdates", "func splitMovedUpdates", "function_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"return out", "return out", "return_statement")

		// The deleted `if toUnmap == nil { ... }` block must NOT be stolen by `if splitDstSubtrees == nil { ... }`.
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"if toUnmap == nil {", "if_statement")
		testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
			"if splitDstSubtrees == nil {", "if_statement")

		// The `make(map[*ASTNode]struct{})` inside `toUnmap = ...` should stay paired with the hoisted `toUnmap := make(...)`.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			testutil.TextQuery{Text: "make(map[*ASTNode]struct{})", Type: "expression_list", Occurrence: 1},
			testutil.TextQuery{Text: "make(map[*ASTNode]struct{})", Type: "expression_list", Occurrence: 1})
	})

	t.Run("TypeScript", func(t *testing.T) {
		src := []byte(`function splitMovedUpdates(actions: number[], flag: boolean): number {
  let out = 0;
  let toUnmap: Map<number, boolean> | null = null;
  for (const a of actions) {
    if (a > 0) {
      const dstNode = a;
      if (flag) {
        out += a;
        const x1 = [a, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10];
        const x2 = [a, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20];
        if (toUnmap === null) {
          toUnmap = new Map<number, boolean>();
        }
        toUnmap.set(dstNode, true);
        continue;
      }
    }
    out++;
  }
  return out;
}
`)
		dst := []byte(`function splitMovedUpdates(actions: number[], flag: boolean): number {
  const toUnmap = new Map<number, boolean>();
  const splitUpdates = new Map<number, number>();
  let splitSrcSubtrees: Map<number, boolean> | null = null;
  let splitDstSubtrees: Map<number, boolean> | null = null;
  for (const a of actions) {
    if (a <= 0) {
      continue;
    }
    const dstNode = a;
    splitUpdates.set(dstNode, dstNode);
    toUnmap.set(dstNode, true);
    if (dstNode > 0) {
      if (splitSrcSubtrees === null) {
        splitSrcSubtrees = new Map<number, boolean>();
      }
      splitSrcSubtrees.set(dstNode, true);
    }
    if (dstNode > 0) {
      if (splitDstSubtrees === null) {
        splitDstSubtrees = new Map<number, boolean>();
      }
      splitDstSubtrees.set(dstNode, true);
    }
  }
  if (splitUpdates.size === 0) {
    return 0;
  }
  let out = 0;
  for (const a of actions) {
    out += a;
  }
  return out;
}
`)
		srcAST, err := treesitter.Parse(src, "old.ts")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dst, "new.ts")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(src, dst)
		mr := engine.Match(srcAST, dstAST, src, dst, part)
		es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
		Run(es, mr.Mappings, srcAST, dstAST)

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"function splitMovedUpdates", "function splitMovedUpdates", "function_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"return out;", "return out;", "return_statement")

		// The deleted `if (toUnmap === null)` block must NOT be stolen by `if (splitSrcSubtrees === null)`.
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"if (toUnmap === null) {", "if_statement")
		testutil.AssertUnmappedText(t, dstAST, dst, mr.Mappings.Dst(),
			"if (splitSrcSubtrees === null) {", "if_statement")
	})
}

func TestNormalizeMoves_GlueOperandMoveDemotion(t *testing.T) {
	t.Run("Unit_SplitMovedUpdates_DemotesOneSidedGlueOperand", func(t *testing.T) {
		src := []byte("package main\n\nfunc f() int {\n\treturn x + y\n}\n")
		dst := []byte("package main\n\nfunc f() int {\n" + strings.Repeat("\t// pad\n", 25) + "\treturn x - z\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil || srcTree.HasError {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil || dstTree.HasError {
			t.Fatalf("parse dst: %v", err)
		}

		fnSrc, _ := testutil.FindNodeByText(srcTree, src, "func f() int", "function_declaration")
		fnDst, _ := testutil.FindNodeByText(dstTree, dst, "func f() int", "function_declaration")
		binSrc, err := testutil.FindNodeByText(srcTree, src, "x + y", "binary_expression")
		if err != nil {
			t.Fatalf("find binSrc: %v", err)
		}
		binDst, err := testutil.FindNodeByText(dstTree, dst, "x - z", "binary_expression")
		if err != nil {
			t.Fatalf("find binDst: %v", err)
		}
		if len(binSrc.Children) < 3 || len(binDst.Children) < 3 {
			t.Fatalf("unexpected binary_expression children counts: src=%d dst=%d", len(binSrc.Children), len(binDst.Children))
		}
		aSrc := binSrc.Children[0]
		plusSrc := binSrc.Children[1]
		bSrc := binSrc.Children[2]
		aDst := binDst.Children[0]
		minusDst := binDst.Children[1]
		cDst := binDst.Children[2]

		ms := engine.NewMapping()
		ms.Add(srcTree, dstTree)
		ms.Add(fnSrc, fnDst)
		ms.Add(binSrc, binDst)
		ms.Add(aSrc, aDst)
		ms.Add(plusSrc, minusDst)

		es := actions.NewEditScript()
		es.Add(actions.Action{Type: actions.Move, Node: binSrc, DestNode: binDst, Parent: binDst.Parent, Subtree: false})
		es.Add(actions.Action{Type: actions.Move, Node: aSrc, DestNode: aDst, Parent: binDst, Subtree: false})
		es.Add(actions.Action{Type: actions.Update, Node: plusSrc, DestNode: minusDst, Value: "-"})
		es.Add(actions.Action{Type: actions.Delete, Node: bSrc, Parent: binSrc})
		es.Add(actions.Action{Type: actions.Insert, Node: cDst, Parent: binDst, Position: 2})

		out := demoteWeakGlueUpdates(es, ms)
		for _, a := range out.Actions() {
			if a.Type == actions.Move && (a.Node == aSrc || a.Node == binSrc) {
				t.Fatalf("expected one-sided weak glue operand Move to be demoted, got %+v", a)
			}
			if a.Type == actions.Update && a.Node == plusSrc {
				t.Fatalf("expected orphaned operator Update on plusSrc to be replaced, got %+v", a)
			}
		}
		if ms.Has(aSrc) {
			t.Fatalf("expected weak glue operand aSrc to be unmapped after demotion")
		}
		if ms.Has(plusSrc) {
			t.Fatalf("expected demoted operator plusSrc to be unmapped after demotion")
		}
	})

	t.Run("Unit_ShouldDemoteMove_SameNameVarWithoutMovedRHS", func(t *testing.T) {
		r := rules.Get("go")
		src := []byte("package main\n\nfunc f() {\n" + strings.Repeat("\tstep()\n", 20) + "\ttoUnmap = make(map[string]struct{})\n}\n")
		dst := []byte("package main\n\nfunc f() {\n\ttoUnmap := make(map[string]struct{})\n" + strings.Repeat("\tstep()\n", 20) + "\tother = make(map[string]struct{})\n}\n")
		srcTree, err := treesitter.Parse(src, "src.go")
		if err != nil || srcTree.HasError {
			t.Fatalf("parse src: %v", err)
		}
		dstTree, err := treesitter.Parse(dst, "dst.go")
		if err != nil || dstTree.HasError {
			t.Fatalf("parse dst: %v", err)
		}

		fnSrc, _ := testutil.FindNodeByText(srcTree, src, "func f()", "function_declaration")
		fnDst, _ := testutil.FindNodeByText(dstTree, dst, "func f()", "function_declaration")
		assignSrc, err := testutil.FindNodeByText(srcTree, src, "toUnmap = make(map[string]struct{})", "assignment_statement")
		if err != nil {
			t.Fatalf("find assignSrc: %v", err)
		}
		shortVarDst, err := testutil.FindNodeByText(dstTree, dst, "toUnmap := make(map[string]struct{})", "short_var_declaration")
		if err != nil {
			t.Fatalf("find shortVarDst: %v", err)
		}
		otherAssignDst, err := testutil.FindNodeByText(dstTree, dst, "other = make(map[string]struct{})", "assignment_statement")
		if err != nil {
			t.Fatalf("find otherAssignDst: %v", err)
		}
		if len(assignSrc.Children) < 3 || len(shortVarDst.Children) < 2 || len(otherAssignDst.Children) < 3 ||
			len(assignSrc.Children[0].Children) == 0 || len(shortVarDst.Children[0].Children) == 0 ||
			len(assignSrc.Children[2].Children) == 0 || len(otherAssignDst.Children[2].Children) == 0 {
			t.Fatalf("unexpected statement children shape")
		}

		ms := engine.NewMapping()
		ms.Add(srcTree, dstTree)
		ms.Add(fnSrc, fnDst)
		ms.Add(assignSrc, shortVarDst)
		ms.Add(assignSrc.Children[0], shortVarDst.Children[0])
		ms.Add(assignSrc.Children[0].Children[0], shortVarDst.Children[0].Children[0])
		ms.Add(assignSrc.Children[1], shortVarDst.Children[1])
		ms.Add(assignSrc.Children[2], otherAssignDst.Children[2])
		ms.Add(assignSrc.Children[2].Children[0], otherAssignDst.Children[2].Children[0])

		if !shouldDemoteMove(assignSrc, shortVarDst, ms, r) {
			t.Fatalf("expected assignment_statement -> short_var_declaration with RHS moved elsewhere to be demoted")
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`package main

type Opts struct {
	Max int
}

func formatPath(path string, opts Opts) string {
	if path == "" {
		return ""
	}
	opts.Max = opts.Max + 180
	s := normalize(path)
	if len(s) == 0 {
		return "empty"
	}
	for i := 0; i < 3; i++ {
		s = trim(s)
	}
	if len(s) < 4 {
		return s
	}
	maxlen := opts.Max
	if len(s) <= maxlen {
		return s
	}
	return s[:maxlen]
}
`)
		dst := []byte(`package main

type Opts struct {
	Max int
}

func formatPath(path string, opts Opts) string {
	if path == "" {
		return ""
	}
	maxlen := opts.Max + 180
	s := normalize(path)
	if len(s) == 0 {
		return "empty"
	}
	for i := 0; i < 3; i++ {
		s = trim(s)
	}
	if len(s) < 4 {
		return s
	}
	if len(s) <= maxlen {
		return s
	}
	return s[:maxlen]
}
`)
		srcAST, err := treesitter.Parse(src, "old.go")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dst, "new.go")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(src, dst)
		mr := engine.Match(srcAST, dstAST, src, dst, part)
		es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
		normalized := Run(es, mr.Mappings, srcAST, dstAST)

		// 1. Enclosing function and stationary surrounding statements mapped in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"func formatPath(path string, opts Opts) string",
			"func formatPath(path string, opts Opts) string",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"s := normalize(path)", "s := normalize(path)", "short_var_declaration",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"return s[:maxlen]", "return s[:maxlen]", "return_statement",
		)

		// 2. Old `maxlen := opts.Max` must NOT move into `maxlen := opts.Max + 180`
		oldShortVar, err := testutil.FindNodeByText(srcAST, src, "maxlen := opts.Max", "short_var_declaration")
		if err != nil {
			t.Fatalf("find oldShortVar: %v", err)
		}
		newShortVar, err := testutil.FindNodeByText(dstAST, dst, "maxlen := opts.Max + 180", "short_var_declaration")
		if err != nil {
			t.Fatalf("find newShortVar: %v", err)
		}
		if mr.Mappings.Src()[oldShortVar] == newShortVar {
			t.Fatalf("expected oldShortVar not to stay mapped to newShortVar")
		}
		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && a.Node != nil && (a.Node == oldShortVar || oldShortVar.Contains(a.Node)) {
				dstNode := a.DestNode
				if dstNode == nil {
					dstNode = mr.Mappings.Src()[a.Node]
				}
				if dstNode != nil && (dstNode == newShortVar || newShortVar.Contains(dstNode)) {
					t.Fatalf("unexpected Move of LHS/glue into newShortVar: %+v", a)
				}
			}
		}
	})
}

func TestHollowTagMoveDemotion(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		src := []byte(`export const C = () => (
  <React.StrictMode>
    <h2>Contained within slider (default)</h2>
    <h2 className="keep">Old text</h2>
    <h2></h2>
  </React.StrictMode>
);
`)
		dst := []byte(`export const C = () => (
  <React.StrictMode>
    <h2>
      <code>"center"</code>
    </h2>
    <h2 className="keep">New text</h2>
    <h2></h2>
  </React.StrictMode>
);
`)
		srcAST, err := treesitter.Parse(src, "test.tsx")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dst, "test.tsx")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
		}
		r := rules.Get("tsx")

		srcRoot, err := testutil.FindNodeByText(srcAST, src, `<React.StrictMode>`, "jsx_opening_element")
		if err != nil {
			t.Fatalf("find srcRoot: %v", err)
		}
		dstRoot, err := testutil.FindNodeByText(dstAST, dst, `<React.StrictMode>`, "jsx_opening_element")
		if err != nil {
			t.Fatalf("find dstRoot: %v", err)
		}
		srcH2, err := testutil.FindNodeByText(srcAST, src, `<h2>Contained within slider (default)</h2>`, "jsx_element")
		if err != nil {
			t.Fatalf("find srcH2: %v", err)
		}
		dstH2, err := testutil.FindNodeByText(dstAST, dst, "<h2>\n      <code>\"center\"</code>\n    </h2>", "jsx_element")
		if err != nil {
			t.Fatalf("find dstH2: %v", err)
		}
		srcAttrH2, err := testutil.FindNodeByText(srcAST, src, `<h2 className="keep">Old text</h2>`, "jsx_element")
		if err != nil {
			t.Fatalf("find srcAttrH2: %v", err)
		}
		dstAttrH2, err := testutil.FindNodeByText(dstAST, dst, `<h2 className="keep">New text</h2>`, "jsx_element")
		if err != nil {
			t.Fatalf("find dstAttrH2: %v", err)
		}
		srcEmptyH2, err := testutil.FindNodeByText(srcAST, src, `<h2></h2>`, "jsx_element")
		if err != nil {
			t.Fatalf("find srcEmptyH2: %v", err)
		}
		dstEmptyH2, err := testutil.FindNodeByText(dstAST, dst, `<h2></h2>`, "jsx_element")
		if err != nil {
			t.Fatalf("find dstEmptyH2: %v", err)
		}

		ms := engine.NewMapping()
		var mapSameShape func(a, b *treesitter.ASTNode)
		mapSameShape = func(a, b *treesitter.ASTNode) {
			if a == nil || b == nil || len(a.Children) != len(b.Children) {
				return
			}
			ms.Add(a, b)
			for i := range a.Children {
				mapSameShape(a.Children[i], b.Children[i])
			}
		}

		ms.Add(srcAST, dstAST)
		for s, d := srcRoot.Parent, dstRoot.Parent; s != nil && d != nil && s.Type == d.Type; s, d = s.Parent, d.Parent {
			ms.Add(s, d)
		}
		ms.Add(srcH2, dstH2)
		srcH2Open, srcH2Close, _ := engine.SplitTagElement(srcH2, r)
		dstH2Open, dstH2Close, _ := engine.SplitTagElement(dstH2, r)
		mapSameShape(srcH2Open, dstH2Open)
		mapSameShape(srcH2Close, dstH2Close)
		ms.Add(srcAttrH2, dstAttrH2)
		srcAttrOpen, srcAttrClose, _ := engine.SplitTagElement(srcAttrH2, r)
		dstAttrOpen, dstAttrClose, _ := engine.SplitTagElement(dstAttrH2, r)
		mapSameShape(srcAttrOpen, dstAttrOpen)
		mapSameShape(srcAttrClose, dstAttrClose)
		mapSameShape(srcEmptyH2, dstEmptyH2)

		if !shouldDemoteMove(srcH2, dstH2, ms, r) {
			t.Errorf("expected hollow <h2></h2> move with 100%% replaced body to be demoted")
		}
		if shouldDemoteMove(srcAttrH2, dstAttrH2, ms, r) {
			t.Errorf("expected attribute-bearing <h2 className=\"keep\"> move not to be demoted")
		}
		if shouldDemoteMove(srcEmptyH2, dstEmptyH2, ms, r) {
			t.Errorf("expected genuinely empty <h2></h2> -> <h2></h2> move not to be demoted")
		}
	})

	t.Run("JSXAttributesPreserved", func(t *testing.T) {
		src := []byte(`export const C = () => (
  <React.StrictMode>
    <h2 className="keep">Old text</h2>
  </React.StrictMode>
);
`)
		dst := []byte(`export const C = () => (
  <React.StrictMode>
    <h2 className="keep">
      <code>"center"</code>
    </h2>
  </React.StrictMode>
);
`)
		srcAST, err := treesitter.Parse(src, "test.jsx")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dst, "test.jsx")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
		}
		r := rules.Get("javascript")

		srcRoot, err := testutil.FindNodeByText(srcAST, src, `<React.StrictMode>`, "jsx_opening_element")
		if err != nil {
			t.Fatalf("find srcRoot: %v", err)
		}
		dstRoot, err := testutil.FindNodeByText(dstAST, dst, `<React.StrictMode>`, "jsx_opening_element")
		if err != nil {
			t.Fatalf("find dstRoot: %v", err)
		}
		srcH2, err := testutil.FindNodeByText(srcAST, src, `<h2 className="keep">Old text</h2>`, "jsx_element")
		if err != nil {
			t.Fatalf("find srcH2: %v", err)
		}
		dstElem, err := testutil.FindNodeByText(dstAST, dst, "<h2 className=\"keep\">\n      <code>\"center\"</code>\n    </h2>", "jsx_element")
		if err != nil {
			t.Fatalf("find dstElem: %v", err)
		}
		ms := engine.NewMapping()
		var mapSameShape func(a, b *treesitter.ASTNode)
		mapSameShape = func(a, b *treesitter.ASTNode) {
			if a == nil || b == nil || len(a.Children) != len(b.Children) {
				return
			}
			ms.Add(a, b)
			for i := range a.Children {
				mapSameShape(a.Children[i], b.Children[i])
			}
		}
		ms.Add(srcAST, dstAST)
		for s, d := srcRoot.Parent, dstRoot.Parent; s != nil && d != nil && s.Type == d.Type; s, d = s.Parent, d.Parent {
			ms.Add(s, d)
		}
		ms.Add(srcH2, dstElem)
		srcOpen, srcClose, _ := engine.SplitTagElement(srcH2, r)
		dstOpen, dstClose, _ := engine.SplitTagElement(dstElem, r)
		mapSameShape(srcOpen, dstOpen)
		mapSameShape(srcClose, dstClose)
		if shouldDemoteMove(srcH2, dstElem, ms, r) {
			t.Errorf("expected attribute-bearing JSX <h2 className=\"keep\"> move not to be demoted")
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`export const ThumbAlignment = () => (
  <React.StrictMode>
    <h1>Thumb Alignment</h1>
    <h2>Contained within slider (default)</h2>
    <div style={{ padding: 20 }}>
      <Slider.Root className={styles.root} />
    </div>

    <h2>Extending beyond slider edges</h2>
    <div style={{ padding: 20 }}>
      <Slider.Root className={styles.root} thumbAlignment="overflow" />
    </div>
  </React.StrictMode>
);
`)
		dst := []byte(`export const ThumbAlignment = () => (
  <React.StrictMode>
    <h1>Thumb Alignment</h1>
    <h2>
      <code>"edge-proportional"</code> (default)
    </h2>
    <div style={{ padding: 20 }}>
      <Slider.Root className={styles.root} thumbAlignment="edge-proportional" />
    </div>

    <h2>
      <code>"edge"</code>
    </h2>
    <div style={{ padding: 20 }}>
      <Slider.Root className={styles.root} thumbAlignment="edge" />
    </div>

    <h2>
      <code>"center"</code>
    </h2>
    <div style={{ padding: 20 }}>
      <Slider.Root className={styles.root} thumbAlignment="center" />
    </div>
  </React.StrictMode>
);
`)
		srcAST, err := treesitter.Parse(src, "slider.stories.tsx")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("parse src: %v (err=%d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dst, "slider.stories.tsx")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse dst: %v (err=%d)", err, dstAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(src, dst)
		mr := engine.Match(srcAST, dstAST, src, dst, part)
		es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
		normalized := Run(es, mr.Mappings, srcAST, dstAST)

		// Enclosing heading and surrounding context stay mapped in place.
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"<h1>Thumb Alignment</h1>", "<h1>Thumb Alignment</h1>", "jsx_element")

		oldH2, err := testutil.FindNodeByText(srcAST, src, "<h2>Contained within slider (default)</h2>", "jsx_element")
		if err != nil {
			t.Fatalf("find oldH2: %v", err)
		}
		oldOpen, oldClose, _ := engine.SplitTagElement(oldH2, rules.Get("tsx"))
		sawDelete := false
		for _, a := range normalized.Actions() {
			if a.Type == actions.Move && (a.Node == oldH2 || a.Node == oldOpen || a.Node == oldClose) {
				t.Fatalf("unexpected hollow Move action for %s: %+v", a.Node.Type, a)
			}
			if a.Type == actions.Delete && a.Node == oldH2 {
				sawDelete = true
			}
		}
		if !sawDelete {
			t.Fatalf("expected Delete action for demoted <h2>Contained within slider (default)</h2>")
		}
	})
}

func TestShouldDemoteMove_LeadingOperatorTypeWrapper(t *testing.T) {
	nodeText := func(src []byte, n *treesitter.ASTNode) string {
		if n == nil {
			return "<nil>"
		}
		return string(src[n.StartByte:n.EndByte])
	}

	t.Run("Unit", func(t *testing.T) {
		r := rules.Get("typescript")
		cases := []struct {
			name         string
			src          string
			dst          string
			srcOuterText string
			dstOuterText string
			dstOuterType string
			mapWrapper   bool
			binaryWrap   bool
			wantDemote   bool
		}{
			{
				name:         "keeps unchanged leading-pipe member",
				src:          "type Config<A, B> = {\n  data: A | B\n}\n",
				dst:          "type Config<A, B> = {\n  data:\n    | A\n    | B\n}\n",
				srcOuterText: "A | B",
				dstOuterText: "| A\n    | B",
				dstOuterType: "union_type",
				wantDemote:   false,
			},
			{
				name:         "demotes mapped wrapper parent",
				src:          "type Config<A, B> = {\n  data: A | B\n}\n",
				dst:          "type Config<A, B> = {\n  data:\n    | A\n    | B\n}\n",
				srcOuterText: "A | B",
				dstOuterText: "| A\n    | B",
				dstOuterType: "union_type",
				mapWrapper:   true,
				wantDemote:   true,
			},
			{
				name:         "demotes binary wrapper child",
				src:          "type Config<A, B, C> = {\n  data: A | B\n}\n",
				dst:          "type Config<A, B, C> = {\n  data:\n    | C\n    | A\n    | B\n}\n",
				srcOuterText: "A | B",
				dstOuterText: "| C\n    | A\n    | B",
				dstOuterType: "union_type",
				binaryWrap:   true,
				wantDemote:   true,
			},
			{
				name:         "demotes mismatched node type",
				src:          "type Config<A, B> = {\n  data: A | B\n}\n",
				dst:          "type Config<A, B> = {\n  data:\n    & A\n    & B\n}\n",
				srcOuterText: "A | B",
				dstOuterText: "& A\n    & B",
				dstOuterType: "intersection_type",
				wantDemote:   true,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				src, dst := []byte(tc.src), []byte(tc.dst)
				srcTree, err := treesitter.Parse(src, "old.ts")
				if err != nil {
					t.Fatalf("parse src: %v", err)
				}
				if srcTree.HasError || srcTree.ParseErrorCount > 0 {
					t.Fatalf("parse src had syntax errors: err=%d", srcTree.ParseErrorCount)
				}
				dstTree, err := treesitter.Parse(dst, "new.ts")
				if err != nil {
					t.Fatalf("parse dst: %v", err)
				}
				if dstTree.HasError || dstTree.ParseErrorCount > 0 {
					t.Fatalf("parse dst had syntax errors: err=%d", dstTree.ParseErrorCount)
				}
				srcDecl, err := testutil.FindNodeByText(srcTree, src, "type Config", "type_alias_declaration")
				if err != nil {
					t.Fatalf("find srcDecl: %v", err)
				}
				dstDecl, err := testutil.FindNodeByText(dstTree, dst, "type Config", "type_alias_declaration")
				if err != nil {
					t.Fatalf("find dstDecl: %v", err)
				}
				srcOuter, err := testutil.FindNodeByText(srcTree, src, tc.srcOuterText, "union_type")
				if err != nil {
					t.Fatalf("find srcOuter: %v", err)
				}
				dstOuter, err := testutil.FindNodeByText(dstTree, dst, tc.dstOuterText, tc.dstOuterType)
				if err != nil {
					t.Fatalf("find dstOuter: %v", err)
				}

				srcMember := srcOuter.Children[0]
				dstInner := dstOuter.Children[0]
				dstMemberIdx := 1
				if tc.binaryWrap {
					dstMemberIdx = 2
				}
				dstMember := dstInner.Children[dstMemberIdx]

				ms := engine.NewMapping()
				ms.Add(srcTree, dstTree)
				ms.Add(srcDecl, dstDecl)
				ms.Add(srcOuter, dstOuter)
				ms.Add(srcMember, dstMember)
				if tc.mapWrapper {
					ms.Add(srcOuter.Children[2], dstInner)
				}

				if got := shouldDemoteMove(srcMember, dstMember, ms, r); got != tc.wantDemote {
					t.Fatalf("shouldDemoteMove(%s) = %v, want %v", tc.name, got, tc.wantDemote)
				}
			})
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		firstCompoundType := func(root *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
			for _, d := range root.Descendants() {
				if r.IsType(d.Type) && !r.IsIdentifier(d.Type) && len(d.Children) > 1 {
					return d
				}
			}
			return nil
		}

		cases := []struct {
			name    string
			src     string
			dst     string
			anchor  string
			srcText string
			dstText string
			mapped  bool
		}{
			{
				name: "ts_union_leading_pipe",
				src: `export type SWRMutationConfiguration<Data, SWRData = any> = {
  revalidate?: boolean | ((data: Data) => boolean)
  populateCache?:
    | boolean
    | ((result: Data, currentData: SWRData | undefined) => SWRData)
  optimisticData?: SWRData | ((currentData?: SWRData) => SWRData)
  rollbackOnError?: boolean | ((error: unknown) => boolean)
}
`,
				dst: `export type SWRMutationConfiguration<Data, SWRData = any> = {
  revalidate?: boolean | ((data: Data) => boolean)
  populateCache?:
    | boolean
    | ((result: Data, currentData: SWRData | undefined) => SWRData)
  // Forwarded to core mutate.
  optimisticData?:
    | SWRData
    | ((currentData?: SWRData, displayedData?: SWRData) => SWRData)
  rollbackOnError?: boolean | ((error: unknown) => boolean)
}
`,
				anchor:  "rollbackOnError?: boolean | ((error: unknown) => boolean)",
				srcText: "optimisticData?: SWRData | ((currentData?: SWRData) => SWRData)",
				dstText: "optimisticData?:\n    | SWRData\n    | ((currentData?: SWRData, displayedData?: SWRData) => SWRData)",
				mapped:  true,
			},
			{
				name: "ts_intersection_leading_amp",
				src: `export type Merged<Base, Extra, Meta> = {
  id: string
  data: Base & Extra
  meta: Meta
}
`,
				dst: `export type Merged<Base, Extra, Meta> = {
  id: string
  data:
    & Base
    & Extra
  meta: Meta
}
`,
				anchor:  "meta: Meta",
				srcText: "data: Base & Extra",
				dstText: "data:\n    & Base\n    & Extra",
				mapped:  true,
			},
			{
				name: "ts_union_replaced_first_member",
				src: `export type Options<OldVal, NewVal> = {
  id: string
  data: OldVal | ((cur?: OldVal) => OldVal)
  enabled?: boolean
}
`,
				dst: `export type Options<OldVal, NewVal> = {
  id: string
  data:
    | NewVal
    | ((cur?: OldVal) => OldVal)
  enabled?: boolean
}
`,
				anchor:  "enabled?: boolean",
				srcText: "data: OldVal | ((cur?: OldVal) => OldVal)",
				dstText: "data:\n    | NewVal\n    | ((cur?: OldVal) => OldVal)",
				mapped:  false,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				srcBytes := []byte(tc.src)
				dstBytes := []byte(tc.dst)
				srcAST, err := treesitter.Parse(srcBytes, "types.ts")
				if err != nil {
					t.Fatalf("parse src: %v", err)
				}
				if srcAST.HasError || srcAST.ParseErrorCount > 0 {
					t.Fatalf("parse src had syntax errors: err=%d", srcAST.ParseErrorCount)
				}
				dstAST, err := treesitter.Parse(dstBytes, "types.ts")
				if err != nil {
					t.Fatalf("parse dst: %v", err)
				}
				if dstAST.HasError || dstAST.ParseErrorCount > 0 {
					t.Fatalf("parse dst had syntax errors: err=%d", dstAST.ParseErrorCount)
				}

				part := engine.NewLinePartition(srcBytes, dstBytes)
				mr := engine.Match(srcAST, dstAST, srcBytes, dstBytes, part)
				es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
				_ = Run(es, mr.Mappings, srcAST, dstAST)

				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.anchor, tc.anchor, "property_signature")

				srcProp, err := testutil.FindNodeByText(srcAST, srcBytes, tc.srcText, "property_signature")
				if err != nil {
					t.Fatalf("find srcProp: %v", err)
				}
				dstProp, err := testutil.FindNodeByText(dstAST, dstBytes, tc.dstText, "property_signature")
				if err != nil {
					t.Fatalf("find dstProp: %v", err)
				}
				r := rules.Get(srcAST.GetLanguage())
				srcType := firstCompoundType(srcProp, r)
				dstType := firstCompoundType(dstProp, r)
				if srcType == nil || dstType == nil {
					t.Fatalf("failed to find outer union/intersection type nodes")
				}

				srcFirst := srcType.Children[0]
				dstFirst := dstType.Children[0].Children[1]
				if srcFirst.Type != "type_identifier" || dstFirst.Type != "type_identifier" {
					t.Fatalf("unexpected member types: src=%s dst=%s want=type_identifier", srcFirst.Type, dstFirst.Type)
				}

				mappedDst := mr.Mappings.Src()[srcFirst]
				if tc.mapped && mappedDst != dstFirst {
					t.Fatalf("expected first member %q to stay mapped to %q after postprocess, got %q",
						nodeText(srcBytes, srcFirst),
						nodeText(dstBytes, dstFirst),
						nodeText(dstBytes, mappedDst),
					)
				}
				if !tc.mapped && mappedDst != nil {
					t.Fatalf("expected replaced first member %q to be unmapped, got %q",
						nodeText(srcBytes, srcFirst),
						nodeText(dstBytes, mappedDst),
					)
				}
			})
		}

		t.Run("rust_or_pattern_leading_pipe", func(t *testing.T) {
			src := `fn handle(x: Kind) {
    match x {
        Kind::Foo | Kind::Bar => { foo(); }
        _ => {}
    }
}
`
			dst := `fn handle(x: Kind) {
    match x {
        // Grouped arms.
        | Kind::Foo
        | Kind::Bar => { bar(); }
        _ => {}
    }
}
`
			srcBytes := []byte(src)
			dstBytes := []byte(dst)
			srcAST, err := treesitter.Parse(srcBytes, "match.rs")
			if err != nil {
				t.Fatalf("parse src: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("parse src had syntax errors: err=%d", srcAST.ParseErrorCount)
			}
			dstAST, err := treesitter.Parse(dstBytes, "match.rs")
			if err != nil {
				t.Fatalf("parse dst: %v", err)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse dst had syntax errors: err=%d", dstAST.ParseErrorCount)
			}

			part := engine.NewLinePartition(srcBytes, dstBytes)
			mr := engine.Match(srcAST, dstAST, srcBytes, dstBytes, part)
			es := actions.GenerateEditScript(srcAST, dstAST, mr.Mappings)
			_ = Run(es, mr.Mappings, srcAST, dstAST)

			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "_ => {}", "_ => {}", "match_arm")

			srcOr, err := testutil.FindNodeByText(srcAST, srcBytes, "Kind::Foo | Kind::Bar", "or_pattern")
			if err != nil {
				t.Fatalf("find srcOr: %v", err)
			}
			dstOr, err := testutil.FindNodeByText(dstAST, dstBytes, "| Kind::Foo\n        | Kind::Bar", "or_pattern")
			if err != nil {
				t.Fatalf("find dstOr: %v", err)
			}
			srcFirst := srcOr.Children[0]
			dstFirst := dstOr.Children[0].Children[1]

			if got := mr.Mappings.Src()[srcFirst]; got != dstFirst {
				t.Fatalf("expected first or_pattern member %q to stay mapped to %q after postprocess, got %q",
					nodeText(srcBytes, srcFirst),
					nodeText(dstBytes, dstFirst),
					nodeText(dstBytes, got),
				)
			}
		})
	})
}
