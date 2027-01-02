package engine

import (
	"testing"

	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

func TestTopDown(t *testing.T) {
	t.Run("Identical trees", func(t *testing.T) {
		src := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")
		dst := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 1, m, nil)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "package main", "package main")
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "func main() {\n\tx := 1\n\ty := 2\n}", "func main() {\n\tx := 1\n\ty := 2\n}")
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "x := 1", "x := 1")
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "y := 2", "y := 2")
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "x", "x", "identifier")
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "y", "y", "identifier")
	})

	t.Run("Single leaf label change", func(t *testing.T) {
		src := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")
		dst := []byte("package main\nfunc main() {\n\tx := 1\n\tz := 2\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 1, m, nil)

		// TopDown matches isomorphic subtrees like srcLeaf1.
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "x", "x", "identifier")
		testutil.AssertUnmappedText(t, rootA, src, m.Src(), "y", "identifier")
	})

	t.Run("Added leaf", func(t *testing.T) {
		src := []byte("package main\nfunc main() {\n\tx := 1\n}\n")
		dst := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 1, m, nil)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "x", "x", "identifier")
		testutil.AssertUnmappedText(t, rootB, dst, m.Dst(), "y", "identifier")
	})

	t.Run("Structurally isomorphic subtrees", func(t *testing.T) {
		src := []byte("package main\nfunc a() { f() }\n")
		dst := []byte("package main\nfunc b() { f() }\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 1, m, nil)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "f()", "f()", "call_expression")
		testutil.AssertUnmappedText(t, rootA, src, m.Src(), "func a() { f() }", "function_declaration")
	})
}

func TestBottomUp(t *testing.T) {
	t.Run("Fills gaps left by TopDown", func(t *testing.T) {
		src := []byte("package main\nfunc main() {\n\tx := 1\n}\n")
		dst := []byte("package main\nfunc main() {\n\tx := 1\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		srcLeaf, err := testutil.FindNodeByText(rootA, src, "x", "identifier")
		if err != nil {
			t.Fatal(err)
		}
		dstLeaf, err := testutil.FindNodeByText(rootB, dst, "x", "identifier")
		if err != nil {
			t.Fatal(err)
		}

		// Simulate TopDown mapping the leaf.
		m := NewMapping()
		m.Add(srcLeaf, dstLeaf)

		BottomUp(rootA, rootB, m, 0.5)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "{\n\tx := 1\n}", "{\n\tx := 1\n}", "block")
	})

	t.Run("Single leaf rename", func(t *testing.T) {
		src := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")
		dst := []byte("package main\nfunc main() {\n\tx := 1\n\tz := 2\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 1, m, nil)
		BottomUp(rootA, rootB, m, 0.5)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "func main() {\n\tx := 1\n\ty := 2\n}", "func main() {\n\tx := 1\n\tz := 2\n}", "function_declaration")
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "{\n\tx := 1\n\ty := 2\n}", "{\n\tx := 1\n\tz := 2\n}", "block")
	})

	t.Run("Completely different trees", func(t *testing.T) {
		src := []byte("package main\nfunc a() { x() }\n")
		dst := []byte("package main\nfunc b() { \"hello\" }\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 1, m, nil)
		BottomUp(rootA, rootB, m, 0.5)

		// BottomUp might map the root as a fallback, but leaves shouldn't map.
		testutil.AssertUnmappedText(t, rootA, src, m.Src(), "x", "identifier")
		testutil.AssertUnmappedText(t, rootB, dst, m.Dst(), "\"hello\"", "interpreted_string_literal")
	})
}

func TestTopDownUncomputedHashes(t *testing.T) {
	src := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")
	dst := []byte("package main\nfunc main() {\n\tx := 1\n\ty := 2\n}\n")

	rootA, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	// Reset hashes to 0 to make sure TopDown lazily computes missing hashes.
	for _, n := range rootA.PreOrder() {
		n.Hash = 0
	}
	for _, n := range rootB.PreOrder() {
		n.Hash = 0
	}

	m := NewMapping()
	TopDown(rootA, rootB, 1, m, nil)

	testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "x", "x", "identifier")
	testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "y", "y", "identifier")
}

func TestFindCandidatesWithCommonDescendants(t *testing.T) {
	src := []byte("package main\nfunc f() { x() }\n")
	dst := []byte("package main\nfunc f() { x() }\n")

	rootA, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	callA, err := testutil.FindNodeByText(rootA, src, "x()", "call_expression")
	if err != nil {
		t.Fatal(err)
	}
	callB, err := testutil.FindNodeByText(rootB, dst, "x()", "call_expression")
	if err != nil {
		t.Fatal(err)
	}
	idA, err := testutil.FindNodeByText(rootA, src, "x", "identifier")
	if err != nil {
		t.Fatal(err)
	}
	idB, err := testutil.FindNodeByText(rootB, dst, "x", "identifier")
	if err != nil {
		t.Fatal(err)
	}

	m := NewMapping()
	m.Add(idA, idB)

	candidates := findCandidatesWithCommonDescendants(callA, m)
	if len(candidates) != 1 || candidates[0] != callB {
		t.Errorf("findCandidatesWithCommonDescendants() = %v, want [%v]", candidates, callB)
	}
}

func TestTopDown_AmbiguityPreorderTieBreaker(t *testing.T) {
	// If dst has duplicate candidate subtrees at different lines, match the stationary
	// candidate closer in row distance first.
	src := []byte("package main\nfunc myFunc() {\n\tscore()\n}\n")
	dst := []byte("package main\nfunc myFunc() {\n\tscore()\n\textra1()\n\textra2()\n\textra3()\n\tscore()\n}\n")

	rootA, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	m := NewMapping()
	TopDown(rootA, rootB, 2, m, nil)

	testutil.AssertMappedTextQuery(t, rootA, rootB, src, dst, m.Src(),
		testutil.TextQuery{Text: "score()", Type: "call_expression"},
		testutil.TextQuery{Text: "score()", Type: "call_expression", Occurrence: 1},
	)
}

