package treesitter_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/HarshK97/diffmantic/internal/treesitter"
)

func TestAll11NativeGrammarsLoaded(t *testing.T) {
	langs := []string{
		"c", "cpp", "go", "rust", "python", "javascript", "typescript", "tsx",
		"java", "lua", "zig",
	}

	for _, lang := range langs {
		t.Run(lang, func(t *testing.T) {
			ptr, err := treesitter.GetNativeLanguage(lang)
			if err != nil {
				t.Fatalf("failed to get native language for %s: %v", lang, err)
			}
			if ptr == nil {
				t.Fatalf("nil language pointer for %s", lang)
			}
			symbols := treesitter.NativeLanguageSymbols(ptr)
			if len(symbols) == 0 {
				t.Fatalf("empty symbols list for %s", lang)
			}
		})
	}
}

func TestNativeFlatBufferParsing_AllLanguages(t *testing.T) {
	testCases := []struct {
		lang     string
		filename string
		src      string
	}{
		{lang: "c", filename: "main.c", src: "int main(void) { return 0; }"},
		{lang: "cpp", filename: "main.cpp", src: "int main() { return 0; }"},
		{lang: "go", filename: "main.go", src: "package main\nfunc main() {}"},
		{lang: "rust", filename: "main.rs", src: "fn main() {}"},
		{lang: "python", filename: "main.py", src: "def main():\n    pass\n"},
		{lang: "javascript", filename: "main.js", src: "function main() {}"},
		{lang: "typescript", filename: "main.ts", src: "function main(): void {}"},
		{lang: "tsx", filename: "main.tsx", src: "const App = () => <div>Hello</div>;"},
		{lang: "java", filename: "Main.java", src: "class Main { public static void main(String[] args) {} }"},
		{lang: "lua", filename: "main.lua", src: "function main() print('hello') end"},
		{lang: "zig", filename: "main.zig", src: "pub fn main() void {}"},
	}

	for _, tc := range testCases {
		t.Run(tc.lang, func(t *testing.T) {
			ptr, err := treesitter.GetNativeLanguage(tc.lang)
			if err != nil {
				t.Fatalf("failed to get native language for %s: %v", tc.lang, err)
			}

			symbols := treesitter.NativeLanguageSymbols(ptr)
			if len(symbols) == 0 {
				t.Fatalf("empty symbol table for %s", tc.lang)
			}
			ast, err := treesitter.ParseWithLanguage([]byte(tc.src), tc.lang)
			if err != nil {
				t.Fatalf("native parse error for %s: %v", tc.lang, err)
			}
			if ast == nil {
				t.Fatalf("nil AST for %s", tc.lang)
			}
			if ast.Size() == 0 {
				t.Fatalf("empty AST for %s", tc.lang)
			}
			if ast.HasError {
				t.Errorf("AST has error for %s", tc.lang)
			}
		})
	}
}

func TestIngestFlatAST_Synthetic(t *testing.T) {
	symbols := []string{"source_file", "function_declaration", "identifier", "block", "{", "}"}
	src := []byte("func foo() {}")

	nodes := []treesitter.FlatNode{
		{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 13, FirstChildIdx: 1, NextSiblingIdx: 0xFFFFFFFF, ChildCount: 1},
		{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 13, FirstChildIdx: 2, NextSiblingIdx: 0xFFFFFFFF, ParentIdx: 0, ChildCount: 2},
		{TypeID: 2, Flags: treesitter.FlatNodeNamed, StartByte: 5, EndByte: 8, FirstChildIdx: 0xFFFFFFFF, NextSiblingIdx: 3, ParentIdx: 1, ChildCount: 0},
		{TypeID: 3, Flags: treesitter.FlatNodeNamed, StartByte: 11, EndByte: 13, FirstChildIdx: 0xFFFFFFFF, NextSiblingIdx: 0xFFFFFFFF, ParentIdx: 1, ChildCount: 0},
	}

	root := treesitter.IngestFlatAST(nodes, symbols, nil, src, "go")
	if root == nil {
		t.Fatalf("root is nil")
	}
	if root.Type != "source_file" {
		t.Errorf("expected Type='source_file', got %q", root.Type)
	}
	if root.Language != "go" {
		t.Errorf("expected Language='go', got %q", root.Language)
	}
	if len(root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children))
	}
	if root.Children[0].Type != "function_declaration" {
		t.Errorf("expected function_declaration, got %q", root.Children[0].Type)
	}
	if len(root.Children[0].Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(root.Children[0].Children))
	}
	if root.Children[0].Children[0].Label != "foo" {
		t.Errorf("expected label 'foo', got %q", root.Children[0].Children[0].Label)
	}
	if root.Children[0].Children[0].StartByte != 5 || root.Children[0].Children[0].EndByte != 8 {
		t.Errorf("expected byte range [5, 8], got [%d, %d]", root.Children[0].Children[0].StartByte, root.Children[0].Children[0].EndByte)
	}
	if root.HasError {
		t.Errorf("expected HasError=false")
	}
	if root.ParseErrorCount != 0 {
		t.Errorf("expected ParseErrorCount=0, got %d", root.ParseErrorCount)
	}
}

func TestNativeFlatBufferParsing_TriviaAttachment(t *testing.T) {
	src := []byte(`package main

// Doc for foo
func foo() {
	x := 1 // inline comment
	// done inside
}
// trailing file comment
`)

	root, err := treesitter.ParseWithLanguage(src, "go")
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if root == nil {
		t.Fatal("expected non-nil root")
	}

	// 1. Check LeadingTrivia on function_declaration (child 1, after package_clause)
	var fn *treesitter.ASTNode
	for _, child := range root.Children {
		if child.Type == "function_declaration" {
			fn = child
			break
		}
	}
	if fn == nil {
		t.Fatal("expected function_declaration in root children")
	}
	if len(fn.LeadingTrivia) != 1 {
		t.Fatalf("expected 1 LeadingTrivia on func, got %d", len(fn.LeadingTrivia))
	}
	if fn.LeadingTrivia[0].Text != "// Doc for foo" {
		t.Errorf("unexpected LeadingTrivia text: %q", fn.LeadingTrivia[0].Text)
	}

	// 2. Check TrailingTrivia on x := 1 (inside block)
	var block *treesitter.ASTNode
	for _, child := range fn.Children {
		if child.Type == "block" {
			block = child
			break
		}
	}
	if block == nil {
		t.Fatal("expected block in function_declaration children")
	}
	var stmt *treesitter.ASTNode
	for _, child := range block.Children {
		if child.Type == "short_var_declaration" {
			stmt = child
			break
		}
	}
	if stmt == nil {
		t.Fatal("expected short_var_declaration in block children")
	}
	if len(stmt.TrailingTrivia) != 1 {
		t.Fatalf("expected 1 TrailingTrivia on short_var_declaration, got %d", len(stmt.TrailingTrivia))
	}
	if stmt.TrailingTrivia[0].Text != "// inline comment" {
		t.Errorf("unexpected TrailingTrivia text: %q", stmt.TrailingTrivia[0].Text)
	}

	// 3. Check DanglingTrivia on block (for "// done inside")
	if len(block.DanglingTrivia) != 1 {
		t.Fatalf("expected 1 DanglingTrivia on block, got %d", len(block.DanglingTrivia))
	}
	if block.DanglingTrivia[0].Text != "// done inside" {
		t.Errorf("unexpected DanglingTrivia on block: %q", block.DanglingTrivia[0].Text)
	}

	// 4. Check DanglingTrivia on root (for "// trailing file comment")
	if len(root.DanglingTrivia) != 1 {
		t.Fatalf("expected 1 DanglingTrivia on root, got %d", len(root.DanglingTrivia))
	}
	if root.DanglingTrivia[0].Text != "// trailing file comment" {
		t.Errorf("unexpected DanglingTrivia on root: %q", root.DanglingTrivia[0].Text)
	}
}

