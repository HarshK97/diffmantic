package pipeline

import (
	"strings"
	"testing"

	"github.com/HarshK97/diffmantic/internal/renderutil"
	"github.com/HarshK97/diffmantic/internal/serialize"
	"github.com/HarshK97/diffmantic/internal/testutil"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

func TestPipeline_AdaptiveMoveColor(t *testing.T) {
	// Companion for TestBuildHighlightSpans_AdaptiveMoveColor_FullEngine:
	// An isolated move takes color slot 0 (Cyan, <mov>). An adjacent move group
	// containing both a multiline if-statement and a single-line call keeps color slot 0
	// so the group shares one color.
	oldSrc := `package main

func process() {
	isolatedMove()
	stationaryA()
	stationaryB()
	if check() {
		doWork()
	}
	finish()
}
`
	newSrc := `package main

func process() {
	stationaryA()
	stationaryB()
	isolatedMove()
	if wrapper() {
		if check() {
			doWork()
		}
		finish()
	}
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func process() {
	<mov>isolatedMove()</mov>
	stationaryA()
	stationaryB()
	<mov>if check() {</mov>
<mov>		doWork()</mov>
<mov>	}</mov>
	<mov>finish()</mov>
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func process() {
	stationaryA()
	stationaryB()
	<mov>isolatedMove()</mov>
	<ins>if wrapper() {</ins>
		<mov>if check() {</mov>
<mov>			doWork()</mov>
<mov>		}</mov>
		<mov>finish()</mov>
	<ins>}</ins>
}
`)
}

func TestPipeline_MultilineStatementInsertCarveout_RustMacro(t *testing.T) {
	// Companion for TestBuildHighlightSpans_MultilineStatementInsertCarveout_FullEngine (Rust macro):
	// Multiline macro invocation preserves stationary string literal without delete/insert bleeding.
	oldSrc := `fn set_terminal_title_to(new_terminal_title: String) {
    let osc_command = "\x1b]0;";
    let osc_end = "\x07";
    let safe_title = bat::sanitize(&new_terminal_title);
    write!(io::stdout(), "{osc_command}{safe_title}{osc_end}").unwrap();
    io::stdout().flush().unwrap();
}
`
	newSrc := `fn set_terminal_title_to(new_terminal_title: String) -> Result<()> {
    let osc_command = "\x1b]0;";
    let osc_end = "\x07";
    let safe_title = bat::sanitize(&new_terminal_title);
    write!(
        io::stdout(),
        "{osc_command}{safe_title}{osc_end}"
    )?;
    io::stdout().flush()?;
    Ok(())
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn set_terminal_title_to(new_terminal_title: String) {
    let osc_command = "\x1b]0;";
    let osc_end = "\x07";
    let safe_title = bat::sanitize(&new_terminal_title);
    write!(io::stdout(), "{osc_command}{safe_title}{osc_end}")<del>.unwrap()</del>;
    <del>io::stdout().flush().unwrap();</del>
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn set_terminal_title_to(new_terminal_title: String) <ins>-> Result<()></ins> {
    let osc_command = "\x1b]0;";
    let osc_end = "\x07";
    let safe_title = bat::sanitize(&new_terminal_title);
    write!(
        io::stdout(),
        "{osc_command}{safe_title}{osc_end}"
    )<ins>?;</ins>
    <ins>io::stdout().flush()?;</ins>
    <ins>Ok(())</ins>
}
`)
}

func TestPipeline_MultilineStatementInsertCarveout_GoCall(t *testing.T) {
	// Companion for TestBuildHighlightSpans_MultilineStatementInsertCarveout_FullEngine (Go call):
	// Multiline call deletion does not bleed delete over stationary arguments.
	oldSrc := `package main

func bar() {
	foo(
		"arg1",
		"arg2",
	)
}
`
	newSrc := `package main

func bar() {
	result := foo(
		"arg1",
		"arg2",
	)
	_ = result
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

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func bar() {
	foo(
		"arg1",
		"arg2",
	)
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func bar() {
	<ins>result :=</ins> foo(
		"arg1",
		"arg2",
	)
	<ins>_ = result</ins>
}
`)
}

func TestPipeline_MultilineStatementInsertCarveout_RustMatch(t *testing.T) {
	// Companion for TestBuildHighlightSpans_MultilineStatementInsertCarveout_FullEngine (Rust match):
	// Let declaration wrapping match expression does not bleed insert over stationary match arms.
	oldSrc := `fn main() {
    match shell.as_str() {
        "bash" => println!("{}", completions::BASH_COMPLETION),
        _ => unreachable!("No completion for shell '{shell}' available."),
    }
}
`
	newSrc := `fn main() {
    let completion = match shell.as_str() {
        "bash" => completions::BASH_COMPLETION,
        _ => unreachable!("No completion for shell '{shell}' available."),
    };
    writeln!(io::stdout(), "{completion}")?;
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn main() {
    match shell.as_str() {
        "bash" => <del>println!("{}", completions::BASH_COMPLETION),</del>
        _ => unreachable!("No completion for shell '{shell}' available."),
    }
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn main() {
    <ins>let completion =</ins> match shell.as_str() {
        "bash" => <ins>completions::BASH_COMPLETION,</ins>
        _ => unreachable!("No completion for shell '{shell}' available."),
    }<ins>;</ins>
    <ins>writeln!(io::stdout(), "{completion}")?;</ins>
}
`)
}

func TestPipeline_MultilineStatementInsertCarveout_CInitializer(t *testing.T) {
	// Companion for TestBuildHighlightSpans_MultilineStatementInsertCarveout_FullEngine (C initializer):
	// Initializer list carving out stationary child item without engulfing it in insert highlights.
	oldSrc := `void foo() {
    int item = 10;
    int a = item;
}
`
	newSrc := `void foo() {
    int item = 10;
    int a[] = { item };
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.c", "new.c", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `void foo() {
    int item = 10;
    int a = item;
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `void foo() {
    int item = 10;
    int a[] = <ins>{</ins> item <ins>}</ins>;
}
`)
}

func TestPipeline_MultilineStatementInsertCarveout_JavaArrayInitializer(t *testing.T) {
	// Companion for TestBuildHighlightSpans_MultilineStatementInsertCarveout_FullEngine (Java initializer):
	// Array initializer carving out stationary child item without engulfing it in insert highlights.
	oldSrc := `class Test {
    void run() {
        int item = 10;
        int a = item;
    }
}
`
	newSrc := `class Test {
    void run() {
        int item = 10;
        int[] a = { item };
    }
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "Test.java", "Test.java", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `class Test {
    void run() {
        int item = 10;
        int a = item;
    }
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `class Test {
    void run() {
        int item = 10;
        int<ins>[]</ins> a = <ins>{</ins> item <ins>}</ins>;
    }
}
`)
}

func TestPipeline_Tier2StationaryStatements_Alignment(t *testing.T) {
	// Companion for TestAlignLines_Tier2StationaryStatements_FullEngine:
	// var buf bytes.Buffer must be aligned as Tier 1 unchanged anchor and not displaced by moved if-block.
	oldSrc := `package streamdiff

import (
	"bytes"
	"context"
)

func processStreamJob(ctx context.Context, job *diffJob, cfg StreamConfig) {
	if err := ctx.Err(); err != nil {
		job.err = err
		return
	}

	var buf bytes.Buffer
	if bytes.Equal(job.srcBytes, job.dstBytes) && cfg.Format != "json" {
		job.out = buf.Bytes()
		return
	}

	dr, err := pipeline.Run(job.srcBytes, job.dstBytes, job.hunk.oldPath, job.hunk.newPath, cfg.DiffOpts)
	if err != nil || dr == nil {
		_ = dumpLines(&buf, job.hunk.lines)
		job.out = buf.Bytes()
		return
	}
}
`
	newSrc := `package streamdiff

import (
	"bytes"
	"context"
)

func processStreamJob(ctx context.Context, job *diffJob, cfg StreamConfig) {
	if err := ctx.Err(); err != nil {
		job.err = err
		return
	}

	if bytes.Equal(job.srcBytes, job.dstBytes) && cfg.Format != "json" {
		return
	}

	var buf bytes.Buffer

	dr, err := pipeline.Run(job.srcBytes, job.dstBytes, job.hunk.oldPath, job.hunk.newPath, cfg.DiffOpts)
	if err != nil || dr == nil {
		_ = dumpLines(&buf, job.hunk.lines)
		job.out = buf.Bytes()
		return
	}
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "stream_old.go", "stream_new.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testPairs := make([]testutil.LineAlignmentPair, len(res.Envelope.LineAlignment))
	for i, p := range res.Envelope.LineAlignment {
		testPairs[i] = testutil.LineAlignmentPair{
			LeftLine:  p.LeftLine,
			RightLine: p.RightLine,
		}
	}
	testutil.AssertLinesAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("var buf bytes.Buffer"),
		testutil.Line("var buf bytes.Buffer"),
	)
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("var buf bytes.Buffer"),
		testutil.Line("if bytes.Equal(job.srcBytes, job.dstBytes) && cfg.Format != \"json\" {"),
	)
}

func TestPipeline_UnmappedBlocks_StackedCleanly_Alignment(t *testing.T) {
	// Replaced functions should render as clean stacked blocks without interleaved braces or returns.
	oldSrc := `package main

func DeletedWorker(id int) error {
	if id < 0 {
		return nil
	}
	cleanup()
	return nil
}

func SurvivingHelper() string {
	return "ok"
}
`
	newSrc := `package main

func InsertedWorker(name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	execute()
	return true, nil
}

func SurvivingHelper() string {
	return "ok"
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

	testPairs := make([]testutil.LineAlignmentPair, len(res.Envelope.LineAlignment))
	for i, p := range res.Envelope.LineAlignment {
		testPairs[i] = testutil.LineAlignmentPair{
			LeftLine:  p.LeftLine,
			RightLine: p.RightLine,
		}
	}

	testutil.AssertLinesAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("func SurvivingHelper() string {"),
		testutil.Line("func SurvivingHelper() string {"),
	)

	// Closing braces shouldn't match across unrelated functions.
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Nth("}", 2),
		testutil.Nth("}", 2),
	)

	// Return statements shouldn't match across unrelated functions.
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Nth("return nil", 2),
		testutil.Line("return true, nil"),
	)
}

