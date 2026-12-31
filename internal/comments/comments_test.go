package comments

import (
	"strings"
	"testing"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

func TestDiffCommentsIdentical(t *testing.T) {
	srcComments := []CommentBlock{
		{Type: "comment", Text: "// Hello World", StartRow: 5, StartByte: 10, EndByte: 24},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: "// Hello World", StartRow: 8, StartByte: 15, EndByte: 29},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 0 {
		t.Errorf("expected 0 actions for identical comment, got %d actions", len(res.Actions))
	}
}

func TestDiffCommentsSingleLineUpdate(t *testing.T) {
	srcComments := []CommentBlock{
		{Type: "comment", Text: "// Old Comment", StartRow: 5, StartByte: 10, EndByte: 24},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: "// New Comment", StartRow: 5, StartByte: 10, EndByte: 24},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(res.Actions))
	}
	act := res.Actions[0]
	if act.Type != actions.Update {
		t.Fatalf("expected Update action, got %v", act.Type)
	}
	if act.Node.Label != "Old" || act.Value != "New" {
		t.Errorf("expected word update 'Old' -> 'New', got %q -> %q", act.Node.Label, act.Value)
	}
}

func TestDiffCommentsMultiLineLineDiff(t *testing.T) {
	oldJavadoc := "/**\n * Line 1\n * Line 2 Old\n * Line 3\n */"
	newJavadoc := "/**\n * Line 1\n * Line 2 New\n * Line 3\n */"

	srcComments := []CommentBlock{
		{Type: "block_comment", Text: oldJavadoc, StartRow: 10, StartByte: 0, EndByte: uint32(len(oldJavadoc))},
	}
	dstComments := []CommentBlock{
		{Type: "block_comment", Text: newJavadoc, StartRow: 10, StartByte: 0, EndByte: uint32(len(newJavadoc))},
	}

	res := DiffComments(srcComments, dstComments, nil)

	if len(res.Actions) != 1 {
		t.Fatalf("expected 1 line-level update action in multiline comment, got %d", len(res.Actions))
	}
	act := res.Actions[0]
	if act.Type != actions.Update {
		t.Fatalf("expected Update action, got %v", act.Type)
	}
	if act.Node.Label != "Old" || act.Value != "New" {
		t.Errorf("expected line update on line 2, got %q -> %q", act.Node.Label, act.Value)
	}
	if act.DestNode == nil {
		t.Errorf("expected DestNode to be set on line update action")
	}
}

func TestExtractCommentsWithTreeSitter(t *testing.T) {
	src := []byte("package main\n\n// Line comment 1\nfunc main() {\n\t// Line comment 2\n}\n")

	ast, err := treesitter.ParseWithLanguage(src, "go")
	if err != nil {
		t.Fatal(err)
	}

	comments := ExtractComments(ast)
	if len(comments) != 2 {
		t.Fatalf("expected 2 comments extracted, got %d", len(comments))
	}
	if comments[0].Text != "// Line comment 1" {
		t.Errorf("expected '// Line comment 1', got %q", comments[0].Text)
	}
	if comments[0].Language != "go" {
		t.Errorf("expected comments[0].Language == 'go', got %q", comments[0].Language)
	}
	if comments[1].Text != "// Line comment 2" {
		t.Errorf("expected '// Line comment 2', got %q", comments[1].Text)
	}
	if comments[1].Language != "go" {
		t.Errorf("expected comments[1].Language == 'go', got %q", comments[1].Language)
	}
}

func TestDiffCommentsScopeLocking(t *testing.T) {
	srcComments := []CommentBlock{
		{Type: "comment", Text: "// Method A comment", ScopeKey: "method:funcA", StartRow: 10},
		{Type: "comment", Text: "// Method B comment", ScopeKey: "method:funcB", StartRow: 20},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: "// Method A new comment", ScopeKey: "method:funcA", StartRow: 10},
		{Type: "comment", Text: "// Method B comment", ScopeKey: "method:funcB", StartRow: 20},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(res.Actions))
	}
	// Word diffing classifies inserting "new " as an insert operation.
	if res.Actions[0].Type != actions.Insert {
		t.Errorf("expected Insert action, got %v", res.Actions[0].Type)
	}
}

func TestDiffCommentsControlBranchScopeLocking(t *testing.T) {
	srcComments := []CommentBlock{
		{Type: "comment", Text: "-- TODO: track whitespace for level", ScopeKey: "function:foo/if_statement/else_clause/elseif_clause", StartRow: 50},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: "-- Track leading whitespace for level", ScopeKey: "function:foo/if_statement", StartRow: 45},
	}

	res := DiffComments(srcComments, dstComments, nil)
	// Moving between branches should delete and insert instead of update in place.
	if len(res.Actions) != 2 {
		t.Fatalf("expected 2 actions (1 delete, 1 insert), got %d", len(res.Actions))
	}
	hasDelete := false
	hasInsert := false
	for _, act := range res.Actions {
		if act.Type == actions.Delete {
			hasDelete = true
		}
		if act.Type == actions.Insert {
			hasInsert = true
		}
	}
	if !hasDelete || !hasInsert {
		t.Errorf("expected 1 Delete and 1 Insert action across different branches, got: %+v", res.Actions)
	}
}

func TestDiffCommentsMovedScope(t *testing.T) {
	srcComments := []CommentBlock{
		{Type: "comment", Text: "// Optional params comment", ScopeKey: "method_declaration:getParamsToSign", StartRow: 162, EndRow: 162, Language: "go"},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: "// Optional params comment", ScopeKey: "method_declaration:getOauthParams", StartRow: 159, EndRow: 159, Language: "go"},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 2 {
		t.Fatalf("expected 2 actions (1 Delete, 1 Insert) for comment moved across scopes, got %d actions", len(res.Actions))
	}
	hasDelete := false
	hasInsert := false
	for _, act := range res.Actions {
		if act.Type == actions.Move {
			t.Errorf("expected no Move action for comment trivia, got actions.Move")
		}
		if act.Type == actions.Delete {
			hasDelete = true
		}
		if act.Type == actions.Insert {
			hasInsert = true
		}
	}
	if !hasDelete || !hasInsert {
		t.Errorf("expected 1 Delete and 1 Insert action, got: %+v", res.Actions)
	}
	if _, ok := res.LineMappings[162]; ok {
		t.Errorf("expected cross-scope comment NOT to populate LineMappings, got %v", res.LineMappings)
	}
}

func TestDiffCommentsGinGo(t *testing.T) {
	src := []byte(`// Copyright 2014 Manu Martinez-Almeida.  All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.
package gin

func TestContextReset(t *testing.T) {
	c := allocateContext()
	c.Error(errors.New("test")) // nolint: errcheck
	c.reset()
	assert.Len(t, c.Errors, 0)
}

// TestContextSetGet tests that a parameter is set correctly on the
// current context and can be retrieved using Get.
func TestContextSetGet(t *testing.T) {
	c, _ := CreateTestContext()
	c.Set("foo", "bar")
	value, ok := c.Get("foo")
	assert.Equal(t, "bar", value)
	assert.True(t, ok)
}

func TestContextErrors(t *testing.T) {
	c, _ := CreateTestContext()
	assert.Empty(t, c.Errors)

	c.Error(errors.New("first error")) // nolint: errcheck
	assert.Len(t, c.Errors, 1)

	c.Error(&Error{ // nolint: errcheck
		Err:  errors.New("second error"),
		Meta: "some data 2",
		Type: ErrorTypePublic,
	})
	assert.Len(t, c.Errors, 2)
}
`)
	dst := []byte(`// Copyright 2014 Manu Martinez-Almeida.  All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.
package gin

func TestContextReset(t *testing.T) {
	c := allocateContext()
	c.Error(errors.New("test")) // nolint: errcheck
	c.reset()
	assert.Len(t, c.Errors, 0)
}

// TestContextSetGet tests that a parameter is set correctly on the
// current context and can be retrieved using Get.
func TestContextSetGet(t *testing.T) {
	c, _ := CreateTestContext()
	c.Set("foo", "bar")
	value, ok := c.Get("foo")
	assert.Equal(t, "bar", value)
	assert.True(t, ok)
}

func TestContextErrors(t *testing.T) {
	c, _ := CreateTestContext()
	assert.Empty(t, c.Errors)

	firstErr := errors.New("first error")
	c.Error(firstErr) // nolint: errcheck
	assert.Len(t, c.Errors, 1)

	secondErr := errors.New("second error")
	c.Error(&Error{ // nolint: errcheck
		Err:  secondErr,
		Meta: "some data 2",
		Type: ErrorTypePublic,
	})
	assert.Len(t, c.Errors, 2)
}
`)

	astA, err := treesitter.ParseWithLanguage(src, "go")
	if err != nil {
		t.Fatal(err)
	}
	astB, err := treesitter.ParseWithLanguage(dst, "go")
	if err != nil {
		t.Fatal(err)
	}

	srcComments := ExtractComments(astA)
	dstComments := ExtractComments(astB)

	res := DiffComments(srcComments, dstComments, nil)
	moveCount := 0
	for _, a := range res.Actions {
		if a.Type == actions.Move {
			moveCount++
		}
	}
	if moveCount != 0 {
		t.Errorf("expected 0 Move actions for comment trivia in Gin Go diff, got %d", moveCount)
	}
}

func TestSyntheticCommentNodeInvariants(t *testing.T) {
	cb := CommentBlock{
		Type:         "comment",
		Text:         "// Hello World",
		StartByte:    10,
		EndByte:      24,
		StartRow:     2,
		StartCol:     0,
		EndRow:       2,
		EndCol:       14,
		ParentType:   "function_declaration",
		ParentStart:  0,
		ParentEnd:    100,
		ParentRow:    1,
		ParentEndRow: 10,
		Language:     "go",
	}

	node := createCommentNode(&cb, cb.Language)
	if node == nil {
		t.Fatal("expected non-nil ASTNode")
	}
	if node.Parent == nil {
		t.Fatal("expected non-nil Parent")
	}
	if len(node.Parent.Children) != 1 || node.Parent.Children[0] != node {
		t.Fatalf("expected Parent.Children to contain node, got %v", node.Parent.Children)
	}
	if idx := node.ChildIndex(); idx != 0 {
		t.Errorf("expected ChildIndex() == 0, got %d", idx)
	}
	if lang := node.GetLanguage(); lang != "go" {
		t.Errorf("expected GetLanguage() == %q, got %q", "go", lang)
	}

	// Without parent
	cbNoParent := CommentBlock{
		Type:      "comment",
		Text:      "// Top-level comment",
		StartByte: 0,
		EndByte:   20,
		Language:  "go",
	}
	nodeNoParent := createCommentNode(&cbNoParent, cbNoParent.Language)
	if nodeNoParent.Parent != nil {
		t.Errorf("expected nil parent for top-level comment")
	}
	if idx := nodeNoParent.ChildIndex(); idx != -1 {
		t.Errorf("expected ChildIndex() == -1 for parentless node, got %d", idx)
	}
}

func TestSyntheticCommentWordNodeInvariants(t *testing.T) {
	cb := CommentBlock{
		Type:         "block_comment",
		Text:         "/* line 1\n * line 2 */",
		StartByte:    10,
		EndByte:      40,
		StartRow:     2,
		StartCol:     0,
		EndRow:       3,
		EndCol:       11,
		ParentType:   "class_declaration",
		ParentStart:  0,
		ParentEnd:    200,
		ParentRow:    1,
		ParentEndRow: 20,
		Language:     "python",
	}

	node := createCommentWordNode(&cb, " * line 2 */", 20, 32, 3, 0, uint32(len(" * line 2 */")), cb.Language)
	if node == nil {
		t.Fatal("expected non-nil ASTNode")
	}
	if node.Parent == nil {
		t.Fatal("expected non-nil Parent")
	}
	if len(node.Parent.Children) != 1 || node.Parent.Children[0] != node {
		t.Fatalf("expected Parent.Children to contain line node, got %v", node.Parent.Children)
	}
	if idx := node.ChildIndex(); idx != 0 {
		t.Errorf("expected ChildIndex() == 0, got %d", idx)
	}
	if lang := node.GetLanguage(); lang != "python" {
		t.Errorf("expected GetLanguage() == %q, got %q", "python", lang)
	}
}

func TestDiffCommentsScopedLCSNoCrossover(t *testing.T) {
	// Repeated comments in the same function should pair up in order rather than crossing over.
	srcComments := []CommentBlock{
		{Type: "comment", Text: "// step", ScopeKey: "func:doWork", StartRow: 10, EndRow: 10},
		{Type: "comment", Text: "// step", ScopeKey: "func:doWork", StartRow: 20, EndRow: 20},
		{Type: "comment", Text: "// step", ScopeKey: "func:doWork", StartRow: 30, EndRow: 30},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: "// step", ScopeKey: "func:doWork", StartRow: 12, EndRow: 12},
		{Type: "comment", Text: "// step", ScopeKey: "func:doWork", StartRow: 22, EndRow: 22},
		{Type: "comment", Text: "// step", ScopeKey: "func:doWork", StartRow: 32, EndRow: 32},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 0 {
		t.Fatalf("expected 0 actions for matched identical comments, got %d", len(res.Actions))
	}
	if res.LineMappings[10] != 12 || res.LineMappings[20] != 22 || res.LineMappings[30] != 32 {
		t.Errorf("expected mappings 10->12, 20->22, 30->32; got %v", res.LineMappings)
	}
}

func TestDiffCommentsRenamedFunction(t *testing.T) {
	srcAST, err := treesitter.Parse([]byte("package main\n\nfunc foo() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.Parse([]byte("package main\n\nfunc bar() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}

	var srcDecl, dstDecl *treesitter.ASTNode
	for _, n := range srcAST.Descendants() {
		if n.Type == "function_declaration" {
			srcDecl = n
			break
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "function_declaration" {
			dstDecl = n
			break
		}
	}
	if srcDecl == nil || dstDecl == nil {
		t.Fatal("failed to find function_declaration nodes in parsed snippets")
	}

	mappings := engine.NewMapping()
	mappings.Add(srcDecl, dstDecl)

	srcComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// step 1: initialize",
			StartRow:      5,
			EndRow:        5,
			EnclosingDecl: srcDecl,
			RelativePath:  "body",
		},
		{
			Type:          "comment",
			Text:          "// step 2: execute",
			StartRow:      10,
			EndRow:        10,
			EnclosingDecl: srcDecl,
			RelativePath:  "body",
		},
	}

	dstComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// step 1: initialize",
			StartRow:      7,
			EndRow:        7,
			EnclosingDecl: dstDecl,
			RelativePath:  "body",
		},
		{
			Type:          "comment",
			Text:          "// step 2: execute",
			StartRow:      12,
			EndRow:        12,
			EnclosingDecl: dstDecl,
			RelativePath:  "body",
		},
	}

	res := DiffComments(srcComments, dstComments, mappings)
	if len(res.Actions) != 0 {
		t.Fatalf("expected 0 actions for comments inside renamed function, got %d actions: %+v", len(res.Actions), res.Actions)
	}
	if res.LineMappings[5] != 7 || res.LineMappings[10] != 12 {
		t.Errorf("expected line mappings 5->7, 10->12; got %v", res.LineMappings)
	}
}

