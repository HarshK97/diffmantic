package engine

import (
	"slices"
	"testing"

	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

func TestGetDeclarationName(t *testing.T) {
	t.Run("function declaration", func(t *testing.T) {
		src := []byte("package main\nfunc foo() {}\n")
		tree, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := testutil.FindNodeByText(tree, src, "func foo() {}", "function_declaration")
		if err != nil {
			t.Fatal(err)
		}
		if got := getDeclarationName(fn); got != "foo" {
			t.Errorf("getDeclarationName = %q, want %q", got, "foo")
		}
	})

	t.Run("method declaration", func(t *testing.T) {
		src := []byte("package main\ntype S struct{}\nfunc (s S) Bar() {}\n")
		tree, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		fn, err := testutil.FindNodeByText(tree, src, "func (s S) Bar() {}", "method_declaration")
		if err != nil {
			t.Fatal(err)
		}
		if got := getDeclarationName(fn); got != "Bar" {
			t.Errorf("getDeclarationName = %q, want %q", got, "Bar")
		}
	})

	t.Run("nil node", func(t *testing.T) {
		if got := getDeclarationName(nil); got != "" {
			t.Errorf("getDeclarationName(nil) = %q, want empty", got)
		}
	})

	t.Run("no identifier child", func(t *testing.T) {
		src := []byte("package main\nfunc f() { return }\n")
		tree, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		ret, err := testutil.FindNodeByText(tree, src, "return", "return_statement")
		if err != nil {
			t.Fatal(err)
		}
		if got := getDeclarationName(ret); got != "" {
			t.Errorf("getDeclarationName = %q, want empty", got)
		}
	})

	t.Run("rust destructuring let ignores rhs selector", func(t *testing.T) {
		src := []byte("fn demo(state: &State) {\n    let (x, y) = state.pos;\n}\n")
		tree, err := treesitter.Parse(src, "test.rs")
		if err != nil {
			t.Fatal(err)
		}
		decl, err := testutil.FindNodeByText(tree, src, "let (x, y) = state.pos;", "let_declaration")
		if err != nil {
			t.Fatal(err)
		}
		if got := getDeclarationName(decl); got != "x" {
			t.Errorf("getDeclarationName = %q, want %q", got, "x")
		}
	})

	t.Run("rust reference trait impl skips lifetime", func(t *testing.T) {
		src := []byte("impl<'a> From<&'a str> for &'a MyType {\n    fn from(s: &'a str) -> Self { unimplemented!() }\n}\n")
		tree, err := treesitter.Parse(src, "test.rs")
		if err != nil {
			t.Fatal(err)
		}
		decl, err := testutil.FindNodeByText(tree, src, "impl<'a> From<&'a str> for &'a MyType", "impl_item")
		if err != nil {
			t.Fatal(err)
		}
		if got := getDeclarationName(decl); got != "From for MyType" {
			t.Errorf("getDeclarationName = %q, want %q", got, "From for MyType")
		}
		fn, err := testutil.FindNodeByText(tree, src, "fn from(s: &'a str) -> Self", "function_item")
		if err != nil {
			t.Fatal(err)
		}
		if got := getEnclosingContainerName(fn, rules.Get("rust")); got != "From for MyType" {
			t.Errorf("getEnclosingContainerName = %q, want %q", got, "From for MyType")
		}
	})

	t.Run("double-wrapped closure peels wrappers for container name", func(t *testing.T) {
		src := []byte("package p\nfunc demo() {\n\tf := (func(x int) { _ = x })\n\t_ = f\n}\n")
		tree, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		param, err := testutil.FindNodeByText(tree, src, "x int", "parameter_declaration")
		if err != nil {
			t.Fatal(err)
		}
		if got := getEnclosingContainerName(param, rules.Get("go")); got != "demo::f" {
			t.Errorf("getEnclosingContainerName = %q, want %q", got, "demo::f")
		}
	})

	t.Run("zig nested anonymous struct qualifies enclosing containers", func(t *testing.T) {
		src := []byte(`fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
    const a = struct {
        fn call(outer: *ASTNode, target: *ASTNode) usize {
            return countMatches(outer, target);
        }
    };
    const b = struct {
        fn call(outer: *ASTNode, target: *ASTNode) usize {
            return countHeaderMatches(outer, target);
        }
    };
    return a.call(t1, c) < b.call(t1, c);
}
`)
		tree, err := treesitter.Parse(src, "owner.zig")
		if err != nil {
			t.Fatal(err)
		}
		fnA, err := testutil.FindNodeByTextQuery(tree, src, testutil.TextQuery{Text: "fn call(outer: *ASTNode, target: *ASTNode)", Type: "function_declaration", Occurrence: 1})
		if err != nil {
			t.Fatal(err)
		}
		if got := getEnclosingContainerName(fnA, rules.Get("zig")); got != "hasForeignOwner::a" {
			t.Errorf("getEnclosingContainerName(a.call) = %q, want %q", got, "hasForeignOwner::a")
		}
		paramA, err := testutil.FindNodeByTextQuery(tree, src, testutil.TextQuery{Text: "outer: *ASTNode", Type: "parameter", Occurrence: 1})
		if err != nil {
			t.Fatal(err)
		}
		if got := getEnclosingContainerName(paramA, rules.Get("zig")); got != "hasForeignOwner::a::call" {
			t.Errorf("getEnclosingContainerName(a.call.outer) = %q, want %q", got, "hasForeignOwner::a::call")
		}
		paramB, err := testutil.FindNodeByTextQuery(tree, src, testutil.TextQuery{Text: "outer: *ASTNode", Type: "parameter", Occurrence: 2})
		if err != nil {
			t.Fatal(err)
		}
		if got := getEnclosingContainerName(paramB, rules.Get("zig")); got != "hasForeignOwner::b::call" {
			t.Errorf("getEnclosingContainerName(b.call.outer) = %q, want %q", got, "hasForeignOwner::b::call")
		}
	})

	nestedCases := []struct {
		name     string
		filename string
		lang     string
		src      string
		query    string
		nodeType string
		want     string
	}{
		{
			name:     "go method param",
			filename: "test.go",
			lang:     "go",
			src:      "package p\ntype S struct{}\nfunc (s *S) Foo(x int) {}\nfunc Bar(a int) (b int, c error) { return a, nil }\n",
			query:    "x int",
			nodeType: "parameter_declaration",
			want:     "S::Foo",
		},
		{
			name:     "go multi-return func param",
			filename: "test.go",
			lang:     "go",
			src:      "package p\ntype S struct{}\nfunc (s *S) Foo(x int) {}\nfunc Bar(a int) (b int, c error) { return a, nil }\n",
			query:    "a int",
			nodeType: "parameter_declaration",
			want:     "Bar",
		},
		{
			name:     "rust nested impl param",
			filename: "test.rs",
			lang:     "rust",
			src:      "mod m {\n    impl Foo {\n        fn call(&self, x: i32) {}\n    }\n}\n",
			query:    "x: i32",
			nodeType: "parameter",
			want:     "m::Foo::call",
		},
		{
			name:     "cpp nested namespace class param",
			filename: "test.cpp",
			lang:     "cpp",
			src:      "namespace a {\n    class S {\n        void call(int outer) {}\n    };\n}\n",
			query:    "int outer",
			nodeType: "parameter_declaration",
			want:     "a::S::call",
		},
		{
			name:     "lua nested function",
			filename: "test.lua",
			lang:     "lua",
			src:      "function M.encode()\n    local function inner(x)\n        return x\n    end\nend\n",
			query:    "local function inner(x)\n        return x\n    end",
			nodeType: "function_declaration",
			want:     "M.encode",
		},
		{
			name:     "java nested class param",
			filename: "Test.java",
			lang:     "java",
			src:      "class Outer {\n    class Inner {\n        void call(int outer) {}\n    }\n}\n",
			query:    "int outer",
			nodeType: "formal_parameter",
			want:     "Outer::Inner::call",
		},
		{
			name:     "python nested method",
			filename: "test.py",
			lang:     "python",
			src:      "class Outer:\n    def method(self, outer):\n        def inner(outer):\n            return outer\n",
			query:    "def inner(outer):\n            return outer",
			nodeType: "function_definition",
			want:     "Outer::method",
		},
		{
			name:     "typescript class method param",
			filename: "test.ts",
			lang:     "typescript",
			src:      "class Outer {\n    call(outer: number) {}\n}\n",
			query:    "outer: number",
			nodeType: "required_parameter",
			want:     "Outer::call",
		},
		{
			name:     "zig nested struct param",
			filename: "nested.zig",
			lang:     "zig",
			src:      "const Outer = struct {\n    const Inner = struct {\n        fn call(x: u32) u32 { return x; }\n    };\n};\n",
			query:    "x: u32",
			nodeType: "parameter",
			want:     "Outer::Inner::call",
		},
		{
			name:     "zig bare anonymous struct param",
			filename: "anon.zig",
			lang:     "zig",
			src:      "fn alpha() type {\n    return struct {\n        fn call(x: u32) u32 { return x; }\n    };\n}\n",
			query:    "x: u32",
			nodeType: "parameter",
			want:     "alpha::call",
		},
		{
			name:     "typescript object literal method param",
			filename: "owner.ts",
			lang:     "typescript",
			src:      "function hasForeignOwner() {\n    const a = {\n        call(outer: number): number { return outer; }\n    };\n    return a;\n}\n",
			query:    "outer: number",
			nodeType: "required_parameter",
			want:     "hasForeignOwner::a::call",
		},
		{
			name:     "tsx object literal method param",
			filename: "owner.tsx",
			lang:     "tsx",
			src:      "function hasForeignOwner() {\n    const a = {\n        call(outer: number): number { return outer; }\n    };\n    return a;\n}\n",
			query:    "outer: number",
			nodeType: "required_parameter",
			want:     "hasForeignOwner::a::call",
		},
		{
			name:     "typescript nested object literal pair method param",
			filename: "nested.ts",
			lang:     "typescript",
			src:      "function hasForeignOwner() {\n    const obj = {\n        a: {\n            call(outer: number): number { return outer; }\n        }\n    };\n    return obj;\n}\n",
			query:    "outer: number",
			nodeType: "required_parameter",
			want:     "hasForeignOwner::obj::a::call",
		},
		{
			name:     "typescript object literal arrow method param",
			filename: "arrow.ts",
			lang:     "typescript",
			src:      "function hasForeignOwner() {\n    const a = {\n        call: (outer: number): number => outer\n    };\n    return a;\n}\n",
			query:    "outer: number",
			nodeType: "required_parameter",
			want:     "hasForeignOwner::a::call",
		},
		{
			name:     "typescript object literal assignment method param",
			filename: "assign.ts",
			lang:     "typescript",
			src:      "function hasForeignOwner() {\n    let a;\n    a = {\n        call(outer: number): number { return outer; }\n    };\n    return a;\n}\n",
			query:    "outer: number",
			nodeType: "required_parameter",
			want:     "hasForeignOwner::a::call",
		},
		{
			name:     "typescript type alias object_type method",
			filename: "alias.ts",
			lang:     "typescript",
			src:      "type Foo = {\n    call(outer: number): number;\n};\n",
			query:    "call(outer: number): number",
			nodeType: "method_signature",
			want:     "Foo",
		},
		{
			name:     "javascript object literal method local decl",
			filename: "owner.js",
			lang:     "javascript",
			src:      "function hasForeignOwner() {\n    const a = {\n        call(outer) {\n            const body = outer;\n            return body;\n        }\n    };\n    return a;\n}\n",
			query:    "const body = outer;",
			nodeType: "lexical_declaration",
			want:     "hasForeignOwner::a::call",
		},
		{
			name:     "jsx object literal method local decl",
			filename: "owner.jsx",
			lang:     "javascript",
			src:      "function hasForeignOwner() {\n    const a = {\n        call(outer) {\n            const body = outer;\n            return body;\n        }\n    };\n    return a;\n}\n",
			query:    "const body = outer;",
			nodeType: "lexical_declaration",
			want:     "hasForeignOwner::a::call",
		},
	}

	for _, tc := range nestedCases {
		t.Run("nested container qualification/"+tc.name, func(t *testing.T) {
			src := []byte(tc.src)
			tree, err := treesitter.Parse(src, tc.filename)
			if err != nil {
				t.Fatal(err)
			}
			node, err := testutil.FindNodeByText(tree, src, tc.query, tc.nodeType)
			if err != nil {
				t.Fatal(err)
			}
			if got := getEnclosingContainerName(node, rules.Get(tc.lang)); got != tc.want {
				t.Errorf("%s container = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestMatchDeclarations(t *testing.T) {
	t.Run("matches functions with same name", func(t *testing.T) {
		src := []byte("package main\nfunc foo() { a() }\n")
		dst := []byte("package main\nfunc foo() { b() }\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"func foo() { a() }",
			"func foo() { b() }",
			"function_declaration",
		)
	})

	t.Run("skips ambiguous declarations", func(t *testing.T) {
		src := []byte("package main\nfunc foo() { a() }\n")
		dst := []byte("package main\nfunc foo() { b() }\nfunc foo() { c() }\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertUnmappedText(t, rootA, src, m.Src(),
			"func foo() { a() }",
			"function_declaration",
		)
	})

	t.Run("does not match different names", func(t *testing.T) {
		src := []byte("package main\nfunc foo() {}\n")
		dst := []byte("package main\nfunc bar() {}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertUnmappedText(t, rootA, src, m.Src(),
			"func foo() {}",
			"function_declaration",
		)
	})

	t.Run("matches class declarations by name", func(t *testing.T) {
		src := []byte("class User { void a() {} }\n")
		dst := []byte("class User { void b() {} }\n")

		rootA, err := treesitter.Parse(src, "test.java")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.java")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"class User { void a() {} }",
			"class User { void b() {} }",
			"class_declaration",
		)
	})

	t.Run("matches methods with same receiver type", func(t *testing.T) {
		src := []byte("package main\ntype Type struct{}\nfunc (t *Type) Foo() {}\n")
		dst := []byte("package main\ntype Type struct{}\nfunc (t *Type) Foo() {}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"func (t *Type) Foo() {}",
			"func (t *Type) Foo() {}",
			"method_declaration",
		)
	})

	t.Run("matches remaining unmatched declarations when duplicate is already mapped", func(t *testing.T) {
		src := []byte("package main\nfunc foo() { a() }\nfunc foo() { b() }\n")
		dst := []byte("package main\nfunc foo() { a() }\nfunc foo() { c() }\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		fn1Src, err := testutil.FindNodeByText(rootA, src, "func foo() { a() }", "function_declaration")
		if err != nil {
			t.Fatal(err)
		}
		fn1Dst, err := testutil.FindNodeByText(rootB, dst, "func foo() { a() }", "function_declaration")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		m.Add(fn1Src, fn1Dst)

		matchDeclarations(rootA, rootB, m)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"func foo() { b() }",
			"func foo() { c() }",
			"function_declaration",
		)
	})
}

func TestMatchDeclarationIntegration(t *testing.T) {
	// Functions with same name but completely different bodies
	// should still match via the declaration pre-pass.
	src := []byte("package main\nfunc foo() {\n\treturn 1\n}\n")
	dst := []byte("package main\nfunc foo() {\n\tother()\n\treturn 2\n}\n")

	rootA, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootB, err := treesitter.Parse(dst, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	part := NewLinePartition(src, dst)
	r := Match(rootA, rootB, src, dst, part)
	testutil.AssertMappedText(t, rootA, rootB, src, dst, r.Mappings.Src(),
		"func foo() {\n\treturn 1\n}",
		"func foo() {\n\tother()\n\treturn 2\n}",
		"function_declaration",
	)
}

func TestBottomUpDeclarationNameAffinity(t *testing.T) {
	// BottomUp should skip c1 because its declaration name doesn't match t1.
	src := []byte("package main\nfunc foo() {\n\tx := 1\n\ty := 2\n}\n")
	dst1 := []byte("package main\nfunc bar() {\n\tx := 1\n}\n")
	dst2 := []byte("package main\nfunc foo() {\n\ty := 2\n}\n")

	rootA, err := treesitter.Parse(src, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootD1, err := treesitter.Parse(dst1, "test.go")
	if err != nil {
		t.Fatal(err)
	}
	rootD2, err := treesitter.Parse(dst2, "test.go")
	if err != nil {
		t.Fatal(err)
	}

	t1, err := testutil.FindNodeByText(rootA, src, "func foo() {\n\tx := 1\n\ty := 2\n}", "function_declaration")
	if err != nil {
		t.Fatal(err)
	}
	c1, err := testutil.FindNodeByText(rootD1, dst1, "func bar() {\n\tx := 1\n}", "function_declaration")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := testutil.FindNodeByText(rootD2, dst2, "func foo() {\n\ty := 2\n}", "function_declaration")
	if err != nil {
		t.Fatal(err)
	}

	xSrc, err := testutil.FindNodeByText(rootA, src, "x := 1", "short_var_declaration")
	if err != nil {
		t.Fatal(err)
	}
	xDst, err := testutil.FindNodeByText(rootD1, dst1, "x := 1", "short_var_declaration")
	if err != nil {
		t.Fatal(err)
	}
	ySrc, err := testutil.FindNodeByText(rootA, src, "y := 2", "short_var_declaration")
	if err != nil {
		t.Fatal(err)
	}
	yDst, err := testutil.FindNodeByText(rootD2, dst2, "y := 2", "short_var_declaration")
	if err != nil {
		t.Fatal(err)
	}

	m := NewMapping()
	m.Add(xSrc, xDst)
	m.Add(ySrc, yDst)

	picked := candidate(t1, []*treesitter.ASTNode{c1, c2}, m)
	if picked != c2 {
		t.Errorf("candidate() selected %v, want c2 (%v)", picked, c2)
	}
}

func TestMatchDeclarationsEquivalentTypes(t *testing.T) {
	t.Run("matches function_declaration with variable_declaration in lua", func(t *testing.T) {
		src := []byte("function sync_once_impl()\n\treturn\nend\n")
		dst := []byte("local sync_once_impl = function()\n\treturn\nend\n")

		rootA, err := treesitter.Parse(src, "test.lua")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.lua")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"function sync_once_impl()\n\treturn\nend",
			"local sync_once_impl = function()\n\treturn\nend",
		)
	})

	t.Run("disambiguates forward declaration vs full definition by size", func(t *testing.T) {
		src := []byte("local sync_once_impl\nfunction sync_once_impl(a, b, c)\n\treturn a, b, c\nend\n")
		dst := []byte("function sync_once_impl(a, b)\n\treturn a, b\nend\n")

		rootA, err := treesitter.Parse(src, "test.lua")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.lua")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertUnmappedText(t, rootA, src, m.Src(),
			"local sync_once_impl",
			"variable_declaration",
		)
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"function sync_once_impl(a, b, c)\n\treturn a, b, c\nend",
			"function sync_once_impl(a, b)\n\treturn a, b\nend",
			"function_declaration",
		)
	})

	t.Run("prefers rewritten C++ full definition over forward declaration", func(t *testing.T) {
		src := []byte("void foo(int a);\nvoid foo(int a) {\n    old1();\n    old2();\n    old3();\n}\n")
		dst := []byte("void foo(long a) {\n    new1();\n    new2();\n    new3();\n}\n")

		rootA, err := treesitter.Parse(src, "test.cpp")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.cpp")
		if err != nil {
			t.Fatal(err)
		}

		m := NewMapping()
		matchDeclarations(rootA, rootB, m)

		testutil.AssertUnmappedText(t, rootA, src, m.Src(),
			"void foo(int a);",
			"declaration",
		)
		testutil.AssertMappedText(t, rootA, rootB, src, dst, m.Src(),
			"void foo(int a) {\n    old1();\n    old2();\n    old3();\n}",
			"void foo(long a) {\n    new1();\n    new2();\n    new3();\n}",
			"function_definition",
		)
	})
}

func TestMethodReceiverDisambiguation(t *testing.T) {
	t.Run("same name different receivers only changes one", func(t *testing.T) {
		src := []byte("package main\ntype TypeA struct{}\ntype TypeB struct{}\nfunc (t *TypeA) Foo() {\n\tx = 1\n}\nfunc (t *TypeB) Foo() {\n\ty = 2\n}\n")
		dst := []byte("package main\ntype TypeA struct{}\ntype TypeB struct{}\nfunc (t *TypeA) Foo() {\n\tx = 999\n}\nfunc (t *TypeB) Foo() {\n\ty = 2\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(src, dst)
		r := Match(rootA, rootB, src, dst, part)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, r.Mappings.Src(),
			"func (t *TypeA) Foo() {\n\tx = 1\n}",
			"func (t *TypeA) Foo() {\n\tx = 999\n}",
			"method_declaration",
		)
		testutil.AssertMappedText(t, rootA, rootB, src, dst, r.Mappings.Src(),
			"func (t *TypeB) Foo() {\n\ty = 2\n}",
			"func (t *TypeB) Foo() {\n\ty = 2\n}",
			"method_declaration",
		)
	})

	t.Run("same name same receiver matches", func(t *testing.T) {
		src := []byte("package main\ntype Type struct{}\nfunc (t *Type) Foo() {\n\tx = 1\n}\n")
		dst := []byte("package main\ntype Type struct{}\nfunc (t *Type) Foo() {\n\tx = 999\n}\n")

		rootA, err := treesitter.Parse(src, "test.go")
		if err != nil {
			t.Fatal(err)
		}
		rootB, err := treesitter.Parse(dst, "test.go")
		if err != nil {
			t.Fatal(err)
		}

		part := NewLinePartition(src, dst)
		r := Match(rootA, rootB, src, dst, part)

		testutil.AssertMappedText(t, rootA, rootB, src, dst, r.Mappings.Src(),
			"func (t *Type) Foo() {\n\tx = 1\n}",
			"func (t *Type) Foo() {\n\tx = 999\n}",
			"method_declaration",
		)
	})
}

func TestMatchDeclarations_ExcludesLocalVars(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		t.Run("TypeScript", func(t *testing.T) {
			src := `function buildNode(declaration: Declaration) {
    const addUndefined = declaration && isParameter(declaration);
    const intermediate = compute(declaration);
    return format(intermediate, addUndefined);
}
`
			dst := `function buildNode(declaration: Declaration) {
    const addUndefinedForParameter = declaration && isParameter(declaration);
    const intermediate = compute(declaration);
    const addUndefined = addUndefinedForParameter || checkOptional(declaration);
    return format(intermediate, addUndefined);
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

			// 1. Enclosing Context: buildNode function
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "function buildNode", "function buildNode")

			// 2. Surrounding Sequence: const intermediate and return format
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "const intermediate = compute(declaration);", "const intermediate = compute(declaration);")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "return format(intermediate, addUndefined);", "return format(intermediate, addUndefined);")

			// 3. Target: first const addUndefined must map in place to const addUndefinedForParameter
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "const addUndefined = declaration && isParameter(declaration);", "const addUndefinedForParameter = declaration && isParameter(declaration);")

			// The new const at line 4 must NOT have stolen the identity of src line 2
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "const addUndefined = declaration && isParameter(declaration);", "const addUndefined = addUndefinedForParameter || checkOptional(declaration);")
		})

		t.Run("Go", func(t *testing.T) {
			src := `package main

func buildNode(declaration Declaration) string {
	var addUndefined = declaration && isParameter(declaration)
	var intermediate = compute(declaration)
	return format(intermediate, addUndefined)
}
`
			dst := `package main

func buildNode(declaration Declaration) string {
	var addUndefinedForParameter = declaration && isParameter(declaration)
	var intermediate = compute(declaration)
	var addUndefined = addUndefinedForParameter || checkOptional(declaration)
	return format(intermediate, addUndefined)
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

			// 1. Enclosing Context: buildNode function
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "func buildNode", "func buildNode")

			// 2. Surrounding Sequence: var intermediate and return format
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "var intermediate = compute(declaration)", "var intermediate = compute(declaration)")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "return format(intermediate, addUndefined)", "return format(intermediate, addUndefined)")

			// 3. Target: first var addUndefined must map in place to var addUndefinedForParameter
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "var addUndefined = declaration && isParameter(declaration)", "var addUndefinedForParameter = declaration && isParameter(declaration)")

			// The new var at line 6 must NOT have stolen the identity of src line 4
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "var addUndefined = declaration && isParameter(declaration)", "var addUndefined = addUndefinedForParameter || checkOptional(declaration)")

			// 4. Stationary Operands: parameter declaration identifier
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
				testutil.TextQuery{Text: "declaration", Type: "identifier", Occurrence: 1},
				testutil.TextQuery{Text: "declaration", Type: "identifier", Occurrence: 1},
			)
		})

		t.Run("Lua", func(t *testing.T) {
			src := `function build_node(declaration)
    local add_undefined = declaration and is_parameter(declaration)
    local intermediate = compute(declaration)
    return format(intermediate, add_undefined)
end
`
			dst := `function build_node(declaration)
    local add_undefined_for_parameter = declaration and is_parameter(declaration)
    local intermediate = compute(declaration)
    local add_undefined = add_undefined_for_parameter or check_optional(declaration)
    return format(intermediate, add_undefined)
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

			part := NewLinePartition([]byte(src), []byte(dst))
			mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}

			// 1. Enclosing Context: build_node function
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "function build_node", "function build_node")

			// 2. Surrounding Sequence: local intermediate and return format
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "local intermediate = compute(declaration)", "local intermediate = compute(declaration)")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "return format(intermediate, add_undefined)", "return format(intermediate, add_undefined)")

			// 3. Target: first local add_undefined must map in place to local add_undefined_for_parameter
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "local add_undefined = declaration and is_parameter(declaration)", "local add_undefined_for_parameter = declaration and is_parameter(declaration)")

			// The new local var at line 4 must NOT have stolen the identity of src line 2
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(), "local add_undefined = declaration and is_parameter(declaration)", "local add_undefined = add_undefined_for_parameter or check_optional(declaration)")

			// 4. Stationary Operands: parameter declaration identifier
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), mr.Mappings.Src(),
				testutil.TextQuery{Text: "declaration", Type: "identifier", Occurrence: 1},
				testutil.TextQuery{Text: "declaration", Type: "identifier", Occurrence: 1},
			)
		})
	})
}

func parseSnippetForDeclTest(t *testing.T, src, filename string) *treesitter.ASTNode {
	t.Helper()
	ast, err := treesitter.Parse([]byte(src), filename)
	if err != nil {
		t.Fatalf("parse %s: %v", filename, err)
	}
	if ast.HasError || ast.ParseErrorCount > 0 {
		t.Fatalf("%s has %d syntax parse errors", filename, ast.ParseErrorCount)
	}
	return ast
}

func runMatchForDeclTest(t *testing.T, src, dst, filename string) (*treesitter.ASTNode, *treesitter.ASTNode, *Mapping) {
	t.Helper()
	srcAST := parseSnippetForDeclTest(t, src, filename)
	dstAST := parseSnippetForDeclTest(t, dst, filename)
	part := NewLinePartition([]byte(src), []byte(dst))
	mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
	if mr == nil || mr.Mappings == nil {
		t.Fatal("Match returned nil")
	}
	return srcAST, dstAST, mr.Mappings
}

func TestDeclarationNameTheft(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		tests := []struct {
			name     string
			filename string
			src      string
			want     []string
		}{
			{
				name:     "Lua_ModuleVariableDeclarationNames",
				filename: "vars.lua",
				src: `local uv = vim.uv
local M = {}
local iswin = uv.os_uname().version:match("Windows")
`,
				want: []string{"uv", "M", "iswin"},
			},
			{
				name:     "Rust_GenericImplName",
				filename: "line_numbers.rs",
				src: `impl<'a> LineNumbersData<'a> {
    pub fn from_format_strings(s: &'a str) -> LineNumbersData<'a> {
        Self {}
    }
}
`,
				want: []string{"LineNumbersData", "from_format_strings", "s"},
			},
			{
				name:     "Python_DecoratedFunctionName",
				filename: "handlers.py",
				src: `@route("/users")
def get_users(req):
    return req
`,
				want: []string{"get_users"},
			},
			{
				name:     "Cpp_TemplateAndQualifiedReturnNames",
				filename: "render.cpp",
				src: `Vec<int> get_items() { return {}; }
std::string format_items() { return ""; }
Vec<int> *ptr;
template<typename T> void foo(T x);
`,
				want: []string{"get_items", "format_items", "ptr", "T", "foo", "x"},
			},
			{
				name:     "Java_ReturnAndFieldTypeNames",
				filename: "UserController.java",
				src: `class UserController {
    private final List<Entry<String, Integer>> entries;
    private UserService svc;
    @GetMapping("/users")
    public UserResponse getUsers(Request req) { return null; }
}
`,
				want: []string{"UserController", "entries", "svc", "getUsers", "req"},
			},
			{
				name:     "C_StructReturnFunctionName",
				filename: "nodes.c",
				src: `struct Node { int id; };
static struct Node *build_node(int id) { return 0; }
`,
				want: []string{"Node", "id", "build_node", "Node", "id"},
			},
			{
				name:     "Rust_TraitImplName",
				filename: "impls.rs",
				src: `impl<T: Clone> From<Vec<T>> for AlphaList<T> {
    fn from(items: Vec<T>) -> Self { Self {} }
}
impl<T: Clone> From<Vec<T>> for BetaList<T> {
    fn from(items: Vec<T>) -> Self { Self {} }
}
`,
				want: []string{"From for AlphaList", "from", "items", "From for BetaList", "from", "items"},
			},
			{
				name:     "Lua_ModuleMethodDeclarationNames",
				filename: "methods.lua",
				src: `local M = {}
function M.encode(tbl, opts)
    return tbl
end
function M:send(msg)
    return msg
end
`,
				want: []string{"M", "M.encode", "M:send"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				ast := parseSnippetForDeclTest(t, tc.src, tc.filename)
				decs := findDeclarations(ast)
				var names []string
				for _, d := range decs {
					names = append(names, getDeclarationName(d))
				}
				if !slices.Equal(names, tc.want) {
					t.Errorf("got declaration names %v, want %v", names, tc.want)
				}
			})
		}

		t.Run("Go_GroupedTypeSplitDoesNotPairMultiDecl", func(t *testing.T) {
			src := `package config

type (
	Foo struct {
		A int
	}
	Bar struct {
		B int
	}
)
`
			dst := `package config

type Foo struct {
	X string
}
`
			srcAST := parseSnippetForDeclTest(t, src, "config.go")
			dstAST := parseSnippetForDeclTest(t, dst, "config.go")

			m := NewMapping()
			matchDeclarations(srcAST, dstAST, m)

			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "Foo struct", "Foo struct", "type_spec")
			testutil.AssertUnmappedText(t, srcAST, []byte(src), m.Src(), "type (", "type_declaration")
		})
	})

	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Rust_ImplMethodMatch", func(t *testing.T) {
			src := `impl<'a> LineNumbersData<'a> {
    pub fn from_format_strings(left_format: &'a str, right_format: &'a str) -> LineNumbersData<'a> {
        Self {
            left_format_data: parse_line_number_format(left_format),
            right_format_data: parse_line_number_format(right_format),
            hunk_minus_line_number: 0,
            hunk_plus_line_number: 0,
            hunk_max_line_number_width: 0,
            plus_file: "".to_string(),
        }
    }

    pub fn initialize_hunk(&mut self, line_numbers: &[(usize, usize)], plus_file: String) {
        self.plus_file = plus_file;
    }
}
`
			dst := `impl<'a> LineNumbersData<'a> {
    pub fn from_format_strings(
        format: &'a MinusPlus<String>,
        use_full_width: ansifill::UseFullPanelWidth,
    ) -> LineNumbersData<'a> {
        let insert_center_space_on_odd_width = use_full_width.pad_width();
        Self {
            format_data: MinusPlus::new(
                format::parse_line_number_format(
                    &format[Left],
                    &*LINE_NUMBERS_PLACEHOLDER_REGEX,
                    false,
                ),
                format::parse_line_number_format(
                    &format[Right],
                    &*LINE_NUMBERS_PLACEHOLDER_REGEX,
                    insert_center_space_on_odd_width,
                ),
            ),
            ..Self::default()
        }
    }

    pub fn initialize_hunk(&mut self, line_numbers: &[(usize, usize)], plus_file: String) {
        self.plus_file = plus_file;
    }
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "line_numbers.rs")

			// 1. Enclosing Context: impl block
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "impl<'a> LineNumbersData<'a>", "impl<'a> LineNumbersData<'a>", "impl_item")

			// 2 & 3. Surrounding Sequence + Target methods and body block
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn from_format_strings", "pub fn from_format_strings", "function_item")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn initialize_hunk", "pub fn initialize_hunk", "function_item")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "Self {\n            left_format_data", "Self {\n            format_data", "block")

			// 4. Stationary Operands: unchanged assignment in initialize_hunk and LineNumbersData return type
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "self.plus_file = plus_file;", "self.plus_file = plus_file;")
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "LineNumbersData", Type: "type_identifier", Occurrence: 2},
				testutil.TextQuery{Text: "LineNumbersData", Type: "type_identifier", Occurrence: 2},
			)
		})

		t.Run("Python_DecoratedFunctionMatch", func(t *testing.T) {
			src := `def health_check():
    return {"status": "ok"}

@route("/users")
def get_users(req):
    for u in database.query("SELECT * FROM users WHERE active = 1"):
        yield u

@route("/posts")
def get_posts(req):
    for p in database.query("SELECT * FROM posts WHERE visible = 1"):
        yield p
`
			dst := `def health_check():
    return {"status": "ok"}

@route("/v2/users")
async def get_users(ctx: Context, db: AsyncSession) -> Response:
    res = await db.execute(select(UserModel).filter_by(status=Status.ACTIVE))
    return JSONResponse([row.to_dict() for row in res.scalars().all()])

@route("/v2/posts")
async def get_posts(ctx: Context, db: AsyncSession) -> Response:
    res = await db.execute(select(PostModel).filter_by(status=Status.PUBLISHED))
    return JSONResponse([row.to_dict() for row in res.scalars().all()])
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "handlers.py")

			// 1. Surrounding Sequence: unchanged health_check function
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "def health_check():", "def health_check():", "function_definition")

			// 2 & 3. Targets: both decorated functions and their outer decorated_definition wrappers
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "@route(\"/users\")\ndef get_users", "@route(\"/v2/users\")\nasync def get_users", "decorated_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "def get_users(req):", "async def get_users(ctx: Context, db: AsyncSession) -> Response:", "function_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "@route(\"/posts\")\ndef get_posts", "@route(\"/v2/posts\")\nasync def get_posts", "decorated_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "def get_posts(req):", "async def get_posts(ctx: Context, db: AsyncSession) -> Response:", "function_definition")

			// 4. Stationary Operands: route call identifier inside decorators
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "route(\"/users\")", "route(\"/v2/users\")", "call")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "route(\"/posts\")", "route(\"/v2/posts\")", "call")
		})

		t.Run("Lua_ModuleVariableAndMethodMatch", func(t *testing.T) {
			src := `local uv = vim.uv
local M = {}
local iswin = uv.os_uname().version:match("Windows")

function M.slug(path, opts)
    local s = path
    if iswin then
        s = s:gsub("/", "\\")
    end
    return s
end

function M.normalize(path)
    return vim.fs.normalize(path)
end
`
			dst := `local uv = vim.uv
local M = {}
local iswin = uv.os_uname().version:match("Windows")

function M.slug(path, opts)
    local s = path
    if iswin then
        s = s:gsub("/", "\\")
    end
    return s
end

function M.normalize(path)
    local p = vim.fs.normalize(path)
    return p
end
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "fs.lua")

			// 1. Module-level variable declarations
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "local uv = vim.uv", "local uv = vim.uv", "variable_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "local M = {}", "local M = {}", "variable_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "local iswin = uv.os_uname().version:match(\"Windows\")", "local iswin = uv.os_uname().version:match(\"Windows\")", "variable_declaration")

			// 2 & 3. Surrounding Sequence + Target functions
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "function M.slug", "function M.slug", "function_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "function M.normalize", "function M.normalize", "function_declaration")

			// 4. Stationary Operands: local s = path and vim.fs.normalize call
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "local s = path", "local s = path", "variable_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "vim.fs.normalize(path)", "vim.fs.normalize(path)", "function_call")
		})

		t.Run("Cpp_TemplateAndQualifiedReturnMatch", func(t *testing.T) {
			src := `template<typename T>
Vec<int> get_items(const Buffer<T>& buf) {
    return buf.items();
}

template<typename T>
std::string format_items(const Buffer<T>& buf) {
    std::string out = buf.header();
    for (const auto& item : buf) {
        out += item.label();
    }
    return out;
}
`
			dst := `template<typename T>
Vec<int> get_items(const Buffer<T>& buf) {
    return buf.items();
}

template<typename T>
std::string format_items(const Buffer<T>& buf, bool pretty) {
    std::string out = buf.title();
    if (pretty) {
        out += "\n";
    }
    return out;
}

template<typename T>
std::string render_report(const Summary<T>& sum) {
    return sum.text();
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "render.cpp")

			// 1 & 2. Surrounding context + Target functions must map to themselves (no stdstring collision)
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "Vec<int> get_items(const Buffer<T>& buf)", "Vec<int> get_items(const Buffer<T>& buf)", "function_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "std::string format_items(const Buffer<T>& buf)", "std::string format_items(const Buffer<T>& buf, bool pretty)", "function_definition")

			// 3 & 4. Stationary Operands inside format_items: return out
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "return out;", "return out;", "return_statement")
		})

		t.Run("Java_ReturnAndFieldTypeMatch", func(t *testing.T) {
			src := `package api;

public class UserController {
    private final List<Entry<String, Integer>> entries;
    private UserService svc;

    @GetMapping("/users")
    public UserResponse getUsers(Request req) {
        List<User> rows = svc.listActive(req.orgId());
        return UserResponse.ok(rows);
    }
}
`
			dst := `package api;

public class UserController {
    private final List<Entry<String, Integer>> entries;
    private UserService svc;

    @GetMapping("/v2/users")
    public UserResponse getUsers(Context ctx, Filter filter) {
        List<User> rows = svc.fetchByFilter(ctx.tenant(), filter);
        return UserResponse.paged(rows, filter.cursor());
    }

    @PostMapping("/teams")
    public UserResponse createTeam(Context ctx) {
        return UserResponse.created(ctx.body());
    }
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "UserController.java")

			// 1. Enclosing Context: UserController
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "public class UserController", "public class UserController", "class_declaration")

			// 2. Surrounding Sequence: fields (must resolve to entries/svc, not List/UserService)
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "private final List<Entry<String, Integer>> entries;", "private final List<Entry<String, Integer>> entries;", "field_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "private UserService svc;", "private UserService svc;", "field_declaration")

			// 3. Target: getUsers must map to getUsers (not collide with createTeam on UserResponse)
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "public UserResponse getUsers(Request req)", "public UserResponse getUsers(Context ctx, Filter filter)", "method_declaration")

			// 4. Stationary Operands: rows variable declaration
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "List<User> rows =", "List<User> rows =", "local_variable_declaration")
		})

		t.Run("C_StructReturnFunctionMatch", func(t *testing.T) {
			src := `struct Node { int id; };

static struct Node *build_node(int id, const char *name) {
    struct Node *n = alloc_node(id);
    n->name = name;
    return n;
}

void init_all(void) {
    struct Node *root = build_node(1, "root");
    register_node(root);
}
`
			dst := `struct Node { int id; };

static struct Node *build_node(int id, const char *label, int flags) {
    struct Node *n = alloc_node_flagged(id, flags);
    n->label = label;
    return n;
}

void init_all(void) {
    struct Node *root = build_node(1, "root");
    register_node(root);
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "nodes.c")

			// 1 & 2. Surrounding Sequence + Target functions
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "void init_all(void)", "void init_all(void)", "function_definition")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "static struct Node *build_node(int id, const char *name)", "static struct Node *build_node(int id, const char *label, int flags)", "function_definition")

			// 3 & 4. Stationary Operands inside build_node: return n
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "return n;", "return n;", "return_statement")
		})

		t.Run("Go_GroupedTypeSplitMatch", func(t *testing.T) {
			src := `package config

type (
	Foo struct {
		A int
	}
	Bar struct {
		B int
		C string
	}
)
`
			dst := `package config

type Foo struct {
	A int
	X string
}

type Bar struct {
	B int
	C string
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "config.go")

			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "Foo struct", "Foo struct", "type_spec")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "Bar struct", "Bar struct", "type_spec")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "package config", "package config")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "A", "A", "field_identifier")
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "B", Type: "field_identifier", Occurrence: 2},
				testutil.TextQuery{Text: "B", Type: "field_identifier", Occurrence: 2},
			)
		})

		t.Run("Rust_TraitImplDistinctTargetMatch", func(t *testing.T) {
			src := `impl<T: Clone> From<Vec<T>> for AlphaList<T> {
    fn from(items: Vec<T>) -> Self {
        let len = items.len();
        Self { items, len }
    }
}

impl<T: Clone> From<Vec<T>> for BetaList<T> {
    fn from(items: Vec<T>) -> Self {
        let count = items.len();
        Self { items, count }
    }
}
`
			dst := `impl<T: Debug> Into<Vec<T>> for GammaList<T> {
    fn into(self) -> Vec<T> {
        self.raw.into_iter().filter(|x| !format!("{:?}", x).is_empty()).collect()
    }
}

impl<T: Clone> From<Vec<T>> for BetaList<T> {
    fn from(items: Vec<T>) -> Self {
        let count = items.len();
        Self { items, count }
    }
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "impls.rs")

			// 1. Surviving Impl: BetaList matches BetaList in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "impl<T: Clone> From<Vec<T>> for BetaList<T>", "impl<T: Clone> From<Vec<T>> for BetaList<T>", "impl_item")
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "fn from(items: Vec<T>) -> Self", Type: "function_item", Occurrence: 2},
				testutil.TextQuery{Text: "fn from(items: Vec<T>) -> Self", Type: "function_item", Occurrence: 1},
			)

			// 2. Different traits and targets: AlphaList must not pair with GammaList on shared generic <T>
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "impl<T: Clone> From<Vec<T>> for AlphaList<T>", "impl<T: Debug> Into<Vec<T>> for GammaList<T>")
			testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "fn from(items: Vec<T>) -> Self", Type: "function_item", Occurrence: 1},
				testutil.TextQuery{Text: "fn into(self) -> Vec<T>", Type: "function_item", Occurrence: 1},
			)

			// 3. Deleted AlphaList and Inserted GammaList must remain unmapped
			testutil.AssertUnmappedText(t, srcAST, []byte(src), m.Src(), "impl<T: Clone> From<Vec<T>> for AlphaList<T>", "impl_item")
			testutil.AssertUnmappedTextQuery(t, srcAST, []byte(src), m.Src(),
				testutil.TextQuery{Text: "fn from(items: Vec<T>) -> Self", Type: "function_item", Occurrence: 1},
			)
			testutil.AssertUnmappedText(t, dstAST, []byte(dst), m.Dst(), "impl<T: Debug> Into<Vec<T>> for GammaList<T>", "impl_item")
			testutil.AssertUnmappedText(t, dstAST, []byte(dst), m.Dst(), "fn into(self) -> Vec<T>", "function_item")
		})

		t.Run("Rust_GenericImplMethodRewriteMatch", func(t *testing.T) {
			src := `impl<T: Clone> From<Vec<T>> for AlphaList<T> {
    fn from(items: Vec<T>) -> Self {
        let mut buf = Vec::new();
        for x in items {
            buf.push(x);
        }
        Self(buf)
    }
}

impl<T: Clone> From<Vec<T>> for BetaList<T> {
    fn from(items: Vec<T>) -> Self {
        let mut out = Vec::new();
        for x in items {
            out.push(x);
        }
        Self(out)
    }
}
`
			dst := `impl<T: Debug> From<Vec<T>> for AlphaList<T> {
    fn from(raw: &[T]) -> Self {
        Self::build(raw, true)
    }
}

impl<T: Debug> From<Vec<T>> for BetaList<T> {
    fn from(raw: &[T]) -> Self {
        Self::create(raw, 0)
    }
}
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "impls.rs")

			// 1. Both generic impls match their own target rather than colliding on "T"
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "impl<T: Clone> From<Vec<T>> for AlphaList<T>", "impl<T: Debug> From<Vec<T>> for AlphaList<T>", "impl_item")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "impl<T: Clone> From<Vec<T>> for BetaList<T>", "impl<T: Debug> From<Vec<T>> for BetaList<T>", "impl_item")

			// 2. Both rewritten fn from methods match in place via their distinct enclosing impl container names
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "fn from(items: Vec<T>) -> Self", Type: "function_item", Occurrence: 1},
				testutil.TextQuery{Text: "fn from(raw: &[T]) -> Self", Type: "function_item", Occurrence: 1},
			)
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "fn from(items: Vec<T>) -> Self", Type: "function_item", Occurrence: 2},
				testutil.TextQuery{Text: "fn from(raw: &[T]) -> Self", Type: "function_item", Occurrence: 2},
			)
		})

		t.Run("Lua_ModuleMethodRewriteMatch", func(t *testing.T) {
			src := `local M = {}

function M.encode(tbl, opts)
    local out = {}
    for k, v in pairs(tbl) do
        table.insert(out, k .. "=" .. tostring(v))
    end
    return table.concat(out, ",")
end

function M:send(msg)
    self.socket:write(msg)
    self.sent = self.sent + 1
end
`
			dst := `local M = {}

function M.encode(payload, config)
    assert(type(payload) == "table", "expected table")
    local serialized = json.stringify(payload, config.pretty)
    if config.compress then
        error("compression disabled")
    end
    io.write(serialized)
end

function M:send(packet, flags)
    assert(self.connected, "not connected")
    self.transport:flush(packet, flags)
end
`
			srcAST, dstAST, m := runMatchForDeclTest(t, src, dst, "api.lua")

			// 1. Enclosing Context: module table declaration
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "local M = {}", "local M = {}", "variable_declaration")

			// 2. Targets: M.encode and M:send match in place despite rewritten signatures and bodies
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "function M.encode", "function M.encode", "function_declaration")
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "function M:send", "function M:send", "function_declaration")

			// 3. Function declaration bodies match in place
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
				testutil.TextQuery{Text: "local out = {}", Type: "block", Occurrence: 1},
				testutil.TextQuery{Text: "assert(type(payload)", Type: "block", Occurrence: 1},
			)
		})
	})
}