func TestTopDown_IdentifierlessScopeIsolation(t *testing.T) {
	t.Run("rejects identifier-less subtree across different function scopes", func(t *testing.T) {
		src := []byte("package main\nfunc funcA() bool {\n\treturn false\n}\n")
		dst := []byte("package main\nfunc funcB() bool {\n\treturn false\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 2, m, nil)

		testutil.AssertUnmappedText(t, rootA, src, m.Src(), "return false", "return_statement")
	})

	t.Run("matches identifier-less subtree within same function scope", func(t *testing.T) {
		src := []byte("package main\nfunc funcA() bool {\n\treturn false\n}\n")
		dst := []byte("package main\nfunc funcA() bool {\n\treturn false\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 2, m, nil)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "return false", "return false", "return_statement")
	})

	t.Run("matches subtree containing identifier across different function scopes", func(t *testing.T) {
		src := []byte("package main\nfunc funcA() error {\n\treturn err\n}\n")
		dst := []byte("package main\nfunc funcB() error {\n\treturn err\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		TopDown(rootA, rootB, 2, m, nil)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "return err", "return err", "return_statement")
	})
}

func TestTopDown_DirectParentPrecedenceOverFallback(t *testing.T) {
	// Candidate A has a direct parent match, while Candidate B only matches via
	// a high-scoring outer loop. Make sure TopDown picks A over B.
	src := []byte(`package main
func myFunc() {
	for i := range 15 {
		common := 1
		sim := 10
		sim = 20
		_ = i
	}
}
`)
	dst := []byte(`package main
func myFunc() {
	for i := range 15 {
		common := 1
		sim := 10
		_ = i
	}
}
`)

	rootA, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	m := NewMapping()
	TopDown(rootA, rootB, 2, m, nil)

	testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(), "sim := 10", "sim := 10", "short_var_declaration")
	testutil.AssertUnmappedText(t, rootA, src, m.Src(), "sim = 20", "assignment_statement")
}

func TestTopDown_ParentLeafSimilarityTieBreaker(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `package main

func process(items []int) {
	for _, x := range items {
		if shouldDemoteMove(x, dstNode, ms, r) {
			continue
		}
	}
}
`
		dst := `package main

func process(items []int) {
	for _, x := range items {
		if already := toDemote[x]; already {
			continue
		}
		if shouldDemoteMove(x, dstNode, ms, r, evicted) {
			continue
		}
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

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing context and surrounding loop map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"func process(items []int)",
			"func process(items []int)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"for _, x := range items",
			"for _, x := range items",
		)

		// 2. Early newly introduced if statement is cleanly unmapped in dst
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), mr.Mappings.Dst(),
			"if already := toDemote[x]; already",
		)

		// 3. Evolving shouldDemoteMove if_statement and its block map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"if shouldDemoteMove(x, dstNode, ms, r)",
			"if shouldDemoteMove(x, dstNode, ms, r, evicted)",
			"if_statement",
		)

		// 4. Verify continue statement in srcIf maps to continue in dstLateIf
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			testutil.TextQuery{Text: "continue", Type: "continue_statement", Occurrence: 1},
			testutil.TextQuery{Text: "continue", Type: "continue_statement", Occurrence: 2},
		)
	})
}

func TestTopDown_DelimitedContainerBoundaryGuard(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		runCase := func(t *testing.T, name string, src, dst []byte) {
			t.Run(name, func(t *testing.T) {
				oldTree, err := treesitter.Parse(src, "old.go")
				if err != nil {
					t.Fatal(err)
				}
				newTree, err := treesitter.Parse(dst, "new.go")
				if err != nil {
					t.Fatal(err)
				}

				part := NewLinePartition(src, dst)
				mr := Match(oldTree, newTree, src, dst, part)
				m := mr.Mappings

				// Enclosing declarations must stay anchored in place.
				testutil.AssertMappedText(t, oldTree, newTree, src, dst, m.Src(),
					"type Server struct",
					"type Server struct",
				)
				testutil.AssertMappedText(t, oldTree, newTree, src, dst, m.Src(),
					"var servers = []Server{",
					"var servers = []Server{",
				)

				// Unchanged earlier elements must stay mapped in place.
				testutil.AssertMappedText(t, oldTree, newTree, src, dst, m.Src(),
					`{Host: "primary.internal", Port: 8080, SSL: true}`,
					`{Host: "primary.internal", Port: 8080, SSL: true}`,
				)

				// Staging was deleted; it must be unmapped in src.
				testutil.AssertUnmappedText(t, oldTree, src, m.Src(),
					`{Host: "staging.internal", Port: 9090, SSL: true}`,
				)

				// Stationary fields inside the updated element should map in place.
				testutil.AssertMappedText(t, oldTree, newTree, src, dst, m.Src(),
					`Host: "backup.internal"`,
					`Host: "backup.internal"`,
				)
				testutil.AssertMappedTextQuery(t, oldTree, newTree, src, dst, m.Src(),
					testutil.TextQuery{Text: "Port: 8080", Occurrence: 2},
					testutil.TextQuery{Text: "Port: 8080", Occurrence: 2},
				)
			})
		}

		// Case 1: Updated element appears before deleted element in source.
		srcStd := []byte(`package config

type Server struct {
	Host string
	Port int
	SSL  bool
}

var servers = []Server{
	{Host: "primary.internal", Port: 8080, SSL: true},
	{Host: "backup.internal", Port: 8080, SSL: false},
	{Host: "staging.internal", Port: 9090, SSL: true},
}
`)
		dstStd := []byte(`package config

type Server struct {
	Host string
	Port int
	SSL  bool
}

var servers = []Server{
	{Host: "primary.internal", Port: 8080, SSL: true},
	{Host: "backup.internal", Port: 8080, SSL: true},
}
`)
		runCase(t, "StandardOrder_DeletedAfterUpdated", srcStd, dstStd)

		// Case 2: Deleted element appears first; top-down matching must not greedily claim the updated element.
		srcInv := []byte(`package config

type Server struct {
	Host string
	Port int
	SSL  bool
}

var servers = []Server{
	{Host: "primary.internal", Port: 8080, SSL: true},
	{Host: "staging.internal", Port: 9090, SSL: true},
	{Host: "backup.internal", Port: 8080, SSL: false},
}
`)
		dstInv := []byte(`package config

type Server struct {
	Host string
	Port int
	SSL  bool
}

var servers = []Server{
	{Host: "primary.internal", Port: 8080, SSL: true},
	{Host: "backup.internal", Port: 8080, SSL: true},
}
`)
		runCase(t, "InvertedOrder_DeletedBeforeUpdated", srcInv, dstInv)
	})
}

// Sibling statements and functions with similar shapes shouldn't invert their matches
// across container declarations or steal statements from sibling scopes.
func TestTopDown_SiblingStatementMonotonicity(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`fn f1() void {}

fn f2() void {
    x += 1;
}
`)
		newSrc := []byte(`fn f1() void {
    foo();
    x += 1;
}

fn f2() void {
    foo();
    x += 1;
}
`)

		oldTree, err := treesitter.Parse(oldSrc, "old.zig")
		if err != nil {
			t.Fatalf("parse old.zig: %v", err)
		}
		newTree, err := treesitter.Parse(newSrc, "new.zig")
		if err != nil {
			t.Fatalf("parse new.zig: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: functions map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"fn f1() void",
			"fn f1() void",
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"fn f2() void",
			"fn f2() void",
		)

		// 2. Surrounding sequence & stationary target: x += 1 inside f2 maps monotonically in place to f2
		testutil.AssertMappedTextQuery(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "x += 1", Occurrence: 1},
			testutil.TextQuery{Text: "x += 1", Occurrence: 2},
		)

		// 3. Non-theft assertion: newly inserted statements in f1 are unmapped
		testutil.AssertUnmappedTextQuery(t, newTree, newSrc, mr.Mappings.Dst(),
			testutil.TextQuery{Text: "foo()", Occurrence: 1},
		)
		testutil.AssertUnmappedTextQuery(t, newTree, newSrc, mr.Mappings.Dst(),
			testutil.TextQuery{Text: "x += 1", Occurrence: 1},
		)
	})
}

func TestTopDown_ImmediateStatementAffinity(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := []byte(`package main

func f() {
	{
		iter := slice("1", "b")
		expect(1, iter.get(0))
		expectStrings("b", iter.get(1))
	}
}
`)

		dst := []byte(`package main

func f() {
	{
		iter := slice("1", "2")
		expect(1, iter.get(0))
		expect(2, iter.get(1))
	}

	{
		iter := slice("1", "2", "b")
		expect(1, iter.get(0))
		expect(2, iter.get(1))
		expectStrings("b", iter.get(2))
	}
}
`)

		oldTree, err := treesitter.Parse(src, "old.go")
		if err != nil {
			t.Fatal(err)
		}
		newTree, err := treesitter.Parse(dst, "new.go")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(oldTree, newTree, src, dst, part)
		m := mr.Mappings

		// 1. Enclosing Context: Function declaration must map in place.
		testutil.AssertMappedText(t, oldTree, newTree, src, dst, m.Src(),
			"func f()",
			"func f()",
		)

		// Block mapping: oldBlock maps to newBlock2 where "b" survives, not newBlock1.
		testutil.AssertMappedText(t, oldTree, newTree, src, dst, m.Src(),
			"{\n\t\titer := slice(\"1\", \"b\")\n\t\texpect(1, iter.get(0))\n\t\texpectStrings(\"b\", iter.get(1))\n\t}",
			"{\n\t\titer := slice(\"1\", \"2\", \"b\")\n\t\texpect(1, iter.get(0))\n\t\texpect(2, iter.get(1))\n\t\texpectStrings(\"b\", iter.get(2))\n\t}",
		)

		// 2. Target Statement: expectStrings in oldBlock is anchored inside newBlock2 (Occurrence 2 of expect(2,...))
		// and NOT stolen by newly prepended newBlock1 (Occurrence 1).
		testutil.AssertMappedTextQuery(t, oldTree, newTree, src, dst, m.Src(),
			testutil.TextQuery{Text: `expectStrings("b", iter.get(1))`},
			testutil.TextQuery{Text: `expect(2, iter.get(1))`, Occurrence: 2},
		)
		testutil.AssertNotMappedTextQuery(t, oldTree, newTree, src, dst, m.Src(),
			testutil.TextQuery{Text: `expectStrings("b", iter.get(1))`},
			testutil.TextQuery{Text: `expect(2, iter.get(1))`, Occurrence: 1},
		)

		// 3. Stationary Operands: expect(1, iter.get(0)) in oldBlock must stay mapped to newBlock2's expect(1, iter.get(0)),
		// and NOT be stolen by newBlock1's expect(1) on line 6.
		testutil.AssertMappedTextQuery(t, oldTree, newTree, src, dst, m.Src(),
			testutil.TextQuery{Text: "expect(1, iter.get(0))", Occurrence: 1},
			testutil.TextQuery{Text: "expect(1, iter.get(0))", Occurrence: 2},
		)
		testutil.AssertNotMappedTextQuery(t, oldTree, newTree, src, dst, m.Src(),
			testutil.TextQuery{Text: "expect(1, iter.get(0))", Occurrence: 1},
			testutil.TextQuery{Text: "expect(1, iter.get(0))", Occurrence: 1},
		)
	})
}

// TestTopDown_BaselineDriftBranchCrossMatching ensures upstream line drift
// doesn't cause ambiguous subtrees in sibling branches (then vs else) to cross-match.
func TestTopDown_BaselineDriftBranchCrossMatching(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		// Realistic source with deleted helper lines before the function creating 15 lines of drift.
		oldSrc := []byte(`package render

func unusedHelperA() {
	println("1")
	println("2")
}

func renderWholeFileSingleColumn(action int, extra string) error {
	var hunkHeader string
	if action == 1 {
		hunkHeader = renderutil.FormatHunkHeader(0, 0, 1, 10, extra)
	} else {
		hunkHeader = renderutil.FormatHunkHeader(1, 10, 0, 0, extra)
	}
	fmt.Printf("%s\n", hunkHeader)
	return nil
}
`)

		newSrc := []byte(`package render

func renderWholeFileSingleColumn(action int) error {
	var hunkHeader string
	if action == 1 {
		hunkHeader = renderutil.FormatHunkHeader(0, 0, 1, 10, "")
	} else {
		hunkHeader = renderutil.FormatHunkHeader(1, 10, 0, 0, "")
	}
	fmt.Printf("%s\n", hunkHeader)
	return nil
}
`)

		oldTree, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old.go: %v", err)
		}
		newTree, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new.go: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(oldTree, newTree, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: function declaration must map in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"func renderWholeFileSingleColumn",
			"func renderWholeFileSingleColumn",
		)

		// 2. Surrounding sequence: if_statement maps in place
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			"if action == 1",
			"if action == 1",
		)

		// 3. In-branch statement preservation: then maps to then, else maps to else (never inverted)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			`hunkHeader = renderutil.FormatHunkHeader(0, 0, 1, 10, extra)`,
			`hunkHeader = renderutil.FormatHunkHeader(0, 0, 1, 10, "")`,
		)
		testutil.AssertMappedText(t, oldTree, newTree, oldSrc, newSrc, mr.Mappings.Src(),
			`hunkHeader = renderutil.FormatHunkHeader(1, 10, 0, 0, extra)`,
			`hunkHeader = renderutil.FormatHunkHeader(1, 10, 0, 0, "")`,
		)
	})
}

func TestTopDown_CalleeCompatibility(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `function evaluateType(type: Type, host: Node) {
    let original = type;
    if (addUndefined) {
        type = getOptionalType(type);
    }
    return type;
}
`
		dst := `function evaluateType(type: Type, host: Node) {
    let original = type;
    if (addUndefined) {
        type = getOptionalType(type, !isParameter(host));
    }
    if (containsNonMissingUndefinedType(type)) {
        return undefined;
    }
    return type;
}
`

		srcAST, err := treesitter.Parse([]byte(src), "test.ts")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.ts")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing Context: evaluateType declaration
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"function evaluateType(type: Type, host: Node)",
			"function evaluateType(type: Type, host: Node)",
		)

		// 2. Surrounding Sequence: let original statement and return type statement
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"let original = type;",
			"let original = type;",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"return type;",
			"return type;",
		)

		// 3. Target & Containers: getOptionalType call
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"getOptionalType(type)",
			"getOptionalType(type, !isParameter(host))",
			"call_expression",
		)

		// 4. Newly introduced call containsNonMissingUndefinedType must be unmapped in src
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), mr.Mappings.Dst(),
			"containsNonMissingUndefinedType(type)",
		)
	})

	t.Run("FullEngine_Go", func(t *testing.T) {
		src := `package main

func evaluateType(t Type, host Node) Type {
	original := t
	if addUndefined {
		t = getOptionalType(t)
	}
	return t
}
`
		dst := `package main

func evaluateType(t Type, host Node) Type {
	original := t
	if addUndefined {
		t = getOptionalType(t, !isParameter(host))
	}
	if containsNonMissingUndefinedType(t) {
		return undefined
	}
	return t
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

		// 1. Enclosing Context: evaluateType declaration
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"func evaluateType(t Type, host Node) Type",
			"func evaluateType(t Type, host Node) Type",
		)

		// 2. Surrounding Sequence: original := t and return t
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"original := t",
			"original := t",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"return t",
			"return t",
		)

		// 3. Target: getOptionalType call
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"getOptionalType(t)",
			"getOptionalType(t, !isParameter(host))",
			"call_expression",
		)

		// 4. Newly introduced call containsNonMissingUndefinedType must be unmapped in src
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), mr.Mappings.Dst(),
			"containsNonMissingUndefinedType(t)",
		)
	})

	t.Run("FullEngine_RustMacroEvolution", func(t *testing.T) {
		src := `use regex::Regex;
fn configure(opt: &Opt) {
    let commit_regex = Regex::new(&opt.commit_regex).unwrap_or_else(|_| {
        eprintln!(
            "Invalid commit-regex: {}. \
             The value must be a valid Rust regular expression. \
             See https://docs.rs/regex.",
            opt.commit_regex
        );
        process::exit(1);
    });
    println!("Ready: {:?}", commit_regex);
}
`
		dst := `use regex::Regex;
fn configure(opt: &Opt) {
    let commit_regex = Regex::new(&opt.commit_regex).unwrap_or_else(|_| {
        fatal(format!(
            "Invalid commit-regex: {}. \
             The value must be a valid Rust regular expression. \
             See https://docs.rs/regex.",
            opt.commit_regex
        ));
    });
    println!("Ready: {:?}", commit_regex);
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
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing Context: configure declaration and let commit_regex declaration
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn configure(opt: &Opt)",
			"fn configure(opt: &Opt)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"let commit_regex = Regex::new(&opt.commit_regex)",
			"let commit_regex = Regex::new(&opt.commit_regex)",
		)

		// 2. Surrounding Sequence: succeeding println! statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"println!(\"Ready: {:?}\", commit_regex);",
			"println!(\"Ready: {:?}\", commit_regex);",
		)

		// 3. Stationary Operands: multi-line format string maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"\"Invalid commit-regex: {}.",
			"\"Invalid commit-regex: {}.",
		)

		// 4. Deleted statement: process::exit(1) in src must be unmapped
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"process::exit(1);",
		)
	})

	t.Run("FullEngine_C_PrintfEvolution", func(t *testing.T) {
		src := `#include <stdio.h>
#include <stdlib.h>

void validate(const char *pattern) {
    if (!is_valid(pattern)) {
        printf("Invalid commit-regex: %s. Must be valid regex.\n", pattern);
        exit(1);
    }
    printf("Ready: %s\n", pattern);
}
`
		dst := `#include <stdio.h>
#include <stdlib.h>

void validate(const char *pattern) {
    if (!is_valid(pattern)) {
        fatal(format_error("Invalid commit-regex: %s. Must be valid regex.\n", pattern));
    }
    printf("Ready: %s\n", pattern);
}
`

		srcAST, err := treesitter.Parse([]byte(src), "test.c")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.c")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing Context: validate function definition maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"void validate(const char *pattern)",
			"void validate(const char *pattern)",
		)

		// 2. Surrounding Sequence: succeeding printf("Ready:...") call maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"printf(\"Ready: %s\\n\", pattern);",
			"printf(\"Ready: %s\\n\", pattern);",
		)

		// 3. Stationary Operands: format string literal maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"\"Invalid commit-regex: %s. Must be valid regex.\\n\"",
			"\"Invalid commit-regex: %s. Must be valid regex.\\n\"",
		)

		// 4. Deleted Statement Theft Guard: exit(1) in src must be unmapped (never stolen by fatal)
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"exit(1);",
		)
	})

	t.Run("FullEngine_Zig_PrintEvolution", func(t *testing.T) {
		src := `const std = @import("std");

fn validate(pattern: []const u8) void {
    if (!isValid(pattern)) {
        std.debug.print("Invalid commit-regex: {s}. See docs.\n", .{pattern});
        std.process.exit(1);
    }
    std.debug.print("Ready: {s}\n", .{pattern});
}
`
		dst := `const std = @import("std");

fn validate(pattern: []const u8) void {
    if (!isValid(pattern)) {
        log.err(formatError("Invalid commit-regex: {s}. See docs.\n", .{pattern}));
    }
    std.debug.print("Ready: {s}\n", .{pattern});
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
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing Context: validate function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn validate(pattern: []const u8) void",
			"fn validate(pattern: []const u8) void",
		)

		// 2. Surrounding Sequence: succeeding std.debug.print statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"std.debug.print(\"Ready: {s}\\n\", .{pattern});",
			"std.debug.print(\"Ready: {s}\\n\", .{pattern});",
		)

		// 3. Stationary Operands: format string literal maps in place as context
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"\"Invalid commit-regex: {s}. See docs.\\n\"",
			"\"Invalid commit-regex: {s}. See docs.\\n\"",
		)

		// 4. Deleted Statement: exit call in src must be unmapped
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"std.process.exit(1);",
		)
	})
}

// TestTopDown_GroupedVarAndClosureMatching verifies that grouped var blocks retain
// their surviving specs across leading deletions, and shifted closures match in place
// without cross-statement dredging rejection or closure parameter list theft.
func TestTopDown_GroupedVarAndClosureMatching(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package stream

import "sync"

func run(in chan string) {
	var wg sync.WaitGroup

	var (
		errMu     sync.Mutex
		workerErr error
		readerErr error
	)
	setErr := func(err error) {
		errMu.Lock()
		if readerErr == nil {
			readerErr = err
		}
		errMu.Unlock()
	}
	getErr := func() error {
		errMu.Lock()
		defer errMu.Unlock()
		return readerErr
	}
	failReader := func(err error) {
		setErr(err)
		cancel()
	}

	defer func() {
		cancel()
		wg.Wait()
	}()
	_ = in
}
`)

		newSrc := []byte(`package stream

import "sync"

func run(in chan string) {
	var wg sync.WaitGroup

	var (
		workerErr error
		readerErr error
	)
	failReader := func(err error) {
		readerErr = err
		cancel()
	}

	defer func() {
		cancel()
		wg.Wait()
	}()
	_ = in
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "stream_old.go")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "stream_new.go")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing Context: run function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func run(in chan string)",
			"func run(in chan string)",
		)

		// 2. Surrounding Sequence: preceding wg declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"var wg sync.WaitGroup",
			"var wg sync.WaitGroup",
		)

		// 3. Target & Containers: grouped var_declaration and surviving specs (workerErr, readerErr)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"workerErr error",
			"workerErr error",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"readerErr error",
			"readerErr error",
		)
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(),
			"errMu     sync.Mutex",
		)

		// 4. Target Closure: failReader closure matches in place across deleted sibling closures
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"failReader := func(err error)",
			"failReader := func(err error)",
		)

		// 5. Stationary Operands: cancel() inside failReader maps in place
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "cancel()", Occurrence: 1},
			testutil.TextQuery{Text: "cancel()", Occurrence: 1},
		)
	})
}

