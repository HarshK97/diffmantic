package engine

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

func TestComputeAffinity_HardConstraints(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\t{\n\t\tx := 1\n\t\t_ = x\n\t}\n}\n"
	code2 := "package main\n\nfunc f() {\n\t{\n\t\tx := 1\n\t\t_ = x\n\t}\n\tfoo()\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	blocks1 := findAllNodesByType(root1, "block")
	blocks2 := findAllNodesByType(root2, "block")
	if len(blocks1) < 2 || len(blocks2) < 2 {
		t.Fatalf("expected at least 2 blocks each")
	}
	t1 := blocks1[1] // inner block
	c := blocks2[1]  // inner block
	leaf1 := findFirstNode(t1, func(n *treesitter.ASTNode) bool { return n.Label == "x" })
	leaf2 := findFirstNode(c, func(n *treesitter.ASTNode) bool { return n.Label == "x" })
	if leaf1 == nil || leaf2 == nil {
		t.Fatalf("expected x leaves")
	}

	m := NewMapping()

	// 1. Without common descendants, affinity should be -1.0
	scoreNoCommon := computeAffinity(t1, c, m, DefaultAffinityWeights, false)
	if scoreNoCommon != -1.0 {
		t.Errorf("expected -1.0 for no common descendants, got %f", scoreNoCommon)
	}

	m.Add(leaf1, leaf2)

	// 2. Already mapped destination candidate should return -1.0
	cMapped := blocks2[0] // outer block
	m.Add(t1, cMapped)
	scoreAlreadyMapped := computeAffinity(t1, cMapped, m, DefaultAffinityWeights, false)
	if scoreAlreadyMapped != -1.0 {
		t.Errorf("expected -1.0 for already mapped candidate, got %f", scoreAlreadyMapped)
	}

	// 3. Incompatible types should return -1.0
	m2 := NewMapping()
	m2.Add(leaf1, leaf2)
	cDiffType := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "expression_statement" })
	if cDiffType == nil {
		t.Fatal("failed to find expression_statement")
	}
	scoreDiffType := computeAffinity(t1, cDiffType, m2, DefaultAffinityWeights, false)
	if scoreDiffType != -1.0 {
		t.Errorf("expected -1.0 for incompatible types, got %f", scoreDiffType)
	}
}

func TestComputeAffinity_ScopeProximity(t *testing.T) {
	code1 := `package main

func fnA() {
	val := 1
	_ = val
}

func fnB() {
	val := 1
	_ = val
}
`
	code2 := `package main

func fnA() {
	val := 1
	_ = val
}

func fnB() {
	val := 1
	_ = val
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	funcs1 := findAllNodesByType(root1, "function_declaration")
	funcs2 := findAllNodesByType(root2, "function_declaration")
	if len(funcs1) < 2 || len(funcs2) < 2 {
		t.Fatalf("expected 2 functions")
	}
	scopeA1, scopeB1 := funcs1[0], funcs1[1]
	scopeA2, scopeB2 := funcs2[0], funcs2[1]

	b1 := findFirstNode(scopeA1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	b2 := findFirstNode(scopeA2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	b3 := findFirstNode(scopeB2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	l1 := findFirstNode(b1, func(n *treesitter.ASTNode) bool { return n.Label == "val" })
	l2 := findFirstNode(b2, func(n *treesitter.ASTNode) bool { return n.Label == "val" })
	l3 := findFirstNode(b3, func(n *treesitter.ASTNode) bool { return n.Label == "val" })

	m := NewMapping()
	m.Add(l1, l2)
	m.Add(scopeA1, scopeA2)

	scoreInScope := computeAffinity(b1, b2, m, DefaultAffinityWeights, false)

	mCross := NewMapping()
	mCross.Add(l1, l3)
	mCross.Add(scopeA1, scopeA2)
	mCross.Add(scopeB1, scopeB2)

	scoreCrossScope := computeAffinity(b1, b3, mCross, DefaultAffinityWeights, false)

	if scoreInScope <= scoreCrossScope {
		t.Errorf("expected in-scope affinity (%f) > cross-scope affinity (%f)", scoreInScope, scoreCrossScope)
	}
}

func TestComputeAffinity_PositionalAlignment(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\t_ = []int{a, b}\n}\n"
	code2 := "package main\n\nfunc f() {\n\t_ = []int{a, b}\n}\n"
	codeShifted := "package main\n\nfunc f() {\n\t_ = []int{b, a}\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")
	rootShifted := parseSnippet(t, codeShifted, "test.go")

	item1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	item2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	item2Shifted := findFirstNode(rootShifted, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	if item1 == nil || item2 == nil || item2Shifted == nil {
		t.Fatalf("failed to find 'a' nodes")
	}

	m := NewMapping()
	m.Add(item1, item2)

	scoreSamePos := computeAffinity(item1, item2, m, DefaultAffinityWeights, false)

	mShifted := NewMapping()
	mShifted.Add(item1, item2Shifted)

	scoreShifted := computeAffinity(item1, item2Shifted, mShifted, DefaultAffinityWeights, false)
	if scoreSamePos < scoreShifted {
		t.Errorf("expected same positional score (%f) >= shifted score (%f)", scoreSamePos, scoreShifted)
	}

	// Unordered parent container ignores positional differences
	parent1 := item1.Parent
	parent2 := item2.Parent
	if parent1 != nil && parent2 != nil {
		parent1.IsUnordered = true
		parent2.IsUnordered = true
		scoreUnordered := computeAffinity(item1, item2, m, DefaultAffinityWeights, false)
		if scoreUnordered < scoreSamePos {
			t.Errorf("expected unordered score (%f) to be neutral/maximal", scoreUnordered)
		}
	}
}

func TestComputeAffinity_KeyBonus(t *testing.T) {
	py1 := "d = {'name': 'alice'}\n"
	py2 := "d = {'name': 'alice'}\n"
	py3 := "d = {'other': 'alice'}\n"
	root1 := parseSnippet(t, py1, "test.py")
	root2 := parseSnippet(t, py2, "test.py")
	root3 := parseSnippet(t, py3, "test.py")

	pair1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "pair" })
	pair2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "pair" })
	pair3 := findFirstNode(root3, func(n *treesitter.ASTNode) bool { return n.Type == "pair" })
	if pair1 == nil || pair2 == nil || pair3 == nil {
		t.Fatalf("failed to find pair nodes")
	}

	v1 := pair1.Children[len(pair1.Children)-1]
	v2 := pair2.Children[len(pair2.Children)-1]
	v3 := pair3.Children[len(pair3.Children)-1]

	m := NewMapping()
	m.Add(v1, v2)

	scoreSameKey := computeAffinity(pair1, pair2, m, DefaultAffinityWeights, false)

	mDiff := NewMapping()
	mDiff.Add(v1, v3)
	scoreDiffKey := computeAffinity(pair1, pair3, mDiff, DefaultAffinityWeights, false)

	if scoreSameKey <= scoreDiffKey {
		t.Errorf("expected same key score (%f) > different key score (%f)", scoreSameKey, scoreDiffKey)
	}
}

func TestComputeAffinity_SmallSubtreeScopeGate(t *testing.T) {
	code1 := "package main\n\nfunc f1() {\n\t_ = x + y\n}\n\nfunc other() {}\n"
	code2 := "package main\n\nfunc f2() {\n\t_ = x + y\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	sub1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	sub2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	if sub1 == nil || sub2 == nil {
		t.Fatalf("failed to find binary_expression")
	}

	anc1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool {
		return n.Type == "function_declaration" && findFirstNode(n, func(c *treesitter.ASTNode) bool { return c.Label == "f1" }) != nil
	})
	otherAnc := findFirstNode(root1, func(n *treesitter.ASTNode) bool {
		return n.Type == "function_declaration" && findFirstNode(n, func(c *treesitter.ASTNode) bool { return c.Label == "other" }) != nil
	})
	if anc1 == nil || otherAnc == nil {
		t.Fatalf("failed to find function declarations")
	}

	l1 := findFirstNode(sub1, func(n *treesitter.ASTNode) bool { return n.Label == "x" })
	l2 := findFirstNode(sub2, func(n *treesitter.ASTNode) bool { return n.Label == "x" })
	if l1 == nil || l2 == nil {
		t.Fatalf("failed to find 'x' leaves")
	}

	m := NewMapping()
	m.Add(l1, l2)
	m.Add(anc1, otherAnc)

	score := computeAffinity(sub1, sub2, m, DefaultAffinityWeights, false)
	if score != -1.0 {
		t.Errorf("expected -1.0 for small subtree crossing scope boundary, got %f", score)
	}
}

func TestComputeAffinity_DepthPenaltyFires(t *testing.T) {
	codeSame1 := "package main\n\nfunc f() {\n\t{\n\t\tshared := 1\n\t\tx := 2\n\t\t_ = shared\n\t\t_ = x\n\t}\n}\n"
	codeSame2 := "package main\n\nfunc f() {\n\t{\n\t\tshared := 1\n\t\tx := 2\n\t\t_ = shared\n\t\t_ = x\n\t}\n}\n"
	rootSame1 := parseSnippet(t, codeSame1, "test.go")
	rootSame2 := parseSnippet(t, codeSame2, "test.go")

	blocks1 := findAllNodesByType(rootSame1, "block")
	blocks2 := findAllNodesByType(rootSame2, "block")
	block1 := blocks1[1]
	block2 := blocks2[1]
	parent1 := findFirstNode(rootSame1, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	parent2 := findFirstNode(rootSame2, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })

	sharedLeaf1 := findFirstNode(block1, func(n *treesitter.ASTNode) bool { return n.Label == "shared" })
	sharedLeaf2 := findFirstNode(block2, func(n *treesitter.ASTNode) bool { return n.Label == "shared" })

	mSame := NewMapping()
	mSame.Add(sharedLeaf1, sharedLeaf2)
	mSame.Add(parent1, parent2)
	scoreSameDepth := computeAffinity(block1, block2, mSame, DefaultAffinityWeights, false)

	// Cross-depth: block1Deep is nested under if inside parent1Deep.
	codeDeep := "package main\n\nfunc f() {\n\tif cond {\n\t\t{\n\t\t\tshared := 1\n\t\t\tx := 2\n\t\t\t_ = shared\n\t\t\t_ = x\n\t\t}\n\t}\n}\n"
	rootDeep := parseSnippet(t, codeDeep, "test.go")
	blocksDeep := findAllNodesByType(rootDeep, "block")
	block1Deep := blocksDeep[len(blocksDeep)-1]
	parent1Deep := findFirstNode(rootDeep, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	sharedLeaf1d := findFirstNode(block1Deep, func(n *treesitter.ASTNode) bool { return n.Label == "shared" })

	mDeep := NewMapping()
	mDeep.Add(sharedLeaf1d, sharedLeaf2)
	mDeep.Add(parent1Deep, parent2)
	scoreCrossDepth := computeAffinity(block1Deep, block2, mDeep, DefaultAffinityWeights, false)

	if scoreSameDepth <= scoreCrossDepth {
		t.Errorf("depth penalty did not fire: same-depth %f should exceed cross-depth %f", scoreSameDepth, scoreCrossDepth)
	}
}

func TestContestContainers_SiblingArbitration(t *testing.T) {
	code1 := `const a = [
  {"name": "early", "url": "url_match"},
  {"name": "stationary", "desc": "desc_match", "fileMatch": "file_match"}
];
`
	code2 := `const b = [
  {"name": "stationary_updated", "desc": "desc_match", "fileMatch": "file_match", "url": "url_match"}
];
`
	root1 := parseSnippet(t, code1, "test.js")
	root2 := parseSnippet(t, code2, "test.js")

	array1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "array" })
	array2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "array" })
	if array1 == nil || array2 == nil {
		t.Fatalf("expected arrays in root1 and root2")
	}

	objects1 := findAllNodesByType(array1, "object")
	if len(objects1) < 2 {
		t.Fatalf("expected at least 2 objects in root1, got %d", len(objects1))
	}
	t1Early := objects1[0]
	t1Stationary := objects1[1]

	t2 := findFirstNode(array2, func(n *treesitter.ASTNode) bool { return n.Type == "object" })
	if t2 == nil {
		t.Fatal("failed to find object in root2")
	}

	leafURL1 := findFirstNode(t1Early, func(n *treesitter.ASTNode) bool { return n.Label == `"url_match"` })
	leafURL2 := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Label == `"url_match"` })
	leafDesc1 := findFirstNode(t1Stationary, func(n *treesitter.ASTNode) bool { return n.Label == `"desc_match"` })
	leafDesc2 := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Label == `"desc_match"` })
	leafMatch1 := findFirstNode(t1Stationary, func(n *treesitter.ASTNode) bool { return n.Label == `"file_match"` })
	leafMatch2 := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Label == `"file_match"` })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(array1, array2)
	m.Add(leafURL1, leafURL2)
	m.Add(leafDesc1, leafDesc2)
	m.Add(leafMatch1, leafMatch2)

	// Simulate BottomUp greedy post-order: t1Early grabbed t2
	m.Add(t1Early, t2)

	ContestContainers(root1, root2, m, nil)

	// Sibling contest should reassign t2 from t1Early to t1Stationary
	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), `{"name": "early", "url": "url_match"}`)
	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		`{"name": "stationary", "desc": "desc_match", "fileMatch": "file_match"}`,
		`{"name": "stationary_updated", "desc": "desc_match", "fileMatch": "file_match", "url": "url_match"}`)
	testutil.AssertNotMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(), `"url_match"`, `"url_match"`)
}

func TestContestContainers_VerticalHierarchy(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\tif true {\n\t\tpanic(\"throw\")\n\t}\n}\n"
	code2 := "package main\n\nfunc f() {\n\tpanic(\"throw\")\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	func1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	func2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	if func1 == nil || func2 == nil {
		t.Fatal("failed to find function_declaration")
	}

	blocks1 := findAllNodesByType(root1, "block")
	if len(blocks1) < 2 {
		t.Fatalf("expected at least 2 blocks in root1")
	}
	inner1 := blocks1[1]

	outer2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	if outer2 == nil {
		t.Fatal("failed to find block in root2")
	}

	innerThrow1 := findFirstNode(inner1, func(n *treesitter.ASTNode) bool { return n.Label == `"throw"` })
	innerThrow2 := findFirstNode(outer2, func(n *treesitter.ASTNode) bool { return n.Label == `"throw"` })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(func1, func2)
	m.Add(innerThrow1, innerThrow2)
	m.Add(inner1, outer2) // Inner block greedily stole outer function body

	ContestContainers(root1, root2, m, nil)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "{\n\t\tpanic(\"throw\")\n\t}")
	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		"{\n\tif true {\n\t\tpanic(\"throw\")\n\t}\n}",
		"{\n\tpanic(\"throw\")\n}")
}

func TestRollupMatchedContainers_UnmatchedBodyGuard(t *testing.T) {
	code1 := "package main\n\nfunc Foo(t int) {\n\tstatementInOld()\n}\n"
	code2 := "package main\n\nfunc Bar(t int) {\n\tstatementInNew()\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	f1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	f2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	p1 := findFirstNode(f1, func(n *treesitter.ASTNode) bool { return n.Type == "parameter_list" })
	p2 := findFirstNode(f2, func(n *treesitter.ASTNode) bool { return n.Type == "parameter_list" })

	m := NewMapping()
	m.Add(p1, p2)
	t1 := findFirstNode(p1, func(n *treesitter.ASTNode) bool { return n.Label == "t" })
	t2 := findFirstNode(p2, func(n *treesitter.ASTNode) bool { return n.Label == "t" })
	m.Add(t1, t2)

	RollupMatchedContainers(root1, root2, m)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "func Foo(t int) {\n\tstatementInOld()\n}")
}

func TestRollupMatchedContainers_MassWeighting(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\tx = a + b\n}\n"
	code2 := "package main\n\nfunc f() {\n\tx = other\n\tx = a + b\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	func1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	func2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	block1 := findFirstNode(func1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	block2 := findFirstNode(func2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	decl1 := findAllNodesByType(root1, "assignment_statement")
	t1 := decl1[0] // x = a + b
	bin1 := findFirstNode(t1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

	decl2 := findAllNodesByType(root2, "assignment_statement")
	c2Wrong := decl2[0] // x = other
	c2Right := decl2[1] // x = a + b
	bin2 := findFirstNode(c2Right, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

	leafOp1 := findFirstNode(t1, func(n *treesitter.ASTNode) bool { return n.Label == "=" })
	leafOp2 := findFirstNode(c2Wrong, func(n *treesitter.ASTNode) bool { return n.Label == "=" })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(func1, func2)
	m.Add(block1, block2)
	m.Add(leafOp1, leafOp2)
	addIsomorphicPairs(bin1, bin2, m)

	RollupMatchedContainers(root1, root2, m)

	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(), "x = a + b", "x = a + b")
}

func TestRollupMatchedContainers_TieBreaking_ScopeAffinity(t *testing.T) {
	code1 := `package main

func func1() {
	x = 1
}
`
	code2 := `package main

func func1() {
	x = 1
}

func func2() {
	x = 1
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	funcs1 := findAllNodesByType(root1, "function_declaration")
	funcs2 := findAllNodesByType(root2, "function_declaration")
	func1Src := funcs1[0]
	func1Dst, func2Dst := funcs2[0], funcs2[1]

	t1 := findFirstNode(func1Src, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })
	candInScope := findFirstNode(func1Dst, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })
	candForeign := findFirstNode(func2Dst, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(func1Src, func1Dst)

	r := rules.Get("go")
	superior := isSuperiorCandidate(candInScope, candForeign, t1, m, r)
	if !superior {
		t.Errorf("expected candInScope to be superior to candForeign via Tier 1 Scope Affinity")
	}

	inferior := isSuperiorCandidate(candForeign, candInScope, t1, m, r)
	if inferior {
		t.Errorf("expected candForeign NOT to be superior to candInScope via Tier 1 Scope Affinity")
	}
}

func TestRollupMatchedContainers_TieBreaking_LineDistance(t *testing.T) {
	code1 := `package main

func f() {
	x = 1
}
`
	code2 := "package main\n\nfunc f() {\n\tx = 1\n" +
		strings.Repeat("\n", 20) +
		"\tx = 1\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	t1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })
	stmts2 := findAllNodesByType(root2, "assignment_statement")
	if len(stmts2) < 2 {
		t.Fatalf("expected 2 assignment_statements in root2")
	}
	candClose := stmts2[0]
	candFar := stmts2[1]

	m := NewMapping()
	m.Add(root1, root2)

	r := rules.Get("go")
	if !isSuperiorCandidate(candClose, candFar, t1, m, r) {
		t.Errorf("expected candClose to defeat candFar via Tier 2 Drift-Compensated Proximity")
	}
	if isSuperiorCandidate(candFar, candClose, t1, m, r) {
		t.Errorf("expected candFar to lose to candClose via Tier 2 Drift-Compensated Proximity")
	}
}

func TestRollupMatchedContainers_TieBreaking_NodeID(t *testing.T) {
	code1 := `package main

func f() {
	x = 1
}
`
	code2 := `package main

func f() {
	x = 1; x = 1
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	t1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })
	stmts2 := findAllNodesByType(root2, "assignment_statement")
	if len(stmts2) < 2 {
		t.Fatalf("expected 2 assignment_statements in root2")
	}
	candFirst := stmts2[0]
	candSecond := stmts2[1]

	if candFirst.ID >= candSecond.ID {
		t.Fatalf("expected candFirst.ID (%d) < candSecond.ID (%d)", candFirst.ID, candSecond.ID)
	}

	m := NewMapping()
	m.Add(root1, root2)

	r := rules.Get("go")
	if !isSuperiorCandidate(candFirst, candSecond, t1, m, r) {
		t.Errorf("expected candFirst to defeat candSecond via Tier 3 Pre-order Node ID")
	}
	if isSuperiorCandidate(candSecond, candFirst, t1, m, r) {
		t.Errorf("expected candSecond to lose to candFirst via Tier 3 Pre-order Node ID")
	}
}

func TestContestContainers_VerticalReclaim(t *testing.T) {
	code1 := `package main

func f() {
	if true {
		pairCount = len(pairs)
	}
	s.cpySrcToDst = make(map[key]val, pairCount)
}
`
	code2 := `package main

func f() {
	s.cpySrcToDst = make(map[key]val, len(pairs))
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	func1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	func2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	block1 := findFirstNode(func1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	block2 := findFirstNode(func2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	stmts1 := findAllNodesByType(block1, "assignment_statement")
	currentT1 := stmts1[0] // pairCount = len(pairs)
	candidate := stmts1[1] // s.cpySrcToDst = make(...)

	t2 := findFirstNode(block2, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(func1, func2)
	m.Add(block1, block2)

	lhsOld := findFirstNode(candidate, func(n *treesitter.ASTNode) bool { return n.Type == "selector_expression" })
	lhsNew := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Type == "selector_expression" })
	m.Add(lhsOld, lhsNew)
	for i := range lhsOld.Children {
		m.Add(lhsOld.Children[i], lhsNew.Children[i])
	}

	mapTypeOld := findFirstNode(candidate, func(n *treesitter.ASTNode) bool { return n.Type == "map_type" })
	mapTypeNew := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Type == "map_type" })
	m.Add(mapTypeOld, mapTypeNew)
	for i := range mapTypeOld.Children {
		m.Add(mapTypeOld.Children[i], mapTypeNew.Children[i])
	}

	// Simulate BottomUp greedily matching currentT1 to t2 before contest:
	m.Add(currentT1, t2)
	opDecomp := findFirstNode(currentT1, func(n *treesitter.ASTNode) bool { return n.Label == "=" })
	opNew := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Label == "=" })
	m.Add(opDecomp, opNew)
	rhsDecomp := findFirstNode(currentT1, func(n *treesitter.ASTNode) bool { return n.Type == "call_expression" })
	rhsNew := findFirstNode(t2, func(n *treesitter.ASTNode) bool { return n.Type == "call_expression" })
	m.Add(rhsDecomp, rhsNew)

	ContestContainers(root1, root2, m, nil)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "pairCount = len(pairs)")
	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		"s.cpySrcToDst = make(map[key]val, pairCount)",
		"s.cpySrcToDst = make(map[key]val, len(pairs))")
	testutil.AssertMappedTextQuery(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		testutil.TextQuery{Text: "=", Occurrence: 2},
		testutil.TextQuery{Text: "=", Occurrence: 1})
}

func TestRollupMatchedContainers_CrossStatementBoundaryGuard(t *testing.T) {
	code1 := `package main

func f() {
	if a && b {
	}
}
`
	code2 := `package main

func f() {
	if a && c {
	}
	if b && d {
	}
}
`
	codeOther := `package main

func other() {
	if true {
	}
	if true {
	}
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")
	rootOther := parseSnippet(t, codeOther, "test.go")

	block1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	block2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	ifStmt1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	cond1 := findFirstNode(ifStmt1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	body1 := findFirstNode(ifStmt1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	ifStmts2 := findAllNodesByType(root2, "if_statement")
	ifStmt2, ifStmt3 := ifStmts2[0], ifStmts2[1]
	cond2 := findFirstNode(ifStmt2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	body2 := findFirstNode(ifStmt2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	cond3 := findFirstNode(ifStmt3, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	body3 := findFirstNode(ifStmt3, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	otherStmts := findAllNodesByType(rootOther, "if_statement")
	otherStmtA, otherStmtB := otherStmts[0], otherStmts[1]
	otherBodyA := findFirstNode(otherStmtA, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	otherBodyB := findFirstNode(otherStmtB, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	childA1 := findFirstNode(cond1, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	childB1 := findFirstNode(cond1, func(n *treesitter.ASTNode) bool { return n.Label == "b" })
	childA2 := findFirstNode(cond2, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	childB2 := findFirstNode(cond3, func(n *treesitter.ASTNode) bool { return n.Label == "b" })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(block1, block2)
	m.Add(otherStmtA, ifStmt2)
	m.Add(otherBodyA, body2)
	m.Add(otherStmtB, ifStmt3)
	m.Add(otherBodyB, body3)
	m.Add(childA1, childA2)
	m.Add(childB1, childB2)

	if !hasForeignBodyOwner(cond1, cond2, m, nil) {
		t.Errorf("expected hasForeignBodyOwner to reject cond1 vs cond2 across distinct statements")
	}

	mReverse := NewMapping()
	mReverse.Add(body1, body2)
	if !hasForeignBodyOwner(cond1, cond3, mReverse, nil) {
		t.Errorf("expected hasForeignBodyOwner to reject cond1 vs cond3 when body1 is mapped outside cond3")
	}

	RollupMatchedContainers(root1, root2, m)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "a && b")
}

func TestHasForeignBodyOwner_InitializerStatementPermitted(t *testing.T) {
	code1 := `package main

func f() {
	if init := 1; cond > 0 {
		body()
	}
}
`
	code2 := `package main

func f() {
	assign = 2
	if cond > 0 {
		body()
	}
}
`
	codeOther := `package main

func other() {
	if otherCond > 0 {
		otherBody()
	}
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")
	rootOther := parseSnippet(t, codeOther, "test.go")

	init1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "short_var_declaration" })
	cond1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	body1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "block" && n.Parent.Type == "if_statement" })

	assign2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })
	body2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "block" && n.Parent.Type == "if_statement" })

	otherCond := findFirstNode(rootOther, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

	m := NewMapping()
	m.Add(body1, body2)

	// Moving an init statement outside an if statement shouldn't be blocked by foreign body checks.
	if hasForeignBodyOwner(init1, assign2, m, nil) {
		t.Errorf("expected hasForeignBodyOwner to permit initializer statement init1 vs assign2")
	}

	// But condition expressions tested against an unrelated construct must still be rejected.
	if !hasForeignBodyOwner(cond1, otherCond, m, nil) {
		t.Errorf("expected hasForeignBodyOwner to reject cond1 vs otherCond across foreign construct")
	}
}

func TestComputeAffinity_BodyBlockConsistency(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\tif cond {\n\t\tbody1()\n\t}\n}\n"
	code2 := "package main\n\nfunc f() {\n\tif cond {\n\t\tbody2()\n\t}\n}\n"
	code3 := "package main\n\nfunc f() {\n\tif cond {\n\t\tbody3()\n\t}\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")
	root3 := parseSnippet(t, code3, "test.go")

	ifStmt1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	body1 := findFirstNode(ifStmt1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	ifStmt2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	body2 := findFirstNode(ifStmt2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	ifStmt3 := findFirstNode(root3, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })

	m := NewMapping()
	m.Add(body1, body2)

	w := DefaultAffinityWeights
	scoreForeign := computeAffinity(ifStmt1, ifStmt3, m, w, false)
	if scoreForeign != -1.0 {
		t.Errorf("expected affinity to be -1.0 when candidate has foreign body block, got %f", scoreForeign)
	}

	scoreMatching := computeAffinity(ifStmt1, ifStmt2, m, w, false)
	if scoreMatching <= 0.0 {
		t.Errorf("expected positive affinity for candidate matching mapped body, got %f", scoreMatching)
	}
}