func TestPipeline_UnmappedBlocks_StackedCleanly_Python(t *testing.T) {
	oldSrc := `def old_worker(x):
    if x < 0:
        return None
    cleanup()
    return None

def surviving_helper():
    return "ok"
`
	newSrc := `def new_worker(name):
    if name == "":
        return False
    execute()
    return True

def surviving_helper():
    return "ok"
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.py", "new.py", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testPairs := make([]testutil.LineAlignmentPair, len(res.Envelope.LineAlignment))
	for i, p := range res.Envelope.LineAlignment {
		testPairs[i] = testutil.LineAlignmentPair{
			LeftLine:  p.LeftLine,
			RightLine: p.RightLine,
		}
	}

	testutil.AssertLinesAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("def surviving_helper():"),
		testutil.Line("def surviving_helper():"),
	)
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("    if x < 0:"),
		testutil.Line("    if name == \"\":"),
	)
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Nth("    return None", 2),
		testutil.Line("    return True"),
	)
}

func TestPipeline_UnmappedBlocks_StackedCleanly_Rust(t *testing.T) {
	oldSrc := `fn old_worker(id: i32) -> Result<(), ()> {
    if id < 0 {
        return Ok(());
    }
    cleanup();
    Ok(())
}

fn surviving_helper() -> &'static str {
    "ok"
}
`
	newSrc := `fn new_worker(name: &str) -> Result<bool, ()> {
    if name.is_empty() {
        return Ok(false);
    }
    execute();
    Ok(true)
}

fn surviving_helper() -> &'static str {
    "ok"
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testPairs := make([]testutil.LineAlignmentPair, len(res.Envelope.LineAlignment))
	for i, p := range res.Envelope.LineAlignment {
		testPairs[i] = testutil.LineAlignmentPair{
			LeftLine:  p.LeftLine,
			RightLine: p.RightLine,
		}
	}

	testutil.AssertLinesAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("fn surviving_helper() -> &'static str {"),
		testutil.Line("fn surviving_helper() -> &'static str {"),
	)
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Nth("}", 2),
		testutil.Nth("}", 2),
	)
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("    Ok(())"),
		testutil.Line("    Ok(true)"),
	)
}

func TestPipeline_AttachedCommentAnchorBonding_Alignment(t *testing.T) {
	// Inserted comments attached to surviving statements should stay bonded directly above them.
	oldSrc := `package main

func OldTask() {
	// Old task comment above deleted work
	oldWork()
}

func Process() error {
	return doAction()
}
`
	newSrc := `package main

func Process() error {
	// Execute the primary process action
	return doAction()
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

	testPairs := make([]testutil.LineAlignmentPair, len(res.Envelope.LineAlignment))
	for i, p := range res.Envelope.LineAlignment {
		testPairs[i] = testutil.LineAlignmentPair{
			LeftLine:  p.LeftLine,
			RightLine: p.RightLine,
		}
	}

	testutil.AssertLinesAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("func Process() error {"),
		testutil.Line("func Process() error {"),
	)
	testutil.AssertLinesAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("return doAction()"),
		testutil.Line("return doAction()"),
	)

	// Don't align newly inserted comments with deleted comments from old tasks.
	testutil.AssertLinesNotAligned(t, oldSrc, newSrc, testPairs,
		testutil.Line("// Old task comment above deleted work"),
		testutil.Line("// Execute the primary process action"),
	)
}

func TestPipeline_AssignMoveColors_DivergingMoves(t *testing.T) {
	// Companion for TestAssignMoveColors_FullEngine:
	// Diverging moves from nearby source get distinct colors (<mov> vs <mov1>).
	oldSrc := `package main

func process() {
	moveA()
	moveB()
	keep1()
	keep2()
	keep3()
	keep4()
}
`
	newSrc := `package main

func process() {
	keep1()
	if cond1 {
		moveA()
	}
	keep2()
	keep3()
	keep4()
	if cond2 {
		moveB()
	}
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func process() {
	<mov>moveA()</mov>
	<mov1>moveB()</mov1>
	keep1()
	keep2()
	keep3()
	keep4()
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func process() {
	keep1()
	<ins>if cond1 {</ins>
		<mov>moveA()</mov>
	<ins>}</ins>
	keep2()
	keep3()
	keep4()
	<ins>if cond2 {</ins>
		<mov1>moveB()</mov1>
	<ins>}</ins>
}
`)
}

func TestPipeline_AdjustRangeForContainer_ZigElseClause(t *testing.T) {
	// Companion for TestAdjustRangeForContainer_FullEngine:
	// Verify else_clause clamps to the prologue keyword rather than spanning the entire block.
	oldSrc := `fn f() void {
    a();
    b();
    c();
}
`
	newSrc := `fn f() void {
    if (cond) {
        x();
    } else {
        a();
        b();
        c();
    }
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.zig", "test.zig", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn f() void {
    <mov>a();</mov>
    <mov>b();</mov>
    <mov>c();</mov>
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn f() void {
    <ins>if (cond) {</ins>
<ins>        x();</ins>
<ins>    } else {</ins>
        <mov>a();</mov>
        <mov>b();</mov>
        <mov>c();</mov>
    <ins>}</ins>
}
`)
}

func TestPipeline_GoImplicitLengthArrayWrapperTrimming(t *testing.T) {
	src := []byte("package main\n\nvar x = []string{}\n")
	dst := []byte("package main\n\nvar x = [...]string{}\n")

	res, err := Run(src, dst, "a.go", "b.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Changing []string to [...]string should only diff the brackets and dots,
	// leaving the inner type "string" untouched as unchanged context.
	testutil.AssertTagged(t, string(src), toTestSpans(res.Envelope.LeftHighlights), `package main

var x = <del>[]</del>string{}
`)
	testutil.AssertTagged(t, string(dst), toTestSpans(res.Envelope.RightHighlights), `package main

var x = <ins>[...]</ins>string{}
`)
}

func TestPipeline_MultilineCallDeletionCarveout_C(t *testing.T) {
	oldSrc := `void test() {
    foo(
        "arg1",
        "arg2"
    );
}
`
	newSrc := `void test() {
    int res = foo(
        "arg1",
        "arg2"
    );
    return;
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.c", "new.c", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `void test() {
    foo(
        "arg1",
        "arg2"
    )<del>;</del>
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `void test() {
    <ins>int res = foo(</ins>
<ins>        "arg1",</ins>
<ins>        "arg2"</ins>
<ins>    );</ins>
    <ins>return;</ins>
}
`)
}

func TestPipeline_MultilineCallDeletionCarveout_Java(t *testing.T) {
	oldSrc := `class Test {
    void run() {
        foo(
            "arg1",
            "arg2"
        );
    }
}
`
	newSrc := `class Test {
    void run() {
        int res = foo(
            "arg1",
            "arg2"
        );
        return;
    }
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "Test.java", "Test.java", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `class Test {
    void run() {
        foo(
            "arg1",
            "arg2"
        )<del>;</del>
    }
}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `class Test {
    void run() {
        <ins>int res = foo(</ins>
<ins>            "arg1",</ins>
<ins>            "arg2"</ins>
<ins>        );</ins>
        <ins>return;</ins>
    }
}
`)
}

func TestPipeline_ContainerDelimiterMoveParity(t *testing.T) {
	oldSrc := `package main

func Process(condition bool) error {
	if condition {
		step1 := validate()
		step2 := transform(step1)
		step3 := persist(step2)
		notify(step3)
		logAudit(step3)
		return nil
	}
	return nil
}
`
	newSrc := `package main

func Process(condition bool) error {
	if condition {
		return handleCondition()
	}
	return nil
}

func handleCondition() error {
	step1 := validate()
	step2 := transform(step1)
	step3 := persist(step2)
	notify(step3)
	logAudit(step3)
	return nil
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func Process(condition bool) error {
	<del>if condition</del> <mov>{</mov>
<mov>		step1 := validate()</mov>
<mov>		step2 := transform(step1)</mov>
<mov>		step3 := persist(step2)</mov>
<mov>		notify(step3)</mov>
<mov>		logAudit(step3)</mov>
<mov>		return nil</mov>
<mov>	}</mov>
	return nil
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func Process(condition bool) error {
	<ins>if condition {</ins>
<ins>		return handleCondition()</ins>
<ins>	}</ins>
	return nil
}

<ins>func handleCondition() error</ins> <mov>{</mov>
<mov>	step1 := validate()</mov>
<mov>	step2 := transform(step1)</mov>
<mov>	step3 := persist(step2)</mov>
<mov>	notify(step3)</mov>
<mov>	logAudit(step3)</mov>
<mov>	return nil</mov>
<mov>}</mov>
`)
}

func TestPipeline_AssignMoveColors_ExtractedBlockColorContrast(t *testing.T) {
	oldSrc := `fn try_pager(pager: Option<String>) -> Result<()> {
    let pagerflags = ["--RAW-CONTROL-CHARS"];
    match pagerflags.split_first() {
        Some((_, _)) => {
            let mut process = Command::new("less");
            process.arg("-R");
            process.arg("-F");
            process.arg("-X");
            process.arg("-K");
            process.arg("-i");
            process.env("LESSCHARSET", "UTF-8");
            process.env("LESSHISTFILE", "/dev/null");
            Ok(process)
        }
        None => Ok(Command::new("cat")),
    };
    process.wait()
}
`
	newSrc := `fn try_pager(pager: Option<String>) -> Result<()> {
    let pagerflags = ["--RAW-CONTROL-CHARS"];
    Ok(match pagerflags.split_first() {
        Some((_, _)) => {
            _make_process_from_less_path()
        }
        None => Command::new("cat"),
    });
    process.wait()
}

fn _make_process_from_less_path() -> Command {
    let mut process = Command::new("less");
    process.arg("-R");
    process.arg("-F");
    process.arg("-X");
    process.arg("-K");
    process.arg("-i");
    process.env("LESSCHARSET", "UTF-8");
    process.env("LESSHISTFILE", "/dev/null");
    process
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn try_pager(pager: Option<String>) -> Result<()> {
    let pagerflags = ["--RAW-CONTROL-CHARS"];
    <mov>match pagerflags.split_first() {</mov>
        <mov>Some((_, _)) =></mov> <mov1>{</mov1>
<mov1>            let mut process = Command::new("less");</mov1>
<mov1>            process.arg("-R");</mov1>
<mov1>            process.arg("-F");</mov1>
<mov1>            process.arg("-X");</mov1>
<mov1>            process.arg("-K");</mov1>
<mov1>            process.arg("-i");</mov1>
<mov1>            process.env("LESSCHARSET", "UTF-8");</mov1>
<mov1>            process.env("LESSHISTFILE", "/dev/null");</mov1>
<mov1>            </mov1><del>Ok(process)</del>
<mov1>        }</mov1>
        <mov>None => </mov><del>Ok(</del><mov>Command::new("cat")</mov><del>)</del><mov>,</mov>
    <mov>}</mov><del>;</del>
    process.wait()
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn try_pager(pager: Option<String>) -> Result<()> {
    let pagerflags = ["--RAW-CONTROL-CHARS"];
    <ins>Ok(</ins><mov>match pagerflags.split_first() {</mov>
        <mov>Some((_, _)) =></mov> <ins>{</ins>
<ins>            _make_process_from_less_path()</ins>
<ins>        }</ins>
        <mov>None => Command::new("cat"),</mov>
    <mov>}</mov><ins>)</ins>;
    process.wait()
}

<ins>fn _make_process_from_less_path() -> Command</ins> <mov1>{</mov1>
<mov1>    let mut process = Command::new("less");</mov1>
<mov1>    process.arg("-R");</mov1>
<mov1>    process.arg("-F");</mov1>
<mov1>    process.arg("-X");</mov1>
<mov1>    process.arg("-K");</mov1>
<mov1>    process.arg("-i");</mov1>
<mov1>    process.env("LESSCHARSET", "UTF-8");</mov1>
<mov1>    process.env("LESSHISTFILE", "/dev/null");</mov1>
    <ins>process</ins>
<mov1>}</mov1>
`)
}