func TestEvolvingIfStatementWithDrift_Case89(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package stream

func runPipeline() error {
	// Upstream deletions to create line drift (> 10 lines)
	step1()
	step2()
	step3()
	step4()
	step5()
	step6()
	step7()
	step8()
	step9()
	step10()
	step11()

	if flusherErr != nil && !isBrokenPipe(flusherErr) {
		return flusherErr
	}
	if rErr := getReaderErr(); rErr != nil && !isBrokenPipe(rErr) && !isCanceled(rErr) {
		return rErr
	}
	return nil
}
`)

		newSrc := []byte(`package stream

func runPipeline() error {
	if flusherErr != nil && !isBrokenPipe(flusherErr) {
		return flusherErr
	}
	var rErr error
	if p := readerErr.Load(); p != nil {
		rErr = *p
	}
	if rErr != nil && !isBrokenPipe(rErr) && !isCanceled(rErr) && !isDeadline(rErr) {
		return rErr
	}
	return nil
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "stream_old.go")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "stream_new.go")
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

		// 1. Enclosing Context: runPipeline function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func runPipeline() error",
			"func runPipeline() error",
		)

		// 2. Surrounding Sequence: flusherErr if_statement maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"if flusherErr != nil && !isBrokenPipe(flusherErr)",
			"if flusherErr != nil && !isBrokenPipe(flusherErr)",
		)

		// 3. Target Construct: Evolving if_statement (with rErr) maps in place to the new rErr check
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"if rErr := getReaderErr(); rErr != nil && !isBrokenPipe(rErr) && !isCanceled(rErr)",
			"if rErr != nil && !isBrokenPipe(rErr) && !isCanceled(rErr) && !isDeadline(rErr)",
			"if_statement",
		)

		// 4. Initializer short_var_declaration must NOT map to rErr = *p inside the intermediate if
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(),
			"rErr := getReaderErr()",
		)

		// 5. Stationary Operands: return rErr inside body block maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"return rErr",
			"return rErr",
		)
	})
}

func TestEvolvingAssignmentStatementWithDrift_Case90(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package engine

func ContestContainers(currentT1, t2 *ASTNode, m *Mapping) {
	precedingInit()

	currCommon, _, _ := commonMappedDescendants(currentT1, t2, m.Src())
	currDice := m.DiceSrc(currentT1, t2)
	currAffinity := max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))

	succeedingDone(currCommon, currDice, currAffinity)
}
`)

		newSrc := []byte(`package engine

func ContestContainers(currentT1, t2 *ASTNode, m *Mapping) {
	precedingInit()

	// Five inserted lines are enough to push drift past the 10-line dredging threshold.
	insertedLine01 := 1
	insertedLine02 := 2
	insertedLine03 := 3
	insertedLine04 := 4
	insertedLine05 := 5
	_ = insertedLine01
	_ = insertedLine02
	_ = insertedLine03
	_ = insertedLine04
	_ = insertedLine05

	var currCommon int
	var currDice float64
	var currAffinity float64

	currCommon, _, _ = commonMappedDescendants(currentT1, t2, m.Src())
	currDice = m.DiceSrc(currentT1, t2)
	currAffinity = max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))

	succeedingDone(currCommon, currDice, currAffinity)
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

		// 1. Enclosing Context: ContestContainers function maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func ContestContainers",
			"func ContestContainers",
		)

		// 2. Surrounding Sequence: precedingInit and succeedingDone map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"precedingInit()",
			"precedingInit()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"succeedingDone(currCommon, currDice, currAffinity)",
			"succeedingDone(currCommon, currDice, currAffinity)",
		)

		// 3. Target Statements: all 3 short_var_declarations map to assignment_statements
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"currCommon, _, _ := commonMappedDescendants",
			"currCommon, _, _ = commonMappedDescendants",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"currDice := m.DiceSrc(currentT1, t2)",
			"currDice = m.DiceSrc(currentT1, t2)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"currAffinity := max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))",
			"currAffinity = max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))",
		)
	})
}

// TestCrossScopeStatementDredging_Case91 verifies that an evolving statement's sub-expression
// won't dredge matching subtrees out of a completely different function scope.
func TestCrossScopeStatementDredging_Case91(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package comments

func TestDiffCommentsGlobal() {
	setupFixture()
	if act.Type == actions.Update && strings.Contains(act.Node.Type, "identifier") {
		recordAction()
	}
	teardownFixture()
}

func fillerStatement01() { noop() }
func fillerStatement02() { noop() }
func fillerStatement03() { noop() }
func fillerStatement04() { noop() }
func fillerStatement05() { noop() }
func fillerStatement06() { noop() }
func fillerStatement07() { noop() }
func fillerStatement08() { noop() }
func fillerStatement09() { noop() }
func fillerStatement10() { noop() }

func TestDiffCommentsAnchorFirst() {
	setupAnchor()
	if act.Type == actions.Update && act.Node != nil && act.Node.Label == "// doB()" {
		recordAnchor()
	}
	teardownAnchor()
}
`)

		newSrc := []byte(`package comments

func TestDiffCommentsGlobal() {
	setupFixture()
	if ((act.Type == actions.Update && act.Node != nil) && act.Node.StartRow == 100) && strings.Contains(act.Node.Type, "identifier") {
		recordAction()
	}
	teardownFixture()
}

func fillerStatement01() { noop() }
func fillerStatement02() { noop() }
func fillerStatement03() { noop() }
func fillerStatement04() { noop() }
func fillerStatement05() { noop() }
func fillerStatement06() { noop() }
func fillerStatement07() { noop() }
func fillerStatement08() { noop() }
func fillerStatement09() { noop() }
func fillerStatement10() { noop() }

func TestDiffCommentsAnchorFirst() {
	setupAnchor()
	if act.Type == actions.Update && act.Node != nil && act.Node.StartRow == 100 {
		recordAnchor()
	}
	teardownAnchor()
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

		// Both functions should map in place as enclosing context.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func TestDiffCommentsGlobal()",
			"func TestDiffCommentsGlobal()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func TestDiffCommentsAnchorFirst()",
			"func TestDiffCommentsAnchorFirst()",
		)

		// Fixture setup and teardown calls around the target statements shouldn't move.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setupFixture()",
			"setupFixture()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardownFixture()",
			"teardownFixture()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setupAnchor()",
			"setupAnchor()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardownAnchor()",
			"teardownAnchor()",
		)

		// The unchanged condition inside TestDiffCommentsGlobal should map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"strings.Contains(act.Node.Type, \"identifier\")",
			"strings.Contains(act.Node.Type, \"identifier\")",
		)
	})
}

func TestAttributeUnnestingAndInnerOuterEquivalence(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`#[cfg(test)]
pub mod test_utils {
    use std::fs::File;

    pub fn make_options() -> bool {
        true
    }

    #[allow(dead_code)]
    pub fn make_config() -> bool {
        true
    }
}

#[cfg(test)]
mod tests {
    pub fn run_test() {}
}
`)

		newSrc := []byte(`#![cfg(test)]

use std::fs::File;

pub fn make_options() -> bool {
    true
}

#[allow(dead_code)]
pub fn make_config() -> bool {
    true
}

#[cfg(test)]
mod tests {
    pub fn run_test() {}
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.rs")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.rs")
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

		// 1. Target 1: Outer attribute #[cfg(test)] at line 1 must map to inner attribute #![cfg(test)] at line 1.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "#[cfg(test)]", Occurrence: 1},
			testutil.TextQuery{Text: "#![cfg(test)]", Occurrence: 1},
		)

		// 2. Target 2: #[allow(dead_code)] on make_config must map to #[allow(dead_code)] in place (NOT deleted or cross-matched).
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"#[allow(dead_code)]",
			"#[allow(dead_code)]",
		)

		// 3. Sibling Scope: tests mod #[cfg(test)] must remain mapped to tests mod #[cfg(test)] without cross-scope theft.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "#[cfg(test)]", Occurrence: 2},
			testutil.TextQuery{Text: "#[cfg(test)]", Occurrence: 1},
		)

		// 4. Surrounding Sequence & Stationary Functions: make_options, make_config, and tests mod map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"pub fn make_options() -> bool",
			"pub fn make_options() -> bool",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"pub fn make_config() -> bool",
			"pub fn make_config() -> bool",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"mod tests",
			"mod tests",
		)
	})

	t.Run("JavaFullEngine", func(t *testing.T) {
		r := rules.Get("java")
		if r == nil {
			t.Fatal("java rules not found")
		}

		oldSrc := []byte(`class Service {
    @Deprecated
    class Worker {
        public void execute() {}

        @SuppressWarnings("rawtypes")
        public boolean isBusy() {
            return false;
        }
    }

    @Deprecated
    class TaskManager {
        public void process() {}
    }
}
`)

		newSrc := []byte(`@Deprecated(since = "1.2")
class Worker {
    public void execute() {}

    @SuppressWarnings("rawtypes")
    public boolean isBusy() {
        return false;
    }
}

@Deprecated
class TaskManager {
    public void process() {}
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.java")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.java")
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

		// 1. Target 1: Outer marker_annotation @Deprecated on inner class maps to unnested annotation @Deprecated(since = "1.2").
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "@Deprecated", Occurrence: 1},
			testutil.TextQuery{Text: "@Deprecated(since = \"1.2\")", Occurrence: 1},
		)

		// 2. Target 2: @SuppressWarnings on isBusy stays mapped in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"@SuppressWarnings(\"rawtypes\")",
			"@SuppressWarnings(\"rawtypes\")",
		)

		// 3. Sibling Scope: TaskManager's @Deprecated shouldn't get stolen across scopes.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "@Deprecated", Occurrence: 2},
			testutil.TextQuery{Text: "@Deprecated", Occurrence: 2},
		)

		// 4. Surrounding Sequence & Stationary Declarations: Worker, TaskManager, execute, and isBusy map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"class Worker",
			"class Worker",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"public void execute()",
			"public void execute()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"public boolean isBusy()",
			"public boolean isBusy()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"class TaskManager",
			"class TaskManager",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"public void process()",
			"public void process()",
		)
	})
}

func TestTopDown_ChainedMethodCalleeCompatibility(t *testing.T) {
	t.Run("FullEngine_Rust", func(t *testing.T) {
		src := `fn configure_app() {
    let mut flags = 0;
    let app = App::new()
        .arg(
            Arg::new("highlight-line")
                .long("highlight-line")
                .short('H')
                .takes_value(true)
        );
    finalize(flags);
}
`
		dst := `fn configure_app() {
    let mut flags = 0;
    let app = App::new()
        .arg(
            Arg::new("nonprintable-notation")
                .long("nonprintable-notation")
                .hide_default_value(true)
        )
        .arg(
            Arg::new("highlight-line")
                .long("highlight-line")
                .short('H')
        );
    finalize(flags);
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
			t.Fatalf("src has parse errors: count=%d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst has parse errors: count=%d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing Context: configure_app declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"fn configure_app()",
			"fn configure_app()",
		)

		// 2. Surrounding Sequence: let mut flags = 0 and finalize(flags) map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"let mut flags = 0;",
			"let mut flags = 0;",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"finalize(flags)",
			"finalize(flags)",
		)

		// 3. Target & Containers: stationary Arg::new("highlight-line") chain maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			`Arg::new("highlight-line")`,
			`Arg::new("highlight-line")`,
		)

		// 4. Deleted tail call takes_value(true) must be unmapped in src
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"takes_value(true)",
		)

		// 5. Newly inserted hide_default_value(true) must be unmapped in dst
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), mr.Mappings.Dst(),
			"hide_default_value(true)",
		)

		// 6. Argument literal 'true' must not be stolen across mismatched callees.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			testutil.TextQuery{Text: "true", Type: "boolean_literal", Occurrence: 1},
			testutil.TextQuery{Text: "true", Type: "boolean_literal", Occurrence: 1},
		)
	})

	t.Run("FullEngine_Go", func(t *testing.T) {
		src := `package main

func configureApp() {
	flags := 0
	app := NewApp().
		Arg(
			NewArg("highlight-line").
				Long("highlight-line").
				Short('H').
				TakesValue(true),
		)
	finalize(flags)
	_ = app
}
`
		dst := `package main

func configureApp() {
	flags := 0
	app := NewApp().
		Arg(
			NewArg("nonprintable-notation").
				Long("nonprintable-notation").
				HideDefaultValue(true),
		).
		Arg(
			NewArg("highlight-line").
				Long("highlight-line").
				Short('H'),
		)
	finalize(flags)
	_ = app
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

		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src has parse errors: count=%d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst has parse errors: count=%d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing Context: configureApp declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"func configureApp()",
			"func configureApp()",
		)

		// 2. Surrounding Sequence: flags := 0 and finalize(flags) map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"flags := 0",
			"flags := 0",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"finalize(flags)",
			"finalize(flags)",
		)

		// 3. Target & Containers: stationary NewArg("highlight-line") chain maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			`NewArg("highlight-line")`,
			`NewArg("highlight-line")`,
		)

		// 4. Deleted tail call TakesValue(true) must be unmapped in src
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"TakesValue(true)",
		)

		// 5. Newly inserted HideDefaultValue(true) must be unmapped in dst
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), mr.Mappings.Dst(),
			"HideDefaultValue(true)",
		)

		// 6. Argument literal 'true' must not be stolen across mismatched callees.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			testutil.TextQuery{Text: "true", Type: "true", Occurrence: 1},
			testutil.TextQuery{Text: "true", Type: "true", Occurrence: 1},
		)
	})

	t.Run("FullEngine_Java", func(t *testing.T) {
		src := `class AppConfig {
    void configureApp() {
        int flags = 0;
        App app = App.builder()
            .addArg(
                Arg.builder("highlight-line")
                    .longName("highlight-line")
                    .shortCode('H')
                    .takesValue(true)
            );
        finalize(flags);
    }
}
`
		dst := `class AppConfig {
    void configureApp() {
        int flags = 0;
        App app = App.builder()
            .addArg(
                Arg.builder("nonprintable-notation")
                    .longName("nonprintable-notation")
                    .hideDefaultValue(true)
            )
            .addArg(
                Arg.builder("highlight-line")
                    .longName("highlight-line")
                    .shortCode('H')
            );
        finalize(flags);
    }
}
`
		srcAST, err := treesitter.Parse([]byte(src), "test.java")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "test.java")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}

		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src has parse errors: count=%d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst has parse errors: count=%d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// 1. Enclosing function maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"void configureApp()",
			"void configureApp()",
		)

		// 2. Preceding and succeeding statements stay locked in place.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"int flags = 0;",
			"int flags = 0;",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"finalize(flags)",
			"finalize(flags)",
		)

		// 3. Unchanged middle methods (.shortCode) still map across both trees.
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			"shortCode('H')",
			"shortCode('H')",
		)

		// 4. Deleted tail call stays unmapped in old tree.
		testutil.AssertUnmappedText(t, srcAST, []byte(src), mr.Mappings.Src(),
			"takesValue(true)",
		)

		// 5. Newly inserted tail call stays unmapped in new tree.
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), mr.Mappings.Dst(),
			"hideDefaultValue(true)",
		)

		// 6. Argument literal 'true' must not be stolen across mismatched callees.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
			testutil.TextQuery{Text: "true", Type: "true", Occurrence: 1},
			testutil.TextQuery{Text: "true", Type: "true", Occurrence: 1},
		)
	})
}