func TestRollupMatchedContainers_WrapperForeignDescendant(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\t_ = (a && (b))\n}\n"
	code2 := "package main\n\nfunc f() {\n\t_ = (a && b)\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	parens1 := findAllNodesByType(root1, "parenthesized_expression")
	outer1 := parens1[0]
	inner1 := parens1[1]

	dstParen := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "parenthesized_expression" })

	leafA1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	leafB1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Label == "b" })
	leafA2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	leafB2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Label == "b" })

	m := NewMapping()
	m.Add(leafA1, leafA2)
	m.Add(leafB1, leafB2)

	if !hasForeignMappedDescendants(inner1, dstParen, m) {
		t.Errorf("expected hasForeignMappedDescendants to be true for inner wrapper vs outer container")
	}

	if hasForeignMappedDescendants(outer1, dstParen, m) {
		t.Errorf("expected hasForeignMappedDescendants to be false for outer wrapper containing all mapped descendants")
	}
}

func TestComputeAffinity_MismatchedDeclarationNames(t *testing.T) {
	makeFunc := func(name string) (*treesitter.ASTNode, *treesitter.ASTNode, []*treesitter.ASTNode) {
		code := fmt.Sprintf("package main\n\nfunc %s() {\n\ts1()\n\ts2()\n\ts3()\n\ts4()\n}\n", name)
		root := parseSnippet(t, code, "test.go")
		decl := findFirstNode(root, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
		body := findFirstNode(decl, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
		stmts := findAllNodesByType(body, "expression_statement")
		return decl, body, stmts
	}

	t.Run("rejects function bodies across different declaration names when similarity < 60%", func(t *testing.T) {
		_, bodyA, stmtsA := makeFunc("funcA")
		_, bodyB, stmtsB := makeFunc("funcB")

		m := NewMapping()
		// Map only 1 of 4 statements (~22% similarity).
		addIsomorphicPairs(stmtsA[0], stmtsB[0], m)

		score := computeAffinity(bodyA, bodyB, m, DefaultAffinityWeights, false)
		if score != -1.0 {
			t.Errorf("expected -1.0 for low-similarity bodies under different function names, got %f", score)
		}
	})

	t.Run("allows function bodies across different declaration names when similarity >= 60%", func(t *testing.T) {
		_, bodyA, stmtsA := makeFunc("funcA")
		_, bodyB, stmtsB := makeFunc("funcB")

		m := NewMapping()
		// Map all 4 statements (>60% similarity).
		for i := range stmtsA {
			addIsomorphicPairs(stmtsA[i], stmtsB[i], m)
		}

		score := computeAffinity(bodyA, bodyB, m, DefaultAffinityWeights, false)
		if score <= 0.0 {
			t.Errorf("expected positive affinity for high-similarity bodies under different function names, got %f", score)
		}
	})

	t.Run("enforces 60% similarity threshold on declarations with different names", func(t *testing.T) {
		declA, _, stmtsA := makeFunc("funcA")
		declB, _, stmtsB := makeFunc("funcB")

		mLow := NewMapping()
		addIsomorphicPairs(stmtsA[0], stmtsB[0], mLow)
		if score := computeAffinity(declA, declB, mLow, DefaultAffinityWeights, false); score != -1.0 {
			t.Errorf("expected -1.0 for low-similarity declarations with different names, got %f", score)
		}

		mHigh := NewMapping()
		for i := range stmtsA {
			addIsomorphicPairs(stmtsA[i], stmtsB[i], mHigh)
		}
		if score := computeAffinity(declA, declB, mHigh, DefaultAffinityWeights, false); score <= 0.0 {
			t.Errorf("expected positive affinity for high-similarity declarations with different names, got %f", score)
		}
	})
}

func TestRollupMatchedContainers_MismatchedDeclarationNames(t *testing.T) {
	buildTree := func(name string) (*treesitter.ASTNode, *treesitter.ASTNode, *treesitter.ASTNode, []*treesitter.ASTNode, []byte) {
		code := fmt.Sprintf("package main\n\nfunc %s() {\n\ta()\n\tb()\n\tc()\n\td()\n\te()\n}\n", name)
		root := parseSnippet(t, code, "test.go")
		decl := findFirstNode(root, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
		body := findFirstNode(decl, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
		stmts := findAllNodesByType(body, "expression_statement")
		return root, decl, body, stmts, []byte(code)
	}

	// 2 of 5 leaves + body mapped gives ~38% Dice (< 0.60, but >= 0.30).
	root1, _, bodyA, stmtsA, codeA := buildTree("funcA")
	root2, _, bodyB, stmtsB, _ := buildTree("funcB")

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(bodyA, bodyB)
	addIsomorphicPairs(stmtsA[0], stmtsB[0], m)
	addIsomorphicPairs(stmtsA[1], stmtsB[1], m)

	RollupMatchedContainers(root1, root2, m)
	testutil.AssertUnmappedText(t, root1, codeA, m.Src(), "func funcA() {\n\ta()\n\tb()\n\tc()\n\td()\n\te()\n}")

	// Same overlap when declaration names match ("funcA" -> "funcA") should roll up (>= 30% Dice).
	rootSame2, _, bodySameA, stmtsSameA, codeSameA := buildTree("funcA")
	mSame := NewMapping()
	mSame.Add(root1, rootSame2)
	mSame.Add(bodyA, bodySameA)
	addIsomorphicPairs(stmtsA[0], stmtsSameA[0], mSame)
	addIsomorphicPairs(stmtsA[1], stmtsSameA[1], mSame)

	RollupMatchedContainers(root1, rootSame2, mSame)
	testutil.AssertMappedText(t, root1, rootSame2, codeA, codeSameA, mSame.Src(),
		"func funcA() {\n\ta()\n\tb()\n\tc()\n\td()\n\te()\n}",
		"func funcA() {\n\ta()\n\tb()\n\tc()\n\td()\n\te()\n}")
}

func TestRollupMatchedContainers_EquivalentTypeTargetVariableMismatch(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\toverlap += min(v1, v2)\n}\n"
	code2 := "package main\n\nfunc f() {\n\tmatched := min(v1, v2)\n\t_ = matched\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	assignStmt1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "assignment_statement" })
	shortDecl2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "short_var_declaration" })

	callMin1 := findFirstNode(assignStmt1, func(n *treesitter.ASTNode) bool { return n.Type == "call_expression" })
	callMin2 := findFirstNode(shortDecl2, func(n *treesitter.ASTNode) bool { return n.Type == "call_expression" })

	m := NewMapping()
	m.Add(callMin1, callMin2)
	args1 := findFirstNode(callMin1, func(n *treesitter.ASTNode) bool { return n.Type == "argument_list" })
	args2 := findFirstNode(callMin2, func(n *treesitter.ASTNode) bool { return n.Type == "argument_list" })
	if args1 != nil && args2 != nil {
		m.Add(args1, args2)
	}

	RollupMatchedContainers(root1, root2, m)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "overlap += min(v1, v2)")
}

func TestRollupMatchedContainers_SameTypeTargetVariableMismatch(t *testing.T) {
	code1 := "package main\n\nfunc f() {\n\tdstNode = ms\n}\n"
	code2 := "package main\n\nfunc f() {\n\ttoDemote = dstNode\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	idDst1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Label == "dstNode" })
	idDst2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Label == "dstNode" })

	m := NewMapping()
	m.Add(idDst1, idDst2)

	RollupMatchedContainers(root1, root2, m)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "dstNode = ms")
}

func TestHasCallCalleeOrArgMatch_UnextinguishedPeer(t *testing.T) {
	r := rules.Get("go")

	code1 := `package main

func f() {
	addSpan(spansByLine, lineIndex, fileBytes, a)
}
`
	code2 := `package main

func f() {
	_ = absorbSyntacticDelimiters(fileBytes, a)
	addSpan(spansByLine, lineIndex, fileBytes, sb)
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	call1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool {
		return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "addSpan"
	})
	callAbsorb2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool {
		return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "absorbSyntacticDelimiters"
	})
	callAddSpan2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool {
		return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "addSpan"
	})

	argA1 := findFirstNode(call1, func(n *treesitter.ASTNode) bool { return n.Label == "a" })
	argA2 := findFirstNode(callAbsorb2, func(n *treesitter.ASTNode) bool { return n.Label == "a" })

	m := NewMapping()
	m.Add(argA1, argA2)

	// callAbsorb2 shouldn't steal call1 while addSpan is still unmapped in the block.
	if hasCallCalleeOrArgMatch(call1, callAbsorb2, m, r) {
		t.Errorf("expected hasCallCalleeOrArgMatch to be false when unmapped peer with callee 'addSpan' exists in scope")
	}

	// But callAddSpan2 itself should still match call1.
	if !hasCallCalleeOrArgMatch(call1, callAddSpan2, m, r) {
		t.Errorf("expected hasCallCalleeOrArgMatch to be true for call with matching callee name")
	}
}

func TestReconcileBodyBlocks(t *testing.T) {
	t.Run("forward wrapping: re-aligns body block to outer container", func(t *testing.T) {
		code1 := "package main\n\nfunc f() {\n\tif a {\n\t\tx()\n\t}\n}\n"
		code2 := "package main\n\nfunc f() {\n\tif a {\n\t\tif b {\n\t\t\tx()\n\t\t}\n\t}\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		if1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
		body1 := findFirstNode(if1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

		ifStmts2 := findAllNodesByType(root2, "if_statement")
		if2 := ifStmts2[0]
		innerIf2 := ifStmts2[1]
		innerBody2 := findFirstNode(innerIf2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

		m := NewMapping()
		m.Add(if1, if2)
		m.Add(body1, innerBody2)

		reconcileBodyBlocks(root1, m)

		testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
			"{\n\t\tx()\n\t}",
			"{\n\t\tif b {\n\t\t\tx()\n\t\t}\n\t}")
	})

	t.Run("reverse unwrapping: re-aligns outer body block when inner was mapped", func(t *testing.T) {
		code1 := "package main\n\nfunc f() {\n\tif a {\n\t\tif b {\n\t\t\tx()\n\t\t}\n\t}\n}\n"
		code2 := "package main\n\nfunc f() {\n\tif a {\n\t\tx()\n\t}\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		ifStmts1 := findAllNodesByType(root1, "if_statement")
		if1 := ifStmts1[0]
		innerIf1 := ifStmts1[1]
		innerBody1 := findFirstNode(innerIf1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

		if2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
		body2 := findFirstNode(if2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

		m := NewMapping()
		m.Add(if1, if2)
		m.Add(innerBody1, body2)

		reconcileBodyBlocks(root1, m)

		testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
			"{\n\t\tif b {\n\t\t\tx()\n\t\t}\n\t}",
			"{\n\t\tx()\n\t}")
		testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "{\n\t\t\tx()\n\t\t}")
	})
}

func TestHasHeaderMatch(t *testing.T) {
	r := rules.Get("go")

	code1 := "package main\n\nfunc f() {\n\tif a > 0 {\n\t\tx()\n\t}\n}\n"
	code2 := "package main\n\nfunc f() {\n\tif a > 0 {\n\t\tx()\n\t}\n}\n"
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	if1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	cond1 := findFirstNode(if1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	s1 := findFirstNode(if1, func(n *treesitter.ASTNode) bool { return n.Type == "expression_statement" })

	if2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	cond2 := findFirstNode(if2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	s2 := findFirstNode(if2, func(n *treesitter.ASTNode) bool { return n.Type == "expression_statement" })

	m := NewMapping()
	if hasHeaderMatch(if1, if2, m, r) {
		t.Errorf("expected hasHeaderMatch to be false with empty mapping")
	}

	m.Add(s1, s2)
	if hasHeaderMatch(if1, if2, m, r) {
		t.Errorf("expected hasHeaderMatch to be false when only body nodes match")
	}

	m.Add(cond1, cond2)
	if !hasHeaderMatch(if1, if2, m, r) {
		t.Errorf("expected hasHeaderMatch to be true when header condition matches")
	}
}

func TestHasForeignHeaderOwner_MinorityStraySubexpression(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `package main

func f(src, dst, r *int) {
	if src == nil || dst == nil || r == nil {
		foo("old")
	}
	if bar(src, dst) {
		baz(1)
	}
}
`
		dst := `package main

func f(src, dst, r *int) {
	if src == nil || dst == nil {
		foo("new")
	}
	if bar(src, dst) && r == nil {
		baz(2)
	}
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBytes := []byte(src)
		dstBytes := []byte(dst)
		part := NewLinePartition(srcBytes, dstBytes)
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"func f(src, dst, r *int)",
			"func f(src, dst, r *int)",
		)

		// 2. Both if statements map in place across minority stray subexpressions
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"if src == nil || dst == nil || r == nil {\n\t\tfoo(\"old\")\n\t}",
			"if src == nil || dst == nil {\n\t\tfoo(\"new\")\n\t}",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"if bar(src, dst) {\n\t\tbaz(1)\n\t}",
			"if bar(src, dst) && r == nil {\n\t\tbaz(2)\n\t}",
		)

		// 3. Whole-snippet verification: calls inside if blocks map in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"foo(\"old\")",
			"foo(\"new\")",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"baz(1)",
			"baz(2)",
		)
	})
}

func TestRollupMatchedContainers_ScopePreservedGuard(t *testing.T) {
	code1 := `package main

func test() {
	if !r.IsCaseClause("foo") {
		t.Errorf()
	}
}
`
	code2 := `package main

func test() {
	for i := 0; i < 10; i++ {
		if got := r.IsCaseClause("foo"); got != tt.want {
			t.Errorf()
		}
	}
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	fn1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	fn2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "function_declaration" })
	fnBlock1 := findFirstNode(fn1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })
	fnBlock2 := findFirstNode(fn2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	if1 := findFirstNode(fnBlock1, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	if2 := findFirstNode(fnBlock2, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })

	call1 := findFirstNode(if1, func(n *treesitter.ASTNode) bool { return n.Type == "call_expression" })
	call2 := findFirstNode(if2, func(n *treesitter.ASTNode) bool { return n.Type == "call_expression" })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(fn1, fn2)
	m.Add(fnBlock1, fnBlock2)
	if call1 != nil && call2 != nil {
		m.Add(call1, call2)
	}

	RollupMatchedContainers(fn1, fn2, m)

	testutil.AssertNotMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		"if !r.IsCaseClause(\"foo\") {\n\t\tt.Errorf()\n\t}",
		"if got := r.IsCaseClause(\"foo\"); got != tt.want {\n\t\t\tt.Errorf()\n\t\t}")
}

func TestBottomUp_BinaryChainLeadingOperandDeletion(t *testing.T) {
	code1 := `package main

func f(n *Node) bool {
	return isOp(n) || isPunct(n) || n.IsKeyword || isKw(n)
}
`
	code2 := `package main

func f(n *Node) bool {
	return isPunct(n) || n.IsKeyword || isKw(n)
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")

	ret1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "return_statement" })
	ret2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "return_statement" })

	r := rules.Get("go")
	oldB := findFirstNode(ret1, func(n *treesitter.ASTNode) bool { return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "isPunct" })
	newB := findFirstNode(ret2, func(n *treesitter.ASTNode) bool { return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "isPunct" })

	oldD := findFirstNode(ret1, func(n *treesitter.ASTNode) bool { return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "isKw" })
	newD := findFirstNode(ret2, func(n *treesitter.ASTNode) bool { return r.IsCall(n.Type) && extractCalleeLabel(n, r) == "isKw" })

	m := NewMapping()
	m.Add(root1, root2)
	m.Add(ret1, ret2)
	m.Add(oldB, newB)
	for i := range oldB.Children {
		m.Add(oldB.Children[i], newB.Children[i])
	}
	m.Add(oldD, newD)
	for i := range oldD.Children {
		m.Add(oldD.Children[i], newD.Children[i])
	}

	BottomUp(root1, root2, m, 0.30)

	testutil.AssertUnmappedText(t, root1, []byte(code1), m.Src(), "isOp(n) || isPunct(n)", "binary_expression")
	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		"isOp(n) || isPunct(n) || n.IsKeyword",
		"isPunct(n) || n.IsKeyword",
		"binary_expression")
	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		"isOp(n) || isPunct(n) || n.IsKeyword || isKw(n)",
		"isPunct(n) || n.IsKeyword || isKw(n)",
		"binary_expression")
	testutil.AssertMappedText(t, root1, root2, []byte(code1), []byte(code2), m.Src(),
		"n.IsKeyword",
		"n.IsKeyword",
		"selector_expression")
}

func TestBottomUp_NestedCallFlattening_EnclosingConstructGuard(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		code1 := "package main\n\nfunc f() {\n\t_ = max(foo(a), max(0, diff))\n}\n"
		code2 := "package main\n\nfunc f() {\n\t_ = max(foo(a), 0, diff)\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		var outerMax, innerMax, firstArg *treesitter.ASTNode
		for _, n := range root1.PostOrder() {
			if r.IsCall(n.Type) {
				switch extractCalleeLabel(n, r) {
				case "foo":
					firstArg = n
				case "max":
					if innerMax == nil {
						innerMax = n
					} else {
						outerMax = n
					}
				}
			}
		}

		var newMax, newFirstArg *treesitter.ASTNode
		for _, n := range root2.PostOrder() {
			if r.IsCall(n.Type) {
				switch extractCalleeLabel(n, r) {
				case "foo":
					newFirstArg = n
				case "max":
					newMax = n
				}
			}
		}

		innerZero := findFirstNode(innerMax, func(n *treesitter.ASTNode) bool { return n.Label == "0" })
		innerDiff := findFirstNode(innerMax, func(n *treesitter.ASTNode) bool { return n.Label == "diff" })
		newZero := findFirstNode(newMax, func(n *treesitter.ASTNode) bool { return n.Label == "0" })
		newDiff := findFirstNode(newMax, func(n *treesitter.ASTNode) bool { return n.Label == "diff" })

		m := NewMapping()
		addIsomorphicPairs(firstArg, newFirstArg, m)
		m.Add(innerZero, newZero)
		m.Add(innerDiff, newDiff)

		if !hasEnclosingConstructWithMappedDescendant(innerMax, newMax, m, r) {
			t.Errorf("expected innerMax <-> newMax candidate to be rejected by enclosing construct guard")
		}

		if hasEnclosingConstructWithMappedDescendant(outerMax, newMax, m, r) {
			t.Errorf("expected outerMax <-> newMax candidate to be allowed")
		}

		revM := NewMapping()
		addIsomorphicPairs(newFirstArg, firstArg, revM)
		revM.Add(newZero, innerZero)
		revM.Add(newDiff, innerDiff)

		if !hasEnclosingConstructWithMappedDescendant(newMax, innerMax, revM, r) {
			t.Errorf("expected symmetric candidate newMax <-> innerMax to be rejected")
		}
	})

	t.Run("TopDownBottomUp", func(t *testing.T) {
		oldSrc := []byte(`package main
func f() {
	_ = max(foo(a), max(0, n-m))
}
`)
		newSrc := []byte(`package main
func f() {
	_ = max(foo(a), 0, n-m)
}
`)

		t1, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		t2, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		m := NewMapping()

		TopDown(t1, t2, 2, m, part)
		BottomUp(t1, t2, m, 0.5)

		testutil.AssertUnmappedText(t, t1, oldSrc, m.Src(), "max(0, n-m)", "call_expression")
		testutil.AssertMappedText(t, t1, t2, oldSrc, newSrc, m.Src(),
			"max(foo(a), max(0, n-m))",
			"max(foo(a), 0, n-m)",
			"call_expression")
	})

	t.Run("FullEngine", func(t *testing.T) {
		src := `package main

func f() {
	ts := setup()
	_ = http.Get(fmt.Sprintf("%s/test", ts.URL))
	ts.Close()
}
`
		dst := `package main

func f() {
	ts := setup()
	_ = http.Get(ts.URL + "/test")
	ts.Close()
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBytes := []byte(src)
		dstBytes := []byte(dst)
		part := NewLinePartition(srcBytes, dstBytes)
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Target call expression & argument_list container verification
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			`http.Get(fmt.Sprintf("%s/test", ts.URL))`,
			`http.Get(ts.URL + "/test")`,
		)
		testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(),
			`fmt.Sprintf("%s/test", ts.URL)`,
		)

		// 2. Whole-snippet verification: enclosing function declaration and sequential body statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"func f()",
			"func f()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"ts := setup()",
			"ts := setup()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			`_ = http.Get(fmt.Sprintf("%s/test", ts.URL))`,
			`_ = http.Get(ts.URL + "/test")`,
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"ts.Close()",
			"ts.Close()",
		)

		// 3. Stationary Operands: ts.URL selector expression maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"ts.URL",
			"ts.URL",
		)
	})
}

func TestBottomUp_InvertedNestedGuardsMatching(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := `package test

func f() {
	initTask()
	if checkA() && checkB() {
		if condC {
			doAction()
		}
	}
	cleanupTask()
}
`
		newSrc := `package test

func f() {
	initTask()
	if condC {
		if checkA() && checkB() {
			doAction()
		}
	}
	cleanupTask()
}
`
		srcAST, err := treesitter.Parse([]byte(oldSrc), "test.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(newSrc), "test.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		srcBytes := []byte(oldSrc)
		dstBytes := []byte(newSrc)
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, nil)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Target guard expression verification: checkA() && checkB() maps across inverted guards
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"checkA() && checkB()",
			"checkA() && checkB()",
		)

		// 2. Enclosing function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"func f()",
			"func f()",
		)

		// 3. Surrounding statements and body call map in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"initTask()",
			"initTask()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"cleanupTask()",
			"cleanupTask()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"doAction()",
			"doAction()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"condC",
			"condC",
		)
	})
}

func TestBottomUp_SplitStatementDescendantsRejected(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		runTest := func(t *testing.T, oldSrc, newSrc, oldBin string) {
			srcBytes := []byte(oldSrc)
			dstBytes := []byte(newSrc)
			srcAST, err := treesitter.Parse(srcBytes, "test.go")
			if err != nil {
				t.Fatalf("parse src: %v", err)
			}
			dstAST, err := treesitter.Parse(dstBytes, "test.go")
			if err != nil {
				t.Fatalf("parse dst: %v", err)
			}

			part := NewLinePartition(srcBytes, dstBytes)
			mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			// 1. Target binary expression rejection: compound expression MUST NOT map to dstBin
			testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(),
				oldBin,
			)
			testutil.AssertNotMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				oldBin,
				"condA() || !otherCheck()",
			)

			// Stationary / moved sub-expressions
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				"condA()",
				"condA()",
			)
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				"condB()",
				"condB()",
			)

			// 2. Enclosing function maps in place
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				"func f()",
				"func f()",
			)

			// 3. Surrounding sequence: setupContext and finalizeContext map in place
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				"setupContext()",
				"setupContext()",
			)
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				"finalizeContext()",
				"finalizeContext()",
			)
		}

		newSrc := `package test

func f() {
	setupContext()
	if condA() || !otherCheck() {
		return
	}
	if condB() {
		action2()
	}
	finalizeContext()
}
`

		t.Run("StandardOrder", func(t *testing.T) {
			oldSrc := `package test

func f() {
	setupContext()
	if !condA() && condB() {
		action1()
	}
	finalizeContext()
}
`
			runTest(t, oldSrc, newSrc, "!condA() && condB()")
		})

		t.Run("ReversedOrder", func(t *testing.T) {
			oldSrc := `package test

func f() {
	setupContext()
	if condB() && !condA() {
		action1()
	}
	finalizeContext()
}
`
			runTest(t, oldSrc, newSrc, "condB() && !condA()")
		})
	})
}

func TestHasForeignBodyOwner_InvertedNestedGuards(t *testing.T) {
	goRules := rules.Get("go")

	code1 := `package main

func f() {
	if checkA && checkB {
		if condC {
			body()
		}
	}
}
`
	code2 := `package main

func f() {
	if condC {
		if checkA && checkB {
			body()
		}
	}
}
`
	codeParen := `package main

func f() {
	if (checkA && checkB) {
		if condC {
			body()
		}
	}
}
`
	codeUnrelated := `package main

func other() {
	if unrelatedCond {
		unrelatedBody()
	}
}
`
	root1 := parseSnippet(t, code1, "test.go")
	root2 := parseSnippet(t, code2, "test.go")
	rootParen := parseSnippet(t, codeParen, "test.go")
	rootUnrelated := parseSnippet(t, codeUnrelated, "test.go")

	ifStmts1 := findAllNodesByType(root1, "if_statement")
	outerIf1, innerIf1 := ifStmts1[0], ifStmts1[1]
	cond1 := findFirstNode(outerIf1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	condC1 := findFirstNode(innerIf1, func(n *treesitter.ASTNode) bool { return n.Label == "condC" })
	body1 := findFirstNode(innerIf1, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	ifStmts2 := findAllNodesByType(root2, "if_statement")
	outerIf2, innerIf2 := ifStmts2[0], ifStmts2[1]
	condC2 := findFirstNode(outerIf2, func(n *treesitter.ASTNode) bool { return n.Label == "condC" })
	cond2 := findFirstNode(innerIf2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	body2 := findFirstNode(innerIf2, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	m := NewMapping()
	m.Add(body1, body2)
	m.Add(condC1, condC2)

	if hasForeignBodyOwner(cond1, cond2, m, goRules) {
		t.Errorf("expected inverted nested guards to permit matching cond1 vs cond2")
	}

	ifStmtsParen := findAllNodesByType(rootParen, "if_statement")
	outerIfParen, innerIfParen := ifStmtsParen[0], ifStmtsParen[1]
	rawCondParen := findFirstNode(outerIfParen, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
	condCParen := findFirstNode(innerIfParen, func(n *treesitter.ASTNode) bool { return n.Label == "condC" })
	bodyParen := findFirstNode(innerIfParen, func(n *treesitter.ASTNode) bool { return n.Type == "block" })

	mParen := NewMapping()
	mParen.Add(bodyParen, body2)
	mParen.Add(condCParen, condC2)

	if hasForeignBodyOwner(rawCondParen, cond2, mParen, goRules) {
		t.Errorf("expected parenthesized inverted guard to permit matching rawCondParen vs cond2")
	}

	unrelatedIf := findFirstNode(rootUnrelated, func(n *treesitter.ASTNode) bool { return n.Type == "if_statement" })
	unrelatedCond := findFirstNode(unrelatedIf, func(n *treesitter.ASTNode) bool { return n.Label == "unrelatedCond" })

	if !hasForeignBodyOwner(unrelatedCond, cond2, m, goRules) {
		t.Errorf("expected unrelated condition to be rejected by hasForeignBodyOwner")
	}
}

func TestHasSplitStatementDescendant(t *testing.T) {
	goRules := rules.Get("go")

	t.Run("LeftInsideRightOutside", func(t *testing.T) {
		code1 := "package main\n\nfunc f() {\n\t_ = condA && condB\n}\n"
		code2 := "package main\n\nfunc f() {\n\t_ = condA || other\n\t_ = condB\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		bin1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
		bin2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

		d1Left := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d1Right := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condB" })

		d2Left := findFirstNode(bin2, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d2Outside := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Label == "condB" })

		m := NewMapping()
		m.Add(d1Left, d2Left)
		m.Add(d1Right, d2Outside)

		if !hasSplitStatementDescendant(bin1, bin2, m, goRules) {
			t.Errorf("expected hasSplitStatementDescendant to reject bin1 vs bin2 when operands split across statements")
		}
	})

	t.Run("RightInsideLeftOutside_ReversedOrder", func(t *testing.T) {
		code1 := "package main\n\nfunc f() {\n\t_ = condB && condA\n}\n"
		code2 := "package main\n\nfunc f() {\n\t_ = condA || other\n\t_ = condB\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		bin1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
		bin2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

		d1Left := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condB" })
		d1Right := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })

		d2Inside := findFirstNode(bin2, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d2Outside := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Label == "condB" })

		m := NewMapping()
		m.Add(d1Right, d2Inside)
		m.Add(d1Left, d2Outside)

		if !hasSplitStatementDescendant(bin1, bin2, m, goRules) {
			t.Errorf("expected hasSplitStatementDescendant to reject bin1 vs bin2 even when outside descendant appears first in pre-order")
		}
	})

	t.Run("ReverseDirection", func(t *testing.T) {
		code1 := "package main\n\nfunc f() {\n\t_ = condA && unused\n\t_ = other\n}\n"
		code2 := "package main\n\nfunc f() {\n\t_ = condA || other\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		bin1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
		bin2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

		d1Left := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d1Outside := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Label == "other" })

		d2Left := findFirstNode(bin2, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d2Right := findFirstNode(bin2, func(n *treesitter.ASTNode) bool { return n.Label == "other" })

		m := NewMapping()
		m.Add(d1Left, d2Left)
		m.Add(d1Outside, d2Right)

		if !hasSplitStatementDescendant(bin1, bin2, m, goRules) {
			t.Errorf("expected hasSplitStatementDescendant to reject when candidate c has operands split across statements in tree 1")
		}
	})

	t.Run("SameStatementPermitted", func(t *testing.T) {
		code1 := "package main\n\nfunc f() {\n\t_ = condA && condB\n}\n"
		code2 := "package main\n\nfunc f() {\n\t_ = condA || condB\n}\n"
		root1 := parseSnippet(t, code1, "test.go")
		root2 := parseSnippet(t, code2, "test.go")

		bin1 := findFirstNode(root1, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })
		bin2 := findFirstNode(root2, func(n *treesitter.ASTNode) bool { return n.Type == "binary_expression" })

		d1Left := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d1Right := findFirstNode(bin1, func(n *treesitter.ASTNode) bool { return n.Label == "condB" })

		d2Left := findFirstNode(bin2, func(n *treesitter.ASTNode) bool { return n.Label == "condA" })
		d2Right := findFirstNode(bin2, func(n *treesitter.ASTNode) bool { return n.Label == "condB" })

		m := NewMapping()
		m.Add(d1Left, d2Left)
		m.Add(d1Right, d2Right)

		if hasSplitStatementDescendant(bin1, bin2, m, goRules) {
			t.Errorf("expected hasSplitStatementDescendant to permit expressions whose operands stay in the same statement")
		}
	})
}

func TestBottomUp_SplitStatementDescendant_Bidirectional(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package test

func f() {
	setupContext()
	res := checkA() || checkB()
	finalizeContext(res)
}
`)

		newSrc := []byte(`package test

func f() {
	setupContext()
	if checkA() {
		return
	}
	other := checkB()
	res := other || defaultVal()
	finalizeContext(res)
}
`)

		oldTree, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatal(err)
		}
		newTree, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		m := mr.Mappings

		// 1. Enclosing Context: Function declaration maps in place.
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"func f()",
			"func f()",
		)

		// 2. Surrounding Sequence: setupContext and finalizeContext map in place.
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"setupContext()",
			"setupContext()",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"finalizeContext(res)",
			"finalizeContext(res)",
		)

		// 3. Target Construct: Split binary expression in old statement must NOT map to destination binary expression.
		testutil.AssertNotMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"checkA() || checkB()",
			"other || defaultVal()",
		)

		// 4. Target Statements: Statements map by variable slot (res :=), but without cross-statement operand moves.
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"res := checkA() || checkB()",
			"res := other || defaultVal()",
		)
	})
}