func TestPipeline_AssignMoveColors_IncomingMoveIntoMovedBlock(t *testing.T) {
	// Companion for TestAssignMoveColors_FullEngine:
	// An external statement moving into a moved container block contrasts with the container (<mov1> vs <mov>).
	oldSrc := `package main

func matchLoop(scored []pair, m *mapping) {
	for len(scored) > 0 {
		sp := scored[0]
		pair := sp.pair
		scored = scored[1:]
		t1, t2 := pair[0], pair[1]

		if m.Has(t1) || m.HasDst(t2) {
			continue
		}
		if hasConflict(t1, t2) {
			continue
		}
		addPair(t1, t2, m)
	}
}
`
	newSrc := `package main

func matchLoop(scored []pair, m *mapping) {
	for len(scored) > 0 {
		if m.Has(scored[0].pair[0]) || m.HasDst(scored[0].pair[1]) {
			scored = scored[1:]
			continue
		}
		sp := selectPair(scored, m)
		pair := sp.pair
		t1, t2 := pair[0], pair[1]

		if hasConflict(t1, t2) {
			continue
		}
		addPair(t1, t2, m)
	}
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func matchLoop(scored []pair, m *mapping) {
	for len(scored) > 0 {
		sp := <del>scored[0]</del>
		pair := sp.pair
		<mov1>scored = scored[1:]</mov1>
		t1, t2 := pair[0], pair[1]

		<mov>if m.Has(</mov><del>t1</del><mov>) || m.HasDst(</mov><del>t2</del><mov>) {</mov>
			<mov>continue</mov>
		<mov>}</mov>
		if hasConflict(t1, t2) {
			continue
		}
		addPair(t1, t2, m)
	}
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func matchLoop(scored []pair, m *mapping) {
	for len(scored) > 0 {
		<mov>if m.Has(</mov><ins>scored[0].pair[0]</ins><mov>) || m.HasDst(</mov><ins>scored[0].pair[1]</ins><mov>) {</mov>
			<mov1>scored = scored[1:]</mov1>
			<mov>continue</mov>
		<mov>}</mov>
		sp := <ins>selectPair(scored, m)</ins>
		pair := sp.pair
		t1, t2 := pair[0], pair[1]

		if hasConflict(t1, t2) {
			continue
		}
		addPair(t1, t2, m)
	}
}
`)
}

func buildPipelineBadges(res *DiffResult, contextLines int, lang string) renderutil.MoveBadges {
	srcLines := strings.Split(string(res.SrcBytes), "\n")
	dstLines := strings.Split(string(res.DstBytes), "\n")
	srcOffsets := serialize.BuildLineIndex(res.SrcBytes)
	dstOffsets := serialize.BuildLineIndex(res.DstBytes)

	leftSpansByLine := make(map[int][]serialize.HighlightSpan)
	for _, s := range res.Envelope.LeftHighlights {
		leftSpansByLine[s.Line] = append(leftSpansByLine[s.Line], s)
	}
	rightSpansByLine := make(map[int][]serialize.HighlightSpan)
	for _, s := range res.Envelope.RightHighlights {
		rightSpansByLine[s.Line] = append(rightSpansByLine[s.Line], s)
	}

	isPairChanged := make([]bool, len(res.Envelope.LineAlignment))
	for i, pair := range res.Envelope.LineAlignment {
		var srcText, dstText string
		if pair.LeftLine >= 0 && pair.LeftLine < len(srcLines) {
			srcText = srcLines[pair.LeftLine]
		}
		if pair.RightLine >= 0 && pair.RightLine < len(dstLines) {
			dstText = dstLines[pair.RightLine]
		}
		var leftSpans, rightSpans []serialize.HighlightSpan
		if pair.LeftLine >= 0 {
			leftSpans = leftSpansByLine[pair.LeftLine]
		}
		if pair.RightLine >= 0 {
			rightSpans = rightSpansByLine[pair.RightLine]
		}
		if renderutil.IsPairChanged(pair, leftSpans, rightSpans, srcText, dstText, false, false, false) {
			isPairChanged[i] = true
		}
	}
	changeIntervals := renderutil.BuildChangeIntervals(isPairChanged)
	hunks := renderutil.MergeHunks(changeIntervals, len(res.Envelope.LineAlignment), contextLines)

	r := rules.Get(lang)
	return renderutil.BuildMoveBadges(res.Envelope.Actions, hunks, res.Envelope.LineAlignment, srcOffsets, dstOffsets, srcLines, dstLines, r)
}