func TestTopDown_FieldConcordanceTieBreaking_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`def configure_session():
    setup_logger()
    options = {
        (a + b): (c + d),
    }
    teardown_logger(options)
`)
		newSrc := []byte(`def configure_session():
    setup_logger()
    options = {
        (c + d): (a + b),
    }
    teardown_logger(options)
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
			"def configure_session():",
			"def configure_session():",
		)

		// 2. Surrounding sequence (setup_logger, teardown_logger) maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setup_logger()",
			"setup_logger()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardown_logger(options)",
			"teardown_logger(options)",
		)

		// 3. Locate pair container and key/value expressions:
		// The pair container must map in place so the colon stays stationary trivia.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"(a + b): (c + d)",
			"(c + d): (a + b)",
			"pair",
		)

		// 4. Conflicting slots: key (a + b) must not match value (a + b) across the colon.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "(a + b)", Occurrence: 1},
			testutil.TextQuery{Text: "(a + b)", Occurrence: 1},
		)
	})
}

func TestTopDown_CrossStatementDredging_FieldMutualExclusion_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package main

func computeMetrics() {
	setupMetrics()
	leftTarget := 100
	unrelated := 200
	rightExpr := leftTarget + 5
	teardownMetrics(unrelated, rightExpr)
}
`)
		newSrc := []byte(`package main

func computeMetrics() {
	setupMetrics()
	discarded := 999
	unrelated := 200
	rightExpr := 500 + leftTarget
	teardownMetrics(unrelated, rightExpr)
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

		// 1. Enclosing function maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func computeMetrics()",
			"func computeMetrics()",
		)

		// 2. Surrounding sequence (setupMetrics, teardownMetrics) maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setupMetrics()",
			"setupMetrics()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardownMetrics(unrelated, rightExpr)",
			"teardownMetrics(unrelated, rightExpr)",
		)

		// 3. Middle statement unrelated := 200 maps in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"unrelated := 200",
			"unrelated := 200",
		)

		// 4. Locate leftTarget in old statement 1 (LHS target) and leftTarget in new statement 3 (RHS operand).
		// An LHS target variable in statement 1 shouldn't dredge into an RHS operand in another statement.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "leftTarget", Type: "identifier", Occurrence: 1},
			testutil.TextQuery{Text: "leftTarget", Type: "identifier", Occurrence: 1},
		)

		// 5. Commutative operand leftTarget in statement 3 should map to dstRhsLeftTarget.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "leftTarget", Type: "identifier", Occurrence: 2},
			testutil.TextQuery{Text: "leftTarget", Type: "identifier", Occurrence: 1},
		)
	})
}

func TestTopDown_ClosureAndSiblingDriftMonotonicity(t *testing.T) {
	assertZeroParseErrors := func(t *testing.T, ast *treesitter.ASTNode, label string) {
		t.Helper()
		if ast.HasError || ast.ParseErrorCount > 0 {
			t.Fatalf("%s has syntax errors: count=%d", label, ast.ParseErrorCount)
		}
	}

	t.Run("FullEngine_ClosureDeletion_SiblingCompositeLiterals", func(t *testing.T) {
		oldSrc := []byte(`package main

func runSuite(t *testing.T) {
	setupSuite()
	t.Run("subtest", func(t *testing.T) {
		t.Skip("skipping")
		assertPairs(
			Item{A: "x", B: "old", C: 1},
			Item{A: "x", B: "old", C: 1},
		)
	})
	teardownSuite()
}
`)
		newSrc := []byte(`package main

func runSuite(t *testing.T) {
	setupSuite()
	t.Run("subtest", func(t *testing.T) {
		assertPairs(
			Item{A: "x", B: "new", C: 1},
			Item{A: "x", B: "new", C: 1},
		)
	})
	teardownSuite()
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
		assertZeroParseErrors(t, srcAST, "srcAST")
		assertZeroParseErrors(t, dstAST, "dstAST")

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context: outer declaration and closure call map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func runSuite(t *testing.T)",
			"func runSuite(t *testing.T)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			`t.Run("subtest", func(t *testing.T)`,
			`t.Run("subtest", func(t *testing.T)`,
		)

		// 2. Surrounding sequence: setupSuite and teardownSuite stay mapped in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setupSuite()",
			"setupSuite()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardownSuite()",
			"teardownSuite()",
		)

		// 3. Deleted statement stays unmapped.
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(),
			`t.Skip("skipping")`,
		)

		// 4. Target & containers: identical sibling composite literals map monotonically (1->1, 2->2).
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `Item{A: "x", B: "old", C: 1}`, Occurrence: 1},
			testutil.TextQuery{Text: `Item{A: "x", B: "new", C: 1}`, Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `Item{A: "x", B: "old", C: 1}`, Occurrence: 2},
			testutil.TextQuery{Text: `Item{A: "x", B: "new", C: 1}`, Occurrence: 2},
		)

		// 5. Stationary operands: identical inner keyed elements map monotonically without crossing.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 1},
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 2},
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 2},
		)
	})

	t.Run("FullEngine_CallArgumentDeletion_SiblingCompositeLiterals", func(t *testing.T) {
		oldSrc := []byte(`package main

func verifyItems() {
	setup()
	call(
		del(),
		Item{A: "x", B: "old", C: 1},
		Item{A: "x", B: "old", C: 1},
	)
	teardown()
}
`)
		newSrc := []byte(`package main

func verifyItems() {
	setup()
	call(
		Item{A: "x", B: "new", C: 1},
		Item{A: "x", B: "new", C: 1},
	)
	teardown()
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
		assertZeroParseErrors(t, srcAST, "srcAST")
		assertZeroParseErrors(t, dstAST, "dstAST")

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context & surrounding statements map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func verifyItems()",
			"func verifyItems()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setup()",
			"setup()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardown()",
			"teardown()",
		)

		// 2. Deleted argument stays unmapped.
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), "del()")

		// 3. Target & stationary operands preserve monotonic order (1->1, 2->2).
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `Item{A: "x", B: "old", C: 1}`, Occurrence: 1},
			testutil.TextQuery{Text: `Item{A: "x", B: "new", C: 1}`, Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `Item{A: "x", B: "old", C: 1}`, Occurrence: 2},
			testutil.TextQuery{Text: `Item{A: "x", B: "new", C: 1}`, Occurrence: 2},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 1},
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 2},
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 2},
		)
	})

	t.Run("FullEngine_BlockStatementDeletion_SiblingCalls", func(t *testing.T) {
		oldSrc := []byte(`package main

func processAll() {
	setup()
	del()
	foo(Item{A: "x", B: "old", C: 1})
	foo(Item{A: "x", B: "old", C: 1})
	teardown()
}
`)
		newSrc := []byte(`package main

func processAll() {
	setup()
	foo(Item{A: "x", B: "new", C: 1})
	foo(Item{A: "x", B: "new", C: 1})
	teardown()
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
		assertZeroParseErrors(t, srcAST, "srcAST")
		assertZeroParseErrors(t, dstAST, "dstAST")

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// 1. Enclosing context & surrounding statements map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func processAll()",
			"func processAll()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"setup()",
			"setup()",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"teardown()",
			"teardown()",
		)

		// 2. Deleted statement stays unmapped.
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), "del()")

		// 3. Target statements & stationary operands preserve monotonic order (1->1, 2->2).
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `foo(Item{A: "x", B: "old", C: 1})`, Occurrence: 1},
			testutil.TextQuery{Text: `foo(Item{A: "x", B: "new", C: 1})`, Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `foo(Item{A: "x", B: "old", C: 1})`, Occurrence: 2},
			testutil.TextQuery{Text: `foo(Item{A: "x", B: "new", C: 1})`, Occurrence: 2},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 1},
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 2},
			testutil.TextQuery{Text: `A: "x"`, Occurrence: 2},
		)
	})
}

func TestTopDown_InPlaceRenamedClosureWithExtractedSameNamedHelper_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package postprocess

func isHollowBlockMove(src, dst *ASTNode, r *Rules) bool {
	if src.Parent == nil || dst.Parent == nil {
		return false
	}

	isStmtOrDecl := func(n *ASTNode) bool {
		if n == nil {
			return false
		}
		if r != nil {
			return r.IsStatement(n.Type) || r.IsDeclaration(n.Type)
		}
		return rulesIsStatement(n.Type) || rulesIsDeclaration(n.Type)
	}

	if !isStmtOrDecl(src.Parent) && !isStmtOrDecl(dst.Parent) {
		return false
	}
	return true
}

func collapseNearAtomicContainers(srcRoot *ASTNode, r *Rules) bool {
	if srcRoot == nil {
		return false
	}

	isStmtOrDecl := func(n *ASTNode, r *Rules) bool {
		if n == nil {
			return false
		}
		if r != nil {
			return r.IsStatement(n.Type) || r.IsDeclaration(n.Type)
		}
		return rulesIsStatement(n.Type) || rulesIsDeclaration(n.Type)
	}

	return isStmtOrDecl(srcRoot, r)
}
`)
		newSrc := []byte(`package postprocess

func isStmtOrDecl(n *ASTNode, r *Rules) bool {
	if n == nil {
		return false
	}
	if r != nil {
		return r.IsStatement(n.Type) || r.IsDeclaration(n.Type)
	}
	return rulesIsStatement(n.Type) || rulesIsDeclaration(n.Type)
}

func isHollowBlockMove(src, dst *ASTNode, r *Rules) bool {
	if src.Parent == nil || dst.Parent == nil {
		return false
	}

	isClosure := func(n *ASTNode) bool {
		if n == nil {
			return false
		}
		if r != nil {
			return r.IsClosure(n.Type)
		}
		return rulesIsClosure(n.Type)
	}

	if !isStmtOrDecl(src.Parent, r) && !isStmtOrDecl(dst.Parent, r) && !isClosure(src.Parent) && !isClosure(dst.Parent) {
		return false
	}
	return true
}

func collapseNearAtomicContainers(srcRoot *ASTNode, r *Rules) bool {
	if srcRoot == nil {
		return false
	}

	return isStmtOrDecl(srcRoot, r)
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

		// 1. Key enclosing declarations map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func isHollowBlockMove(src, dst *ASTNode, r *Rules) bool",
			"func isHollowBlockMove(src, dst *ASTNode, r *Rules) bool",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func collapseNearAtomicContainers(srcRoot *ASTNode, r *Rules) bool",
			"func collapseNearAtomicContainers(srcRoot *ASTNode, r *Rules) bool",
		)

		// 2. Identical `if n == nil { return false }` inside the renamed in-place closure
		// (occurrence 1 in old -> occurrence 1 with 2-tab indent in new) must match in place, never stolen by top-level isStmtOrDecl.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "if n == nil {\n\t\t\treturn false\n\t\t}", Type: "if_statement", Occurrence: 1},
			testutil.TextQuery{Text: "if n == nil {\n\t\t\treturn false\n\t\t}", Type: "if_statement", Occurrence: 1},
		)

		// 3. The `if r != nil` condition inside the renamed in-place closure
		// must also pair in place rather than being stolen by top-level isStmtOrDecl.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "r != nil", Type: "binary_expression", Occurrence: 1},
			testutil.TextQuery{Text: "r != nil", Type: "binary_expression", Occurrence: 2},
		)

		// 4. The extracted closure from collapseNearAtomicContainers (occurrence 2 in old)
		// should supply top-level func isStmtOrDecl (1-tab indent in new), not isHollowBlockMove's closure.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "if n == nil {\n\t\t\treturn false\n\t\t}", Type: "if_statement", Occurrence: 2},
			testutil.TextQuery{Text: "if n == nil {\n\t\treturn false\n\t}", Type: "if_statement", Occurrence: 1},
		)
	})
}