func TestBottomUp_InlinedVar_BinaryChain(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package main

func check(r *Rules, n1 *Node) {
	var isIgnored bool
	isStmtOrDecl := (r != nil && (r.IsStatement(n1.Type) || r.IsDeclaration(n1.Type))) ||
		(r == nil && (rules.IsStatement(n1.Type) || rules.IsDeclaration(n1.Type)))
	if r != nil {
		isIgnored = r.IsDelimiter(n1.Type, n1.Label) ||
			r.IsOperatorLiteral(n1.Type) || r.IsIdentifier(n1.Type) ||
			(r.IsWrapper(n1.Type) && !isStmtOrDecl) || r.IsBlock(n1.Type) || r.IsFlattened(n1.Type) ||
			r.IsPunctuation(n1.Type) || r.IsPunctuation(n1.Label)
	} else {
		isIgnored = rules.IsDelimiter(n1.Type, n1.Label) ||
			rules.IsOperatorLiteral(n1.Type) || rules.IsIdentifier(n1.Type) ||
			(rules.IsWrapper(n1.Type) && !isStmtOrDecl) || rules.IsBlock(n1.Type) || rules.IsFlattened(n1.Type) ||
			rules.IsPunctuation(n1.Type) || rules.IsPunctuation(n1.Label)
	}
}
`)

		newSrc := []byte(`package main

func check(r *Rules, n1 *Node) {
	var isIgnored bool
	if r != nil {
		isIgnored = r.IsDelimiter(n1.Type, n1.Label) ||
			r.IsOperatorLiteral(n1.Type) || r.IsIdentifier(n1.Type) ||
			(r.IsWrapper(n1.Type) && !r.IsStatement(n1.Type) && !r.IsDeclaration(n1.Type)) ||
			r.IsBlock(n1.Type) || r.IsFlattened(n1.Type) ||
			r.IsPunctuation(n1.Type) || r.IsPunctuation(n1.Label)
	} else {
		isIgnored = rules.IsDelimiter(n1.Type, n1.Label) ||
			rules.IsOperatorLiteral(n1.Type) || rules.IsIdentifier(n1.Type) ||
			(rules.IsWrapper(n1.Type) && !rules.IsStatement(n1.Type) && !rules.IsDeclaration(n1.Type)) ||
			rules.IsBlock(n1.Type) || rules.IsFlattened(n1.Type) ||
			rules.IsPunctuation(n1.Type) || rules.IsPunctuation(n1.Label)
	}
}
`)

		oldTree, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatal(err)
		}
		newTree, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatal(err)
		}

		if oldTree.HasError || oldTree.ParseErrorCount > 0 {
			t.Fatalf("expected oldTree to have zero parse errors, got %d", oldTree.ParseErrorCount)
		}
		if newTree.HasError || newTree.ParseErrorCount > 0 {
			t.Fatalf("expected newTree to have zero parse errors, got %d", newTree.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		m := mr.Mappings

		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "func check", "func check", "function_declaration")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "var isIgnored bool", "var isIgnored bool", "var_declaration")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "if r != nil", "if r != nil", "if_statement")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "isIgnored = r.IsDelimiter", "isIgnored = r.IsDelimiter", "assignment_statement")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "isIgnored = rules.IsDelimiter", "isIgnored = rules.IsDelimiter", "assignment_statement")

		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsDelimiter(n1.Type, n1.Label)", "r.IsDelimiter(n1.Type, n1.Label)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsOperatorLiteral(n1.Type)", "r.IsOperatorLiteral(n1.Type)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsIdentifier(n1.Type)", "r.IsIdentifier(n1.Type)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsWrapper(n1.Type)", "r.IsWrapper(n1.Type)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsBlock(n1.Type)", "r.IsBlock(n1.Type)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsFlattened(n1.Type)", "r.IsFlattened(n1.Type)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsPunctuation(n1.Type)", "r.IsPunctuation(n1.Type)")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(), "r.IsPunctuation(n1.Label)", "r.IsPunctuation(n1.Label)")

		// Sibling binary expressions chaining untouched operands should map
		// symmetrically instead of cross-pairing with outer expressions.
		findBinWithRHS := func(tree *treesitter.ASTNode, src []byte, rhsText string) *treesitter.ASTNode {
			for _, n := range tree.PreOrder() {
				if n.Type == "binary_expression" && len(n.Children) >= 3 {
					rhs := n.Children[len(n.Children)-1]
					if string(src[rhs.StartByte:rhs.EndByte]) == rhsText {
						return n
					}
				}
			}
			return nil
		}

		oldBlockBin := findBinWithRHS(oldTree, oldSrc, "r.IsBlock(n1.Type)")
		newBlockBin := findBinWithRHS(newTree, newSrc, "r.IsBlock(n1.Type)")
		if oldBlockBin == nil || newBlockBin == nil {
			t.Fatalf("failed to locate r.IsBlock binary expressions: old=%v new=%v", oldBlockBin, newBlockBin)
		}
		if got := m.Src()[oldBlockBin]; got != newBlockBin {
			t.Errorf("expected r.IsBlock binary expression to map in place, got %v", got)
		}

		oldPunctBin := findBinWithRHS(oldTree, oldSrc, "r.IsPunctuation(n1.Type)")
		newPunctBin := findBinWithRHS(newTree, newSrc, "r.IsPunctuation(n1.Type)")
		if oldPunctBin == nil || newPunctBin == nil {
			t.Fatalf("failed to locate r.IsPunctuation binary expressions: old=%v new=%v", oldPunctBin, newPunctBin)
		}
		if got := m.Src()[oldPunctBin]; got != newPunctBin {
			t.Errorf("expected r.IsPunctuation binary expression to map in place, got %v", got)
		}

		oldElseBlockBin := findBinWithRHS(oldTree, oldSrc, "rules.IsBlock(n1.Type)")
		newElseBlockBin := findBinWithRHS(newTree, newSrc, "rules.IsBlock(n1.Type)")
		if oldElseBlockBin == nil || newElseBlockBin == nil {
			t.Fatalf("failed to locate rules.IsBlock binary expressions: old=%v new=%v", oldElseBlockBin, newElseBlockBin)
		}
		if got := m.Src()[oldElseBlockBin]; got != newElseBlockBin {
			t.Errorf("expected rules.IsBlock binary expression to map in place, got %v", got)
		}
	})
}

func TestContestContainers_LinePartition(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package main

func stationaryHelper(val int) int {
	if val > 10 {
		return val * 2
	}
	return val + 1
}

func process(x, y int) int {
	res := 0
	if x > 0 {
		res += x * 10
	}
	return res + y
}
`)
		newSrc := []byte(`package main

func stationaryHelper(val int) int {
	if val > 10 {
		return val * 2
	}
	return val + 1
}

func process(x, y int) int {
	res := 0
	if x > 0 {
		res += x * 20
	}
	return res + y
}
`)

		oldTree, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatalf("failed to parse old tree: %v", err)
		}
		newTree, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatalf("failed to parse new tree: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(oldTree, newTree)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil result")
		}

		// 1. Enclosing Context: Both functions must map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"func stationaryHelper(val int) int",
			"func stationaryHelper(val int) int",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"func process(x, y int) int",
			"func process(x, y int) int",
		)

		// 2. Untouched Containers in stationaryHelper: if block and return statements must map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"if val > 10 {\n\t\treturn val * 2\n\t}",
			"if val > 10 {\n\t\treturn val * 2\n\t}",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"return val * 2",
			"return val * 2",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"return val + 1",
			"return val + 1",
		)

		// 3. Surrounding Sequence & Target Containers in process
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"res := 0",
			"res := 0",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"if x > 0 {\n\t\tres += x * 10\n\t}",
			"if x > 0 {\n\t\tres += x * 20\n\t}",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"return res + y",
			"return res + y",
		)
	})
}

func TestBlockWrappedCaseClauseMatching(t *testing.T) {
	t.Run("FullEngine_Rust", func(t *testing.T) {
		oldSrc := []byte(`fn foo() -> Vec<String> {
    let mut ansi_strings = Vec::new();
    match placeholder.placeholder {
        Some("nm") => ansi_strings.push(minus_number_style.paint(format_line_number(
            minus_number,
            alignment_spec,
            width,
            None,
            config,
        ))),
        Some("np") => ansi_strings.push(plus_number_style.paint(format_line_number(
            plus_number,
            alignment_spec,
            width,
            Some(plus_file),
            config,
        ))),
        None => {}
        Some(_) => unreachable!(),
    }
    ansi_strings
}
`)
		newSrc := []byte(`fn foo() -> Vec<String> {
    let mut ansi_strings = Vec::new();
    match placeholder.placeholder {
        Some(Placeholder::NumberMinus) => ansi_strings.push(styles[Minus].paint(
            format_line_number(line_numbers[Minus], alignment_spec, width, None, config),
        )),
        Some(Placeholder::NumberPlus) => {
            ansi_strings.push(styles[Plus].paint(format_line_number(
                line_numbers[Plus],
                alignment_spec,
                width,
                Some(plus_file),
                config,
            )))
        }
        None => {}
        _ => unreachable!("Invalid placeholder"),
    }
    ansi_strings
}
`)
		oldTree, err := treesitter.Parse(oldSrc, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse old tree: %v", err)
		}
		newTree, err := treesitter.Parse(newSrc, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse new tree: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(oldTree, newTree)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil result")
		}

		m := mr.Mappings

		// 1. Enclosing Context: Function declaration maps in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"fn foo() -> Vec<String>", "fn foo() -> Vec<String>")

		// 2. Surrounding Sequence: let binding maps in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"let mut ansi_strings = Vec::new();", "let mut ansi_strings = Vec::new();")

		// 3. Target & Containers:
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"None => {}", "None => {}")

		// 4. Stationary Operands inside Arm 1: alignment_spec, width, plus_file, config
		testutil.AssertMappedTextQuery(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "alignment_spec", Occurrence: 2},
			testutil.TextQuery{Text: "alignment_spec", Occurrence: 2})
		testutil.AssertMappedTextQuery(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "width", Occurrence: 2},
			testutil.TextQuery{Text: "width", Occurrence: 2})
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"plus_file", "plus_file")
		testutil.AssertMappedTextQuery(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "config", Occurrence: 2},
			testutil.TextQuery{Text: "config", Occurrence: 2})
	})

	t.Run("FullEngine_Zig", func(t *testing.T) {
		oldSrc := []byte(`fn testZig(x: u32) void {
    switch (x) {
        1 => push(format(1)),
        2 => push(paint(format(num2, spec, width, opt, config))),
        else => unreachable,
    }
}
`)
		newSrc := []byte(`fn testZig(x: u32) void {
    switch (x) {
        1 => push(format(1)),
        2 => {
            push(paint(format(new_num2, spec, width, opt, config)));
        },
        else => unreachable,
    }
}
`)
		oldTree, err := treesitter.Parse(oldSrc, "test.zig")
		if err != nil {
			t.Fatal(err)
		}
		newTree, err := treesitter.Parse(newSrc, "test.zig")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(oldTree, newTree)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil result")
		}

		m := mr.Mappings

		// Case 2 maps across block
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"1 => push(format(1)),", "1 => push(format(1)),")

		// Stationary operands
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"spec", "spec")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"width", "width")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"opt", "opt")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"config", "config")
	})

	t.Run("FullEngine_Java", func(t *testing.T) {
		oldSrc := []byte(`class Test {
    void testJava(int x) {
        switch (x) {
            case 1 -> push(format(1));
            case 2 -> push(paint(format(num2, spec, width, opt, config)));
            default -> unreachable();
        }
    }
}
`)
		newSrc := []byte(`class Test {
    void testJava(int x) {
        switch (x) {
            case 1 -> push(format(1));
            case 2 -> {
                push(paint(format(new_num2, spec, width, opt, config)));
            }
            default -> unreachable();
        }
    }
}
`)
		oldTree, err := treesitter.Parse(oldSrc, "test.java")
		if err != nil {
			t.Fatal(err)
		}
		newTree, err := treesitter.Parse(newSrc, "test.java")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(oldTree, newTree)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil result")
		}

		m := mr.Mappings

		// Java Case 2 maps across block
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"case 1 -> push(format(1));", "case 1 -> push(format(1));")

		// Stationary operands
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"spec", "spec")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"width", "width")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"opt", "opt")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"config", "config")
	})

	t.Run("FullEngine_TypeScript", func(t *testing.T) {
		oldSrc := []byte(`function testTS(x: number) {
    switch (x) {
        case 1:
            return push(format(1));
        case 2:
            return push(paint(format(num2, spec, width, opt, config)));
        default:
            return unreachable();
    }
}
`)
		newSrc := []byte(`function testTS(x: number) {
    switch (x) {
        case 1:
            return push(format(1));
        case 2: {
            return push(paint(format(new_num2, spec, width, opt, config)));
        }
        default:
            return unreachable();
    }
}
`)
		oldTree, err := treesitter.Parse(oldSrc, "test.ts")
		if err != nil {
			t.Fatal(err)
		}
		newTree, err := treesitter.Parse(newSrc, "test.ts")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(oldTree, newTree)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil result")
		}

		m := mr.Mappings

		// TS Case 2 maps across block
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"return push(format(1));", "return push(format(1));")

		// Stationary operands
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"spec", "spec")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"width", "width")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"opt", "opt")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"config", "config")
	})
}

func TestWrapperEnclosingConstructTheft(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`mod tests {
    use regex::Captures;
    use crate::ansi::strip_ansi_codes;
    use crate::tests::integration_test_utils::integration_test_utils::{
        make_config_from_args, run_delta,
    };
    use super::*;

    fn test_helper() -> bool {
        let _ = make_config_from_args();
        let _ = run_delta();
        true
    }
}
`)
		newSrc := []byte(`mod tests {
    use regex::Captures;
    use crate::ansi::strip_ansi_codes;
    use crate::features::side_by_side::ansifill::ODD_PAD_CHAR;
    use crate::format::FormatStringData;
    use crate::tests::integration_test_utils::{make_config_from_args, run_delta};
    use super::*;

    fn test_helper() -> bool {
        let _ = make_config_from_args();
        let _ = run_delta();
        true
    }
}
`)

		oldTree, err := treesitter.Parse(oldSrc, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse old tree: %v", err)
		}
		newTree, err := treesitter.Parse(newSrc, "test.rs")
		if err != nil {
			t.Fatalf("failed to parse new tree: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(oldTree, newTree)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil result")
		}

		m := mr.Mappings

		// 1. Enclosing Context: Both mod tests and fn test_helper must map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"mod tests", "mod tests")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"fn test_helper() -> bool", "fn test_helper() -> bool")

		// 2. Surrounding Sequence: Preceding and succeeding use declarations and statements must map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"use regex::Captures;", "use regex::Captures;")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"use crate::ansi::strip_ansi_codes;", "use crate::ansi::strip_ansi_codes;")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"use super::*;", "use super::*;")

		// Verify statements inside fn test_helper map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"let _ = make_config_from_args();", "let _ = make_config_from_args();")
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			"let _ = run_delta();", "let _ = run_delta();")

		// 3. Stationary Operands: Identifiers in use_list map in place
		testutil.AssertMappedTextQuery(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "make_config_from_args", Occurrence: 1},
			testutil.TextQuery{Text: "make_config_from_args", Occurrence: 1})
		testutil.AssertMappedTextQuery(t, oldTree, newTree, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "run_delta", Occurrence: 1},
			testutil.TextQuery{Text: "run_delta", Occurrence: 1})
	})
}

// TestBottomUp_CallChain_HollowEnclosingGuard verifies that outer enclosing calls in a
// call chain do not steal matches from compatible unmapped inner calls.
func TestBottomUp_CallChain_HollowEnclosingGuard(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Rust", func(t *testing.T) {
			oldSrc := []byte(`fn paint() {
    for (line_index, (syntax_sections, diff_sections)) in syntax_style_sections
        .iter()
        .zip_eq(diff_style_sections.iter())
        .enumerate()
    {
        foo();
    }
}
`)
			newSrc := []byte(`fn paint() {
    for (line_index, ((syntax_sections, diff_sections), state)) in syntax_style_sections
        .into_iter()
        .zip_eq(diff_style_sections.iter())
        .zip_eq(states.into_iter())
        .enumerate()
    {
        foo();
    }
}
`)

			srcAST, err := treesitter.Parse(oldSrc, "test.rs")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.rs")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("oldSrc has parse errors: %d", srcAST.ParseErrorCount)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("newSrc has parse errors: %d", dstAST.ParseErrorCount)
			}

			r := rulesFor(srcAST)
			if r == nil {
				t.Fatal("rulesFor returned nil")
			}

			part := NewLinePartition(oldSrc, newSrc)
			mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil mappings")
			}

			// Enclosing function declaration mapped in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				"fn paint()", "fn paint()")

			// Surrounding for loop mapped in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				"foo();", "foo();")

			// Target calls: old zip_eq should match inner zip_eq, leaving inserted outer unmapped.
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				testutil.TextQuery{Text: "zip_eq", Occurrence: 1},
				testutil.TextQuery{Text: "zip_eq", Occurrence: 1},
			)
			testutil.AssertUnmappedTextQuery(t, dstAST, newSrc, mr.Mappings.Dst(),
				testutil.TextQuery{Text: "zip_eq", Occurrence: 2},
			)

			// Arguments map in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				"diff_style_sections.iter()", "diff_style_sections.iter()")
		})

		t.Run("Go", func(t *testing.T) {
			oldSrc := []byte(`package main

func paint() {
	syntax_style_sections.
		Iter().
		ZipEq(diff_style_sections.Iter()).
		Enumerate()
}
`)
			newSrc := []byte(`package main

func paint() {
	syntax_style_sections.
		IntoIter().
		ZipEq(diff_style_sections.Iter()).
		ZipEq(states.IntoIter()).
		Enumerate()
}
`)

			srcAST, err := treesitter.Parse(oldSrc, "test.go")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.go")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("oldSrc has parse errors: %d", srcAST.ParseErrorCount)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("newSrc has parse errors: %d", dstAST.ParseErrorCount)
			}

			part := NewLinePartition(oldSrc, newSrc)
			mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil mappings")
			}

			// Enclosing function declaration mapped in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				"func paint()", "func paint()")

			// Surrounding expression statement mapped in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				"Enumerate()", "Enumerate()")

			// Target calls: old ZipEq should match inner ZipEq, leaving inserted outer unmapped.
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				testutil.TextQuery{Text: "ZipEq", Occurrence: 1},
				testutil.TextQuery{Text: "ZipEq", Occurrence: 1},
			)
			testutil.AssertUnmappedTextQuery(t, dstAST, newSrc, mr.Mappings.Dst(),
				testutil.TextQuery{Text: "ZipEq", Occurrence: 2},
			)

			// Arguments map in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
				"diff_style_sections.Iter()", "diff_style_sections.Iter()")
		})
	})
}

func TestHasForeignScopeConflict_SameScopeExemption(t *testing.T) {
	src, err := treesitter.Parse([]byte(`fn try_pager() {
    own(); extracted_one(); extracted_two();
}
fn helper() {}
`), "test.rs")
	if err != nil {
		t.Fatalf("parse source: %v", err)
	}
	dst, err := treesitter.Parse([]byte(`fn try_pager() {
    own();
}
fn helper() { extracted_one(); extracted_two(); }
`), "test.rs")
	if err != nil {
		t.Fatalf("parse destination: %v", err)
	}
	if src.HasError || dst.HasError {
		t.Fatalf("parse errors: source=%d, destination=%d", src.ParseErrorCount, dst.ParseErrorCount)
	}

	r := rulesFor(src)
	m := NewMapping()
	for _, name := range []string{"own", "extracted_one", "extracted_two"} {
		oldCall := findFirstNode(src.Root(), func(n *treesitter.ASTNode) bool {
			return r.IsCall(n.Type) && extractCalleeLabel(n, r) == name
		})
		newCall := findFirstNode(dst.Root(), func(n *treesitter.ASTNode) bool {
			return r.IsCall(n.Type) && extractCalleeLabel(n, r) == name
		})
		if oldCall == nil || newCall == nil {
			t.Fatalf("find %s calls: source=%v, destination=%v", name, oldCall, newCall)
		}
		m.Add(oldCall.Children[0], newCall.Children[0])
	}

	oldBlock := findFirstNode(src.Root(), func(n *treesitter.ASTNode) bool {
		return r.IsBlock(n.Type)
	})
	newBlock := findFirstNode(dst.Root(), func(n *treesitter.ASTNode) bool {
		return r.IsBlock(n.Type)
	})
	m.Add(GetEnclosingDeclaration(oldBlock), GetEnclosingDeclaration(newBlock))
	if hasForeignScopeConflict(oldBlock, newBlock, m) {
		t.Error("extracting code from the same function must not be a foreign-scope conflict")
	}

	t.Run("SameNameDifferentNamespace", func(t *testing.T) {
		src, err := treesitter.Parse([]byte(`mod alpha {
    fn process() {
        own(); extracted_one(); extracted_two();
    }
}
mod beta {
    fn process() {
        other();
    }
}
`), "test.rs")
		if err != nil {
			t.Fatalf("parse source: %v", err)
		}
		dst, err := treesitter.Parse([]byte(`mod alpha {
    fn process() {
        own();
    }
}
mod beta {
    fn process() {
        extracted_one(); extracted_two(); other();
    }
}
`), "test.rs")
		if err != nil {
			t.Fatalf("parse destination: %v", err)
		}
		if src.HasError || dst.HasError {
			t.Fatalf("parse errors: source=%d, destination=%d", src.ParseErrorCount, dst.ParseErrorCount)
		}

		m := NewMapping()
		for _, name := range []string{"own", "extracted_one", "extracted_two"} {
			oldCall := findFirstNode(src.Root(), func(n *treesitter.ASTNode) bool {
				return r.IsCall(n.Type) && extractCalleeLabel(n, r) == name
			})
			newCall := findFirstNode(dst.Root(), func(n *treesitter.ASTNode) bool {
				return r.IsCall(n.Type) && extractCalleeLabel(n, r) == name
			})
			if oldCall == nil || newCall == nil {
				t.Fatalf("find %s calls: source=%v, destination=%v", name, oldCall, newCall)
			}
			m.Add(oldCall.Children[0], newCall.Children[0])
		}
		oldAlphaBlock := findFirstNode(src.Root(), func(n *treesitter.ASTNode) bool {
			return r.IsBlock(n.Type)
		})
		newAlphaBlock := findFirstNode(dst.Root(), func(n *treesitter.ASTNode) bool {
			return r.IsBlock(n.Type)
		})
		if !hasForeignScopeConflict(oldAlphaBlock, newAlphaBlock, m) {
			t.Error("same-named functions in different modules are separate scopes")
		}
	})
}