func TestDiffCommentsLeadingDocstringRenamed(t *testing.T) {
	srcAST, err := treesitter.Parse([]byte("package main\n\nfunc foo() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.Parse([]byte("package main\n\nfunc bar() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}

	var srcDecl, dstDecl *treesitter.ASTNode
	for _, n := range srcAST.Descendants() {
		if n.Type == "function_declaration" {
			srcDecl = n
			break
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "function_declaration" {
			dstDecl = n
			break
		}
	}
	if srcDecl == nil || dstDecl == nil {
		t.Fatal("failed to find function_declaration nodes in parsed snippets")
	}

	mappings := engine.NewMapping()
	mappings.Add(srcDecl, dstDecl)

	srcComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// CalculateTotal computes total price",
			StartRow:      4,
			EndRow:        4,
			EnclosingDecl: srcDecl,
			RelativePath:  "doc",
		},
	}
	dstComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// CalculateTotal computes total price",
			StartRow:      8,
			EndRow:        8,
			EnclosingDecl: dstDecl,
			RelativePath:  "doc",
		},
	}

	res := DiffComments(srcComments, dstComments, mappings)
	if len(res.Actions) != 0 {
		t.Fatalf("expected 0 actions for docstring attached to renamed function, got %d actions", len(res.Actions))
	}
	if res.LineMappings[4] != 8 {
		t.Errorf("expected line mapping 4->8, got %v", res.LineMappings)
	}
}

func TestDiffCommentsBranchIsolation(t *testing.T) {
	srcAST, err := treesitter.Parse([]byte("package main\n\nfunc foo() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.Parse([]byte("package main\n\nfunc foo() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}

	var srcDecl, dstDecl *treesitter.ASTNode
	for _, n := range srcAST.Descendants() {
		if n.Type == "function_declaration" {
			srcDecl = n
			break
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "function_declaration" {
			dstDecl = n
			break
		}
	}
	if srcDecl == nil || dstDecl == nil {
		t.Fatal("failed to find function_declaration nodes in parsed snippets")
	}

	mappings := engine.NewMapping()
	mappings.Add(srcDecl, dstDecl)

	srcComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// handle error",
			StartRow:      10,
			EndRow:        10,
			EnclosingDecl: srcDecl,
			RelativePath:  "body/if_statement/consequence",
		},
	}
	dstComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// handle error",
			StartRow:      20,
			EndRow:        20,
			EnclosingDecl: dstDecl,
			RelativePath:  "body/if_statement/alternative",
		},
	}

	res := DiffComments(srcComments, dstComments, mappings)
	// Because relative paths differ ("consequence" vs "alternative"), it should not match in Pass 1 LCS
	// Pass 2 handles cross-scope as Delete + Insert (since dist is 10 <= 25)
	if len(res.Actions) != 2 {
		t.Fatalf("expected 2 actions (1 Delete, 1 Insert) across different branches, got %d", len(res.Actions))
	}
}

func TestDiffCommentsUnmappedStrictIsolation(t *testing.T) {
	srcAST, err := treesitter.Parse([]byte("package main\n\nfunc foo() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.Parse([]byte("package main\n\nfunc bar() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}

	var srcDecl, dstDecl *treesitter.ASTNode
	for _, n := range srcAST.Descendants() {
		if n.Type == "function_declaration" {
			srcDecl = n
			break
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "function_declaration" {
			dstDecl = n
			break
		}
	}
	if srcDecl == nil || dstDecl == nil {
		t.Fatal("failed to find function_declaration nodes in parsed snippets")
	}

	// Unmapped declarations (mappings does NOT map srcDecl to dstDecl)
	mappings := engine.NewMapping()

	srcComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// validate inputs",
			StartRow:      10,
			EndRow:        10,
			EnclosingDecl: srcDecl,
			RelativePath:  "body",
		},
	}
	dstComments := []CommentBlock{
		{
			Type:          "comment",
			Text:          "// validate inputs",
			StartRow:      100, // distant row > 25
			EndRow:        100,
			EnclosingDecl: dstDecl,
			RelativePath:  "body",
		},
	}

	res := DiffComments(srcComments, dstComments, mappings)
	if len(res.Actions) != 2 {
		t.Fatalf("expected 2 actions (1 Delete, 1 Insert) for unmapped distant declarations, got %d", len(res.Actions))
	}
	hasDelete := false
	hasInsert := false
	for _, act := range res.Actions {
		if act.Type == actions.Delete {
			hasDelete = true
		}
		if act.Type == actions.Insert {
			hasInsert = true
		}
	}
	if !hasDelete || !hasInsert {
		t.Errorf("expected 1 Delete and 1 Insert action, got: %+v", res.Actions)
	}
}

func TestExtractCommentsInsideFunctionNotDocComment(t *testing.T) {
	src := []byte(`
public class TestClass {
    public void releaseByteBuffer(int ix, byte[] buffer) {
        // 13-Jan-2024, tatu: [core#1186] Replace only if beneficial:
        byte[] oldBuffer = _byteBuffers.get(ix);
    }
}
`)

	ast, err := treesitter.ParseWithLanguage(src, "java")
	if err != nil {
		t.Fatal(err)
	}

	comments := ExtractComments(ast)
	if len(comments) != 1 {
		t.Fatalf("expected 1 comment, got %d", len(comments))
	}
	c := comments[0]
	if c.DeclType != "method_declaration" {
		t.Errorf("expected DeclType to be 'method_declaration', got %q", c.DeclType)
	}
	if c.RelativePath == "doc" {
		t.Errorf("expected RelativePath NOT to be 'doc' for comment inside method body, got %q", c.RelativePath)
	}
}