func TestDeclarationContainerScoping(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		t.Run("Rust_ImplMethodScopingAndRenameInPlace", func(t *testing.T) {
			src := `struct SideBySideData;

impl SideBySideData {
    pub fn new(decorations_width: usize, available_terminal_width: usize) -> Self {
        let panel_width = decorations_width / 2;
        Self
    }
    pub fn other_helper(&self) -> bool {
        true
    }
}
`
			dst := `struct SideBySideData;

impl SideBySideData {
    pub fn new_sbs(decorations_width: usize, available_terminal_width: usize) -> Self {
        let panel_width = decorations_width / 2;
        Self
    }
    pub fn other_helper(&self) -> bool {
        true
    }
}

pub struct UseFullPanelWidth(pub bool);

impl UseFullPanelWidth {
    pub fn new(enabled: bool) -> Self {
        Self(enabled)
    }
}
`
			srcAST, err := treesitter.Parse([]byte(src), "sbs.rs")
			if err != nil {
				t.Fatalf("parse src: %v", err)
			}
			dstAST, err := treesitter.Parse([]byte(dst), "sbs.rs")
			if err != nil {
				t.Fatalf("parse dst: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
			}

			part := NewLinePartition([]byte(src), []byte(dst))
			mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			// 1. Enclosing context & Surrounding sequence: helper maps in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn other_helper", "pub fn other_helper", "function_item")

			// 2. Target function: SideBySideData::new must map to new_sbs in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn new(decorations_width", "pub fn new_sbs(decorations_width", "function_item")

			// 3. SideBySideData::new was not stolen by UseFullPanelWidth::new across containers
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn new(decorations_width", "pub fn new(enabled", "function_item")

			// 4. UseFullPanelWidth::new is unmapped
			testutil.AssertUnmappedText(t, dstAST, []byte(dst), m.Dst(), "pub fn new(enabled", "function_item")
		})

		t.Run("Zig_AnonymousStructScopingAndRenameInPlace", func(t *testing.T) {
			src := `const Alpha = struct {
    fn make(x: u32) u32 {
        return x + 1;
    }

    fn helper() void {}
};
`
			dst := `const Alpha = struct {
    fn make_renamed(x: u32) u32 {
        return x + 1;
    }

    fn helper() void {}
};

const Beta = struct {
    fn make(x: u32) u32 {
        return x + 2;
    }
};
`
			srcAST, err := treesitter.Parse([]byte(src), "sbs.zig")
			if err != nil {
				t.Fatalf("parse src: %v", err)
			}
			dstAST, err := treesitter.Parse([]byte(dst), "sbs.zig")
			if err != nil {
				t.Fatalf("parse dst: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
			}

			part := NewLinePartition([]byte(src), []byte(dst))
			mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			// 1. Surrounding sequence: helper maps in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "fn helper() void {}", "fn helper() void {}", "function_declaration")

			// 2. Target function: Alpha.make must map to make_renamed in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "fn make(x: u32) u32 {\n        return x + 1;", "fn make_renamed(x: u32) u32 {\n        return x + 1;", "function_declaration")

			// 3. Alpha.make was not stolen by Beta.make across anonymous struct containers
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "fn make(x: u32) u32 {\n        return x + 1;", "fn make(x: u32) u32 {\n        return x + 2;", "function_declaration")

			// 4. Beta.make is an unmapped insertion
			testutil.AssertUnmappedText(t, dstAST, []byte(dst), m.Dst(), "fn make(x: u32) u32 {\n        return x + 2;", "function_declaration")
		})

		t.Run("Go_MethodScopingAndRenameInPlace", func(t *testing.T) {
			src := `package main

type SideBySideData struct{}

func (s *SideBySideData) New(width int) *SideBySideData {
	panelWidth := width / 2
	_ = panelWidth
	return s
}

func (s *SideBySideData) OtherHelper() bool {
	return true
}
`
			dst := `package main

type SideBySideData struct{}

func (s *SideBySideData) NewSBS(width int) *SideBySideData {
	panelWidth := width / 2
	_ = panelWidth
	return s
}

func (s *SideBySideData) OtherHelper() bool {
	return true
}

type UseFullPanelWidth struct{}

func (u *UseFullPanelWidth) New(enabled bool) *UseFullPanelWidth {
	return u
}
`
			srcAST, err := treesitter.Parse([]byte(src), "sbs.go")
			if err != nil {
				t.Fatalf("parse src: %v", err)
			}
			dstAST, err := treesitter.Parse([]byte(dst), "sbs.go")
			if err != nil {
				t.Fatalf("parse dst: %v", err)
			}
			if srcAST.HasError || srcAST.ParseErrorCount > 0 {
				t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
			}
			if dstAST.HasError || dstAST.ParseErrorCount > 0 {
				t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
			}

			part := NewLinePartition([]byte(src), []byte(dst))
			mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
			if mr == nil || mr.Mappings == nil {
				t.Fatal("Match returned nil")
			}
			m := mr.Mappings

			// 1. Surrounding sequence: OtherHelper maps in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "func (s *SideBySideData) OtherHelper", "func (s *SideBySideData) OtherHelper", "method_declaration")

			// 2. Target function: SideBySideData.New maps to NewSBS in place
			testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "func (s *SideBySideData) New", "func (s *SideBySideData) NewSBS", "method_declaration")

			// 3. SideBySideData.New was not stolen by UseFullPanelWidth.New across receivers
			testutil.AssertNotMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "func (s *SideBySideData) New", "func (u *UseFullPanelWidth) New", "method_declaration")

			// 4. UseFullPanelWidth.New is unmapped
			testutil.AssertUnmappedText(t, dstAST, []byte(dst), m.Dst(), "func (u *UseFullPanelWidth) New", "method_declaration")
		})
	})
}

