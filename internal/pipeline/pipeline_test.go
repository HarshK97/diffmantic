package pipeline

import (
	"strings"
	"testing"

	"github.com/HarshK97/diffmantic/internal/serialize"
	"github.com/HarshK97/diffmantic/internal/testutil"
)

func TestPipeline_NodeLimitFallback(t *testing.T) {
	src := []byte("package main\nfunc f() int {\n\tx := 1 + 2 + 3 + 4 + 5\n\treturn x\n}\n")

	res, err := Run(src, src, "main.go", "main.go", DiffOptions{
		MaxASTNodes: 5,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SrcAST != nil || res.DstAST != nil {
		t.Errorf("expected AST nil on node limit fallback, got non-nil")
	}
	if res.Envelope == nil {
		t.Fatal("expected non-nil Envelope on node limit fallback")
	}
	if res.Envelope.FallbackReason != serialize.FallbackReasonNodeLimit {
		t.Errorf("expected FallbackReason %q, got %q", serialize.FallbackReasonNodeLimit, res.Envelope.FallbackReason)
	}
	if !strings.Contains(res.FallbackAnnotation, "DIFFM_NODE_LIMIT") {
		t.Errorf("expected FallbackAnnotation to mention DIFFM_NODE_LIMIT, got %q", res.FallbackAnnotation)
	}

	resUnlimited, err := Run(src, src, "main.go", "main.go", DiffOptions{
		MaxASTNodes:      5,
		DisableNodeLimit: true,
	})
	if err != nil {
		t.Fatalf("unexpected error with disabled node limit: %v", err)
	}
	if resUnlimited.SrcAST == nil {
		t.Errorf("expected AST parsed when node limit disabled")
	}

	resUnderLimit, err := Run(src, src, "main.go", "main.go", DiffOptions{
		MaxASTNodes: 500,
	})
	if err != nil {
		t.Fatalf("unexpected error under node limit: %v", err)
	}
	if resUnderLimit.SrcAST == nil {
		t.Errorf("expected AST parsed when under node limit")
	}
	if resUnderLimit.Envelope != nil && resUnderLimit.Envelope.FallbackReason != "" {
		t.Errorf("expected no fallback under node limit, got %q", resUnderLimit.Envelope.FallbackReason)
	}
}

func TestPipeline_FileSizeLimitFallback(t *testing.T) {
	content := []byte(strings.Repeat("// Comment line in go file\n", 80))

	res, err := Run(content, content, "main.go", "main.go", DiffOptions{
		MaxASTFileSize: 1000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SrcAST != nil || res.DstAST != nil {
		t.Errorf("expected AST nil on file size limit fallback, got non-nil")
	}
	if res.Envelope == nil {
		t.Fatal("expected non-nil Envelope on file size fallback")
	}
	if res.Envelope.FallbackReason != serialize.FallbackReasonFileSizeLimit {
		t.Errorf("expected FallbackReason %q, got %q", serialize.FallbackReasonFileSizeLimit, res.Envelope.FallbackReason)
	}
	expectedAnnotation := serialize.FormatFallbackAnnotationSizeLimit(len(content))
	if res.FallbackAnnotation != expectedAnnotation {
		t.Errorf("expected FallbackAnnotation %q, got %q", expectedAnnotation, res.FallbackAnnotation)
	}

	resUnlimited, err := Run(content, content, "main.go", "main.go", DiffOptions{
		MaxASTFileSize:   1000,
		DisableSizeLimit: true,
	})
	if err != nil {
		t.Fatalf("unexpected error with disabled size limit: %v", err)
	}
	if resUnlimited.SrcAST == nil {
		t.Errorf("expected AST parsed when size limit disabled")
	}

	// Large non-AST files (like .txt) shouldn't show limit banners.
	resUnsupported, err := Run(content, content, "README.txt", "README.txt", DiffOptions{
		MaxASTFileSize: 1000,
	})
	if err != nil {
		t.Fatalf("unexpected error for unsupported large file: %v", err)
	}
	if resUnsupported.Envelope.FallbackReason != serialize.FallbackReasonUnsupportedLanguage {
		t.Errorf("expected FallbackReason %q for large unsupported file, got %q",
			serialize.FallbackReasonUnsupportedLanguage, resUnsupported.Envelope.FallbackReason)
	}
	if resUnsupported.FallbackAnnotation != "" {
		t.Errorf("expected empty FallbackAnnotation for unsupported large file, got %q",
			resUnsupported.FallbackAnnotation)
	}
}

func TestPipeline_ConflictFallback(t *testing.T) {
	conflictContent := []byte("<<<<<<<\nfoo\n=======\nbar\n>>>>>>>\n")
	res, err := Run(conflictContent, conflictContent, "main.go", "main.go", DiffOptions{})
	if err != nil {
		t.Fatalf("unexpected error on conflict file: %v", err)
	}
	if res.SrcAST != nil || res.DstAST != nil {
		t.Errorf("expected AST nil on conflict fallback, got non-nil")
	}
	if res.Envelope == nil {
		t.Fatal("expected non-nil Envelope on conflict fallback")
	}
	if res.Envelope.FallbackReason != serialize.FallbackReasonConflict {
		t.Errorf("expected FallbackReason %q, got %q", serialize.FallbackReasonConflict, res.Envelope.FallbackReason)
	}
	if res.FallbackAnnotation != serialize.FallbackAnnotationConflict {
		t.Errorf("expected FallbackAnnotation %q, got %q", serialize.FallbackAnnotationConflict, res.FallbackAnnotation)
	}
}

func TestPipeline_UnchangedCommentsRetainedOnLineShift(t *testing.T) {
	src := []byte(`package main

// Foo does foo things.
func Foo() {
	// Step 1: initialize
	x := 1
	_ = x
}

// Bar does bar things.
func Bar() {
	// Step 2: finalize
	y := 2
	_ = y
}
`)

	// dst inserts a 30-line function between Foo and Bar to trigger line distance > 25
	var filler []string
	filler = append(filler, "// NewFunction does extra work.", "func NewFunction() {")
	for i := 0; i < 28; i++ {
		filler = append(filler, "\tz := 0\n\t_ = z")
	}
	filler = append(filler, "}")

	dst := []byte(`package main

// Foo does foo things.
func Foo() {
	// Step 1: initialize
	x := 1
	_ = x
}

` + strings.Join(filler, "\n") + `

// Bar does bar things.
func Bar() {
	// Step 2: finalize
	y := 2
	_ = y
}
`)

	res, err := Run(src, dst, "a.go", "b.go", DiffOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify that comments in Foo and Bar are NOT deleted or inserted.
	for _, act := range res.Envelope.Actions {
		if act.Node != nil && act.Node.Type == "comment" {
			if strings.Contains(act.Node.Label, "Foo does foo") ||
				strings.Contains(act.Node.Label, "Step 1") ||
				strings.Contains(act.Node.Label, "Bar does bar") ||
				strings.Contains(act.Node.Label, "Step 2") {
				t.Errorf("spurious comment action %s on %q", act.Action, act.Node.Label)
			}
		}
	}
}

func toTestSpans(spans []serialize.HighlightSpan) []testutil.Span {
	res := make([]testutil.Span, len(spans))
	for i, s := range spans {
		res[i] = testutil.Span{
			Line:       s.Line,
			StartCol:   s.StartCol,
			EndCol:     s.EndCol,
			Action:     s.Action,
			ColorIndex: s.ColorIndex,
		}
	}
	return res
}

func TestPipeline_ParseErrorFallbackBoundary(t *testing.T) {
	validGo := []byte("package main\n\nfunc main() {\n\tx := 10\n}\n")
	brokenGo := []byte("package main\n\nfunc main() {\n\t@@@\n}\n")
	plainText := []byte("This is plain text documentation.\nNot Go code at all.\n")

	t.Run("SyntaxErrorTriggersParseErrorFallback", func(t *testing.T) {
		res, err := Run(validGo, brokenGo, "a.go", "b.go", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult != nil {
			t.Error("expected MatchResult to be nil on parse error fallback")
		}
		if res.SrcAST != nil || res.DstAST != nil {
			t.Errorf("expected SrcAST and DstAST to be nil on fallback, got src=%v, dst=%v", res.SrcAST, res.DstAST)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonParseError {
			t.Errorf("expected FallbackReason %q, got %q", serialize.FallbackReasonParseError, res.Envelope.FallbackReason)
		}
		if res.FallbackAnnotation != serialize.FallbackAnnotationParseError {
			t.Errorf("expected FallbackAnnotation %q, got %q", serialize.FallbackAnnotationParseError, res.FallbackAnnotation)
		}
	})

	t.Run("AsymmetricUnsupportedVsSupportedDoesNotTriggerParseError", func(t *testing.T) {
		res, err := Run(plainText, validGo, "README.txt", "main.go", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult != nil {
			t.Error("expected MatchResult to be nil on cross-language diff")
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonUnsupportedLanguage {
			t.Errorf("expected FallbackReason %q on asymmetric diff, got %q",
				serialize.FallbackReasonUnsupportedLanguage, res.Envelope.FallbackReason)
		}
		if res.FallbackAnnotation != "" {
			t.Errorf("expected empty FallbackAnnotation on asymmetric diff, got annotation=%q", res.FallbackAnnotation)
		}
	})

	t.Run("BothUnsupportedLanguages", func(t *testing.T) {
		res, err := Run(plainText, plainText, "README.txt", "CHANGES.txt", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult != nil {
			t.Error("expected MatchResult to be nil on unsupported language diff")
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonUnsupportedLanguage {
			t.Errorf("expected FallbackReason %q on unsupported language diff, got %q",
				serialize.FallbackReasonUnsupportedLanguage, res.Envelope.FallbackReason)
		}
		if res.FallbackAnnotation != "" {
			t.Errorf("expected empty FallbackAnnotation on unsupported language diff, got annotation=%q", res.FallbackAnnotation)
		}
	})

	t.Run("MismatchedLanguagesDoNotTriggerParseError", func(t *testing.T) {
		pyCode := []byte("def hello():\n    print('hi')\n")
		res, err := Run(validGo, pyCode, "main.go", "script.py", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult != nil {
			t.Error("expected MatchResult to be nil on mismatched language diff")
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonMismatchedLanguages {
			t.Errorf("expected FallbackReason %q on mismatched language diff, got %q",
				serialize.FallbackReasonMismatchedLanguages, res.Envelope.FallbackReason)
		}
		if res.FallbackAnnotation != "" {
			t.Errorf("expected empty FallbackAnnotation on mismatched language diff, got annotation=%q", res.FallbackAnnotation)
		}
	})

	t.Run("EmptyFileInheritsPeerLanguageForValidCode", func(t *testing.T) {
		res, err := Run([]byte{}, validGo, "/dev/null", "main.go", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult == nil {
			t.Error("expected AST MatchResult when new file has valid code")
		}
		if res.Envelope.FallbackReason != "" {
			t.Errorf("expected empty FallbackReason for valid new file, got %q", res.Envelope.FallbackReason)
		}
	})

	t.Run("EmptyFileInheritsPeerLanguageForBrokenCode", func(t *testing.T) {
		res, err := Run([]byte{}, brokenGo, "/dev/null", "main.go", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult != nil {
			t.Error("expected MatchResult to be nil on broken new file")
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonParseError {
			t.Errorf("expected FallbackReason %q on broken new file, got %q", serialize.FallbackReasonParseError, res.Envelope.FallbackReason)
		}
	})

	t.Run("MissingTokenRecoveryRetainsStructuralDiff", func(t *testing.T) {
		oldC := []byte(`void logger(const char *msg) {
    (void)msg;
}

int main(void) {
    int total = 0;
    FOR_ALL_TAB_WINDOWS(tp, wp) {
        total += 10;
    }
    return total;
}
`)
		newC := []byte(`void logger(const char *msg) {
    (void)msg;
}

int main(void) {
    int total = 0;
    FOR_ALL_TAB_WINDOWS(tp, wp) {
        total += 20;
    }
    return total;
}
`)
		res, err := Run(oldC, newC, "old.c", "new.c", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("unexpected Run error: %v", err)
		}
		if res.MatchResult == nil {
			t.Fatal("expected non-nil MatchResult for C macro with missing tokens under ParseErrorLimit=0")
		}
		if res.Envelope.FallbackReason != "" {
			t.Errorf("expected empty FallbackReason, got %q", res.Envelope.FallbackReason)
		}
		if res.FallbackAnnotation != "" {
			t.Errorf("expected empty FallbackAnnotation, got %q", res.FallbackAnnotation)
		}

		// Whole-snippet verification:
		srcMappings := res.MatchResult.Mappings.Src()

		// 1. Enclosing context: main function definitions must map in place
		testutil.AssertMappedText(t, res.SrcAST, res.DstAST, oldC, newC, srcMappings,
			"int main(void)",
			"int main(void)",
			"function_definition",
		)

		// 2. Surrounding statements: macro call and adjacent statements must map in place
		testutil.AssertMappedText(t, res.SrcAST, res.DstAST, oldC, newC, srcMappings,
			"FOR_ALL_TAB_WINDOWS(tp, wp)",
			"FOR_ALL_TAB_WINDOWS(tp, wp)",
			"call_expression",
		)

		// 3. Highlights: only '10' -> '20' should take an update highlight
		testutil.AssertTagged(t, string(oldC), toTestSpans(res.Envelope.LeftHighlights), `void logger(const char *msg) {
    (void)msg;
}

int main(void) {
    int total = 0;
    FOR_ALL_TAB_WINDOWS(tp, wp) {
        total += <upd>10</upd>;
    }
    return total;
}
`)
		testutil.AssertTagged(t, string(newC), toTestSpans(res.Envelope.RightHighlights), `void logger(const char *msg) {
    (void)msg;
}

int main(void) {
    int total = 0;
    FOR_ALL_TAB_WINDOWS(tp, wp) {
        total += <upd>20</upd>;
    }
    return total;
}
`)
	})
}

func TestPipeline_CommentTriviaMoveHighlighting(t *testing.T) {
	oldSrc := `package main

// CalculateTax computes order tax.
func CalculateTax(subtotal int) int {
	return subtotal * 2
}

func stationaryOne() int {
	return 1
}

func stationaryTwo() int {
	return 2
}

func stationaryThree() int {
	return 3
}
`
	newSrc := `package main

func stationaryOne() int {
	return 1
}

func stationaryTwo() int {
	return 2
}

func stationaryThree() int {
	return 3
}

// CalculateTax computes order tax.
func CalculateTax(subtotal int) int {
	return subtotal * 2
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.go", "new.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	env := res.Envelope

	// Only the function should show as moved, without extra comment actions.
	if len(env.Actions) != 1 {
		t.Fatalf("expected exactly 1 action in env.Actions, got %d: %+v", len(env.Actions), env.Actions)
	}
	if env.Actions[0].Action != "move" {
		t.Errorf("expected move action, got %s", env.Actions[0].Action)
	}

	// Both sides of the attached comment should highlight as moved.
	testutil.AssertTagged(t, oldSrc, toTestSpans(env.LeftHighlights), `package main

<mov>// CalculateTax computes order tax.</mov>
<mov>func CalculateTax(subtotal int) int {</mov>
<mov>	return subtotal * 2</mov>
<mov>}</mov>

func stationaryOne() int {
	return 1
}

func stationaryTwo() int {
	return 2
}

func stationaryThree() int {
	return 3
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(env.RightHighlights), `package main

func stationaryOne() int {
	return 1
}

func stationaryTwo() int {
	return 2
}

func stationaryThree() int {
	return 3
}

<mov>// CalculateTax computes order tax.</mov>
<mov>func CalculateTax(subtotal int) int {</mov>
<mov>	return subtotal * 2</mov>
<mov>}</mov>
`)

	// Line alignments should stay strictly monotonic.
	lastLeft := -1
	lastRight := -1
	for _, pair := range env.LineAlignment {
		if pair.LeftLine != -1 && pair.RightLine != -1 {
			if pair.LeftLine < lastLeft || pair.RightLine < lastRight {
				t.Errorf("detected alignment inversion: pair (%d, %d) preceded by (%d, %d)",
					pair.LeftLine, pair.RightLine, lastLeft, lastRight)
			}
			lastLeft = pair.LeftLine
			lastRight = pair.RightLine
		}
	}
}

func TestPipeline_ForceBinaryAndForceText(t *testing.T) {
	t.Run("ForceBinaryOverridesPlainText", func(t *testing.T) {
		src := []byte("package main\n\nfunc A() int { return 1 }\n")
		dst := []byte("package main\n\nfunc A() int { return 2 }\n")

		res, err := Run(src, dst, "a.go", "b.go", DiffOptions{
			ForceBinary: true,
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if !res.IsBinary {
			t.Errorf("expected res.IsBinary to be true with ForceBinary: true")
		}
		if res.Envelope == nil || !res.Envelope.IsBinary {
			t.Errorf("expected res.Envelope.IsBinary to be true")
		}
	})

	t.Run("ForceTextOverridesNULBytes", func(t *testing.T) {
		src := []byte("hello\x00world\nline 2\n")
		dst := []byte("hello\x00world\nline 2 modified\n")

		resDefault, err := Run(src, dst, "data.bin", "data.bin", DiffOptions{})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if !resDefault.IsBinary {
			t.Errorf("expected default NUL buffer to be detected as binary")
		}

		resForceText, err := Run(src, dst, "data.bin", "data.bin", DiffOptions{
			ForceText: true,
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if resForceText.IsBinary {
			t.Errorf("expected ForceText: true to bypass binary detection")
		}
		if resForceText.Envelope == nil || resForceText.Envelope.IsBinary {
			t.Errorf("expected envelope not to be binary with ForceText: true")
		}
	})
}

func TestPipelineVisual_DeletedImportCommentAnchor(t *testing.T) {
	t.Run("Rust_DocCommentAboveDeletedImport", func(t *testing.T) {
		src := `/// This module applies rewrite rules to the command line options.
/// 1. Express deprecated usages in the new non-deprecated form.
use std::process;

use structopt::clap;
use crate::cli;
`
		dst := `/// This module applies rewrite rules to the command line options.
/// 1. Express deprecated usages in the new non-deprecated form.
use structopt::clap;
use crate::cli;
`
		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `/// This module applies rewrite rules to the command line options.
/// 1. Express deprecated usages in the new non-deprecated form.
<del>use std::process;</del>

use structopt::clap;
use crate::cli;
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `/// This module applies rewrite rules to the command line options.
/// 1. Express deprecated usages in the new non-deprecated form.
use structopt::clap;
use crate::cli;
`)
	})

	t.Run("Go_GroupedImportCommentAboveDeletedSpec", func(t *testing.T) {
		src := `package main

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
`
		dst := `package main

import (
	// Format and I/O utilities
	"io"
	"os"
)

func main() {
	_ = io.EOF
	_ = os.Args
}
`
		res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

import (
	// Format and I/O utilities
	<del>"fmt"</del>
	"io"
	"os"
)

func main() {
	_ = io.EOF
	_ = os.Args
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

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
	})
}

func TestOpaqueMicroError_FullEngineAndTagged(t *testing.T) {
	t.Run("GoGenericAliasPreservesStructuralDiff", func(t *testing.T) {
		oldSrc := `package p

type Alias[T any] = []T

func helper(x int) int {
	return x + 1
}

func caller(v int) int {
	return helper(v)
}
`
		newSrc := `package p

type Alias[T any] = []T

func caller(v int) int {
	return helper(v)
}

func helper(x int) int {
	return x + 2
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.go", "new.go", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected structural diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		testutil.AssertMappedText(t, res.SrcAST, res.DstAST, []byte(oldSrc), []byte(newSrc), res.MatchResult.Mappings.Src(),
			"func caller(v int) int {\n\treturn helper(v)\n}",
			"func caller(v int) int {\n\treturn helper(v)\n}",
		)
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package p

type Alias[T any] = []T

func helper(x int) int {
	return x + <upd>1</upd>
}

<mov>func caller(v int) int {</mov>
<mov>	return helper(v)</mov>
<mov>}</mov>
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package p

type Alias[T any] = []T

<mov>func caller(v int) int {</mov>
<mov>	return helper(v)</mov>
<mov>}</mov>

func helper(x int) int {
	return x + <upd>2</upd>
}
`)
	})

	t.Run("CppDeducingThisPreservesStructuralDiff", func(t *testing.T) {
		oldSrc := `struct S {
    int foo(this S& self) { return 1; }
    int bar() { return 2; }
};
`
		newSrc := `struct S {
    int bar() { return 3; }
    int foo(this S& self) { return 1; }
};
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.cpp", "new.cpp", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected structural diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		testutil.AssertMappedText(t, res.SrcAST, res.DstAST, []byte(oldSrc), []byte(newSrc), res.MatchResult.Mappings.Src(),
			"int bar() { return 2; }",
			"int bar() { return 3; }",
		)
	})

	t.Run("CppHeaderUsesCppGrammar", func(t *testing.T) {
		oldSrc := `#pragma once
#include <string>

namespace demo {
class Greeter {
public:
    std::string greet(int n) { return n > 0 ? "hi" : "bye"; }
};
}
`
		newSrc := `#pragma once
#include <string>

namespace demo {
class Greeter {
public:
    std::string greet(int n) { return n > 1 ? "hi" : "bye"; }
};
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "greeter.h", "greeter.h", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff for C++ .h header, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		if res.SrcAST.Language != "cpp" || res.DstAST.Language != "cpp" {
			t.Fatalf("expected cpp language for C++ .h header, got src=%q dst=%q", res.SrcAST.Language, res.DstAST.Language)
		}
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `#pragma once
#include <string>

namespace demo {
class Greeter {
public:
    std::string greet(int n) { return n > <upd>0</upd> ? "hi" : "bye"; }
};
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `#pragma once
#include <string>

namespace demo {
class Greeter {
public:
    std::string greet(int n) { return n > <upd>1</upd> ? "hi" : "bye"; }
};
}
`)
	})

	t.Run("CHeaderWithCppKeywordsFallsBackToC", func(t *testing.T) {
		oldSrc := `static inline int compute(int new, int delete) {
    int template = new + delete;
    return template + 1;
}
`
		newSrc := `static inline int compute(int new, int delete) {
    int template = new + delete;
    return template + 2;
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "math.h", "math.h", DiffOptions{ParseErrorLimit: 0})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff for C header with C++ keywords, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		if res.SrcAST == nil || res.SrcAST.Language != "c" || res.DstAST == nil || res.DstAST.Language != "c" {
			t.Fatalf("expected fallback to language \"c\", got src=%v dst=%v", res.SrcAST, res.DstAST)
		}
	})

	t.Run("CppHeaderAddFromEmptyUsesCppGrammar", func(t *testing.T) {
		newSrc := `#pragma once
#include <string>

namespace demo {
class Greeter {
public:
    std::string greet(int n) { return n > 0 ? "hi" : "bye"; }
};
}
`
		res, err := Run(nil, []byte(newSrc), "/dev/null", "greeter.h", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff for newly added C++ .h header, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		if res.DstAST == nil || res.DstAST.Language != "cpp" {
			t.Fatalf("expected cpp language for added C++ .h header, got dst=%v", res.DstAST)
		}
		if res.Envelope.Language != "cpp" {
			t.Fatalf("expected Envelope.Language == \"cpp\", got %q", res.Envelope.Language)
		}
	})
}

func TestJavaScriptV025UsingDeclarations_FullEngineAndTagged(t *testing.T) {
	t.Run("ConstLetVarToUsing", func(t *testing.T) {
		oldSrc := `async function runQuery(pool, sql, params) {
  const client = pool.acquire();
  let tx = client.beginTransaction();
  var timer = startTimer("query");
  const rows = await tx.query(sql, params);
  logDuration(timer.elapsed());
  return rows;
}
`
		newSrc := `async function runQuery(pool, sql, params) {
  using client = pool.acquire();
  await using tx = client.beginTransaction();
  using timer = startTimer("query");
  const rows = await tx.query(sql, params);
  logDuration(timer.elapsed());
  return rows;
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.js", "new.js", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		for _, a := range res.Envelope.Actions {
			if a.Action == "move" {
				t.Fatalf("unexpected move action when switching declarations to using: %+v", a)
			}
		}
		testutil.AssertMappedText(t, res.SrcAST, res.DstAST, []byte(oldSrc), []byte(newSrc), res.MatchResult.Mappings.Src(),
			"const client = pool.acquire();",
			"using client = pool.acquire();",
		)
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `async function runQuery(pool, sql, params) {
  <del>const</del> client = pool.acquire();
  <del>let</del> tx = client.beginTransaction();
  <del>var</del> timer = startTimer("query");
  const rows = await tx.query(sql, params);
  logDuration(timer.elapsed());
  return rows;
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `async function runQuery(pool, sql, params) {
  <ins>using</ins> client = pool.acquire();
  <ins>await using</ins> tx = client.beginTransaction();
  <ins>using</ins> timer = startTimer("query");
  const rows = await tx.query(sql, params);
  logDuration(timer.elapsed());
  return rows;
}
`)
	})

	t.Run("UsingToAwaitUsing", func(t *testing.T) {
		oldSrc := `async function loadConfig(store) {
  using handle = store.open("config.json");
  const data = await handle.readAll();
  return JSON.parse(data);
}
`
		newSrc := `async function loadConfig(store) {
  await using handle = store.open("config.json");
  const data = await handle.readAll();
  return JSON.parse(data);
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.js", "new.js", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		if len(res.Envelope.Actions) != 1 || res.Envelope.Actions[0].Action != "insert" || res.Envelope.Actions[0].Node.Type != "await" {
			t.Fatalf("expected single insert await action, got %+v", res.Envelope.Actions)
		}
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `async function loadConfig(store) {
  <ins>await</ins> using handle = store.open("config.json");
  const data = await handle.readAll();
  return JSON.parse(data);
}
`)
	})
}

func TestGoV025TypeAlias_FullEngineAndTagged(t *testing.T) {
	t.Run("DefinedTypeToTypeAlias", func(t *testing.T) {
		oldSrc := `package p

type Alias[T any] []T

func first[T any](xs Alias[T]) (T, bool) {
	if len(xs) == 0 {
		var zero T
		return zero, false
	}
	return xs[0], true
}
`
		newSrc := `package p

type Alias[T any] = []T

func first[T any](xs Alias[T]) (T, bool) {
	if len(xs) == 0 {
		var zero T
		return zero, false
	}
	return xs[0], true
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.go", "new.go", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		if res.DstAST.HasError || res.DstAST.ParseErrorCount != 0 {
			t.Fatalf("expected clean v0.25.0 parse for generic type alias, got HasError=%v ParseErrorCount=%d",
				res.DstAST.HasError, res.DstAST.ParseErrorCount)
		}
		if len(res.Envelope.Actions) != 1 || res.Envelope.Actions[0].Action != "insert" || res.Envelope.Actions[0].Node.Type != "assignment_operator_literal" {
			t.Fatalf("expected single insert assignment_operator_literal action, got %+v", res.Envelope.Actions)
		}
		testutil.AssertMappedText(t, res.SrcAST, res.DstAST, []byte(oldSrc), []byte(newSrc), res.MatchResult.Mappings.Src(),
			"Alias[T any] []T",
			"Alias[T any] = []T",
		)
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package p

type Alias[T any] <ins>=</ins> []T

func first[T any](xs Alias[T]) (T, bool) {
	if len(xs) == 0 {
		var zero T
		return zero, false
	}
	return xs[0], true
}
`)
	})

	t.Run("GenericTypeAliasConstraintEdit", func(t *testing.T) {
		oldSrc := `package p

type Set[T any] = map[T]struct{}

func has[T comparable](s Set[T], k T) bool {
	_, ok := s[k]
	return ok
}
`
		newSrc := `package p

type Set[T comparable] = map[T]struct{}

func has[T comparable](s Set[T], k T) bool {
	_, ok := s[k]
	return ok
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.go", "new.go", DiffOptions{
			ParseErrorLimit: 0,
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeHighlights: true,
				IncludeActions:    true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
			t.Fatalf("expected AST diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
		}
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package p

type Set[T <upd>any</upd>] = map[T]struct{}

func has[T comparable](s Set[T], k T) bool {
	_, ok := s[k]
	return ok
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package p

type Set[T <upd>comparable</upd>] = map[T]struct{}

func has[T comparable](s Set[T], k T) bool {
	_, ok := s[k]
	return ok
}
`)
	})
}

// Regression test for tree-sitter/tree-sitter-javascript#387 and #392:
// JSX files using reserved-word attributes like class= and for= must take the
// AST diff path without parse_error fallback and highlight only the real edits.
func TestPipeline_JSXReservedWordAttributes(t *testing.T) {
	oldSrc := `function Greeting(props) {
  const Component = props => <p class="hi">hello {props.foo}</p>;
  const label = <label for="email">Email</label>;
  return <section>{label}<Component foo="bar" /></section>;
}
`
	newSrc := `function Greeting(props) {
  const Component = props => <p class="hi">hello {props.name}</p>;
  const label = <label for="email">Email</label>;
  return <section>{label}<Component name="baz" /></section>;
}
`

	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.jsx", "new.jsx", DiffOptions{
		ParseErrorLimit: 0,
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeHighlights: true,
			IncludeActions:    true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
		t.Fatalf("expected AST diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
	}
	if res.SrcAST == nil || res.DstAST == nil || res.SrcAST.HasError || res.DstAST.HasError {
		t.Fatalf("expected clean AST parses on both sides")
	}
	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `function Greeting(props) {
  const Component = props => <p class="hi">hello {props.<upd>foo</upd>}</p>;
  const label = <label for="email">Email</label>;
  return <section>{label}<Component <upd>foo</upd>="<upd>bar</upd>" /></section>;
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `function Greeting(props) {
  const Component = props => <p class="hi">hello {props.<upd>name</upd>}</p>;
  const label = <label for="email">Email</label>;
  return <section>{label}<Component <upd>name</upd>="<upd>baz</upd>" /></section>;
}
`)
}

func TestPipeline_CommentDiffAfterPostprocess(t *testing.T) {
	src := `package p

func attach(nodes []int) {
	var cache map[int]int
	lookup := func(p int) int {
		if p < 0 {
			return -1
		}
		// Scan each parent once so comment-heavy blocks stay fast.
		if _, ok := cache[p]; !ok {
			cache = make(map[int]int)
			for i := range nodes {
				cache[i] = i
			}
		}
		return cache[p]
	}
	_ = lookup
}
`
	dst := `package p

func attach(nodes []int) {
	var cache map[int]int
	scan := func(p int) {
		// Scan each parent once so trailing and leading
		// comment lookups stay fast on comment-heavy blocks.
		if _, ok := cache[p]; ok {
			return
		}
		cache = make(map[int]int)
		for i := range nodes {
			cache[i] = i
		}
	}
	lookup := func(p int) int {
		if p < 0 {
			return -1
		}
		scan(p)
		return cache[p]
	}
	_ = lookup
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeActions: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.Envelope.FallbackReason != serialize.FallbackReasonNone {
		t.Fatalf("expected AST diff without fallback, got FallbackReason=%q", res.Envelope.FallbackReason)
	}
	if res.SrcAST == nil || res.DstAST == nil || res.SrcAST.HasError || res.DstAST.HasError {
		t.Fatalf("expected clean AST parses on both sides")
	}

	var sawOldDel, sawNewIns bool
	for _, a := range res.Envelope.Actions {
		if a.Node == nil || a.Node.Type != "comment" {
			continue
		}
		if a.Action == "update" {
			t.Errorf("unexpected stale comment update: %q -> %q", a.OldValue, a.NewValue)
		}
		if a.Action == "delete" && strings.Contains(a.Node.Label, "Scan each parent") {
			sawOldDel = true
		}
		if a.Action == "insert" && strings.Contains(a.Node.Label, "Scan each parent") {
			sawNewIns = true
		}
	}
	if !sawOldDel || !sawNewIns {
		t.Errorf("expected comment delete+insert, got sawOldDel=%v sawNewIns=%v", sawOldDel, sawNewIns)
	}
}