func TestDiffCommentsCrossBlockFuzzyMatchRejection(t *testing.T) {
	luaCode := []byte("function f()\n    if a then\n        x = 1\n    else\n        y = 2\n    end\nend\n")
	srcAST, err := treesitter.ParseWithLanguage(luaCode, "lua")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.ParseWithLanguage(luaCode, "lua")
	if err != nil {
		t.Fatal(err)
	}

	var declSrc, declDst *treesitter.ASTNode
	var block1Src, block1Dst, block2Src, block2Dst *treesitter.ASTNode
	var stmt1Dst, stmt2Src *treesitter.ASTNode

	for _, n := range srcAST.Descendants() {
		if n.Type == "function_declaration" {
			declSrc = n
		}
		if n.Type == "assignment_statement" {
			for _, c := range n.Children {
				if c.Type == "variable_list" && len(c.Children) > 0 && c.Children[0].Label == "y" {
					stmt2Src = n
					block2Src = n.Parent
				}
				if c.Type == "variable_list" && len(c.Children) > 0 && c.Children[0].Label == "x" {
					block1Src = n.Parent
				}
			}
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "function_declaration" {
			declDst = n
		}
		if n.Type == "assignment_statement" {
			for _, c := range n.Children {
				if c.Type == "variable_list" && len(c.Children) > 0 && c.Children[0].Label == "x" {
					stmt1Dst = n
					block1Dst = n.Parent
				}
				if c.Type == "variable_list" && len(c.Children) > 0 && c.Children[0].Label == "y" {
					block2Dst = n.Parent
				}
			}
		}
	}
	if declSrc == nil || declDst == nil || block1Src == nil || block1Dst == nil || block2Src == nil || block2Dst == nil || stmt2Src == nil || stmt1Dst == nil {
		t.Fatal("failed to find function, blocks, and statements in parsed lua snippets")
	}

	mappings := engine.NewMapping()
	mappings.Add(declSrc, declDst)
	mappings.Add(block1Src, block1Dst)
	mappings.Add(block2Src, block2Dst)

	// Comment in src block 2:
	sc := CommentBlock{
		Text:          "-- TODO: Need to track exact whitespace length for each level.",
		StartRow:      10,
		EnclosingDecl: declSrc,
		AnchorNode:    stmt2Src,
	}

	// Comment in dst block 1 (similar wording, but in a completely different branch!):
	dc := CommentBlock{
		Text:          "-- Track the leading whitespace for each indent level so that we can dedent",
		StartRow:      12,
		EnclosingDecl: declDst,
		AnchorNode:    stmt1Dst,
	}

	res := DiffComments([]CommentBlock{sc}, []CommentBlock{dc}, mappings)
	// Comments in separate control flow branches must not fuzzy-match into an update.
	if len(res.Actions) != 2 {
		t.Fatalf("expected 2 actions (1 Delete, 1 Insert) across different mapped blocks, got %d", len(res.Actions))
	}
	for _, act := range res.Actions {
		if act.Type == actions.Update {
			t.Errorf("expected cross-block fuzzy match to be rejected, but got an Update action")
		}
	}
}

func TestDiffCommentsGlobalBestScorePreventsGreedyTheft(t *testing.T) {
	// sc1 only shares a few generic words with dc (~45% similarity).
	sc1 := CommentBlock{
		Text:     "// means the parent container is intact and the child was simply reordered within it.",
		StartRow: 10,
		ScopeKey: "func_main",
	}

	// sc2 is clearly the right match (~75% similarity).
	sc2 := CommentBlock{
		Text:     "// Delimiter and structural containers (such as parentheses () and blocks {})\n// must never move if no surviving child moves with them into the destination container.",
		StartRow: 25,
		ScopeKey: "func_main",
	}

	dc := CommentBlock{
		Text:     "// Delimiter and structural containers must never move if no surviving child moves with them.",
		StartRow: 30,
		ScopeKey: "func_main",
	}

	res := DiffComments([]CommentBlock{sc1, sc2}, []CommentBlock{dc}, nil)

	// sc2 should take dc as an Update; sc1 gets left behind as a Delete.
	sc1Deleted := false
	sc2Updated := false
	for _, act := range res.Actions {
		if act.Type == actions.Update && act.Node != nil && act.Node.StartRow == uint32(sc2.StartRow) {
			sc2Updated = true
		}
		if act.Type == actions.Delete && act.Node != nil && act.Node.StartRow == uint32(sc1.StartRow) {
			sc1Deleted = true
		}
	}
	if !sc2Updated {
		t.Errorf("expected Update action between sc2 and dc, got actions: %+v", res.Actions)
	}
	if !sc1Deleted {
		t.Errorf("expected Delete action for sc1, got actions: %+v", res.Actions)
	}
}

func TestDiffCommentsAnchorFirstPrecedenceOverUnanchoredExactMatch(t *testing.T) {
	// Make sure an edited comment on a mapped statement isn't stolen by an
	// unmapped deleted statement that happens to share identical text.
	srcAST, err := treesitter.Parse([]byte("package main\n\nfunc main() {\n\ta := 1\n\tb := 2\n}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.Parse([]byte("package main\n\nfunc main() {\n\ta := 1\n}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}

	var stmtSrc1, stmtSrcDeleted, stmtDst1 *treesitter.ASTNode
	for _, n := range srcAST.Descendants() {
		if n.Type == "short_var_declaration" {
			if stmtSrc1 == nil {
				stmtSrc1 = n
			} else if stmtSrcDeleted == nil {
				stmtSrcDeleted = n
			}
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "short_var_declaration" {
			stmtDst1 = n
			break
		}
	}
	if stmtSrc1 == nil || stmtSrcDeleted == nil || stmtDst1 == nil {
		t.Fatal("failed to find short_var_declaration nodes in parsed snippets")
	}

	mappings := engine.NewMapping()
	mappings.Add(stmtSrc1, stmtDst1)

	sc1 := CommentBlock{
		Text:       "//   doB()",
		StartRow:   5,
		ScopeKey:   "func_main",
		AnchorNode: stmtSrc1,
	}
	scDeleted := CommentBlock{
		Text:       "// doB()",
		StartRow:   10,
		ScopeKey:   "func_main",
		AnchorNode: stmtSrcDeleted,
	}
	dc1 := CommentBlock{
		Text:       "// doB()",
		StartRow:   5,
		ScopeKey:   "func_main",
		AnchorNode: stmtDst1,
	}

	res := DiffComments([]CommentBlock{sc1, scDeleted}, []CommentBlock{dc1}, mappings)

	var sc1Updated, scDeletedDeleted bool
	for _, act := range res.Actions {
		if act.Type == actions.Update && act.Node != nil && act.Node.StartRow == uint32(sc1.StartRow) {
			sc1Updated = true
		}
		if act.Type == actions.Delete && act.Node != nil && act.Node.StartRow == uint32(scDeleted.StartRow) {
			scDeletedDeleted = true
		}
	}

	if !sc1Updated {
		t.Errorf("expected sc1 to update to dc1 on mapped anchor, got actions: %+v", res.Actions)
	}
	if !scDeletedDeleted {
		t.Errorf("expected scDeleted to be deleted, got actions: %+v", res.Actions)
	}
}

func TestDiffCommentsAnchorFirstGlobalBestScorePreventsGreedyTheft(t *testing.T) {
	// When multiple comments share the same mapped anchor, the pair with
	// higher similarity should match first, even if the lower similarity
	// comment appears earlier in document order.
	srcAST, err := treesitter.Parse([]byte("package main\n\nfunc main() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}
	dstAST, err := treesitter.Parse([]byte("package main\n\nfunc main() {}\n"), "test.go")
	if err != nil {
		t.Fatal(err)
	}

	var stmtSrc, stmtDst *treesitter.ASTNode
	for _, n := range srcAST.Descendants() {
		if n.Type == "function_declaration" {
			stmtSrc = n
			break
		}
	}
	for _, n := range dstAST.Descendants() {
		if n.Type == "function_declaration" {
			stmtDst = n
			break
		}
	}
	if stmtSrc == nil || stmtDst == nil {
		t.Fatal("failed to find function_declaration nodes in parsed snippets")
	}

	mappings := engine.NewMapping()
	mappings.Add(stmtSrc, stmtDst)

	// sc1 appears first but only has ~45% similarity to dc.
	sc1 := CommentBlock{
		Text:       "// Process incoming request buffer and return formatted output.",
		StartRow:   8,
		ScopeKey:   "func_main",
		AnchorNode: stmtSrc,
	}
	// sc2 appears second but has ~90% similarity to dc.
	sc2 := CommentBlock{
		Text:       "// Handle incoming user request and return formatted output string.",
		StartRow:   9,
		ScopeKey:   "func_main",
		AnchorNode: stmtSrc,
	}

	dc := CommentBlock{
		Text:       "// Handle incoming user request and return formatted output text.",
		StartRow:   9,
		ScopeKey:   "func_main",
		AnchorNode: stmtDst,
	}

	res := DiffComments([]CommentBlock{sc1, sc2}, []CommentBlock{dc}, mappings)

	var sc2Updated, sc1Deleted bool
	for _, act := range res.Actions {
		if act.Type == actions.Update && act.Node != nil && act.Node.Label == "string" && act.Value == "text" {
			sc2Updated = true
		}
		if act.Type == actions.Delete && act.Node != nil && act.Node.Label == sc1.Text {
			sc1Deleted = true
		}
	}

	if !sc2Updated {
		t.Errorf("expected sc2 to update to dc due to higher similarity, got actions: %+v", res.Actions)
	}
	if !sc1Deleted {
		t.Errorf("expected sc1 to be deleted, got actions: %+v", res.Actions)
	}
}

func TestDiffCommentsAnchorFirst_FullEngine(t *testing.T) {
	t.Run("TrailingDelimiterAttachment", func(t *testing.T) {
		oldSrc := `package main

func main() {
	_ = []int{
		1, //   step
	}
	doDeleted() // step
}
`
		newSrc := `package main

func main() {
	_ = []int{
		1, // step
	}
}
`
		oldAST, err := treesitter.Parse([]byte(oldSrc), "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		newAST, err := treesitter.Parse([]byte(newSrc), "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}

		part := engine.NewLinePartition([]byte(oldSrc), []byte(newSrc))
		mr := engine.Match(oldAST, newAST, []byte(oldSrc), []byte(newSrc), part)

		srcComments := ExtractComments(oldAST)
		dstComments := ExtractComments(newAST)

		// Verify trailing comma was skipped during trivia attachment so "//   step" has an AnchorNode.
		var foundTrailingWithAnchor bool
		for _, c := range srcComments {
			if strings.Contains(c.Text, "step") && c.AnchorNode != nil {
				foundTrailingWithAnchor = true
				break
			}
		}
		if !foundTrailingWithAnchor {
			t.Fatalf("expected trailing comment on line ending with comma to attach to an AnchorNode, got %+v", srcComments)
		}

		res := DiffComments(srcComments, dstComments, mr.Mappings)

		var stepUpdated, doDeletedDeleted bool
		for _, act := range res.Actions {
			if act.Type == actions.Update && act.Node != nil && act.Node.StartRow == 4 {
				stepUpdated = true
			}
			if act.Type == actions.Delete && act.Node != nil && strings.Contains(act.Node.Label, "step") && act.Node.StartRow == 6 {
				doDeletedDeleted = true
			}
		}

		if !stepUpdated {
			t.Errorf("expected '//   step' to update to '// step' on mapped anchor, got actions: %+v", res.Actions)
		}
		if !doDeletedDeleted {
			t.Errorf("expected doDeleted's '// step' to be deleted, got actions: %+v", res.Actions)
		}
	})

	t.Run("StatementAnchorPrecedenceOverUnanchoredExactMatch", func(t *testing.T) {
		oldSrc := `package main

func main() {
	x := 1      //   step
	doDeleted() // step
}
`
		newSrc := `package main

func main() {
	x := 1 // step
}
`
		oldAST, err := treesitter.Parse([]byte(oldSrc), "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		newAST, err := treesitter.Parse([]byte(newSrc), "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}

		part := engine.NewLinePartition([]byte(oldSrc), []byte(newSrc))
		mr := engine.Match(oldAST, newAST, []byte(oldSrc), []byte(newSrc), part)

		srcComments := ExtractComments(oldAST)
		dstComments := ExtractComments(newAST)

		res := DiffComments(srcComments, dstComments, mr.Mappings)

		var stepUpdated, doDeletedDeleted bool
		for _, act := range res.Actions {
			if act.Type == actions.Update && act.Node != nil && act.Node.StartRow == 3 {
				stepUpdated = true
			}
			if act.Type == actions.Delete && act.Node != nil && strings.Contains(act.Node.Label, "step") && act.Node.StartRow == 4 {
				doDeletedDeleted = true
			}
		}

		if !stepUpdated {
			t.Errorf("expected 'x := 1' comment to update in-place on mapped anchor, got actions: %+v", res.Actions)
		}
		if !doDeletedDeleted {
			t.Errorf("expected doDeleted's comment to be deleted, got actions: %+v", res.Actions)
		}
	})
}

// TestCleanCommentContent verifies delimiter stripping across all 10 supported languages.
func TestCleanCommentContent(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "double slash line comment", input: "// Hello world", expected: "Hello world"},
		{name: "block comment", input: "/* hello world */", expected: "hello world"},
		{name: "docstring star prefix", input: " * param x", expected: "param x"},
		{name: "python hash comment", input: "# log error", expected: "log error"},
		{name: "lua dash comment", input: "-- lua comment", expected: "lua comment"},
		{name: "triple slash doc comment", input: "/// triple slash", expected: "triple slash"},
		{name: "leading and trailing whitespace", input: "   //  trimmed text   ", expected: "trimmed text"},
		{name: "empty comment", input: "//", expected: ""},
		{name: "empty block comment", input: "/* */", expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cleanCommentContent(tt.input)
			if got != tt.expected {
				t.Errorf("cleanCommentContent(%q) = %q, expected %q", tt.input, got, tt.expected)
			}
		})
	}
}

// TestStringSimilarity_SubstantiveLengthGuard verifies that short comments require exact matching.
func TestStringSimilarity_SubstantiveLengthGuard(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		if sim := stringSimilarity("// ok", "// on"); sim != 0.0 {
			t.Errorf("expected 0.0 for '// ok' vs '// on', got %f", sim)
		}
		if sim := stringSimilarity("// a", "// b"); sim != 0.0 {
			t.Errorf("expected 0.0 for '// a' vs '// b', got %f", sim)
		}
		if sim := stringSimilarity("// ok", "// ok"); sim != 1.0 {
			t.Errorf("expected 1.0 for '// ok' vs '// ok', got %f", sim)
		}
		if sim := stringSimilarity("//", "//"); sim != 0.0 {
			t.Errorf("expected 0.0 for empty comments, got %f", sim)
		}

		sim := stringSimilarity("// TODO: fix", "// TODO: bug")
		if sim < 0.50 {
			t.Errorf("expected similarity >= 0.50 for '// TODO: fix' vs '// TODO: bug', got %f", sim)
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package main

func check() {
	before()
	// ok
	target("unchanged")
	after()
}
`)
		newSrc := []byte(`package main

func check() {
	before()
	// on
	target("unchanged")
	after()
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.ParseErrorCount != 0 || newAST.ParseErrorCount != 0 {
			t.Fatalf("expected parseable snippets, got old=%d new=%d errors", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		match := engine.Match(oldAST, newAST, oldSrc, newSrc, part)

		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"func check()", "func check()",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"before()", "before()",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			`target("unchanged")`, `target("unchanged")`,
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"after()", "after()",
		)

		srcComments := ExtractComments(oldAST)
		dstComments := ExtractComments(newAST)
		if len(srcComments) != 1 || len(dstComments) != 1 {
			t.Fatalf("expected one comment on each side, got src=%d dst=%d", len(srcComments), len(dstComments))
		}
		if srcComments[0].AnchorNode == nil || dstComments[0].AnchorNode == nil {
			t.Fatalf("expected comments to remain anchored, got src=%+v dst=%+v", srcComments[0], dstComments[0])
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(), "target(\"unchanged\")", "target(\"unchanged\")")

		result := DiffComments(srcComments, dstComments, match.Mappings)
		if len(result.Actions) != 2 {
			t.Fatalf("expected delete and insert for short rewritten comments, got %+v", result.Actions)
		}
		var hasDelete, hasInsert bool
		for _, action := range result.Actions {
			hasDelete = hasDelete || action.Type == actions.Delete && action.Node.Label == "// ok"
			hasInsert = hasInsert || action.Type == actions.Insert && action.Node.Label == "// on"
		}
		if !hasDelete || !hasInsert {
			t.Errorf("expected '// ok' delete and '// on' insert, got %+v", result.Actions)
		}
	})
}

// TestDiffComments_WordLevelSingleLine verifies that single-line comment edits
// isolate the modified words and leave surrounding comment syntax unhighlighted.
func TestDiffComments_WordLevelSingleLine(t *testing.T) {
	srcText := "// timeout is 30ms"
	dstText := "// timeout is 60ms"

	srcComments := []CommentBlock{
		{Type: "comment", Text: srcText, StartRow: 5, StartCol: 4, StartByte: 50, EndByte: 50 + uint32(len(srcText)), Language: "go"},
	}
	dstComments := []CommentBlock{
		{Type: "comment", Text: dstText, StartRow: 5, StartCol: 4, StartByte: 50, EndByte: 50 + uint32(len(dstText)), Language: "go"},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 1 {
		t.Fatalf("expected exactly 1 word update action, got %d", len(res.Actions))
	}
	act := res.Actions[0]
	if act.Type != actions.Update {
		t.Fatalf("expected Update action, got %v", act.Type)
	}
	if act.Node.Label != "30ms" {
		t.Errorf("expected update src label '30ms', got %q", act.Node.Label)
	}
	if act.Value != "60ms" {
		t.Errorf("expected update dest value '60ms', got %q", act.Value)
	}
	if act.DestNode == nil || act.DestNode.Label != "60ms" {
		t.Errorf("expected DestNode label '60ms', got %+v", act.DestNode)
	}

	// Verify byte offsets: "// timeout is " is 14 bytes, so "30ms" starts at 50 + 14 = 64
	expectedStart := uint32(50 + 14)
	expectedEnd := expectedStart + 4
	if act.Node.StartByte != expectedStart || act.Node.EndByte != expectedEnd {
		t.Errorf("expected src byte range [%d, %d], got [%d, %d]", expectedStart, expectedEnd, act.Node.StartByte, act.Node.EndByte)
	}
	if act.DestNode.StartByte != expectedStart || act.DestNode.EndByte != expectedEnd {
		t.Errorf("expected dst byte range [%d, %d], got [%d, %d]", expectedStart, expectedEnd, act.DestNode.StartByte, act.DestNode.EndByte)
	}

	// Verify row and column mapping
	if act.Node.StartRow != 5 || act.DestNode.StartRow != 5 {
		t.Errorf("expected row 5 on both nodes, got src %d, dst %d", act.Node.StartRow, act.DestNode.StartRow)
	}
	expectedCol := uint32(4 + 14)
	if act.Node.StartCol != expectedCol || act.DestNode.StartCol != expectedCol {
		t.Errorf("expected col %d on both nodes, got src %d, dst %d", expectedCol, act.Node.StartCol, act.DestNode.StartCol)
	}
	if res.LineMappings[5] != 5 {
		t.Errorf("expected line mapping 5 -> 5, got %v", res.LineMappings)
	}
}

// TestDiffComments_WordLevelMultiLine verifies that modified lines in multiline block
// comments produce fine-grained word updates rather than whole-line updates.
func TestDiffComments_WordLevelMultiLine(t *testing.T) {
	oldComment := "/*\n * Line 1\n * timeout is 30ms\n * Line 3\n */"
	newComment := "/*\n * Line 1\n * timeout is 60ms\n * Line 3\n */"

	srcComments := []CommentBlock{
		{Type: "block_comment", Text: oldComment, StartRow: 10, StartByte: 100, EndByte: 100 + uint32(len(oldComment)), Language: "c"},
	}
	dstComments := []CommentBlock{
		{Type: "block_comment", Text: newComment, StartRow: 10, StartByte: 100, EndByte: 100 + uint32(len(newComment)), Language: "c"},
	}

	res := DiffComments(srcComments, dstComments, nil)
	if len(res.Actions) != 1 {
		t.Fatalf("expected exactly 1 word update action in multiline block, got %d (actions: %+v)", len(res.Actions), res.Actions)
	}
	act := res.Actions[0]
	if act.Type != actions.Update {
		t.Fatalf("expected Update action, got %v", act.Type)
	}
	if act.Node.Label != "30ms" {
		t.Errorf("expected src node label '30ms', got %q", act.Node.Label)
	}
	if act.Value != "60ms" {
		t.Errorf("expected dest value '60ms', got %q", act.Value)
	}
	if act.Node.StartRow != 12 || act.DestNode.StartRow != 12 {
		t.Errorf("expected row 12 for the 3rd line, got src %d, dst %d", act.Node.StartRow, act.DestNode.StartRow)
	}
}

// TestCommentsAcrossLanguages checks doc comment scoping across all languages
// for plain and decorated fields, methods, and functions.
func TestCommentsAcrossLanguages(t *testing.T) {
	langs := []struct {
		lang string
		file string
		src  string
	}{
		{
			lang: "java",
			file: "Test.java",
			src: `class Foo {
    /** Doc comment on field */
    @Deprecated
    private int bar;

    /** Doc comment on method */
    @Override
    public void baz() {}
}`,
		},
		{
			lang: "python",
			file: "test.py",
			src: `# Doc comment on fn 1
def foo():
    pass

# Doc comment on fn 2
@staticmethod
def bar():
    pass
`,
		},
		{
			lang: "typescript",
			file: "test.ts",
			src: `class Foo {
    /** Doc comment on property */
    @Input()
    bar: string;

    /** Doc comment on method */
    @HostListener("click")
    baz() {}
}`,
		},
		{
			lang: "c",
			file: "test.c",
			src: `struct Foo {
    /** Doc comment on field */
    int bar;
};

/** Doc comment on fn */
void baz(void) {}
`,
		},
		{
			lang: "cpp",
			file: "test.cpp",
			src: `struct Foo {
    /** Doc comment on field */
    int bar;
};

/** Doc comment on fn */
int baz() { return 0; }
`,
		},
		{
			lang: "go",
			file: "test.go",
			src: `package main

type Foo struct {
    // Doc comment on field
    Bar int
}

// Doc comment on fn
func Baz() {}
`,
		},
		{
			lang: "zig",
			file: "test.zig",
			src: `const Foo = struct {
    /// Doc comment on field
    bar: i32,

    /// Doc comment on fn
    pub fn baz() void {}
};
`,
		},
		{
			lang: "lua",
			file: "test.lua",
			src: `local obj = {
    -- Doc comment on field
    field = 1,
}

-- Doc comment on fn
function baz()
end
`,
		},
	}

	for _, tc := range langs {
		t.Run(tc.lang, func(t *testing.T) {
			ast, err := treesitter.Parse([]byte(tc.src), tc.file)
			if err != nil {
				t.Fatalf("parse %s: %v", tc.file, err)
			}
			comments := ExtractComments(ast)
			if len(comments) != 2 {
				t.Fatalf("expected 2 comments for %s, got %d", tc.lang, len(comments))
			}
			for i, c := range comments {
				if c.EnclosingDecl == nil {
					t.Errorf("[%s] comment %d: EnclosingDecl should not be nil", tc.lang, i)
				}
				if c.AnchorNode == nil {
					t.Errorf("[%s] comment %d: AnchorNode should not be nil", tc.lang, i)
				}
				if tc.lang != "lua" || i == 1 {
					if c.RelativePath != "doc" {
						t.Errorf("[%s] comment %d: expected RelativePath 'doc', got %q", tc.lang, i, c.RelativePath)
					}
				}
			}
		})
	}
}

func TestAttributedDeclarationCommentScoping(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		src := `pub struct Opt {
    /// The width of decorations.
    #[structopt(short = "w", long = "width")]
    pub width: Option<String>,

    /// Whether to use a pager when displaying output.
    /// default pager is less: this can be altered by setting the environment variables
    #[structopt(long = "paging", default_value = "auto")]
    pub paging_mode: String,
}
`
		ast, err := treesitter.Parse([]byte(src), "test.rs")
		if err != nil {
			t.Fatalf("parse test.rs: %v", err)
		}

		comments := ExtractComments(ast)
		if len(comments) != 3 {
			t.Fatalf("expected 3 comments, got %d", len(comments))
		}

		// Comment 0: "/// The width of decorations."
		c0 := comments[0]
		if c0.EnclosingDecl == nil || c0.EnclosingDecl.Type != "field_declaration" {
			t.Errorf("expected comment 0 EnclosingDecl to be field_declaration, got %v", c0.EnclosingDecl)
		}
		if c0.RelativePath != "doc" {
			t.Errorf("expected comment 0 RelativePath to be 'doc', got %q", c0.RelativePath)
		}
		if c0.AnchorNode == nil || c0.AnchorNode.Type != "field_declaration" {
			t.Errorf("expected comment 0 AnchorNode to be field_declaration, got %v", c0.AnchorNode)
		}

		// Comments 1 & 2: on paging_mode
		for i, ci := range comments[1:3] {
			idx := i + 1
			if ci.EnclosingDecl == nil || ci.EnclosingDecl.Type != "field_declaration" {
				t.Errorf("expected comment %d EnclosingDecl to be field_declaration, got %v", idx, ci.EnclosingDecl)
			}
			if ci.RelativePath != "doc" {
				t.Errorf("expected comment %d RelativePath to be 'doc', got %q", idx, ci.RelativePath)
			}
			if ci.AnchorNode == nil || ci.AnchorNode.Type != "field_declaration" {
				t.Errorf("expected comment %d AnchorNode to be field_declaration, got %v", idx, ci.AnchorNode)
			}
			// Must have a different declaration ID than comment 0 (different fields)
			if ci.EnclosingDecl.ID == c0.EnclosingDecl.ID {
				t.Errorf("comment %d and comment 0 should belong to distinct field declarations, both have ID %d", idx, c0.EnclosingDecl.ID)
			}
		}
	})

	t.Run("RustConstAndInnerDoc", func(t *testing.T) {
		src := `//! Crate docs
const FIRST: u64 = 1;

/// Doc on attributed const
#[allow(dead_code)]
const ATTR_DOC: u64 = 2;

// Plain header on attributed const
#[allow(dead_code)]
const ATTR_PLAIN: u64 = 3;
`
		ast, err := treesitter.Parse([]byte(src), "test.rs")
		if err != nil {
			t.Fatalf("parse test.rs: %v", err)
		}
		if ast.HasError || ast.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got %d", ast.ParseErrorCount)
		}

		comments := ExtractComments(ast)
		if len(comments) != 3 {
			t.Fatalf("expected 3 comments, got %d", len(comments))
		}

		inner := comments[0]
		if inner.RelativePath == "doc" || inner.AnchorNode != nil {
			t.Errorf("expected inner doc comment to avoid binding onto following item, got RelativePath=%q AnchorNode=%v", inner.RelativePath, inner.AnchorNode)
		}

		attrDoc := comments[1]
		if attrDoc.EnclosingDecl == nil || attrDoc.EnclosingDecl.Type != "const_item" {
			t.Errorf("expected outer doc EnclosingDecl=const_item, got %v", attrDoc.EnclosingDecl)
		}
		if attrDoc.RelativePath != "doc" {
			t.Errorf("expected outer doc RelativePath='doc', got %q", attrDoc.RelativePath)
		}
		if attrDoc.AnchorNode == nil || attrDoc.AnchorNode.Type != "const_item" {
			t.Errorf("expected outer doc AnchorNode=const_item, got %v", attrDoc.AnchorNode)
		}

		attrPlain := comments[2]
		if attrPlain.EnclosingDecl != nil {
			t.Errorf("expected plain root comment before attributed const to have nil EnclosingDecl, got %v", attrPlain.EnclosingDecl)
		}
		if attrPlain.RelativePath != "" {
			t.Errorf("expected plain root comment RelativePath='', got %q", attrPlain.RelativePath)
		}
		if attrPlain.AnchorNode == nil || attrPlain.AnchorNode.Type != "attribute_item" {
			t.Errorf("expected plain root comment AnchorNode=attribute_item, got %v", attrPlain.AnchorNode)
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Rust", func(t *testing.T) {
			oldSrc := `pub struct Opt {
    /// The width of underline/overline decorations. Use --width=variable to extend
    #[structopt(short = "w", long = "width")]
    pub width: Option<String>,

    /// Whether to use a pager when displaying output. Options are: auto, always, and never. The
    /// default pager is less: this can be altered by setting the environment variables
    #[structopt(long = "paging", default_value = "auto")]
    pub paging_mode: String,
}
`
			newSrc := `pub struct Opt {
    /// The width of underline/overline decorations. Examples: 72
    // (equivalent to 72 but may be useful if the caller has a variable holding the value 74).
    #[structopt(short = "w", long = "width")]
    pub width: Option<String>,

    /// Whether to use a pager when displaying output. Options are: auto, always, and never.
    #[structopt(long = "paging", default_value = "auto")]
    pub paging_mode: String,
}
`
			oldBytes := []byte(oldSrc)
			newBytes := []byte(newSrc)
			oldAST, err := treesitter.Parse(oldBytes, "test.rs")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			newAST, err := treesitter.Parse(newBytes, "test.rs")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			part := engine.NewLinePartition(oldBytes, newBytes)
			mr := engine.Match(oldAST, newAST, oldBytes, newBytes, part)

			// 1. Enclosing Context: struct Opt must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"pub struct Opt", "pub struct Opt",
			)

			// 2. Surrounding Sequence & Target Declarations: field declarations must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"pub width: Option<String>", "pub width: Option<String>",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"pub paging_mode: String", "pub paging_mode: String",
			)
			srcComments := ExtractComments(oldAST)
			dstComments := ExtractComments(newAST)
			res := DiffComments(srcComments, dstComments, mr.Mappings)

			var foundCrossFieldUpdate bool
			var foundDeletedPagerLine bool
			var foundInsertedWidthLine bool

			for _, act := range res.Actions {
				if act.Type == actions.Update {
					// Make sure the pager comment doesn't pair with the width comment across fields.
					if act.Node != nil && act.DestNode != nil &&
						((strings.Contains(act.Node.Label, "default pager") || strings.Contains(act.Node.Label, "pager")) &&
							(strings.Contains(act.DestNode.Label, "equivalent") || strings.Contains(act.DestNode.Label, "holding"))) {
						foundCrossFieldUpdate = true
					}
				}
				if act.Type == actions.Delete && strings.Contains(act.Node.Label, "default pager") {
					foundDeletedPagerLine = true
				}
				if act.Type == actions.Insert && strings.Contains(act.Node.Label, "equivalent to 72") {
					foundInsertedWidthLine = true
				}
			}

			if foundCrossFieldUpdate {
				t.Errorf("FATAL: false cross-field update detected between pager comment and width comment! Actions: %+v", res.Actions)
			}
			if !foundDeletedPagerLine {
				t.Errorf("expected pager comment line to be emitted as Delete action, got actions: %+v", res.Actions)
			}
			if !foundInsertedWidthLine {
				t.Errorf("expected width comment line to be emitted as Insert action, got actions: %+v", res.Actions)
			}
		})

		t.Run("TypeScript", func(t *testing.T) {
			oldSrc := `class Component {
    /** The width of decorations. */
    @HostListener("click")
    onClick() {
        console.log("clicked");
    }

    /** Options are: auto, always, and never. */
    /** The default pager is less: this can be altered by setting the environment variables */
    @HostListener("keydown")
    onKeydown() {
        console.log("keydown");
    }
}
`
			newSrc := `class Component {
    /** The width of decorations. */
    /** (equivalent to 72 but may be useful if the caller has a variable holding the value 74). */
    @HostListener("click")
    onClick() {
        console.log("clicked");
    }

    /** Options are: auto, always, and never. */
    @HostListener("keydown")
    onKeydown() {
        console.log("keydown");
    }
}
`
			oldBytes := []byte(oldSrc)
			newBytes := []byte(newSrc)
			oldAST, err := treesitter.Parse(oldBytes, "test.ts")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			newAST, err := treesitter.Parse(newBytes, "test.ts")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			part := engine.NewLinePartition(oldBytes, newBytes)
			mr := engine.Match(oldAST, newAST, oldBytes, newBytes, part)

			// 1. Enclosing Context: class Component must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"class Component", "class Component",
			)

			// 2. Surrounding Sequence & Target Declarations: method declarations must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"onClick()", "onClick()",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"onKeydown()", "onKeydown()",
			)
			srcComments := ExtractComments(oldAST)
			dstComments := ExtractComments(newAST)
			res := DiffComments(srcComments, dstComments, mr.Mappings)

			var foundCrossMethodUpdate bool
			var foundDeletedPagerLine bool
			var foundInsertedWidthLine bool

			for _, act := range res.Actions {
				if act.Type == actions.Update {
					if (strings.Contains(act.Node.Label, "default") || strings.Contains(act.Node.Label, "pager")) &&
						(strings.Contains(act.DestNode.Label, "equivalent") || strings.Contains(act.DestNode.Label, "holding")) {
						foundCrossMethodUpdate = true
					}
				}
				if act.Type == actions.Delete && strings.Contains(act.Node.Label, "default pager") {
					foundDeletedPagerLine = true
				}
				if act.Type == actions.Insert && strings.Contains(act.Node.Label, "equivalent to 72") {
					foundInsertedWidthLine = true
				}
			}

			if foundCrossMethodUpdate {
				t.Errorf("FATAL: false cross-method update detected in TypeScript! Actions: %+v", res.Actions)
			}
			if !foundDeletedPagerLine {
				t.Errorf("expected pager comment line to be emitted as Delete action, got actions: %+v", res.Actions)
			}
			if !foundInsertedWidthLine {
				t.Errorf("expected width comment line to be emitted as Insert action, got actions: %+v", res.Actions)
			}
		})

		t.Run("Python", func(t *testing.T) {
			oldSrc := `class Controller:
    # The width of decorations.
    @app.route("/first")
    def handle_first(self):
        return "first"

    # Options are: auto, always, and never.
    # The default pager is less: this can be altered by setting the environment variables
    @app.route("/second")
    def handle_second(self):
        return "second"
`
			newSrc := `class Controller:
    # The width of decorations.
    # (equivalent to 72 but may be useful if the caller has a variable holding the value 74).
    @app.route("/first")
    def handle_first(self):
        return "first"

    # Options are: auto, always, and never.
    @app.route("/second")
    def handle_second(self):
        return "second"
`
			oldBytes := []byte(oldSrc)
			newBytes := []byte(newSrc)
			oldAST, err := treesitter.Parse(oldBytes, "test.py")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			newAST, err := treesitter.Parse(newBytes, "test.py")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			part := engine.NewLinePartition(oldBytes, newBytes)
			mr := engine.Match(oldAST, newAST, oldBytes, newBytes, part)

			// 1. Enclosing Context: class Controller must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"class Controller:", "class Controller:",
			)

			// 2. Surrounding Sequence & Target Declarations: method declarations must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"def handle_first(self):", "def handle_first(self):",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"def handle_second(self):", "def handle_second(self):",
			)

			srcComments := ExtractComments(oldAST)
			dstComments := ExtractComments(newAST)
			res := DiffComments(srcComments, dstComments, mr.Mappings)

			var foundCrossMethodUpdate bool
			var foundDeletedPagerLine bool
			var foundInsertedWidthLine bool

			for _, act := range res.Actions {
				if act.Type == actions.Update {
					if (strings.Contains(act.Node.Label, "default") || strings.Contains(act.Node.Label, "pager")) &&
						(strings.Contains(act.DestNode.Label, "equivalent") || strings.Contains(act.DestNode.Label, "holding")) {
						foundCrossMethodUpdate = true
					}
				}
				if act.Type == actions.Delete && strings.Contains(act.Node.Label, "default pager") {
					foundDeletedPagerLine = true
				}
				if act.Type == actions.Insert && strings.Contains(act.Node.Label, "equivalent to 72") {
					foundInsertedWidthLine = true
				}
			}

			if foundCrossMethodUpdate {
				t.Errorf("FATAL: false cross-method update detected in Python! Actions: %+v", res.Actions)
			}
			if !foundDeletedPagerLine {
				t.Errorf("expected pager comment line to be emitted as Delete action, got actions: %+v", res.Actions)
			}
			if !foundInsertedWidthLine {
				t.Errorf("expected width comment line to be emitted as Insert action, got actions: %+v", res.Actions)
			}
		})

		t.Run("Zig", func(t *testing.T) {
			oldSrc := `const Config = struct {
    /// The width of decorations.
    width: u32,

    /// Options are: auto, always, and never.
    /// The default pager is less: this can be altered by setting the environment variables
    paging: []const u8,
};
`
			newSrc := `const Config = struct {
    /// The width of decorations.
    /// (equivalent to 72 but may be useful if the caller has a variable holding the value 74).
    width: u32,

    /// Options are: auto, always, and never.
    paging: []const u8,
};
`
			oldBytes := []byte(oldSrc)
			newBytes := []byte(newSrc)
			oldAST, err := treesitter.Parse(oldBytes, "test.zig")
			if err != nil {
				t.Fatalf("parse oldSrc: %v", err)
			}
			newAST, err := treesitter.Parse(newBytes, "test.zig")
			if err != nil {
				t.Fatalf("parse newSrc: %v", err)
			}

			part := engine.NewLinePartition(oldBytes, newBytes)
			mr := engine.Match(oldAST, newAST, oldBytes, newBytes, part)

			// 1. Enclosing Context: struct Config must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"const Config = struct", "const Config = struct",
			)

			// 2. Surrounding Sequence & Target Declarations: field declarations must map in place
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"width: u32", "width: u32",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldBytes, newBytes, mr.Mappings.Src(),
				"paging: []const u8", "paging: []const u8",
			)

			srcComments := ExtractComments(oldAST)
			dstComments := ExtractComments(newAST)
			res := DiffComments(srcComments, dstComments, mr.Mappings)

			var foundCrossFieldUpdate bool
			var foundDeletedPagerLine bool
			var foundInsertedWidthLine bool

			for _, act := range res.Actions {
				if act.Type == actions.Update {
					if (strings.Contains(act.Node.Label, "default") || strings.Contains(act.Node.Label, "pager")) &&
						(strings.Contains(act.DestNode.Label, "equivalent") || strings.Contains(act.DestNode.Label, "holding")) {
						foundCrossFieldUpdate = true
					}
				}
				if act.Type == actions.Delete && strings.Contains(act.Node.Label, "default pager") {
					foundDeletedPagerLine = true
				}
				if act.Type == actions.Insert && strings.Contains(act.Node.Label, "equivalent to 72") {
					foundInsertedWidthLine = true
				}
			}

			if foundCrossFieldUpdate {
				t.Errorf("FATAL: false cross-field update detected in Zig! Actions: %+v", res.Actions)
			}
			if !foundDeletedPagerLine {
				t.Errorf("expected pager comment line to be emitted as Delete action, got actions: %+v", res.Actions)
			}
			if !foundInsertedWidthLine {
				t.Errorf("expected width comment line to be emitted as Insert action, got actions: %+v", res.Actions)
			}
		})
	})
}