func TestTopDown_TypeScriptInPlaceRenamedClosureWithExtractedHelper_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`function isHollowBlockMove(src: ASTNode, dst: ASTNode, r: Rules | null): boolean {
	if (src.parent === null || dst.parent === null) {
		return false;
	}

	const isStmtOrDecl = (n: ASTNode | null): boolean => {
		if (n === null) {
			return false;
		}
		if (r !== null) {
			return r.isStatement(n.type) || r.isDeclaration(n.type);
		}
		return rulesIsStatement(n.type) || rulesIsDeclaration(n.type);
	};

	if (!isStmtOrDecl(src.parent) && !isStmtOrDecl(dst.parent)) {
		return false;
	}
	return true;
}

function collapseNearAtomicContainers(srcRoot: ASTNode | null, r: Rules | null): boolean {
	if (srcRoot === null) {
		return false;
	}

	const isStmtOrDecl = (n: ASTNode | null, r: Rules | null): boolean => {
		if (n === null) {
			return false;
		}
		if (r !== null) {
			return r.isStatement(n.type) || r.isDeclaration(n.type);
		}
		return rulesIsStatement(n.type) || rulesIsDeclaration(n.type);
	};

	return isStmtOrDecl(srcRoot, r);
}
`)
		newSrc := []byte(`function isStmtOrDecl(n: ASTNode | null, r: Rules | null): boolean {
	if (n === null) {
		return false;
	}
	if (r !== null) {
		return r.isStatement(n.type) || r.isDeclaration(n.type);
	}
	return rulesIsStatement(n.type) || rulesIsDeclaration(n.type);
}

function isHollowBlockMove(src: ASTNode, dst: ASTNode, r: Rules | null): boolean {
	if (src.parent === null || dst.parent === null) {
		return false;
	}

	const isClosure = (n: ASTNode | null): boolean => {
		if (n === null) {
			return false;
		}
		if (r !== null) {
			return r.isClosure(n.type);
		}
		return rulesIsClosure(n.type);
	};

	if (!isStmtOrDecl(src.parent, r) && !isStmtOrDecl(dst.parent, r) && !isClosure(src.parent) && !isClosure(dst.parent)) {
		return false;
	}
	return true;
}

function collapseNearAtomicContainers(srcRoot: ASTNode | null, r: Rules | null): boolean {
	if (srcRoot === null) {
		return false;
	}

	return isStmtOrDecl(srcRoot, r);
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "old.ts")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.ts")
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

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"function isHollowBlockMove(src: ASTNode, dst: ASTNode, r: Rules | null): boolean",
			"function isHollowBlockMove(src: ASTNode, dst: ASTNode, r: Rules | null): boolean",
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "if (n === null) {\n\t\t\treturn false;\n\t\t}", Type: "if_statement", Occurrence: 1},
			testutil.TextQuery{Text: "if (n === null) {\n\t\t\treturn false;\n\t\t}", Type: "if_statement", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "r !== null", Type: "binary_expression", Occurrence: 1},
			testutil.TextQuery{Text: "r !== null", Type: "binary_expression", Occurrence: 2},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "if (n === null) {\n\t\t\treturn false;\n\t\t}", Type: "if_statement", Occurrence: 2},
			testutil.TextQuery{Text: "if (n === null) {\n\t\treturn false;\n\t}", Type: "if_statement", Occurrence: 1},
		)
	})
}

func TestTopDown_AssignToShortVarWithSiblingClosure_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package engine

func recoverTransparentWrappers(t1, t2 *ASTNode, m *Mapping, r *Rules) {
	if t1 == nil || t2 == nil || m == nil {
		return
	}
	uc1 := unmatchedChildren(t1, m.Has)
	uc2 := unmatchedChildren(t2, m.HasDst)
	if len(uc1) == 0 || len(uc2) == 0 {
		return
	}

	for _, u1 := range uc1 {
		if m.Has(u1) {
			continue
		}
		w1 := unwrapTransparentWrapper(u1, r)
		var bestW2 *ASTNode
		bestScore := 0.0

		for _, u2 := range uc2 {
			if m.HasDst(u2) {
				continue
			}
			w2 := unwrapTransparentWrapper(u2, r)
			if !TypesMatch(w1.Type, w2.Type, r) {
				continue
			}

			sim := substantiveLeafSimilarity(w1, w2, r)
			var dice float64
			if m != nil {
				dice = m.DiceSrc(w1, w2)
			}

			if sim > 0 || dice > 0 {
				score := sim + dice
				if score > bestScore {
					bestScore = score
					bestW2 = w2
				}
			}
		}

		if bestW2 != nil {
			m.Add(w1, bestW2)
		}
	}
}
`)
		newSrc := []byte(`package engine

func recoverTransparentWrappers(t1, t2 *ASTNode, m *Mapping, r *Rules) {
	if t1 == nil || t2 == nil || m == nil {
		return
	}
	uc1 := unmatchedChildren(t1, m.Has)
	uc2 := unmatchedChildren(t2, m.HasDst)
	if len(uc1) == 0 || len(uc2) == 0 {
		return
	}

	for _, u1 := range uc1 {
		if m.Has(u1) {
			continue
		}
		w1 := unwrapTransparentWrapper(u1, r)
		var bestW2 *ASTNode
		bestScore := 0.0

		for _, u2 := range uc2 {
			if m.HasDst(u2) {
				continue
			}
			w2 := unwrapTransparentWrapper(u2, r)
			if !TypesMatch(w1.Type, w2.Type, r) {
				continue
			}
			if hasCrossSideOperatorMismatch(w1, w2, m, r) {
				continue
			}

			sim := substantiveLeafSimilarity(w1, w2, r)
			dice := m.DiceSrc(w1, w2)
			if dice == 0 {
				if !isBlockLikeContainer(t1) &&
					slicesContainsFunc(u2.Descendants(), func(d2 *ASTNode) bool {
						src := m.Dst()[d2]
						return src != nil && t1.Contains(src) && !u1.Contains(src) && src != u1
					}) {
					continue
				}
				if !isBlockLikeContainer(t2) &&
					slicesContainsFunc(u1.Descendants(), func(d1 *ASTNode) bool {
						dst := m.Src()[d1]
						return dst != nil && t2.Contains(dst) && !u2.Contains(dst) && dst != u2
					}) {
					continue
				}
				if sim < 0.25 {
					continue
				}
				op1 := getOperatorNode(w1, r)
				op2 := getOperatorNode(w2, r)
				if op1 != nil && op2 != nil && op1.Label != op2.Label && sim < 0.50 {
					continue
				}
			}

			score := sim + dice
			if score > bestScore {
				bestScore = score
				bestW2 = w2
			}
		}

		if bestW2 != nil {
			m.Add(w1, bestW2)
		}
	}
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

		// 1. Key enclosing anchors map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func recoverTransparentWrappers",
			"func recoverTransparentWrappers",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"sim := substantiveLeafSimilarity(w1, w2, r)",
			"sim := substantiveLeafSimilarity(w1, w2, r)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"score := sim + dice",
			"score := sim + dice",
		)

		// 2. Sibling closures in the for-loop shouldn't leak "m" as the block's scope name,
		// so `dice = m.DiceSrc(w1, w2)` still pairs with `dice := m.DiceSrc(w1, w2)`.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"dice = m.DiceSrc(w1, w2)",
			"dice := m.DiceSrc(w1, w2)",
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			testutil.TextQuery{Text: "m.DiceSrc(w1, w2)", Type: "call_expression", Occurrence: 1},
			testutil.TextQuery{Text: "m.DiceSrc(w1, w2)", Type: "call_expression", Occurrence: 1},
		)
	})
}

func TestTopDown_LeadingTriviaTieBreak_FullEngine(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package color

func TestSpanCursor(t *testing.T) {
	tests := []struct {
		col  int
		want Action
	}{
		// Fourth span: [25, 30) insert
		{col: 25, want: ActionInsert},
		{col: 29, want: ActionInsert},
		{col: 30, want: ActionNone},

		// Fifth span: [35, 40) move_update
		{col: 35, want: ActionMoveUpdate},
		{col: 39, want: ActionMoveUpdate},
		{col: 40, want: ActionNone},

		// Past end of all spans
		{col: 41, want: ActionNone},
		{col: 100, want: ActionNone},
	}

	for _, tt := range tests {
		got := cursor.ActionAt(tt.col)
		if got != tt.want {
			t.Errorf("ActionAt(%d) = %v, want %v", tt.col, got, tt.want)
		}
	}
}
`)
		newSrc := []byte(`package color

func TestSpanCursor(t *testing.T) {
	tests := []struct {
		col  int
		want Action
	}{
		// Fourth span: [25, 30) insert
		{col: 25, want: ActionInsert},
		{col: 29, want: ActionInsert},
		{col: 30, want: ActionNone},

		// Past end of all spans
		{col: 31, want: ActionNone},
		{col: 100, want: ActionNone},
	}

	for _, tt := range tests {
		got := cursor.ActionAt(tt.col)
		if got != tt.want {
			t.Errorf("ActionAt(%d) = %v, want %v", tt.col, got, tt.want)
		}
	}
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

		// Make sure the surrounding function and unaffected cases still map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"func TestSpanCursor",
			"func TestSpanCursor",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"{col: 30, want: ActionNone}",
			"{col: 30, want: ActionNone}",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"{col: 100, want: ActionNone}",
			"{col: 100, want: ActionNone}",
		)

		// The "// Past end of all spans" comment should break the tie so
		// {col: 41, want: ActionNone} pairs with {col: 31, want: ActionNone},
		// leaving {col: 40, want: ActionNone} deleted with the fifth span.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"{col: 41, want: ActionNone}",
			"{col: 31, want: ActionNone}",
		)
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), "{col: 40, want: ActionNone}")
	})

	t.Run("FullEngine_DelimitedRecovery", func(t *testing.T) {
		// All field values differ in the competing elements, so TopDown finds no
		// identical subtrees and recoverDelimitedSiblingSequences must break the tie.
		oldSrc := []byte(`package color

func TestSpanCursor(t *testing.T) {
	tests := []struct {
		col  int
		want Action
	}{
		// Fourth span: [25, 30) insert
		{col: 29, want: ActionInsert},
		{col: 30, want: ActionNone},

		// Fifth span: [35, 40) move_update
		{col: 35, want: ActionMoveUpdate},
		{col: 40, want: ActionDelete},

		// Past end of all spans
		{col: 41, want: ActionInsert},
		{col: 100, want: ActionNone},
	}

	for _, tt := range tests {
		_ = tt
	}
}
`)
		newSrc := []byte(`package color

func TestSpanCursor(t *testing.T) {
	tests := []struct {
		col  int
		want Action
	}{
		// Fourth span: [25, 30) insert
		{col: 29, want: ActionInsert},
		{col: 30, want: ActionNone},

		// Past end of all spans
		{col: 31, want: ActionUpdate},
		{col: 100, want: ActionNone},
	}

	for _, tt := range tests {
		_ = tt
	}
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

		part := NewLinePartition(oldSrc, newSrc)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			"{col: 41, want: ActionInsert}",
			"{col: 31, want: ActionUpdate}",
		)
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), "{col: 40, want: ActionDelete}")
	})

	t.Run("FullEngine_Zig", func(t *testing.T) {
		oldSrc := []byte(`const std = @import("std");

test "span cursor" {
    const tests = [_]Span{
        // Fourth span: [25, 30) insert
        .{ .col = 29, .want = .insert },
        .{ .col = 30, .want = .none },

        // Fifth span: [35, 40) move_update
        .{ .col = 35, .want = .move_update },
        .{ .col = 40, .want = .none },

        // Past end of all spans
        .{ .col = 41, .want = .none },
        .{ .col = 100, .want = .none },
    };

    for (tests) |tt| {
        try std.testing.expectEqual(tt.want, cursor.actionAt(tt.col));
    }
}
`)
		newSrc := []byte(`const std = @import("std");

test "span cursor" {
    const tests = [_]Span{
        // Fourth span: [25, 30) insert
        .{ .col = 29, .want = .insert },
        .{ .col = 30, .want = .none },

        // Past end of all spans
        .{ .col = 31, .want = .none },
        .{ .col = 100, .want = .none },
    };

    for (tests) |tt| {
        try std.testing.expectEqual(tt.want, cursor.actionAt(tt.col));
    }
}
`)
		srcAST, err := treesitter.Parse(oldSrc, "old.zig")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.zig")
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

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			".{ .col = 41, .want = .none }",
			".{ .col = 31, .want = .none }",
		)
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), ".{ .col = 35, .want = .move_update }")
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), ".{ .col = 40, .want = .none }")
	})

	t.Run("FullEngine_Zig_NamedFunction", func(t *testing.T) {
		oldSrc := []byte(`fn testSpanCursor() []const Span {
    const tests = [_]Span{
        // Fourth span: [25, 30) insert
        .{ .col = 29, .want = .insert },
        .{ .col = 30, .want = .none },

        // Fifth span: [35, 40) move_update
        .{ .col = 35, .want = .move_update },
        .{ .col = 40, .want = .none },

        // Past end of all spans
        .{ .col = 41, .want = .none },
        .{ .col = 100, .want = .none },
    };
    return &tests;
}
`)
		newSrc := []byte(`fn testSpanCursor() []const Span {
    const tests = [_]Span{
        // Fourth span: [25, 30) insert
        .{ .col = 29, .want = .insert },
        .{ .col = 30, .want = .none },

        // Past end of all spans
        .{ .col = 31, .want = .none },
        .{ .col = 100, .want = .none },
    };
    return &tests;
}
`)
		srcAST, err := treesitter.Parse(oldSrc, "old.zig")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "new.zig")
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

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, mr.Mappings.Src(),
			".{ .col = 41, .want = .none }",
			".{ .col = 31, .want = .none }",
		)
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), ".{ .col = 35, .want = .move_update }")
		testutil.AssertUnmappedText(t, srcAST, oldSrc, mr.Mappings.Src(), ".{ .col = 40, .want = .none }")
	})
}