func TestPipeline_MoveBadges_DeclarationMove_Go(t *testing.T) {
	// Companion for TestBuildMoveBadges_DeclarationMove:
	// A function declaration moves past stationary functions.
	// Separated by distant unchanged functions so source and destination hunks
	// are distinct (> 15 alignment lines apart), emitting directional line badges
	// with color index 0, and the moved function is highlighted as <mov>.
	oldSrc := `package main

func MovedFunc() {
	println("moved")
}

func Pad01() {}
func Pad02() {}
func Pad03() {}
func Pad04() {}
func Pad05() {}
func Pad06() {}
func Pad07() {}
func Pad08() {}
func Pad09() {}
func Pad10() {}
func Pad11() {}
func Pad12() {}
func Pad13() {}
func Pad14() {}
func Pad15() {}
func Pad16() {}
func Pad17() {}
func Pad18() {}
func Pad19() {}
func Pad20() {}
`
	newSrc := `package main

func Pad01() {}
func Pad02() {}
func Pad03() {}
func Pad04() {}
func Pad05() {}
func Pad06() {}
func Pad07() {}
func Pad08() {}
func Pad09() {}
func Pad10() {}
func Pad11() {}
func Pad12() {}
func Pad13() {}
func Pad14() {}
func Pad15() {}
func Pad16() {}
func Pad17() {}
func Pad18() {}
func Pad19() {}
func Pad20() {}

func MovedFunc() {
	println("moved")
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

<mov>func MovedFunc() {</mov>
<mov>	println("moved")</mov>
<mov>}</mov>

func Pad01() {}
func Pad02() {}
func Pad03() {}
func Pad04() {}
func Pad05() {}
func Pad06() {}
func Pad07() {}
func Pad08() {}
func Pad09() {}
func Pad10() {}
func Pad11() {}
func Pad12() {}
func Pad13() {}
func Pad14() {}
func Pad15() {}
func Pad16() {}
func Pad17() {}
func Pad18() {}
func Pad19() {}
func Pad20() {}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func Pad01() {}
func Pad02() {}
func Pad03() {}
func Pad04() {}
func Pad05() {}
func Pad06() {}
func Pad07() {}
func Pad08() {}
func Pad09() {}
func Pad10() {}
func Pad11() {}
func Pad12() {}
func Pad13() {}
func Pad14() {}
func Pad15() {}
func Pad16() {}
func Pad17() {}
func Pad18() {}
func Pad19() {}
func Pad20() {}

<mov>func MovedFunc() {</mov>
<mov>	println("moved")</mov>
<mov>}</mov>
`)

	badges := buildPipelineBadges(res, 3, "go")

	badgeSrc, hasSrc := badges.SrcLineBadges[2]
	if !hasSrc || !strings.Contains(badgeSrc, "→ L24") {
		t.Errorf("expected SrcLineBadges[2] to contain '→ L24', got %q", badgeSrc)
	}
	if color := badges.SrcLineBadgeColors[2]; color != 0 {
		t.Errorf("expected SrcLineBadgeColors[2] to be 0 (Cyan), got %d", color)
	}

	badgeDst, hasDst := badges.DstLineBadges[23]
	if !hasDst || !strings.Contains(badgeDst, "↳ L3") {
		t.Errorf("expected DstLineBadges[23] to contain '↳ L3', got %q", badgeDst)
	}
	if color := badges.DstLineBadgeColors[23]; color != 0 {
		t.Errorf("expected DstLineBadgeColors[23] to be 0 (Cyan), got %d", color)
	}
}

func TestPipeline_MoveBadges_SingleLineStatementMove_Go(t *testing.T) {
	// Companion for TestBuildMoveBadges_SingleLineStatementMove:
	// A single-line assignment is relocated past stationary statements and distant lines.
	oldSrc := `package main

func Foo() {
	if true {
		absorbed := false
	}
}
`
	newSrc := `package main

func Foo() {
	absorbed := false
	println("1")
	println("2")
	println("3")
	println("4")
	println("5")
	println("6")
	println("7")
	println("8")
	println("9")
	println("10")
	println("11")
	println("12")
	println("13")
	println("14")
	println("15")
	println("16")
	if true {
	}
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func Foo() {
	if true {
		<mov>absorbed := false</mov>
	}
}
`)

	badges := buildPipelineBadges(res, 3, "go")

	badgeSrc, hasSrc := badges.SrcLineBadges[4]
	if !hasSrc || !strings.Contains(badgeSrc, "→ L4") {
		t.Errorf("expected SrcLineBadges[4] to contain '→ L4', got %q", badgeSrc)
	}
	badgeDst, hasDst := badges.DstLineBadges[3]
	if !hasDst || !strings.Contains(badgeDst, "↳ L5") {
		t.Errorf("expected DstLineBadges[3] to contain '↳ L5', got %q", badgeDst)
	}
}

func TestPipeline_MoveBadges_HierarchicalSuppression_Rust(t *testing.T) {
	// Companion for TestBuildMoveBadges_HierarchicalSuppression:
	// When an enclosing declaration (impl block) moves past distant stationary functions,
	// only the outer impl block gets badged; inner methods must have their badges suppressed.
	oldSrc := `struct Service;

impl Service {
    fn handle_request(&self) {
        println!("handling");
    }
}

fn pad01() {}
fn pad02() {}
fn pad03() {}
fn pad04() {}
fn pad05() {}
fn pad06() {}
fn pad07() {}
fn pad08() {}
fn pad09() {}
fn pad10() {}
fn pad11() {}
fn pad12() {}
fn pad13() {}
fn pad14() {}
fn pad15() {}
fn pad16() {}
fn pad17() {}
fn pad18() {}
fn pad19() {}
fn pad20() {}
`
	newSrc := `struct Service;

fn pad01() {}
fn pad02() {}
fn pad03() {}
fn pad04() {}
fn pad05() {}
fn pad06() {}
fn pad07() {}
fn pad08() {}
fn pad09() {}
fn pad10() {}
fn pad11() {}
fn pad12() {}
fn pad13() {}
fn pad14() {}
fn pad15() {}
fn pad16() {}
fn pad17() {}
fn pad18() {}
fn pad19() {}
fn pad20() {}

impl Service {
    fn handle_request(&self) {
        println!("handling");
    }
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `struct Service;

<mov>impl Service {</mov>
<mov>    fn handle_request(&self) {</mov>
<mov>        println!("handling");</mov>
<mov>    }</mov>
<mov>}</mov>

fn pad01() {}
fn pad02() {}
fn pad03() {}
fn pad04() {}
fn pad05() {}
fn pad06() {}
fn pad07() {}
fn pad08() {}
fn pad09() {}
fn pad10() {}
fn pad11() {}
fn pad12() {}
fn pad13() {}
fn pad14() {}
fn pad15() {}
fn pad16() {}
fn pad17() {}
fn pad18() {}
fn pad19() {}
fn pad20() {}
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `struct Service;

fn pad01() {}
fn pad02() {}
fn pad03() {}
fn pad04() {}
fn pad05() {}
fn pad06() {}
fn pad07() {}
fn pad08() {}
fn pad09() {}
fn pad10() {}
fn pad11() {}
fn pad12() {}
fn pad13() {}
fn pad14() {}
fn pad15() {}
fn pad16() {}
fn pad17() {}
fn pad18() {}
fn pad19() {}
fn pad20() {}

<mov>impl Service {</mov>
<mov>    fn handle_request(&self) {</mov>
<mov>        println!("handling");</mov>
<mov>    }</mov>
<mov>}</mov>
`)

	badges := buildPipelineBadges(res, 3, "rust")

	// Outer impl block at source line 2 gets badged pointing to destination line 24 (1-based)
	badgeSrc, hasSrc := badges.SrcLineBadges[2]
	if !hasSrc || !strings.Contains(badgeSrc, "→ L24") {
		t.Errorf("expected outer impl at SrcLineBadges[2] to contain '→ L24', got %q", badgeSrc)
	}

	// Inner method at source line 3 MUST NOT get a redundant badge
	if badgeChild, hasChild := badges.SrcLineBadges[3]; hasChild {
		t.Errorf("expected inner method at SrcLineBadges[3] to be suppressed, got %q", badgeChild)
	}
}