func TestBottomUp_CrossScopeMatchingGuard(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `fn try_pager(config: &Config) -> Result<()> {
    let mut replace_args = false;
    match pagerflags.split_first() {
        Some((name, args)) => {
            let mut process = if is_less {
                let mut p = Command::new(&name);
                p.args(args);
                p.env("UTF8");
                Ok(p.spawn())
            } else {
                None
            };
        }
        None => Ok(())
    }
}
`
		dst := `fn try_pager(config: &Config) -> Result<()> {
    let mut replace_args = false;
    Ok(match pagerflags.split_first() {
        Some((name, args)) => {
            let process = if is_less {
                _make_process(name, args)
            } else {
                None
            };
        }
        None => ()
    })
}

fn _make_process(name: String, args: Vec<String>) -> Option<Command> {
    if let Ok(path) = resolve_binary(name) {
        let mut p = Command::new(&path);
        p.args(args);
        p.env("UTF8");
        Some(p)
    } else {
        None
    }
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.rs")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.rs")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context: fn try_pager
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn try_pager(config: &Config) -> Result<()>", "fn try_pager(config: &Config) -> Result<()>")

		// 2. Surrounding sequence: let mut replace_args
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"let mut replace_args = false;", "let mut replace_args = false;")

		// 3. Target: outer expression statement in src should NOT map to
		// outer statement of _make_process in dst.
		testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"match pagerflags.split_first()", "if let Ok(path) = resolve_binary(name)")

		// 4. Extracted statement: let mut p = Command::new(&name) should map to let mut p = Command::new(&path)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"let mut p = Command::new(&name);", "let mut p = Command::new(&path);")
	})
}

func TestRollupMatchedContainers_HeaderMatchUnmappedScope(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `fn outer_helper() -> usize {
    42
}

fn get_right_fill_style_for_left_panel(
    line_is_empty: bool,
    line_index: Option<usize>,
    diff_style_sections: &[Vec<(usize, &str)>],
    config: &Config,
) -> usize {
    match (line_is_empty, line_index) {
        (true, _) => config.null_style,
        (false, None) => config.null_style,
        (false, Some(index)) => {
            let (should_fill, fill_style) =
                compute_fill(
                    &diff_style_sections[index],
                    config,
                );
            if should_fill {
                fill_style
            } else {
                config.null_style
            }
        }
    }
}
`
		dst := `fn outer_helper() -> usize {
    42
}

fn get_right_fill_style_for_panel<'a>(
    line_is_empty: bool,
    line_index: Option<usize>,
    diff_style_sections: &[Vec<(usize, &str)>],
    config: &Config,
) -> (Option<usize>, usize) {
    let none_or_override = None;
    match (line_is_empty, line_index) {
        (true, _) => (none_or_override, config.null_style),
        (false, None) => (none_or_override, config.null_style),
        (false, Some(index)) => {
            let (bg_fill_mode, fill_style) =
                compute_fill(
                    &diff_style_sections[index],
                    config,
                );

            match bg_fill_mode {
                None => (none_or_override, config.null_style),
                Some(1) => (Some(1), fill_style),
                _ => (bg_fill_mode, fill_style),
            }
        }
    }
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.rs")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.rs")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// Enclosing context: outer_helper shouldn't be affected by changes inside the match.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn outer_helper() -> usize", "fn outer_helper() -> usize")

		// Surrounding sequence: arm 0 and arm 1 are untouched, so they stay mapped in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"(true, _) => config.null_style,", "(true, _) => (none_or_override, config.null_style),")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"(false, None) => config.null_style,", "(false, None) => (none_or_override, config.null_style),")

		// Target construct: arm 2 (false, Some(index)) should map in place despite the nested match rewrite.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"(false, Some(index)) =>", "(false, Some(index)) =>")

		// Stationary operands: compute_fill call inside arm 2 maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"compute_fill(", "compute_fill(")
	})
}

func TestBottomUpShortenedCompoundIdentifierMatching(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `#[cfg(test)]
mod tests {
    use crate::ansi::{self, strip_ansi_codes};
    use crate::cli::InspectRawLines;
    use crate::delta::State;
    use crate::style;
    use crate::tests::ansi_test_utils::ansi_test_utils;
    use crate::tests::integration_test_utils::integration_test_utils;
    use crate::tests::test_utils::test_utils;

    #[test]
    fn test_added_file() {
        let config = integration_test_utils::make_config_from_args(&[]);
        let output = integration_test_utils::run_delta(ADDED_FILE_INPUT, &config);
        let output = strip_ansi_codes(&output);
        assert!(output.contains("\nadded: a.py\n"));
    }
}
`
		dst := `#[cfg(test)]
mod tests {
    use crate::ansi::{self, strip_ansi_codes};
    use crate::cli::InspectRawLines;
    use crate::delta::State;
    use crate::style;
    use crate::tests::ansi_test_utils::ansi_test_utils;
    use crate::tests::integration_test_utils;
    use crate::tests::test_utils;

    #[test]
    fn test_added_file() {
        let config = integration_test_utils::make_config_from_args(&[]);
        let output = integration_test_utils::run_delta(ADDED_FILE_INPUT, &config);
        let output = strip_ansi_codes(&output);
        assert!(output.contains("\nadded: a.py\n"));
    }
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.rs")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.rs")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context: mod tests and its declaration_list body map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"mod tests", "mod tests")

		// 2. Surrounding sequence: preceding unchanged imports map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::ansi::{self, strip_ansi_codes};", "use crate::ansi::{self, strip_ansi_codes};")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::cli::InspectRawLines;", "use crate::cli::InspectRawLines;")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::delta::State;", "use crate::delta::State;")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::style;", "use crate::style;")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::tests::ansi_test_utils::ansi_test_utils;", "use crate::tests::ansi_test_utils::ansi_test_utils;")

		// Succeeding function test_added_file maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn test_added_file()", "fn test_added_file()")

		// 3. Target & Containers: both shortened use_declaration nodes must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::tests::integration_test_utils::integration_test_utils;", "use crate::tests::integration_test_utils;")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"use crate::tests::test_utils::test_utils;", "use crate::tests::test_utils;")

		// 4. Stationary operands: shared prefix scoped_identifier must map to destination root scoped_identifier
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"crate::tests::integration_test_utils", "crate::tests::integration_test_utils")
	})

	t.Run("FullEngine_Java", func(t *testing.T) {
		src := `package com.example;

import com.example.foo.bar.baz;
import com.example.alpha.beta.gamma;

public class Main {
    public static void main(String[] args) {
        System.out.println("hello");
    }
}
`
		dst := `package com.example;

import com.example.foo.bar;
import com.example.alpha.beta;

public class Main {
    public static void main(String[] args) {
        System.out.println("hello");
    }
}
`
		srcAST, err := treesitter.Parse([]byte(src), "Main.java")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "Main.java")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context: class Main maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"public class Main", "public class Main")

		// 2. Targets: shortened import_declaration nodes must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"import com.example.foo.bar.baz;", "import com.example.foo.bar;")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"import com.example.alpha.beta.gamma;", "import com.example.alpha.beta;")
	})

	t.Run("FullEngine_Lua", func(t *testing.T) {
		src := `function process()
    foo.bar.baz()
    alpha.beta.gamma()
    local x = 1
end
`
		dst := `function process()
    foo.bar()
    alpha.beta()
    local x = 1
end
`
		srcAST, err := treesitter.Parse([]byte(src), "test.lua")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.lua")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context: function process maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"function process()", "function process()")

		// 2. Surrounding sequence: local x = 1 maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"local x = 1", "local x = 1")

		// 3. Targets: function_call nodes map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"foo.bar.baz()", "foo.bar()")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"alpha.beta.gamma()", "alpha.beta()")
	})

	t.Run("FullEngine_Zig", func(t *testing.T) {
		src := `pub fn setup() void {
    const a = @import("foo").bar.baz;
    const b = @import("alpha").beta.gamma;
    const c = 1;
}
`
		dst := `pub fn setup() void {
    const a = @import("foo").bar;
    const b = @import("alpha").beta;
    const c = 1;
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.zig")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.zig")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context: fn setup maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"pub fn setup() void", "pub fn setup() void")

		// 2. Surrounding sequence: const c = 1 maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"const c = 1;", "const c = 1;")

		// 3. Targets: variable_declaration nodes map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"const a = @import(\"foo\").bar.baz;", "const a = @import(\"foo\").bar;")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"const b = @import(\"alpha\").beta.gamma;", "const b = @import(\"alpha\").beta;")
	})
}

func TestBottomUp_HollowEnclosingCall_WrappedMacroEvolution(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`pub fn parse_color(s: &str) {
    let die = || {
        eprintln!("Invalid color or style attribute: {}", s);
        process::exit(1);
    };
    println!("color: {}", s);
}
`)
		dst := []byte(`pub fn parse_color(s: &str) {
    let die = || {
        fatal(format!("Invalid color or style attribute: {}", s));
    };
    println!("color: {}", s);
}
`)
		srcAST, err := treesitter.Parse(src, "test.rs")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.rs")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: parse_color function and die closure map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"pub fn parse_color(s: &str)", "pub fn parse_color(s: &str)")
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"let die = ||", "let die = ||")

		// 2. Surrounding sequence: succeeding println! statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"println!(\"color: {}\", s);", "println!(\"color: {}\", s);")

		// 3. Target: eprintln! must map to format!, NOT the outer call fatal
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"eprintln!(\"Invalid color or style attribute: {}\", s)", "format!(\"Invalid color or style attribute: {}\", s)")

		// 4. Stationary Operands: token_tree maps in place across eprintln! -> format!
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"(\"Invalid color or style attribute: {}\", s)", "(\"Invalid color or style attribute: {}\", s)")
	})
}

func TestBottomUp_HollowEnclosingCall_WrappedCallEvolution(t *testing.T) {
	t.Run("FullEngine/Go", func(t *testing.T) {
		src := []byte(`package main

func process(s string) {
	render("Invalid attribute: " + s)
	println(s)
}
`)
		dst := []byte(`package main

func process(s string) {
	die(format("Invalid attribute: " + s))
	println(s)
}
`)
		srcAST, err := treesitter.Parse(src, "test.go")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.go")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: process function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"func process(s string)", "func process(s string)")

		// 2. Surrounding sequence: succeeding println statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"println(s)", "println(s)")

		// 3. Target: render call must map to format, not outer wrapper die
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"render(\"Invalid attribute: \" + s)", "format(\"Invalid attribute: \" + s)")

		// 4. Stationary operands: binary expression argument maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"\"Invalid attribute: \" + s", "\"Invalid attribute: \" + s")
	})

	t.Run("FullEngine/Java", func(t *testing.T) {
		src := []byte(`class Test {
    void process(String s) {
        render("Invalid attribute: " + s);
        println(s);
    }
}
`)
		dst := []byte(`class Test {
    void process(String s) {
        die(format("Invalid attribute: " + s));
        println(s);
    }
}
`)
		srcAST, err := treesitter.Parse(src, "test.java")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.java")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: class and method process map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"class Test", "class Test")
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"void process(String s)", "void process(String s)")

		// 2. Surrounding sequence: succeeding println statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"println(s);", "println(s);")

		// 3. Target: render call maps to inner format, not outer die
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"render(\"Invalid attribute: \" + s)", "format(\"Invalid attribute: \" + s)")

		// 4. Stationary operands: binary_expression maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"\"Invalid attribute: \" + s", "\"Invalid attribute: \" + s")
	})

	t.Run("FullEngine/Zig", func(t *testing.T) {
		src := []byte(`fn process(s: []const u8) void {
    render("Invalid attribute: {s}", .{s});
    println(s);
}
`)
		dst := []byte(`fn process(s: []const u8) void {
    die(format("Invalid attribute: {s}", .{s}));
    println(s);
}
`)
		srcAST, err := treesitter.Parse(src, "test.zig")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.zig")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: process function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"fn process(s: []const u8) void", "fn process(s: []const u8) void")

		// 2. Surrounding sequence: succeeding println call maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"println(s);", "println(s);")

		// 3. Target: render call maps to inner format, not outer die
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"render(\"Invalid attribute: {s}\", .{s})", "format(\"Invalid attribute: {s}\", .{s})")

		// 4. Stationary operands: string literal maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"\"Invalid attribute: {s}\"", "\"Invalid attribute: {s}\"")
	})
}

func TestBottomUp_HollowSelectorOuterInnerTheft(t *testing.T) {
	t.Run("FullEngine/Rust", func(t *testing.T) {
		src := []byte(`fn format_panel(config: &Config) {
    let header = config.header.title.clone();
    let panel_width = config.side_by_side_data.left_panel.width;
    println!("width: {}", panel_width);
}
`)
		dst := []byte(`fn format_panel(config: &Config) {
    let header = config.header.title.clone();
    let panel_width = config.side_by_side_data[panel_side].width;
    println!("width: {}", panel_width);
}
`)
		srcAST, err := treesitter.Parse(src, "test.rs")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.rs")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: format_panel function and preceding header assignment map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"fn format_panel(config: &Config)",
			"fn format_panel(config: &Config)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"let header = config.header.title.clone();",
			"let header = config.header.title.clone();",
		)

		// 2. Surrounding Sequence: succeeding println! statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			`println!("width: {}", panel_width);`,
			`println!("width: {}", panel_width);`,
		)

		// 3. Target & Containers: outer field_expression (.width) must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config.side_by_side_data.left_panel.width",
			"config.side_by_side_data[panel_side].width",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"left_panel",
		)

		// 4. Stationary Operands: base field_expression config.side_by_side_data maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config.side_by_side_data",
			"config.side_by_side_data",
		)
	})

	t.Run("FullEngine/Go", func(t *testing.T) {
		src := []byte(`package main

func formatPanel(config *Config) {
	header := config.header.title
	panelWidth := config.side_by_side_data.left_panel.width
	println("width:", panelWidth)
}
`)
		dst := []byte(`package main

func formatPanel(config *Config) {
	header := config.header.title
	panelWidth := config.side_by_side_data[panel_side].width
	println("width:", panelWidth)
}
`)
		srcAST, err := treesitter.Parse(src, "test.go")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.go")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: formatPanel function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"func formatPanel(config *Config)",
			"func formatPanel(config *Config)",
		)

		// 2. Surrounding Sequence: succeeding println call maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			`println("width:", panelWidth)`,
			`println("width:", panelWidth)`,
		)

		// 3. Target & Containers: outer selector_expression (.width) must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config.side_by_side_data.left_panel.width",
			"config.side_by_side_data[panel_side].width",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"left_panel",
		)
	})

	t.Run("FullEngine/TypeScript", func(t *testing.T) {
		src := []byte(`function formatPanel(config: Config) {
    const header = config.header.title;
    const panelWidth = config.sideBySideData.leftPanel.width;
    console.log("width:", panelWidth);
}
`)
		dst := []byte(`function formatPanel(config: Config) {
    const header = config.header.title;
    const panelWidth = config.sideBySideData[panelSide].width;
    console.log("width:", panelWidth);
}
`)
		srcAST, err := treesitter.Parse(src, "test.ts")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.ts")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: formatPanel function and preceding header assignment map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"function formatPanel(config: Config)",
			"function formatPanel(config: Config)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"const header = config.header.title;",
			"const header = config.header.title;",
		)

		// 2. Surrounding Sequence: succeeding console.log call maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			`console.log("width:", panelWidth);`,
			`console.log("width:", panelWidth);`,
		)

		// 3. Target & Containers: outer member_expression (.width) must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config.sideBySideData.leftPanel.width",
			"config.sideBySideData[panelSide].width",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"leftPanel",
		)
	})

	t.Run("FullEngine/Python", func(t *testing.T) {
		src := []byte(`def format_panel(config):
    header = config.header.title
    panel_width = config.side_by_side_data.left_panel.width
    print("width:", panel_width)
`)
		dst := []byte(`def format_panel(config):
    header = config.header.title
    panel_width = config.side_by_side_data[panel_side].width
    print("width:", panel_width)
`)
		srcAST, err := treesitter.Parse(src, "test.py")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.py")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: format_panel function and preceding header assignment map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"def format_panel(config):",
			"def format_panel(config):",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"header = config.header.title",
			"header = config.header.title",
		)

		// 2. Surrounding Sequence: succeeding print statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			`print("width:", panel_width)`,
			`print("width:", panel_width)`,
		)

		// 3. Target & Containers: outer attribute (.width) must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config.side_by_side_data.left_panel.width",
			"config.side_by_side_data[panel_side].width",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"left_panel",
		)
	})

	t.Run("FullEngine/Java", func(t *testing.T) {
		src := []byte(`class PanelFormatter {
    void formatPanel(Config config) {
        String header = config.header.title;
        int panelWidth = config.side_by_side_data.left_panel.width;
        System.out.println("width: " + panelWidth);
    }
}
`)
		dst := []byte(`class PanelFormatter {
    void formatPanel(Config config) {
        String header = config.header.title;
        int panelWidth = config.side_by_side_data[panel_side].width;
        System.out.println("width: " + panelWidth);
    }
}
`)
		srcAST, err := treesitter.Parse(src, "Test.java")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "Test.java")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: method formatPanel and preceding header declaration map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"void formatPanel(Config config)",
			"void formatPanel(Config config)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"String header = config.header.title;",
			"String header = config.header.title;",
		)

		// 2. Surrounding Sequence: succeeding println statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			`System.out.println("width: " + panelWidth);`,
			`System.out.println("width: " + panelWidth);`,
		)

		// 3. Target & Containers: outer field_access (.width) must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config.side_by_side_data.left_panel.width",
			"config.side_by_side_data[panel_side].width",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"left_panel",
		)
	})

	t.Run("FullEngine/CArrow", func(t *testing.T) {
		src := []byte(`void format_panel(Config *config) {
    char *header = config->header->title;
    int panel_width = config->side_by_side_data->left_panel->width;
    printf("width: %d\n", panel_width);
}
`)
		dst := []byte(`void format_panel(Config *config) {
    char *header = config->header->title;
    int panel_width = config->side_by_side_data[panel_side]->width;
    printf("width: %d\n", panel_width);
}
`)
		srcAST, err := treesitter.Parse(src, "test.c")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.c")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: function format_panel and preceding header declaration map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"void format_panel(Config *config)",
			"void format_panel(Config *config)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"char *header = config->header->title;",
			"char *header = config->header->title;",
		)

		// 2. Surrounding Sequence: succeeding printf statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			`printf("width: %d\n", panel_width);`,
			`printf("width: %d\n", panel_width);`,
		)

		// 3. Target & Containers: outer field_expression (->width) must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"config->side_by_side_data->left_panel->width",
			"config->side_by_side_data[panel_side]->width",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(),
			"left_panel",
		)
	})
}

func TestRollupMatchedContainers_ElseClause_FullEngine(t *testing.T) {
	tests := []struct {
		name            string
		lang            string
		filename        string
		src             string
		dst             string
		targetFunc      string
		fnType          string
		totalType       string
		elseType        string
		elseBodyType    string
		elseBodyLine    int
		dstElseLine     int
		dstElseBodyLine int
		srcMetricLine   int
		dstBatchLine    int
		dstMetricLine   int
	}{
		{
			name:            "Rust",
			lang:            "rust",
			filename:        "test.rs",
			fnType:          "function_item",
			totalType:       "let_declaration",
			elseType:        "else_clause",
			elseBodyType:    "block",
			elseBodyLine:    5,
			dstElseLine:     16,
			dstElseBodyLine: 16,
			srcMetricLine:   9,
			dstBatchLine:    30,
			dstMetricLine:   32,
			src: `fn process_records(flag: bool, count: i32) {
    let mut total = 0;
    if flag {
        total += 1;
    } else {
        finish_records(count);
        handle_batch(count);
    }
    record_metric(total);
}
`,
			dst: `fn process_records(flag: bool, count: i32) {
    let mut total = 0;
    validate_flags(flag);
    check_active_context();
    audit_preconditions();
    init_buffer_cache();
    prepare_worker_pool();
    reset_staged_entries();
    verify_system_clock();
    ensure_capacity(count);
    sync_storage_metrics();
    prepare_runtime();
    allocate_channel();
    if flag {
        total += 1;
    } else {
        match as_singleton_list(count) {
            Some(items) => {
                let mut split = split_records(&items, count);
                if split.len() > 1 {
                    process_all(&mut split);
                } else {
                    record_fallback(count);
                }
            }
            None => {
                record_fallback(count);
            }
        }
        handle_batch(count);
    }
    record_metric(total);
}
`,
			targetFunc: "process_records",
		},
		{
			name:            "C",
			lang:            "c",
			filename:        "test.c",
			fnType:          "function_definition",
			totalType:       "declaration",
			elseType:        "else_clause",
			elseBodyType:    "compound_statement",
			elseBodyLine:    5,
			dstElseLine:     16,
			dstElseBodyLine: 16,
			srcMetricLine:   9,
			dstBatchLine:    33,
			dstMetricLine:   35,
			src: `void process_records(int flag, int count) {
    int total = 0;
    if (flag) {
        total += 1;
    } else {
        finish_records(count);
        handle_batch(count);
    }
    record_metric(total);
}
`,
			dst: `void process_records(int flag, int count) {
    int total = 0;
    validate_flags(flag);
    check_active_context();
    audit_preconditions();
    init_buffer_cache();
    prepare_worker_pool();
    reset_staged_entries();
    verify_system_clock();
    ensure_capacity(count);
    sync_storage_metrics();
    prepare_runtime();
    allocate_channel();
    if (flag) {
        total += 1;
    } else {
        if (check_extra_threshold(count)) {
            split_and_process(count);
            log_debug_batch(count);
            record_entry(1);
            record_entry(2);
            record_entry(3);
            record_entry(4);
        } else if (check_secondary_threshold(count)) {
            record_fallback(count);
            apply_single_entry(count);
            record_entry(5);
            record_entry(6);
        } else {
            notify_worker_pool(count);
            flush_intermediate_state(count);
        }
        handle_batch(count);
    }
    record_metric(total);
}
`,
			targetFunc: "process_records",
		},
		{
			name:            "Cpp",
			lang:            "cpp",
			filename:        "test.cpp",
			fnType:          "function_definition",
			totalType:       "declaration",
			elseType:        "else_clause",
			elseBodyType:    "compound_statement",
			elseBodyLine:    5,
			dstElseLine:     16,
			dstElseBodyLine: 16,
			srcMetricLine:   9,
			dstBatchLine:    33,
			dstMetricLine:   35,
			src: `void process_records(bool flag, int count) {
    int total = 0;
    if (flag) {
        total += 1;
    } else {
        finish_records(count);
        handle_batch(count);
    }
    record_metric(total);
}
`,
			dst: `void process_records(bool flag, int count) {
    int total = 0;
    validate_flags(flag);
    check_active_context();
    audit_preconditions();
    init_buffer_cache();
    prepare_worker_pool();
    reset_staged_entries();
    verify_system_clock();
    ensure_capacity(count);
    sync_storage_metrics();
    prepare_runtime();
    allocate_channel();
    if (flag) {
        total += 1;
    } else {
        if (check_extra_threshold(count)) {
            split_and_process(count);
            log_debug_batch(count);
            record_entry(1);
            record_entry(2);
            record_entry(3);
            record_entry(4);
        } else if (check_secondary_threshold(count)) {
            record_fallback(count);
            apply_single_entry(count);
            record_entry(5);
            record_entry(6);
        } else {
            notify_worker_pool(count);
            flush_intermediate_state(count);
        }
        handle_batch(count);
    }
    record_metric(total);
}
`,
			targetFunc: "process_records",
		},
		{
			name:            "JavaScript",
			lang:            "javascript",
			filename:        "test.js",
			fnType:          "function_declaration",
			totalType:       "lexical_declaration",
			elseType:        "else_clause",
			elseBodyType:    "statement_block",
			elseBodyLine:    5,
			dstElseLine:     16,
			dstElseBodyLine: 16,
			srcMetricLine:   9,
			dstBatchLine:    33,
			dstMetricLine:   35,
			src: `function processRecords(flag, count) {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        finishRecords(count);
        handleBatch(count);
    }
    recordMetric(total);
}
`,
			dst: `function processRecords(flag, count) {
    let total = 0;
    validateFlags(flag);
    checkActiveContext();
    auditPreconditions();
    initBufferCache();
    prepareWorkerPool();
    resetStagedEntries();
    verifySystemClock();
    ensureCapacity(count);
    syncStorageMetrics();
    prepareRuntime();
    allocateChannel();
    if (flag) {
        total += 1;
    } else {
        if (checkExtraThreshold(count)) {
            splitAndProcess(count);
            logDebugBatch(count);
            recordEntry(1);
            recordEntry(2);
            recordEntry(3);
            recordEntry(4);
        } else if (checkSecondaryThreshold(count)) {
            recordFallback(count);
            applySingleEntry(count);
            recordEntry(5);
            recordEntry(6);
        } else {
            notifyWorkerPool(count);
            flushIntermediateState(count);
        }
        handleBatch(count);
    }
    recordMetric(total);
}
`,
			targetFunc: "processRecords",
		},
		{
			name:            "TypeScript",
			lang:            "typescript",
			filename:        "test.ts",
			fnType:          "function_declaration",
			totalType:       "lexical_declaration",
			elseType:        "else_clause",
			elseBodyType:    "statement_block",
			elseBodyLine:    5,
			dstElseLine:     16,
			dstElseBodyLine: 16,
			srcMetricLine:   9,
			dstBatchLine:    33,
			dstMetricLine:   35,
			src: `function processRecords(flag: boolean, count: number): void {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        finishRecords(count);
        handleBatch(count);
    }
    recordMetric(total);
}
`,
			dst: `function processRecords(flag: boolean, count: number): void {
    let total = 0;
    validateFlags(flag);
    checkActiveContext();
    auditPreconditions();
    initBufferCache();
    prepareWorkerPool();
    resetStagedEntries();
    verifySystemClock();
    ensureCapacity(count);
    syncStorageMetrics();
    prepareRuntime();
    allocateChannel();
    if (flag) {
        total += 1;
    } else {
        if (checkExtraThreshold(count)) {
            splitAndProcess(count);
            logDebugBatch(count);
            recordEntry(1);
            recordEntry(2);
            recordEntry(3);
            recordEntry(4);
        } else if (checkSecondaryThreshold(count)) {
            recordFallback(count);
            applySingleEntry(count);
            recordEntry(5);
            recordEntry(6);
        } else {
            notifyWorkerPool(count);
            flushIntermediateState(count);
        }
        handleBatch(count);
    }
    recordMetric(total);
}
`,
			targetFunc: "processRecords",
		},
		{
			name:            "Python",
			lang:            "python",
			filename:        "test.py",
			fnType:          "function_definition",
			totalType:       "expression_statement",
			elseType:        "else_clause",
			elseBodyType:    "block",
			elseBodyLine:    6,
			dstElseLine:     16,
			dstElseBodyLine: 17,
			srcMetricLine:   8,
			dstBatchLine:    32,
			dstMetricLine:   33,
			src: `def process_records(flag: bool, count: int) -> None:
    total = 0
    if flag:
        total += 1
    else:
        finish_records(count)
        handle_batch(count)
    record_metric(total)
`,
			dst: `def process_records(flag: bool, count: int) -> None:
    total = 0
    validate_flags(flag)
    check_active_context()
    audit_preconditions()
    init_buffer_cache()
    prepare_worker_pool()
    reset_staged_entries()
    verify_system_clock()
    ensure_capacity(count)
    sync_storage_metrics()
    prepare_runtime()
    allocate_channel()
    if flag:
        total += 1
    else:
        if check_extra_threshold(count):
            split_and_process(count)
            log_debug_batch(count)
            record_entry(1)
            record_entry(2)
            record_entry(3)
            record_entry(4)
        elif check_secondary_threshold(count):
            record_fallback(count)
            apply_single_entry(count)
            record_entry(5)
            record_entry(6)
        else:
            notify_worker_pool(count)
            flush_intermediate_state(count)
        handle_batch(count)
    record_metric(total)
`,
			targetFunc: "process_records",
		},
		{
			name:            "Zig",
			lang:            "zig",
			filename:        "test.zig",
			fnType:          "function_declaration",
			totalType:       "variable_declaration",
			elseType:        "else_clause",
			elseBodyType:    "block",
			elseBodyLine:    5,
			dstElseLine:     16,
			dstElseBodyLine: 16,
			srcMetricLine:   9,
			dstBatchLine:    30,
			dstMetricLine:   32,
			src: `fn process_records(flag: bool, count: i32) void {
    var total: i32 = 0;
    if (flag) {
        total += 1;
    } else {
        finish_records(count);
        handle_batch(count);
    }
    record_metric(total);
}
`,
			dst: `fn process_records(flag: bool, count: i32) void {
    var total: i32 = 0;
    validate_flags(flag);
    check_active_context();
    audit_preconditions();
    init_buffer_cache();
    prepare_worker_pool();
    reset_staged_entries();
    verify_system_clock();
    ensure_capacity(count);
    sync_storage_metrics();
    prepare_runtime();
    allocate_channel();
    if (flag) {
        total += 1;
    } else {
        switch (as_singleton_list(count)) {
            1 => {
                var split = split_records(count);
                if (split > 1) {
                    process_all(&split);
                } else {
                    record_fallback(count);
                }
            },
            else => {
                record_fallback(count);
            },
        }
        handle_batch(count);
    }
    record_metric(total);
}
`,
			targetFunc: "process_records",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srcBytes := []byte(tt.src)
			dstBytes := []byte(tt.dst)

			srcAST, err := treesitter.Parse(srcBytes, tt.filename)
			if err != nil {
				t.Fatalf("failed to parse src: %v", err)
			}
			dstAST, err := treesitter.Parse(dstBytes, tt.filename)
			if err != nil {
				t.Fatalf("failed to parse dst: %v", err)
			}

			if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors, got src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
			}

			part := NewLinePartition(srcBytes, dstBytes)
			mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			batchCall := "handle_batch(count)"
			metricCall := "record_metric(total)"
			totalDecl := "total = 0"
			if tt.name == "Zig" {
				totalDecl = "var total: i32 = 0;"
			} else if tt.targetFunc == "processRecords" {
				batchCall = "handleBatch(count)"
				metricCall = "recordMetric(total)"
			}

			// 1. Enclosing context: function declaration maps in place
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				tt.targetFunc,
				tt.targetFunc,
			)

			// 2. Surrounding sequence: preceding total = 0 and succeeding record_metric map in place
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				totalDecl,
				totalDecl,
			)
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				metricCall,
				metricCall,
			)

			// 3. Target clause: outer else clause must map in place to dst else clause
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				testutil.TextQuery{Text: "else", Occurrence: 1},
				testutil.TextQuery{Text: "else", Occurrence: 1},
			)

			// 4. Stationary inner statement handle_batch must map in place
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
				batchCall,
				batchCall,
			)
		})
	}
}