func TestParseErrorDetection(t *testing.T) {
	t.Run("ValidCode", func(t *testing.T) {
		validSrc := []byte("package main\n\nfunc main() {\n\tx := 10\n}\n")
		validRoot, err := treesitter.ParseWithLanguage(validSrc, "go")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		if validRoot.HasError {
			t.Errorf("expected HasError=false for valid code")
		}
		if validRoot.ParseErrorCount != 0 {
			t.Errorf("expected ParseErrorCount=0, got %d", validRoot.ParseErrorCount)
		}
	})

	t.Run("SyntaxError", func(t *testing.T) {
		errSrc := []byte("package main\n\nfunc main() {\n\t@@@\n}\n")
		errRoot, err := treesitter.ParseWithLanguage(errSrc, "go")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		if !errRoot.HasError {
			t.Errorf("expected HasError=true for syntax error code")
		}
		if errRoot.ParseErrorCount == 0 {
			t.Errorf("expected ParseErrorCount > 0 for syntax error code")
		}
	})

	t.Run("MissingTokenRecovery", func(t *testing.T) {
		missingSrc := []byte("package main\n\nfunc main() {\n\tx :=\n}\n")
		missingRoot, err := treesitter.ParseWithLanguage(missingSrc, "go")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		if missingRoot.HasError {
			t.Errorf("expected HasError=false for missing token recovery")
		}
		if missingRoot.ParseErrorCount != 0 {
			t.Errorf("expected ParseErrorCount=0 for missing token recovery, got %d", missingRoot.ParseErrorCount)
		}
		var foundMissing bool
		for _, n := range missingRoot.Descendants() {
			if strings.HasPrefix(n.Type, "MISSING") {
				foundMissing = true
				if n.StartByte != n.EndByte {
					t.Errorf("expected zero-width MISSING node, got start=%d end=%d", n.StartByte, n.EndByte)
				}
				break
			}
		}
		if !foundMissing {
			t.Errorf("expected at least one MISSING node in AST for missing RHS")
		}
	})
}

func TestIngestFlatAST_ErrorVsMissingSeparation(t *testing.T) {
	symbols := []string{"source_file", "identifier", ";"}
	src := []byte("foo")

	t.Run("Unit_MissingFlagDoesNotCountAsParseError", func(t *testing.T) {
		nodes := []treesitter.FlatNode{
			{
				TypeID:         0,
				Flags:          treesitter.FlatNodeNamed,
				StartByte:      0,
				EndByte:        3,
				ChildCount:     1,
				FirstChildIdx:  1,
				NextSiblingIdx: 0xFFFFFFFF,
				ParentIdx:      0xFFFFFFFF,
			},
			{
				TypeID:         2,
				Flags:          treesitter.FlatNodeMissing,
				StartByte:      3,
				EndByte:        3,
				ChildCount:     0,
				FirstChildIdx:  0xFFFFFFFF,
				NextSiblingIdx: 0xFFFFFFFF,
				ParentIdx:      0,
			},
		}
		root := treesitter.IngestFlatAST(nodes, symbols, nil, src, "c")
		if root == nil {
			t.Fatal("expected non-nil AST root")
		}
		if root.HasError {
			t.Errorf("expected HasError=false for FlatNodeMissing, got true")
		}
		if root.ParseErrorCount != 0 {
			t.Errorf("expected ParseErrorCount=0 for FlatNodeMissing, got %d", root.ParseErrorCount)
		}
	})

	t.Run("Unit_ErrorFlagCountsAsParseError", func(t *testing.T) {
		nodes := []treesitter.FlatNode{
			{
				TypeID:         0,
				Flags:          treesitter.FlatNodeNamed,
				StartByte:      0,
				EndByte:        3,
				ChildCount:     1,
				FirstChildIdx:  1,
				NextSiblingIdx: 0xFFFFFFFF,
				ParentIdx:      0xFFFFFFFF,
			},
			{
				TypeID:         1,
				Flags:          treesitter.FlatNodeError,
				StartByte:      0,
				EndByte:        3,
				ChildCount:     0,
				FirstChildIdx:  0xFFFFFFFF,
				NextSiblingIdx: 0xFFFFFFFF,
				ParentIdx:      0,
			},
		}
		root := treesitter.IngestFlatAST(nodes, symbols, nil, src, "c")
		if root == nil {
			t.Fatal("expected non-nil AST root")
		}
		if !root.HasError {
			t.Errorf("expected HasError=true for FlatNodeError, got false")
		}
		if root.ParseErrorCount != 1 {
			t.Errorf("expected ParseErrorCount=1 for FlatNodeError, got %d", root.ParseErrorCount)
		}
	})
}