func TestPipeline_MoveBadges_AlignmentDistanceThreshold_Go(t *testing.T) {
	// Companion for TestBuildMoveBadges_AlignmentDistanceThreshold:
	// A small move within <= 15 lines of alignment distance in the same hunk is
	// visually clear in side-by-side alignment, so arrow badges are suppressed.
	oldSrc := `package main

func process() {
	if cond {
		doWork()
	}
	step1()
	step2()
}
`
	newSrc := `package main

func process() {
	step1()
	step2()
	if cond {
		doWork()
	}
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func process() {
	<mov>if cond {</mov>
<mov>		doWork()</mov>
<mov>	}</mov>
	step1()
	step2()
}
`)

	badges := buildPipelineBadges(res, 3, "go")

	// The move is within 5 lines in the same hunk, so badges are suppressed
	if badge, ok := badges.SrcLineBadges[3]; ok {
		t.Errorf("expected SrcLineBadges[3] to be suppressed due to alignment distance threshold, got %q", badge)
	}
	if badge, ok := badges.DstLineBadges[5]; ok {
		t.Errorf("expected DstLineBadges[5] to be suppressed due to alignment distance threshold, got %q", badge)
	}
}

func TestPipeline_MoveBadges_ColorSynchronization_TwoMoves_Python(t *testing.T) {
	// Companion for TestBuildMoveBadges_ColorSynchronization:
	// Two diverging moves across distant scopes receive distinct color indices (0: Cyan, 1: Magenta).
	// The directional badge colors must match the move span colors.
	oldSrc := `def process():
    move_a()
    move_b()
    keep01()
    keep02()
    keep03()
    keep04()
    keep05()
    keep06()
    keep07()
    keep08()
    keep09()
    keep10()
    keep11()
    keep12()
    keep13()
    keep14()
    keep15()
    keep16()
    keep17()
    keep18()
`
	newSrc := `def process():
    keep01()
    keep02()
    keep03()
    keep04()
    keep05()
    keep06()
    keep07()
    keep08()
    if cond1:
        move_a()
    keep09()
    keep10()
    keep11()
    keep12()
    keep13()
    keep14()
    keep15()
    keep16()
    keep17()
    keep18()
    if cond2:
        move_b()
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "test.py", "test.py", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `def process():
    <mov>move_a()</mov>
    <mov1>move_b()</mov1>
    keep01()
    keep02()
    keep03()
    keep04()
    keep05()
    keep06()
    keep07()
    keep08()
    keep09()
    keep10()
    keep11()
    keep12()
    keep13()
    keep14()
    keep15()
    keep16()
    keep17()
    keep18()
`)

	badges := buildPipelineBadges(res, 3, "python")

	// Check move 1 has color index 0 and badge color 0
	if color, ok := badges.SrcLineBadgeColors[1]; !ok || color != 0 {
		t.Errorf("expected SrcLineBadgeColors[1] to be color 0 (Cyan), got %d (has: %v)", color, ok)
	}

	// Check move 2 has color index 1 and badge color 1
	if color, ok := badges.SrcLineBadgeColors[2]; !ok || color != 1 {
		t.Errorf("expected SrcLineBadgeColors[2] to be color 1 (Magenta), got %d (has: %v)", color, ok)
	}
}

func TestPipeline_Cpp_WrappedLambdaCapture_Highlight(t *testing.T) {
	src := `static int identity(int value) { return value; }

static int choose(int value) {
    return identity([&] {
        if (value > 0) {
            int process = value * 2;
            process++;
            return identity(process);
        }
        return identity(0);
    }());
}
`
	dst := `static int identity(int value) { return value; }

static int makeProcess(int value) {
    int process = value * 2;
    process++;
    return process;
}

static int choose(int value) {
    return identity(identity([&] {
        if (value > 0) {
            return makeProcess(value);
        }
        return 0;
    }()));
}
`
	res, err := Run([]byte(src), []byte(dst), "test.cpp", "test.cpp", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights),
		`static int identity(int value) { return value; }

static int choose(int value) {
    return identity([&] {
        if (value > 0) {
            <mov>int process = value * 2;</mov>
            <mov>process++;</mov>
            return <upd>identity(process)</upd>;
        }
        return <del>identity(0);</del>
    }());
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights),
		`static int identity(int value) { return value; }

<ins>static int makeProcess(int value) {</ins>
    <mov>int process = value * 2;</mov>
    <mov>process++;</mov>
    <ins>return process;</ins>
<ins>}</ins>

static int choose(int value) {
    return identity(<ins>identity(</ins>[&] {
        if (value > 0) {
            return <upd>makeProcess(value)</upd>;
        }
        return <ins>0;</ins>
    }()));
}
`)
}

func TestPipeline_TypeScript_WrappedArrowClosure_Highlight(t *testing.T) {
	src := `function identity<T>(v: T): T { return v; }

function choose(value: number): number {
    return identity((() => {
        if (value > 0) {
            let process = value * 2;
            process++;
            return identity(process);
        }
        return identity(0);
    })());
}
`
	dst := `function identity<T>(v: T): T { return v; }

function makeProcess(value: number): number {
    let process = value * 2;
    process++;
    return process;
}

function choose(value: number): number {
    return identity(identity((() => {
        if (value > 0) {
            return makeProcess(value);
        }
        return 0;
    })()));
}
`

	res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights),
		`function identity<T>(v: T): T { return v; }

<ins>function makeProcess(value: number): number {</ins>
    <mov>let process = value * 2;</mov>
    <mov>process++;</mov>
    <ins>return process;</ins>
<ins>}</ins>

function choose(value: number): number {
    return identity(<ins>identity(</ins>(() => {
        if (value > 0) {
            return <upd>makeProcess(value)</upd>;
        }
        return <ins>0;</ins>
    })()));
}
`)
}

func TestPipeline_Rust_WrappedClosure_Highlight(t *testing.T) {
	src := `fn identity(value: i32) -> i32 { value }

fn choose(value: i32) -> i32 {
    identity((|| {
        if value > 0 {
            let mut process = value * 2;
            process += 1;
            return identity(process);
        }
        identity(0)
    })())
}
`
	dst := `fn identity(value: i32) -> i32 { value }

fn make_process(value: i32) -> i32 {
    let mut process = value * 2;
    process += 1;
    process
}

fn choose(value: i32) -> i32 {
    identity(identity((|| {
        if value > 0 {
            return make_process(value);
        }
        0
    })()))
}
`

	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights),
		`fn identity(value: i32) -> i32 { value }

<ins>fn make_process(value: i32) -> i32 {</ins>
    <mov>let mut process = value * 2;</mov>
    <mov>process += 1;</mov>
    <ins>process</ins>
<ins>}</ins>

fn choose(value: i32) -> i32 {
    identity(<ins>identity(</ins>(|| {
        if value > 0 {
            return <upd>make_process(value)</upd>;
        }
        <ins>0</ins>
    })()))
}
`)
}

func TestPipeline_BlankLineHeaderAndInsertedImport_Rust(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity.
	oldSrc := `// Emit per-line diff metadata as an OSC sequence.
// Gated on the OSC1717 environment variable.
// Unrecognized terminals skip it harmlessly.

use std::io::{self, Write};
use std::sync::OnceLock;

const SUPPORTED_VERSION: u32 = 1;
`
	newSrc := `// Emit per-line diff metadata as an OSC sequence.
// Gated on the OSC1717 environment variable.
// Unrecognized terminals skip it harmlessly.

use std::collections::VecDeque;
use std::io::{self, Write};
use std::sync::OnceLock;

const SUPPORTED_VERSION: u32 = 1;
`

	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `// Emit per-line diff metadata as an OSC sequence.
// Gated on the OSC1717 environment variable.
// Unrecognized terminals skip it harmlessly.

use std::io::{self, Write};
use std::sync::OnceLock;

const SUPPORTED_VERSION: u32 = 1;
`)

	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `// Emit per-line diff metadata as an OSC sequence.
// Gated on the OSC1717 environment variable.
// Unrecognized terminals skip it harmlessly.

<ins>use std::collections::VecDeque;</ins>
use std::io::{self, Write};
use std::sync::OnceLock;

const SUPPORTED_VERSION: u32 = 1;
`)
}

func TestPipeline_BodyCommentContinuity_Rust(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity.
	t.Run("InsertUnderComment", func(t *testing.T) {
		oldSrc := `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let x = compute(val);
    finalize(x)
}
`
		newSrc := `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let pre = validate(val);
    let x = compute(val);
    finalize(x)
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeActions:    true,
				IncludeHighlights: true,
				IncludeAlignment:  true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let x = compute(val);
    finalize(x)
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    <ins>let pre = validate(val);</ins>
    let x = compute(val);
    finalize(x)
}
`)
	})

	t.Run("DeleteAttachedStmt", func(t *testing.T) {
		oldSrc := `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let dead = legacy(val);
    let y = finalize(val);
    y
}
`
		newSrc := `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let y = finalize(val);
    y
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeActions:    true,
				IncludeHighlights: true,
				IncludeAlignment:  true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    <del>let dead = legacy(val);</del>
    let y = finalize(val);
    y
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn process(val: i32) -> i32 {
    // Prepare normalized values.
    let y = finalize(val);
    y
}
`)
	})
}