func TestChainedCallWrapperUpdateTheft(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		tests := []struct {
			name        string
			file        string
			oldSrc      string
			newSrc      string
			targetFunc  string
			preceding   string
			succeeding  string
			oldMethod   string
			innerMethod string
			outerMethod string
			flagMethod  string
			oldCall     string
			innerCall   string
			outerCall   string
		}{
			{
				name: "Rust_ChainedMethodCall_WrapperUpdateTheft",
				file: "app.rs",
				oldSrc: `fn render_lines() {
    let style = compute_style();
    let _ = Config {
        visible_lines: match self.matches.contains_id("diff") && self.matches.get_flag("diff") {
            _ => None,
        },
    };
    self.flush_buffer();
}`,
				newSrc: `fn render_lines() {
    let style = compute_style();
    let _ = Config {
        visible_lines: match self.matches.try_contains_id("diff").unwrap_or_default()
            && self.matches.get_flag("diff")
        {
            _ => None,
        },
    };
    self.flush_buffer();
}`,
				targetFunc:  "render_lines",
				preceding:   "compute_style",
				succeeding:  "flush_buffer",
				oldMethod:   "contains_id",
				innerMethod: "try_contains_id",
				outerMethod: "unwrap_or_default",
				oldCall:     `self.matches.contains_id("diff")`,
				innerCall:   `self.matches.try_contains_id("diff")`,
				outerCall:   `self.matches.try_contains_id("diff").unwrap_or_default()`,
			},
			{
				name: "Go_ChainedMethodCall_WrapperUpdateTheft",
				file: "app.go",
				oldSrc: `package main

func renderLines() {
	style := computeStyle()
	_ = Config{
		VisibleLines: self.Matches.ContainsID("diff") && self.Matches.GetFlag("diff"),
	}
	self.flushBuffer()
}`,
				newSrc: `package main

func renderLines() {
	style := computeStyle()
	_ = Config{
		VisibleLines: self.Matches.TryContainsID("diff").UnwrapOrDefault() && self.Matches.GetFlag("diff"),
	}
	self.flushBuffer()
}`,
				targetFunc:  "renderLines",
				preceding:   "computeStyle",
				succeeding:  "flushBuffer",
				oldMethod:   "ContainsID",
				innerMethod: "TryContainsID",
				outerMethod: "UnwrapOrDefault",
				flagMethod:  "GetFlag",
				oldCall:     `self.Matches.ContainsID("diff")`,
				innerCall:   `self.Matches.TryContainsID("diff")`,
				outerCall:   `self.Matches.TryContainsID("diff").UnwrapOrDefault()`,
			},
			{
				name: "TypeScript_ChainedMethodCall_WrapperUpdateTheft",
				file: "app.ts",
				oldSrc: `function renderLines() {
    const style = computeStyle();
    const config = {
        visibleLines: self.matches.containsId("diff") && self.matches.getFlag("diff"),
    };
    self.flushBuffer();
}`,
				newSrc: `function renderLines() {
    const style = computeStyle();
    const config = {
        visibleLines: self.matches.tryContainsId("diff").unwrapOrDefault() && self.matches.getFlag("diff"),
    };
    self.flushBuffer();
}`,
				targetFunc:  "renderLines",
				preceding:   "computeStyle",
				succeeding:  "flushBuffer",
				oldMethod:   "containsId",
				innerMethod: "tryContainsId",
				outerMethod: "unwrapOrDefault",
				flagMethod:  "getFlag",
				oldCall:     `self.matches.containsId("diff")`,
				innerCall:   `self.matches.tryContainsId("diff")`,
				outerCall:   `self.matches.tryContainsId("diff").unwrapOrDefault()`,
			},
			{
				name: "Python_ChainedMethodCall_WrapperUpdateTheft",
				file: "app.py",
				oldSrc: `def render_lines():
    style = compute_style()
    config = {
        "visible_lines": self.matches.contains_id("diff") and self.matches.get_flag("diff"),
    }
    self.flush_buffer()
`,
				newSrc: `def render_lines():
    style = compute_style()
    config = {
        "visible_lines": self.matches.try_contains_id("diff").unwrap_or_default() and self.matches.get_flag("diff"),
    }
    self.flush_buffer()
`,
				targetFunc:  "render_lines",
				preceding:   "compute_style",
				succeeding:  "flush_buffer",
				oldMethod:   "contains_id",
				innerMethod: "try_contains_id",
				outerMethod: "unwrap_or_default",
				oldCall:     `self.matches.contains_id("diff")`,
				innerCall:   `self.matches.try_contains_id("diff")`,
				outerCall:   `self.matches.try_contains_id("diff").unwrap_or_default()`,
			},
			{
				name: "Lua_ChainedMethodCall_WrapperUpdateTheft",
				file: "app.lua",
				oldSrc: `local function render_lines()
    local style = compute_style()
    local config = {
        visible_lines = self.matches:contains_id("diff") and self.matches:get_flag("diff"),
    }
    self:flush_buffer()
end
`,
				newSrc: `local function render_lines()
    local style = compute_style()
    local config = {
        visible_lines = self.matches:try_contains_id("diff"):unwrap_or_default() and self.matches:get_flag("diff"),
    }
    self:flush_buffer()
end
`,
				targetFunc:  "render_lines",
				preceding:   "compute_style",
				succeeding:  "flush_buffer",
				oldMethod:   "contains_id",
				innerMethod: "try_contains_id",
				outerMethod: "unwrap_or_default",
				oldCall:     `self.matches:contains_id("diff")`,
				innerCall:   `self.matches:try_contains_id("diff")`,
				outerCall:   `self.matches:try_contains_id("diff"):unwrap_or_default()`,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				srcBytes := []byte(tt.oldSrc)
				dstBytes := []byte(tt.newSrc)
				srcAST, err := treesitter.Parse(srcBytes, tt.file)
				if err != nil || srcAST == nil {
					t.Fatalf("failed to parse src: %v", err)
				}
				dstAST, err := treesitter.Parse(dstBytes, tt.file)
				if err != nil || dstAST == nil {
					t.Fatalf("failed to parse dst: %v", err)
				}
				if srcAST.HasError || srcAST.ParseErrorCount > 0 {
					t.Fatalf("src AST has %d parse errors", srcAST.ParseErrorCount)
				}
				if dstAST.HasError || dstAST.ParseErrorCount > 0 {
					t.Fatalf("dst AST has %d parse errors", dstAST.ParseErrorCount)
				}

				r := rulesFor(srcAST)
				if r == nil {
					t.Fatalf("missing rules for %s", tt.file)
				}

				part := NewLinePartition(srcBytes, dstBytes)
				mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
				if mr == nil || mr.Mappings == nil {
					t.Fatal("Match returned nil")
				}

				// 1. Enclosing context: function declaration maps in place
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.targetFunc, tt.targetFunc)

				// 2. Surrounding sequence: preceding and succeeding statements map in place
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.preceding, tt.preceding)
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.succeeding, tt.succeeding)

				// 3. Stationary sub-expression: sibling flag call maps in place
				flagName := tt.flagMethod
				if flagName == "" {
					flagName = "get_flag"
				}
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), flagName, flagName)

				// 4. Target call: old method call must map to inner call, NOT to outer wrapper call
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.oldCall, tt.innerCall)
				testutil.AssertNotMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.oldCall, tt.outerCall)

				// 5. Method identifier: oldMethod must map to innerMethod, NOT outerMethod
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.oldMethod, tt.innerMethod)
				testutil.AssertNotMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tt.oldMethod, tt.outerMethod)
			})
		}
	})
}

func TestBottomUp_BinaryOperatorOperandSlots_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`def compute_scores(a, b, c, d):
    init_context()
    total = (a + b) + c
    finalize_context(total)
`)
		newSrc := []byte(`def compute_scores(a, b, c, d):
    init_context()
    total = (a + d) + c
    finalize_context(total)
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.py")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.py")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}

		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has syntax errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has syntax errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing function declaration maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"def compute_scores(a, b, c, d):",
			"def compute_scores(a, b, c, d):",
		)

		// 2. Surrounding sequence (init_context, finalize_context) maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"init_context()",
			"init_context()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"finalize_context(total)",
			"finalize_context(total)",
		)

		// 3. Verification: Left operand a maps to dst a, right operand c maps to dst c.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "a", Occurrence: 2},
			testutil.TextQuery{Text: "a", Occurrence: 2},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "c", Occurrence: 2},
			testutil.TextQuery{Text: "c", Occurrence: 2},
		)

		// 4. Operand b in (a + b) maps to d in (a + d), and MUST NOT steal outer operand c.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "b", Occurrence: 2},
			testutil.TextQuery{Text: "d", Occurrence: 3},
		)
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "b", Occurrence: 2},
			testutil.TextQuery{Text: "c", Occurrence: 2},
		)
		testutil.AssertNotMappedTextQuery(t, dstAST, srcAST, newSrc, oldSrc, mr.Mappings.Dst(),
			testutil.TextQuery{Text: "d", Occurrence: 3},
			testutil.TextQuery{Text: "c", Occurrence: 2},
		)
	})
}

func TestBottomUp_AffinityFieldMutualExclusion_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`int evaluate(int x) {
    setup();
    if (x > 0)
        printf("positive\n");
    teardown();
    return 0;
}
`)
		newSrc := []byte(`int evaluate(int x) {
    setup();
    if (x < 0)
        printf("positive\n");
    teardown();
    return 0;
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.c")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.c")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}

		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has syntax errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has syntax errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing function declaration maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"int evaluate(int x)",
			"int evaluate(int x)",
		)

		// 2. Surrounding sequence (setup, teardown, return 0) maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setup();",
			"setup();",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardown();",
			"teardown();",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"return 0;",
			"return 0;",
		)

		// 3. The if statement maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"if (x > 0)\n        printf(\"positive\\n\");",
			"if (x < 0)\n        printf(\"positive\\n\");",
		)

		// 4. Consequence body maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"printf(\"positive\\n\");",
			"printf(\"positive\\n\");",
		)

		// 5. The if condition shouldn't match the consequence body.
		testutil.AssertNotMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"x > 0",
			"printf(\"positive\\n\");",
		)
	})
}

func TestBottomUp_NestedBinaryExpressionOperatorInversion(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := `package test

func isCaseClauseBody(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || n.Parent == nil {
		return false
	}
	isPunct := (r != nil && (r.IsPunctuation(n.Type) || r.IsOperatorLiteral(n.Type) || r.IsKeyword(n.Type, n.Type))) ||
		(r == nil && (rules.IsPunctuation(n.Type) || rules.IsOperatorLiteral(n.Type) || rules.IsKeyword(n.Type, n.Type)))
	if isPunct {
		return false
	}
	return true
}
`
		newSrc := `package test

func isCaseClauseBody(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || n.Parent == nil {
		return false
	}
	isPunct := n.IsKeyword ||
		(r != nil && (r.IsPunctuation(n.Type) || r.IsOperatorLiteral(n.Type) || r.IsKeyword(n.Type, n.Label))) ||
		(r == nil && (rules.IsPunctuation(n.Type) || rules.IsOperatorLiteral(n.Type) || rules.IsKeyword(n.Type, n.Label)))
	if isPunct {
		return false
	}
	return true
}
`
		srcBytes := []byte(oldSrc)
		dstBytes := []byte(newSrc)
		srcAST, err := treesitter.Parse(srcBytes, "test.go")
		if err != nil || srcAST == nil {
			t.Fatalf("failed to parse src: %v", err)
		}
		dstAST, err := treesitter.Parse(dstBytes, "test.go")
		if err != nil || dstAST == nil {
			t.Fatalf("failed to parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST has %d parse errors", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST has %d parse errors", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(srcBytes, dstBytes)
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context: function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"func isCaseClauseBody(n *treesitter.ASTNode, r *rules.Rules) bool",
			"func isCaseClauseBody(n *treesitter.ASTNode, r *rules.Rules) bool",
		)

		// 2. Surrounding sequence: preceding nil guard and succeeding statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"if n == nil || n.Parent == nil {\n\t\treturn false\n\t}",
			"if n == nil || n.Parent == nil {\n\t\treturn false\n\t}",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"if isPunct {\n\t\treturn false\n\t}",
			"if isPunct {\n\t\treturn false\n\t}",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"return true",
			"return true",
		)

		// 3. Target construct: short var declaration isPunct := ...
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"isPunct :=",
			"isPunct :=",
		)

		// 4. Expression mappings: inner binary expressions map in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"r != nil",
			"r != nil",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"r == nil",
			"r == nil",
		)
	})
}

func TestBottomUp_NestedBinaryExpressionOperatorInversion_TypeScript(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := `function check(n: any, r: any): boolean {
	if (!n) {
		return false;
	}
	const isPunct = (r !== null && (r.isPunct(n.type) || r.isOp(n.type) || r.isKeyword(n.type, n.type))) ||
		(r === null && (isPunct(n.type) || isOp(n.type) || isKeyword(n.type, n.type)));
	if (isPunct) {
		return false;
	}
	return true;
}
`
		newSrc := `function check(n: any, r: any): boolean {
	if (!n) {
		return false;
	}
	const isPunct = n.isKeyword ||
		(r !== null && (r.isPunct(n.type) || r.isOp(n.type) || r.isKeyword(n.type, n.label))) ||
		(r === null && (isPunct(n.type) || isOp(n.type) || isKeyword(n.type, n.label)));
	if (isPunct) {
		return false;
	}
	return true;
}
`
		srcBytes := []byte(oldSrc)
		dstBytes := []byte(newSrc)
		srcAST, err := treesitter.Parse(srcBytes, "test.ts")
		if err != nil || srcAST == nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("failed to parse src: %v (errors: %d)", err, srcAST.ParseErrorCount)
		}
		dstAST, err := treesitter.Parse(dstBytes, "test.ts")
		if err != nil || dstAST == nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("failed to parse dst: %v (errors: %d)", err, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(srcBytes, dstBytes)
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"function check(n: any, r: any): boolean",
			"function check(n: any, r: any): boolean",
		)

		// 2. Surrounding sequence: preceding guard and succeeding statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"if (!n) {\n\t\treturn false;\n\t}",
			"if (!n) {\n\t\treturn false;\n\t}",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"if (isPunct) {\n\t\treturn false;\n\t}",
			"if (isPunct) {\n\t\treturn false;\n\t}",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"return true;",
			"return true;",
		)

		// 3. Target construct: lexical declaration const isPunct = ...
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"const isPunct =",
			"const isPunct =",
		)

		// 4. Expression mappings: outerAnd (&&) expression maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"r !== null",
			"r !== null",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"r === null",
			"r === null",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(),
			"r !== null && (r.isPunct(n.type) || r.isOp(n.type) || r.isKeyword(n.type, n.type))",
			"r !== null && (r.isPunct(n.type) || r.isOp(n.type) || r.isKeyword(n.type, n.label))",
		)
	})
}

func TestBottomUp_FullEngine_BinaryExpressionOperatorAffinity(t *testing.T) {
	t.Run("FullEngine_InlinedBinaryChain_OperatorAffinity_Go", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		oldSrc := []byte(`package test

func check(r *Rules, n1 *Node) {
	preCheck()
	var isIgnored bool
	isStmtOrDecl := (r != nil && (r.IsStatement(n1.Type) || r.IsDeclaration(n1.Type))) ||
		(r == nil && (rules.IsStatement(n1.Type) || rules.IsDeclaration(n1.Type)))
	if r != nil {
		isIgnored = r.IsDelimiter(n1.Type, n1.Label) ||
			r.IsOperatorLiteral(n1.Type) || r.IsIdentifier(n1.Type) ||
			(r.IsWrapper(n1.Type) && !isStmtOrDecl) || r.IsBlock(n1.Type) || r.IsFlattened(n1.Type) ||
			r.IsPunctuation(n1.Type) || r.IsPunctuation(n1.Label)
	}
	postCheck(isIgnored)
}
`)
		newSrc := []byte(`package test

func check(r *Rules, n1 *Node) {
	preCheck()
	var isIgnored bool
	if r != nil {
		isIgnored = r.IsDelimiter(n1.Type, n1.Label) ||
			r.IsOperatorLiteral(n1.Type) || r.IsIdentifier(n1.Type) ||
			(r.IsWrapper(n1.Type) && !r.IsStatement(n1.Type) && !r.IsDeclaration(n1.Type)) ||
			r.IsBlock(n1.Type) || r.IsFlattened(n1.Type) ||
			r.IsPunctuation(n1.Type) || r.IsPunctuation(n1.Label)
	}
	postCheck(isIgnored)
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}

		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has syntax errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has syntax errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing function declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "func check", "func check", "function_declaration")

		// 2. Surrounding statements (preCheck, var isIgnored, postCheck) map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "preCheck()", "preCheck()", "call_expression")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "var isIgnored bool", "var isIgnored bool", "var_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "postCheck(isIgnored)", "postCheck(isIgnored)", "call_expression")

		// 3. Stationary operand r.IsWrapper(n1.Type) maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "r.IsWrapper(n1.Type)", "r.IsWrapper(n1.Type)", "call_expression")

		// 4. Operator tokens must not invert: && must not map to || and || must not map to &&
		for p1, p2 := range mr.Mappings.Src() {
			op1 := findOperatorGlue(p1, r)
			op2 := findOperatorGlue(p2, r)
			if op1 != nil && op2 != nil {
				if op1.Label == "&&" && op2.Label == "||" {
					t.Errorf("operator inversion detected: %s mapped to %s", op1.Label, op2.Label)
				}
				if op1.Label == "||" && op2.Label == "&&" {
					t.Errorf("operator inversion detected: %s mapped to %s", op1.Label, op2.Label)
				}
			}
		}

		// 5. Stationary expressions in the binary chain map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "r.IsDelimiter(n1.Type, n1.Label)", "r.IsDelimiter(n1.Type, n1.Label)", "call_expression")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "r.IsBlock(n1.Type)", "r.IsBlock(n1.Type)", "call_expression")
	})

	t.Run("FullEngine_BinaryExpr_ComparisonOperatorAffinity_Cpp", func(t *testing.T) {
		r := rules.Get("cpp")

		oldSrc := []byte(`bool need_allocation(const char *buf, size_t len) {
  preCheck();
  return ((reinterpret_cast<uintptr_t>(buf + len - 1) % page_size()) <
          simdjson::SIMDJSON_PADDING);
}
`)
		newSrc := []byte(`bool need_allocation(const char *buf, size_t len) {
  preCheck();
  return ((reinterpret_cast<uintptr_t>(buf + len - 1) % page_size())
    + simdjson::SIMDJSON_PADDING > static_cast<uintptr_t>(page_size()));
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.cpp")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.cpp")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}

		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has syntax errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has syntax errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing function definition maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"bool need_allocation(const char *buf, size_t len)",
			"bool need_allocation(const char *buf, size_t len)",
			"function_definition",
		)

		// 2. Surrounding statement preCheck() maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(), "preCheck();", "preCheck();", "expression_statement")

		// 3. Stationary modulo sub-expression maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"reinterpret_cast<uintptr_t>(buf + len - 1) % page_size()",
			"reinterpret_cast<uintptr_t>(buf + len - 1) % page_size()",
			"binary_expression",
		)

		// 4. Operator < must NOT map to > across mismatched comparison operators
		for p1, p2 := range mr.Mappings.Src() {
			op1 := findOperatorGlue(p1, r)
			op2 := findOperatorGlue(p2, r)
			if op1 != nil && op2 != nil {
				if op1.Label == "<" && op2.Label == ">" {
					t.Logf("mismatched: p1=%s (%d-%d), p2=%s (%d-%d)", p1.Type, p1.StartByte, p1.EndByte, p2.Type, p2.StartByte, p2.EndByte)
					t.Errorf("operator inversion/mutation detected: < mapped to >")
				}
			}
		}

		// 5. Stationary operand simdjson::SIMDJSON_PADDING must map to simdjson::SIMDJSON_PADDING
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"simdjson::SIMDJSON_PADDING",
			"simdjson::SIMDJSON_PADDING",
			"qualified_identifier",
		)
	})
}

// TestHasForeignHeaderOwner_MergedSequentialIfStatements verifies that when two adjacent
// if statements merge into a single compound condition, the first if statement and inner
// bodies match in place instead of treating the sibling condition as foreign.
func TestHasForeignHeaderOwner_MergedSequentialIfStatements(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `package main

func process(ja Action) {
	preCheck()
	// Attach leading doc comments as visual move spans so they share the moved block's highlight.
	if ja.ASTNode != nil {
		for _, tr := range ja.ASTNode.LeadingTrivia {
			leftDelims = append(leftDelims, tr)
		}
	}

	if ja.DestASTNode != nil {
		for _, tr := range ja.DestASTNode.LeadingTrivia {
			rightDelims = append(rightDelims, tr)
		}
	}
	postCheck()
}
`
		dst := `package main

func process(ja Action) {
	preCheck()
	// Attach leading doc comments as visual move spans so they share the moved block's highlight.
	if ja.ASTNode != nil && ja.DestASTNode != nil && len(ja.ASTNode.LeadingTrivia) > 0 && len(ja.DestASTNode.LeadingTrivia) > 0 {
		for _, tr := range ja.ASTNode.LeadingTrivia {
			leftDelims = append(leftDelims, tr)
		}

		for _, tr := range ja.DestASTNode.LeadingTrivia {
			rightDelims = append(rightDelims, tr)
		}
	}
	postCheck()
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.go")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.go")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// Enclosing function declaration and parameters map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"func process(ja Action)", "func process(ja Action)", "function_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"ja Action", "ja Action", "parameter_declaration")

		// Surrounding sequence statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"preCheck()", "preCheck()", "call_expression")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"postCheck()", "postCheck()", "call_expression")

		// First if statement matches the consolidated if statement in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"if ja.ASTNode != nil", "if ja.ASTNode != nil", "if_statement")

		// Second if statement should be unmapped (deleted)
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"if ja.DestASTNode != nil", "if_statement")

		// Both loops map to their counterparts in dst
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"for _, tr := range ja.ASTNode.LeadingTrivia",
			"for _, tr := range ja.ASTNode.LeadingTrivia",
			"for_statement",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"for _, tr := range ja.DestASTNode.LeadingTrivia",
			"for _, tr := range ja.DestASTNode.LeadingTrivia",
			"for_statement",
		)
	})
}

func TestHasForeignHeaderOwner_MergedSequentialIfStatements_Python(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `def process(item):
    pre_check()
    if item.first is not None:
        log_first(item.first)
    if item.second is not None:
        log_second(item.second)
    post_check()
`
		dst := `def process(item):
    pre_check()
    if item.first is not None and item.second is not None and len(item.first) > 0:
        log_first(item.first)
        log_second(item.second)
    post_check()
`
		srcAST, err := treesitter.Parse([]byte(src), "test.py")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.py")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// Enclosing function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"def process(item):", "def process(item):", "function_definition")

		// Surrounding statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"pre_check()", "pre_check()", "expression_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"post_check()", "post_check()", "expression_statement")

		// First if statement matches the consolidated if statement in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"if item.first is not None:", "if item.first is not None and item.second is not None and len(item.first) > 0:", "if_statement")

		// Second if statement is unmapped (deleted)
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"if item.second is not None:", "if_statement")

		// First log statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"log_first(item.first)", "log_first(item.first)", "expression_statement")

		// Second log statement maps to its counterpart in destination
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"log_second(item.second)", "log_second(item.second)", "expression_statement")
	})
}

func TestHasForeignHeaderOwner_MergedSequentialIfStatements_Rust(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `fn process(item: &Item) {
    pre_check();
    if item.first.is_some() {
        log_first(&item.first);
    }
    if item.second.is_some() {
        log_second(&item.second);
    }
    post_check();
}
`
		dst := `fn process(item: &Item) {
    pre_check();
    if item.first.is_some() && item.second.is_some() && item.first.len() > 0 {
        log_first(&item.first);
        log_second(&item.second);
    }
    post_check();
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.rs")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.rs")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// Enclosing function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn process(item: &Item)", "fn process(item: &Item)", "function_item")

		// Surrounding statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"pre_check();", "pre_check();", "expression_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"post_check();", "post_check();", "expression_statement")

		// First if expression matches the consolidated if expression in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"if item.first.is_some()", "if item.first.is_some()", "if_expression")

		// Second if expression is unmapped (deleted)
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"if item.second.is_some()", "if_expression")

		// First log statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"log_first(&item.first);", "log_first(&item.first);", "expression_statement")

		// Second log statement maps to destination
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"log_second(&item.second);", "log_second(&item.second);", "expression_statement")
	})
}