func TestTopDown_CrossFunctionLocalVarTheft_FullEngine(t *testing.T) {
	t.Run("FullEngine_Rust", func(t *testing.T) {
		src := []byte(`fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    let mut found = 0;
    for i in 0..n {
        if find_item(arr, i, None, None) {
            found |= 1 << i;
        }
    }
    found
}
`)
		dst := []byte(`fn process_raw(arr: &[i32], n: usize, fast: bool) -> i32 {
    let mut found = 0;
    if fast {
        for i in 0..n {
            if find_item(arr, i, None, None) {
                found |= 1 << i;
            }
        }
        return found;
    }
    let slow = 0;
    for i in 0..n {
        if (slow & (1 << i)) != 0 && find_item(arr, i, None, None) {
            found |= 1 << i;
        }
    }
    found
}

fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    process_raw(arr, n, true)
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

		// Enclosing context and moved loop map cleanly.
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"fn process(arr: &[i32], n: usize) -> i32",
			"fn process(arr: &[i32], n: usize) -> i32",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"if n == 0 { return 0; }",
			"if n == 0 { return 0; }",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"for i in 0..n {\n        if find_item(arr, i, None, None) {\n            found |= 1 << i;\n        }\n    }",
			"for i in 0..n {\n            if find_item(arr, i, None, None) {\n                found |= 1 << i;\n            }\n        }",
		)

		// Trivial local declaration and trailing identifier must not be stolen by process_raw.
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "let mut found = 0;")
		testutil.AssertUnmappedTextQuery(t, srcAST, src, mr.Mappings.Src(), testutil.TextQuery{
			Text:       "found",
			Occurrence: 3,
		})
	})

	t.Run("FullEngine_Lua", func(t *testing.T) {
		src := []byte(`local function process(arr, n)
    if n == 0 then return 0 end
    local found = 0
    for i = 1, n do
        if findItem(arr, i, nil, nil) then
            found = found + i
        end
    end
    return found
end
`)
		dst := []byte(`local function processRaw(arr, n, fast)
    local found = 0
    if fast then
        for i = 1, n do
            if findItem(arr, i, nil, nil) then
                found = found + i
            end
        end
        return found
    end
    local slow = 0
    for i = 1, n do
        if slow > 0 and findItem(arr, i, nil, nil) then
            found = found + i
        end
    end
    return found
end

local function process(arr, n)
    if n == 0 then return 0 end
    return processRaw(arr, n, true)
end
`)
		srcAST, err := treesitter.Parse(src, "test.lua")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.lua")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		// Enclosing context and moved loop map cleanly.
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"local function process(arr, n)",
			"local function process(arr, n)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"if n == 0 then return 0 end",
			"if n == 0 then return 0 end",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"for i = 1, n do\n        if findItem(arr, i, nil, nil) then\n            found = found + i\n        end\n    end",
			"for i = 1, n do\n            if findItem(arr, i, nil, nil) then\n                found = found + i\n            end\n        end",
		)

		// Trivial local declaration must not be stolen by processRaw.
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "local found = 0")
	})

	t.Run("FullEngine_Python", func(t *testing.T) {
		src := []byte(`def process(arr, n):
    if n == 0:
        return 0
    found = 0
    for i in range(n):
        if find_item(arr, i, None, None):
            found += i
    return found
`)
		dst := []byte(`def process_raw(arr, n, fast):
    found = 0
    if fast:
        for i in range(n):
            if find_item(arr, i, None, None):
                found += i
        return found
    slow = 0
    for i in range(n):
        if slow > 0 and find_item(arr, i, None, None):
            found += i
    return found


def process(arr, n):
    if n == 0:
        return 0
    return process_raw(arr, n, True)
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

		// Enclosing context and moved loop map cleanly.
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"def process(arr, n):",
			"def process(arr, n):",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"if n == 0:\n        return 0",
			"if n == 0:\n        return 0",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"for i in range(n):\n        if find_item(arr, i, None, None):\n            found += i",
			"for i in range(n):\n            if find_item(arr, i, None, None):\n                found += i",
		)

		// Trivial local assignment must not be stolen by process_raw.
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "found = 0")
	})

	t.Run("FullEngine_RustNontrivialCallInitializer", func(t *testing.T) {
		src := []byte(`fn process(arr: &[i32], a: i32, b: i32, c: i32, d: i32) -> i32 {
    if arr.is_empty() { return 0; }
    let res = compute(a, b, c, d);
    res + 1
}
`)
		dst := []byte(`fn process_raw(a: i32, b: i32, c: i32, d: i32) -> i32 {
    let res = compute(a, b, c, d);
    res + 1
}

fn process(arr: &[i32], a: i32, b: i32, c: i32, d: i32) -> i32 {
    if arr.is_empty() { return 0; }
    process_raw(a, b, c, d)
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

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"fn process(arr: &[i32], a: i32, b: i32, c: i32, d: i32) -> i32",
			"fn process(arr: &[i32], a: i32, b: i32, c: i32, d: i32) -> i32",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"let res = compute(a, b, c, d);",
			"let res = compute(a, b, c, d);",
		)
	})

	t.Run("FullEngine_PythonNontrivialListInitializer", func(t *testing.T) {
		src := []byte(`def process(arr, alpha, beta, gamma, delta):
    if not arr:
        return []
    items = [alpha, beta, gamma, delta]
    return items
`)
		dst := []byte(`def process_raw(alpha, beta, gamma, delta):
    items = [alpha, beta, gamma, delta]
    return items


def process(arr, alpha, beta, gamma, delta):
    if not arr:
        return []
    return process_raw(alpha, beta, gamma, delta)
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

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"def process(arr, alpha, beta, gamma, delta):",
			"def process(arr, alpha, beta, gamma, delta):",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"items = [alpha, beta, gamma, delta]",
			"items = [alpha, beta, gamma, delta]",
		)
	})

	t.Run("FullEngine_LuaSelectorChainAssignment", func(t *testing.T) {
		src := []byte(`local function process(self, arr)
    if not arr then return 0 end
    self.state.counter = 0
    return 1
end
`)
		dst := []byte(`local function resetCounter(self)
    self.state.counter = 0
end

local function process(self, arr)
    if not arr then return 0 end
    resetCounter(self)
    return 1
end
`)
		srcAST, err := treesitter.Parse(src, "test.lua")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.lua")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"local function process(self, arr)",
			"local function process(self, arr)",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"self.state.counter = 0",
			"self.state.counter = 0",
		)
	})
}