func TestPipeline_BodyCommentContinuity_Lua(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity.
	oldSrc := `local function run(rpc_sync)
  setup()

  -- now dp receive config from cp, so dp should be ready
  skip_rpc_sync("ok")
  finish()
end
`
	newSrc := `local function run(rpc_sync)
  setup()

  -- now dp receive config from cp, so dp should be ready
  local it_rpc = rpc_sync == "off"
  skip_rpc_sync("ok")
  finish()
end
`

	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.lua", "new.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `local function run(rpc_sync)
  setup()

  -- now dp receive config from cp, so dp should be ready
  <ins>local it_rpc = rpc_sync == "off"</ins>
  skip_rpc_sync("ok")
  finish()
end
`)
}

func TestPipeline_FloatingAndSiblingCommentGuards(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity.
	t.Run("FloatingCommentCrossingSibling", func(t *testing.T) {
		oldSrc := `fn process() {
    // Section A

    keep();
}
`
		newSrc := `fn process() {
    keep();

    // Section A
}
`
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeActions:    true,
				IncludeHighlights: true,
				IncludeAlignment:  true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn process() {
    <del>// Section A</del>

    keep();
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn process() {
    keep();

    <ins>// Section A</ins>
}
`)
	})

	t.Run("PrecedingDeletedSiblingDoesNotStealEditedComment", func(t *testing.T) {
		oldSrc := `package main

func main() {
	dead() // step
	x := 1 // step v1
	use(x)
}
`
		newSrc := `package main

func main() {
	x := 1 // step
	use(x)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func main() {
	<del>dead() // step</del>
	x := 1 // step <del>v1</del>
	use(x)
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func main() {
	x := 1 // step
	use(x)
}
`)
	})
}

func TestPipeline_StringLiteralWordDiff_FullEngine(t *testing.T) {
	t.Run("SingleLineTypoEdit", func(t *testing.T) {
		oldSrc := `package main

func greet() string {
	return "hello wrld from diffmantic"
}
`
		newSrc := `package main

func greet() string {
	return "hello world from diffmantic"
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func greet() string {
	return "hello <upd>wrld</upd> from diffmantic"
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func greet() string {
	return "hello <upd>world</upd> from diffmantic"
}
`)
	})

	t.Run("MultilineRawString_OneWordEdit_CollapsesContext", func(t *testing.T) {
		oldSrc := `package main

const query = ` + "`" + `SELECT id, name
FROM users
WHERE active = true
ORDER BY created_at` + "`" + `
`
		newSrc := `package main

const query = ` + "`" + `SELECT id, email
FROM users
WHERE active = true
ORDER BY created_at` + "`" + `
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

const query = `+"`"+`SELECT id, <upd>name</upd>
FROM users
WHERE active = true
ORDER BY created_at`+"`"+`
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

const query = `+"`"+`SELECT id, <upd>email</upd>
FROM users
WHERE active = true
ORDER BY created_at`+"`"+`
`)
	})

	t.Run("WhitespaceOnlyRawString_IsPairChanged_ShowStyleChangesFalse", func(t *testing.T) {
		oldSrc := "package main\nvar q = `\tSELECT`\n"
		newSrc := "package main\nvar q = `    SELECT`\n"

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

		leftByLine := make(map[int][]serialize.HighlightSpan)
		for _, sp := range res.Envelope.LeftHighlights {
			leftByLine[sp.Line] = append(leftByLine[sp.Line], sp)
		}
		rightByLine := make(map[int][]serialize.HighlightSpan)
		for _, sp := range res.Envelope.RightHighlights {
			rightByLine[sp.Line] = append(rightByLine[sp.Line], sp)
		}

		foundChanged := false
		for _, pair := range res.Envelope.LineAlignment {
			if pair.LeftLine == 1 && pair.RightLine == 1 {
				if !renderutil.IsPairChanged(pair, leftByLine[1], rightByLine[1], "var q = `\tSELECT`", "var q = `    SELECT`", false, false, false) {
					t.Fatalf("expected IsPairChanged=true for whitespace-only change inside string literal even with showStyleChanges=false")
				}
				foundChanged = true
			}
		}
		if !foundChanged {
			t.Fatalf("expected alignment pair (1, 1)")
		}
	})

	t.Run("MovedAndUpdatedStringLiteral", func(t *testing.T) {
		oldSrc := `package main

func run() {
	if cond {
		step1()
		println("status ok")
		step2()
	}
	keep1()
	keep2()
	keep3()
	keep4()
	keep5()
}
`
		newSrc := `package main

func run() {
	keep1()
	keep2()
	keep3()
	keep4()
	keep5()
	if cond {
		step1()
		println("status error")
		step2()
	}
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

func run() {
	<mov>if cond {</mov>
<mov>		step1()</mov>
<mov>		println("status </mov><mUpd>ok</mUpd><mov>")</mov>
<mov>		step2()</mov>
<mov>	}</mov>
	keep1()
	keep2()
	keep3()
	keep4()
	keep5()
}
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

func run() {
	keep1()
	keep2()
	keep3()
	keep4()
	keep5()
	<mov>if cond {</mov>
<mov>		step1()</mov>
<mov>		println("status </mov><mUpd>error</mUpd><mov>")</mov>
<mov>		step2()</mov>
<mov>	}</mov>
}
`)
	})

	t.Run("ZigMultilineString_OneWordEdit", func(t *testing.T) {
		oldSrc := "const usage =\n    \\\\Usage: app [options]\n    \\\\  --help      Show help\n    \\\\  --version   Print version\n;\n"
		newSrc := "const usage =\n    \\\\Usage: app [options]\n    \\\\  --help      Display help\n    \\\\  --version   Print version\n;\n"
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.zig", "new.zig", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeActions:    true,
				IncludeHighlights: true,
				IncludeAlignment:  true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), "const usage =\n    \\\\Usage: app [options]\n    \\\\  --help      <upd>Show</upd> help\n    \\\\  --version   Print version\n;\n")
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), "const usage =\n    \\\\Usage: app [options]\n    \\\\  --help      <upd>Display</upd> help\n    \\\\  --version   Print version\n;\n")
	})
}

func TestPipeline_RootImportCommentContinuity_Go(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_RootImportCommentContinuity_Go_TrailingInlineDoesNotSteal.
	oldSrc := `package main

import (
	"fmt" // Helpers
)

func main() {
	_ = fmt.Println
}
`
	newSrc := `package main

import (
	"os" // Helpers
	"fmt"
)

func main() {
	_ = fmt.Println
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

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

import (
	"fmt" <del>// Helpers</del>
)

func main() {
	_ = fmt.Println
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

import (
	<ins>"os" // Helpers</ins>
	"fmt"
)

func main() {
	_ = fmt.Println
}
`)
}

func TestPipeline_RootStatementCommentContinuity_Python(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_RootStatementCommentContinuity_Python.
	t.Run("InsertUnderComment", func(t *testing.T) {
		oldSrc := `# Configuration
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`
		newSrc := `# Configuration
DEFAULT_PORT = 8080
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`

		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.py", "new.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeActions:    true,
				IncludeHighlights: true,
				IncludeAlignment:  true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `# Configuration
<ins>DEFAULT_PORT = 8080</ins>
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`)
	})

	t.Run("DeleteUnderComment", func(t *testing.T) {
		oldSrc := `# Configuration
DEFAULT_PORT = 8080
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`
		newSrc := `# Configuration
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`

		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.py", "new.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{
				IncludeActions:    true,
				IncludeHighlights: true,
				IncludeAlignment:  true,
			},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `# Configuration
<del>DEFAULT_PORT = 8080</del>
MAX_RETRIES = 3

def run():
    return MAX_RETRIES
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), newSrc)
	})
}

func TestPipeline_GroupedConstCommentContinuity_Go(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_GroupedConstCommentContinuity_Go.
	t.Run("InsertUnderComment", func(t *testing.T) {
		oldSrc := `package main

const (
	// Default settings
	Timeout  = 30
	MaxConns = 10
)
`
		newSrc := `package main

const (
	// Default settings
	Retries  = 3
	Timeout  = 30
	MaxConns = 10
)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

const (
	// Default settings
	<ins>Retries  = 3</ins>
	Timeout  = 30
	MaxConns = 10
)
`)
	})

	t.Run("DeleteUnderComment", func(t *testing.T) {
		oldSrc := `package main

const (
	// Default settings
	Retries  = 3
	Timeout  = 30
	MaxConns = 10
)
`
		newSrc := `package main

const (
	// Default settings
	Timeout  = 30
	MaxConns = 10
)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

const (
	// Default settings
	<del>Retries  = 3</del>
	Timeout  = 30
	MaxConns = 10
)
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), newSrc)
	})

	t.Run("BlankLineToggle", func(t *testing.T) {
		oldSrc := `package main

const (
	// Default settings

	Timeout = 30
)
`
		newSrc := `package main

const (
	// Default settings
	Timeout = 30
)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), newSrc)
	})

	t.Run("MovedAcrossSurvivingSpecStillHighlights", func(t *testing.T) {
		oldSrc := `package main

const (
	// Default settings
	Timeout  = 30
	MaxConns = 10
)
`
		newSrc := `package main

const (
	Timeout = 30
	// Default settings
	MaxConns = 10
)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

const (
	<del>// Default settings</del>
	Timeout  = 30
	MaxConns = 10
)
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

const (
	Timeout = 30
	<ins>// Default settings</ins>
	MaxConns = 10
)
`)
	})

	t.Run("SeparateConstBlocksStayIsolated", func(t *testing.T) {
		oldSrc := `package main

const (
	// Section A
	OldConst = 1
)

const (
	Keep = 2
)
`
		newSrc := `package main

const (
	// Section A
	Keep = 2
)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

<del>const (</del>
<del>	// Section A</del>
<del>	OldConst = 1</del>
<del>)</del>

const (
	Keep = 2
)
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

const (
	<ins>// Section A</ins>
	Keep = 2
)
`)
	})

	t.Run("TrailingInlineDoesNotSteal", func(t *testing.T) {
		oldSrc := `package main

const (
	Timeout = 30 // Default settings
)
`
		newSrc := `package main

const (
	Retries = 3 // Default settings
	Timeout = 30
)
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

		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package main

const (
	Timeout = 30 <del>// Default settings</del>
)
`)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package main

const (
	<ins>Retries = 3 // Default settings</ins>
	Timeout = 30
)
`)
	})
}

func TestPipeline_RustConstPlainCommentContinuity(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_RustConstItemPlainCommentContinuity.
	oldSrc := `// Timeout settings
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`
	newSrc := `// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `// Timeout settings
<ins>const DIAL_TIMEOUT: u64 = 2;</ins>
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;

fn get_read_timeout() -> u64 {
    READ_TIMEOUT
}
`)
}

func TestPipeline_RustConstAndStaticDocCommentsHighlight(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_RustConstAndStaticOuterDocCommentsHighlight.
	oldSrc := `/// Timeout settings
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`
	newSrc := `/// Timeout settings
const DIAL_TIMEOUT: u64 = 2;
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `<del>/// Timeout settings</del>
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `<ins>/// Timeout settings</ins>
<ins>const DIAL_TIMEOUT: u64 = 2;</ins>
const READ_TIMEOUT: u64 = 5;
const WRITE_TIMEOUT: u64 = 10;
`)
}

func TestPipeline_RustInnerDocCommentAdjacentContinuity(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_RustInnerDocCommentAdjacentContinuity.
	oldSrc := `//! Crate configuration
const MAX_RETRIES: usize = 3;
`
	newSrc := `//! Crate configuration
const DEFAULT_PORT: u16 = 8080;
const MAX_RETRIES: usize = 3;
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `//! Crate configuration
<ins>const DEFAULT_PORT: u16 = 8080;</ins>
const MAX_RETRIES: usize = 3;
`)
}

func TestPipeline_JavaFieldPlainCommentContinuity(t *testing.T) {
	// Companion for TestDiffCommentsBlankLineAndSiblingContinuity/FullEngine_JavaFieldAndConstantPlainCommentContinuity.
	oldSrc := `class Config {
    // Timeout settings
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`
	newSrc := `class Config {
    // Timeout settings
    static final int DIAL_TIMEOUT = 2;
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "Old.java", "New.java", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `class Config {
    // Timeout settings
    <ins>static final int DIAL_TIMEOUT = 2;</ins>
    static final int READ_TIMEOUT = 5;
    static final int WRITE_TIMEOUT = 10;
}
`)
}

func TestPipeline_LuaReplacedForLoopCommentContinuity(t *testing.T) {
	// Companion for TestDiffCommentsReplacedAndControlStructureContinuity/FullEngine_ReplacedForLoopWithAssignment_Lua.
	oldSrc := `local function add_function(fn)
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
`
	newSrc := `local function add_function(fn)
  if fn.has_arena then
    fn.receives_arena = true
  end
  -- opts and every parameter following it are optional
  fn.opts_idx = c_grammar.opts_index(fn.parameters)
  if fn.opts_idx then
    return fn.opts_idx
  end
end
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "old.lua", "new.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `local function add_function(fn)
  if fn.has_arena then
    fn.receives_arena = true
  end
  -- opts and every parameter following it are optional
  <del>for k = 1, #fn.parameters do</del>
    <del>if fn.parameters[k][2] == 'opts' then</del>
<del>      </del><mov>fn.opts_idx = </mov><del>k</del>
<del>      break</del>
<del>    end</del>
<del>  end</del>
  if fn.opts_idx then
    return fn.opts_idx
  end
end
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `local function add_function(fn)
  if fn.has_arena then
    fn.receives_arena = true
  end
  -- opts and every parameter following it are optional
  <mov>fn.opts_idx = </mov><ins>c_grammar.opts_index(fn.parameters)</ins>
  if fn.opts_idx then
    return fn.opts_idx
  end
end
`)
}