func TestDeclarationMatching_RenamedFunctionWithSiblingParameters(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		src := `// Top-level module
pub fn helper_alpha(x: usize) -> usize {
    x + 1
}

pub fn right_pad_left_panel_line(
    panel_line: &mut String,
    panel_line_is_empty: bool,
    line_index: Option<usize>,
    diff_style_sections: &[Vec<(Style, &str)>],
    state: &State,
    background_color_extends_to_terminal_width: Option<bool>,
    config: &Config,
) {
    if panel_line_is_empty && line_index.is_some() {
        match state {
            State::HunkMinus(_) => mark_empty_line(panel_line, " "),
            State::HunkZero => {}
            _ => unreachable!(),
        };
    };
    let text_width = measure_text_width(panel_line);
    let panel_width = config.side_by_side_data.left_panel.width;
    if text_width > panel_width {
        *panel_line = truncate_str(panel_line, panel_width);
    }
}

pub fn right_fill_right_panel_line(
    panel_line: &mut String,
    panel_line_is_empty: bool,
    line_index: Option<usize>,
    diff_style_sections: &[Vec<(Style, &str)>],
    state: &State,
    background_color_extends_to_terminal_width: Option<bool>,
    config: &Config,
) {
    *panel_line = truncate_str(panel_line, config.side_by_side_data.right_panel.width);
    let (should_right_fill_background_color, fill_style) = if let Some(index) = line_index {
        get_fill_style(diff_style_sections, state, background_color_extends_to_terminal_width, config)
    } else {
        (false, config.null_style)
    };
    if should_right_fill_background_color {
        right_fill_background_color(panel_line, fill_style);
    } else if panel_line_is_empty && line_index.is_some() {
        match state {
            State::HunkPlus(_) => mark_empty_line(panel_line, " "),
            State::HunkZero => {}
            _ => unreachable!(),
        };
    };
}

pub fn helper_omega(y: usize) -> usize {
    y * 2
}
`

		// dst introduces compute_panel_style helper above pad_panel_line_to_width so:
		// 1. lineDist from right_pad_left_panel_line (line 6) to pad_panel_line_to_width (line 27) is 21 > 10
		// 2. deleted sibling right_fill_right_panel_line (line 31) has smaller row distance (4) to pad_panel_line_to_width
		dst := `// Top-level module
pub fn helper_alpha(x: usize) -> usize {
    x + 1
}

pub fn compute_panel_style(state: &State, is_empty: bool) -> Option<&'static str> {
    if is_empty {
        match state {
            State::HunkMinus(_) => Some(" "),
            State::HunkPlus(_) => Some(" "),
            _ => None,
        }
    } else {
        None
    }
}

pub fn pad_panel_line_to_width<'a>(
    panel_line: &mut String,
    panel_line_is_empty: bool,
    line_index: Option<usize>,
    diff_style_sections: &[LineSegments<'a, Style>],
    state: &State,
    panel_side: PanelSide,
    background_color_extends_to_terminal_width: BgShouldFill,
    config: &Config,
) {
    if panel_line_is_empty && line_index.is_some() {
        if let Some(mark) = compute_panel_style(state, panel_line_is_empty) {
            mark_empty_line(panel_line, mark);
        }
    };
    let text_width = measure_text_width(panel_line);
    let panel_width = config.side_by_side_data[panel_side].width;
    if text_width > panel_width {
        *panel_line = truncate_str(panel_line, panel_width);
    }
}

pub fn helper_omega(y: usize) -> usize {
    y * 2
}
`

		srcAST, err := treesitter.Parse([]byte(src), "side_by_side.rs")
		if err != nil {
			t.Fatalf("parse src: %v", err)
		}
		dstAST, err := treesitter.Parse([]byte(dst), "side_by_side.rs")
		if err != nil {
			t.Fatalf("parse dst: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("src AST has %d syntax parse errors", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dst AST has %d syntax parse errors", dstAST.ParseErrorCount)
		}

		part := NewLinePartition([]byte(src), []byte(dst))
		mr := Match(srcAST, dstAST, []byte(src), []byte(dst), part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Enclosing context & Surrounding sequence: helpers map in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn helper_alpha", "pub fn helper_alpha", "function_item")
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn helper_omega", "pub fn helper_omega", "function_item")

		// 2. Inserted helper compute_panel_style must be a clean insertion
		testutil.AssertUnmappedText(t, dstAST, []byte(dst), m.Dst(), "pub fn compute_panel_style", "function_item")

		// 3. Deleted sibling function right_fill_right_panel_line must be unmapped
		testutil.AssertUnmappedText(t, srcAST, []byte(src), m.Src(), "pub fn right_fill_right_panel_line", "function_item")

		// 4. Target function: right_pad_left_panel_line must map to pad_panel_line_to_width
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "pub fn right_pad_left_panel_line", "pub fn pad_panel_line_to_width", "function_item")

		// 5. Delimited parameters container and individual parameters map in place
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
			testutil.TextQuery{Text: "panel_line: &mut String", Type: "parameters", Occurrence: 1},
			testutil.TextQuery{Text: "panel_line: &mut String", Type: "parameters", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(),
			testutil.TextQuery{Text: "panel_line: &mut String", Type: "parameter", Occurrence: 1},
			testutil.TextQuery{Text: "panel_line: &mut String", Type: "parameter", Occurrence: 1},
		)

		// 6. Stationary body statements: function body block maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, []byte(src), []byte(dst), m.Src(), "{\n    if panel_line_is_empty && line_index.is_some() {\n        match state {", "{\n    if panel_line_is_empty && line_index.is_some() {\n        if let Some(mark)", "block")
	})
}