func TestHasForeignHeaderOwner_MergedSequentialIfStatements_Zig(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `fn process(item: Item) void {
    pre_check();
    if (item.first != null) {
        log_first(item.first);
    }
    if (item.second != null) {
        log_second(item.second);
    }
    post_check();
}
`
		dst := `fn process(item: Item) void {
    pre_check();
    if (item.first != null and item.second != null and item.first.len > 0) {
        log_first(item.first);
        log_second(item.second);
    }
    post_check();
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.zig")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.zig")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// Enclosing function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn process(item: Item) void", "fn process(item: Item) void", "function_declaration")

		// Surrounding statements map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"pre_check();", "pre_check();", "expression_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"post_check();", "post_check();", "expression_statement")

		// First if statement matches the consolidated if statement in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"if (item.first != null)", "if (item.first != null and item.second != null and item.first.len > 0)", "if_statement")

		// Second if statement is unmapped (deleted)
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"if (item.second != null)", "if_statement")

		// First log statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"log_first(item.first);", "log_first(item.first);", "expression_statement")

		// Second log statement maps to destination
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"log_second(item.second);", "log_second(item.second);", "expression_statement")
	})
}

func TestBottomUp_ForLoopInitVarTheft_Rejected(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := `package p

func f() bool {
	dstDepth := 0
	for dstDepth < 3 {
		dstDepth++
	}

	isStationaryPos := true
	if cond {
		if isStationaryPos {
			return true
		}
		if otherCond {
			return true
		}
	}
	return false
}
`
		newSrc := `package p

func f() bool {
	for totalDepth := 1; totalDepth <= 6; totalDepth++ {
		for s := 0; s <= totalDepth; s++ {
			if cond2 {
				isStationaryPos := true
				if isStationaryPos {
					return true
				}
				if otherCond {
					return true
				}
			}
		}
	}
	return false
}
`
		srcBytes := []byte(oldSrc)
		dstBytes := []byte(newSrc)
		srcAST, err := treesitter.Parse(srcBytes, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		dstAST, err := treesitter.Parse(dstBytes, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		part := NewLinePartition(srcBytes, dstBytes)
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "func f() bool {", "func f() bool {")

		// 2. Outer variable declaration must NOT be stolen by inner for-loop init clause
		testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), "dstDepth := 0")
		testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), "s := 0")

		// 3. Relocated guard statements with substantive conditions must map
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "if isStationaryPos {", "if isStationaryPos {")
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "if otherCond {", "if otherCond {")
	})
}

func TestBottomUp_InnerCallUnwrap_OuterCallPreserved(t *testing.T) {
	t.Run("FullEngine/Lua_IfElse_BranchStatements", func(t *testing.T) {
		oldSrc := []byte(`describe('nvim_get_runtime_file', function()
  local p = t.fix_slashes
  it('can find files', function()
    local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)
    if endswith(val[1], 'define.vim') then
      ok(endswith(p(val[1]), 'autoload/remote/define.vim'))
      ok(endswith(p(val[2]), 'autoload/remote/host.vim'))
    else
      ok(endswith(p(val[1]), 'autoload/remote/host.vim'))
      ok(endswith(p(val[2]), 'autoload/remote/define.vim'))
    end
    eq(2, #val)
  end)
end)
`)
		newSrc := []byte(`describe('nvim_get_runtime_file', function()
  it('can find files', function()
    local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)
    if endswith(val[1], 'define.vim') then
      ok(endswith(val[1], 'autoload/remote/define.vim'))
      ok(endswith(val[2], 'autoload/remote/host.vim'))
    else
      ok(endswith(val[1], 'autoload/remote/host.vim'))
      ok(endswith(val[2], 'autoload/remote/define.vim'))
    end
    eq(2, #val)
  end)
end)
`)
		srcAST, err := treesitter.Parse(oldSrc, "test.lua")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.lua")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse errors: %d", dstAST.ParseErrorCount)
		}

		r := rules.Get("lua")
		if r == nil {
			t.Fatal("missing lua rules")
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Enclosing context: outer describe/it blocks map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"describe('nvim_get_runtime_file'", "describe('nvim_get_runtime_file'")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"it('can find files'", "it('can find files'")

		// 2. Surrounding sequence: local val, if condition, and trailing eq map in place; local p stays unmapped.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)",
			"local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"endswith(val[1], 'define.vim')", "endswith(val[1], 'define.vim')")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"eq(2, #val)", "eq(2, #val)")
		testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(), "local p = t.fix_slashes")

		// 3. Target & Containers: outer ok(...) and inner endswith(...) calls must map 1:1 in their own branch.
		pairs := [][2]string{
			{"ok(endswith(p(val[1]), 'autoload/remote/define.vim'))", "ok(endswith(val[1], 'autoload/remote/define.vim'))"},
			{"ok(endswith(p(val[2]), 'autoload/remote/host.vim'))", "ok(endswith(val[2], 'autoload/remote/host.vim'))"},
			{"ok(endswith(p(val[1]), 'autoload/remote/host.vim'))", "ok(endswith(val[1], 'autoload/remote/host.vim'))"},
			{"ok(endswith(p(val[2]), 'autoload/remote/define.vim'))", "ok(endswith(val[2], 'autoload/remote/define.vim'))"},
			{"endswith(p(val[1]), 'autoload/remote/define.vim')", "endswith(val[1], 'autoload/remote/define.vim')"},
			{"endswith(p(val[2]), 'autoload/remote/host.vim')", "endswith(val[2], 'autoload/remote/host.vim')"},
			{"endswith(p(val[1]), 'autoload/remote/host.vim')", "endswith(val[1], 'autoload/remote/host.vim')"},
			{"endswith(p(val[2]), 'autoload/remote/define.vim')", "endswith(val[2], 'autoload/remote/define.vim')"},
		}
		for _, pair := range pairs {
			srcNode, err := testutil.FindNodeByText(srcAST, oldSrc, pair[0])
			if err != nil {
				t.Fatalf("find src %q: %v", pair[0], err)
			}
			if !r.IsCall(srcNode.Type) {
				t.Fatalf("expected call node for %q, got %s", pair[0], srcNode.Type)
			}
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), pair[0], pair[1])
		}

		// Inner unwrapped p(...) calls must stay unmapped rather than stealing endswith(...).
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[1])", Occurrence: 1})
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[2])", Occurrence: 1})
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[1])", Occurrence: 2})
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[2])", Occurrence: 2})

		// 4. Stationary operands: string literals map in place in their own branches.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "'autoload/remote/define.vim'", Occurrence: 1},
			testutil.TextQuery{Text: "'autoload/remote/define.vim'", Occurrence: 1})
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "'autoload/remote/host.vim'", Occurrence: 1},
			testutil.TextQuery{Text: "'autoload/remote/host.vim'", Occurrence: 1})
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "'autoload/remote/host.vim'", Occurrence: 2},
			testutil.TextQuery{Text: "'autoload/remote/host.vim'", Occurrence: 2})
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "'autoload/remote/define.vim'", Occurrence: 2},
			testutil.TextQuery{Text: "'autoload/remote/define.vim'", Occurrence: 2})
	})

	t.Run("FullEngine/Go_NestedCallUnwrap", func(t *testing.T) {
		oldSrc := []byte(`package main

func verifyPaths(val []string) {
	p := fixSlashes
	if endswith(val[1], "define.vim") {
		ok(endswith(p(val[1]), "autoload/remote/define.vim"))
		ok(endswith(p(val[2]), "autoload/remote/host.vim"))
	} else {
		ok(endswith(p(val[1]), "autoload/remote/host.vim"))
		ok(endswith(p(val[2]), "autoload/remote/define.vim"))
	}
	println(len(val))
}
`)
		newSrc := []byte(`package main

func verifyPaths(val []string) {
	if endswith(val[1], "define.vim") {
		ok(endswith(val[1], "autoload/remote/define.vim"))
		ok(endswith(val[2], "autoload/remote/host.vim"))
	} else {
		ok(endswith(val[1], "autoload/remote/host.vim"))
		ok(endswith(val[2], "autoload/remote/define.vim"))
	}
	println(len(val))
}
`)
		srcAST, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}
		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Enclosing context & surrounding statements map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"func verifyPaths(val []string)", "func verifyPaths(val []string)")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"println(len(val))", "println(len(val))")
		testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(), "p := fixSlashes")

		// 2. Outer ok(...) and inner endswith(...) calls map 1:1 in place.
		srcCall, err := testutil.FindNodeByText(srcAST, oldSrc, `endswith(p(val[1]), "autoload/remote/define.vim")`)
		if err != nil || !r.IsCall(srcCall.Type) {
			t.Fatalf("expected call node, got %v (err=%v)", srcCall, err)
		}
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			`ok(endswith(p(val[1]), "autoload/remote/define.vim"))`,
			`ok(endswith(val[1], "autoload/remote/define.vim"))`)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			`endswith(p(val[1]), "autoload/remote/define.vim")`,
			`endswith(val[1], "autoload/remote/define.vim")`)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			`ok(endswith(p(val[2]), "autoload/remote/define.vim"))`,
			`ok(endswith(val[2], "autoload/remote/define.vim"))`)
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[1])", Occurrence: 1})
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[2])", Occurrence: 2})
	})

	t.Run("FullEngine/Lua_QualifiedCallUnwrap", func(t *testing.T) {
		oldSrc := []byte(`describe('qualified_call_unwrap', function()
  local p = t.fix_slashes
  it('handles dotted and colon callees', function()
    local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)
    if vim.endswith(val[1], 'define.vim') then
      t:ok(vim.endswith(p(val[1]), 'autoload/remote/define.vim'))
      t:ok(vim.endswith(p(val[2]), 'autoload/remote/host.vim'))
    else
      t:ok(vim.endswith(p(val[1]), 'autoload/remote/host.vim'))
      t:ok(vim.endswith(p(val[2]), 'autoload/remote/define.vim'))
    end
    eq(2, #val)
  end)
end)
`)
		newSrc := []byte(`describe('qualified_call_unwrap', function()
  it('handles dotted and colon callees', function()
    local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)
    if vim.endswith(val[1], 'define.vim') then
      t:ok(vim.endswith(val[1], 'autoload/remote/define.vim'))
      t:ok(vim.endswith(val[2], 'autoload/remote/host.vim'))
    else
      t:ok(vim.endswith(val[1], 'autoload/remote/host.vim'))
      t:ok(vim.endswith(val[2], 'autoload/remote/define.vim'))
    end
    eq(2, #val)
  end)
end)
`)
		srcAST, err := treesitter.Parse(oldSrc, "test.lua")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.lua")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		r := rules.Get("lua")
		if r == nil {
			t.Fatal("missing lua rules")
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Enclosing context & surrounding statements map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"describe('qualified_call_unwrap'", "describe('qualified_call_unwrap'")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"vim.endswith(val[1], 'define.vim')", "vim.endswith(val[1], 'define.vim')")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"eq(2, #val)", "eq(2, #val)")
		testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(), "local p = t.fix_slashes")

		// 2. Qualified outer t:ok(...) and inner vim.endswith(...) calls map 1:1 in their own branch.
		srcCall, err := testutil.FindNodeByText(srcAST, oldSrc, "vim.endswith(p(val[1]), 'autoload/remote/define.vim')")
		if err != nil || !r.IsCall(srcCall.Type) {
			t.Fatalf("expected call node, got %v (err=%v)", srcCall, err)
		}
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"t:ok(vim.endswith(p(val[1]), 'autoload/remote/define.vim'))",
			"t:ok(vim.endswith(val[1], 'autoload/remote/define.vim'))")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"vim.endswith(p(val[1]), 'autoload/remote/define.vim')",
			"vim.endswith(val[1], 'autoload/remote/define.vim')")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"t:ok(vim.endswith(p(val[2]), 'autoload/remote/define.vim'))",
			"t:ok(vim.endswith(val[2], 'autoload/remote/define.vim'))")
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[1])", Occurrence: 1})
		testutil.AssertUnmappedTextQuery(t, srcAST, oldSrc, m.Src(), testutil.TextQuery{Text: "p(val[2])", Occurrence: 2})
	})
}

func TestBottomUp_AnonymousClosureNotStolenByDistantNamedDecl(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		pad := strings.Repeat("\n", 100)
		oldSrc := []byte("local helpers = require('test.gs_helpers')\n" + pad + `describe('revision buffers', function()
  it('keeps the encoding when writing', function()
    local expected = 'encoded'
    helpers.expectf(function()
      eq(
        expected,
        exec_lua(function(root)
          return vim.system({ 'git', '-C', root, 'show', ':dummy.txt' }, { text = false }):wait().stdout
        end, helpers.scratch)
      )
      eq(false, exec_lua('return vim.bo.modified'))
    end)
  end)
end)
`)
		newSrc := []byte(`local helpers = require('test.gs_helpers')

local function index_text()
  return exec_lua(function(root)
    local result = vim.system({ 'git', '-C', root, 'show', ':dummy.txt' }, { text = false }):wait()
    assert(result.code == 0, result.stderr)
    return result.stdout
  end, helpers.scratch)
end
` + pad + `describe('revision buffers', function()
  it('keeps the encoding when writing', function()
    local expected = 'encoded'
    helpers.expectf(function()
      eq(expected, index_text())
    end)
  end)
end)
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.lua")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.lua")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Key context anchors map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"describe('revision buffers'", "describe('revision buffers'")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"local expected = 'encoded'", "local expected = 'encoded'")

		// 2. Target invariant: the anonymous callback inside helpers.expectf must NOT be stolen
		// by the distant named declaration `local function index_text()`.
		oldExpectfClosure, err := testutil.FindNodeByText(srcAST, oldSrc, "function()\n      eq(", "function_definition")
		if err != nil {
			t.Fatalf("find old expectf closure: %v", err)
		}
		newIndexTextDecl, err := testutil.FindNodeByText(dstAST, newSrc, "local function index_text()", "function_declaration")
		if err != nil {
			t.Fatalf("find new index_text decl: %v", err)
		}
		if got := m.Src()[oldExpectfClosure]; got == newIndexTextDecl {
			t.Fatalf("anonymous function_definition inside helpers.expectf was falsely paired with distant function_declaration index_text")
		}
	})
}