func TestGoClosureParameterDeclaration_AssertTagged(t *testing.T) {
	oldSrc := `package engine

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
`
	newSrc := `package engine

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
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "owner.go", "owner.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package engine

func hasForeignHeaderOwner(t1, c *ASTNode, partnerMap map[*ASTNode]*ASTNode) bool {
	if t1 == nil || c == nil {
		return false
	}

	countBodyMatches := func(<upd>outer</upd>, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		<del>body := findBodyBlock(outer)</del>
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	}

	countHeaderMatches := func(outer, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		<del>body := findBodyBlock(outer)</del>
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

	return countBodyMatches(<upd>t1</upd>, c, partnerMap) < countHeaderMatches(t1, c, partnerMap)
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package engine

func hasForeignHeaderOwner(t1, c *ASTNode, partnerMap map[*ASTNode]*ASTNode) bool {
	if t1 == nil || c == nil {
		return false
	}

	countBodyMatches := func(<upd>body</upd>, target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	}

	countHeaderMatches := func(outer, <ins>body,</ins> target *ASTNode, partnerMap map[*ASTNode]*ASTNode) int {
		matches := 0
		for _, ch := range outer.Children {
			if ch == body {
				continue
			}
			<ins>if p, ok := partnerMap[ch]; ok && (p == target || target.Contains(p)) {</ins>
<ins>				matches++</ins>
<ins>			}</ins>
			for _, d := range ch.Descendants() {
				if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
					matches++
				}
			}
		}
		return matches
	}

	<ins>body := findBodyBlock(t1)</ins>
	return countBodyMatches(<upd>body</upd>, c, partnerMap) < countHeaderMatches(t1, <ins>body,</ins> c, partnerMap)
}
`)
}

func TestZigNestedAnonymousStruct_AssertTagged(t *testing.T) {
	oldSrc := `fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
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
`
	newSrc := `fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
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
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "owner.zig", "owner.zig", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
    const a = struct {
        fn call(<upd>outer</upd>: *ASTNode, target: *ASTNode) usize {
            <del>const body = findBody(outer);</del>
            return countMatches(body, target);
        }
    };
    const b = struct {
        fn call(outer: <del>*ASTNode</del>, target: *ASTNode) usize {
            <del>const body = findBody(outer);</del>
            return countHeaderMatches(outer, body, target);
        }
    };
    return a.call(<upd>t1</upd>, c) < b.call(t1, c);
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn hasForeignOwner(t1: *ASTNode, c: *ASTNode) bool {
    const a = struct {
        fn call(<upd>body</upd>: *ASTNode, target: *ASTNode) usize {
            return countMatches(body, target);
        }
    };
    const b = struct {
        fn call(outer: <ins>?*ASTNode, body: *ASTNode,</ins> target: *ASTNode) usize {
            return countHeaderMatches(outer, body, target);
        }
    };
    <ins>const body = findBody(t1);</ins>
    return a.call(<upd>body</upd>, c) < b.call(t1, <ins>body,</ins> c);
}
`)
}