func TestRustScopedUseListModification_NoWholeBlockCollapse(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`use std::collections::HashSet;
use std::env;
use std::path::{Path, PathBuf};
use std::str::FromStr;

use atty::{self, Stream};

use crate::{
    clap_app,
    config::{get_args_from_config_file, get_args_from_env_var},
};
use clap::ArgMatches;
use console::Term;

pub fn execute_app() -> bool {
    clap_app();
    true
}
`)

		newSrc := []byte(`use std::collections::HashSet;
use std::env;
use std::path::{Path, PathBuf};

use atty::{self, Stream};

use crate::{
    clap_app,
    config::{get_args_from_config_file, get_args_from_env_opts_var, get_args_from_env_vars},
};
use clap::ArgMatches;
use console::Term;

pub fn execute_app() -> bool {
    clap_app();
    true
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "app.rs")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "app.rs")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Enclosing Context: Succeeding function execute_app must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "execute_app", "execute_app")

		// 2. Surrounding Sequence: Preceding unchanged imports map in place
		for _, name := range []string{"std::collections::HashSet", "std::env", "std::path::{Path, PathBuf}", "atty::{self, Stream}"} {
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), name, name)
		}

		// Deleted import std::str::FromStr must be unmapped
		testutil.AssertUnmappedText(t, srcAST, oldSrc, m.Src(), "FromStr", "use_declaration")

		// Succeeding unchanged imports clap and console must map in place
		for _, name := range []string{"ArgMatches", "Term"} {
			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), name, name)
		}

		// 3. Target Construct: Target use_declaration and scoped_use_list must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "use crate", "use crate", "use_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "crate::{", "crate::{", "scoped_use_list")

		// 4. Stationary Operands: Unchanged imported identifiers must map in place
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "clap_app", Type: "identifier", Occurrence: 1},
			testutil.TextQuery{Text: "clap_app", Type: "identifier", Occurrence: 1},
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "get_args_from_config_file", "get_args_from_config_file", "identifier")

		// Modified item get_args_from_env_var should map to its renamed counterpart get_args_from_env_vars
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "get_args_from_env_var", "get_args_from_env_vars", "identifier")
	})
}

func TestFullEngine_LanguageGrammarConstructs(t *testing.T) {
	t.Run("Lua_ElseStatement_ClauseRollup", func(t *testing.T) {
		oldSrc := []byte(`function check(x)
    local start = 1
    if x > 0 then
        print("positive")
    else
        do_old_thing_one()
        do_old_thing_two()
        do_old_thing_three()
    end
    local end_val = 2
end
`)
		newSrc := []byte(`function check(x)
    local start = 1
    if x > 0 then
        print("positive")
    else
        do_completely_different_new_action()
        another_unrelated_call()
    end
    local end_val = 2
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
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings

		// 1. Enclosing Context: check function declaration must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "function check(x)", "function check(x)")

		// 2. Surrounding Sequence: local start and local end_val must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "local start = 1", "local start = 1")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "local end_val = 2", "local end_val = 2")

		// 3. Target: else_statement clause must map in place when body changes
		// On unpatched main, missing else_statement from r.Clauses caused reconcileClauseWrappers
		// to fail and drop the else clause into keyword deletion/insertion (<del>else</del>/<ins>else</ins>).
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "else\n        do_old_thing_one()", "else\n        do_completely_different_new_action()", "else_statement")
	})

	t.Run("Lua_FunctionCall_StatementBoundary", func(t *testing.T) {
		oldSrc := []byte(`function test()
    local start = 1
    poke_eventloop()
    eq(true, exec_capture('messages'):find('incorrect password', 1, true) ~= nil)
    local end_val = 2
end
`)
		newSrc := []byte(`function test()
    local start = 1
    eq(true, reported)
    local end_val = 2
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
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings
		r := rules.Get("lua")

		// 1. Enclosing Context: test function declaration must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "function test()", "function test()")

		// 2. Surrounding Sequence: local start and local end_val must map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "local start = 1", "local start = 1")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "local end_val = 2", "local end_val = 2")

		// 3. Target Statement Classification:
		// Standalone Lua function calls must be recognized as statements (r.IsStatement).
		pokeSrc, err := testutil.FindNodeByText(srcAST, oldSrc, "poke_eventloop()")
		if err != nil {
			t.Fatalf("poke_eventloop function_call statement missing from src: %v", err)
		}
		if !r.IsStatement(pokeSrc.Type) {
			t.Errorf("expected function_call to be classified as a statement, got %s", pokeSrc.Type)
		}
		testutil.AssertNotMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "eq(true, exec_capture('messages'):find('incorrect password', 1, true) ~= nil)", "eq(true, reported)")
	})

	t.Run("Rust_MacroDefinition_Renamed", func(t *testing.T) {
		oldSrc := []byte(`macro_rules! say_hello {
    () => { println!("hello"); };
}

macro_rules! empty [
    () => {};
];

macro_rules! say_bye {
    () => { println!("bye"); };
}
`)
		newSrc := []byte(`macro_rules! say_hello {
    () => { println!("hello"); };
}

macro_rules! empty_evolved [
    () => {};
];

macro_rules! say_bye {
    () => { println!("bye"); };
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
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings

		// 1. Surrounding macros map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "macro_rules! say_hello", "macro_rules! say_hello")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "macro_rules! say_bye", "macro_rules! say_bye")

		// 2. The renamed macro_definition maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "macro_rules! empty", "macro_rules! empty_evolved")

		// 3. The inner macro_rule maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "() => {}", "() => {}", "macro_rule")
	})

	t.Run("Rust_TypeArguments_SameLineHorizontalMatching", func(t *testing.T) {
		oldSrc := []byte(`trait T: for<'a> AddAssign<&'a usize> {
}

type FnObject<'b> = dyn for<'a> FnLike<&'a isize, &'a isize> + 'b;
`)
		newSrc := []byte(`trait T: for<'a> AddAssign<&'a usize> {
}

type FnObject<'b> = dyn for<'a> FnLike<&'a isize_evolved, &'a isize> + 'b;
`)
		srcAST, err := treesitter.Parse(oldSrc, "test.rs")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.rs")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings

		// 1. Surrounding trait declaration maps in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "trait T: for<'a> AddAssign<&'a usize>", "trait T: for<'a> AddAssign<&'a usize>")

		// 2. Enclosing FnObject type alias and delimited type_arguments map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "type FnObject<'b>", "type FnObject<'b>")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "<&'a isize, &'a isize>", "<&'a isize_evolved, &'a isize>", "type_arguments")

		// 3. Sibling invariant: the identical second reference_type MUST map to the second reference_type
		// without crossing over or stealing the first slot.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "&'a isize", Type: "reference_type", Occurrence: 2},
			testutil.TextQuery{Text: "&'a isize", Type: "reference_type", Occurrence: 2},
		)
	})

	t.Run("Go_TypeArguments_SameLineHorizontalMatching", func(t *testing.T) {
		oldSrc := []byte(`package main

type Tuple[T, U any] struct{}

type IntPair = Tuple[int, int]
`)
		newSrc := []byte(`package main

type Tuple[T, U any] struct{}

type IntPair = Tuple[string, int]
`)
		srcAST, err := treesitter.Parse(oldSrc, "test.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings

		// Surrounding declarations must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "type Tuple[T, U any] struct{}", "type Tuple[T, U any] struct{}")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "type IntPair = Tuple[int, int]", "type IntPair = Tuple[string, int]")

		// Delimited type_arguments container must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "[int, int]", "[string, int]", "type_arguments")

		// Sibling invariant: second int maps in place, first does not cross over.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "int", Type: "type_identifier", Occurrence: 1},
			testutil.TextQuery{Text: "int", Type: "type_identifier", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "int", Type: "type_identifier", Occurrence: 2},
			testutil.TextQuery{Text: "int", Type: "type_identifier", Occurrence: 1},
		)
	})

	t.Run("Java_TypeArguments_SameLineHorizontalMatching", func(t *testing.T) {
		oldSrc := []byte(`class Container {
    Map<String, String> cache;
}
`)
		newSrc := []byte(`class Container {
    Map<Integer, String> cache;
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
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings

		// Surrounding class declaration must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "class Container", "class Container")

		// Delimited type_arguments container must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "<String, String>", "<Integer, String>", "type_arguments")

		// Sibling invariant: second String maps in place, first does not cross over.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "String", Type: "type_identifier", Occurrence: 1},
			testutil.TextQuery{Text: "String", Type: "type_identifier", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "String", Type: "type_identifier", Occurrence: 2},
			testutil.TextQuery{Text: "String", Type: "type_identifier", Occurrence: 1},
		)
	})

	t.Run("TypeScript_TypeArguments_SameLineHorizontalMatching", func(t *testing.T) {
		oldSrc := []byte(`type PairMap = Record<string, string>;
`)
		newSrc := []byte(`type PairMap = Record<number, string>;
`)
		srcAST, err := treesitter.Parse(oldSrc, "test.ts")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "test.ts")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || dstAST.HasError {
			t.Fatalf("parse errors: src=%d dst=%d", srcAST.ParseErrorCount, dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("nil match result")
		}
		m := mr.Mappings

		// Surrounding type alias must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "type PairMap", "type PairMap")

		// Delimited type_arguments container must map in place.
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "<string, string>", "<number, string>", "type_arguments")

		// Sibling invariant: second string maps in place, first does not cross over.
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "string", Type: "predefined_type", Occurrence: 1},
			testutil.TextQuery{Text: "string", Type: "predefined_type", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "string", Type: "predefined_type", Occurrence: 2},
			testutil.TextQuery{Text: "string", Type: "predefined_type", Occurrence: 1},
		)
	})
}

func TestGoClosureParameterDeclaration_NoCrossClosureTheft(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`package engine

func hasForeignHeaderOwner(t1, c *ASTNode, partnerMap map[*ASTNode]*ASTNode) bool {
	if t1 == nil || c == nil {
		return false
	}

	countBodyMatches := func(outer, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		body := findBodyBlock(outer)
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	}

	countHeaderMatches := func(outer, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		body := findBodyBlock(outer)
		matches := 0
		for _, ch := range outer.Children {
			if ch == body {
				continue
			}
			for _, d := range ch.Descendants() {
				if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
					matches++
				}
			}
		}
		return matches
	}

	return countBodyMatches(t1, c, partnerMap) < countHeaderMatches(t1, c, partnerMap)
}
`)

		newSrc := []byte(`package engine

func hasForeignHeaderOwner(t1, c *ASTNode, partnerMap map[*ASTNode]*ASTNode) bool {
	if t1 == nil || c == nil {
		return false
	}

	countBodyMatches := func(body, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	}

	countHeaderMatches := func(outer, body, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		matches := 0
		for _, ch := range outer.Children {
			if ch == body {
				continue
			}
			if p, ok := partnerMap[ch]; ok && (p == target || target.Contains(p)) {
				matches++
			}
			for _, d := range ch.Descendants() {
				if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
					matches++
				}
			}
		}
		return matches
	}

	body := findBodyBlock(t1)
	return countBodyMatches(body, c, partnerMap) < countHeaderMatches(t1, body, c, partnerMap)
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "owner.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "owner.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "func hasForeignHeaderOwner", "func hasForeignHeaderOwner")
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "countBodyMatches", Type: "identifier", Occurrence: 1},
			testutil.TextQuery{Text: "countBodyMatches", Type: "identifier", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "countHeaderMatches", Type: "identifier", Occurrence: 1},
			testutil.TextQuery{Text: "countHeaderMatches", Type: "identifier", Occurrence: 1},
		)

		// Parameter lists must stay inside their own closure rather than crossing over.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer, target *ASTNode", Type: "parameter_declaration", Occurrence: 1},
			testutil.TextQuery{Text: "body, target *ASTNode", Type: "parameter_declaration", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer, target *ASTNode", Type: "parameter_declaration", Occurrence: 2},
			testutil.TextQuery{Text: "outer, body, target *ASTNode", Type: "parameter_declaration", Occurrence: 1},
		)
	})

	t.Run("FullEngine_AnonymousSiblingClosures", func(t *testing.T) {
		oldSrc := []byte(`package engine

func verifyOwners(t1, c *ASTNode, partnerMap map[*ASTNode]*ASTNode) bool {
	if t1 == nil || c == nil {
		return false
	}

	bodyMatches := check(func(outer, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		body := findBodyBlock(outer)
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	})

	headerMatches := check(func(outer, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		body := findBodyBlock(outer)
		matches := 0
		for _, ch := range outer.Children {
			if ch == body {
				continue
			}
			for _, d := range ch.Descendants() {
				if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
					matches++
				}
			}
		}
		return matches
	})

	return bodyMatches < headerMatches
}
`)

		newSrc := []byte(`package engine

func verifyOwners(t1, c *ASTNode, partnerMap map[*ASTNode]*ASTNode) bool {
	if t1 == nil || c == nil {
		return false
	}

	bodyMatches := check(func(body, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	})

	headerMatches := check(func(outer, body, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		matches := 0
		for _, ch := range outer.Children {
			if ch == body {
				continue
			}
			if p, ok := partnerMap[ch]; ok && (p == target || target.Contains(p)) {
				matches++
			}
			for _, d := range ch.Descendants() {
				if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
					matches++
				}
			}
		}
		return matches
	})

	return bodyMatches < headerMatches
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "owner.go")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "owner.go")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "func verifyOwners", "func verifyOwners")
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "bodyMatches", Type: "identifier", Occurrence: 1},
			testutil.TextQuery{Text: "bodyMatches", Type: "identifier", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "headerMatches", Type: "identifier", Occurrence: 1},
			testutil.TextQuery{Text: "headerMatches", Type: "identifier", Occurrence: 1},
		)

		// Anonymous closures share the outer function container key, so the
		// matchDeclarations tie-breaker must pair each parameter list to its own closure.
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer, target *ASTNode", Type: "parameter_declaration", Occurrence: 1},
			testutil.TextQuery{Text: "body, target *ASTNode", Type: "parameter_declaration", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer, target *ASTNode", Type: "parameter_declaration", Occurrence: 2},
			testutil.TextQuery{Text: "outer, body, target *ASTNode", Type: "parameter_declaration", Occurrence: 1},
		)
	})
}

func TestZigNestedAnonymousStruct_NoCrossStructParameterTheft(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
    const a = struct {
        fn call(outer: *ASTNode, target: *ASTNode) usize {
            const body = findBody(outer);
            return countMatches(body, target);
        }
    };
    const b = struct {
        fn call(outer: *ASTNode, target: *ASTNode) usize {
            const body = findBody(outer);
            return countHeaderMatches(outer, body, target);
        }
    };
    return a.call(t1, c) < b.call(t1, c);
}
`)

		newSrc := []byte(`fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
    const a = struct {
        fn call(body: *ASTNode, target: *ASTNode) usize {
            return countMatches(body, target);
        }
    };
    const b = struct {
        fn call(outer: ?*ASTNode, body: *ASTNode, target: *ASTNode) usize {
            return countHeaderMatches(outer, body, target);
        }
    };
    const body = findBody(t1);
    return a.call(body, c) < b.call(t1, body, c);
}
`)

		srcAST, err := treesitter.Parse(oldSrc, "owner.zig")
		if err != nil {
			t.Fatalf("parse oldSrc: %v", err)
		}
		dstAST, err := treesitter.Parse(newSrc, "owner.zig")
		if err != nil {
			t.Fatalf("parse newSrc: %v", err)
		}
		if srcAST.HasError || srcAST.ParseErrorCount > 0 {
			t.Fatalf("srcAST has parse errors: %d", srcAST.ParseErrorCount)
		}
		if dstAST.HasError || dstAST.ParseErrorCount > 0 {
			t.Fatalf("dstAST has parse errors: %d", dstAST.ParseErrorCount)
		}

		part := NewLinePartition(oldSrc, newSrc)
		part.AttachRoots(srcAST, dstAST)
		mr := Match(srcAST, dstAST, oldSrc, newSrc, part)
		if mr == nil || mr.Mappings == nil {
			t.Fatal("Match returned nil")
		}
		m := mr.Mappings

		// 1. Enclosing context: hasForeignOwner and its parameters map in place
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "fn hasForeignOwner", "fn hasForeignOwner", "function_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "t1: *ASTNode", "t1: *ASTNode", "parameter")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "c: *ASTNode", "c: *ASTNode", "parameter")

		// 2. Target containers: each struct's call method maps to its own method
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "fn call(outer: *ASTNode, target: *ASTNode) usize {\n            const body = findBody(outer);\n            return countMatches(body, target);", Type: "function_declaration"},
			testutil.TextQuery{Text: "fn call(body: *ASTNode, target: *ASTNode) usize {\n            return countMatches(body, target);", Type: "function_declaration"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "fn call(outer: *ASTNode, target: *ASTNode) usize {\n            const body = findBody(outer);\n            return countHeaderMatches(outer, body, target);", Type: "function_declaration"},
			testutil.TextQuery{Text: "fn call(outer: ?*ASTNode, body: *ASTNode, target: *ASTNode) usize {\n            return countHeaderMatches(outer, body, target);", Type: "function_declaration"},
		)

		// 3. Cross-struct parameter theft guard: a.call's outer must map to body, not b.call's outer
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: *ASTNode", Type: "parameter", Occurrence: 1},
			testutil.TextQuery{Text: "outer: ?*ASTNode", Type: "parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: *ASTNode", Type: "parameter", Occurrence: 1},
			testutil.TextQuery{Text: "body: *ASTNode", Type: "parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: *ASTNode", Type: "parameter", Occurrence: 2},
			testutil.TextQuery{Text: "outer: ?*ASTNode", Type: "parameter", Occurrence: 1},
		)

		// 4. Stationary operands & surrounding return expression
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "target: *ASTNode", Type: "parameter", Occurrence: 1},
			testutil.TextQuery{Text: "target: *ASTNode", Type: "parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "target: *ASTNode", Type: "parameter", Occurrence: 2},
			testutil.TextQuery{Text: "target: *ASTNode", Type: "parameter", Occurrence: 2},
		)
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "return countMatches(body, target);", "return countMatches(body, target);", "expression_statement")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "return countHeaderMatches(outer, body, target);", "return countHeaderMatches(outer, body, target);", "expression_statement")
	})

	t.Run("FullEngine_MethodMovedAcrossClassesStillMatches", func(t *testing.T) {
		oldSrc := []byte(`class Alpha {
    int compute(int value, int scale) {
        int base = value * scale;
        return base + 1;
    }
    void keep() {}
}

class Beta {
    void other() {}
}
`)
		newSrc := []byte(`class Alpha {
    void keep() {}
}

class Beta {
    int compute(int value, int scale) {
        int base = value * scale;
        return base + 2;
    }
    void other() {}
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "Move.java")

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "void keep() {}", "void keep() {}", "method_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "void other() {}", "void other() {}", "method_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "int compute(int value, int scale)", "int compute(int value, int scale)", "method_declaration")
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "int value", "int value", "formal_parameter")
	})

	t.Run("FullEngine_JavaNestedStaticClassParamsDoNotSteal", func(t *testing.T) {
		oldSrc := []byte(`class Owner {
    static class A {
        static int call(ASTNode outer, ASTNode target) {
            ASTNode body = findBody(outer);
            return countMatches(body, target);
        }
    }
    static class B {
        static int call(ASTNode outer, ASTNode target) {
            ASTNode body = findBody(outer);
            return countHeaderMatches(outer, body, target);
        }
    }
    boolean check(ASTNode t1, ASTNode c) {
        return A.call(t1, c) < B.call(t1, c);
    }
}
`)
		newSrc := []byte(`class Owner {
    static class A {
        static int call(ASTNode body, ASTNode target) {
            return countMatches(body, target);
        }
    }
    static class B {
        static int call(ASTNode outer, ASTNode body, ASTNode target) {
            return countHeaderMatches(outer, body, target);
        }
    }
    boolean check(ASTNode t1, ASTNode c) {
        ASTNode body = findBody(t1);
        return A.call(body, c) < B.call(t1, body, c);
    }
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "Owner.java")

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "class Owner", "class Owner", "class_declaration")
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "ASTNode outer", Type: "formal_parameter", Occurrence: 1},
			testutil.TextQuery{Text: "ASTNode outer", Type: "formal_parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "ASTNode outer", Type: "formal_parameter", Occurrence: 1},
			testutil.TextQuery{Text: "ASTNode body", Type: "formal_parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "ASTNode outer", Type: "formal_parameter", Occurrence: 2},
			testutil.TextQuery{Text: "ASTNode outer", Type: "formal_parameter", Occurrence: 1},
		)
	})

	t.Run("FullEngine_RustNestedImplParamsDoNotSteal", func(t *testing.T) {
		oldSrc := []byte(`fn has_foreign_owner(t1: &ASTNode, c: &ASTNode) -> bool {
    struct A;
    impl A {
        fn call(outer: &ASTNode, target: &ASTNode) -> usize {
            let body = find_body(outer);
            count_matches(body, target)
        }
    }
    struct B;
    impl B {
        fn call(outer: &ASTNode, target: &ASTNode) -> usize {
            let body = find_body(outer);
            count_header_matches(outer, body, target)
        }
    }
    A::call(t1, c) < B::call(t1, c)
}
`)
		newSrc := []byte(`fn has_foreign_owner(t1: &ASTNode, c: &ASTNode) -> bool {
    struct A;
    impl A {
        fn call(body: &ASTNode, target: &ASTNode) -> usize {
            count_matches(body, target)
        }
    }
    struct B;
    impl B {
        fn call(outer: Option<&ASTNode>, body: &ASTNode, target: &ASTNode) -> usize {
            count_header_matches(outer, body, target)
        }
    }
    let body = find_body(t1);
    A::call(body, c) < B::call(Some(t1), body, c)
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "owner.rs")

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "fn has_foreign_owner", "fn has_foreign_owner", "function_item")
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: &ASTNode", Type: "parameter", Occurrence: 1},
			testutil.TextQuery{Text: "outer: Option<&ASTNode>", Type: "parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: &ASTNode", Type: "parameter", Occurrence: 1},
			testutil.TextQuery{Text: "body: &ASTNode", Type: "parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: &ASTNode", Type: "parameter", Occurrence: 2},
			testutil.TextQuery{Text: "outer: Option<&ASTNode>", Type: "parameter", Occurrence: 1},
		)
	})

	for _, tc := range []struct {
		name     string
		filename string
	}{
		{name: "FullEngine_TypeScriptObjectLiteralMethodParamsDoNotSteal", filename: "owner.ts"},
		{name: "FullEngine_TSXObjectLiteralMethodParamsDoNotSteal", filename: "owner.tsx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldSrc := []byte(`function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
    const a = {
        call(outer: ASTNode, target: ASTNode): number {
            const body = findBody(outer);
            return countMatches(body, target);
        }
    };
    const b = {
        call(outer: ASTNode, target: ASTNode): number {
            const body = findBody(outer);
            return countHeaderMatches(outer, body, target);
        }
    };
    return a.call(t1, c) < b.call(t1, c);
}
`)
			newSrc := []byte(`function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
    const a = {
        call(body: ASTNode, target: ASTNode): number {
            return countMatches(body, target);
        }
    };
    const b = {
        call(outer: ASTNode | null, body: ASTNode, target: ASTNode): number {
            return countHeaderMatches(outer, body, target);
        }
    };
    const body = findBody(t1);
    return a.call(body, c) < b.call(t1, body, c);
}
`)
			srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), tc.filename)

			testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "function hasForeignOwner", "function hasForeignOwner", "function_declaration")
			testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				testutil.TextQuery{Text: "outer: ASTNode", Type: "required_parameter", Occurrence: 1},
				testutil.TextQuery{Text: "outer: ASTNode | null", Type: "required_parameter", Occurrence: 1},
			)
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				testutil.TextQuery{Text: "outer: ASTNode", Type: "required_parameter", Occurrence: 1},
				testutil.TextQuery{Text: "body: ASTNode", Type: "required_parameter", Occurrence: 1},
			)
			testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
				testutil.TextQuery{Text: "outer: ASTNode", Type: "required_parameter", Occurrence: 2},
				testutil.TextQuery{Text: "outer: ASTNode | null", Type: "required_parameter", Occurrence: 1},
			)
		})
	}

	t.Run("FullEngine_TypeScriptObjectLiteralArrowParamsDoNotSteal", func(t *testing.T) {
		oldSrc := []byte(`function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
    const a = {
        call: (outer: ASTNode, target: ASTNode): number => {
            const body = findBody(outer);
            return countMatches(body, target);
        }
    };
    const b = {
        call: (outer: ASTNode, target: ASTNode): number => {
            const body = findBody(outer);
            return countHeaderMatches(outer, body, target);
        }
    };
    return a.call(t1, c) < b.call(t1, c);
}
`)
		newSrc := []byte(`function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
    const a = {
        call: (body: ASTNode, target: ASTNode): number => {
            return countMatches(body, target);
        }
    };
    const b = {
        call: (outer: ASTNode | null, body: ASTNode, target: ASTNode): number => {
            return countHeaderMatches(outer, body, target);
        }
    };
    const body = findBody(t1);
    return a.call(body, c) < b.call(t1, body, c);
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "arrow.ts")

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "function hasForeignOwner", "function hasForeignOwner", "function_declaration")
		testutil.AssertNotMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: ASTNode", Type: "required_parameter", Occurrence: 1},
			testutil.TextQuery{Text: "outer: ASTNode | null", Type: "required_parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: ASTNode", Type: "required_parameter", Occurrence: 1},
			testutil.TextQuery{Text: "body: ASTNode", Type: "required_parameter", Occurrence: 1},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "outer: ASTNode", Type: "required_parameter", Occurrence: 2},
			testutil.TextQuery{Text: "outer: ASTNode | null", Type: "required_parameter", Occurrence: 1},
		)
	})
}