func TestBottomUp_AnonymousClosureVsNamedFunctionBody_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`function processItems(items: Item[]) {
    logStart();
    for (const item of items) {
        validate(item);
        transform(item);
        emit(item);
    }
    logEnd();
}
`)
		newSrc := []byte(`function runPipeline() {
    register((items: Item[]) => {
        logStart();
        for (const item of items) {
            validate(item);
            transform(item);
            emit(item);
        }
        logEnd();
    });
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.ts")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.ts")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Named function and its body block pair with runPipeline, not the arrow closure's body block.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"function processItems(items: Item[])",
			"function runPipeline()",
		)
		oldBody, err := testutil.FindNodeByTextQuery(srcAST, oldSrc, testutil.TextQuery{
			Text: "{\n    logStart();", Type: "statement_block", Occurrence: 1,
		})
		if err != nil {
			t.Fatalf("find oldBody: %v", err)
		}
		newFnBody, err := testutil.FindNodeByTextQuery(dstAST, newSrc, testutil.TextQuery{
			Text: "{\n    register(", Type: "statement_block", Occurrence: 1,
		})
		if err != nil {
			t.Fatalf("find newFnBody: %v", err)
		}
		if got := m.Src()[oldBody]; got != newFnBody {
			t.Fatalf("processItems body paired with %v, want runPipeline body %v", got, newFnBody)
		}

		// 2. Inner statements still move into the arrow closure body.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"logStart();",
			"logStart();",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"logEnd();",
			"logEnd();",
		)
	})
}

func TestBottomUp_AssignToLocalVarDeclPairing_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		t.Run("JS_AssignToConstDecl", func(t *testing.T) {
			oldSrc := []byte(`function f(m, u1, u2) {
  let dice;
  dice = m.diceSrc(u1, u2);
  return dice;
}
`)
			newSrc := []byte(`function f(m, u1, u2) {
  const dice = m.diceSrc(u1, u2);
  return dice;
}
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.js")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.js")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			m := mr.Mappings

			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"dice = m.diceSrc(u1, u2);",
				"const dice = m.diceSrc(u1, u2);",
			)
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(), "let dice;", "lexical_declaration")
		})

		t.Run("CPP_OuterDeclNotStolenByIfAssignment", func(t *testing.T) {
			oldSrc := []byte(`double f(bool cond, Matcher& m, Node* u1, Node* u2) {
  double dice = 0.0;
  if (cond) {
    dice = m.diceSrc(u1, u2);
  }
  return dice;
}
`)
			newSrc := []byte(`double f(bool cond, Matcher& m, Node* u1, Node* u2) {
  auto dice = m.diceSrc(u1, u2);
  if (cond) {
    log(dice);
  }
  return dice;
}
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.cpp")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.cpp")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			m := mr.Mappings

			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"double dice = 0.0;",
				"auto dice = m.diceSrc(u1, u2);",
			)
			innerAssign, err := testutil.FindNodeByText(srcAST, oldSrc, "dice = m.diceSrc(u1, u2);", "expression_statement")
			if err != nil {
				t.Fatalf("find innerAssign: %v", err)
			}
			outerDecl, err := testutil.FindNodeByText(dstAST, newSrc, "auto dice = m.diceSrc(u1, u2);", "declaration")
			if err != nil {
				t.Fatalf("find outerDecl: %v", err)
			}
			if m.Src()[innerAssign] == outerDecl {
				t.Fatalf("inner if assignment stole outer declaration %v", outerDecl)
			}
		})

		t.Run("CPP_BracelessIfAssignDoesNotStealOuterDecl", func(t *testing.T) {
			oldSrc := []byte(`double f(bool cond, Matcher& m, Node* u1, Node* u2) {
  double dice = 0.0;
  if (cond) dice = m.diceSrc(u1, u2);
  return dice;
}
`)
			newSrc := []byte(`double f(bool cond, Matcher& m, Node* u1, Node* u2) {
  auto dice = m.diceSrc(u1, u2);
  if (cond) log(dice);
  return dice;
}
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.cpp")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.cpp")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			m := mr.Mappings

			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"double dice = 0.0;",
				"auto dice = m.diceSrc(u1, u2);",
			)
			innerAssign, err := testutil.FindNodeByText(srcAST, oldSrc, "dice = m.diceSrc(u1, u2);", "expression_statement")
			if err != nil {
				t.Fatalf("find innerAssign: %v", err)
			}
			outerDecl, err := testutil.FindNodeByText(dstAST, newSrc, "auto dice = m.diceSrc(u1, u2);", "declaration")
			if err != nil {
				t.Fatalf("find outerDecl: %v", err)
			}
			if m.Src()[innerAssign] == outerDecl {
				t.Fatalf("inner if assignment stole outer declaration %v", outerDecl)
			}
		})

		t.Run("TS_CompoundAssignDoesNotPairWithLocalDecl", func(t *testing.T) {
			oldSrc := []byte(`function f(a: number, b: number): number {
  let x = 0;
  x += compute(a, b);
  return x;
}
`)
			newSrc := []byte(`function f(a: number, b: number): number {
  const x = compute(a, b);
  return x;
}
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.ts")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.ts")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			m := mr.Mappings

			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(), "x += compute(a, b);", "expression_statement")
		})
	})
}

func TestHasForeignHeaderOwner_ExtractedControlFlowInitStatement(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package main

func renderFencedCodeBlock(w BufWriter, source []byte, node astNode, entering bool) error {
	if !entering {
		return nil
	}
	n := node.(*FencedCodeBlock)

	label := "code"
	if n.Info != nil {
		if info := strings.TrimSpace(string(n.Info.Segment.Value(source))); info != "" {
			label = info
		}
	}

	var raw bytesBuffer
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		raw.Write(seg.Value(source))
	}
	rawStr := raw.String()
	copyPayload := strings.TrimRight(rawStr, "\r\n")
	w.WriteString(label + copyPayload)
	return nil
}
`)
		newSrc := []byte(`package main

func renderFencedCodeBlock(w BufWriter, source []byte, node astNode, entering bool) error {
	if !entering {
		return nil
	}
	n := node.(*FencedCodeBlock)

	info := ""
	if n.Info != nil {
		info = strings.TrimSpace(string(n.Info.Segment.Value(source)))
	}

	var raw bytesBuffer
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		raw.Write(seg.Value(source))
	}
	rawStr := raw.String()

	if isDiffmFence(info) {
		rendered, err := renderDiffmBlock(info, rawStr)
		if err != nil {
			return err
		}
		w.WriteString(rendered)
		return nil
	}

	label := "code"
	if info != "" {
		label = info
	}
	copyPayload := strings.TrimRight(rawStr, "\r\n")
	w.WriteString(label + copyPayload)
	return nil
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"func renderFencedCodeBlock", "func renderFencedCodeBlock")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if n.Info != nil", "if n.Info != nil", "if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"info := strings.TrimSpace(string(n.Info.Segment.Value(source)))",
			"info = strings.TrimSpace(string(n.Info.Segment.Value(source)))")

		// Pulling the init statement out of the if header shouldn't stop the moved
		// if_statement and its block from matching.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if info := strings.TrimSpace(string(n.Info.Segment.Value(source))); info != \"\" {\n\t\t\tlabel = info\n\t\t}",
			"if info != \"\" {\n\t\tlabel = info\n\t}",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"{\n\t\t\tlabel = info\n\t\t}",
			"{\n\t\tlabel = info\n\t}",
			"block")
	})
}

func TestBottomUp_DeletedClosureDoesNotStealSiblingRHS_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Lua_DeletedValidateDoesNotStealCleanup", func(t *testing.T) {
			oldSrc := []byte(`local function execute()
    local validate = function()
        check()
    end
    local cleanup = function()
        stop()
    end
    use(validate)
    cleanup()
end
`)
			newSrc := []byte(`local function execute()
    local cleanup = function()
        stop()
        check()
    end
    cleanup()
end
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.lua")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.lua")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			// 1. Enclosing function and surviving cleanup closure map in place.
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"local function execute()", "local function execute()")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"local cleanup = function()\n        stop()\n    end",
				"local cleanup = function()\n        stop()\n        check()\n    end",
				"variable_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"function()\n        stop()\n    end",
				"function()\n        stop()\n        check()\n    end",
				"expression_list")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"function()\n        stop()\n    end",
				"function()\n        stop()\n        check()\n    end",
				"function_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"stop()", "stop()", "function_call")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"cleanup()", "cleanup()", "function_call")

			// 2. Deleted validate closure and its call must remain unmapped.
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"local validate = function()\n        check()\n    end", "variable_declaration")
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"function()\n        check()\n    end", "expression_list")
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"function()\n        check()\n    end", "function_definition")
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"use(validate)", "function_call")
		})

		t.Run("Go_DeletedValidateDoesNotStealCleanup", func(t *testing.T) {
			oldSrc := []byte(`package main

func execute() {
	validate := func() {
		check()
	}
	cleanup := func() {
		stop()
	}
	use(validate)
	cleanup()
}
`)
			newSrc := []byte(`package main

func execute() {
	cleanup := func() {
		stop()
		check()
	}
	cleanup()
}
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.go")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.go")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"func execute()", "func execute()")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"cleanup := func() {\n\t\tstop()\n\t}",
				"cleanup := func() {\n\t\tstop()\n\t\tcheck()\n\t}",
				"short_var_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"func() {\n\t\tstop()\n\t}",
				"func() {\n\t\tstop()\n\t\tcheck()\n\t}",
				"func_literal")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"stop()", "stop()", "call_expression")
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"validate := func() {\n\t\tcheck()\n\t}", "short_var_declaration")
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"func() {\n\t\tcheck()\n\t}", "func_literal")
			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"use(validate)", "call_expression")
		})

		t.Run("Lua_PositiveClosureRelocationControl", func(t *testing.T) {
			oldSrc := []byte(`local function execute()
    local handler = function()
        prepare()
        finish()
    end
    setup()
    handler()
end
`)
			newSrc := []byte(`local function execute()
    setup()
    local handler = function()
        prepare()
        verify()
        finish()
    end
    handler()
end
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.lua")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.lua")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"local handler = function()\n        prepare()\n        finish()\n    end",
				"local handler = function()\n        prepare()\n        verify()\n        finish()\n    end",
				"variable_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"function()\n        prepare()\n        finish()\n    end",
				"function()\n        prepare()\n        verify()\n        finish()\n    end",
				"function_definition")
		})

		t.Run("Lua_TopLevelDeletedValidateDoesNotStealCleanup", func(t *testing.T) {
			oldSrc := []byte(`local validate = function()
    check()
end
local cleanup = function()
    stop()
end
use(validate)
cleanup()
`)
			newSrc := []byte(`local cleanup = function()
    stop()
    check()
end
cleanup()
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.lua")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.lua")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"function()\n    check()\nend", "function_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"function()\n    stop()\nend",
				"function()\n    stop()\n    check()\nend",
				"function_definition")
		})

		t.Run("Java_DeletedValidateDoesNotStealCleanup", func(t *testing.T) {
			oldSrc := []byte(`class Main {
    void execute() {
        Runnable validate = () -> {
            check();
        };
        Runnable cleanup = () -> {
            stop();
        };
        use(validate);
        cleanup.run();
    }
}
`)
			newSrc := []byte(`class Main {
    void execute() {
        Runnable cleanup = () -> {
            stop();
            check();
        };
        cleanup.run();
    }
}
`)
			srcAST, err := treesitter.Parse(oldSrc, "test.java")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			dstAST, err := treesitter.Parse(newSrc, "test.java")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
			}

			mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(),
				"() -> {\n            check();\n        }", "lambda_expression")
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				"() -> {\n            stop();\n        }",
				"() -> {\n            stop();\n            check();\n        }",
				"lambda_expression")
		})
	})
}

func TestHasHollowEnclosingControlFlow_IfElseWrapperGuard(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package p

func f() float64 {
	if decl1 != nil && decl2 != nil {
		diffScope := false
		if m.Src()[decl1] != nil && m.Src()[decl1] != decl2 {
			if !m.Src()[decl1].Contains(decl2) {
				diffScope = true
			}
		} else if m.Dst()[decl2] != nil && m.Dst()[decl2] != decl1 {
			if !m.Dst()[decl2].Contains(decl1) {
				diffScope = true
			}
		} else {
			name1 := getDeclarationName(decl1)
			name2 := getDeclarationName(decl2)
			if name1 != "" && name2 != "" && name1 != name2 && m.Src()[decl1] != decl2 {
				diffScope = true
			}
		}
		if diffScope {
			return -1.0
		}
	}
	return 0.0
}
`)
		newSrc := []byte(`package p

func f() float64 {
	if decl1 != nil || decl2 != nil {
		diffScope := false
		if decl1 == nil || decl2 == nil {
			diffScope = true
		} else {
			mappedDst := m.Src()[decl1]
			mappedSrc := m.Dst()[decl2]
			if mappedDst != nil && mappedDst != decl2 {
				if !mappedDst.Contains(decl2) {
					diffScope = true
				}
			} else if mappedSrc != nil && mappedSrc != decl1 {
				if !mappedSrc.Contains(decl1) {
					diffScope = true
				}
			} else {
				name1 := getDeclarationName(decl1)
				name2 := getDeclarationName(decl2)
				if name1 != "" && name2 != "" && name1 != name2 && mappedDst != decl2 {
					diffScope = true
				}
			}
		}
		if diffScope {
			return -1.0
		}
	}
	return 0.0
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"func f() float64", "func f() float64", "function_declaration")

		// The newly prepended guard if-statement must remain unmapped on the destination side.
		testutil.AssertUnmappedText(t, dstAST, newSrc, m.Dst(), "if decl1 == nil || decl2 == nil", "if_statement")

		// The original outer if-else chain must map to the inner if-else chain inside the else block.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if m.Src()[decl1] != nil && m.Src()[decl1] != decl2",
			"if mappedDst != nil && mappedDst != decl2",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if m.Dst()[decl2] != nil && m.Dst()[decl2] != decl1",
			"if mappedSrc != nil && mappedSrc != decl1",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"name1 := getDeclarationName(decl1)",
			"name1 := getDeclarationName(decl1)")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"name2 := getDeclarationName(decl2)",
			"name2 := getDeclarationName(decl2)")
	})
}

func TestHasHollowEnclosingControlFlow_IfElseWrapperGuard_Rust(t *testing.T) {
	oldSrc := []byte(`fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64 {
    if decl1.is_some() && decl2.is_some() {
        let mut diff_scope = false;
        if m.src(decl1).is_some() && m.src(decl1) != decl2 {
            if !m.src(decl1).unwrap().contains(decl2) {
                diff_scope = true;
            }
        } else if m.dst(decl2).is_some() && m.dst(decl2) != decl1 {
            if !m.dst(decl2).unwrap().contains(decl1) {
                diff_scope = true;
            }
        } else {
            let name1 = get_decl_name(decl1);
            let name2 = get_decl_name(decl2);
            if !name1.is_empty() && !name2.is_empty() && name1 != name2 && m.src(decl1) != decl2 {
                diff_scope = true;
            }
        }
        if diff_scope {
            return -1.0;
        }
    }
    0.0
}
`)
	newSrc := []byte(`fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64 {
    if decl1.is_some() || decl2.is_some() {
        let mut diff_scope = false;
        if decl1.is_none() || decl2.is_none() {
            diff_scope = true;
        } else {
            let mapped_dst = m.src(decl1);
            let mapped_src = m.dst(decl2);
            if mapped_dst.is_some() && mapped_dst != decl2 {
                if !mapped_dst.unwrap().contains(decl2) {
                    diff_scope = true;
                }
            } else if mapped_src.is_some() && mapped_src != decl1 {
                if !mapped_src.unwrap().contains(decl1) {
                    diff_scope = true;
                }
            } else {
                let name1 = get_decl_name(decl1);
                let name2 = get_decl_name(decl2);
                if !name1.is_empty() && !name2.is_empty() && name1 != name2 && mapped_dst != decl2 {
                    diff_scope = true;
                }
            }
        }
        if diff_scope {
            return -1.0;
        }
    }
    0.0
}
`)

	srcAST, err := treesitter.Parse(oldSrc, "test.rs")
	if err != nil {
		t.Fatalf("parse oldSrc: %v", err)
	}
	dstAST, err := treesitter.Parse(newSrc, "test.rs")
	if err != nil {
		t.Fatalf("parse newSrc: %v", err)
	}
	if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
		t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
	}

	part := NewLinePartition(oldSrc, newSrc)
	mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}
	m := mr.Mappings

	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64",
		"fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64",
		"function_item")

	// The newly prepended guard if_expression must remain unmapped on the destination side.
	testutil.AssertUnmappedText(t, dstAST, newSrc, m.Dst(), "if decl1.is_none() || decl2.is_none()", "if_expression")

	// The original inner if-else chain must map to the inner if-else chain inside the else block.
	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"if m.src(decl1).is_some() && m.src(decl1) != decl2",
		"if mapped_dst.is_some() && mapped_dst != decl2",
		"if_expression")
	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"if m.dst(decl2).is_some() && m.dst(decl2) != decl1",
		"if mapped_src.is_some() && mapped_src != decl1",
		"if_expression")
	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"let name1 = get_decl_name(decl1);",
		"let name1 = get_decl_name(decl1);")
	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"let name2 = get_decl_name(decl2);",
		"let name2 = get_decl_name(decl2);")
	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"else if m.dst(decl2).is_some() && m.dst(decl2) != decl1",
		"else if mapped_src.is_some() && mapped_src != decl1",
		"else_clause")
}

func TestHasHollowEnclosingControlFlow_SharedConditionTokens(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		jsRules := rules.Get("javascript")
		mustFind := func(root *treesitter.ASTNode, src []byte, text, typ string) *treesitter.ASTNode {
			t.Helper()
			n, err := testutil.FindNodeByText(root, src, text, typ)
			if err != nil {
				t.Fatalf("find %s %q: %v", typ, text, err)
			}
			return n
		}

		// Subcase 1: outer guard shares condition tokens (decl1, null, decl2) with target,
		// while an unmapped inner if_statement in outer's else_clause owns target's body/chain.
		targetSrc := []byte(`function f(decl1, decl2) {
	if (decl1 != null && decl2 != null) {
		contains(decl2);
	} else {
		const name1 = getDeclName(decl1);
		const name2 = getDeclName(decl2);
	}
}
`)
		outerSrc := []byte(`function f(decl1, decl2) {
	if (decl1 == null || decl2 == null) {
		diffScope = true;
	} else {
		if (mappedDst != null) {
			contains(decl2);
		} else {
			const name1 = getDeclName(decl1);
			const name2 = getDeclName(decl2);
		}
	}
}
`)
		targetRoot, err := treesitter.Parse(targetSrc, "target.js")
		if err != nil {
			t.Fatalf("parse target: %v", err)
		}
		outerRoot, err := treesitter.Parse(outerSrc, "outer.js")
		if err != nil {
			t.Fatalf("parse outer: %v", err)
		}

		target := mustFind(targetRoot, targetSrc, "if (decl1 != null && decl2 != null)", "if_statement")
		outer := mustFind(outerRoot, outerSrc, "if (decl1 == null || decl2 == null)", "if_statement")

		tBodyCall := mustFind(target, targetSrc, "contains(decl2)", "call_expression")
		oBodyCall := mustFind(outer, outerSrc, "contains(decl2)", "call_expression")
		tElseStmt1 := mustFind(target, targetSrc, "const name1 = getDeclName(decl1);", "lexical_declaration")
		oElseStmt1 := mustFind(outer, outerSrc, "const name1 = getDeclName(decl1);", "lexical_declaration")
		tElseStmt2 := mustFind(target, targetSrc, "const name2 = getDeclName(decl2);", "lexical_declaration")
		oElseStmt2 := mustFind(outer, outerSrc, "const name2 = getDeclName(decl2);", "lexical_declaration")

		tCond := mustFind(target, targetSrc, "(decl1 != null && decl2 != null)", "parenthesized_expression")
		oCond := mustFind(outer, outerSrc, "(decl1 == null || decl2 == null)", "parenthesized_expression")
		mustFindOcc := func(root *treesitter.ASTNode, src []byte, text, typ string, occ int) *treesitter.ASTNode {
			t.Helper()
			n, err := testutil.FindNodeByTextQuery(root, src, testutil.TextQuery{Type: typ, Text: text, Occurrence: occ})
			if err != nil {
				t.Fatalf("find %s %q (occ %d): %v", typ, text, occ, err)
			}
			return n
		}

		m := NewMapping()
		m.Add(
			mustFindOcc(tCond, targetSrc, "decl1", "identifier", 2),
			mustFindOcc(oCond, outerSrc, "decl1", "identifier", 2),
		)
		m.Add(
			mustFindOcc(tCond, targetSrc, "null", "null", 1),
			mustFindOcc(oCond, outerSrc, "null", "null", 1),
		)
		m.Add(
			mustFindOcc(tCond, targetSrc, "decl2", "identifier", 2),
			mustFindOcc(oCond, outerSrc, "decl2", "identifier", 2),
		)
		addIsomorphicPairs(tBodyCall, oBodyCall, m)
		addIsomorphicPairs(tElseStmt1, oElseStmt1, m)
		addIsomorphicPairs(tElseStmt2, oElseStmt2, m)

		if !hasHollowEnclosingControlFlow(target, outer, m, jsRules) {
			t.Fatal("expected hasHollowEnclosingControlFlow to block outer guard sharing condition tokens when inner if owns target descendants")
		}

		// Subcase 2 (negative): outer's own body owns the majority of target's descendants.
		target2Src := []byte(`function f(cond) {
	if (cond) {
		callA(a, b, c);
		callB(d, e, f);
		x();
	}
}
`)
		outer2Src := []byte(`function f(cond) {
	if (cond) {
		callA(a, b, c);
		callB(d, e, f);
	} else if (other) {
		x();
	}
}
`)
		target2Root, err := treesitter.Parse(target2Src, "target2.js")
		if err != nil {
			t.Fatalf("parse target2: %v", err)
		}
		outer2Root, err := treesitter.Parse(outer2Src, "outer2.js")
		if err != nil {
			t.Fatalf("parse outer2: %v", err)
		}

		target2 := mustFind(target2Root, target2Src, "if (cond)", "if_statement")
		outer2 := mustFind(outer2Root, outer2Src, "if (cond)", "if_statement")

		m2 := NewMapping()
		addIsomorphicPairs(
			mustFind(target2, target2Src, "callA(a, b, c);", "expression_statement"),
			mustFind(outer2, outer2Src, "callA(a, b, c);", "expression_statement"),
			m2,
		)
		addIsomorphicPairs(
			mustFind(target2, target2Src, "callB(d, e, f);", "expression_statement"),
			mustFind(outer2, outer2Src, "callB(d, e, f);", "expression_statement"),
			m2,
		)
		addIsomorphicPairs(
			mustFind(target2, target2Src, "x();", "expression_statement"),
			mustFind(outer2, outer2Src, "x();", "expression_statement"),
			m2,
		)

		if hasHollowEnclosingControlFlow(target2, outer2, m2, jsRules) {
			t.Fatal("expected hasHollowEnclosingControlFlow to allow outer when its own body owns the majority of target descendants")
		}
	})

	t.Run("FullEngine_JS", func(t *testing.T) {
		oldSrc := []byte(`function f(decl1, decl2, m) {
    if (decl1 != null && decl2 != null) {
        let diffScope = false;
        if (m.src(decl1) != null && m.src(decl1) !== decl2) {
            if (!m.src(decl1).contains(decl2)) {
                diffScope = true;
            }
        } else if (m.dst(decl2) != null && m.dst(decl2) !== decl1) {
            if (!m.dst(decl2).contains(decl1)) {
                diffScope = true;
            }
        } else {
            const name1 = getDeclName(decl1);
            const name2 = getDeclName(decl2);
            if (name1 !== "" && name2 !== "" && name1 !== name2 && m.src(decl1) !== decl2) {
                diffScope = true;
            }
        }
        if (diffScope) {
            return -1.0;
        }
    }
    return 0.0;
}
`)
		newSrc := []byte(`function f(decl1, decl2, m) {
    if (decl1 != null || decl2 != null) {
        let diffScope = false;
        if (decl1 == null || decl2 == null) {
            diffScope = true;
        } else {
            const mappedDst = m.src(decl1);
            const mappedSrc = m.dst(decl2);
            if (mappedDst != null && mappedDst !== decl2) {
                if (!mappedDst.contains(decl2)) {
                    diffScope = true;
                }
            } else if (mappedSrc != null && mappedSrc !== decl1) {
                if (!mappedSrc.contains(decl1)) {
                    diffScope = true;
                }
            } else {
                const name1 = getDeclName(decl1);
                const name2 = getDeclName(decl2);
                if (name1 !== "" && name2 !== "" && name1 !== name2 && mappedDst !== decl2) {
                    diffScope = true;
                }
            }
        }
        if (diffScope) {
            return -1.0;
        }
    }
    return 0.0;
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.js")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.js")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"function f(decl1, decl2, m)", "function f(decl1, decl2, m)", "function_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"let diffScope = false;", "let diffScope = false;")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (diffScope)", "if (diffScope)", "if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"return 0.0;", "return 0.0;")

		// The newly added outer guard must remain unmapped.
		testutil.AssertUnmappedText(t, dstAST, newSrc, m.Dst(), "if (decl1 == null || decl2 == null)", "if_statement")

		// The original if/else-if/else chain must map to the inner chain inside the else block.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (m.src(decl1) != null && m.src(decl1) !== decl2)",
			"if (mappedDst != null && mappedDst !== decl2)",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (m.dst(decl2) != null && m.dst(decl2) !== decl1)",
			"if (mappedSrc != null && mappedSrc !== decl1)",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"const name1 = getDeclName(decl1);",
			"const name1 = getDeclName(decl1);")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"const name2 = getDeclName(decl2);",
			"const name2 = getDeclName(decl2);")
	})

	t.Run("FullEngine_C", func(t *testing.T) {
		oldSrc := []byte(`int f(void *decl1, void *decl2, Map *m) {
    if (decl1 != NULL && decl2 != NULL) {
        bool diffScope = false;
        if (m_src(m, decl1) != NULL && m_src(m, decl1) != decl2) {
            if (!contains(m_src(m, decl1), decl2)) {
                diffScope = true;
            }
        } else if (m_dst(m, decl2) != NULL && m_dst(m, decl2) != decl1) {
            if (!contains(m_dst(m, decl2), decl1)) {
                diffScope = true;
            }
        } else {
            const char *name1 = getDeclName(decl1);
            const char *name2 = getDeclName(decl2);
            if (name1[0] != '\0' && name2[0] != '\0' && strcmp(name1, name2) != 0 && m_src(m, decl1) != decl2) {
                diffScope = true;
            }
        }
        if (diffScope) {
            return -1;
        }
    }
    return 0;
}
`)
		newSrc := []byte(`int f(void *decl1, void *decl2, Map *m) {
    if (decl1 != NULL || decl2 != NULL) {
        bool diffScope = false;
        if (decl1 == NULL || decl2 == NULL) {
            diffScope = true;
        } else {
            void *mappedDst = m_src(m, decl1);
            void *mappedSrc = m_dst(m, decl2);
            if (mappedDst != NULL && mappedDst != decl2) {
                if (!contains(mappedDst, decl2)) {
                    diffScope = true;
                }
            } else if (mappedSrc != NULL && mappedSrc != decl1) {
                if (!contains(mappedSrc, decl1)) {
                    diffScope = true;
                }
            } else {
                const char *name1 = getDeclName(decl1);
                const char *name2 = getDeclName(decl2);
                if (name1[0] != '\0' && name2[0] != '\0' && strcmp(name1, name2) != 0 && mappedDst != decl2) {
                    diffScope = true;
                }
            }
        }
        if (diffScope) {
            return -1;
        }
    }
    return 0;
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.c")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.c")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"int f(void *decl1, void *decl2, Map *m)", "int f(void *decl1, void *decl2, Map *m)", "function_definition")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"bool diffScope = false;", "bool diffScope = false;")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (diffScope)", "if (diffScope)", "if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"return 0;", "return 0;")

		testutil.AssertUnmappedText(t, dstAST, newSrc, m.Dst(), "if (decl1 == NULL || decl2 == NULL)", "if_statement")

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (m_src(m, decl1) != NULL && m_src(m, decl1) != decl2)",
			"if (mappedDst != NULL && mappedDst != decl2)",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (m_dst(m, decl2) != NULL && m_dst(m, decl2) != decl1)",
			"if (mappedSrc != NULL && mappedSrc != decl1)",
			"if_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"const char *name1 = getDeclName(decl1);",
			"const char *name1 = getDeclName(decl1);")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"const char *name2 = getDeclName(decl2);",
			"const char *name2 = getDeclName(decl2);")
	})
}

func TestBottomUp_JavaScriptCrossScopeDescribeTestBlockTheft_FullEngine(t *testing.T) {
	oldSrc := []byte(`describe('req.is()', function () {
  describe('when given a mime type', function () {
    it('should return the type when matching', function (done) {
      var app = express()
      app.use(function (req, res) {
        res.json(req.is('application/json'))
      })
      request(app).post('/').expect(200, 'true', done)
    })
  })

  describe('when content-type is not present', function () {
    it('should return false', function (done) {
      var app = express()

      app.use(function (req, res) {
        res.json(req.is('application/json'))
      })

      request(app)
      .post('/')
      .send('{}')
      .expect(200, 'false', done)
    })
  })
})
`)

	newSrc := []byte(`describe('req.is()', function () {
  it('should return null when the request has no body, even if content-type matches', function (done) {
    var app = express()

    app.use(function (req, res) {
      res.json(req.is('application/json'))
    })

    request(app)
      .get('/')
      .type('application/json')
      .expect(200, 'null', done)
  })

  describe('when given a mime type', function () {
    it('should return the type when matching', function (done) {
      var app = express()
      app.use(function (req, res) {
        res.json(req.is('application/json'))
      })
      request(app).post('/').expect(200, 'true', done)
    })
  })

  describe('when content-type is not present', function () {
    it('should return false for single type', function (done) {
      var app = express()

      app.use(function (req, res) {
        assert.strictEqual(req.get('Content-Type'), undefined)
        res.json(req.is('application/json'))
      })

      request(app)
      .post('/')
      .send('{}')
      .unset('Content-Type')
      .expect(200, 'false', done)
    })
  })
})
`)

	srcAST, err := treesitter.Parse(oldSrc, "test.js")
	if err != nil {
		t.Fatalf("parse oldSrc: %v", err)
	}
	dstAST, err := treesitter.Parse(newSrc, "test.js")
	if err != nil {
		t.Fatalf("parse newSrc: %v", err)
	}
	if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
		t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
	}

	part := NewLinePartition(oldSrc, newSrc)
	mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}
	m := mr.Mappings

	// The newly inserted outer it(...) block must remain completely unmapped.
	testutil.AssertUnmappedText(t, dstAST, newSrc, m.Dst(),
		"it('should return null when the request has no body, even if content-type matches',",
		"call_expression")
	testutil.AssertUnmappedTextQuery(t, dstAST, newSrc, m.Dst(),
		testutil.TextQuery{Text: "    app.use(function (req, res) {\n      res.json(req.is('application/json'))\n    })", Type: "call_expression", Occurrence: 1})

	// The existing it(...) block inside describe('when content-type is not present') must match in-place.
	testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		"it('should return false', function (done) {",
		"it('should return false for single type', function (done) {",
		"call_expression")
	testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		testutil.TextQuery{Text: "      app.use(function (req, res) {\n        res.json(req.is('application/json'))\n      })", Type: "call_expression", Occurrence: 2},
		testutil.TextQuery{Text: "      app.use(function (req, res) {\n        assert.strictEqual(req.get('Content-Type'), undefined)\n        res.json(req.is('application/json'))\n      })", Type: "call_expression", Occurrence: 1})
}

func TestBottomUp_CLoopInitializerInPlace_FullEngine(t *testing.T) {
	oldSrc := []byte(`static unsigned int zbtreeScores(zset *zs, sds *members, size_t count, double *scores) {
    unsigned int found = 0;
    for (unsigned int i = 0; i < count; i++) {
        if (zbtIndexFind(zs, hashes[i], (unsigned char *)members[i],
                         sdslen(members[i]), &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}
`)

	newSrc := []byte(`static unsigned int zbtreeScoresRawWithHash(zset *zs, size_t count, uint64_t *hashes,
                                            const unsigned char **ptrs, size_t *lens,
                                            double *scores) {
    unsigned int found = 0;
    if (zs->member_rehash || table->size == 0) {
        for (unsigned int i = 0; i < count; i++) {
            if (zbtIndexFind(zs, hashes[i], ptrs[i], lens[i], &scores[i], NULL, NULL, NULL, NULL))
                found |= 1U << i;
        }
        return found;
    }
    unsigned int slow = 0;
    for (unsigned int i = 0; i < count; i++) {
        if ((slow & (1U << i)) && zbtIndexFind(zs, hashes[i], ptrs[i], lens[i],
                                               &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}
`)

	srcAST, err := treesitter.Parse(oldSrc, "test.c")
	if err != nil {
		t.Fatalf("parse oldSrc: %v", err)
	}
	dstAST, err := treesitter.Parse(newSrc, "test.c")
	if err != nil {
		t.Fatalf("parse newSrc: %v", err)
	}
	if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
		t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
	}

	part := NewLinePartition(oldSrc, newSrc)
	mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}
	m := mr.Mappings

	// The newly inserted fast-path if-branch and its for-loop initializer must remain unmapped.
	testutil.AssertUnmappedTextQuery(t, dstAST, newSrc, m.Dst(),
		testutil.TextQuery{Text: "unsigned int i = 0;", Type: "declaration", Occurrence: 1})

	// The existing for-loop initializer must stay matched in-place with the second for-loop.
	testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
		testutil.TextQuery{Text: "unsigned int i = 0;", Type: "declaration", Occurrence: 1},
		testutil.TextQuery{Text: "unsigned int i = 0;", Type: "declaration", Occurrence: 2})
}

func TestBottomUp_CCrossFunctionLoopFragmentTheft_FullEngine(t *testing.T) {
	oldSrc := []byte(`static unsigned int zbtreeScores(zset *zs, sds *members, size_t count, double *scores) {
    if (count == 0) return 0;
    unsigned int found = 0;
    for (unsigned int i = 0; i < count; i++) {
        if (zbtIndexFind(zs, hashes[i], (unsigned char *)members[i],
                         sdslen(members[i]), &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}
`)

	newSrc := []byte(`static unsigned int zbtreeScoresRawWithHash(zset *zs, size_t count, uint64_t *hashes,
                                            const unsigned char **ptrs, size_t *lens,
                                            double *scores) {
    unsigned int found = 0;
    if (zs->member_rehash || table->size == 0) {
        for (unsigned int i = 0; i < count; i++) {
            if (zbtIndexFind(zs, hashes[i], ptrs[i], lens[i], &scores[i], NULL, NULL, NULL, NULL))
                found |= 1U << i;
        }
        return found;
    }
    unsigned int slow = 0;
    for (unsigned int i = 0; i < count; i++) {
        if ((slow & (1U << i)) && zbtIndexFind(zs, hashes[i], ptrs[i], lens[i],
                                               &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}

static unsigned int zbtreeScores(zset *zs, sds *members, size_t count, double *scores) {
    if (count == 0) return 0;
    return zbtreeScoresRawWithHash(zs, count, hashes, ptrs, lens, scores);
}
`)

	srcAST, err := treesitter.Parse(oldSrc, "test.c")
	if err != nil {
		t.Fatalf("parse oldSrc: %v", err)
	}
	dstAST, err := treesitter.Parse(newSrc, "test.c")
	if err != nil {
		t.Fatalf("parse newSrc: %v", err)
	}
	if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
		t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
	}

	part := NewLinePartition(oldSrc, newSrc)
	mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}
	m := mr.Mappings

	// Newly introduced zbtreeScoresRawWithHash must not steal loop initializers or if-shells from zbtreeScores.
	testutil.AssertUnmappedTextQuery(t, dstAST, newSrc, m.Dst(),
		testutil.TextQuery{Text: "unsigned int i = 0;", Type: "declaration", Occurrence: 1})
	testutil.AssertUnmappedTextQuery(t, dstAST, newSrc, m.Dst(),
		testutil.TextQuery{Text: "if ((slow & (1U << i))", Type: "if_statement", Occurrence: 1})
}

func TestBottomUp_HollowOuterBlockGuard(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package engine

func reclaim(t1, t2 *Node, m *Mapping) {
	if t1 == nil || t2 == nil {
		return
	}
	for _, c1 := range t1.Children {
		if !m.Has(c1) || c1.IsKeyword || isGlueToken(c1, r) {
			continue
		}
		other2 := m.Src()[c1]
		if other2 == nil || other2.Parent == t2 {
			continue
		}
		for _, c2 := range t2.Children {
			if m.HasDst(c2) || !Isomorphic(c1, c2) {
				continue
			}
			revoke(c1, other2, m)
			add(c1, c2, m)
			break
		}
	}
}
`)
		newSrc := []byte(`package engine

func reclaim(t1, t2 *Node, m *Mapping) {
	if t1 == nil || t2 == nil {
		return
	}
	if isSameScope(t1, t2, m) {
		for _, c1 := range t1.Children {
			if !m.Has(c1) || c1.IsKeyword || isGlueToken(c1, r) || isContentless(c1, r) {
				continue
			}
			other2 := m.Src()[c1]
			if other2 == nil || other2.Parent == t2 {
				continue
			}
			for _, c2 := range t2.Children {
				if m.HasDst(c2) || !Isomorphic(c1, c2) {
					continue
				}
				revoke(c1, other2, m)
				add(c1, c2, m)
				break
			}
		}
	}
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// The outer for_statement and its block must pair with the inner for_statement and its block,
		// not get stolen by the hollow outer if_statement's block.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"for _, c1 := range t1.Children {", "for _, c1 := range t1.Children {")
		testutil.AssertUnmappedText(t, dstAST, newSrc, m.Dst(), "if isSameScope(t1, t2, m)")
	})
}

func TestBottomUp_NestedIfStatementsPerformance(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		jsRules := rules.Get("javascript")
		if jsRules == nil {
			t.Fatal("missing javascript rules")
		}

		// Outer if wraps a sibling statement (left), inner if, and a trailing statement (right).
		oldSrc := `function validate(data) {
	if (data.a) {
		let before = 1;
		if (data.b) {
			data.flag = false;
		}
		let after = 2;
	}
}
`
		newSrc := `function validate(data) {
	if (data.a) {
		let before = 1;
		let after = 2;
	}
}
`

		buildTrees := func(indexed bool) (*treesitter.ASTNode, *treesitter.ASTNode) {
			t1 := parseSnippet(t, oldSrc, "test.js")
			t2 := parseSnippet(t, newSrc, "test.js")
			if indexed {
				treesitter.EnsureIndex(t1)
				treesitter.EnsureIndex(t2)
			} else {
				clearIdx := func(n *treesitter.ASTNode) {
					for _, d := range n.PreOrder() {
						d.Index = nil
						d.PreSize = 0
					}
				}
				clearIdx(t1)
				clearIdx(t2)
			}
			return t1, t2
		}

		for _, indexed := range []bool{true, false} {
			mode := "unindexed"
			if indexed {
				mode = "indexed"
			}
			t.Run(mode, func(t *testing.T) {
				t1, t2 := buildTrees(indexed)
				ifs1 := findAllNodesByType(t1, "if_statement")
				ifs2 := findAllNodesByType(t2, "if_statement")
				if len(ifs1) != 2 || len(ifs2) != 1 {
					t.Fatalf("expected 2 src ifs and 1 dst if, got %d and %d", len(ifs1), len(ifs2))
				}
				outerIf1, innerIf1 := ifs1[0], ifs1[1]
				outerIf2 := ifs2[0]
				mustFind := func(root *treesitter.ASTNode, label string) *treesitter.ASTNode {
					n := findFirstNode(root, func(n *treesitter.ASTNode) bool { return n.Label == label })
					if n == nil {
						t.Fatalf("node with label %q not found", label)
					}
					return n
				}
				before1 := mustFind(outerIf1, "before")
				before2 := mustFind(outerIf2, "before")
				after1 := mustFind(outerIf1, "after")
				after2 := mustFind(outerIf2, "after")
				cond1 := mustFind(innerIf1, "data")
				cond2 := mustFind(outerIf2, "data")

				// Left mapped descendant (before) in outerBody, innerBody has no overlap -> reject.
				mLeft := NewMapping()
				mLeft.Add(before1, before2)
				if !hasEnclosingConstructWithMappedDescendant(innerIf1, outerIf2, mLeft, jsRules) {
					t.Errorf("expected innerIf1 <-> outerIf2 rejected when outerBody overlaps via preceding statement")
				}
				revLeft := NewMapping()
				revLeft.Add(before2, before1)
				if !hasEnclosingConstructWithMappedDescendant(outerIf2, innerIf1, revLeft, jsRules) {
					t.Errorf("expected symmetric outerIf2 <-> innerIf1 rejected via preceding statement")
				}

				// Right mapped descendant (after) in outerBody, innerBody has no overlap -> reject.
				mRight := NewMapping()
				mRight.Add(after1, after2)
				if !hasEnclosingConstructWithMappedDescendant(innerIf1, outerIf2, mRight, jsRules) {
					t.Errorf("expected innerIf1 <-> outerIf2 rejected when outerBody overlaps via trailing statement")
				}

				// Nodes flanking innerBody (cond1 before it, after1 after it) mapped into targetBody
				// must still be rejected; a min/max ID range check would falsely count innerBody.
				mFlanking := NewMapping()
				mFlanking.Add(cond1, before2)
				mFlanking.Add(after1, after2)
				if !hasEnclosingConstructWithMappedDescendant(innerIf1, outerIf2, mFlanking, jsRules) {
					t.Errorf("expected innerIf1 <-> outerIf2 rejected when only nodes flanking innerBody map into targetBody")
				}

				// When innerBody ALSO overlaps targetBody, outer wrapper must not block inner.
				innerAssign1 := mustFind(innerIf1, "flag")
				mBoth := NewMapping()
				mBoth.Add(before1, before2)
				mBoth.Add(innerAssign1, after2)
				if hasEnclosingConstructWithMappedDescendant(innerIf1, outerIf2, mBoth, jsRules) {
					t.Errorf("expected innerIf1 <-> outerIf2 allowed when innerBody also overlaps targetBody")
				}

				// No mapped descendants outside innerIf1 -> allow.
				mInnerOnly := NewMapping()
				mInnerOnly.Add(cond1, cond2)
				if hasEnclosingConstructWithMappedDescendant(innerIf1, outerIf2, mInnerOnly, jsRules) {
					t.Errorf("expected innerIf1 <-> outerIf2 allowed when no mapped descendant lies outside innerIf1")
				}
			})
		}

		// Inner if sits inside outer if's condition (outerBody is disjoint from innerIf1).
		t.Run("disjoint_outer_body", func(t *testing.T) {
			condSrc := `function check(x) {
	if ((() => { if (x.a) { return 1; } })()) {
		let body = 1;
	}
}
`
			dstSrc := `function check(x) {
	if (x.a) {
		let body = 1;
	}
}
`
			t1 := parseSnippet(t, condSrc, "test.js")
			t2 := parseSnippet(t, dstSrc, "test.js")
			treesitter.EnsureIndex(t1)
			treesitter.EnsureIndex(t2)

			ifs1 := findAllNodesByType(t1, "if_statement")
			ifs2 := findAllNodesByType(t2, "if_statement")
			if len(ifs1) != 2 || len(ifs2) != 1 {
				t.Fatalf("expected 2 src ifs and 1 dst if, got %d and %d", len(ifs1), len(ifs2))
			}
			outerIf1, innerIf1 := ifs1[0], ifs1[1]
			outerIf2 := ifs2[0]
			body1 := findFirstNode(outerIf1, func(n *treesitter.ASTNode) bool { return n.Label == "body" })
			body2 := findFirstNode(outerIf2, func(n *treesitter.ASTNode) bool { return n.Label == "body" })
			if body1 == nil || body2 == nil {
				t.Fatalf("missing body nodes: body1=%v body2=%v", body1, body2)
			}
			m := NewMapping()
			m.Add(body1, body2)
			if !hasEnclosingConstructWithMappedDescendant(innerIf1, outerIf2, m, jsRules) {
				t.Errorf("expected innerIf1 in condition to be rejected when disjoint outerBody overlaps targetBody")
			}
		})
	})

	t.Run("FullEngine", func(t *testing.T) {
		const depth = 20
		const siblingsPerLevel = 6
		buildJS := func(flagVal string) []byte {
			var b strings.Builder
			b.WriteString("function validate(data) {\n")
			b.WriteString("let errors = 0;\n")
			for i := range depth {
				fmt.Fprintf(&b, "if (data.f%d !== undefined) {\n", i)
				for j := range siblingsPerLevel {
					fmt.Fprintf(&b, "if (data.s%d_%d === undefined) { data.s%d_%d = false; }\n", i, j, i, j)
				}
			}
			b.WriteString("if (data.compile === undefined) {\n")
			fmt.Fprintf(&b, "data.compile = %s;\n", flagVal)
			b.WriteString("}\n")
			for range depth {
				b.WriteString("}\n")
			}
			b.WriteString("return errors === 0;\n")
			b.WriteString("}\n")
			return []byte(b.String())
		}

		oldSrc := buildJS("false")
		newSrc := buildJS("true")

		srcAST, err := treesitter.Parse(oldSrc, "validate.js")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "validate.js")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		jsRules := rules.Get("javascript")
		if jsRules == nil {
			t.Fatal("missing javascript rules")
		}

		start := time.Now()
		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		elapsed := time.Since(start)

		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		if elapsed > 2*time.Second {
			t.Fatalf("Match on %d-deep nested if_statements took %v (want <= 2s)", depth, elapsed)
		}

		m := mr.Mappings
		// Enclosing context, surrounding statements, and stationary operands map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"function validate(data)", "function validate(data)")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"let errors = 0;", "let errors = 0;")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"return errors === 0;", "return errors === 0;")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"data.compile = false;", "data.compile = true;")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"if (data.f0 !== undefined)", "if (data.f0 !== undefined)")

		// Make sure the enclosing function declaration maps in place.
		var srcDecl, dstDecl *treesitter.ASTNode
		for _, n := range srcAST.PreOrder() {
			if jsRules.IsContainerDeclaration(n.Type) {
				srcDecl = n
				break
			}
		}
		for _, n := range dstAST.PreOrder() {
			if jsRules.IsContainerDeclaration(n.Type) {
				dstDecl = n
				break
			}
		}
		if srcDecl == nil || dstDecl == nil || m.Get(srcDecl) != dstDecl {
			t.Fatalf("expected enclosing declaration to map in place: srcDecl=%v dstDecl=%v mapped=%v",
				srcDecl, dstDecl, m.Get(srcDecl))
		}
	})
}

func TestBottomUp_UnmatchedCallWrapperMismatch(t *testing.T) {
	parseGo := func(t *testing.T, src []byte) *treesitter.ASTNode {
		t.Helper()
		ast, err := treesitter.ParseWithLanguage(src, "go")
		if err != nil {
			t.Fatalf("parse go source: %v", err)
		}
		if ast.HasError || ast.ParseErrorCount > 0 {
			t.Fatalf("parse errors: %d", ast.ParseErrorCount)
		}
		return ast
	}

	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineMerged = dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]:])
	}
	return lineMerged
}
`)
		newSrc := []byte(`package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineBytes := fileBytes[lineIndex[line]:]
		lineMerged = dropBlankMoveSpans(lineMerged, lineBytes)
		lineMerged = mergeWhitespaceGaps(lineMerged, lineBytes)
	}
	return lineMerged
}
`)
		srcAST := parseGo(t, oldSrc)
		dstAST := parseGo(t, newSrc)

		mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
		m := mr.Mappings

		// The call's RHS expression_list must map to the call assignment, not the extracted short_var_declaration.
		srcExpr, err := testutil.FindNodeByText(srcAST, oldSrc, "dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]:])", "expression_list")
		if err != nil {
			t.Fatalf("find srcExpr: %v", err)
		}
		dstExpr, err := testutil.FindNodeByText(dstAST, newSrc, "dropBlankMoveSpans(lineMerged, lineBytes)", "expression_list")
		if err != nil {
			t.Fatalf("find dstExpr: %v", err)
		}
		if got := m.Get(srcExpr); got != dstExpr {
			gotText := "<nil>"
			if got != nil {
				gotText = string(newSrc[got.StartByte:got.EndByte])
			}
			t.Fatalf("expected RHS expression_list to map to %q, got %q",
				string(newSrc[dstExpr.StartByte:dstExpr.EndByte]), gotText)
		}
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"dropBlankMoveSpans", "dropBlankMoveSpans")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"fileBytes[lineIndex[line]:]", "fileBytes[lineIndex[line]:]")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"return lineMerged", "return lineMerged")
	})

	// Reverse direction (temp inlined into parenthesized call) exercises !m.HasDst(ch2) and nested unwrapping.
	t.Run("FullEngine_ReverseNestedWrapper", func(t *testing.T) {
		oldSrc := []byte(`package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineBytes := fileBytes[lineIndex[line]:]
		lineMerged = (dropBlankMoveSpans(lineMerged, lineBytes))
		lineMerged = mergeWhitespaceGaps(lineMerged, lineBytes)
	}
	return lineMerged
}
`)
		newSrc := []byte(`package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineMerged = (dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]:]))
	}
	return lineMerged
}
`)
		srcAST := parseGo(t, oldSrc)
		dstAST := parseGo(t, newSrc)

		mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
		m := mr.Mappings

		srcExpr, err := testutil.FindNodeByText(srcAST, oldSrc, "(dropBlankMoveSpans(lineMerged, lineBytes))", "expression_list")
		if err != nil {
			t.Fatalf("find srcExpr: %v", err)
		}
		dstExpr, err := testutil.FindNodeByText(dstAST, newSrc, "(dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]:]))", "expression_list")
		if err != nil {
			t.Fatalf("find dstExpr: %v", err)
		}
		if got := m.Get(srcExpr); got != dstExpr {
			gotText := "<nil>"
			if got != nil {
				gotText = string(newSrc[got.StartByte:got.EndByte])
			}
			t.Fatalf("expected RHS expression_list to map to %q, got %q",
				string(newSrc[dstExpr.StartByte:dstExpr.EndByte]), gotText)
		}
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"dropBlankMoveSpans", "dropBlankMoveSpans")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			"fileBytes[lineIndex[line]:]", "fileBytes[lineIndex[line]:]")
	})

	t.Run("AllowsMatchingCallsInsideWrappers", func(t *testing.T) {
		oldSrc := []byte("package p\nfunc f() {\n\tx = g(a[i:])\n}\n")
		newSrc := []byte("package p\nfunc f() {\n\tx = g(b)\n}\n")
		srcAST := parseGo(t, oldSrc)
		dstAST := parseGo(t, newSrc)
		goRules := rules.Get("go")

		w1, err := testutil.FindNodeByText(srcAST, oldSrc, "g(a[i:])", "expression_list")
		if err != nil {
			t.Fatalf("find w1: %v", err)
		}
		w2, err := testutil.FindNodeByText(dstAST, newSrc, "g(b)", "expression_list")
		if err != nil {
			t.Fatalf("find w2: %v", err)
		}
		if hasUnmatchedCallWrapperMismatch(w1, w2, NewMapping(), goRules) {
			t.Errorf("expected wrapper pair around calls on both sides not to be rejected")
		}
	})
}

func TestBottomUp_UnmatchedCallAssignmentMismatch(t *testing.T) {
	parseLang := func(t *testing.T, lang string, src []byte) *treesitter.ASTNode {
		t.Helper()
		ast, err := treesitter.ParseWithLanguage(src, lang)
		if err != nil {
			t.Fatalf("parse %s source: %v", lang, err)
		}
		if ast.HasError || ast.ParseErrorCount > 0 {
			t.Fatalf("%s parse errors: %d", lang, ast.ParseErrorCount)
		}
		return ast
	}

	assertAssignPair := func(t *testing.T, lang string, oldSrc, newSrc []byte, srcAssignText, dstAssignText, nodeType, callee, extracted, retStmt string) {
		t.Helper()
		srcAST := parseLang(t, lang, oldSrc)
		dstAST := parseLang(t, lang, newSrc)

		mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
		m := mr.Mappings

		srcAssign, err := testutil.FindNodeByText(srcAST, oldSrc, srcAssignText, nodeType)
		if err != nil {
			t.Fatalf("find srcAssign (%s): %v", nodeType, err)
		}
		dstAssign, err := testutil.FindNodeByText(dstAST, newSrc, dstAssignText, nodeType)
		if err != nil {
			t.Fatalf("find dstAssign (%s): %v", nodeType, err)
		}
		if got := m.Get(srcAssign); got != dstAssign {
			gotText := "<nil>"
			if got != nil {
				gotText = string(newSrc[got.StartByte:got.EndByte])
			}
			t.Fatalf("expected %s to map to %q, got %q", nodeType, dstAssignText, gotText)
		}
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), callee, callee)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), extracted, extracted)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), retStmt, retStmt)
	}

	t.Run("Unit_SameTargetCallUnwrapAllowed", func(t *testing.T) {
		oldSrc := []byte("def f(x, arr, i):\n    x = drop(arr[i])\n")
		newSrc := []byte("def f(x, arr, i):\n    x = arr[i]\n")
		srcAST := parseLang(t, "python", oldSrc)
		dstAST := parseLang(t, "python", newSrc)

		assign1, err := testutil.FindNodeByText(srcAST, oldSrc, "x = drop(arr[i])", "assignment")
		if err != nil {
			t.Fatalf("find assign1: %v", err)
		}
		assign2, err := testutil.FindNodeByText(dstAST, newSrc, "x = arr[i]", "assignment")
		if err != nil {
			t.Fatalf("find assign2: %v", err)
		}
		sub1, err := testutil.FindNodeByText(srcAST, oldSrc, "arr[i]", "subscript")
		if err != nil {
			t.Fatalf("find sub1: %v", err)
		}
		sub2, err := testutil.FindNodeByText(dstAST, newSrc, "arr[i]", "subscript")
		if err != nil {
			t.Fatalf("find sub2: %v", err)
		}

		m := NewMapping()
		m.Add(sub1, sub2)
		if got := computeAffinity(assign1, assign2, m, DefaultAffinityWeights, false); got < 0 {
			t.Errorf("expected same-target call unwrap pair to remain allowed (>= 0), got %v", got)
		}
	})

	t.Run("Unit_SingleStmtBlockNotRejected", func(t *testing.T) {
		oldSrc := []byte("fn f(x: i32) i32 {\n    if (x > 0) {\n        const a = g(x);\n    }\n    return x;\n}\n")
		newSrc := []byte("fn f(x: i32) i32 {\n    if (x > 0) {\n        const b = x;\n    }\n    return x;\n}\n")
		srcAST := parseLang(t, "zig", oldSrc)
		dstAST := parseLang(t, "zig", newSrc)

		b1, err := testutil.FindNodeByText(srcAST, oldSrc, "{\n        const a = g(x);\n    }", "block")
		if err != nil {
			t.Fatalf("find block1: %v", err)
		}
		b2, err := testutil.FindNodeByText(dstAST, newSrc, "{\n        const b = x;\n    }", "block")
		if err != nil {
			t.Fatalf("find block2: %v", err)
		}
		if hasUnmatchedCallAssignmentMismatch(b1, b2, NewMapping(), rules.Get("zig")) {
			t.Errorf("expected single-statement blocks not to trigger assignment mismatch guard")
		}
	})

	t.Run("FullEngine_Python", func(t *testing.T) {
		oldSrc := []byte(`def f(side, line_merged, file_bytes, line_index, line):
    if side == "right":
        line_merged = drop_blank_move_spans(line_merged, file_bytes[line_index[line]:])
    return line_merged
`)
		newSrc := []byte(`def f(side, line_merged, file_bytes, line_index, line):
    if side == "right":
        line_bytes = file_bytes[line_index[line]:]
        line_merged = drop_blank_move_spans(line_merged, line_bytes)
        line_merged = merge_whitespace_gaps(line_merged, line_bytes)
    return line_merged
`)
		assertAssignPair(t, "python", oldSrc, newSrc,
			"line_merged = drop_blank_move_spans(line_merged, file_bytes[line_index[line]:])",
			"line_merged = drop_blank_move_spans(line_merged, line_bytes)",
			"assignment",
			"drop_blank_move_spans",
			"file_bytes[line_index[line]:]",
			"return line_merged",
		)
	})

	t.Run("FullEngine_PythonAwait", func(t *testing.T) {
		oldSrc := []byte(`async def f(side, line_merged, file_bytes, line_index, line):
    if side == "right":
        line_merged = await drop_blank_move_spans(line_merged, file_bytes[line_index[line]:])
    return line_merged
`)
		newSrc := []byte(`async def f(side, line_merged, file_bytes, line_index, line):
    if side == "right":
        line_bytes = await file_bytes[line_index[line]:]
        line_merged = await drop_blank_move_spans(line_merged, line_bytes)
        line_merged = await merge_whitespace_gaps(line_merged, line_bytes)
    return line_merged
`)
		assertAssignPair(t, "python", oldSrc, newSrc,
			"line_merged = await drop_blank_move_spans(line_merged, file_bytes[line_index[line]:])",
			"line_merged = await drop_blank_move_spans(line_merged, line_bytes)",
			"assignment",
			"drop_blank_move_spans",
			"file_bytes[line_index[line]:]",
			"return line_merged",
		)
	})

	t.Run("FullEngine_ZigTry", func(t *testing.T) {
		oldSrc := []byte(`fn f(side: []const u8, line_merged: []const i32, file_bytes: []const u8, line_index: []const usize, line: usize) ![]const i32 {
    var out = line_merged;
    if (std.mem.eql(u8, side, "right")) {
        out = try dropBlankMoveSpans(out, file_bytes[line_index[line]..]);
    }
    return out;
}
`)
		newSrc := []byte(`fn f(side: []const u8, line_merged: []const i32, file_bytes: []const u8, line_index: []const usize, line: usize) ![]const i32 {
    var out = line_merged;
    if (std.mem.eql(u8, side, "right")) {
        const line_bytes = try file_bytes[line_index[line]..];
        out = try dropBlankMoveSpans(out, line_bytes);
        out = try mergeWhitespaceGaps(out, line_bytes);
    }
    return out;
}
`)
		assertAssignPair(t, "zig", oldSrc, newSrc,
			"out = try dropBlankMoveSpans(out, file_bytes[line_index[line]..]);",
			"out = try dropBlankMoveSpans(out, line_bytes);",
			"variable_declaration",
			"dropBlankMoveSpans",
			"file_bytes[line_index[line]..]",
			"return out",
		)
	})

	t.Run("FullEngine_JSConstAndParen", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			nodeType string
			old      string
			new      string
			src      string
			dst      string
		}{
			{
				name:     "ConstDeclarator",
				nodeType: "lexical_declaration",
				old: `function f(side, lineMerged, fileBytes, lineIndex, line) {
    if (side === "right") {
        const result = dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]]);
        return result;
    }
    return lineMerged;
}
`,
				new: `function f(side, lineMerged, fileBytes, lineIndex, line) {
    if (side === "right") {
        const lineBytes = fileBytes[lineIndex[line]];
        const result = dropBlankMoveSpans(lineMerged, lineBytes);
        const merged = mergeWhitespaceGaps(result, lineBytes);
        return merged;
    }
    return lineMerged;
}
`,
				src: "const result = dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]]);",
				dst: "const result = dropBlankMoveSpans(lineMerged, lineBytes);",
			},
			{
				name:     "Parenthesized",
				nodeType: "assignment_expression",
				old: `function f(side, lineMerged, fileBytes, lineIndex, line) {
    if (side === "right") {
        lineMerged = (dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]]));
    }
    return lineMerged;
}
`,
				new: `function f(side, lineMerged, fileBytes, lineIndex, line) {
    if (side === "right") {
        lineBytes = (fileBytes[lineIndex[line]]);
        lineMerged = (dropBlankMoveSpans(lineMerged, lineBytes));
        lineMerged = (mergeWhitespaceGaps(lineMerged, lineBytes));
    }
    return lineMerged;
}
`,
				src: "lineMerged = (dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]]))",
				dst: "lineMerged = (dropBlankMoveSpans(lineMerged, lineBytes))",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				assertAssignPair(t, "javascript", []byte(tc.old), []byte(tc.new),
					tc.src, tc.dst, tc.nodeType,
					"dropBlankMoveSpans", "fileBytes[lineIndex[line]]", "return lineMerged;",
				)
			})
		}
	})

	t.Run("FullEngine_CCast", func(t *testing.T) {
		oldSrc := []byte(`int f(int side, int line_merged, int *file_bytes, int *line_index, int line) {
    if (side == 1) {
        line_merged = (int)drop_blank_move_spans(line_merged, file_bytes[line_index[line]]);
    }
    return line_merged;
}
`)
		newSrc := []byte(`int f(int side, int line_merged, int *file_bytes, int *line_index, int line) {
    if (side == 1) {
        line_bytes = (int)file_bytes[line_index[line]];
        line_merged = (int)drop_blank_move_spans(line_merged, line_bytes);
        line_merged = (int)merge_whitespace_gaps(line_merged, line_bytes);
    }
    return line_merged;
}
`)
		assertAssignPair(t, "c", oldSrc, newSrc,
			"line_merged = (int)drop_blank_move_spans(line_merged, file_bytes[line_index[line]])",
			"line_merged = (int)drop_blank_move_spans(line_merged, line_bytes)",
			"assignment_expression",
			"drop_blank_move_spans",
			"file_bytes[line_index[line]]",
			"return line_merged;",
		)
	})
}

