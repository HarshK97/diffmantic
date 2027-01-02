package engine

import (
	"testing"

	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter"
)

func TestLCSLabelIdentical(t *testing.T) {
	srcA := []byte("package p\nvar ( x = 1\n y = 2 )\n")
	srcB := []byte("package p\nvar ( x = 1\n y = 2 )\n")

	rootA, err := treesitter.Parse(srcA, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(srcB, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	x1, err := testutil.FindNodeByText(rootA, srcA, "x")
	if err != nil {
		t.Fatal(err)
	}
	y1, err := testutil.FindNodeByText(rootA, srcA, "y")
	if err != nil {
		t.Fatal(err)
	}
	x2, err := testutil.FindNodeByText(rootB, srcB, "x")
	if err != nil {
		t.Fatal(err)
	}
	y2, err := testutil.FindNodeByText(rootB, srcB, "y")
	if err != nil {
		t.Fatal(err)
	}

	pairs := LCSLabel([]*treesitter.ASTNode{x1, y1}, []*treesitter.ASTNode{x2, y2})
	if len(pairs) != 2 {
		t.Errorf("identical seqs: want 2 pairs, got %d", len(pairs))
	}
}

func TestLCSLabelPartial(t *testing.T) {
	srcA := []byte("package p\nvar ( x = 1\n y = 2\n z = 3 )\n")
	srcB := []byte("package p\nvar ( x = 1\n z = 3 )\n")

	rootA, err := treesitter.Parse(srcA, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(srcB, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	x1, _ := testutil.FindNodeByText(rootA, srcA, "x")
	y1, _ := testutil.FindNodeByText(rootA, srcA, "y")
	z1, _ := testutil.FindNodeByText(rootA, srcA, "z")

	x2, _ := testutil.FindNodeByText(rootB, srcB, "x")
	z2, _ := testutil.FindNodeByText(rootB, srcB, "z")

	pairs := LCSLabel([]*treesitter.ASTNode{x1, y1, z1}, []*treesitter.ASTNode{x2, z2})
	if len(pairs) != 2 {
		t.Errorf("partial match: want 2 pairs, got %d", len(pairs))
	}
	if pairs[0][0].Label != "x" || pairs[1][0].Label != "z" {
		t.Error("LCS should match x and z")
	}
}

func TestLCSLabelEmpty(t *testing.T) {
	src := []byte("package p\nvar x = 1\n")
	root, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	x, _ := testutil.FindNodeByText(root, src, "x")
	a := []*treesitter.ASTNode{x}

	if pairs := LCSLabel(nil, a); pairs != nil {
		t.Error("nil seq1 should return nil")
	}
	if pairs := LCSLabel(a, nil); pairs != nil {
		t.Error("nil seq2 should return nil")
	}
}

func TestLCSLabelNoMatch(t *testing.T) {
	srcA := []byte("package p\nvar x = 1\n")
	srcB := []byte("package p\nvar y = 1\n")

	rootA, err := treesitter.Parse(srcA, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(srcB, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	x, _ := testutil.FindNodeByText(rootA, srcA, "x")
	y, _ := testutil.FindNodeByText(rootB, srcB, "y")

	pairs := LCSLabel([]*treesitter.ASTNode{x}, []*treesitter.ASTNode{y})
	if len(pairs) != 0 {
		t.Errorf("no match: want 0 pairs, got %d", len(pairs))
	}
}

func TestLCSStructureBasic(t *testing.T) {
	// Matches same structure even if labels differ.
	srcA := []byte("package p\nfunc f() { foo(1) }\n")
	srcB := []byte("package p\nfunc f() { bar(2) }\n")

	rootA, err := treesitter.Parse(srcA, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(srcB, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	callA, err := testutil.FindNodeByText(rootA, srcA, "foo(1)")
	if err != nil {
		t.Fatal(err)
	}
	callB, err := testutil.FindNodeByText(rootB, srcB, "bar(2)")
	if err != nil {
		t.Fatal(err)
	}

	pairs := LCSStructure([]*treesitter.ASTNode{callA}, []*treesitter.ASTNode{callB}, nil)
	if len(pairs) != 1 {
		t.Errorf("structural match: want 1 pair, got %d", len(pairs))
	}
}

func TestLCSStructureDiffShape(t *testing.T) {
	srcA := []byte("package p\nfunc f() { foo(1) }\n")
	srcB := []byte("package p\nfunc f() { bar(1, 2) }\n")

	rootA, err := treesitter.Parse(srcA, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(srcB, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	callA, err := testutil.FindNodeByText(rootA, srcA, "foo(1)")
	if err != nil {
		t.Fatal(err)
	}
	callB, err := testutil.FindNodeByText(rootB, srcB, "bar(1, 2)")
	if err != nil {
		t.Fatal(err)
	}

	pairs := LCSStructure([]*treesitter.ASTNode{callA}, []*treesitter.ASTNode{callB}, nil)
	if len(pairs) != 0 {
		t.Errorf("different shape: want 0 pairs, got %d", len(pairs))
	}
}

func TestChildIndex(t *testing.T) {
	src := []byte("package p\nfunc f() { x(); y() }\n")
	root, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	c0 := root.Children[0]
	c1 := root.Children[1]

	if got := c0.ChildIndex(); got != 0 {
		t.Errorf("c0.ChildIndex() = %d, want 0", got)
	}
	if got := c1.ChildIndex(); got != 1 {
		t.Errorf("c1.ChildIndex() = %d, want 1", got)
	}
}

func TestChildIndexNoParent(t *testing.T) {
	src := []byte("package p\n")
	root, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	if got := root.ChildIndex(); got != -1 {
		t.Errorf("orphan ChildIndex() = %d, want -1", got)
	}
	var nilNode *treesitter.ASTNode
	if got := nilNode.ChildIndex(); got != -1 {
		t.Errorf("nil ChildIndex() = %d, want -1", got)
	}
}

func TestScorePartner(t *testing.T) {
	srcA := []byte("package p\nfunc f() { x() }\n")
	srcB := []byte("package p\nfunc f() { x() }\n")

	rootA, err := treesitter.Parse(srcA, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(srcB, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	idA, err := testutil.FindNodeByText(rootA, srcA, "x")
	if err != nil {
		t.Fatal(err)
	}
	idB, err := testutil.FindNodeByText(rootB, srcB, "x")
	if err != nil {
		t.Fatal(err)
	}

	score := scorePartner(idA, idB, idA.ChildIndex(), nil)
	if score < 100 {
		t.Errorf("same position + label should score >= 100, got %d", score)
	}
}

func TestLCS_PairRoleAndFieldMutualExclusion(t *testing.T) {
	oldSrc := []byte("options = {\n    \"token\": 100,\n}\n")
	newSrc := []byte("options = {\n    \"auth_key\": \"token\",\n}\n")

	oldAST, err := treesitter.Parse(oldSrc, "old.py")
	if err != nil {
		t.Fatal(err)
	}
	newAST, err := treesitter.Parse(newSrc, "new.py")
	if err != nil {
		t.Fatal(err)
	}
	if oldAST.HasError || newAST.HasError {
		t.Fatalf("unexpected parse errors: old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
	}

	key1, err := testutil.FindNodeByText(oldAST, oldSrc, `"token"`, "string")
	if err != nil {
		t.Fatal(err)
	}
	val1, err := testutil.FindNodeByText(oldAST, oldSrc, `100`, "integer")
	if err != nil {
		t.Fatal(err)
	}
	key2, err := testutil.FindNodeByText(newAST, newSrc, `"auth_key"`, "string")
	if err != nil {
		t.Fatal(err)
	}
	val2, err := testutil.FindNodeByText(newAST, newSrc, `"token"`, "string")
	if err != nil {
		t.Fatal(err)
	}

	if pairs := LCSLabel([]*treesitter.ASTNode{key1, val1}, []*treesitter.ASTNode{key2, val2}); len(pairs) != 0 {
		t.Errorf("LCSLabel should not pair key with value across colon, got %d pairs", len(pairs))
	}
	if score := scorePartner(key1, val2, key1.ChildIndex(), nil); score >= 0 {
		t.Errorf("scorePartner should reject key paired with value across colon, got %d", score)
	}

	swapOld := []byte("options = {\n    \"k\": 1,\n}\n")
	swapNew := []byte("options = {\n    1: \"k\",\n}\n")
	swapOldAST, err := treesitter.Parse(swapOld, "old.py")
	if err != nil {
		t.Fatal(err)
	}
	swapNewAST, err := treesitter.Parse(swapNew, "new.py")
	if err != nil {
		t.Fatal(err)
	}
	if swapOldAST.HasError || swapNewAST.HasError {
		t.Fatalf("unexpected parse errors: old=%d new=%d", swapOldAST.ParseErrorCount, swapNewAST.ParseErrorCount)
	}
	sKey1, err := testutil.FindNodeByText(swapOldAST, swapOld, `"k"`, "string")
	if err != nil {
		t.Fatal(err)
	}
	sVal1, err := testutil.FindNodeByText(swapOldAST, swapOld, `1`, "integer")
	if err != nil {
		t.Fatal(err)
	}
	sKey2, err := testutil.FindNodeByText(swapNewAST, swapNew, `1`, "integer")
	if err != nil {
		t.Fatal(err)
	}
	sVal2, err := testutil.FindNodeByText(swapNewAST, swapNew, `"k"`, "string")
	if err != nil {
		t.Fatal(err)
	}

	if pairs := LCSStructure([]*treesitter.ASTNode{sKey1, sVal1}, []*treesitter.ASTNode{sKey2, sVal2}, nil); len(pairs) != 0 {
		t.Errorf("LCSStructure should not swap key and value across colon, got %d pairs", len(pairs))
	}
}