func TestPythonDictOfLambdas_NoContainerIdentitySwap(t *testing.T) {
	t.Run("FullEngine", func(t *testing.T) {
		oldSrc := []byte(`def has_foreign_owner(t1, c):
    a = {
        "call": lambda outer, target: count_matches(find_body(outer), target),
    }
    b = {
        "call": lambda outer, target: count_header_matches(outer, find_body(outer), target),
    }
    return a["call"](t1, c) < b["call"](t1, c)
`)
		newSrc := []byte(`def has_foreign_owner(t1, c):
    a = {
        "call": lambda body, target: count_matches(body, target),
    }
    b = {
        "call": lambda outer, body, target: count_header_matches(outer, body, target),
    }
    body = find_body(t1)
    return a["call"](body, c) < b["call"](t1, body, c)
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "owner.py")

		// 1. Enclosing function stays anchored
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "def has_foreign_owner(t1, c):", "def has_foreign_owner(t1, c):", "function_definition")

		// 2. Target invariant: a = {...} maps to a = {...}, b = {...} maps to b = {...}
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "a = {\n        \"call\": lambda outer, target: count_matches(find_body(outer), target),\n    }", Type: "assignment"},
			testutil.TextQuery{Text: "a = {\n        \"call\": lambda body, target: count_matches(body, target),\n    }", Type: "assignment"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "b = {\n        \"call\": lambda outer, target: count_header_matches(outer, find_body(outer), target),\n    }", Type: "assignment"},
			testutil.TextQuery{Text: "b = {\n        \"call\": lambda outer, body, target: count_header_matches(outer, body, target),\n    }", Type: "assignment"},
		)

		// 3. No cross-container pair/lambda theft
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "count_matches(find_body(outer), target)", Type: "call"},
			testutil.TextQuery{Text: "count_matches(body, target)", Type: "call"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "count_header_matches(outer, find_body(outer), target)", Type: "call"},
			testutil.TextQuery{Text: "count_header_matches(outer, body, target)", Type: "call"},
		)
	})

	t.Run("FullEngine_RenamedContainerStillPairs", func(t *testing.T) {
		oldSrc := []byte(`def has_foreign_owner(t1, c):
    a = {
        "call": lambda outer, target: count_matches(find_body(outer), target),
    }
    return a["call"](t1, c)
`)
		newSrc := []byte(`def has_foreign_owner(t1, c):
    renamed = {
        "call": lambda body, target: count_matches(body, target),
    }
    body = find_body(t1)
    return renamed["call"](body, c)
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "rename.py")

		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "\"call\": lambda outer, target: count_matches(find_body(outer), target)", Type: "pair"},
			testutil.TextQuery{Text: "\"call\": lambda body, target: count_matches(body, target)", Type: "pair"},
		)
	})

	t.Run("FullEngine_JavaScriptObjectOfArrows", func(t *testing.T) {
		oldSrc := []byte(`function hasForeignOwner(t1, c) {
    const a = {
        call: (outer, target) => countMatches(findBody(outer), target),
    };
    const b = {
        call: (outer, target) => countHeaderMatches(outer, findBody(outer), target),
    };
    return a.call(t1, c) < b.call(t1, c);
}
`)
		newSrc := []byte(`function hasForeignOwner(t1, c) {
    const a = {
        call: (body, target) => countMatches(body, target),
    };
    const b = {
        call: (outer, body, target) => countHeaderMatches(outer, body, target),
    };
    const body = findBody(t1);
    return a.call(body, c) < b.call(t1, body, c);
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "owner.js")

		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "function hasForeignOwner(t1, c)", "function hasForeignOwner(t1, c)", "function_declaration")

		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "countMatches(findBody(outer), target)", Type: "call_expression"},
			testutil.TextQuery{Text: "countMatches(body, target)", Type: "call_expression"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "countHeaderMatches(outer, findBody(outer), target)", Type: "call_expression"},
			testutil.TextQuery{Text: "countHeaderMatches(outer, body, target)", Type: "call_expression"},
		)
	})
}

func TestGoMapLiteralOfFuncs_NoContainerIdentitySwap(t *testing.T) {
	oldSrc := []byte(`package main

func hasForeignOwner(t1, c int) bool {
	a := map[string]any{
		"call": func(outer, target int) int { return countMatches(findBody(outer), target) },
	}
	b := map[string]any{
		"call": func(outer, target int) int { return countHeaderMatches(outer, findBody(outer), target) },
	}
	return a["call"](t1, c) < b["call"](t1, c)
}
`)
	newSrc := []byte(`package main

func hasForeignOwner(t1, c int) bool {
	a := map[string]any{
		"call": func(body, target int) int { return countMatches(body, target) },
	}
	b := map[string]any{
		"call": func(outer, body, target int) int { return countHeaderMatches(outer, body, target) },
	}
	body := findBody(t1)
	return a["call"](body, c) < b["call"](t1, body, c)
}
`)

	t.Run("Unit", func(t *testing.T) {
		srcAST, err := treesitter.Parse(oldSrc, "owner.go")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		goRules := rules.Get("go")

		pairA, err := testutil.FindNodeByText(srcAST, oldSrc, "\"call\": func(outer, target int) int { return countMatches(findBody(outer), target) }", "keyed_element")
		if err != nil {
			t.Fatalf("find pairA: %v", err)
		}
		pairB, err := testutil.FindNodeByText(srcAST, oldSrc, "\"call\": func(outer, target int) int { return countHeaderMatches(outer, findBody(outer), target) }", "keyed_element")
		if err != nil {
			t.Fatalf("find pairB: %v", err)
		}
		if got := pairBoundContainerName(pairA, nil, goRules); got != "a" {
			t.Errorf("pairBoundContainerName(pairA) = %q, want %q", got, "a")
		}
		if got := pairBoundContainerName(pairB, nil, goRules); got != "b" {
			t.Errorf("pairBoundContainerName(pairB) = %q, want %q", got, "b")
		}

		callA, err := testutil.FindNodeByText(srcAST, oldSrc, "countMatches(findBody(outer), target)", "call_expression")
		if err != nil {
			t.Fatalf("find callA: %v", err)
		}
		callB, err := testutil.FindNodeByText(srcAST, oldSrc, "countHeaderMatches(outer, findBody(outer), target)", "call_expression")
		if err != nil {
			t.Fatalf("find callB: %v", err)
		}
		if got := getEnclosingContainerName(callA, goRules); got != "hasForeignOwner::a" {
			t.Errorf("getEnclosingContainerName(callA) = %q, want %q", got, "hasForeignOwner::a")
		}
		if got := getEnclosingContainerName(callB, goRules); got != "hasForeignOwner::b" {
			t.Errorf("getEnclosingContainerName(callB) = %q, want %q", got, "hasForeignOwner::b")
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "owner.go")

		// 1. Enclosing function stays anchored
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "func hasForeignOwner(t1, c int) bool", "func hasForeignOwner(t1, c int) bool", "function_declaration")

		// 2. Target invariant: a := map... maps to a := map..., b := map... maps to b := map...
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "a := map[string]any{\n\t\t\"call\": func(outer, target int) int { return countMatches(findBody(outer), target) },\n\t}", Type: "short_var_declaration"},
			testutil.TextQuery{Text: "a := map[string]any{\n\t\t\"call\": func(body, target int) int { return countMatches(body, target) },\n\t}", Type: "short_var_declaration"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "b := map[string]any{\n\t\t\"call\": func(outer, target int) int { return countHeaderMatches(outer, findBody(outer), target) },\n\t}", Type: "short_var_declaration"},
			testutil.TextQuery{Text: "b := map[string]any{\n\t\t\"call\": func(outer, body, target int) int { return countHeaderMatches(outer, body, target) },\n\t}", Type: "short_var_declaration"},
		)

		// 3. No cross-container pair/func_literal theft
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "countMatches(findBody(outer), target)", Type: "call_expression"},
			testutil.TextQuery{Text: "countMatches(body, target)", Type: "call_expression"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "countHeaderMatches(outer, findBody(outer), target)", Type: "call_expression"},
			testutil.TextQuery{Text: "countHeaderMatches(outer, body, target)", Type: "call_expression"},
		)
	})

	t.Run("FullEngine_RenamedContainerStillPairs", func(t *testing.T) {
		renameOld := []byte(`package main

func hasForeignOwner(t1, c int) bool {
	a := map[string]any{
		"call": func(outer, target int) int { return countMatches(findBody(outer), target) },
	}
	return a["call"](t1, c)
}
`)
		renameNew := []byte(`package main

func hasForeignOwner(t1, c int) bool {
	renamed := map[string]any{
		"call": func(body, target int) int { return countMatches(body, target) },
	}
	body := findBody(t1)
	return renamed["call"](body, c)
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(renameOld), string(renameNew), "rename.go")

		testutil.AssertMappedTextQuery(t, srcAST, dstAST, renameOld, renameNew, m.Src(),
			testutil.TextQuery{Text: "\"call\": func(outer, target int) int { return countMatches(findBody(outer), target) }", Type: "keyed_element"},
			testutil.TextQuery{Text: "\"call\": func(body, target int) int { return countMatches(body, target) }", Type: "keyed_element"},
		)
	})
}