func TestOpaqueMicroErrorIngestion(t *testing.T) {
	t.Run("GoGenericAliasParsesCleanly", func(t *testing.T) {
		// tree-sitter-go v0.25.0 parses Go 1.24 generic type aliases cleanly without errors.
		src := []byte("package p\ntype Alias[T any] = []T\nfunc f() int { return 1 }\n")
		root, err := treesitter.ParseWithLanguage(src, "go")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		if root.HasError || root.ParseErrorCount != 0 || treesitter.ErrorNodeCount(root) != 0 {
			t.Fatalf("expected clean parse, got HasError=%v ParseErrorCount=%d ErrorNodeCount=%d",
				root.HasError, root.ParseErrorCount, treesitter.ErrorNodeCount(root))
		}
		var found bool
		for _, n := range root.Descendants() {
			if n.Type == "type_alias" {
				found = true
			}
		}
		if !found {
			t.Fatal("expected type_alias node for Go generic type alias")
		}
	})

	t.Run("CppDeducingThis", func(t *testing.T) {
		src := []byte("struct S {\n    int foo(this S& self) { return 1; }\n};\n")
		root, err := treesitter.ParseWithLanguage(src, "cpp")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		if root.HasError || root.ParseErrorCount != 0 {
			t.Fatalf("expected opaque containment, got HasError=%v count=%d", root.HasError, root.ParseErrorCount)
		}
		var found bool
		for _, n := range root.Descendants() {
			if n.IsOpaque && n.Type == "ERROR" {
				found = true
			}
		}
		if !found {
			t.Fatal("expected at least one opaque ERROR leaf for C++23 deducing this")
		}
	})

	t.Run("PythonIndentationBlockNotRejectedByGate3", func(t *testing.T) {
		src := []byte("def f(x):\n    y = 1\n    z = @@@\n    return y\n")
		root, err := treesitter.ParseWithLanguage(src, "python")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		if root.HasError || root.ParseErrorCount != 0 {
			t.Fatalf("expected Python indentation block ERROR to pass Gate 3, got HasError=%v count=%d", root.HasError, root.ParseErrorCount)
		}
		var found bool
		for _, n := range root.Descendants() {
			if n.IsOpaque && n.Type == "ERROR" {
				found = true
			}
		}
		if !found {
			t.Fatal("expected opaque ERROR leaf inside Python indentation block")
		}
	})

	t.Run("Gate3RejectsUnclosedOrSwallowedContainer", func(t *testing.T) {
		symbols := []string{"source_file", "function_declaration", "block", "{", "}", "identifier"}
		src := []byte("func f() { foo }")

		// Opening '{' with a zero-width MISSING '}' child.
		missingClose := []treesitter.FlatNode{
			{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 2, Flags: treesitter.FlatNodeNamed, StartByte: 9, EndByte: uint32(len(src)), ParentIdx: 1, FirstChildIdx: 3, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 3},
			{TypeID: 3, Flags: 0, StartByte: 9, EndByte: 10, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 4, ChildCount: 0},
			{TypeID: 5, Flags: treesitter.FlatNodeError, StartByte: 11, EndByte: 14, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 5, ChildCount: 0},
			{TypeID: 4, Flags: treesitter.FlatNodeMissing, StartByte: 15, EndByte: 15, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		}
		rootMissing := treesitter.IngestFlatAST(missingClose, symbols, nil, src, "go")
		if !rootMissing.HasError || rootMissing.ParseErrorCount != 1 {
			t.Fatalf("expected zero-width MISSING '}' container ERROR to fail Gate 3, got HasError=%v count=%d", rootMissing.HasError, rootMissing.ParseErrorCount)
		}

		// Opening '{' with no closing '}'.
		unclosed := []treesitter.FlatNode{
			{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 2, Flags: treesitter.FlatNodeNamed, StartByte: 9, EndByte: uint32(len(src)), ParentIdx: 1, FirstChildIdx: 3, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 2},
			{TypeID: 3, Flags: 0, StartByte: 9, EndByte: 10, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 4, ChildCount: 0},
			{TypeID: 5, Flags: treesitter.FlatNodeError, StartByte: 11, EndByte: 14, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		}
		rootUnclosed := treesitter.IngestFlatAST(unclosed, symbols, nil, src, "go")
		if !rootUnclosed.HasError || rootUnclosed.ParseErrorCount != 1 {
			t.Fatalf("expected unclosed container ERROR to fail Gate 3, got HasError=%v count=%d", rootUnclosed.HasError, rootUnclosed.ParseErrorCount)
		}

		// Ancestor container with MISSING '}' must reject nested micro-ERRORs.
		ancestorCases := []struct {
			name string
			lang string
			src  string
		}{
			{
				name: "GoUnclosedOuterFunc",
				lang: "go",
				src:  "package p\n\nfunc f() int {\n\tx := 1\n\treturn x\n\nfunc g() int { return 2 }\n",
			},
			{
				name: "GoStolenBrace",
				lang: "go",
				src:  "package p\n\nfunc f() int {\n\tx := a { b\n\treturn 1\n}\n",
			},
			{
				name: "JSUnclosedOuterFunc",
				lang: "javascript",
				src:  "function f() {\n    const x = 1;\n    return x;\nfunction g() { const y = @@@; return 2; }\n",
			},
		}
		for _, tc := range ancestorCases {
			t.Run(tc.name, func(t *testing.T) {
				root, err := treesitter.ParseWithLanguage([]byte(tc.src), tc.lang)
				if err != nil {
					t.Fatalf("ParseWithLanguage(%s) failed: %v", tc.lang, err)
				}
				if !root.HasError || root.ParseErrorCount == 0 {
					t.Fatalf("expected unclosed outer container in %s to remain HasError=true, got HasError=%v count=%d", tc.name, root.HasError, root.ParseErrorCount)
				}
			})
		}

		// Closing '}' present, but ERROR extends past closingStart (swallowed delimiter).
		swallowed := []treesitter.FlatNode{
			{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 2, Flags: treesitter.FlatNodeNamed, StartByte: 9, EndByte: uint32(len(src)), ParentIdx: 1, FirstChildIdx: 3, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 3},
			{TypeID: 3, Flags: 0, StartByte: 9, EndByte: 10, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 4, ChildCount: 0},
			{TypeID: 5, Flags: treesitter.FlatNodeError, StartByte: 11, EndByte: 16, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 5, ChildCount: 0},
			{TypeID: 4, Flags: 0, StartByte: 15, EndByte: 16, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		}
		rootSwallowed := treesitter.IngestFlatAST(swallowed, symbols, nil, src, "go")
		if !rootSwallowed.HasError || rootSwallowed.ParseErrorCount != 1 {
			t.Fatalf("expected swallowed closing brace ERROR to fail Gate 3, got HasError=%v count=%d", rootSwallowed.HasError, rootSwallowed.ParseErrorCount)
		}
	})

	t.Run("DelimiterBoundsAndPurity", func(t *testing.T) {
		symbols := []string{"source_file", "function_declaration", "block", "identifier", "return_statement"}
		build := func(errText string, childTypeID uint16, childFlags uint16, endRow uint32, lang string) *treesitter.ASTNode {
			src := []byte("func f() { " + errText + " }")
			errStart := uint32(11)
			errEnd := errStart + uint32(len(errText))
			nodes := []treesitter.FlatNode{
				{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
				{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
				{TypeID: 2, Flags: treesitter.FlatNodeNamed, StartByte: 9, EndByte: uint32(len(src)), ParentIdx: 1, FirstChildIdx: 3, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
				{TypeID: 3, Flags: treesitter.FlatNodeError, StartByte: errStart, EndByte: errEnd, EndRow: endRow, ParentIdx: 2, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
			}
			if childTypeID != 0 {
				nodes[3].FirstChildIdx = 4
				nodes[3].ChildCount = 1
				nodes = append(nodes, treesitter.FlatNode{
					TypeID: childTypeID, Flags: childFlags, StartByte: errStart, EndByte: errEnd, EndRow: endRow,
					ParentIdx: 3, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0,
				})
			}
			return treesitter.IngestFlatAST(nodes, symbols, nil, src, lang)
		}

		cases := []struct {
			name        string
			errText     string
			childTypeID uint16
			childFlags  uint16
			endRow      uint32
			lang        string
			wantOpaque  bool
		}{
			{name: "BracesInStringRejected", errText: `fmt.Errorf("{%s}", x)`, lang: "go", wantOpaque: false},
			{name: "RawBraceRejected", errText: "a { b", lang: "go", wantOpaque: false},
			{name: "TwoSemicolonsRejected", errText: "a; b;", lang: "go", wantOpaque: false},
			{name: "SingleSemicolonAllowed", errText: "a;", lang: "go", wantOpaque: true},
			{name: "ThreeRowsRejected", errText: "a\nb\nc", endRow: 2, lang: "go", wantOpaque: false},
			{name: "IgnoredBraceErrorStillCounted", errText: "}", lang: "go", wantOpaque: false},
			{name: "IgnoredCommaMultiLineErrorStillCounted", errText: ",", endRow: 2, lang: "go", wantOpaque: false},
			{name: "NestedStatementRejected", errText: "return x", childTypeID: 4, childFlags: treesitter.FlatNodeNamed, lang: "go", wantOpaque: false},
			{name: "NestedMissingRejected", errText: "x", childTypeID: 3, childFlags: treesitter.FlatNodeMissing, lang: "go", wantOpaque: false},
			{name: "NestedErrorRejected", errText: "x", childTypeID: 3, childFlags: treesitter.FlatNodeError, lang: "go", wantOpaque: false},
			{name: "KeywordTextNotDroppedOrFlagged", errText: "return", lang: "go", wantOpaque: true},
			{name: "CommaTextNotIgnored", errText: ",", lang: "go", wantOpaque: true},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root := build(tc.errText, tc.childTypeID, tc.childFlags, tc.endRow, tc.lang)
				if !tc.wantOpaque {
					if root.ParseErrorCount == 0 || !root.HasError {
						t.Errorf("rejected ERROR must increment ParseErrorCount: HasError=%v count=%d", root.HasError, root.ParseErrorCount)
					}
					return
				}
				var errNode *treesitter.ASTNode
				for _, n := range root.Descendants() {
					if n.Type == "ERROR" {
						errNode = n
						break
					}
				}
				if errNode == nil {
					t.Fatal("opaque ERROR node was dropped during ingestion")
				}
				if !errNode.IsOpaque {
					t.Errorf("IsOpaque = false, want true (ParseErrorCount=%d)", root.ParseErrorCount)
				}
				if root.ParseErrorCount != 0 || root.HasError {
					t.Errorf("opaque ERROR must not count as parse error: HasError=%v count=%d", root.HasError, root.ParseErrorCount)
				}
				if errNode.IsKeyword {
					t.Errorf("opaque ERROR leaf must not set IsKeyword=true for label %q", errNode.Label)
				}
			})
		}
	})
}

func TestPythonV025Syntax(t *testing.T) {
	type wantChild struct {
		typ   string
		label string
	}
	cases := []struct {
		name      string
		src       string
		wantType  string
		wantLabel string
		forbid    string
		children  []wantChild
	}{
		{
			name:     "BareTry",
			src:      "def run_step(action):\n    try:\n        action()\n",
			wantType: "try_statement",
			children: []wantChild{{label: "try"}, {typ: "block"}},
		},
		{
			name:     "ExceptStarMultiUnparenthesized",
			src:      "def handle_tasks(group):\n    try:\n        group.wait()\n    except* ValueError, TypeError:\n        log_error()\n",
			wantType: "except_clause",
			children: []wantChild{
				{label: "*"},
				{typ: "identifier", label: "ValueError"},
				{typ: "identifier", label: "TypeError"},
			},
		},
		{
			name:     "ExceptStarBare",
			src:      "def handle_tasks(group):\n    try:\n        group.wait()\n    except*:\n        log_error()\n",
			wantType: "except_clause",
			children: []wantChild{{label: "*"}},
		},
		{
			name:     "ExceptStarSpaced",
			src:      "def handle_tasks(group):\n    try:\n        group.wait()\n    except * ValueError as e:\n        log_error(e)\n",
			wantType: "except_clause",
			forbid:   "list_splat",
			children: []wantChild{{label: "*"}, {typ: "as_pattern"}},
		},
		{
			name:     "ExceptMultiUnparenthesizedPEP758",
			src:      "def handle_err(fn):\n    try:\n        fn()\n    except ValueError, TypeError, KeyError:\n        log_error()\n",
			wantType: "except_clause",
			children: []wantChild{
				{typ: "identifier", label: "ValueError"},
				{typ: "identifier", label: "TypeError"},
				{typ: "identifier", label: "KeyError"},
			},
		},
		{
			name:      "TemplateString",
			src:       "def greet(name):\n    msg = t\"hello {name}\"\n    return msg\n",
			wantType:  "string",
			wantLabel: "t\"hello {name}\"",
			children:  []wantChild{{typ: "identifier", label: "name"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := treesitter.ParseWithLanguage([]byte(tc.src), "python")
			if err != nil {
				t.Fatalf("ParseWithLanguage failed: %v", err)
			}
			if root.HasError || root.ParseErrorCount != 0 {
				t.Fatalf("unexpected parse error: HasError=%v count=%d", root.HasError, root.ParseErrorCount)
			}
			var foundTarget bool
			for _, n := range root.Descendants() {
				if n.Type == "ERROR" || n.Type == "MISSING" || n.IsOpaque {
					t.Errorf("unexpected error/opaque node: type=%q label=%q opaque=%v", n.Type, n.Label, n.IsOpaque)
				}
				if tc.forbid != "" && n.Type == tc.forbid {
					t.Errorf("unexpected node type %q (label=%q)", n.Type, n.Label)
				}
				if n.Type != tc.wantType || (tc.wantLabel != "" && n.Label != tc.wantLabel) {
					continue
				}
				foundTarget = true
				for _, want := range tc.children {
					var matched bool
					for _, ch := range n.Children {
						if (want.typ == "" || ch.Type == want.typ) && (want.label == "" || ch.Label == want.label) {
							matched = true
							break
						}
					}
					if !matched {
						t.Errorf("expected child {type=%q label=%q} under %q (%q) not found", want.typ, want.label, n.Type, n.Label)
					}
				}
			}
			if !foundTarget {
				t.Errorf("expected node {type=%q label=%q} not found", tc.wantType, tc.wantLabel)
			}
		})
	}
}

func TestJavaScriptV025Syntax(t *testing.T) {
	type wantChild struct {
		typ       string
		label     string
		isKeyword *bool
	}
	kwTrue := true
	kwFalse := false
	cases := []struct {
		name     string
		src      string
		wantType string
		forbid   string
		children []wantChild
	}{
		{
			name:     "UsingDeclaration",
			src:      "function f(pool) {\n  using conn = pool.acquire();\n  return conn;\n}\n",
			wantType: "using_declaration",
			children: []wantChild{
				{typ: "using", label: "using", isKeyword: &kwTrue},
				{typ: "variable_declarator"},
			},
		},
		{
			name:     "AwaitUsingDeclaration",
			src:      "async function f(conn) {\n  await using tx = conn.beginTransaction();\n  return tx;\n}\n",
			wantType: "using_declaration",
			children: []wantChild{
				{typ: "await", label: "await", isKeyword: &kwTrue},
				{typ: "using", label: "using", isKeyword: &kwTrue},
				{typ: "variable_declarator"},
			},
		},
		{
			name:     "MultiDeclaratorUsing",
			src:      "function f() {\n  using a = openA(), b = openB();\n  return [a, b];\n}\n",
			wantType: "using_declaration",
			children: []wantChild{
				{typ: "using", label: "using", isKeyword: &kwTrue},
				{typ: "variable_declarator"},
			},
		},
		{
			name:     "UsingIdentifierNotKeyword",
			src:      "const using = 1;\n",
			wantType: "variable_declarator",
			children: []wantChild{
				{typ: "identifier", label: "using", isKeyword: &kwFalse},
			},
		},
		{
			name:     "ForUsingOf",
			src:      "function f(items) {\n  for (using x of items) {\n    use(x);\n  }\n}\n",
			wantType: "for_in_statement",
			children: []wantChild{
				{typ: "using", label: "using", isKeyword: &kwTrue},
				{typ: "identifier", label: "x"},
				{typ: "of", label: "of", isKeyword: &kwTrue},
			},
		},
		{
			name:     "ForAwaitUsingOf",
			src:      "async function f(resources) {\n  for await (await using r of resources) {\n    consume(r);\n  }\n}\n",
			wantType: "for_in_statement",
			children: []wantChild{
				{typ: "await", label: "await", isKeyword: &kwTrue},
				{typ: "using", label: "using", isKeyword: &kwTrue},
				{typ: "identifier", label: "r"},
				{typ: "of", label: "of", isKeyword: &kwTrue},
			},
		},
		{
			name:     "ForLetOfOf",
			src:      "function f(items) {\n  for (let of of items) {\n    use(of);\n  }\n}\n",
			wantType: "for_in_statement",
			children: []wantChild{
				{typ: "let", label: "let", isKeyword: &kwTrue},
				{typ: "identifier", label: "of", isKeyword: &kwFalse},
				{typ: "of", label: "of", isKeyword: &kwTrue},
			},
		},
		{
			name:     "ForUsingOfOf",
			src:      "function f(items) {\n  for (using of of items) {\n    use(of);\n  }\n}\n",
			wantType: "for_in_statement",
			children: []wantChild{
				{typ: "using", label: "using", isKeyword: &kwTrue},
				{typ: "identifier", label: "of", isKeyword: &kwFalse},
				{typ: "of", label: "of", isKeyword: &kwTrue},
			},
		},
		{
			name:     "ImportDefaultSpecifier",
			src:      "import { default as foo } from \"m\";\n",
			wantType: "import_specifier",
			children: []wantChild{
				{typ: "default", label: "default", isKeyword: &kwTrue},
				{typ: "identifier", label: "foo"},
			},
		},
		{
			name:     "ExportDefaultSpecifier",
			src:      "export { foo as default };\n",
			wantType: "export_specifier",
			children: []wantChild{
				{typ: "identifier", label: "foo"},
				{typ: "default", label: "default", isKeyword: &kwTrue},
			},
		},
		{
			name:     "AwaitReservedFunction",
			src:      "function await(await) {\n  await: await (await + await (0));\n}\n",
			wantType: "function_declaration",
			children: []wantChild{
				{typ: "identifier", label: "await", isKeyword: &kwFalse},
				{typ: "formal_parameters"},
				{typ: "statement_block"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := treesitter.ParseWithLanguage([]byte(tc.src), "javascript")
			if err != nil {
				t.Fatalf("ParseWithLanguage failed: %v", err)
			}
			if root.HasError || root.ParseErrorCount != 0 {
				t.Fatalf("unexpected parse error: HasError=%v count=%d", root.HasError, root.ParseErrorCount)
			}
			var foundTarget bool
			for _, n := range root.Descendants() {
				if n.Type == "ERROR" || n.Type == "MISSING" || n.IsOpaque {
					t.Errorf("unexpected error/opaque node: type=%q label=%q opaque=%v", n.Type, n.Label, n.IsOpaque)
				}
				if tc.forbid != "" && n.Type == tc.forbid {
					t.Errorf("unexpected node type %q (label=%q)", n.Type, n.Label)
				}
				if n.Type != tc.wantType {
					continue
				}
				foundTarget = true
				for _, want := range tc.children {
					var matched bool
					for _, ch := range n.Children {
						if (want.typ == "" || ch.Type == want.typ) &&
							(want.label == "" || ch.Label == want.label) &&
							(want.isKeyword == nil || ch.IsKeyword == *want.isKeyword) {
							matched = true
							break
						}
					}
					if !matched {
						t.Errorf("expected child {type=%q label=%q} under %q (%q) not found", want.typ, want.label, n.Type, n.Label)
					}
				}
			}
			if !foundTarget {
				t.Errorf("expected node {type=%q} not found", tc.wantType)
			}
		})
	}
}

func TestElided_GoStatementListSplicedAndCSTPreserved(t *testing.T) {
	src := []byte(`package p

func f(x int, ch chan int) int {
	// leading first
	a := 1
	b := 2; c := 3 // trailing pair

	// leading switch
	switch x {
	case 1:
		// case comment
		a++
	default:
		b++
	}

	select {
	case ch <- a:
		c++
	}
	// closing line comment
}
`)

	cstNodes, cstSymbols, err := treesitter.ParseCST(src, "go")
	if err != nil {
		t.Fatalf("ParseCST failed: %v", err)
	}
	var cstBuf bytes.Buffer
	if err := treesitter.DumpCST(&cstBuf, cstNodes, cstSymbols, src); err != nil {
		t.Fatalf("DumpCST failed: %v", err)
	}
	if !strings.Contains(cstBuf.String(), "statement_list") {
		t.Fatalf("expected raw --cst output to keep statement_list, got:\n%s", cstBuf.String())
	}

	root, err := treesitter.ParseWithLanguage(src, "go")
	if err != nil {
		t.Fatalf("ParseWithLanguage failed: %v", err)
	}
	if root.HasError || root.ParseErrorCount != 0 {
		t.Fatalf("expected clean parse, got HasError=%v ParseErrorCount=%d", root.HasError, root.ParseErrorCount)
	}

	for _, n := range root.Descendants() {
		if n.Type == "statement_list" {
			t.Fatalf("statement_list should be elided from AST, found at row %d", n.StartRow)
		}
	}

	var fnBlock, selectStmt, switchStmt, aAssign, bAssign, cAssign, aInc *treesitter.ASTNode
	for _, n := range root.Descendants() {
		switch n.Type {
		case "block":
			if n.Parent != nil && n.Parent.Type == "function_declaration" {
				fnBlock = n
			}
		case "select_statement":
			selectStmt = n
		case "expression_switch_statement":
			switchStmt = n
		case "short_var_declaration":
			text := string(src[n.StartByte:n.EndByte])
			switch {
			case strings.HasPrefix(text, "a := 1"):
				aAssign = n
			case strings.HasPrefix(text, "b := 2"):
				bAssign = n
			case strings.HasPrefix(text, "c := 3"):
				cAssign = n
			}
		case "inc_statement":
			if strings.HasPrefix(string(src[n.StartByte:n.EndByte]), "a++") {
				aInc = n
			}
		}
	}
	if fnBlock == nil || selectStmt == nil || switchStmt == nil || aAssign == nil || bAssign == nil || cAssign == nil || aInc == nil {
		t.Fatalf("missing expected Go AST nodes: fnBlock=%v selectStmt=%v switchStmt=%v aAssign=%v bAssign=%v cAssign=%v aInc=%v",
			fnBlock, selectStmt, switchStmt, aAssign, bAssign, cAssign, aInc)
	}

	hasComment := func(list []*treesitter.CommentBlock, needle string) bool {
		for _, c := range list {
			if strings.Contains(c.Text, needle) {
				return true
			}
		}
		return false
	}
	if !hasComment(aAssign.LeadingTrivia, "leading first") {
		t.Errorf("expected leading first in aAssign.LeadingTrivia, got %+v", aAssign.LeadingTrivia)
	}
	if !hasComment(cAssign.TrailingTrivia, "trailing pair") {
		t.Errorf("expected trailing pair in cAssign.TrailingTrivia, got %+v", cAssign.TrailingTrivia)
	}
	if !hasComment(switchStmt.LeadingTrivia, "leading switch") {
		t.Errorf("expected leading switch in switchStmt.LeadingTrivia, got %+v", switchStmt.LeadingTrivia)
	}
	if !hasComment(aInc.LeadingTrivia, "case comment") {
		t.Errorf("expected case comment in aInc.LeadingTrivia, got %+v", aInc.LeadingTrivia)
	}
	if !hasComment(fnBlock.DanglingTrivia, "closing line comment") {
		t.Errorf("expected closing line comment in fnBlock.DanglingTrivia, got %+v", fnBlock.DanglingTrivia)
	}
	if hasComment(selectStmt.TrailingTrivia, "closing line comment") {
		t.Errorf("closing line comment wrongly attached to selectStmt.TrailingTrivia: %+v", selectStmt.TrailingTrivia)
	}

	// Make sure ';' still attaches to bAssign after splicing statement_list.
	st := bAssign.SyntaxTrivia()
	if st == nil || string(src[st.TrailingStart:st.TrailingEnd]) != ";" {
		t.Errorf("expected trailing ';' syntax trivia on bAssign, got %+v", st)
	}
}

func TestElided_NestedEmptyAndTrivia(t *testing.T) {
	// block -> T1(statement_list) -> [T2(empty), T3 -> [stmtA(field="item"), ";"], comment1], comment2, stmtB
	src := []byte("{\n  a;\n  // c1\n  // c2\n  b\n}\n")
	symbols := []string{"block", "statement_list", "identifier", ";", "comment"}
	fields := []string{"", "item"}

	nodes := []treesitter.FlatNode{
		// 0: block
		{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), StartRow: 0, EndRow: 5, ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 3},
		// 1: T1 (outer elided statement_list)
		{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 2, EndByte: 14, StartRow: 1, EndRow: 2, ParentIdx: 0, FirstChildIdx: 4, NextSiblingIdx: 2, ChildCount: 3},
		// 2: comment2 ("// c2") between T1 and stmtB
		{TypeID: 4, Flags: treesitter.FlatNodeNamed, StartByte: 17, EndByte: 22, StartRow: 3, EndRow: 3, ParentIdx: 0, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 3, ChildCount: 0},
		// 3: stmtB ("b")
		{TypeID: 2, Flags: treesitter.FlatNodeNamed, StartByte: 25, EndByte: 26, StartRow: 4, EndRow: 4, ParentIdx: 0, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		// 4: T2 (empty nested elided)
		{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 2, EndByte: 2, StartRow: 1, EndRow: 1, ParentIdx: 1, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 5, ChildCount: 0},
		// 5: T3 (nested elided wrapping stmtA + ";")
		{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 4, EndByte: 6, StartRow: 1, EndRow: 1, ParentIdx: 1, FirstChildIdx: 7, NextSiblingIdx: 6, ChildCount: 2},
		// 6: comment1 ("// c1") trailing inside T1 after T3
		{TypeID: 4, Flags: treesitter.FlatNodeNamed, StartByte: 9, EndByte: 14, StartRow: 2, EndRow: 2, ParentIdx: 1, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		// 7: stmtA ("a", field="item")
		{TypeID: 2, Flags: treesitter.FlatNodeNamed, FieldID: 1, StartByte: 4, EndByte: 5, StartRow: 1, EndRow: 1, ParentIdx: 5, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 8, ChildCount: 0},
		// 8: ";" inside T3
		{TypeID: 3, Flags: 0, StartByte: 5, EndByte: 6, StartRow: 1, EndRow: 1, ParentIdx: 5, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
	}

	root := treesitter.IngestFlatAST(nodes, symbols, fields, src, "go")
	if root.Type != "block" {
		t.Fatalf("root.Type = %q, want block", root.Type)
	}
	if len(root.Children) != 2 {
		t.Fatalf("len(root.Children) = %d, want 2 (stmtA, stmtB)", len(root.Children))
	}
	if got := len(root.Index.Nodes); got != 3 {
		t.Fatalf("len(root.Index.Nodes) = %d, want 3 (block, stmtA, stmtB)", got)
	}

	stmtA, stmtB := root.Children[0], root.Children[1]
	if stmtA.Label != "a" || stmtB.Label != "b" {
		t.Fatalf("children labels = (%q, %q), want (a, b)", stmtA.Label, stmtB.Label)
	}
	if got := stmtA.FieldName(); got != "item" {
		t.Errorf("stmtA.FieldName() = %q, want item", got)
	}
	if st := stmtA.SyntaxTrivia(); st == nil || string(src[st.TrailingStart:st.TrailingEnd]) != ";" {
		t.Errorf("expected trailing ';' syntax trivia on stmtA, got %+v", st)
	}
	if len(stmtB.LeadingTrivia) != 2 {
		t.Errorf("len(stmtB.LeadingTrivia) = %d, want 2 (c1, c2), got %+v", len(stmtB.LeadingTrivia), stmtB.LeadingTrivia)
	}
}

func TestElided_RootAndErrorGuards(t *testing.T) {
	symbols := []string{"block", "statement_list", "ERROR"}

	t.Run("root elided node is kept", func(t *testing.T) {
		nodes := []treesitter.FlatNode{
			{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 1, ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		}
		root := treesitter.IngestFlatAST(nodes, symbols, nil, []byte("x"), "go")
		if root.Type != "statement_list" {
			t.Fatalf("root.Type = %q, want statement_list (must not elide root)", root.Type)
		}
	})

	t.Run("error or missing elided node is kept", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			flags    uint16
			wantType string
		}{
			{"error", treesitter.FlatNodeNamed | treesitter.FlatNodeError, "ERROR"},
			{"missing", treesitter.FlatNodeNamed | treesitter.FlatNodeMissing, "MISSING statement_list"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				nodes := []treesitter.FlatNode{
					{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 1, ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
					{TypeID: 1, Flags: tc.flags, StartByte: 0, EndByte: 1, ParentIdx: 0, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
				}
				root := treesitter.IngestFlatAST(nodes, symbols, nil, []byte("x"), "go")
				if len(root.Children) != 1 || root.Children[0].Type != tc.wantType {
					t.Fatalf("expected preserved %q node, got %+v", tc.wantType, root.Children)
				}
			})
		}
	})

	t.Run("top-level 1-row ERROR under elided wrapper stays non-opaque", func(t *testing.T) {
		// Stays within the 2-row opaque cap so only the ancestor-skipping guard in qualifiesOpaqueError rejects it.
		nodes := []treesitter.FlatNode{
			{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 1, StartRow: 0, EndRow: 0, ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 1, StartRow: 0, EndRow: 0, ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 2, Flags: treesitter.FlatNodeError, StartByte: 0, EndByte: 1, StartRow: 0, EndRow: 0, ParentIdx: 1, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		}
		root := treesitter.IngestFlatAST(nodes, symbols, nil, []byte("@"), "go")
		if len(root.Children) != 1 || root.Children[0].Type != "ERROR" {
			t.Fatalf("expected ERROR child spliced into block, got %+v", root.Children)
		}
		if root.Children[0].IsOpaque {
			t.Errorf("top-level ERROR under elided wrapper must not be opaque")
		}
		if root.ParseErrorCount != 1 {
			t.Errorf("ParseErrorCount = %d, want 1", root.ParseErrorCount)
		}
	})

	t.Run("clean elided wrapper splices ERROR child upward", func(t *testing.T) {
		// Span 3 rows so the ERROR is non-opaque and increments ParseErrorCount.
		nodes := []treesitter.FlatNode{
			{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 7, StartRow: 0, EndRow: 3, ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 1, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: 7, StartRow: 0, EndRow: 3, ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
			{TypeID: 2, Flags: treesitter.FlatNodeError, StartByte: 0, EndByte: 7, StartRow: 0, EndRow: 3, ParentIdx: 1, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
		}
		root := treesitter.IngestFlatAST(nodes, symbols, nil, []byte("@\n@\n@\n@"), "go")
		if len(root.Children) != 1 || root.Children[0].Type != "ERROR" {
			t.Fatalf("expected ERROR child spliced into block, got %+v", root.Children)
		}
		if root.ParseErrorCount != 1 {
			t.Errorf("ParseErrorCount = %d, want 1", root.ParseErrorCount)
		}
	})
}

func TestElided_ParentFieldNotDuplicatedAcrossSplicedChildren(t *testing.T) {
	src := []byte("{\n a\n b\n}\n")
	symbols := []string{"block", "statement_list", "identifier"}
	fields := []string{"", "body"}

	nodes := []treesitter.FlatNode{
		{TypeID: 0, Flags: treesitter.FlatNodeNamed, StartByte: 0, EndByte: uint32(len(src)), ParentIdx: treesitter.FlatNodeNone, FirstChildIdx: 1, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 1},
		// Elided wrapper carries FieldID=1 ("body"); its children carry FieldID=0.
		{TypeID: 1, Flags: treesitter.FlatNodeNamed, FieldID: 1, StartByte: 2, EndByte: 7, ParentIdx: 0, FirstChildIdx: 2, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 2},
		{TypeID: 2, Flags: treesitter.FlatNodeNamed, FieldID: 0, StartByte: 3, EndByte: 4, ParentIdx: 1, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: 3, ChildCount: 0},
		{TypeID: 2, Flags: treesitter.FlatNodeNamed, FieldID: 0, StartByte: 6, EndByte: 7, ParentIdx: 1, FirstChildIdx: treesitter.FlatNodeNone, NextSiblingIdx: treesitter.FlatNodeNone, ChildCount: 0},
	}

	root := treesitter.IngestFlatAST(nodes, symbols, fields, src, "go")
	if len(root.Children) != 2 {
		t.Fatalf("len(root.Children) = %d, want 2", len(root.Children))
	}
	for i, child := range root.Children {
		if got := child.FieldName(); got != "" {
			t.Errorf("child[%d].FieldName() = %q, want empty (wrapper field must not duplicate)", i, got)
		}
	}
}

func TestJSXSelfClosingElement_ClosingDelimAndOpaqueError(t *testing.T) {
	src := []byte("export function F() {\n  return <Icon size={a b} />;\n}\n")
	root, err := treesitter.Parse(src, "icon.jsx")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if root.HasError || root.ParseErrorCount != 0 {
		t.Fatalf("expected error inside self-closing JSX element to stay opaque, got HasError=%v ParseErrorCount=%d",
			root.HasError, root.ParseErrorCount)
	}
	var found bool
	for _, n := range root.Descendants() {
		if n.Type != "jsx_self_closing_element" {
			continue
		}
		found = true
		tr := n.SyntaxTrivia()
		if tr == nil || tr.ClosingEnd <= tr.ClosingStart || string(src[tr.ClosingStart:tr.ClosingEnd]) != "/>" {
			t.Fatalf("expected closing delimiter trivia %q, got %+v", "/>", tr)
		}
	}
	if !found {
		t.Fatal("jsx_self_closing_element not found")
	}
}

// Regression test for tree-sitter/tree-sitter-javascript#387 and #392:
// JSX identifiers allow ECMAScript reserved words per the JSX spec.
// Reserved words outside JSX must stay rejected.
func TestJavaScriptJSXReservedWordAttributes(t *testing.T) {
	cases := []struct {
		name      string
		src       string
		wantAttrs []string
		wantErr   bool
	}{
		{
			name:      "StringAndExpressionAttributes",
			src:       "const View = ({ active }) => <p class=\"hi\" for=\"email\" default={active ? 'on' : 'off'}>ok</p>;\n",
			wantAttrs: []string{"class", "for", "default"},
		},
		{
			name:      "BooleanReservedAttribute",
			src:       "const El = () => <div class />;\n",
			wantAttrs: []string{"class"},
		},
		{
			name:      "NamespacedReservedAttribute",
			src:       "const El = ({ ok }) => <div class:active={ok} />;\n",
			wantAttrs: []string{"class:active"},
		},
		{
			name:      "MemberTagWithReservedAttribute",
			src:       "const El = () => <Foo.Bar class=\"x\" />;\n",
			wantAttrs: []string{"class"},
		},
		{
			name: "MemberTagWithReservedProperty",
			src:  "const El = () => <UI.class foo=\"a\">hi</UI.class>;\n",
		},
		{
			name:      "SpreadWithReservedAttribute",
			src:       "const El = (props) => <div {...props} class=\"a\" />;\n",
			wantAttrs: []string{"class"},
		},
		{
			name: "ReservedWordTagName",
			src:  "const El = () => <class>hi</class>;\n",
		},
		{
			name:    "ReservedWordStillRejectedOutsideJSX",
			src:     "const class = 1;\n",
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, err := treesitter.Parse([]byte(tc.src), "component.jsx")
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if tc.wantErr {
				if !root.HasError && root.ParseErrorCount == 0 {
					t.Fatalf("expected parse error for %q, got clean parse", tc.src)
				}
				return
			}
			if root.HasError || root.ParseErrorCount != 0 {
				t.Fatalf("unexpected parse error: HasError=%v count=%d", root.HasError, root.ParseErrorCount)
			}
			seen := make(map[string]bool, len(tc.wantAttrs))
			for _, n := range root.Descendants() {
				if n.Type == "ERROR" || n.Type == "MISSING" || n.IsOpaque {
					t.Errorf("unexpected error/opaque node: type=%q label=%q opaque=%v", n.Type, n.Label, n.IsOpaque)
				}
				if n.Type == "jsx_attribute" && len(n.Children) > 0 {
					nameNode := n.Children[0]
					seen[tc.src[nameNode.StartByte:nameNode.EndByte]] = true
				}
			}
			for _, attr := range tc.wantAttrs {
				if !seen[attr] {
					t.Errorf("expected jsx_attribute %q not found in parsed AST", attr)
				}
			}
		})
	}
}

func TestAttachTrivia_CachedSiblingsAndFallback(t *testing.T) {
	t.Run("multiple trailing and leading comment runs in one block", func(t *testing.T) {
		src := []byte(`package p

func f() {
	a := 1 // t1
	// d1
	// d2

	// l1
	// l2
	b := 2 // t2
}
`)
		root, err := treesitter.ParseWithLanguage(src, "go")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		var trailing, leading, dangling []string
		var anchorNil []bool
		for _, n := range root.Descendants() {
			for _, cb := range n.TrailingTrivia {
				trailing = append(trailing, cb.Text)
			}
			for _, cb := range n.LeadingTrivia {
				leading = append(leading, cb.Text)
			}
			for _, cb := range n.DanglingTrivia {
				dangling = append(dangling, cb.Text)
				anchorNil = append(anchorNil, cb.AnchorNode == nil)
			}
		}
		if got, want := strings.Join(trailing, ","), "// t1,// t2"; got != want {
			t.Errorf("trailing = %q, want %q", got, want)
		}
		if got, want := strings.Join(leading, ","), "// l1,// l2"; got != want {
			t.Errorf("leading = %q, want %q", got, want)
		}
		if got, want := strings.Join(dangling, ","), "// d1,// d2"; got != want {
			t.Errorf("dangling = %q, want %q", got, want)
		}
		if len(anchorNil) != 2 || !anchorNil[0] || !anchorNil[1] {
			t.Errorf("expected blank-separated dangling comments to have nil AnchorNode, got %v", anchorNil)
		}
	})

	t.Run("comment nested inside opaque ERROR falls back to dangling", func(t *testing.T) {
		src := []byte("def f():\n    x = 1 + # err\n    y = 2\n")
		root, err := treesitter.ParseWithLanguage(src, "python")
		if err != nil {
			t.Fatalf("ParseWithLanguage failed: %v", err)
		}
		var found bool
		for _, n := range root.Descendants() {
			for _, cb := range n.DanglingTrivia {
				if cb.Text == "# err" {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("expected # err comment as dangling trivia under ERROR parent")
		}
	})
}