func TestTopDown_CrossFunctionTypedLocalVarTheft(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		cases := []struct {
			name        string
			filename    string
			src         string
			targetText  string
			targetType  string
			wantTrivial bool
		}{
			{
				name:     "TS_PrimitiveTypedZero",
				filename: "test.ts",
				src: `function f() {
    let found: number = 0;
}
`,
				targetText:  "let found: number = 0;",
				targetType:  "lexical_declaration",
				wantTrivial: true,
			},
			{
				name:     "TS_GenericRecordEmptyObject",
				filename: "test.ts",
				src: `function f() {
    let found: Record<string, number[]> = {};
}
`,
				targetText:  "let found: Record<string, number[]> = {};",
				targetType:  "lexical_declaration",
				wantTrivial: true,
			},
			{
				name:     "TS_GenericOptionNull",
				filename: "test.ts",
				src: `function f() {
    let opt: Option<number> = null;
}
`,
				targetText:  "let opt: Option<number> = null;",
				targetType:  "lexical_declaration",
				wantTrivial: true,
			},
			{
				name:     "TS_TypedNontrivialCall",
				filename: "test.ts",
				src: `function f(a: number, b: number, c: number, d: number) {
    let res: Option<number> = compute(a, b, c, d);
}
`,
				targetText:  "let res: Option<number> = compute(a, b, c, d);",
				targetType:  "lexical_declaration",
				wantTrivial: false,
			},
			{
				name:     "TS_AsExpressionInInitializer",
				filename: "test.ts",
				src: `function f(val: unknown) {
    let x = val as Option<number>;
}
`,
				targetText:  "let x = val as Option<number>;",
				targetType:  "lexical_declaration",
				wantTrivial: false,
			},
			{
				name:     "TS_AsExpressionInAssignment",
				filename: "test.ts",
				src: `function f(foo: unknown) {
    let x: Bar;
    x = foo as Bar;
}
`,
				targetText:  "x = foo as Bar",
				targetType:  "assignment_expression",
				wantTrivial: false,
			},
			{
				name:     "Rust_GenericOptionNone",
				filename: "test.rs",
				src: `fn f() {
    let mut found: Option<i32> = None;
}
`,
				targetText:  "let mut found: Option<i32> = None;",
				targetType:  "let_declaration",
				wantTrivial: true,
			},
			{
				name:     "Rust_NestedGenericNone",
				filename: "test.rs",
				src: `fn f() {
    let mut found: Option<Vec<i32>> = None;
}
`,
				targetText:  "let mut found: Option<Vec<i32>> = None;",
				targetType:  "let_declaration",
				wantTrivial: true,
			},
			{
				name:     "Rust_ScopedGenericNone",
				filename: "test.rs",
				src: `fn f() {
    let mut found: std::option::Option<i32> = None;
}
`,
				targetText:  "let mut found: std::option::Option<i32> = None;",
				targetType:  "let_declaration",
				wantTrivial: true,
			},
			{
				name:     "Rust_TypedNontrivialCall",
				filename: "test.rs",
				src: `fn f(a: i32, b: i32, c: i32, d: i32) {
    let res: Option<i32> = compute(a, b, c, d);
}
`,
				targetText:  "let res: Option<i32> = compute(a, b, c, d);",
				targetType:  "let_declaration",
				wantTrivial: false,
			},
			{
				name:     "Rust_TypedMacroInitializer",
				filename: "test.rs",
				src: `fn f() {
    let items: Vec<i32> = vec![1, 2, 3, 4];
}
`,
				targetText:  "let items: Vec<i32> = vec![1, 2, 3, 4];",
				targetType:  "let_declaration",
				wantTrivial: false,
			},
			{
				name:     "Rust_TurbofishCollect",
				filename: "test.rs",
				src: `fn f(items: Vec<i32>) {
    let collected = items.into_iter().collect::<Vec<i32>>();
}
`,
				targetText:  "let collected = items.into_iter().collect::<Vec<i32>>();",
				targetType:  "let_declaration",
				wantTrivial: false,
			},
			{
				name:     "Go_TypedMapNil",
				filename: "test.go",
				src: `package p
func f() {
    var found map[string]struct{} = nil
}
`,
				targetText:  "var found map[string]struct{} = nil",
				targetType:  "var_declaration",
				wantTrivial: true,
			},
			{
				name:     "Go_GenericCompositeLiteral",
				filename: "test.go",
				src: `package p
func f() {
    items := Foo[int, string]{}
}
`,
				targetText:  "items := Foo[int, string]{}",
				targetType:  "short_var_declaration",
				wantTrivial: false,
			},
			{
				name:     "Java_GenericListNull",
				filename: "Test.java",
				src: `class A {
    void f() {
        Map<String, List<Integer>> found = null;
    }
}
`,
				targetText:  "Map<String, List<Integer>> found = null;",
				targetType:  "local_variable_declaration",
				wantTrivial: true,
			},
			{
				name:     "Cpp_StdVectorEmpty",
				filename: "test.cpp",
				src: `void f() {
    std::vector<int> found = {};
}
`,
				targetText:  "std::vector<int> found = {};",
				targetType:  "declaration",
				wantTrivial: true,
			},
			{
				name:     "Cpp_AliasDeclarationComplexType",
				filename: "test.cpp",
				src: `void f() {
    using MyMap = std::map<int, int>;
}
`,
				targetText:  "using MyMap = std::map<int, int>;",
				targetType:  "alias_declaration",
				wantTrivial: false,
			},
			{
				name:     "Python_TypedOptionalNone",
				filename: "test.py",
				src: `def f():
    found: Optional[int] = None
`,
				targetText:  "found: Optional[int] = None",
				targetType:  "assignment",
				wantTrivial: true,
			},
			{
				name:     "Zig_NullableTypeNull",
				filename: "test.zig",
				src: `fn f() void {
    var found: ?i32 = null;
}
`,
				targetText:  "var found: ?i32 = null;",
				targetType:  "variable_declaration",
				wantTrivial: true,
			},
			{
				name:     "Zig_ErrorUnionZero",
				filename: "test.zig",
				src: `fn f() void {
    var found: error{OutOfMemory}!i32 = 0;
}
`,
				targetText:  "var found: error{OutOfMemory}!i32 = 0;",
				targetType:  "variable_declaration",
				wantTrivial: true,
			},
			{
				name:     "Zig_TypeValuedConst",
				filename: "test.zig",
				src: `fn f() void {
    const Map = std.StringHashMap(std.ArrayList(u8));
}
`,
				targetText:  "const Map = std.StringHashMap(std.ArrayList(u8));",
				targetType:  "variable_declaration",
				wantTrivial: false,
			},
			{
				name:     "Lua_SelfFieldAssignment",
				filename: "test.lua",
				src: `local function f(self)
    self.state.counter = 0
end
`,
				targetText:  "self.state.counter = 0",
				targetType:  "assignment_statement",
				wantTrivial: false,
			},
			{
				name:     "Zig_DeepSelectorLocal",
				filename: "test.zig",
				src: `fn f(cfg: anytype) void {
    const timeout = cfg.server.network.timeout;
    _ = timeout;
}
`,
				targetText:  "const timeout = cfg.server.network.timeout;",
				targetType:  "variable_declaration",
				wantTrivial: false,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				src := []byte(tc.src)
				ast, err := treesitter.Parse(src, tc.filename)
				if err != nil || ast.HasError || ast.ParseErrorCount > 0 {
					t.Fatalf("parse failed: %v (errors=%d)", err, ast.ParseErrorCount)
				}
				node, err := testutil.FindNodeByText(ast, src, tc.targetText, tc.targetType)
				if err != nil {
					t.Fatalf("FindNodeByText(%q, %q) failed: %v", tc.targetText, tc.targetType, err)
				}
				r := rulesFor(node)
				got := isTrivialLocalDeclaration(node, r)
				if got != tc.wantTrivial {
					t.Errorf("isTrivialLocalDeclaration(%q) = %v, want %v (effectiveHeight=%d)",
						tc.targetText, got, tc.wantTrivial, effectiveDeclHeight(node, r, 10))
				}
			})
		}
	})

	t.Run("FullEngine_TypeScript", func(t *testing.T) {
		src := []byte(`function process(arr: number[], n: number): number {
    if (n === 0) { return 0; }
    let found: number = 0;
    let opt: Option<number> = null;
    for (let i = 0; i < n; i++) {
        if (findItem(arr, i, null, null)) {
            found |= 1 << i;
        }
    }
    return found;
}
`)
		dst := []byte(`function processRaw(arr: number[], n: number, fast: boolean): number {
    let found: number = 0;
    let opt: Option<number> = null;
    if (fast) {
        for (let i = 0; i < n; i++) {
            if (findItem(arr, i, null, null)) {
                found |= 1 << i;
            }
        }
        return found;
    }
    let slow: number = 0;
    for (let i = 0; i < n; i++) {
        if ((slow & (1 << i)) !== 0 && findItem(arr, i, null, null)) {
            found |= 1 << i;
        }
    }
    return found;
}

function process(arr: number[], n: number): number {
    if (n === 0) { return 0; }
    return processRaw(arr, n, true);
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

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"function process(arr: number[], n: number): number",
			"function process(arr: number[], n: number): number",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"if (n === 0) { return 0; }",
			"if (n === 0) { return 0; }",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"for (let i = 0; i < n; i++) {\n        if (findItem(arr, i, null, null)) {\n            found |= 1 << i;\n        }\n    }",
			"for (let i = 0; i < n; i++) {\n            if (findItem(arr, i, null, null)) {\n                found |= 1 << i;\n            }\n        }",
		)

		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "let found: number = 0;")
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "let opt: Option<number> = null;")
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "Option<number>")
	})

	t.Run("FullEngine_TSX", func(t *testing.T) {
		src := []byte(`function Panel({ items, count }: { items: number[]; count: number }) {
    if (count === 0) { return null; }
    let found: number = 0;
    for (let i = 0; i < count; i++) {
        if (findItem(items, i, null, null)) {
            found |= 1 << i;
        }
    }
    return <span>{found}</span>;
}
`)
		dst := []byte(`function computeMask(items: number[], count: number, fast: boolean): number {
    let found: number = 0;
    if (fast) {
        for (let i = 0; i < count; i++) {
            if (findItem(items, i, null, null)) {
                found |= 1 << i;
            }
        }
        return found;
    }
    return 0;
}

function Panel({ items, count }: { items: number[]; count: number }) {
    if (count === 0) { return null; }
    return <span>{computeMask(items, count, true)}</span>;
}
`)
		srcAST, err := treesitter.Parse(src, "test.tsx")
		if err != nil || srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST parse error: %v", err)
		}
		dstAST, err := treesitter.Parse(dst, "test.tsx")
		if err != nil || dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST parse error: %v", err)
		}

		part := NewLinePartition(src, dst)
		mr := Match(srcAST, dstAST, src, dst, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil mappings")
		}

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"if (count === 0) { return null; }",
			"if (count === 0) { return null; }",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"for (let i = 0; i < count; i++) {\n        if (findItem(items, i, null, null)) {\n            found |= 1 << i;\n        }\n    }",
			"for (let i = 0; i < count; i++) {\n            if (findItem(items, i, null, null)) {\n                found |= 1 << i;\n            }\n        }",
		)
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "let found: number = 0;")
	})

	t.Run("FullEngine_RustGenericTypedLocal", func(t *testing.T) {
		src := []byte(`fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    let mut found: Option<i32> = None;
    for i in 0..n {
        if find_item(arr, i, None, None) {
            found = Some(i as i32);
        }
    }
    found.unwrap_or(0)
}
`)
		dst := []byte(`fn process_raw(arr: &[i32], n: usize, fast: bool) -> i32 {
    let mut found: Option<i32> = None;
    if fast {
        for i in 0..n {
            if find_item(arr, i, None, None) {
                found = Some(i as i32);
            }
        }
        return found.unwrap_or(0);
    }
    let res: Option<i32> = compute(arr, n, fast, 0);
    res.unwrap_or(0)
}

fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    process_raw(arr, n, true)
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

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"fn process(arr: &[i32], n: usize) -> i32",
			"fn process(arr: &[i32], n: usize) -> i32",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"if n == 0 { return 0; }",
			"if n == 0 { return 0; }",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"for i in 0..n {\n        if find_item(arr, i, None, None) {\n            found = Some(i as i32);\n        }\n    }",
			"for i in 0..n {\n            if find_item(arr, i, None, None) {\n                found = Some(i as i32);\n            }\n        }",
		)

		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "let mut found: Option<i32> = None;")
		testutil.AssertUnmappedText(t, srcAST, src, mr.Mappings.Src(), "Option<i32>")
	})

	t.Run("FullEngine_TypeScriptNontrivialTypedAndCastInitializers", func(t *testing.T) {
		src := []byte(`function process(arr: number[], a: number, b: number, c: number, d: number): number {
    if (arr.length === 0) { return 0; }
    let res: Option<number> = compute(a, b, c, d);
    let castVal = res as Option<number>;
    return unwrap(castVal);
}
`)
		dst := []byte(`function processRaw(a: number, b: number, c: number, d: number): number {
    let res: Option<number> = compute(a, b, c, d);
    let castVal = res as Option<number>;
    return unwrap(castVal);
}

function process(arr: number[], a: number, b: number, c: number, d: number): number {
    if (arr.length === 0) { return 0; }
    return processRaw(a, b, c, d);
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

		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"function process(arr: number[], a: number, b: number, c: number, d: number): number",
			"function process(arr: number[], a: number, b: number, c: number, d: number): number",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"let res: Option<number> = compute(a, b, c, d);",
			"let res: Option<number> = compute(a, b, c, d);",
		)
		testutil.AssertMappedText(t, srcAST, dstAST, src, dst, mr.Mappings.Src(),
			"let castVal = res as Option<number>;",
			"let castVal = res as Option<number>;",
		)
	})
}

func parseCleanTestAST(t *testing.T, src, filename string) *treesitter.ASTNode {
	t.Helper()
	ast, err := treesitter.Parse([]byte(src), filename)
	if err != nil {
		t.Fatalf("parse %s: %v", filename, err)
	}
	if ast.HasError || ast.ParseErrorCount != 0 {
		t.Fatalf("unexpected parse errors in %s: %d", filename, ast.ParseErrorCount)
	}
	return ast
}

func findTestDecl(t *testing.T, root *treesitter.ASTNode, name string, r *rules.Rules) *treesitter.ASTNode {
	t.Helper()
	for _, n := range root.PostOrder() {
		if r.IsDeclaration(n.Type) && getDeclarationName(n) == name {
			return n
		}
	}
	t.Fatalf("declaration %q not found", name)
	return nil
}

func assertMappedDecls(t *testing.T, srcAST, dstAST *treesitter.ASTNode, srcMap map[*treesitter.ASTNode]*treesitter.ASTNode, r *rules.Rules, names []string) {
	t.Helper()
	for _, name := range names {
		s := findTestDecl(t, srcAST, name, r)
		d := findTestDecl(t, dstAST, name, r)
		if got := srcMap[s]; got != d {
			t.Errorf("expected %q decl mapped to dst %q (L%d), got %v (L%d)", name, name, nodeStartLine(d), got, nodeStartLine(got))
		}
	}
}

func TestTopDown_BoilerplateInsideDifferentDeclarations(t *testing.T) {
	srcTS := `function request(
    cookies: CookieTypes | null = null,
    auth: AuthTypes | null = null,
    proxies: ProxiesTypes | null = null,
    timeout: TimeoutTypes = DEFAULT_TIMEOUT_CONFIG,
    follow_redirects: boolean = false,
    trust_env: boolean = true,
): Response {
    return {} as Response;
}
`
	dstTS := `function request(
    cookies: CookieTypes | null = null,
    auth: AuthTypes | null = null,
    timeout: TimeoutTypes = DEFAULT_TIMEOUT_CONFIG,
    follow_redirects: boolean = false,
    ssl_context: ssl.SSLContext | null = null,
    trust_env: boolean = true,
): Response {
    return {} as Response;
}
`
	srcCPP := `Response request(
    const CookieTypes* cookies = nullptr,
    const AuthTypes* auth = nullptr,
    const ProxiesTypes* proxies = nullptr,
    TimeoutTypes timeout = DEFAULT_TIMEOUT_CONFIG,
    bool follow_redirects = false,
    bool trust_env = true
) {
    return Response{};
}
`
	dstCPP := `Response request(
    const CookieTypes* cookies = nullptr,
    const AuthTypes* auth = nullptr,
    TimeoutTypes timeout = DEFAULT_TIMEOUT_CONFIG,
    bool follow_redirects = false,
    const ssl::SSLContext* ssl_context = nullptr,
    bool trust_env = true
) {
    return Response{};
}
`
	keepNames := []string{"request", "cookies", "auth", "timeout", "follow_redirects", "trust_env"}

	for _, tc := range []struct {
		name         string
		ext          string
		src, dst     string
		retText      string
		allowSentinl bool
	}{
		{name: "FullEngine_TypeScriptUnion", ext: ".ts", src: srcTS, dst: dstTS, retText: "return {} as Response;", allowSentinl: true},
		{name: "FullEngine_CppOptionalParam", ext: ".cpp", src: srcCPP, dst: dstCPP, retText: "return Response{};"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srcBytes, dstBytes := []byte(tc.src), []byte(tc.dst)
			srcAST := parseCleanTestAST(t, tc.src, "a"+tc.ext)
			dstAST := parseCleanTestAST(t, tc.dst, "b"+tc.ext)
			r := rules.Get(srcAST.GetLanguage())

			mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			assertMappedDecls(t, srcAST, dstAST, mr.Mappings.Src(), r, keepNames)
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.retText, tc.retText)

			srcProxies := findTestDecl(t, srcAST, "proxies", r)
			dstSSL := findTestDecl(t, dstAST, "ssl_context", r)
			if mr.Mappings.Has(srcProxies) {
				t.Errorf("expected src proxies decl to be unmapped, got mapped to %v (L%d)", mr.Mappings.Src()[srcProxies], nodeStartLine(mr.Mappings.Src()[srcProxies]))
			}
			if mr.Mappings.HasDst(dstSSL) {
				t.Errorf("expected dst ssl_context decl to be unmapped, got mapped from %v (L%d)", mr.Mappings.Dst()[dstSSL], nodeStartLine(mr.Mappings.Dst()[dstSSL]))
			}
			for _, d := range srcProxies.Descendants() {
				if dst, ok := mr.Mappings.Src()[d]; ok && dstSSL.Contains(dst) {
					// MatchUnmatchedLeaves may pair a bare sentinel leaf like `null`, which postprocess demotes.
					// No container, type, identifier, or operator glue should pair.
					if tc.allowSentinl && len(d.Children) == 0 && r.IsSentinel(d.Label) {
						continue
					}
					t.Errorf("expected no structural descendant of proxies paired with ssl_context, got %s %q -> %s %q",
						d.Type, d.Label, dst.Type, dst.Label)
				}
			}
		})
	}

	t.Run("FullEngine_TypeScriptUnion_RenamedSameType", func(t *testing.T) {
		renamedDst := `function request(
    cookies: CookieTypes | null = null,
    auth: AuthTypes | null = null,
    proxyConfig: ProxiesTypes | null = null,
    timeout: TimeoutTypes = DEFAULT_TIMEOUT_CONFIG,
    follow_redirects: boolean = false,
    trust_env: boolean = true,
): Response {
    return {} as Response;
}
`
		srcBytes, dstBytes := []byte(srcTS), []byte(renamedDst)
		srcAST := parseCleanTestAST(t, srcTS, "a.ts")
		dstAST := parseCleanTestAST(t, renamedDst, "b.ts")
		r := rules.Get(srcAST.GetLanguage())

		mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		assertMappedDecls(t, srcAST, dstAST, mr.Mappings.Src(), r, keepNames)
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "ProxiesTypes | null", "ProxiesTypes | null")
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "return {} as Response;", "return {} as Response;")
	})

	t.Run("FullEngine_TypeScriptPrimitiveUnion", func(t *testing.T) {
		src := "function request(\n    cookies: CookieTypes | null = null,\n    proxies: string | null = null,\n    timeout: TimeoutTypes = DEFAULT_TIMEOUT_CONFIG,\n): Response {\n    return {} as Response;\n}\n"
		dst := "function request(\n    cookies: CookieTypes | null = null,\n    timeout: TimeoutTypes = DEFAULT_TIMEOUT_CONFIG,\n    ssl_context: string | null = null,\n): Response {\n    return {} as Response;\n}\n"
		srcBytes, dstBytes := []byte(src), []byte(dst)
		srcAST := parseCleanTestAST(t, src, "a.ts")
		dstAST := parseCleanTestAST(t, dst, "b.ts")
		r := rules.Get(srcAST.GetLanguage())

		mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		assertMappedDecls(t, srcAST, dstAST, mr.Mappings.Src(), r, []string{"request", "cookies", "timeout"})
		srcProxies := findTestDecl(t, srcAST, "proxies", r)
		dstSSL := findTestDecl(t, dstAST, "ssl_context", r)
		if mr.Mappings.Has(srcProxies) || mr.Mappings.HasDst(dstSSL) {
			t.Fatalf("expected proxies and ssl_context unmapped, got %v -> %v", mr.Mappings.Src()[srcProxies], mr.Mappings.Dst()[dstSSL])
		}

		renamed := "function request(\n    cookies: CookieTypes | null = null,\n    proxyConfig: string | null = null,\n    timeout: TimeoutTypes = DEFAULT_TIMEOUT_CONFIG,\n): Response {\n    return {} as Response;\n}\n"
		renBytes := []byte(renamed)
		renAST := parseCleanTestAST(t, renamed, "b.ts")
		mrRen := Match(srcAST, renAST, srcBytes, renBytes, NewLinePartition(srcBytes, renBytes))
		if mrRen == nil || mrRen.Mappings == nil {
			t.Fatal("Match returned nil for renamed case")
		}
		if got := mrRen.Mappings.Src()[srcProxies]; got != findTestDecl(t, renAST, "proxyConfig", r) {
			t.Fatalf("expected renamed proxies -> proxyConfig, got %v (L%d)", got, nodeStartLine(got))
		}
	})
}

func TestLocalVar_SameTypeUnrelatedPairing(t *testing.T) {
	cases := []struct {
		name        string
		ext         string
		src, dst    string
		cookiesText string
		timeoutText string
		proxiesText string
		sslText     string
	}{
		{
			name: "FullEngine_GoVar",
			ext:  ".go",
			src: `package p

func request() Response {
	var cookies ns.Type = defaultCookies
	var proxies ns.Type = foo
	var timeout int = 1
	use(cookies, proxies, timeout)
	return Response{}
}
`,
			dst: `package p

func request() Response {
	var cookies ns.Type = defaultCookies
	var timeout int = 1
	var sslContext ns.Type = bar
	use(cookies, timeout, sslContext)
	return Response{}
}
`,
			cookiesText: "var cookies ns.Type = defaultCookies",
			timeoutText: "var timeout int = 1",
			proxiesText: "var proxies ns.Type = foo",
			sslText:     "var sslContext ns.Type = bar",
		},
		{
			name: "FullEngine_GoVarGroup",
			ext:  ".go",
			src: `package p

func request() Response {
	var (
		cookies ns.Type = defaultCookies
		proxies ns.Type = foo
		timeout int = 1
	)
	use(cookies, proxies, timeout)
	return Response{}
}
`,
			dst: `package p

func request() Response {
	var (
		cookies ns.Type = defaultCookies
		timeout int = 1
		sslContext ns.Type = bar
	)
	use(cookies, timeout, sslContext)
	return Response{}
}
`,
			cookiesText: "cookies ns.Type = defaultCookies",
			timeoutText: "timeout int = 1",
			proxiesText: "proxies ns.Type = foo",
			sslText:     "sslContext ns.Type = bar",
		},
		{
			name: "FullEngine_PythonSelfAttr",
			ext:  ".py",
			src: `class Client:
    def request(self) -> Response:
        self.cookies: ns.Type = default_cookies
        self.proxies: ns.Type = foo
        self.timeout: int = 1
        use(self.cookies, self.proxies, self.timeout)
        return Response()
`,
			dst: `class Client:
    def request(self) -> Response:
        self.cookies: ns.Type = default_cookies
        self.timeout: int = 1
        self.ssl_context: ns.Type = bar
        use(self.cookies, self.timeout, self.ssl_context)
        return Response()
`,
			cookiesText: "self.cookies: ns.Type = default_cookies",
			timeoutText: "self.timeout: int = 1",
			proxiesText: "self.proxies: ns.Type = foo",
			sslText:     "self.ssl_context: ns.Type = bar",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srcBytes, dstBytes := []byte(tc.src), []byte(tc.dst)
			srcAST := parseCleanTestAST(t, tc.src, "a"+tc.ext)
			dstAST := parseCleanTestAST(t, tc.dst, "b"+tc.ext)

			mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.cookiesText, tc.cookiesText)
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.timeoutText, tc.timeoutText)
			testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), tc.proxiesText)
			testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), tc.sslText)
		})
	}

	t.Run("FullEngine_GoAdjacentUnrelatedSameType_Unmapped", func(t *testing.T) {
		src := `package p

func request() Response {
	var cookies ns.Type = defaultCookies
	var proxies ns.Type = foo
	use(cookies, proxies)
	return Response{}
}
`
		dst := `package p

func request() Response {
	var cookies ns.Type = defaultCookies
	var sslContext ns.Type = bar
	use(cookies, sslContext)
	return Response{}
}
`
		srcBytes, dstBytes := []byte(src), []byte(dst)
		srcAST := parseCleanTestAST(t, src, "a.go")
		dstAST := parseCleanTestAST(t, dst, "b.go")
		mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
		testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "var cookies ns.Type = defaultCookies", "var cookies ns.Type = defaultCookies")
		testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), "var proxies ns.Type = foo")
		testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), "var sslContext ns.Type = bar")
	})

	t.Run("FullEngine_GoInlineStructAndFuncTypes_Unmapped", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			srcDecl string
			dstDecl string
		}{
			{
				name:    "inline_struct",
				srcDecl: "var a struct{ Host string; Port int } = foo",
				dstDecl: "var b struct{ Host string; Port int } = bar",
			},
			{
				name:    "named_param_func",
				srcDecl: "var a func(x int) string = foo",
				dstDecl: "var b func(x int) string = bar",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				src := "package p\n\nfunc f() {\n\t" + tc.srcDecl + "\n\tvar timeout int = 1\n\tuse(a, timeout)\n}\n"
				dst := "package p\n\nfunc f() {\n\tvar timeout int = 1\n\t" + tc.dstDecl + "\n\tuse(timeout, b)\n}\n"
				srcBytes, dstBytes := []byte(src), []byte(dst)
				srcAST := parseCleanTestAST(t, src, "a.go")
				dstAST := parseCleanTestAST(t, dst, "b.go")
				mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), "var timeout int = 1", "var timeout int = 1")
				testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), tc.srcDecl)
				testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), tc.dstDecl)
			})
		}
	})

	t.Run("FullEngine_DestructuringPatterns_Unmapped", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			ext     string
			src     string
			dst     string
			srcDecl string
			dstDecl string
			anchor  string
		}{
			{
				name: "TS_object_pattern",
				ext:  ".ts",
				src: `function request(): void {
	const cookies: ns.Type = defaultCookies;
	const {a, b}: ns.Type = foo;
	const timeout: number = 1;
	use(cookies, a, b, timeout);
}
`,
				dst: `function request(): void {
	const cookies: ns.Type = defaultCookies;
	const timeout: number = 1;
	const {c, d}: ns.Type = bar;
	use(cookies, timeout, c, d);
}
`,
				srcDecl: "const {a, b}: ns.Type = foo;",
				dstDecl: "const {c, d}: ns.Type = bar;",
				anchor:  "const timeout: number = 1;",
			},
			{
				name: "Rust_struct_pattern",
				ext:  ".rs",
				src: `fn request() {
    let cookies: ns::Type = default_cookies;
    let S { a, b }: ns::Type = foo;
    let timeout: i32 = 1;
    use_vals(cookies, a, b, timeout);
}
`,
				dst: `fn request() {
    let cookies: ns::Type = default_cookies;
    let timeout: i32 = 1;
    let S { c, d }: ns::Type = bar;
    use_vals(cookies, timeout, c, d);
}
`,
				srcDecl: "let S { a, b }: ns::Type = foo;",
				dstDecl: "let S { c, d }: ns::Type = bar;",
				anchor:  "let timeout: i32 = 1;",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				srcBytes, dstBytes := []byte(tc.src), []byte(tc.dst)
				srcAST := parseCleanTestAST(t, tc.src, "a"+tc.ext)
				dstAST := parseCleanTestAST(t, tc.dst, "b"+tc.ext)
				mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.anchor, tc.anchor)
				testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), tc.srcDecl)
				testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), tc.dstDecl)
			})
		}
	})

	t.Run("FullEngine_TSExportWrappedDecl", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			src        string
			dst        string
			srcTarget  string
			dstTarget  string
			anchor     string
			wantPaired bool
		}{
			{
				name: "shifted_same_type_disjoint",
				src: `export const cookies: ns.Type = defaultCookies;
export const proxies: ns.Type = foo;
export const timeout: number = 1;
`,
				dst: `export const cookies: ns.Type = defaultCookies;
export const timeout: number = 1;
export const sslContext: ns.Type = bar;
`,
				srcTarget:  "export const proxies: ns.Type = foo;",
				dstTarget:  "export const sslContext: ns.Type = bar;",
				anchor:     "export const timeout: number = 1;",
				wantPaired: false,
			},
			{
				name: "inplace_same_type_disjoint",
				src: `export const cookies: ns.Type = defaultCookies;
export const proxies: ns.Type = foo;
export const timeout: number = 1;
`,
				dst: `export const cookies: ns.Type = defaultCookies;
export const sslContext: ns.Type = bar;
export const timeout: number = 1;
`,
				srcTarget:  "export const proxies: ns.Type = foo;",
				dstTarget:  "export const sslContext: ns.Type = bar;",
				anchor:     "export const timeout: number = 1;",
				wantPaired: false,
			},
			{
				name: "inplace_same_rhs_pairs",
				src: `export const cookies: ns.Type = defaultCookies;
export const proxies: ns.Type = loadConfig();
export const timeout: number = 1;
`,
				dst: `export const cookies: ns.Type = defaultCookies;
export const sslContext: ns.Type = loadConfig();
export const timeout: number = 1;
`,
				srcTarget:  "export const proxies: ns.Type = loadConfig();",
				dstTarget:  "export const sslContext: ns.Type = loadConfig();",
				anchor:     "export const timeout: number = 1;",
				wantPaired: true,
			},
			{
				name: "shifted_export_function_disjoint",
				src: `export function cookies(): ns.Type { return defaultCookies; }
export function proxies(): ns.Type { return foo; }
export function timeout(): number { return 1; }
`,
				dst: `export function cookies(): ns.Type { return defaultCookies; }
export function timeout(): number { return 1; }
export function sslContext(): ns.Type { return bar; }
`,
				srcTarget:  "export function proxies(): ns.Type { return foo; }",
				dstTarget:  "export function sslContext(): ns.Type { return bar; }",
				anchor:     "export function timeout(): number { return 1; }",
				wantPaired: false,
			},
			{
				name: "shifted_export_declare_disjoint",
				src: `export declare const cookies: ns.Type;
export declare const proxies: Alpha;
export declare const timeout: number;
`,
				dst: `export declare const cookies: ns.Type;
export declare const timeout: number;
export declare const sslContext: Beta;
`,
				srcTarget:  "export declare const proxies: Alpha;",
				dstTarget:  "export declare const sslContext: Beta;",
				anchor:     "export declare const timeout: number;",
				wantPaired: false,
			},
			{
				name: "shifted_plain_declare_disjoint",
				src: `declare const cookies: ns.Type;
declare const proxies: Alpha;
declare const timeout: number;
`,
				dst: `declare const cookies: ns.Type;
declare const timeout: number;
declare const sslContext: Beta;
`,
				srcTarget:  "declare const proxies: Alpha;",
				dstTarget:  "declare const sslContext: Beta;",
				anchor:     "declare const timeout: number;",
				wantPaired: false,
			},
			{
				name: "shifted_reexport_disjoint",
				src: `export const base = 0;
export { foo } from './alpha';
export const keep = 1;
`,
				dst: `export const base = 0;
export const keep = 1;
export { bar } from './beta';
`,
				srcTarget:  "export { foo } from './alpha';",
				dstTarget:  "export { bar } from './beta';",
				anchor:     "export const keep = 1;",
				wantPaired: false,
			},
			{
				name: "inplace_reexport_same_path_pairs",
				src: `export const base = 0;
export { foo } from './alpha';
export const keep = 1;
`,
				dst: `export const base = 0;
export { bar } from './alpha';
export const keep = 1;
`,
				srcTarget:  "export { foo } from './alpha';",
				dstTarget:  "export { bar } from './alpha';",
				anchor:     "export const keep = 1;",
				wantPaired: true,
			},
			{
				name: "shifted_reexport_star_disjoint",
				src: `export const base = 0;
export * from './alpha';
export const keep = 1;
`,
				dst: `export const base = 0;
export const keep = 1;
export * from './beta';
`,
				srcTarget:  "export * from './alpha';",
				dstTarget:  "export * from './beta';",
				anchor:     "export const keep = 1;",
				wantPaired: false,
			},
			{
				name: "shifted_reexport_local_disjoint",
				src: `export const base = 0;
export { foo };
export const keep = 1;
`,
				dst: `export const base = 0;
export const keep = 1;
export { bar };
`,
				srcTarget:  "export { foo };",
				dstTarget:  "export { bar };",
				anchor:     "export const keep = 1;",
				wantPaired: false,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				srcBytes, dstBytes := []byte(tc.src), []byte(tc.dst)
				srcAST := parseCleanTestAST(t, tc.src, "a.ts")
				dstAST := parseCleanTestAST(t, tc.dst, "b.ts")
				mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.anchor, tc.anchor)
				if tc.wantPaired {
					testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.srcTarget, tc.dstTarget)
				} else {
					testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), tc.srcTarget)
					testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), tc.dstTarget)
				}
			})
		}
	})
}

func TestGroupedSpec_BoilerplateInitializers(t *testing.T) {
	cases := []struct {
		name        string
		src, dst    string
		cookiesText string
		timeoutText string
		proxiesText string
		sslText     string
		leafText    string
		wantMapped  bool
	}{
		{
			name:        "FullEngine_GoVarGroup_Nil",
			src:         "package p\n\nfunc request() {\n\tvar (\n\t\tcookies ns.Type\n\t\tproxies ns.Type = nil\n\t\ttimeout int\n\t)\n\tuse(cookies, proxies, timeout)\n}\n",
			dst:         "package p\n\nfunc request() {\n\tvar (\n\t\tcookies ns.Type\n\t\ttimeout int\n\t\tsslContext ns.Type = nil\n\t)\n\tuse(cookies, timeout, sslContext)\n}\n",
			cookiesText: "cookies ns.Type",
			timeoutText: "timeout int",
			proxiesText: "proxies ns.Type = nil",
			sslText:     "sslContext ns.Type = nil",
			leafText:    "nil",
		},
		{
			name:        "FullEngine_GoConstGroup_Zero",
			src:         "package p\n\nfunc request() {\n\tconst (\n\t\tcookies = 1\n\t\tproxies = 0\n\t\ttimeout = 2\n\t)\n\tuse(cookies, proxies, timeout)\n}\n",
			dst:         "package p\n\nfunc request() {\n\tconst (\n\t\tcookies = 1\n\t\ttimeout = 2\n\t\tsslContext = 0\n\t)\n\tuse(cookies, timeout, sslContext)\n}\n",
			cookiesText: "cookies = 1",
			timeoutText: "timeout = 2",
			proxiesText: "proxies = 0",
			sslText:     "sslContext = 0",
			leafText:    "0",
		},
		{
			name:        "FullEngine_GoVarGroup_CallRename",
			src:         "package p\n\nfunc request() {\n\tvar (\n\t\tcookies = a\n\t\tproxies = newClient()\n\t\ttimeout = c\n\t)\n\tuse(cookies, proxies, timeout)\n}\n",
			dst:         "package p\n\nfunc request() {\n\tvar (\n\t\tcookies = a\n\t\ttimeout = c\n\t\tsslContext = newClient()\n\t)\n\tuse(cookies, timeout, sslContext)\n}\n",
			cookiesText: "cookies = a",
			timeoutText: "timeout = c",
			proxiesText: "proxies = newClient()",
			sslText:     "sslContext = newClient()",
			wantMapped:  true,
		},
		{
			name:        "FullEngine_GoConstGroup_WordOverlapRename",
			src:         "package p\n\nfunc request() {\n\tconst (\n\t\tcookies = 1\n\t\tproxies = 1\n\t\ttimeout = 2\n\t)\n\tuse(cookies, proxies, timeout)\n}\n",
			dst:         "package p\n\nfunc request() {\n\tconst (\n\t\tcookies = 1\n\t\tserverProxies MyType = 2\n\t\ttimeout = 2\n\t)\n\tuse(cookies, serverProxies, timeout)\n}\n",
			cookiesText: "cookies = 1",
			timeoutText: "timeout = 2",
			proxiesText: "proxies = 1",
			sslText:     "serverProxies MyType = 2",
			wantMapped:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srcBytes, dstBytes := []byte(tc.src), []byte(tc.dst)
			srcAST := parseCleanTestAST(t, tc.src, "a.go")
			dstAST := parseCleanTestAST(t, tc.dst, "b.go")
			mr := Match(srcAST, dstAST, srcBytes, dstBytes, NewLinePartition(srcBytes, dstBytes))
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.cookiesText, tc.cookiesText)
			testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.timeoutText, tc.timeoutText)
			if tc.wantMapped {
				testutil.AssertMappedText(t, srcAST, dstAST, srcBytes, dstBytes, mr.Mappings.Src(), tc.proxiesText, tc.sslText)
				return
			}
			testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), tc.proxiesText)
			testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), tc.sslText)
			testutil.AssertUnmappedText(t, srcAST, srcBytes, mr.Mappings.Src(), tc.leafText)
			testutil.AssertUnmappedText(t, dstAST, dstBytes, mr.Mappings.Dst(), tc.leafText)
		})
	}
}