func TestTypeScriptObjectLiteralMethod_AssertTagged(t *testing.T) {
	oldSrc := `function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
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
`
	newSrc := `function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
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
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "owner.ts", "owner.ts", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
    const a = {
        call(<upd>outer</upd>: ASTNode, target: ASTNode): number {
            <del>const body = findBody(outer);</del>
            return countMatches(body, target);
        }
    };
    const b = {
        call(outer<del>: ASTNode</del>, target: ASTNode): number {
            <del>const body = findBody(outer);</del>
            return countHeaderMatches(outer, body, target);
        }
    };
    return a.call(<upd>t1</upd>, c) < b.call(t1, c);
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `function hasForeignOwner(t1: ASTNode, c: ASTNode): boolean {
    const a = {
        call(<upd>body</upd>: ASTNode, target: ASTNode): number {
            return countMatches(body, target);
        }
    };
    const b = {
        call(outer<ins>: ASTNode | null, body: ASTNode,</ins> target: ASTNode): number {
            return countHeaderMatches(outer, body, target);
        }
    };
    <ins>const body = findBody(t1);</ins>
    return a.call(<upd>body</upd>, c) < b.call(t1, <ins>body,</ins> c);
}
`)
}

func TestPythonDictOfLambdas_AssertTagged(t *testing.T) {
	oldSrc := `def has_foreign_owner(t1, c):
    a = {
        "call": lambda outer, target: count_matches(find_body(outer), target),
    }
    b = {
        "call": lambda outer, target: count_header_matches(outer, find_body(outer), target),
    }
    return a["call"](t1, c) < b["call"](t1, c)
`
	newSrc := `def has_foreign_owner(t1, c):
    a = {
        "call": lambda body, target: count_matches(body, target),
    }
    b = {
        "call": lambda outer, body, target: count_header_matches(outer, body, target),
    }
    body = find_body(t1)
    return a["call"](body, c) < b["call"](t1, body, c)
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "owner.py", "owner.py", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `def has_foreign_owner(t1, c):
    a = {
        "call": lambda <upd>outer</upd>, target: count_matches(<del>find_body(</del><upd>outer</upd><del>)</del>, target),
    }
    b = {
        "call": lambda outer, target: count_header_matches(outer, <del>find_body(</del><upd>outer</upd><del>)</del>, target),
    }
    return a["call"](<upd>t1</upd>, c) < b["call"](t1, c)
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `def has_foreign_owner(t1, c):
    a = {
        "call": lambda <upd>body</upd>, target: count_matches(<upd>body</upd>, target),
    }
    b = {
        "call": lambda outer, <ins>body,</ins> target: count_header_matches(outer, <upd>body</upd>, target),
    }
    <ins>body = find_body(t1)</ins>
    return a["call"](<upd>body</upd>, c) < b["call"](t1, <ins>body,</ins> c)
`)
}

func TestGoHollowOuterBlockGuard_AssertTagged(t *testing.T) {
	oldSrc := `package engine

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
`
	newSrc := `package engine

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
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "reclaim.go", "reclaim.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `package engine

func reclaim(t1, t2 *Node, m *Mapping) {
	if t1 == nil || t2 == nil {
		return
	}
	<mov>for _, c1 := range t1.Children {</mov>
<mov>		if !m.Has(c1) || c1.IsKeyword || isGlueToken(c1, r) {</mov>
<mov>			continue</mov>
<mov>		}</mov>
<mov>		other2 := m.Src()[c1]</mov>
<mov>		if other2 == nil || other2.Parent == t2 {</mov>
<mov>			continue</mov>
<mov>		}</mov>
<mov>		for _, c2 := range t2.Children {</mov>
<mov>			if m.HasDst(c2) || !Isomorphic(c1, c2) {</mov>
<mov>				continue</mov>
<mov>			}</mov>
<mov>			revoke(c1, other2, m)</mov>
<mov>			add(c1, c2, m)</mov>
<mov>			break</mov>
<mov>		}</mov>
<mov>	}</mov>
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `package engine

func reclaim(t1, t2 *Node, m *Mapping) {
	if t1 == nil || t2 == nil {
		return
	}
	<ins>if isSameScope(t1, t2, m) {</ins>
		<mov>for _, c1 := range t1.Children {</mov>
<mov>			if !m.Has(c1) || c1.IsKeyword || isGlueToken(c1, r) </mov><ins>|| isContentless(c1, r)</ins><mov> {</mov>
<mov>				continue</mov>
<mov>			}</mov>
<mov>			other2 := m.Src()[c1]</mov>
<mov>			if other2 == nil || other2.Parent == t2 {</mov>
<mov>				continue</mov>
<mov>			}</mov>
<mov>			for _, c2 := range t2.Children {</mov>
<mov>				if m.HasDst(c2) || !Isomorphic(c1, c2) {</mov>
<mov>					continue</mov>
<mov>				}</mov>
<mov>				revoke(c1, other2, m)</mov>
<mov>				add(c1, c2, m)</mov>
<mov>				break</mov>
<mov>			}</mov>
<mov>		}</mov>
	<ins>}</ins>
}
`)
}

func TestRustStructLiteralOfClosures_AssertTagged(t *testing.T) {
	oldSrc := `fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |outer, target| count_matches(find_body(outer), target),
    };
    let b = Handler {
        call: |outer, target| count_header_matches(outer, find_body(outer), target),
    };
    (a.call)(t1, c) < (b.call)(t1, c)
}
`
	newSrc := `fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |body, target| count_matches(body, target),
    };
    let b = Handler {
        call: |outer, body, target| count_header_matches(outer, body, target),
    };
    let body = find_body(t1);
    (a.call)(body, c) < (b.call)(t1, body, c)
}
`
	res, err := Run([]byte(oldSrc), []byte(newSrc), "owner.rs", "owner.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), `fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |<upd>outer</upd>, target| count_matches(<del>find_body(</del><upd>outer</upd><del>)</del>, target),
    };
    let b = Handler {
        call: |outer, target| count_header_matches(outer, <del>find_body(</del><upd>outer</upd><del>)</del>, target),
    };
    (a.call)(<upd>t1</upd>, c) < (b.call)(t1, c)
}
`)
	testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn has_foreign_owner(t1: &Node, c: &Node) -> bool {
    let a = Handler {
        call: |<upd>body</upd>, target| count_matches(<upd>body</upd>, target),
    };
    let b = Handler {
        call: |outer, <ins>body,</ins> target| count_header_matches(outer, <upd>body</upd>, target),
    };
    <ins>let body = find_body(t1);</ins>
    (a.call)(<upd>body</upd>, c) < (b.call)(t1, <ins>body,</ins> c)
}
`)
}

func TestPipeline_RustTupleOrPatternLeadingPipe(t *testing.T) {
	// tree-sitter-rust parses (| A | B, n) inside a tuple_pattern as a closure_expression,
	// so the unmapped or_pattern must drop its delete/insert and leave only '|' highlighted.
	oldSrc := `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (Kind::A | Kind::B, n) = pair;
    match pair {
        (Kind::A | Kind::B, n) => n + tag,
        _ => 0,
    }
}
`
	newSrc := `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (| Kind::A | Kind::B, n) = pair;
    match pair {
        (| Kind::A | Kind::B, n) => n + tag,
        _ => 0,
    }
}
`
	opts := DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	}

	t.Run("forward-add-leading-pipe", func(t *testing.T) {
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", opts)
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (<ins>|</ins> Kind::A | Kind::B, n) = pair;
    match pair {
        (<ins>|</ins> Kind::A | Kind::B, n) => n + tag,
        _ => 0,
    }
}
`)
	})

	t.Run("reverse-remove-leading-pipe", func(t *testing.T) {
		res, err := Run([]byte(newSrc), []byte(oldSrc), "new.rs", "old.rs", opts)
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.LeftHighlights), `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (<del>|</del> Kind::A | Kind::B, n) = pair;
    match pair {
        (<del>|</del> Kind::A | Kind::B, n) => n + tag,
        _ => 0,
    }
}
`)
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.RightHighlights), oldSrc)
	})
}

func TestPipeline_RustTriTupleOrPatternLeadingPipe(t *testing.T) {
	// Adding or removing a leading '|' inside a 3-branch Rust tuple or_pattern must
	// highlight only the '|', without false intra-line <mov> on Kind::B or Kind::C.
	oldSrc := `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (Kind::A | Kind::B | Kind::C, n) = pair;
    match pair {
        (Kind::A | Kind::B | Kind::C, n) => n + tag,
        _ => 0,
    }
}
`
	newSrc := `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (| Kind::A | Kind::B | Kind::C, n) = pair;
    match pair {
        (| Kind::A | Kind::B | Kind::C, n) => n + tag,
        _ => 0,
    }
}
`
	opts := DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
			IncludeAlignment:  true,
		},
	}

	t.Run("forward-add-leading-pipe", func(t *testing.T) {
		res, err := Run([]byte(oldSrc), []byte(newSrc), "old.rs", "new.rs", opts)
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.LeftHighlights), oldSrc)
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.RightHighlights), `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (<ins>|</ins> Kind::A | Kind::B | Kind::C, n) = pair;
    match pair {
        (<ins>|</ins> Kind::A | Kind::B | Kind::C, n) => n + tag,
        _ => 0,
    }
}
`)
	})

	t.Run("reverse-remove-leading-pipe", func(t *testing.T) {
		res, err := Run([]byte(newSrc), []byte(oldSrc), "new.rs", "old.rs", opts)
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, newSrc, toTestSpans(res.Envelope.LeftHighlights), `fn classify(pair: (Kind, i32)) -> i32 {
    let tag = 0;
    let (<del>|</del> Kind::A | Kind::B | Kind::C, n) = pair;
    match pair {
        (<del>|</del> Kind::A | Kind::B | Kind::C, n) => n + tag,
        _ => 0,
    }
}
`)
		testutil.AssertTagged(t, oldSrc, toTestSpans(res.Envelope.RightHighlights), oldSrc)
	})
}