func TestDiffCommentsAnchorIsolation(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package main

func checkRecovery(u1, u2 *Node, r *Rules) bool {
	before()

	// An empty delimited container must only pair with an empty counterpart;
	// otherwise the sibling LCS tie-break assigns its frame to an unrelated
	// empty sibling.
	if r != nil && r.IsDelimited(u1) {
		if len(u1) != len(u2) {
			return false
		}
	}

	after()
	return true
}
`)
		newSrc := []byte(`package main

func checkRecovery(u1, u2 *Node, r *Rules) bool {
	before()

	isDelim1 := r != nil && r.IsDelimited(u1)
	isDelim2 := r != nil && r.IsDelimited(u2)
	if isDelim1 != isDelim2 {
		return false
	}
	if isDelim1 && isDelim2 {
		// An empty delimited container must only pair with an empty counterpart;
		// otherwise the sibling LCS tie-break assigns its frame to an unrelated
		// empty sibling.
		if len(u1) != len(u2) {
			return false
		}
	}

	after()
	return true
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.ParseErrorCount != 0 || newAST.ParseErrorCount != 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		match := engine.Match(oldAST, newAST, oldSrc, newSrc, part)

		// 1. Enclosing context
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"func checkRecovery", "func checkRecovery",
		)

		// 2. Surrounding sequence
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"before()", "before()",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"after()", "after()",
		)

		// 3. Inner if moved into the new block
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, match.Mappings.Src(),
			"if len(u1) != len(u2)", "if len(u1) != len(u2)", "if_statement",
		)

		// 4. Verify comments extraction & diffing
		srcComments := ExtractComments(oldAST)
		dstComments := ExtractComments(newAST)
		if len(srcComments) != 3 || len(dstComments) != 3 {
			t.Fatalf("expected 3 comment blocks on each side, got src=%d dst=%d", len(srcComments), len(dstComments))
		}

		// In source, comments attach to outer if
		outerIfSrc, err := testutil.FindNodeByText(oldAST, oldSrc, "if r != nil && r.IsDelimited(u1)", "if_statement")
		if err != nil {
			t.Fatalf("failed to find outer if in source: %v", err)
		}
		for i, c := range srcComments {
			if c.AnchorNode != outerIfSrc {
				t.Errorf("expected srcComments[%d] anchor to be outer if, got %+v", i, c.AnchorNode)
			}
		}
		// In dest, comments attach to inner if
		innerIfDst, err := testutil.FindNodeByText(newAST, newSrc, "if len(u1) != len(u2)", "if_statement")
		if err != nil {
			t.Fatalf("failed to find inner if in dest: %v", err)
		}
		for i, c := range dstComments {
			if c.AnchorNode != innerIfDst {
				t.Errorf("expected dstComments[%d] anchor to be inner if, got %+v", i, c.AnchorNode)
			}
		}

		result := DiffComments(srcComments, dstComments, match.Mappings)
		if len(result.Actions) != 6 {
			t.Fatalf("expected 6 actions (3 Delete, 3 Insert), got %d actions: %+v", len(result.Actions), result.Actions)
		}

		var deleteCount, insertCount int
		for _, act := range result.Actions {
			if act.Type == actions.Delete && strings.Contains(act.Node.Label, "delimited container") {
				deleteCount++
			}
			if act.Type == actions.Insert && strings.Contains(act.Node.Label, "delimited container") {
				insertCount++
			}
		}
		if deleteCount != 1 || insertCount != 1 {
			t.Errorf("expected 1 Delete and 1 Insert action for header comment, got del=%d ins=%d", deleteCount, insertCount)
		}
		if len(result.LineMappings) != 0 {
			t.Errorf("expected 0 line mappings for comment attaching to different AST, got: %v", result.LineMappings)
		}
	})
}