func TestGetAssignmentTargetNames_SkipsTypeAnnotations(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			file string
			src  string
			find string
			want []string
		}{
			{
				name: "zig_qualified_type",
				file: "test.zig",
				src:  "fn f() void {\n    const proxies: ns.Type = default_proxies;\n}\n",
				find: "const proxies: ns.Type = default_proxies;",
				want: []string{"proxies"},
			},
			{
				name: "go_var_decl_qualified_type",
				file: "test.go",
				src:  "package p\nfunc f() {\n    var proxies pkg.Type = defaultProxies\n}\n",
				find: "var proxies pkg.Type = defaultProxies",
				want: []string{"proxies"},
			},
			{
				name: "ts_lexical_decl_qualified_type",
				file: "test.ts",
				src:  "function f() {\n    const proxies: ns.Type = defaultProxies;\n}\n",
				find: "const proxies: ns.Type = defaultProxies;",
				want: []string{"proxies"},
			},
			{
				name: "rust_struct_pattern_nested_type",
				file: "test.rs",
				src:  "fn f() {\n    let ns::Type { a } = x;\n}\n",
				find: "let ns::Type { a } = x;",
				want: []string{"a"},
			},
			{
				name: "cpp_func_ptr_param_decl",
				file: "test.cpp",
				src:  "void f() {\n    void (*handler_a)(ns::Type arg) = fn_a;\n}\n",
				find: "void (*handler_a)(ns::Type arg) = fn_a;",
				want: []string{"handler_a"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				root := parseCleanTestAST(t, tc.src, tc.file)
				r := rules.Get(root.GetLanguage())
				var node *treesitter.ASTNode
				for _, n := range root.PreOrder() {
					if r.IsLocalVarDeclaration(n.Type) {
						node = n
						break
					}
				}
				if node == nil {
					t.Fatalf("no local var declaration found for %q", tc.find)
				}
				got := getAssignmentTargetNames(node, r)
				if !slices.Equal(got, tc.want) {
					t.Errorf("getAssignmentTargetNames(%q) = %v, want %v", tc.find, got, tc.want)
				}
			})
		}
	})

	t.Run("FullEngine_ZigNoFalsePairing", func(t *testing.T) {
		oldSrc := []byte(`fn request() Response {
    const cookies: ns.Type = default_cookies;
    const proxies: ns.Type = default_proxies;
    const timeout: i32 = 1;
    _ = .{ cookies, proxies, timeout };
    return Response{};
}
`)
		newSrc := []byte(`fn request() Response {
    const cookies: ns.Type = default_cookies;
    const timeout: i32 = 1;
    const ssl_context: ns.Type = default_ssl;
    _ = .{ cookies, timeout, ssl_context };
    return Response{};
}
`)
		srcAST := parseCleanTestAST(t, string(oldSrc), "request.zig")
		dstAST := parseCleanTestAST(t, string(newSrc), "request.zig")
		mr := Match(srcAST, dstAST, oldSrc, newSrc, NewLinePartition(oldSrc, newSrc))
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"const cookies: ns.Type = default_cookies;", "const cookies: ns.Type = default_cookies;")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"const timeout: i32 = 1;", "const timeout: i32 = 1;")
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(),
			"const proxies: ns.Type = default_proxies;")
		testutil.AssertUnmappedText(t, dstAST, newSrc, mr.Mappings.Dst(),
			"const ssl_context: ns.Type = default_ssl;")
	})
}