func TestRustStructLiteralOfClosures_NoCrossContainerSwap(t *testing.T) {
	oldSrc := []byte(`fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |outer, target| count_matches(find_body(outer), target),
    };
    let b = Handler {
        call: |outer, target| count_header_matches(outer, find_body(outer), target),
    };
    (a.call)(t1, c) < (b.call)(t1, c)
}
`)
	newSrc := []byte(`fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |body, target| count_matches(body, target),
    };
    let b = Handler {
        call: |outer, body, target| count_header_matches(outer, body, target),
    };
    let body = find_body(t1);
    (a.call)(body, c) < (b.call)(t1, body, c)
}
`)

	t.Run("Unit", func(t *testing.T) {
		srcAST, err := treesitter.Parse(oldSrc, "owner.rs")
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		rustRules := rules.Get("rust")

		pairA, err := testutil.FindNodeByText(srcAST, oldSrc, "call: |outer, target| count_matches(find_body(outer), target)", "field_initializer")
		if err != nil {
			t.Fatalf("find pairA: %v", err)
		}
		pairB, err := testutil.FindNodeByText(srcAST, oldSrc, "call: |outer, target| count_header_matches(outer, find_body(outer), target)", "field_initializer")
		if err != nil {
			t.Fatalf("find pairB: %v", err)
		}
		if got := pairBoundContainerName(pairA, nil, rustRules); got != "a" {
			t.Errorf("pairBoundContainerName(pairA) = %q, want %q", got, "a")
		}
		if got := pairBoundContainerName(pairB, nil, rustRules); got != "b" {
			t.Errorf("pairBoundContainerName(pairB) = %q, want %q", got, "b")
		}

		callA, err := testutil.FindNodeByText(srcAST, oldSrc, "count_matches(find_body(outer), target)", "call_expression")
		if err != nil {
			t.Fatalf("find callA: %v", err)
		}
		callB, err := testutil.FindNodeByText(srcAST, oldSrc, "count_header_matches(outer, find_body(outer), target)", "call_expression")
		if err != nil {
			t.Fatalf("find callB: %v", err)
		}
		if got := getEnclosingContainerName(callA, rustRules); got != "has_foreign_owner::a::call" {
			t.Errorf("getEnclosingContainerName(callA) = %q, want %q", got, "has_foreign_owner::a::call")
		}
		if got := getEnclosingContainerName(callB, rustRules); got != "has_foreign_owner::b::call" {
			t.Errorf("getEnclosingContainerName(callB) = %q, want %q", got, "has_foreign_owner::b::call")
		}
	})

	t.Run("FullEngine", func(t *testing.T) {
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "owner.rs")

		// 1. Enclosing function and trailing comparison stay anchored
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "fn has_foreign_owner(t1: &Node, c: &Node) -> bool", "fn has_foreign_owner(t1: &Node, c: &Node) -> bool", "function_item")

		// 2. Target invariant: let a maps to let a, let b maps to let b
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "let a = Handler {\n        call: |outer, target| count_matches(find_body(outer), target),\n    };", Type: "let_declaration"},
			testutil.TextQuery{Text: "let a = Handler {\n        call: |body, target| count_matches(body, target),\n    };", Type: "let_declaration"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "let b = Handler {\n        call: |outer, target| count_header_matches(outer, find_body(outer), target),\n    };", Type: "let_declaration"},
			testutil.TextQuery{Text: "let b = Handler {\n        call: |outer, body, target| count_header_matches(outer, body, target),\n    };", Type: "let_declaration"},
		)

		// 3. No cross-container pair/closure_expression theft
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "count_matches(find_body(outer), target)", Type: "call_expression"},
			testutil.TextQuery{Text: "count_matches(body, target)", Type: "call_expression"},
		)
		testutil.AssertMappedTextQuery(t, srcAST, dstAST, oldSrc, newSrc, m.Src(),
			testutil.TextQuery{Text: "count_header_matches(outer, find_body(outer), target)", Type: "call_expression"},
			testutil.TextQuery{Text: "count_header_matches(outer, body, target)", Type: "call_expression"},
		)
	})

	t.Run("FullEngine_RenamedContainerStillPairs", func(t *testing.T) {
		renameOld := []byte(`fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |outer, target| count_matches(find_body(outer), target),
    };
    (a.call)(t1, c)
}
`)
		renameNew := []byte(`fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let renamed = Handler {
        call: |body, target| count_matches(body, target),
    };
    let body = find_body(t1);
    (renamed.call)(body, c)
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(renameOld), string(renameNew), "rename.rs")

		testutil.AssertMappedTextQuery(t, srcAST, dstAST, renameOld, renameNew, m.Src(),
			testutil.TextQuery{Text: "call: |outer, target| count_matches(find_body(outer), target)", Type: "field_initializer"},
			testutil.TextQuery{Text: "call: |body, target| count_matches(body, target)", Type: "field_initializer"},
		)
	})
}

func TestCppQualifiedTypeParamDeclarationName(t *testing.T) {
	t.Run("Unit", func(t *testing.T) {
		src := []byte(`typedef ns::Type AliasA;
ns::Type MyClass::build(
    ns::Type cookies = kDefault,
    ns::Type = kDefault,
    ns::Type req
) {
    return cookies;
}
`)
		root := parseCleanTestAST(t, string(src), "test.cpp")
		rl := ruleLookup{r: rules.Get("cpp")}

		fn, err := testutil.FindNodeByText(root, src, "ns::Type MyClass::build", "function_definition")
		if err != nil {
			t.Fatal(err)
		}
		if got := directIdentifierName(fn, rl); got != "MyClassbuild" {
			t.Errorf("directIdentifierName(fn) = %q, want %q", got, "MyClassbuild")
		}

		for _, tc := range []struct {
			text     string
			nodeType string
			want     string
		}{
			{text: "typedef ns::Type AliasA;", nodeType: "type_definition", want: "AliasA"},
			{text: "ns::Type cookies = kDefault", nodeType: "optional_parameter_declaration", want: "cookies"},
			{text: "ns::Type = kDefault", nodeType: "optional_parameter_declaration", want: ""},
			{text: "ns::Type req", nodeType: "parameter_declaration", want: "req"},
		} {
			node, err := testutil.FindNodeByText(root, src, tc.text, tc.nodeType)
			if err != nil {
				t.Fatal(err)
			}
			if got := getDeclarationName(node); got != tc.want {
				t.Errorf("getDeclarationName(%q) = %q, want %q", tc.text, got, tc.want)
			}
			if got := directIdentifierName(node, rl); got != tc.want {
				t.Errorf("directIdentifierName(%q) = %q, want %q", tc.text, got, tc.want)
			}
		}
	})

	t.Run("FullEngine_DeleteInsertUnrelatedParams", func(t *testing.T) {
		oldSrc := []byte("Response request(\n    ns::Type cookies = kDefaultCookies,\n    ns::Type proxies = nullptr,\n    int timeout = 1\n) {\n    return Response{};\n}\n")
		newSrc := []byte("Response request(\n    ns::Type cookies = kDefaultCookies,\n    int timeout = 1,\n    ns::Type ssl_context = nullptr\n) {\n    return Response{};\n}\n")
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "request.cpp")
		r := rules.Get("cpp")

		assertMappedDecls(t, srcAST, dstAST, m.Src(), r, []string{"request", "cookies", "timeout"})
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "return Response{};", "return Response{};")

		srcProxies, err := testutil.FindNodeByText(srcAST, oldSrc, "ns::Type proxies = nullptr", "optional_parameter_declaration")
		if err != nil {
			t.Fatal(err)
		}
		dstSSL, err := testutil.FindNodeByText(dstAST, newSrc, "ns::Type ssl_context = nullptr", "optional_parameter_declaration")
		if err != nil {
			t.Fatal(err)
		}
		if m.Has(srcProxies) {
			t.Errorf("expected src proxies decl unmapped, got mapped to %s (L%d)", m.Src()[srcProxies].Type, nodeStartLine(m.Src()[srcProxies]))
		}
		if m.HasDst(dstSSL) {
			t.Errorf("expected dst ssl_context decl unmapped, got mapped from %s (L%d)", m.Dst()[dstSSL].Type, nodeStartLine(m.Dst()[dstSSL]))
		}
		for _, d := range srcProxies.Descendants() {
			if dst, ok := m.Src()[d]; ok && dstSSL.Contains(dst) {
				if len(d.Children) == 0 && r.IsSentinel(d.Label) {
					continue
				}
				// TopDown currently matches the height-2 qualified_identifier type node
				// (and its leaves) because qualified_identifier is not in C++ Types.
				if r.IsTypeField(d.FieldName()) || (d.Parent != nil && r.IsTypeField(d.Parent.FieldName())) {
					continue
				}
				t.Errorf("expected no non-type structural descendant of proxies paired with ssl_context, got %s %q -> %s %q", d.Type, d.Label, dst.Type, dst.Label)
			}
		}
	})

	t.Run("FullEngine_UnnamedDefaultParamUnmapped", func(t *testing.T) {
		oldSrc := []byte("void f(ns::Alpha = kDefault, int a = 1, int b = 2, int c = 3) {}\n")
		newSrc := []byte("void f(int a = 1, int b = 2, int c = 3, ns::Beta = kDefault) {}\n")
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "params.cpp")

		srcParam, err := testutil.FindNodeByText(srcAST, oldSrc, "ns::Alpha = kDefault", "optional_parameter_declaration")
		if err != nil {
			t.Fatal(err)
		}
		dstParam, err := testutil.FindNodeByText(dstAST, newSrc, "ns::Beta = kDefault", "optional_parameter_declaration")
		if err != nil {
			t.Fatal(err)
		}
		if m.Has(srcParam) {
			t.Errorf("expected unnamed alpha param unmapped, got %s (L%d)", m.Src()[srcParam].Type, nodeStartLine(m.Src()[srcParam]))
		}
		if m.HasDst(dstParam) {
			t.Errorf("expected unnamed beta param unmapped, got %s (L%d)", m.Dst()[dstParam].Type, nodeStartLine(m.Dst()[dstParam]))
		}
	})

	t.Run("FullEngine_RenamePreserved", func(t *testing.T) {
		oldSrc := []byte(`Response request(
    ns::Type cookies = kDefault,
    ns::Type proxies = kDefault,
    int timeout = 1
) {
    return Response{};
}
`)
		newSrc := []byte(`Response request(
    ns::Type cookies = kDefault,
    ns::Type proxyConfig = kDefault,
    int timeout = 1
) {
    return Response{};
}
`)
		srcAST, dstAST, m := runMatchForDeclTest(t, string(oldSrc), string(newSrc), "request.cpp")
		r := rules.Get("cpp")

		assertMappedDecls(t, srcAST, dstAST, m.Src(), r, []string{"request", "cookies", "timeout"})
		testutil.AssertMappedText(t, srcAST, dstAST, oldSrc, newSrc, m.Src(), "return Response{};", "return Response{};")

		srcProxies := findTestDecl(t, srcAST, "proxies", r)
		dstProxyCfg := findTestDecl(t, dstAST, "proxyConfig", r)
		if got := m.Src()[srcProxies]; got != dstProxyCfg {
			t.Fatalf("expected renamed proxies -> proxyConfig, got %v (L%d)", got, nodeStartLine(got))
		}
	})
}