func TestDiffCommentsAnchorDeletedOrRewritten(t *testing.T) {
	t.Run("FullEngine_DeletedImportAnchorAtFileRoot", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		oldSrc := []byte(`/// This module applies rewrite rules to the command line options, in order to
/// 1. Express deprecated usages in the new non-deprecated form
/// 2. Implement options such as --raw which are defined to be equivalent to some set of
///    other options.
use std::process;

use structopt::clap;
use crate::cli;
`)
		newSrc := []byte(`/// This module applies rewrite rules to the command line options, in order to
/// 1. Express deprecated usages in the new non-deprecated form
/// 2. Implement options such as --raw which are defined to be equivalent to some set of
///    other options.
use structopt::clap;
use crate::cli;
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.rs")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.rs")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// Surviving use declarations map in place
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"use structopt::clap;", "use structopt::clap;",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"use crate::cli;", "use crate::cli;",
		)

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		if len(oldComments) != 4 || len(newComments) != 4 {
			t.Fatalf("expected 4 comments on each side, got old=%d new=%d", len(oldComments), len(newComments))
		}

		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		if len(diffRes.Actions) != 0 {
			t.Errorf("expected 0 actions for identical file-level doc comment above deleted import, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) == 0 {
			t.Errorf("expected line mappings to be populated for matching comment, got none")
		}
	})

	t.Run("FullEngine_DeletedGroupedImportAnchor_Go", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		oldSrc := []byte(`package main

import (
	// Format and I/O utilities
	"fmt"
	"io"
	"os"
)

func main() {
	_ = io.EOF
	_ = os.Args
}
`)
		newSrc := []byte(`package main

import (
	// Format and I/O utilities
	"io"
	"os"
)

func main() {
	_ = io.EOF
	_ = os.Args
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// Surviving import specs map in place
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(), `"io"`, `"io"`, "import_spec")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(), `"os"`, `"os"`, "import_spec")

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		if len(oldComments) != 1 || len(newComments) != 1 {
			t.Fatalf("expected 1 comment on each side, got old=%d new=%d", len(oldComments), len(newComments))
		}

		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		if len(diffRes.Actions) != 0 {
			t.Errorf("expected 0 actions for identical comment inside grouped import after deleting first spec, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) == 0 {
			t.Errorf("expected line mappings to be populated for matching comment, got none")
		}
	})

	t.Run("FullEngine_CommentMovedBetweenSurvivingImports_PreservesPR356", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		oldSrc := []byte(`package main

import (
	// Helpers
	"fmt"
	"os"
)

func main() {
	_ = fmt.Println
	_ = os.Args
}
`)
		newSrc := []byte(`package main

import (
	"fmt"
	// Helpers
	"os"
)

func main() {
	_ = fmt.Println
	_ = os.Args
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		// Both imports survive and map to each other
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(), `"fmt"`, `"fmt"`, "import_spec")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(), `"os"`, `"os"`, "import_spec")

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		if len(oldComments) != 1 || len(newComments) != 1 {
			t.Fatalf("expected 1 comment on each side, got old=%d new=%d", len(oldComments), len(newComments))
		}

		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		// When a comment moves between surviving imports, PR #356 mandates that it must NOT
		// pair silently without highlights. It must emit delete + insert actions.
		if len(diffRes.Actions) != 2 {
			t.Errorf("expected 2 actions (delete + insert) when comment moves between surviving imports, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) != 0 {
			t.Errorf("expected 0 line mappings for moved comment across surviving imports, got %v", diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_FuzzyCommentNotMatchedAcrossImports", func(t *testing.T) {
		oldSrc := []byte(`package main

import (
	// Database connection pool
	"database/sql"
)
`)
		newSrc := []byte(`package main

import (
	// Database connector pool
	"net/http"
)
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)

		// Fuzzy comments on distinct imports must not cross-pair with false word-level update actions.
		for _, act := range diffRes.Actions {
			if act.Type == actions.Update {
				t.Errorf("unexpected word-level update action across different imports: %+v", act)
			}
		}
		if len(diffRes.Actions) != 2 {
			t.Errorf("expected 2 actions (delete + insert) for edited comment on different imports, got %d", len(diffRes.Actions))
		}
	})
}

func TestDiffCommentsBlankLineAndSiblingContinuity(t *testing.T) {
	t.Run("FullEngine_BlankLineHeaderAboveInsertedImport_Rust", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		oldSrc := []byte(`// Emit per-line diff metadata as an OSC sequence.
// Gated on the OSC1717 environment variable.
// Unrecognized terminals skip it harmlessly.

use std::io::{self, Write};
use std::sync::OnceLock;

const SUPPORTED_VERSION: u32 = 1;

fn pick_version(advertised: &str) -> Option<u32> {
    advertised.split(',').filter_map(|v| v.trim().parse::<u32>().ok()).max()
}
`)
		newSrc := []byte(`// Emit per-line diff metadata as an OSC sequence.
// Gated on the OSC1717 environment variable.
// Unrecognized terminals skip it harmlessly.

use std::collections::VecDeque;
use std::io::{self, Write};
use std::sync::OnceLock;

const SUPPORTED_VERSION: u32 = 1;

fn pick_version(advertised: &str) -> Option<u32> {
    advertised.split(',').filter_map(|v| v.trim().parse::<u32>().ok()).max()
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.rs")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.rs")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		fnOld, err := testutil.FindNodeByText(oldAST, oldSrc, "fn pick_version(advertised: &str) -> Option<u32>", "function_item")
		if err != nil || !r.IsDeclaration(fnOld.Type) {
			t.Fatalf("expected function_item declaration: %v", err)
		}
		useOld, err := testutil.FindNodeByText(oldAST, oldSrc, "use std::io::{self, Write};", "use_declaration")
		if err != nil || !r.IsImport(useOld.Type) {
			t.Fatalf("expected use_declaration import: %v", err)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"fn pick_version(advertised: &str) -> Option<u32>", "fn pick_version(advertised: &str) -> Option<u32>",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"const SUPPORTED_VERSION: u32 = 1;", "const SUPPORTED_VERSION: u32 = 1;",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"use std::io::{self, Write};", "use std::io::{self, Write};",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"use std::sync::OnceLock;", "use std::sync::OnceLock;",
		)
		testutil.AssertUnmappedText(t, newAST, newSrc, matchResult.Mappings.Dst(), "use std::collections::VecDeque;", "use_declaration")

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		if len(oldComments) != 3 || len(newComments) != 3 {
			t.Fatalf("expected 3 comments on each side, got old=%d new=%d", len(oldComments), len(newComments))
		}
		for i, c := range oldComments {
			if c.AnchorNode != nil {
				t.Errorf("expected blank-line-separated old comment %d to have nil AnchorNode, got %+v", i, c.AnchorNode)
			}
		}

		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		if len(diffRes.Actions) != 0 {
			t.Errorf("expected 0 actions for unchanged blank-line file header above inserted import, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) != 3 {
			t.Errorf("expected 3 line mappings for header lines, got %v", diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_InsertedRootImportNoBlankLine_Rust", func(t *testing.T) {
		oldSrc := []byte(`/// Standard library imports.
/// Keep sorted alphabetically.
use std::io::{self, Write};

fn run() {
    let _ = io::stdout().flush();
}
`)
		newSrc := []byte(`/// Standard library imports.
/// Keep sorted alphabetically.
use std::collections::VecDeque;
use std::io::{self, Write};

fn run() {
    let _ = io::stdout().flush();
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.rs")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.rs")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"fn run()", "fn run()",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"use std::io::{self, Write};", "use std::io::{self, Write};",
		)
		testutil.AssertUnmappedText(t, newAST, newSrc, matchResult.Mappings.Dst(), "use std::collections::VecDeque;", "use_declaration")

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		if len(diffRes.Actions) != 0 {
			t.Errorf("expected 0 actions for unchanged comment directly above inserted root import, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) != 2 {
			t.Errorf("expected 2 line mappings, got %v", diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_DeletedOnlyImportAboveDeclaration_Rust", func(t *testing.T) {
		oldSrc := []byte(`// File header comment.
// Applies to the whole module.

use std::io;

fn keep(val: i32) -> i32 {
    val + 1
}
`)
		newSrc := []byte(`// File header comment.
// Applies to the whole module.

fn keep(val: i32) -> i32 {
    val + 1
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.rs")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.rs")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"fn keep(val: i32) -> i32", "fn keep(val: i32) -> i32",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"val + 1", "val + 1",
		)
		testutil.AssertUnmappedText(t, oldAST, oldSrc, matchResult.Mappings.Src(), "use std::io;", "use_declaration")

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		if len(diffRes.Actions) != 0 {
			t.Errorf("expected 0 actions for blank-line file header after deleting only import, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) != 2 {
			t.Errorf("expected 2 line mappings, got %v", diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_BlankLineSectionCommentInBody_Go", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		oldSrc := []byte(`package main

func process(input int) int {
	// Section: normalize input.

	x := compute(input)
	return finalize(x)
}
`)
		newSrc := []byte(`package main

func process(input int) int {
	// Section: normalize input.

	pre := validate(input)
	x := compute(input)
	return finalize(x)
}
`)

		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old source: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new source: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		matchResult := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if matchResult == nil || matchResult.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		fnOld, err := testutil.FindNodeByText(oldAST, oldSrc, "func process(input int) int", "function_declaration")
		if err != nil || !r.IsDeclaration(fnOld.Type) {
			t.Fatalf("expected function_declaration: %v", err)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"func process(input int) int", "func process(input int) int",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"return finalize(x)", "return finalize(x)",
		)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, matchResult.Mappings.Src(),
			"x := compute(input)", "x := compute(input)",
		)

		oldComments := ExtractComments(oldAST)
		newComments := ExtractComments(newAST)
		diffRes := DiffComments(oldComments, newComments, matchResult.Mappings)
		if len(diffRes.Actions) != 0 {
			t.Errorf("expected 0 actions for blank-line section comment in function body, got %d actions: %+v", len(diffRes.Actions), diffRes.Actions)
		}
		if len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 1 line mapping, got %v", diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_AdjacentBodyCommentInsertedAndDeletedStmt_Rust", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		t.Run("InsertedBeforeSurvivingStmt", func(t *testing.T) {
			oldSrc := []byte(`fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let x = compute(val);
    finalize(x)
}
`)
			newSrc := []byte(`fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let pre = validate(val);
    let x = compute(val);
    finalize(x)
}
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.rs")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.rs")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors")
			}

			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "fn process(val: i32) -> i32", "function_item")
			if err != nil || !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected function_item: %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(),
				"let x = compute(val);", "let x = compute(val);",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(),
				"finalize(x)", "finalize(x)",
			)

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 {
				t.Errorf("expected 0 actions when statement is inserted directly under body comment, got %+v", diffRes.Actions)
			}
			if len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 1 line mapping, got %v", diffRes.LineMappings)
			}
		})

		t.Run("DeletedAttachedStmt", func(t *testing.T) {
			oldSrc := []byte(`fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let dead = legacy(val);
    let y = finalize(val);
    y
}
`)
			newSrc := []byte(`fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let y = finalize(val);
    y
}
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.rs")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.rs")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors")
			}

			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(),
				"fn process(val: i32) -> i32", "fn process(val: i32) -> i32",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(),
				"let y = finalize(val);", "let y = finalize(val);",
			)
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "let dead = legacy(val);", "let_declaration")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 {
				t.Errorf("expected 0 actions when deleted statement leaves body comment before next surviving sibling, got %+v", diffRes.Actions)
			}
			if len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 1 line mapping, got %v", diffRes.LineMappings)
			}
		})

		t.Run("MovedAcrossSurvivingStmtStillHighlights", func(t *testing.T) {
			oldSrc := []byte(`fn process() {
    // Note
    old_call();
    keep();
}
`)
			newSrc := []byte(`fn process() {
    keep();
    // Note
    new_call();
}
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.rs")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.rs")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
			}
			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "fn process()", "function_item")
			if err != nil || !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected function_item: %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(),
				"fn process()", "fn process()",
			)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(),
				"keep();", "keep();",
			)

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 {
				t.Errorf("expected 2 actions (Delete + Insert) when comment moved across keep(), got %+v", diffRes.Actions)
			}
			if len(diffRes.LineMappings) != 0 {
				t.Errorf("expected 0 line mappings for relocated comment across keep(), got %v", diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_DeletedPrecedingSiblingDoesNotStealEditedAnchorComment_Go", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		oldSrc := []byte(`package main

func main() {
	dead() // step
	x := 1 // step v1
	use(x)
}
`)
		newSrc := []byte(`package main

func main() {
	x := 1 // step
	use(x)
}
`)
		oldAST, err := treesitter.Parse(oldSrc, "old.go")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.go")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "func main()", "function_declaration")
		if err != nil || !r.IsDeclaration(fnNode.Type) {
			t.Fatalf("expected function_declaration: %v", err)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "func main()", "func main()")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "x := 1", "x := 1")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "use(x)", "use(x)")
		testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "dead()")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		var deletedDead, editedX bool
		for _, act := range diffRes.Actions {
			if act.Type == actions.Delete && act.Node != nil && act.Node.StartRow == 3 && act.Node.Label == "// step" {
				deletedDead = true
			}
			if act.Type == actions.Delete && act.Node != nil && act.Node.StartRow == 4 && strings.TrimSpace(act.Node.Label) == "v1" {
				editedX = true
			}
		}
		if !deletedDead || !editedX || len(diffRes.Actions) != 2 {
			t.Errorf("expected dead() comment deleted and x := 1 comment word-diffed in place, got %+v", diffRes.Actions)
		}
	})

	t.Run("FullEngine_FloatingCommentJumpingSurvivingSiblingHighlights_Rust", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		for _, tc := range []struct {
			name   string
			newCmt string
		}{
			{name: "ExactText", newCmt: "// Section A"},
			{name: "EditedText", newCmt: "// Section B"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				oldSrc := []byte(`fn process() {
    // Section A

    keep();
}
`)
				newSrc := []byte("fn process() {\n    keep();\n\n    " + tc.newCmt + "\n}\n")

				oldAST, err := treesitter.Parse(oldSrc, "old.rs")
				if err != nil {
					t.Fatalf("parse old: %v", err)
				}
				newAST, err := treesitter.Parse(newSrc, "new.rs")
				if err != nil {
					t.Fatalf("parse new: %v", err)
				}
				if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
					t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
				}

				part := engine.NewLinePartition(oldSrc, newSrc)
				mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
				if mr == nil || mr.Mappings == nil {
					t.Fatal("Match returned nil")
				}

				fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "fn process()", "function_item")
				if err != nil || !r.IsDeclaration(fnNode.Type) {
					t.Fatalf("expected function_item: %v", err)
				}
				testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn process()", "fn process()")
				testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "keep();", "keep();")

				diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
				if len(diffRes.Actions) != 2 || diffRes.Actions[0].Type != actions.Delete || diffRes.Actions[1].Type != actions.Insert {
					t.Errorf("expected Delete+Insert for floating comment crossing keep(), got %+v", diffRes.Actions)
				}
				if len(diffRes.LineMappings) != 0 {
					t.Errorf("expected 0 line mappings, got %v", diffRes.LineMappings)
				}
			})
		}
	})

	t.Run("FullEngine_BlankLineToAttachedTransition_Rust", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		t.Run("SameStatementBlankLineRemovedStaysContext", func(t *testing.T) {
			oldSrc := []byte(`fn process() {
    // Note

    keep();
}
`)
			newSrc := []byte(`fn process() {
    // Note
    keep();
}
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.rs")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.rs")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors")
			}

			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "fn process()", "function_item")
			if err != nil || !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected function_item: %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "keep();", "keep();")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected blank line removal above keep() to stay context, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("MovedAcrossSurvivingStmtOntoNewStmtHighlights", func(t *testing.T) {
			oldSrc := []byte(`fn process() {
    // Note

    keep();
}
`)
			newSrc := []byte(`fn process() {
    keep();
    // Note
    new_call();
}
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.rs")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.rs")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors")
			}

			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn process()", "fn process()")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "keep();", "keep();")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "new_call();")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when floating comment crosses keep(), got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_RootImportMovedAcrossSurvivingImports_Rust", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		oldSrc := []byte(`// Helpers
use std::io;
use std::fs;
`)
		newSrc := []byte(`use std::io;
use std::fs;
// Helpers
use std::net;
`)
		oldAST, err := treesitter.Parse(oldSrc, "old.rs")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.rs")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors")
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		useIO, err := testutil.FindNodeByText(oldAST, oldSrc, "use std::io;", "use_declaration")
		if err != nil || !r.IsImport(useIO.Type) {
			t.Fatalf("expected use_declaration: %v", err)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "use std::io;", "use std::io;")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "use std::fs;", "use std::fs;")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "use std::net;", "use_declaration")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert when root import comment jumps surviving imports, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_MidBlockBodyCommentContinuity_Lua", func(t *testing.T) {
		r := rules.Get("lua")
		if r == nil {
			t.Fatal("missing lua rules")
		}

		t.Run("BlankLineToAttachedWithInsertedStmt", func(t *testing.T) {
			oldSrc := []byte(`local function run(rpc_sync)
  setup()

  -- now dp receive config from cp, so dp should be ready
  skip_rpc_sync("ok")
  finish()
end
`)
			newSrc := []byte(`local function run(rpc_sync)
  setup()

  -- now dp receive config from cp, so dp should be ready
  local it_rpc = rpc_sync == "off"
  skip_rpc_sync("ok")
  finish()
end
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.lua")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.lua")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors")
			}

			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "local function run(rpc_sync)", "function_declaration")
			if err != nil || !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected function_declaration: %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "setup()", "setup()")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `skip_rpc_sync("ok")`, `skip_rpc_sync("ok")`)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "finish()", "finish()")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), `local it_rpc = rpc_sync == "off"`)

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping in Lua block, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("MovedAcrossSurvivingStmtStillHighlights", func(t *testing.T) {
			oldSrc := []byte(`local function run()
  setup()
  -- Note
  old_call()
  keep()
end
`)
			newSrc := []byte(`local function run()
  setup()
  keep()
  -- Note
  new_call()
end
`)
			oldAST, err := treesitter.Parse(oldSrc, "old.lua")
			if err != nil {
				t.Fatalf("parse old: %v", err)
			}
			newAST, err := treesitter.Parse(newSrc, "new.lua")
			if err != nil {
				t.Fatalf("parse new: %v", err)
			}
			if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
				t.Fatalf("expected 0 parse errors")
			}

			part := engine.NewLinePartition(oldSrc, newSrc)
			mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "setup()", "setup()")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "keep()", "keep()")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when Lua comment jumps keep(), got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_MidBlockBodyCommentContinuity_Python", func(t *testing.T) {
		r := rules.Get("python")
		if r == nil {
			t.Fatal("missing python rules")
		}

		oldSrc := []byte(`def process(val):
    setup(val)
    # Prepare normalized values.
    x = compute(val)
    return finalize(x)
`)
		newSrc := []byte(`def process(val):
    setup(val)
    # Prepare normalized values.
    pre = validate(val)
    x = compute(val)
    return finalize(x)
`)
		oldAST, err := treesitter.Parse(oldSrc, "old.py")
		if err != nil {
			t.Fatalf("parse old: %v", err)
		}
		newAST, err := treesitter.Parse(newSrc, "new.py")
		if err != nil {
			t.Fatalf("parse new: %v", err)
		}
		if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
			t.Fatalf("expected 0 parse errors")
		}

		part := engine.NewLinePartition(oldSrc, newSrc)
		mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}

		fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "def process(val):", "function_definition")
		if err != nil || !r.IsDeclaration(fnNode.Type) {
			t.Fatalf("expected function_definition: %v", err)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "setup(val)", "setup(val)")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "x = compute(val)", "x = compute(val)")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "return finalize(x)", "return finalize(x)")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "pre = validate(val)")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping in Python block, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootImportCommentContinuity_Zig", func(t *testing.T) {
		r := rules.Get("zig")
		if r == nil {
			t.Fatal("missing zig rules")
		}

		oldSrc := []byte(`// Helpers
const std = @import("std");

pub fn main() void {
    std.debug.print("hi\n", .{});
}
`)
		newSrc := []byte(`// Helpers
const builtin = @import("builtin");
const std = @import("std");

pub fn main() void {
    std.debug.print("hi\n", .{});
}
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.zig", "new.zig", oldSrc, newSrc)

		fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "pub fn main() void", "function_declaration")
		if err != nil {
			t.Fatalf("find function_declaration: %v", err)
		}
		if !r.IsDeclaration(fnNode.Type) {
			t.Fatalf("expected declaration, got %q", fnNode.Type)
		}
		stdNode, err := testutil.FindNodeByText(oldAST, oldSrc, `const std = @import("std");`, "variable_declaration")
		if err != nil {
			t.Fatalf("find variable_declaration: %v", err)
		}
		if !r.IsLocalVarDeclaration(stdNode.Type) {
			t.Fatalf("expected local var declaration, got %q", stdNode.Type)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "pub fn main() void", "pub fn main() void")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `std.debug.print("hi\n", .{});`, `std.debug.print("hi\n", .{});`)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `const std = @import("std");`, `const std = @import("std");`)
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), `const builtin = @import("builtin");`, "variable_declaration")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping for Zig root import comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootImportCommentContinuity_Lua", func(t *testing.T) {
		r := rules.Get("lua")
		if r == nil {
			t.Fatal("missing lua rules")
		}

		oldSrc := []byte(`-- Helpers
local io = require("io")

local function main()
  io.write("hi\n")
end
`)
		newSrc := []byte(`-- Helpers
local os = require("os")
local io = require("io")

local function main()
  io.write("hi\n")
end
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", oldSrc, newSrc)

		fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "local function main()", "function_declaration")
		if err != nil {
			t.Fatalf("find function_declaration: %v", err)
		}
		if !r.IsDeclaration(fnNode.Type) {
			t.Fatalf("expected declaration, got %q", fnNode.Type)
		}
		ioNode, err := testutil.FindNodeByText(oldAST, oldSrc, `local io = require("io")`, "variable_declaration")
		if err != nil {
			t.Fatalf("find variable_declaration: %v", err)
		}
		if !r.IsLocalVarDeclaration(ioNode.Type) {
			t.Fatalf("expected local var declaration, got %q", ioNode.Type)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "local function main()", "local function main()")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `io.write("hi\n")`, `io.write("hi\n")`)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `local io = require("io")`, `local io = require("io")`)
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), `local os = require("os")`, "variable_declaration")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping for Lua root import comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootImportCommentContinuity_Go_TrailingInlineDoesNotSteal", func(t *testing.T) {
		r := rules.Get("go")
		if r == nil {
			t.Fatal("missing go rules")
		}

		oldSrc := []byte(`package main

import (
	"fmt" // Helpers
)

func main() {
	_ = fmt.Println
}
`)
		newSrc := []byte(`package main

import (
	"os" // Helpers
	"fmt"
)

func main() {
	_ = fmt.Println
}
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)

		fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "func main()", "function_declaration")
		if err != nil {
			t.Fatalf("find function_declaration: %v", err)
		}
		if !r.IsDeclaration(fnNode.Type) {
			t.Fatalf("expected declaration, got %q", fnNode.Type)
		}
		fmtNode, err := testutil.FindNodeByText(oldAST, oldSrc, `"fmt"`, "import_spec")
		if err != nil {
			t.Fatalf("find import_spec: %v", err)
		}
		if !r.IsImport(fmtNode.Type) {
			t.Fatalf("expected import node, got %q", fmtNode.Type)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "func main()", "func main()")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "_ = fmt.Println", "_ = fmt.Println")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `"fmt"`, `"fmt"`, "import_spec")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), `"os"`, "import_spec")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert when Go trailing inline comment moves onto preceding insert, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootStatementCommentContinuity_Python", func(t *testing.T) {
		r := rules.Get("python")
		if r == nil {
			t.Fatal("missing python rules")
		}

		t.Run("InsertUnderComment", func(t *testing.T) {
			oldSrc := []byte(`# Configuration
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`)
			newSrc := []byte(`# Configuration
DEFAULT_PORT = 8080
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "def run():", "function_definition")
			if err != nil {
				t.Fatalf("find function_definition: %v", err)
			}
			if !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected declaration, got %q", fnNode.Type)
			}
			stmtNode, err := testutil.FindNodeByText(oldAST, oldSrc, "MAX_RETRIES = 3", "expression_statement")
			if err != nil {
				t.Fatalf("find expression_statement: %v", err)
			}
			if !r.IsStatement(stmtNode.Type) {
				t.Fatalf("expected statement, got %q", stmtNode.Type)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "def run():", "def run():")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "return MAX_RETRIES", "return MAX_RETRIES")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "MAX_RETRIES = 3", "MAX_RETRIES = 3", "expression_statement")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "DEFAULT_PORT = 8080")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Python root insert, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("DeleteUnderComment", func(t *testing.T) {
			oldSrc := []byte(`# Configuration
DEFAULT_PORT = 8080
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`)
			newSrc := []byte(`# Configuration
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "def run():", "function_definition")
			if err != nil {
				t.Fatalf("find function_definition: %v", err)
			}
			if !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected declaration, got %q", fnNode.Type)
			}
			stmtNode, err := testutil.FindNodeByText(oldAST, oldSrc, "MAX_RETRIES = 3", "expression_statement")
			if err != nil {
				t.Fatalf("find expression_statement: %v", err)
			}
			if !r.IsStatement(stmtNode.Type) {
				t.Fatalf("expected statement, got %q", stmtNode.Type)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "def run():", "def run():")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "return MAX_RETRIES", "return MAX_RETRIES")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "MAX_RETRIES = 3", "MAX_RETRIES = 3", "expression_statement")
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "DEFAULT_PORT = 8080")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Python root delete, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_GroupedConstCommentContinuity_Go", func(t *testing.T) {
		t.Run("InsertUnderComment", func(t *testing.T) {
			r := rules.Get("go")
			if r == nil {
				t.Fatal("missing go rules")
			}

			oldSrc := []byte(`package main

const (
	// Default settings
	Timeout  = 30
	MaxConns = 10
)
`)
			newSrc := []byte(`package main

const (
	// Default settings
	Retries  = 3
	Timeout  = 30
	MaxConns = 10
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)

			constNode, err := testutil.FindNodeByText(oldAST, oldSrc, "Timeout  = 30", "const_spec")
			if err != nil {
				t.Fatalf("find const_spec: %v", err)
			}
			if !r.IsLocalVarDeclaration(constNode.Type) {
				t.Fatalf("expected local var declaration, got %q", constNode.Type)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "Timeout  = 30", "Timeout  = 30", "const_spec")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "MaxConns = 10", "MaxConns = 10", "const_spec")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "Retries  = 3", "const_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("DiffComments(const insert) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("DeleteUnderComment", func(t *testing.T) {
			oldSrc := []byte(`package main

const (
	// Default settings
	Retries  = 3
	Timeout  = 30
	MaxConns = 10
)
`)
			newSrc := []byte(`package main

const (
	// Default settings
	Timeout  = 30
	MaxConns = 10
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "Timeout  = 30", "Timeout  = 30", "const_spec")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "MaxConns = 10", "MaxConns = 10", "const_spec")
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "Retries  = 3", "const_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("DiffComments(const delete) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("BlankLineToggle", func(t *testing.T) {
			oldSrc := []byte(`package main

const (
	// Default settings

	Timeout = 30
)
`)
			newSrc := []byte(`package main

const (
	// Default settings
	Timeout = 30
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "Timeout = 30", "Timeout = 30", "const_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("DiffComments(const blank-line toggle) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("MovedAcrossSurvivingSpecStillHighlights", func(t *testing.T) {
			oldSrc := []byte(`package main

const (
	// Default settings
	Timeout  = 30
	MaxConns = 10
)
`)
			newSrc := []byte(`package main

const (
	Timeout = 30
	// Default settings
	MaxConns = 10
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "Timeout  = 30", "Timeout = 30", "const_spec")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "MaxConns = 10", "MaxConns = 10", "const_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("DiffComments(const move across spec) = actions=%+v lines=%v, want Delete+Insert and 0 line mappings", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("SeparateConstBlocksStayIsolated", func(t *testing.T) {
			oldSrc := []byte(`package main

const (
	// Section A
	OldConst = 1
)

const (
	Keep = 2
)
`)
			newSrc := []byte(`package main

const (
	// Section A
	Keep = 2
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "Keep = 2", "Keep = 2", "const_spec")
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "OldConst = 1", "const_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("DiffComments(separate const blocks) = actions=%+v lines=%v, want Delete+Insert and 0 line mappings", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("TrailingInlineDoesNotSteal", func(t *testing.T) {
			oldSrc := []byte(`package main

const (
	Timeout = 30 // Default settings
)
`)
			newSrc := []byte(`package main

const (
	Retries = 3 // Default settings
	Timeout = 30
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "Timeout = 30", "Timeout = 30", "const_spec")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "Retries = 3", "const_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("DiffComments(const trailing inline) = actions=%+v lines=%v, want Delete+Insert and 0 line mappings", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_GroupedVarCommentContinuity_Go", func(t *testing.T) {
		t.Run("InsertUnderComment", func(t *testing.T) {
			r := rules.Get("go")
			if r == nil {
				t.Fatal("missing go rules")
			}

			oldSrc := []byte(`package main

var (
	// Runtime defaults
	DefaultTimeout = 30
)
`)
			newSrc := []byte(`package main

var (
	// Runtime defaults
	DefaultRetries = 3
	DefaultTimeout = 30
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)

			varNode, err := testutil.FindNodeByText(oldAST, oldSrc, "DefaultTimeout = 30", "var_spec")
			if err != nil {
				t.Fatalf("find var_spec: %v", err)
			}
			if !r.IsLocalVarDeclaration(varNode.Type) {
				t.Fatalf("expected local var declaration, got %q", varNode.Type)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "DefaultTimeout = 30", "DefaultTimeout = 30", "var_spec")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "DefaultRetries = 3", "var_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("DiffComments(var insert) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("DeleteUnderComment", func(t *testing.T) {
			oldSrc := []byte(`package main

var (
	// Runtime defaults
	DefaultRetries = 3
	DefaultTimeout = 30
)
`)
			newSrc := []byte(`package main

var (
	// Runtime defaults
	DefaultTimeout = 30
)
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "DefaultTimeout = 30", "DefaultTimeout = 30", "var_spec")
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "DefaultRetries = 3", "var_spec")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("DiffComments(var delete) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_RootIfBlockCommentContinuity_Python", func(t *testing.T) {
		oldSrc := []byte(`if flag:
    setup()
    # Configure runtime
    mode = "prod"
`)
		newSrc := []byte(`if flag:
    setup()
    # Configure runtime
    retries = 3
    mode = "prod"
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "setup()", "setup()")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), `mode = "prod"`, `mode = "prod"`, "expression_statement")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "retries = 3")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("DiffComments(python root if block) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootTableCommentContinuity_Lua", func(t *testing.T) {
		oldSrc := []byte(`local config = {
  -- Core options
  timeout = 30,
}
`)
		newSrc := []byte(`local config = {
  -- Core options
  retries = 3,
  timeout = 30,
}
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "timeout = 30", "timeout = 30", "field")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "retries = 3", "field")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("DiffComments(lua root table) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootObjectCommentContinuity_JS", func(t *testing.T) {
		oldSrc := []byte(`const config = {
  // Core options
  timeout: 30,
};
`)
		newSrc := []byte(`const config = {
  // Core options
  retries: 3,
  timeout: 30,
};
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.js", "new.js", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "timeout: 30", "timeout: 30", "pair")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "retries: 3", "pair")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("DiffComments(js root object) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_ArrayInitCommentContinuity_C", func(t *testing.T) {
		oldSrc := []byte(`int items[] = {
  /* Core items */
  30,
};
`)
		newSrc := []byte(`int items[] = {
  /* Core items */
  42,
  30,
};
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.c", "new.c", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "30", "30", "number_literal")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "42", "number_literal")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("DiffComments(c array init) = actions=%+v lines=%v, want 0 actions and 1 line mapping", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RustConstItemPlainCommentContinuity", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		t.Run("RootInsertUnderPlainLineComment", func(t *testing.T) {
			oldSrc := []byte(`// Timeout settings
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`)
			newSrc := []byte(`// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "fn get_read_timeout() -> u64", "function_item")
			if err != nil || !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected function_item declaration: %v", err)
			}
			constNode, err := testutil.FindNodeByText(oldAST, oldSrc, "const READ_TIMEOUT: u64 = 5;", "const_item")
			if err != nil || !r.IsDeclaration(constNode.Type) || r.IsLocalVarDeclaration(constNode.Type) {
				t.Fatalf("expected const_item declaration (non-local): %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn get_read_timeout() -> u64", "fn get_read_timeout() -> u64")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Rust root const insert under //, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("RootDeleteUnderPlainLineComment", func(t *testing.T) {
			oldSrc := []byte(`// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`)
			newSrc := []byte(`// Timeout settings
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn get_read_timeout() -> u64", "fn get_read_timeout() -> u64")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Rust root const delete under //, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("RootPlainBlockComment", func(t *testing.T) {
			oldSrc := []byte(`/* Timeout settings */
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			newSrc := []byte(`/* Timeout settings */
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Rust root const insert under /* */, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("FnBodyInsertUnderPlainComment", func(t *testing.T) {
			oldSrc := []byte(`fn demo() -> u64 {
    // Timeout settings
    const READ_TIMEOUT: u64 = 5;
    const WRITE_TIMEOUT: u64 = 10;
    READ_TIMEOUT
}
`)
			newSrc := []byte(`fn demo() -> u64 {
    // Timeout settings
    const DIAL_TIMEOUT: u64 = 2;
    const READ_TIMEOUT: u64 = 5;
    const WRITE_TIMEOUT: u64 = 10;
    READ_TIMEOUT
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			fnNode, err := testutil.FindNodeByText(oldAST, oldSrc, "fn demo() -> u64", "function_item")
			if err != nil || !r.IsDeclaration(fnNode.Type) {
				t.Fatalf("expected function_item: %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn demo() -> u64", "fn demo() -> u64")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping inside fn body under //, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("ImplBlockInsertUnderPlainComment", func(t *testing.T) {
			oldSrc := []byte(`struct Config;

impl Config {
    // Timeout settings
    const READ_TIMEOUT: u64 = 5;
    const WRITE_TIMEOUT: u64 = 10;

    fn read_timeout(&self) -> u64 {
        Self::READ_TIMEOUT
    }
}
`)
			newSrc := []byte(`struct Config;

impl Config {
    // Timeout settings
    const DIAL_TIMEOUT: u64 = 2;
    const READ_TIMEOUT: u64 = 5;
    const WRITE_TIMEOUT: u64 = 10;

    fn read_timeout(&self) -> u64 {
        Self::READ_TIMEOUT
    }
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			implNode, err := testutil.FindNodeByText(oldAST, oldSrc, "impl Config", "impl_item")
			if err != nil || !r.IsDeclaration(implNode.Type) {
				t.Fatalf("expected impl_item: %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "impl Config", "impl Config")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn read_timeout(&self) -> u64", "fn read_timeout(&self) -> u64")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping inside impl block under //, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("AttributedConstWithPlainComment", func(t *testing.T) {
			oldSrc := []byte(`// Timeout settings
#[allow(dead_code)]
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			newSrc := []byte(`// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
#[allow(dead_code)]
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "#[allow(dead_code)]", "#[allow(dead_code)]", "attribute_item")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for plain // before attributed const, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("PlainCommentJumpingSurvivingConstStillHighlights", func(t *testing.T) {
			oldSrc := []byte(`// Timeout settings
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			newSrc := []byte(`const READ_TIMEOUT: u64 = 5;
// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
const WRITE_TIMEOUT: u64 = 10;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 10;", "const WRITE_TIMEOUT: u64 = 10;")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when plain // jumps READ_TIMEOUT, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_RustStaticItemPlainCommentContinuity", func(t *testing.T) {
		r := rules.Get("rust")
		if r == nil {
			t.Fatal("missing rust rules")
		}

		t.Run("RootInsertUnderPlainComment", func(t *testing.T) {
			oldSrc := []byte(`// Runtime defaults
static MAX_RETRIES: usize = 3;
static BASE_DELAY: u64 = 100;

fn get_max_retries() -> usize {
    MAX_RETRIES
}
`)
			newSrc := []byte(`// Runtime defaults
static DEFAULT_PORT: u16 = 8080;
static MAX_RETRIES: usize = 3;
static BASE_DELAY: u64 = 100;

fn get_max_retries() -> usize {
    MAX_RETRIES
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			staticNode, err := testutil.FindNodeByText(oldAST, oldSrc, "static MAX_RETRIES: usize = 3;", "static_item")
			if err != nil || !r.IsDeclaration(staticNode.Type) || r.IsLocalVarDeclaration(staticNode.Type) {
				t.Fatalf("expected static_item declaration (non-local): %v", err)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn get_max_retries() -> usize", "fn get_max_retries() -> usize")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "static MAX_RETRIES: usize = 3;", "static MAX_RETRIES: usize = 3;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "static BASE_DELAY: u64 = 100;", "static BASE_DELAY: u64 = 100;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "static DEFAULT_PORT: u16 = 8080;", "static_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Rust root static insert under //, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("RootDeleteUnderPlainComment", func(t *testing.T) {
			oldSrc := []byte(`// Runtime defaults
static DEFAULT_PORT: u16 = 8080;
static MAX_RETRIES: usize = 3;
static BASE_DELAY: u64 = 100;

fn get_max_retries() -> usize {
    MAX_RETRIES
}
`)
			newSrc := []byte(`// Runtime defaults
static MAX_RETRIES: usize = 3;
static BASE_DELAY: u64 = 100;

fn get_max_retries() -> usize {
    MAX_RETRIES
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "static MAX_RETRIES: usize = 3;", "static MAX_RETRIES: usize = 3;")
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "static BASE_DELAY: u64 = 100;", "static BASE_DELAY: u64 = 100;")
			testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "static DEFAULT_PORT: u16 = 8080;", "static_item")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for Rust root static delete under //, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_RustConstAndStaticOuterDocCommentsHighlight", func(t *testing.T) {
		t.Run("ConstTripleSlashDoc", func(t *testing.T) {
			oldSrc := []byte(`/// Timeout settings
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			newSrc := []byte(`/// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "doc" || oldComments[0].AnchorNode == nil || oldComments[0].AnchorNode.Type != "const_item" {
				t.Fatalf("expected /// comment on const_item to have RelativePath='doc', got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when const inserted beneath /// doc comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("ConstBlockDoc", func(t *testing.T) {
			oldSrc := []byte(`/** Timeout settings */
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			newSrc := []byte(`/** Timeout settings */
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "doc" || oldComments[0].AnchorNode == nil || oldComments[0].AnchorNode.Type != "const_item" {
				t.Fatalf("expected /** */ comment on const_item to have RelativePath='doc', got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when const inserted beneath /** */ doc comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("StaticTripleSlashDoc", func(t *testing.T) {
			oldSrc := []byte(`/// Runtime defaults
static MAX_RETRIES: usize = 3;
static BASE_DELAY: u64 = 100;
`)
			newSrc := []byte(`/// Runtime defaults
static DEFAULT_PORT: u16 = 8080;
static MAX_RETRIES: usize = 3;
static BASE_DELAY: u64 = 100;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "doc" || oldComments[0].AnchorNode == nil || oldComments[0].AnchorNode.Type != "static_item" {
				t.Fatalf("expected /// comment on static_item to have RelativePath='doc', got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "static MAX_RETRIES: usize = 3;", "static MAX_RETRIES: usize = 3;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "static DEFAULT_PORT: u16 = 8080;", "static_item")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when static inserted beneath /// doc comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("AttributedConstTripleSlashDoc", func(t *testing.T) {
			oldSrc := []byte(`/// Timeout settings
#[allow(dead_code)]
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			newSrc := []byte(`/// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
#[allow(dead_code)]
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
			oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].EnclosingDecl == nil || oldComments[0].EnclosingDecl.Type != "const_item" ||
				oldComments[0].RelativePath != "doc" || oldComments[0].AnchorNode == nil || oldComments[0].AnchorNode.Type != "const_item" {
				t.Fatalf("expected /// before #[allow(dead_code)] const to bind to const_item, got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 5;", "const READ_TIMEOUT: u64 = 5;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DIAL_TIMEOUT: u64 = 2;", "const_item")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when const inserted beneath /// on attributed const, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_RustInnerDocCommentAdjacentContinuity", func(t *testing.T) {
		oldSrc := []byte(`//! Crate configuration
const MAX_RETRIES: usize = 3;
`)
		newSrc := []byte(`//! Crate configuration
const DEFAULT_PORT: u16 = 8080;
const MAX_RETRIES: usize = 3;
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)

		oldComments := ExtractComments(oldAST)
		if len(oldComments) != 1 || oldComments[0].RelativePath == "doc" || oldComments[0].AnchorNode != nil {
			t.Fatalf("expected adjacent //! inner doc comment not to bind onto following const_item, got %+v", oldComments)
		}
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const MAX_RETRIES: usize = 3;", "const MAX_RETRIES: usize = 3;")
		testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "const DEFAULT_PORT: u16 = 8080;", "const_item")

		diffRes := DiffComments(oldComments, ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping for adjacent //! inner doc comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_JavaFieldAndConstantPlainCommentContinuity", func(t *testing.T) {
		t.Run("ClassFieldPlainLineComment", func(t *testing.T) {
			oldSrc := []byte(`class Config {
    // Timeout settings
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
			newSrc := []byte(`class Config {
    // Timeout settings
    static final int DIAL_TIMEOUT = 2;
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "Old.java", "New.java", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "body" {
				t.Fatalf("expected plain // comment on field_declaration to have RelativePath='body', got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "static final int READ_TIMEOUT = 5;", "static final int READ_TIMEOUT = 5;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "static final int DIAL_TIMEOUT = 2;", "field_declaration")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for plain // comment on field_declaration, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("ClassFieldPlainBlockComment", func(t *testing.T) {
			oldSrc := []byte(`class Config {
    /* Timeout settings */
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
			newSrc := []byte(`class Config {
    /* Timeout settings */
    static final int DIAL_TIMEOUT = 2;
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "Old.java", "New.java", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "body" {
				t.Fatalf("expected plain /* */ comment on field_declaration to have RelativePath='body', got %+v", oldComments)
			}
			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for plain /* */ comment on field_declaration, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("InterfaceConstantPlainLineComment", func(t *testing.T) {
			oldSrc := []byte(`interface Limits {
    // Size limits
    int READ_LIMIT = 5;
    int WRITE_LIMIT = 10;
}
`)
			newSrc := []byte(`interface Limits {
    // Size limits
    int DIAL_LIMIT = 2;
    int READ_LIMIT = 5;
    int WRITE_LIMIT = 10;
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "Old.java", "New.java", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "body" {
				t.Fatalf("expected plain // comment on constant_declaration to have RelativePath='body', got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "int READ_LIMIT = 5;", "int READ_LIMIT = 5;")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "int DIAL_LIMIT = 2;", "constant_declaration")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for plain // comment on constant_declaration, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("EnumConstantPlainLineComment", func(t *testing.T) {
			oldSrc := []byte(`enum Timeout {
    // Default values
    READ_TIMEOUT,
    WRITE_TIMEOUT;
}
`)
			newSrc := []byte(`enum Timeout {
    // Default values
    DIAL_TIMEOUT,
    READ_TIMEOUT,
    WRITE_TIMEOUT;
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "Old.java", "New.java", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "body" {
				t.Fatalf("expected plain // comment on enum_constant to have RelativePath='body', got %+v", oldComments)
			}
			testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "READ_TIMEOUT", "READ_TIMEOUT")
			testutil.AssertUnmappedText(t, newAST, newSrc, mr.Mappings.Dst(), "DIAL_TIMEOUT", "enum_constant")

			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping for plain // comment on enum_constant, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("ClassFieldJavadocStillHighlights", func(t *testing.T) {
			oldSrc := []byte(`class Config {
    /** Timeout settings */
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
			newSrc := []byte(`class Config {
    /** Timeout settings */
    static final int DIAL_TIMEOUT = 2;
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
			oldAST, newAST, mr := parseAndMatch(t, "Old.java", "New.java", oldSrc, newSrc)

			oldComments := ExtractComments(oldAST)
			newComments := ExtractComments(newAST)
			if len(oldComments) != 1 || oldComments[0].RelativePath != "doc" {
				t.Fatalf("expected /** */ Javadoc on field_declaration to have RelativePath='doc', got %+v", oldComments)
			}
			diffRes := DiffComments(oldComments, newComments, mr.Mappings)
			if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
				t.Errorf("expected Delete+Insert when field inserted beneath Javadoc, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})
}

func parseAndMatch(t *testing.T, oldName, newName string, oldSrc, newSrc []byte) (*treesitter.ASTNode, *treesitter.ASTNode, *engine.MatchResult) {
	t.Helper()
	oldAST, err := treesitter.Parse(oldSrc, oldName)
	if err != nil {
		t.Fatalf("parse old: %v", err)
	}
	newAST, err := treesitter.Parse(newSrc, newName)
	if err != nil {
		t.Fatalf("parse new: %v", err)
	}
	if oldAST.HasError || oldAST.ParseErrorCount > 0 || newAST.HasError || newAST.ParseErrorCount > 0 {
		t.Fatalf("expected 0 parse errors, got old=%d new=%d", oldAST.ParseErrorCount, newAST.ParseErrorCount)
	}
	part := engine.NewLinePartition(oldSrc, newSrc)
	mr := engine.Match(oldAST, newAST, oldSrc, newSrc, part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}
	return oldAST, newAST, mr
}

func TestDiffCommentsReplacedAndControlStructureContinuity(t *testing.T) {
	t.Run("FullEngine_ReplacedForLoopWithAssignment_Lua", func(t *testing.T) {
		oldSrc := []byte(`local function add_function(fn)
  if fn.has_arena then
    fn.receives_arena = true
  end
  -- opts and every parameter following it are optional
  for k = 1, #fn.parameters do
    if fn.parameters[k][2] == 'opts' then
      fn.opts_idx = k
      break
    end
  end
  if fn.opts_idx then
    return fn.opts_idx
  end
end
`)
		newSrc := []byte(`local function add_function(fn)
  if fn.has_arena then
    fn.receives_arena = true
  end
  -- opts and every parameter following it are optional
  fn.opts_idx = c_grammar.opts_index(fn.parameters)
  if fn.opts_idx then
    return fn.opts_idx
  end
end
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", oldSrc, newSrc)

		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "fn.receives_arena = true", "fn.receives_arena = true")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "return fn.opts_idx", "return fn.opts_idx")
		testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "for k = 1, #fn.parameters do", "for_statement")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping when for loop replaced under comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_ReplacedForLoopWithAssignment_Go", func(t *testing.T) {
		oldSrc := []byte(`package main

func addFunction(params []string) int {
	var optsIdx int
	// opts and every parameter following it are optional
	for k := 0; k < len(params); k++ {
		if params[k] == "opts" {
			optsIdx = k
			break
		}
	}
	return optsIdx
}
`)
		newSrc := []byte(`package main

func addFunction(params []string) int {
	var optsIdx int
	// opts and every parameter following it are optional
	optsIdx = optsIndex(params)
	return optsIdx
}
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)

		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "var optsIdx int", "var optsIdx int")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "return optsIdx", "return optsIdx")
		testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "for k := 0; k < len(params); k++", "for_statement")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping when Go for loop replaced under comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_DeleteAndInsertForLoopAtBlockEnd_Lua", func(t *testing.T) {
		withLoop := []byte(`local function process(items)
  local n = #items
  -- handle items
  for i = 1, n do
    items[i] = items[i] + 1
  end
end
`)
		withoutLoop := []byte(`local function process(items)
  local n = #items
  -- handle items
end
`)
		t.Run("DeleteForAtEnd", func(t *testing.T) {
			oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", withLoop, withoutLoop)
			testutil.AssertMappedText(t, oldAST, newAST, withLoop, withoutLoop, mr.Mappings.Src(), "local n = #items", "local n = #items")
			testutil.AssertUnmappedText(t, oldAST, withLoop, mr.Mappings.Src(), "for i = 1, n do", "for_statement")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping when for loop deleted at end of block, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("InsertForAtEnd", func(t *testing.T) {
			oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", withoutLoop, withLoop)
			testutil.AssertMappedText(t, oldAST, newAST, withoutLoop, withLoop, mr.Mappings.Src(), "local n = #items", "local n = #items")
			testutil.AssertUnmappedText(t, newAST, withLoop, mr.Mappings.Dst(), "for i = 1, n do", "for_statement")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping when for loop inserted at end of block, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_WrapAndUnwrapStatementUnderComment_Lua", func(t *testing.T) {
		wrapped := []byte(`local function sync_state(cfg, flag)
  local ready = cfg.enabled
  -- apply pending updates
  if flag then
    apply_updates(cfg)
  end
  return ready
end
`)
		unwrapped := []byte(`local function sync_state(cfg, flag)
  local ready = cfg.enabled
  -- apply pending updates
  apply_updates(cfg)
  return ready
end
`)
		t.Run("UnwrapStatement", func(t *testing.T) {
			oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", wrapped, unwrapped)
			testutil.AssertMappedText(t, oldAST, newAST, wrapped, unwrapped, mr.Mappings.Src(), "apply_updates(cfg)", "apply_updates(cfg)")
			testutil.AssertUnmappedText(t, oldAST, wrapped, mr.Mappings.Src(), "if flag then", "if_statement")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping when statement unwrapped under comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})

		t.Run("WrapStatement", func(t *testing.T) {
			oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", unwrapped, wrapped)
			testutil.AssertMappedText(t, oldAST, newAST, unwrapped, wrapped, mr.Mappings.Src(), "apply_updates(cfg)", "apply_updates(cfg)")
			testutil.AssertUnmappedText(t, newAST, wrapped, mr.Mappings.Dst(), "if flag then", "if_statement")

			diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
			if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
				t.Errorf("expected 0 actions and 1 line mapping when statement wrapped under comment, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
			}
		})
	})

	t.Run("FullEngine_DeleteForLoopAtIfBlockEnd_Python", func(t *testing.T) {
		oldSrc := []byte(`def process(items):
    total = 0
    if items:
        total = len(items)
        # handle items
        for x in items:
            total += x
    return total
`)
		newSrc := []byte(`def process(items):
    total = 0
    if items:
        total = len(items)
        # handle items
    return total
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "total = len(items)", "total = len(items)")
		testutil.AssertUnmappedText(t, oldAST, oldSrc, mr.Mappings.Src(), "for x in items:", "for_statement")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 {
			t.Errorf("expected 0 actions and 1 line mapping when for loop deleted at Python if-block end, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_CrossingSiblingBlindSpots_Negative", func(t *testing.T) {
		cases := []struct {
			name       string
			oldFile    string
			newFile    string
			mappedText string
			oldSrc     string
			newSrc     string
		}{
			{
				name:       "LuaDanglingWrappedSibling",
				oldFile:    "old.lua",
				newFile:    "new.lua",
				mappedText: "local x = 1",
				oldSrc: `local function process(items)
  local x = 1
  -- handle items
end
`,
				newSrc: `local function process(items)
  -- handle items
  if #items > 0 then
    local x = 1
  end
end
`,
			},
			{
				name:       "GoHoistedNestedSibling",
				oldFile:    "old.go",
				newFile:    "new.go",
				mappedText: "keepMe(items[0])",
				oldSrc: `package main

func run(items []int) {
	// handle x
	for i := 0; i < len(items); i++ {
		keepMe(items[0])
	}
}
`,
				newSrc: `package main

func run(items []int) {
	keepMe(items[0])
	// handle x
	logDone()
}
`,
			},
			{
				name:       "LuaDanglingAcrossElseSibling",
				oldFile:    "old.lua",
				newFile:    "new.lua",
				mappedText: "return 0",
				oldSrc: `local function check(cond, items)
  if cond then
    local x = 1
    -- note
    for i = 1, #items do
      x = x + i
    end
  else
    return 0
  end
end
`,
				newSrc: `local function check(cond, items)
  if cond then
    local x = 1
  else
    return 0
    -- note
  end
end
`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				oldSrc := []byte(tc.oldSrc)
				newSrc := []byte(tc.newSrc)
				oldAST, newAST, mr := parseAndMatch(t, tc.oldFile, tc.newFile, oldSrc, newSrc)
				testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), tc.mappedText, tc.mappedText)
				diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
				if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
					t.Errorf("expected Delete+Insert when comment crosses surviving sibling, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
				}
			})
		}
	})

	t.Run("FullEngine_ReplacedForLoop_NegativeCrossingMappedSibling_Lua", func(t *testing.T) {
		oldSrc := []byte(`local function process(items)
  -- section note
  for i = 1, #items do
    items[i] = items[i] + 1
  end
  local kept = #items
  return kept
end
`)
		newSrc := []byte(`local function process(items)
  local kept = #items
  -- section note
  if #items > 0 then
    items[1] = 0
  end
  return kept
end
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.lua", "new.lua", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "local kept = #items", "local kept = #items")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert when comment crosses surviving mapped sibling, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})
}

func TestDiffCommentsSwappedAnchorContinuity(t *testing.T) {
	t.Run("FullEngine_SwappedBodyStatements_Python", func(t *testing.T) {
		oldSrc := []byte(`def send_loop(url, resp, hist):
    while url:
        req = resp.copy()

        # Update history and keep track of redirects.
        # resp.history must ignore the original request in this loop
        hist.append(resp)
        resp.history = hist[1:]

        try:
            _ = resp.content
        except Exception:
            pass
`)
		newSrc := []byte(`def send_loop(url, resp, hist):
    while url:
        req = resp.copy()

        # Update history and keep track of redirects.
        resp.history = hist[:]
        hist.append(resp)

        try:
            _ = resp.content
        except Exception:
            pass
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "hist.append(resp)", "hist.append(resp)")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "resp.history = hist[1:]", "resp.history = hist[:]")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 1 || diffRes.Actions[0].Type != actions.Delete ||
			!strings.Contains(diffRes.Actions[0].Node.Label, "resp.history must ignore") {
			t.Errorf("expected single Delete for removed comment, got actions=%+v", diffRes.Actions)
		}
		if len(diffRes.LineMappings) != 1 || diffRes.LineMappings[4] != 4 {
			t.Errorf("expected stationary comment line 4 -> 4 mapping, got %v", diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_RootSwappedStatements_Python", func(t *testing.T) {
		oldSrc := []byte(`setup = init()

# History setup
first = load_a()
second = load_b()

finish(setup)
`)
		newSrc := []byte(`setup = init()

# History setup
second = load_b()
first = load_a()

finish(setup)
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "first = load_a()", "first = load_a()")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "second = load_b()", "second = load_b()")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 0 || len(diffRes.LineMappings) != 1 || diffRes.LineMappings[2] != 2 {
			t.Errorf("expected 0 actions and line 2 -> 2 mapping for root swapped statements, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_Negative_CrossContainerAnchorMove_Python", func(t *testing.T) {
		oldSrc := []byte(`def helper(items, resp):
    items.append(resp)

def send_loop(url, resp, hist):
    while url:
        req = resp.copy()
        # Update history and keep track of redirects.
        if resp.status == 302:
            hist.append(resp)
            resp.history = hist[1:]
            log_redirect(resp.url)
            notify(resp.code)
        cleanup(req)
`)
		newSrc := []byte(`def helper(items, resp):
    if resp.status == 302:
        hist.append(resp)
        resp.history = hist[1:]
        log_redirect(resp.url)
        notify(resp.code)
    items.append(resp)

def send_loop(url, resp, hist):
    while url:
        req = resp.copy()
        # Update history and keep track of redirects.
        cleanup(req)
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "if resp.status == 302:", "if resp.status == 302:")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "cleanup(req)", "cleanup(req)")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert when anchored block moves to another container, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_Negative_CommentCrossesSurvivingSibling_Python", func(t *testing.T) {
		oldSrc := []byte(`def send_loop(url, resp, hist):
    while url:
        req = resp.copy()
        # Update history and keep track of redirects.
        hist.append(resp)
        resp.history = hist[:]
        _ = req
`)
		newSrc := []byte(`def send_loop(url, resp, hist):
    while url:
        req = resp.copy()
        hist.append(resp)
        # Update history and keep track of redirects.
        resp.history = hist[:]
        _ = req
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.py", "new.py", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "hist.append(resp)", "hist.append(resp)")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "resp.history = hist[:]", "resp.history = hist[:]")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert when comment crosses surviving sibling, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_Negative_DocCommentSwappedDecls_Rust", func(t *testing.T) {
		oldSrc := []byte(`/// primary timeout in seconds
const READ_TIMEOUT: u64 = 10;
const WRITE_TIMEOUT: u64 = 20;
`)
		newSrc := []byte(`/// primary timeout in seconds
const WRITE_TIMEOUT: u64 = 20;
const READ_TIMEOUT: u64 = 10;
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.rs", "new.rs", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const READ_TIMEOUT: u64 = 10;", "const READ_TIMEOUT: u64 = 10;")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "const WRITE_TIMEOUT: u64 = 20;", "const WRITE_TIMEOUT: u64 = 20;")

		oldComments := ExtractComments(oldAST)
		if len(oldComments) != 1 || oldComments[0].RelativePath != "doc" {
			t.Fatalf("expected doc comment with RelativePath='doc', got %+v", oldComments)
		}

		diffRes := DiffComments(oldComments, ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert for doc comment on swapped decls, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})

	t.Run("FullEngine_Negative_TrailingInlineSwappedStatements_Go", func(t *testing.T) {
		oldSrc := []byte(`package p

func sendLoop(resp Response, hist *History) {
	req := resp.Copy()
	hist.append(resp) // keep note
	resp.history = hist[:]
	consume(req)
}
`)
		newSrc := []byte(`package p

func sendLoop(resp Response, hist *History) {
	req := resp.Copy()
	resp.history = hist[:] // keep note
	hist.append(resp)
	consume(req)
}
`)
		oldAST, newAST, mr := parseAndMatch(t, "old.go", "new.go", oldSrc, newSrc)
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "hist.append(resp)", "hist.append(resp)")
		testutil.AssertMappedText(t, oldAST, newAST, oldSrc, newSrc, mr.Mappings.Src(), "resp.history = hist[:]", "resp.history = hist[:]")

		diffRes := DiffComments(ExtractComments(oldAST), ExtractComments(newAST), mr.Mappings)
		if len(diffRes.Actions) != 2 || len(diffRes.LineMappings) != 0 {
			t.Errorf("expected Delete+Insert for trailing inline comment on swapped statements, got actions=%+v lines=%v", diffRes.Actions, diffRes.LineMappings)
		}
	})
}
