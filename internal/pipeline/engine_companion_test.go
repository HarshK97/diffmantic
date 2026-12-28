package pipeline

import (
	"slices"
	"strings"
	"testing"

	"github.com/HarshK97/diffmantic/internal/serialize"
	"github.com/HarshK97/diffmantic/internal/testutil"
)

func TestPipeline_Recovery_IfInitConditionFastPath(t *testing.T) {
	src := `package main

func evaluate(val int) int {
	startMetrics()
	if val > 0 {
		return val * 2
	}
	endMetrics()
	return 0
}
`
	dst := `package main

func evaluate(val int) int {
	startMetrics()
	if err := validate(val); val > 0 {
		return val * 2
	}
	endMetrics()
	return 0
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func evaluate(val int) int {
	startMetrics()
	if val > 0 {
		return val * 2
	}
	endMetrics()
	return 0
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func evaluate(val int) int {
	startMetrics()
	if <ins>err := validate(val);</ins> val > 0 {
		return val * 2
	}
	endMetrics()
	return 0
}
`)
}

func TestPipeline_Recovery_CrossBranchStatementMove(t *testing.T) {
	src := `package main

func handleBranch(flag bool, val int) {
	header()
	if flag {
		fallback()
	} else {
		compute(val)
		cleanup()
	}
	footer()
}
`
	dst := `package main

func handleBranch(flag bool, val int) {
	header()
	if flag {
		compute(val)
	} else {
		fallback()
		cleanup()
	}
	footer()
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func handleBranch(flag bool, val int) {
	header()
	if flag {
		<mov1>fallback()</mov1>
	} else {
		<mov>compute(val)</mov>
		cleanup()
	}
	footer()
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func handleBranch(flag bool, val int) {
	header()
	if flag {
		<mov>compute(val)</mov>
	} else {
		<mov1>fallback()</mov1>
		cleanup()
	}
	footer()
}
`)
}

func TestPipeline_SandwichedStatementShiftedIntervalRecovery(t *testing.T) {
	src := `fn test_logging(val: &str) {
    setup_env();
    print!("value: {}", val);
    cleanup_env();
}
`
	dst := `fn test_logging(val: &str) {
    init_tracing();
    setup_env();
    write!(io::stdout(), "value: {}", val);
    cleanup_env();
}
`
	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn test_logging(val: &str) {
    setup_env();
    <upd>print</upd>!("value: {}", val);
    cleanup_env();
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn test_logging(val: &str) {
    <ins>init_tracing();</ins>
    setup_env();
    <upd>write</upd>!(<ins>io::stdout(),</ins> "value: {}", val);
    cleanup_env();
}
`)
}

func TestPipeline_RustSandwichedStatementTryWrapperRecovery(t *testing.T) {
	src := `fn write_assets(target_dir: &Path, current_version: &str) -> Result<()> {
    let _ = std::fs::create_dir_all(target_dir);
    print!("Writing metadata to folder {} ... ", target_dir.to_string_lossy());
    crate::assets_metadata::AssetsMetadata::new(current_version).save_to_folder(target_dir)?;
    println!("okay");
    Ok(())
}
`
	dst := `fn write_assets(target_dir: &Path, current_version: &str) -> Result<()> {
    let _ = std::fs::create_dir_all(target_dir);
    write!(io::stdout(), "Writing metadata to folder {} ... ", target_dir.to_string_lossy())?;
    crate::assets_metadata::AssetsMetadata::new(current_version).save_to_folder(target_dir)?;
    writeln!(io::stdout(), "okay")?;
    Ok(())
}
`
	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn write_assets(target_dir: &Path, current_version: &str) -> Result<()> {
    let _ = std::fs::create_dir_all(target_dir);
    <upd>print</upd>!("Writing metadata to folder {} ... ", target_dir.to_string_lossy());
    crate::assets_metadata::AssetsMetadata::new(current_version).save_to_folder(target_dir)?;
    <upd>println</upd>!("okay");
    Ok(())
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn write_assets(target_dir: &Path, current_version: &str) -> Result<()> {
    let _ = std::fs::create_dir_all(target_dir);
    <upd>write</upd>!(<ins>io::stdout(),</ins> "Writing metadata to folder {} ... ", target_dir.to_string_lossy())<ins>?</ins>;
    crate::assets_metadata::AssetsMetadata::new(current_version).save_to_folder(target_dir)?;
    <upd>writeln</upd>!(<ins>io::stdout(),</ins> "okay")<ins>?</ins>;
    Ok(())
}
`)
}

func TestPipeline_RustMultiStatementIntervalRecovery(t *testing.T) {
	src := `fn generate_config_file() -> Result<()> {
    let config_file = config_file();
    if config_file.is_file() {
        println!("A config file already exists at: {}", config_file.to_string_lossy());
        print!("Overwrite? (y/N): ");
        io::stdout().flush()?;
        let mut decision = String::new();
        io::stdin().read_line(&mut decision)?;
    }
    Ok(())
}
`
	dst := `fn generate_config_file() -> Result<()> {
    let config_file = config_file();
    if config_file.is_file() {
        writeln!(io::stdout(), "A config file already exists at: {}", config_file.to_string_lossy())?;
        write!(io::stdout(), "Overwrite? (y/N): ")?;
        io::stdout().flush()?;
        let mut decision = String::new();
        io::stdin().read_line(&mut decision)?;
    }
    Ok(())
}
`
	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn generate_config_file() -> Result<()> {
    let config_file = config_file();
    if config_file.is_file() {
        <upd>println</upd>!("A config file already exists at: {}", config_file.to_string_lossy());
        <upd>print</upd>!("Overwrite? (y/N): ");
        io::stdout().flush()?;
        let mut decision = String::new();
        io::stdin().read_line(&mut decision)?;
    }
    Ok(())
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn generate_config_file() -> Result<()> {
    let config_file = config_file();
    if config_file.is_file() {
        <upd>writeln</upd>!(<ins>io::stdout(),</ins> "A config file already exists at: {}", config_file.to_string_lossy())<ins>?</ins>;
        <upd>write</upd>!(<ins>io::stdout(),</ins> "Overwrite? (y/N): ")<ins>?</ins>;
        io::stdout().flush()?;
        let mut decision = String::new();
        io::stdin().read_line(&mut decision)?;
    }
    Ok(())
}
`)
}

func TestPipeline_ZigSandwichedStatementTryWrapperRecovery(t *testing.T) {
	src := `pub fn run(writer: anytype) !void {
    init();
    writer.print("foo\n", .{});
    anchor();
    writer.println("bar\n", .{});
    finish();
}
`
	dst := `pub fn run(writer: anytype) !void {
    init();
    try writer.write("foo\n", .{});
    anchor();
    try writer.writeln("bar\n", .{});
    finish();
}
`
	res, err := Run([]byte(src), []byte(dst), "test.zig", "test.zig", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `pub fn run(writer: anytype) !void {
    init();
    writer.<upd>print</upd>("foo\n", .{});
    anchor();
    writer.<upd>println</upd>("bar\n", .{});
    finish();
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `pub fn run(writer: anytype) !void {
    init();
    <ins>try</ins> writer.<upd>write</upd>("foo\n", .{});
    anchor();
    <ins>try</ins> writer.<upd>writeln</upd>("bar\n", .{});
    finish();
}
`)
}

func TestPipeline_CParenthesizedStatementRecovery(t *testing.T) {
	src := `void handle_transaction(Database* db) {
    db_begin(db);
    db_flush_wal(db);
    db_commit(db);
}
`
	dst := `void handle_transaction(Database* db) {
    db_begin(db);
    (db_flush_wal(db));
    db_commit(db);
}
`
	res, err := Run([]byte(src), []byte(dst), "test.c", "test.c", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `void handle_transaction(Database* db) {
    db_begin(db);
    db_flush_wal(db);
    db_commit(db);
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `void handle_transaction(Database* db) {
    db_begin(db);
    <ins>(</ins>db_flush_wal(db)<ins>)</ins>;
    db_commit(db);
}
`)
}

func TestPipeline_JavaScriptSandwichedStatementAwaitWrapperRecovery(t *testing.T) {
	src := `async function syncSession(client) {
    client.connect();
    client.fetchUpdates();
    client.disconnect();
}
`
	dst := `async function syncSession(client) {
    client.connect();
    await client.fetchUpdates();
    client.disconnect();
}
`
	res, err := Run([]byte(src), []byte(dst), "test.js", "test.js", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `async function syncSession(client) {
    client.connect();
    client.fetchUpdates();
    client.disconnect();
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `async function syncSession(client) {
    client.connect();
    <ins>await</ins> client.fetchUpdates();
    client.disconnect();
}
`)
}

func TestPipeline_PythonSandwichedStatementAwaitWrapperRecovery(t *testing.T) {
	src := `async def sync_session(client):
    client.connect()
    client.fetch_updates()
    client.disconnect()
`
	dst := `async def sync_session(client):
    client.connect()
    await client.fetch_updates()
    client.disconnect()
`
	res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `async def sync_session(client):
    client.connect()
    client.fetch_updates()
    client.disconnect()
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `async def sync_session(client):
    client.connect()
    <ins>await</ins> client.fetch_updates()
    client.disconnect()
`)
}

func TestPipeline_MatchUnmatchedLeaves_FieldMutualExclusion(t *testing.T) {
	src := `def configure_session():
    setup_logger()
    options = {
        "token": 100,
        "active": True,
    }
    teardown_logger(options)
`
	dst := `def configure_session():
    setup_logger()
    options = {
        "active": True,
        "auth_key": "token",
    }
    teardown_logger(options)
`
	res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `def configure_session():
    setup_logger()
    options = {
        "<upd>token</upd>": <del>100</del>,
        "active": True,
    }
    teardown_logger(options)
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `def configure_session():
    setup_logger()
    options = {
        "active": True,
        "<upd>auth_key</upd>": <ins>"token"</ins>,
    }
    teardown_logger(options)
`)
}

func TestPipeline_RevokeOrphanedGlue_BareJumpPreservedInMovingBlock(t *testing.T) {
	src := `package main

func processOld(items []int) {
	for _, item := range items {
		if item < 0 {
			break
		}
		handle(item)
	}
}

func otherCaller() {
	println("hello")
}
`
	dst := `package main

func processOld(items []int) {
	println("hello")
}

func helperExtracted(items []int) {
	for _, item := range items {
		if item < 0 {
			break
		}
		handle(item)
	}
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func processOld(items []int) {
	<mov>for _, item := range items {</mov>
<mov>		if item < 0 {</mov>
<mov>			break</mov>
<mov>		}</mov>
<mov>		handle(item)</mov>
<mov>	}</mov>
}

<del>func otherCaller() {</del>
<del>	println("hello")</del>
<del>}</del>
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func processOld(items []int) {
	<ins>println("hello")</ins>
}

<ins>func helperExtracted(items []int) {</ins>
	<mov>for _, item := range items {</mov>
<mov>		if item < 0 {</mov>
<mov>			break</mov>
<mov>		}</mov>
<mov>		handle(item)</mov>
<mov>	}</mov>
<ins>}</ins>
`)
}

func TestPipeline_RevokeOrphanedGlue_MovingScalarSubExpressionPreserved(t *testing.T) {
	src := `package main

func Process(x any) {
	if x != nil && validate(x) {
		println("valid")
	}
}

func Helper(x any) bool {
	return false
}
`
	dst := `package main

func Process(x any) {
	if Helper(x) {
		println("valid")
	}
}

func Helper(x any) bool {
	return x != nil && validate(x)
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func Process(x any) {
	if <mov>x != nil && validate(x)</mov> {
		println("valid")
	}
}

func Helper(x any) bool {
	return <del>false</del>
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func Process(x any) {
	if <ins>Helper(x)</ins> {
		println("valid")
	}
}

func Helper(x any) bool {
	return <mov>x != nil && validate(x)</mov>
}
`)
}

func TestPipeline_BinaryOperatorGlue_SingleOperandMutation(t *testing.T) {
	src := `package main

func renderTest(left, right, lastSrcLineIdx, lastDstLineIdx int, sText, dText string, srcEndsWithNL, dstEndsWithNL bool) {
	isEOFLine := (left == lastSrcLineIdx && right == lastDstLineIdx)
	if sText != dText || (isEOFLine && srcEndsWithNL != dstEndsWithNL) {
		upd++
	}
}
`
	dst := `package main

func renderTest(left, right, lastSrcLineIdx, lastDstLineIdx int, sText, dText string, srcEndsWithNL, dstEndsWithNL bool) {
	isEOFLine := (left == lastSrcLineIdx && right == lastDstLineIdx)
	isEOFChange := isEOFLine && srcEndsWithNL != dstEndsWithNL
	if sText != dText || isEOFChange {
		if showStyleChanges || isEOFChange || !renderutil.EqualIgnoringStyle(sText, dText, significantWhitespace) {
			upd++
		}
	}
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func renderTest(left, right, lastSrcLineIdx, lastDstLineIdx int, sText, dText string, srcEndsWithNL, dstEndsWithNL bool) {
	isEOFLine := (left == lastSrcLineIdx && right == lastDstLineIdx)
	<mov>if </mov><del>sText != dText || (</del><mov1>isEOFLine && srcEndsWithNL != dstEndsWithNL</mov1><del>)</del><mov> {</mov>
<mov>		upd++</mov>
<mov>	}</mov>
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func renderTest(left, right, lastSrcLineIdx, lastDstLineIdx int, sText, dText string, srcEndsWithNL, dstEndsWithNL bool) {
	isEOFLine := (left == lastSrcLineIdx && right == lastDstLineIdx)
	<ins>isEOFChange :=</ins> <mov1>isEOFLine && srcEndsWithNL != dstEndsWithNL</mov1>
	<ins>if sText != dText || isEOFChange {</ins>
		<mov>if </mov><ins>showStyleChanges || isEOFChange || !renderutil.EqualIgnoringStyle(sText, dText, significantWhitespace)</ins><mov> {</mov>
<mov>			upd++</mov>
<mov>		}</mov>
	<ins>}</ins>
}
`)
}

func TestPipeline_MergedSequentialIfStatements(t *testing.T) {
	src := `package main

func process(ja Action) {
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
}
`
	dst := `package main

func process(ja Action) {
	if ja.ASTNode != nil && ja.DestASTNode != nil && len(ja.ASTNode.LeadingTrivia) > 0 && len(ja.DestASTNode.LeadingTrivia) > 0 {
		for _, tr := range ja.ASTNode.LeadingTrivia {
			leftDelims = append(leftDelims, tr)
		}

		for _, tr := range ja.DestASTNode.LeadingTrivia {
			rightDelims = append(rightDelims, tr)
		}
	}
}
`
	res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func process(ja Action) {
	if ja.ASTNode != nil {
		for _, tr := range ja.ASTNode.LeadingTrivia {
			leftDelims = append(leftDelims, tr)
		}
	}

	<del>if ja.DestASTNode != nil {</del>
		<mov>for _, tr := range ja.DestASTNode.LeadingTrivia {</mov>
<mov>			rightDelims = append(rightDelims, tr)</mov>
<mov>		}</mov>
	<del>}</del>
}
`)

	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func process(ja Action) {
	if ja.ASTNode != nil <ins>&& ja.DestASTNode != nil && len(ja.ASTNode.LeadingTrivia) > 0 && len(ja.DestASTNode.LeadingTrivia) > 0</ins> {
		for _, tr := range ja.ASTNode.LeadingTrivia {
			leftDelims = append(leftDelims, tr)
		}

		<mov>for _, tr := range ja.DestASTNode.LeadingTrivia {</mov>
<mov>			rightDelims = append(rightDelims, tr)</mov>
<mov>		}</mov>
	}
}
`)
}

func TestPipeline_MergedSequentialIfStatements_Rust(t *testing.T) {
	src := `fn process(item: &Item) {
	if item.first.is_some() {
		log_first(&item.first);
	}

	if item.second.is_some() {
		log_second(&item.second);
	}
}
`
	dst := `fn process(item: &Item) {
	if item.first.is_some() && item.second.is_some() && item.first.len() > 0 {
		log_first(&item.first);
		log_second(&item.second);
	}
}
`
	res, err := Run([]byte(src), []byte(dst), "a.rs", "b.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn process(item: &Item) {
	if item.first.is_some() {
		log_first(&item.first);
	}

	<del>if item.second.is_some() {</del>
		<mov>log_second(&item.second);</mov>
	<del>}</del>
}
`)

	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn process(item: &Item) {
	if item.first.is_some() <ins>&& item.second.is_some() && item.first.len() > 0</ins> {
		log_first(&item.first);
		<mov>log_second(&item.second);</mov>
	}
}
`)
}

func TestPipeline_MergedSequentialIfStatements_Zig(t *testing.T) {
	src := `fn process(item: Item) void {
	if (item.first != null) {
		log_first(item.first);
	}

	if (item.second != null) {
		log_second(item.second);
	}
}
`
	dst := `fn process(item: Item) void {
	if (item.first != null and item.second != null and item.first.len > 0) {
		log_first(item.first);
		log_second(item.second);
	}
}
`
	res, err := Run([]byte(src), []byte(dst), "a.zig", "b.zig", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn process(item: Item) void {
	if (item.first != null) {
		log_first(item.first);
	}

	<del>if (item.second != null) {</del>
		<mov>log_second(item.second);</mov>
	<del>}</del>
}
`)

	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn process(item: Item) void {
	if (item.first != null <ins>and item.second != null and item.first.len > 0</ins>) {
		log_first(item.first);
		<mov>log_second(item.second);</mov>
	}
}
`)
}

func TestPipeline_IfElseBlockArgumentAdditionRecovery(t *testing.T) {
	src := []byte(`package main

func f() {
	if layout == HunkLayoutDualColumn {
		renderSideBySideHunk(w, h, filteredPairs, srcLines, dstLines, srcLineBadges, dstLineBadges, leftSpansByLine, rightSpansByLine, numWidth, codeWidth, opts, scratch, sep, srcEndsWithNL, dstEndsWithNL, lastSrcLineIdx, lastDstLineIdx)
	} else {
		renderSingleColumnHunk(w, h, filteredPairs, isPairChanged, srcLines, dstLines, srcLineBadges, dstLineBadges, leftSpansByLine, rightSpansByLine, numWidth, termWidth, opts, scratch, srcEndsWithNL, dstEndsWithNL, lastSrcLineIdx, lastDstLineIdx, layout)
	}
}
`)
	dst := []byte(`package main

func f() {
	if layout == HunkLayoutDualColumn {
		renderSideBySideHunk(w, h, filteredPairs, srcLines, dstLines, srcLineBadges, dstLineBadges, srcLineBadgeColors, dstLineBadgeColors, leftSpansByLine, rightSpansByLine, numWidth, codeWidth, opts, scratch, sep, srcEndsWithNL, dstEndsWithNL, lastSrcLineIdx, lastDstLineIdx)
	} else {
		renderSingleColumnHunk(w, h, filteredPairs, isPairChanged, srcLines, dstLines, srcLineBadges, dstLineBadges, srcLineBadgeColors, dstLineBadgeColors, leftSpansByLine, rightSpansByLine, numWidth, termWidth, opts, scratch, srcEndsWithNL, dstEndsWithNL, lastSrcLineIdx, lastDstLineIdx, layout)
	}
}
`)

	res, err := Run(src, dst, "main.go", "main.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Only arguments were added, so nothing on the left should be deleted.
	if len(res.Envelope.LeftHighlights) != 0 {
		t.Errorf("expected 0 left highlights, got %d: %+v", len(res.Envelope.LeftHighlights), res.Envelope.LeftHighlights)
	}

	for _, a := range res.Envelope.Actions {
		if a.Action != "insert" || a.Node.Type != "identifier" {
			t.Errorf("expected only identifier insert actions, got: %+v", a)
		}
	}

	// Expect insert highlights for the new arguments on lines 4 and 6.
	testutil.AssertTagged(t, string(dst), toTestSpans(res.Envelope.RightHighlights), `package main

func f() {
	if layout == HunkLayoutDualColumn {
		renderSideBySideHunk(w, h, filteredPairs, srcLines, dstLines, srcLineBadges, dstLineBadges, <ins>srcLineBadgeColors, dstLineBadgeColors,</ins> leftSpansByLine, rightSpansByLine, numWidth, codeWidth, opts, scratch, sep, srcEndsWithNL, dstEndsWithNL, lastSrcLineIdx, lastDstLineIdx)
	} else {
		renderSingleColumnHunk(w, h, filteredPairs, isPairChanged, srcLines, dstLines, srcLineBadges, dstLineBadges, <ins>srcLineBadgeColors, dstLineBadgeColors,</ins> leftSpansByLine, rightSpansByLine, numWidth, termWidth, opts, scratch, srcEndsWithNL, dstEndsWithNL, lastSrcLineIdx, lastDstLineIdx, layout)
	}
}
`)
}

func TestPipeline_IfInitStatementMoveOut(t *testing.T) {
	src := []byte(`package main

func f() {
	if body := findBodyBlock(node, r); body != nil && isTrivialJumpBody(body, r) {
		score -= 20
	}
}
`)
	dst := []byte(`package main

func f() {
	body := node
	if !r.IsBlock(node.Type) {
		body = findBodyBlock(node, r)
	}
	if body != nil && isTrivialJumpBody(body, r) {
		score -= 20
	}
}
`)

	res, err := Run(src, dst, "main.go", "main.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Initializer statement moves out with := updated to =.
	foundMove := slices.ContainsFunc(res.Envelope.Actions, func(a serialize.Action) bool {
		return a.Action == "move" && a.Node.Type == "short_var_declaration"
	})
	foundUpdate := slices.ContainsFunc(res.Envelope.Actions, func(a serialize.Action) bool {
		return a.Action == "update" && a.Node.Type == "assignment_operator_literal"
	})
	if !foundMove {
		t.Error("expected move action on short_var_declaration when moving out of if statement")
	}
	if !foundUpdate {
		t.Error("expected update action on assignment operator (:= -> =)")
	}

	// The now-redundant semicolon in the if header should be highlighted as deleted.
	testutil.AssertTagged(t, string(src), toTestSpans(res.Envelope.LeftHighlights), `package main

func f() {
	if <mov>body </mov><mUpd>:=</mUpd><mov> findBodyBlock(node, r)</mov><del>;</del> body != nil && isTrivialJumpBody(body, r) {
		score -= 20
	}
}
`)
	testutil.AssertTagged(t, string(dst), toTestSpans(res.Envelope.RightHighlights), `package main

func f() {
	<ins>body := node</ins>
	<ins>if !r.IsBlock(node.Type) {</ins>
		<mov>body </mov><mUpd>=</mUpd><mov> findBodyBlock(node, r)</mov>
	<ins>}</ins>
	if body != nil && isTrivialJumpBody(body, r) {
		score -= 20
	}
}
`)
}

func TestPipeline_ShortenedCompoundIdentifierImports(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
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

		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `#[cfg(test)]
mod tests {
    use crate::ansi::{self, strip_ansi_codes};
    use crate::cli::InspectRawLines;
    use crate::delta::State;
    use crate::style;
    use crate::tests::ansi_test_utils::ansi_test_utils;
    use crate::tests::integration_test_utils<del>::integration_test_utils</del>;
    use crate::tests::test_utils<del>::test_utils</del>;

    #[test]
    fn test_added_file() {
        let config = integration_test_utils::make_config_from_args(&[]);
        let output = integration_test_utils::run_delta(ADDED_FILE_INPUT, &config);
        let output = strip_ansi_codes(&output);
        assert!(output.contains("\nadded: a.py\n"));
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
	})

	t.Run("Java", func(t *testing.T) {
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

		res, err := Run([]byte(src), []byte(dst), "Main.java", "Main.java", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package com.example;

import com.example.foo.bar<del>.baz</del>;
import com.example.alpha.beta<del>.gamma</del>;

public class Main {
    public static void main(String[] args) {
        System.out.println("hello");
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
	})

	t.Run("Lua", func(t *testing.T) {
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

		res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function process()
    foo.bar<del>.baz</del>()
    alpha.beta<del>.gamma</del>()
    local x = 1
end
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
	})

	t.Run("Zig", func(t *testing.T) {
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

		res, err := Run([]byte(src), []byte(dst), "test.zig", "test.zig", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `pub fn setup() void {
    const a = @import("foo").bar<del>.baz</del>;
    const b = @import("alpha").beta<del>.gamma</del>;
    const c = 1;
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
	})
}

func TestPipeline_HollowEnclosingCall_WrappedMacroAndCallEvolution(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `pub fn parse_color(s: &str) {
    let die = || {
        eprintln!("Invalid color or style attribute: {}", s);
        process::exit(1);
    };
    println!("color: {}", s);
}
`
		dst := `pub fn parse_color(s: &str) {
    let die = || {
        fatal(format!("Invalid color or style attribute: {}", s));
    };
    println!("color: {}", s);
}
`

		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `pub fn parse_color(s: &str) {
    let die = || {
        <upd>eprintln</upd>!("Invalid color or style attribute: {}", s);
        <del>process::exit(1);</del>
    };
    println!("color: {}", s);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `pub fn parse_color(s: &str) {
    let die = || {
        <ins>fatal(</ins><upd>format</upd>!("Invalid color or style attribute: {}", s)<ins>)</ins>;
    };
    println!("color: {}", s);
}
`)
	})

	t.Run("Go", func(t *testing.T) {
		src := `package main

func process(s string) {
	render("Invalid attribute: " + s)
	println(s)
}
`
		dst := `package main

func process(s string) {
	die(format("Invalid attribute: " + s))
	println(s)
}
`

		res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func process(s string) {
	<upd>render</upd>("Invalid attribute: " + s)
	println(s)
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func process(s string) {
	<ins>die(</ins><upd>format</upd>("Invalid attribute: " + s)<ins>)</ins>
	println(s)
}
`)
	})

	t.Run("Java", func(t *testing.T) {
		src := `class Test {
    void process(String s) {
        render("Invalid attribute: " + s);
        println(s);
    }
}
`
		dst := `class Test {
    void process(String s) {
        die(format("Invalid attribute: " + s));
        println(s);
    }
}
`

		res, err := Run([]byte(src), []byte(dst), "test.java", "test.java", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `class Test {
    void process(String s) {
        <upd>render</upd>("Invalid attribute: " + s);
        println(s);
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `class Test {
    void process(String s) {
        <ins>die(</ins><upd>format</upd>("Invalid attribute: " + s)<ins>)</ins>;
        println(s);
    }
}
`)
	})

	t.Run("Zig", func(t *testing.T) {
		src := `fn process(s: []const u8) void {
    render("Invalid attribute: {s}", .{s});
    println(s);
}
`
		dst := `fn process(s: []const u8) void {
    die(format("Invalid attribute: {s}", .{s}));
    println(s);
}
`

		res, err := Run([]byte(src), []byte(dst), "test.zig", "test.zig", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn process(s: []const u8) void {
    <del>render</del>("Invalid attribute: {s}", .{s});
    println(s);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn process(s: []const u8) void {
    <ins>die(format("Invalid attribute: {s}", .{s}));</ins>
    println(s);
}
`)
	})
}

func TestPipeline_PairValueReplacement(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `fn make_config(opt: &Options) -> Config {
    Config {
        tab_width: opt.tab_width,
        truncation_symbol: "→".to_string(),
        zero_style: opt.zero_style,
    }
}
`
		dst := `fn make_config(opt: &Options) -> Config {
    Config {
        tab_width: opt.tab_width,
        truncation_symbol: format!("{}→{}", 1, 2),
        zero_style: opt.zero_style,
    }
}
`

		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn make_config(opt: &Options) -> Config {
    Config {
        tab_width: opt.tab_width,
        truncation_symbol: <del>"→".to_string()</del>,
        zero_style: opt.zero_style,
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn make_config(opt: &Options) -> Config {
    Config {
        tab_width: opt.tab_width,
        truncation_symbol: <ins>format!("{}→{}", 1, 2)</ins>,
        zero_style: opt.zero_style,
    }
}
`)
	})

	t.Run("TypeScript", func(t *testing.T) {
		src := `function makeConfig(opt: Options): Config {
    return {
        tabWidth: opt.tabWidth,
        truncationSymbol: opt.getSymbol(),
        zeroStyle: opt.zeroStyle,
    };
}
`
		dst := "function makeConfig(opt: Options): Config {\n" +
			"    return {\n" +
			"        tabWidth: opt.tabWidth,\n" +
			"        truncationSymbol: `${1}→${2}`,\n" +
			"        zeroStyle: opt.zeroStyle,\n" +
			"    };\n" +
			"}\n"

		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function makeConfig(opt: Options): Config {
    return {
        tabWidth: opt.tabWidth,
        truncationSymbol: <del>opt.getSymbol()</del>,
        zeroStyle: opt.zeroStyle,
    };
}
`)
		expectedDst := "function makeConfig(opt: Options): Config {\n" +
			"    return {\n" +
			"        tabWidth: opt.tabWidth,\n" +
			"        truncationSymbol: <ins>`${1}→${2}`</ins>,\n" +
			"        zeroStyle: opt.zeroStyle,\n" +
			"    };\n" +
			"}\n"
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedDst)
	})

	t.Run("TSX", func(t *testing.T) {
		src := `function App() {
    return (
        <Button
            variant="primary"
            onClick={handleClick()}
            disabled={false}
        />
    );
}
`
		dst := `function App() {
    return (
        <Button
            variant="primary"
            onClick={() => handle()}
            disabled={false}
        />
    );
}
`

		res, err := Run([]byte(src), []byte(dst), "component.tsx", "component.tsx", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function App() {
    return (
        <Button
            variant="primary"
            onClick={<del>handleClick()</del>}
            disabled={false}
        />
    );
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function App() {
    return (
        <Button
            variant="primary"
            onClick={<ins>() => handle()</ins>}
            disabled={false}
        />
    );
}
`)
	})
}

func TestPipeline_Lua_ModuleVariableAndMethod(t *testing.T) {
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

	res, err := Run([]byte(src), []byte(dst), "fs.lua", "fs.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `local uv = vim.uv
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
    return <mov>vim.fs.normalize(path)</mov>
end
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `local uv = vim.uv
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
    <ins>local p =</ins> <mov>vim.fs.normalize(path)</mov>
    return <ins>p</ins>
end
`)
}

func TestPipeline_Lua_LocalVarExclusion(t *testing.T) {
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

	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function build_node(declaration)
    local <upd>add_undefined</upd> = declaration and is_parameter(declaration)
    local intermediate = compute(declaration)
    return format(intermediate, add_undefined)
end
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function build_node(declaration)
    local <upd>add_undefined_for_parameter</upd> = declaration and is_parameter(declaration)
    local intermediate = compute(declaration)
    <ins>local add_undefined = add_undefined_for_parameter or check_optional(declaration)</ins>
    return format(intermediate, add_undefined)
end
`)
}

func TestPipeline_Lua_ElseStatementAndFunctionCall(t *testing.T) {
	src := `function handle(val)
    local start = 1
    track_event(val)
    if val > 10 then
        process(val)
    else
        fallback(val)
    end
    local end_val = 2
end
`
	dst := `function handle(val)
    local start = 1
    track_event(val)
    if val > 10 then
        process(val)
    else
        log_fallback()
        fallback(val)
    end
    local end_val = 2
end
`

	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), src)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function handle(val)
    local start = 1
    track_event(val)
    if val > 10 then
        process(val)
    else
        <ins>log_fallback()</ins>
        fallback(val)
    end
    local end_val = 2
end
`)
}

func TestPipeline_Lua_ClosureFunctionDefinition(t *testing.T) {
	src := `local function processItems(items)
    precedingInit()
    local currTotal = total(items)
    local currDouble = twice(currTotal)
    local currAffinity = score(currDouble)
    succeedingDone(currTotal, currDouble, currAffinity)
end
`
	dst := `local function processItems(items)
    precedingInit()
    local currTotal = 0
    local currDouble = 0
    local currAffinity = 0

    step01()
    step02()
    step03()
    step04()
    step05()
    step06()
    step07()
    step08()
    step09()
    step10()
    step11()

    local ensureMetrics = function()
        currTotal = total(items)
        currDouble = twice(currTotal)
        currAffinity = score(currDouble)
    end
    ensureMetrics()
    succeedingDone(currTotal, currDouble, currAffinity)
end
`

	res, err := Run([]byte(src), []byte(dst), "main.lua", "main.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `local function processItems(items)
    precedingInit()
    local <mov>currTotal = total(items)</mov>
    local <mov>currDouble = twice(currTotal)</mov>
    local <mov>currAffinity = score(currDouble)</mov>
    succeedingDone(currTotal, currDouble, currAffinity)
end
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `local function processItems(items)
    precedingInit()
    local <ins>currTotal = 0</ins>
    local <ins>currDouble = 0</ins>
    local <ins>currAffinity = 0</ins>

    <ins>step01()</ins>
    <ins>step02()</ins>
    <ins>step03()</ins>
    <ins>step04()</ins>
    <ins>step05()</ins>
    <ins>step06()</ins>
    <ins>step07()</ins>
    <ins>step08()</ins>
    <ins>step09()</ins>
    <ins>step10()</ins>
    <ins>step11()</ins>

    <ins>local ensureMetrics = function()</ins>
<ins>        </ins><mov>currTotal = total(items)</mov>
<ins>        </ins><mov>currDouble = twice(currTotal)</mov>
<ins>        </ins><mov>currAffinity = score(currDouble)</mov>
<ins>    end</ins>
    <ins>ensureMetrics()</ins>
    succeedingDone(currTotal, currDouble, currAffinity)
end
`)
}

func TestPipeline_ChainedMethodCalleeCompatibility(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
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

		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn configure_app() {
    let mut flags = 0;
    let app = App::new()
        .arg(
            Arg::new("highlight-line")
                .long("highlight-line")
                .short('H')
                <del>.takes_value(true)</del>
        );
    finalize(flags);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn configure_app() {
    let mut flags = 0;
    let app = App::new()
        .arg<ins>(</ins>
<ins>            Arg::new("nonprintable-notation")</ins>
<ins>                .long("nonprintable-notation")</ins>
<ins>                .hide_default_value(true)</ins>
<ins>        )</ins>
        <ins>.arg</ins>(
            Arg::new("highlight-line")
                .long("highlight-line")
                .short('H')
        );
    finalize(flags);
}
`)
	})
}

func TestPipeline_SplitStatements(t *testing.T) {
	t.Run("Go", func(t *testing.T) {
		src := `package test

func f() {
	setupContext()
	if !condA() && condB() {
		action1()
	}
	finalizeContext()
}
`
		dst := `package test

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

		res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package test

func f() {
	setupContext()
	<del>if !</del><mov>condA()</mov> <del>&& condB() {</del>
<del>		action1()</del>
<del>	}</del>
	finalizeContext()
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package test

func f() {
	setupContext()
	<ins>if</ins> <mov>condA()</mov> <ins>|| !otherCheck() {</ins>
<ins>		return</ins>
<ins>	}</ins>
	<ins>if condB() {</ins>
<ins>		action2()</ins>
<ins>	}</ins>
	finalizeContext()
}
`)
	})

	t.Run("GoBidirectional", func(t *testing.T) {
		src := `package test

func f() {
	setupContext()
	res := checkA() || checkB()
	finalizeContext(res)
}
`
		dst := `package test

func f() {
	setupContext()
	if checkA() {
		return
	}
	other := checkB()
	res := other || defaultVal()
	finalizeContext(res)
}
`

		res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package test

func f() {
	setupContext()
	res := <mov>checkA()</mov> <del>|| checkB()</del>
	finalizeContext(res)
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package test

func f() {
	setupContext()
	<ins>if</ins> <mov>checkA()</mov> <ins>{</ins>
<ins>		return</ins>
<ins>	}</ins>
	<ins>other := checkB()</ins>
	res := <ins>other || defaultVal()</ins>
	finalizeContext(res)
}
`)
	})
}

func TestPipeline_IndentedBlockEvolution(t *testing.T) {
	t.Run("Python", func(t *testing.T) {
		src := `def process_records(flag: bool, count: int) -> None:
    total = 0
    if flag:
        total += 1
    else:
        if count > 0:
            handle_batch(count)
            total += count
        finish_records()
    record_metric(total)
`
		dst := `def process_records(flag: bool, count: int) -> None:
    total = 0
    if flag:
        total += 1
    else:
        if count > 0:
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
            total += count
        record_unchanged(count)
    record_metric(total)
`

		res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `def process_records(flag: bool, count: int) -> None:
    total = 0
    if flag:
        total += 1
    else:
        if count > 0:
            handle_batch(count)
            total += count
        <del>finish_records()</del>
    record_metric(total)
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `def process_records(flag: bool, count: int) -> None:
    total = 0
    if flag:
        total += 1
    else:
        if count > 0:
            <ins>if check_extra_threshold(count):</ins>
<ins>                split_and_process(count)</ins>
<ins>                log_debug_batch(count)</ins>
<ins>                record_entry(1)</ins>
<ins>                record_entry(2)</ins>
<ins>                record_entry(3)</ins>
<ins>                record_entry(4)</ins>
<ins>            elif check_secondary_threshold(count):</ins>
<ins>                record_fallback(count)</ins>
<ins>                apply_single_entry(count)</ins>
<ins>                record_entry(5)</ins>
<ins>                record_entry(6)</ins>
<ins>            else:</ins>
<ins>                notify_worker_pool(count)</ins>
<ins>                flush_intermediate_state(count)</ins>
            handle_batch(count)
            total += count
        <ins>record_unchanged(count)</ins>
    record_metric(total)
`)
	})
}

func TestPipeline_DefStatements(t *testing.T) {
	t.Run("Python", func(t *testing.T) {
		src := `def process(total_count: int, old_limit: int, name: str):
    res = 0
    return res
`
		dst := `def process(batch_size: str, new_limit: float, name: str):
    res = 0
    return res
`

		res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `def process(<del>total_count: int, old_limit: int,</del> name: str):
    res = 0
    return res
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `def process(<ins>batch_size: str, new_limit: float,</ins> name: str):
    res = 0
    return res
`)
	})

	t.Run("PythonStationaryLadder", func(t *testing.T) {
		src := `def evaluate_option():
    do_init()
    if x == 1:
        do_one()
    elif x == 3:
        do_three()
    do_done()
`
		dst := `def evaluate_option():
    do_init()
    if x == 1:
        do_one()
    elif x == 2:
        do_two()
    elif x == 3:
        do_three()
    do_done()
`

		res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `def evaluate_option():
    do_init()
    if x == 1:
        do_one()
    elif x == 3:
        do_three()
    do_done()
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `def evaluate_option():
    do_init()
    if x == 1:
        do_one()
    <ins>elif x == 2:</ins>
<ins>        do_two()</ins>
    elif x == 3:
        do_three()
    do_done()
`)
	})
}

func TestPipeline_MethodInvocationEvolution(t *testing.T) {
	t.Run("Java", func(t *testing.T) {
		src := `class Test {
    void testJava(int x) {
        switch (x) {
            case 1 -> push(format(1));
            case 2 -> push(paint(format(num2, spec, width, opt, config)));
            default -> unreachable();
        }
    }
}
`
		dst := `class Test {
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
`

		res, err := Run([]byte(src), []byte(dst), "test.java", "test.java", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `class Test {
    void testJava(int x) {
        switch (x) {
            case 1 -> push(format(1));
            case 2 -> push(paint(format(<upd>num2</upd>, spec, width, opt, config)));
            default -> unreachable();
        }
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `class Test {
    void testJava(int x) {
        switch (x) {
            case 1 -> push(format(1));
            case 2 -> <ins>{</ins>
                push(paint(format(<upd>new_num2</upd>, spec, width, opt, config)));
            <ins>}</ins>
            default -> unreachable();
        }
    }
}
`)
	})
}

func TestPipeline_ParameterDeclarationEvolution(t *testing.T) {
	t.Run("Java", func(t *testing.T) {
		src := `class Service {
    int process(int totalCount, double oldLimit, String name) {
        int res = 0;
        return res;
    }
}
`
		dst := `class Service {
    int process(long batchSize, float newLimit, String name) {
        int res = 0;
        return res;
    }
}
`

		res, err := Run([]byte(src), []byte(dst), "test.java", "test.java", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `class Service {
    int process(<del>int totalCount, double oldLimit,</del> String name) {
        int res = 0;
        return res;
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `class Service {
    int process(<ins>long batchSize, float newLimit,</ins> String name) {
        int res = 0;
        return res;
    }
}
`)
	})

	t.Run("Cpp", func(t *testing.T) {
		src := `int process(int totalCount, double oldLimit, const char* name) {
    int res = 0;
    return res;
}
`
		dst := `int process(long batchSize, float newLimit, const char* name) {
    int res = 0;
    return res;
}
`

		res, err := Run([]byte(src), []byte(dst), "test.cpp", "test.cpp", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `int process(<del>int totalCount, double oldLimit,</del> const char* name) {
    int res = 0;
    return res;
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `int process(<ins>long batchSize, float newLimit,</ins> const char* name) {
    int res = 0;
    return res;
}
`)
	})
}

func TestPipeline_FuncCallEvolution(t *testing.T) {
	t.Run("C", func(t *testing.T) {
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

		res, err := Run([]byte(src), []byte(dst), "test.c", "test.c", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `#include <stdio.h>
#include <stdlib.h>

void validate(const char *pattern) {
    if (!is_valid(pattern)) {
        <upd>printf</upd>("Invalid commit-regex: %s. Must be valid regex.\n", pattern);
        <del>exit(1);</del>
    }
    printf("Ready: %s\n", pattern);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `#include <stdio.h>
#include <stdlib.h>

void validate(const char *pattern) {
    if (!is_valid(pattern)) {
        <ins>fatal(</ins><upd>format_error</upd>("Invalid commit-regex: %s. Must be valid regex.\n", pattern)<ins>)</ins>;
    }
    printf("Ready: %s\n", pattern);
}
`)
	})
}

func TestPipeline_NamespaceUsingDeclaration(t *testing.T) {
	t.Run("Cpp", func(t *testing.T) {
		src := `void setup() {
    int a = 1;
    int b = 2;
}

namespace test_env {
    void init() {}
    using foo::bar::baz;
    void teardown() {}
}
`
		dst := `void setup() {
    int a = 1;
    int b = 2;
    int c = 3;
    int d = 4;
    int e = 5;
    int f = 6;
}

namespace test_env {
    void init() {}
    using bar::baz;
    void teardown() {}
}
`

		res, err := Run([]byte(src), []byte(dst), "test.cpp", "test.cpp", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `void setup() {
    int a = 1;
    int b = 2;
}

namespace test_env {
    void init() {}
    using <del>foo::</del>bar::baz;
    void teardown() {}
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `void setup() {
    int a = 1;
    int b = 2;
    <ins>int c = 3;</ins>
    <ins>int d = 4;</ins>
    <ins>int e = 5;</ins>
    <ins>int f = 6;</ins>
}

namespace test_env {
    void init() {}
    using bar::baz;
    void teardown() {}
}
`)
	})
}

func TestPipeline_TemplateCallAndRangeFor(t *testing.T) {
	t.Run("Cpp", func(t *testing.T) {
		src := `#include <vector>

void process() {
    int start = 0;
    std::vector<int> items = {1, 2, 3};
    for (const auto& val : items) {
        start += val;
    }
    if (int count = items.size(); count > 0) {
        start += count;
    }
    int end = 100;
}
`
		dst := `#include <vector>

void process() {
    int start = 0;
    std::vector<int> items = {1, 2, 3};
    for (const auto& val : items) {
        start += val * 2;
    }
    if (int count = items.size(); count > 0) {
        start += count;
    }
    int end = 100;
}
`

		res, err := Run([]byte(src), []byte(dst), "test.cpp", "test.cpp", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `#include <vector>

void process() {
    int start = 0;
    std::vector<int> items = {1, 2, 3};
    for (const auto& val : items) {
        start += val;
    }
    if (int count = items.size(); count > 0) {
        start += count;
    }
    int end = 100;
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `#include <vector>

void process() {
    int start = 0;
    std::vector<int> items = {1, 2, 3};
    for (const auto& val : items) {
        start += val <ins>* 2</ins>;
    }
    if (int count = items.size(); count > 0) {
        start += count;
    }
    int end = 100;
}
`)
	})
}

func TestPipeline_BlockWrappedCaseClauseMatching(t *testing.T) {
	t.Run("TypeScript", func(t *testing.T) {
		src := `function testTS(x: number) {
    switch (x) {
        case 1:
            return push(format(1));
        case 2:
            return push(paint(format(num2, spec, width, opt, config)));
        default:
            return unreachable();
    }
}
`
		dst := `function testTS(x: number) {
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
`

		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function testTS(x: number) {
    switch (x) {
        case 1:
            return push(format(1));
        case 2:
            return push(paint(format(<upd>num2</upd>, spec, width, opt, config)));
        default:
            return unreachable();
    }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function testTS(x: number) {
    switch (x) {
        case 1:
            return push(format(1));
        case 2: <ins>{</ins>
            return push(paint(format(<upd>new_num2</upd>, spec, width, opt, config)));
        <ins>}</ins>
        default:
            return unreachable();
    }
}
`)
	})
}

func TestPipeline_ParameterDeclarationEvolution_TypeScript(t *testing.T) {
	t.Run("TypeScript", func(t *testing.T) {
		src := `function process(totalCount: number, oldLimit: number, name: string): number {
    let res = 0;
    return res;
}
`
		dst := `function process(batchSize: string, newLimit: boolean, name: string): number {
    let res = 0;
    return res;
}
`

		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function process(<del>totalCount: number, oldLimit: number,</del> name: string): number {
    let res = 0;
    return res;
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function process(<ins>batchSize: string, newLimit: boolean,</ins> name: string): number {
    let res = 0;
    return res;
}
`)
	})
}

func TestPipeline_RollupMatchedContainers_ElseClause(t *testing.T) {
	t.Run("JavaScript", func(t *testing.T) {
		src := `function processRecords(flag, count) {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            handleBatch(count);
            total += count;
        }
        finishRecords();
    }
    recordMetric(total);
}
`
		dst := `function processRecords(flag, count) {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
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
            total += count;
        }
        recordUnchanged(count);
    }
    recordMetric(total);
}
`

		res, err := Run([]byte(src), []byte(dst), "test.js", "test.js", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function processRecords(flag, count) {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            handleBatch(count);
            total += count;
        }
        <del>finishRecords();</del>
    }
    recordMetric(total);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function processRecords(flag, count) {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            <ins>if (checkExtraThreshold(count)) {</ins>
<ins>                splitAndProcess(count);</ins>
<ins>                logDebugBatch(count);</ins>
<ins>                recordEntry(1);</ins>
<ins>                recordEntry(2);</ins>
<ins>                recordEntry(3);</ins>
<ins>                recordEntry(4);</ins>
<ins>            } else if (checkSecondaryThreshold(count)) {</ins>
<ins>                recordFallback(count);</ins>
<ins>                applySingleEntry(count);</ins>
<ins>                recordEntry(5);</ins>
<ins>                recordEntry(6);</ins>
<ins>            } else {</ins>
<ins>                notifyWorkerPool(count);</ins>
<ins>                flushIntermediateState(count);</ins>
<ins>            }</ins>
            handleBatch(count);
            total += count;
        }
        <ins>recordUnchanged(count);</ins>
    }
    recordMetric(total);
}
`)
	})

	t.Run("TypeScript", func(t *testing.T) {
		src := `function processRecords(flag: boolean, count: number): void {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            handleBatch(count);
            total += count;
        }
        finishRecords();
    }
    recordMetric(total);
}
`
		dst := `function processRecords(flag: boolean, count: number): void {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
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
            total += count;
        }
        recordUnchanged(count);
    }
    recordMetric(total);
}
`

		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function processRecords(flag: boolean, count: number): void {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            handleBatch(count);
            total += count;
        }
        <del>finishRecords();</del>
    }
    recordMetric(total);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function processRecords(flag: boolean, count: number): void {
    let total = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            <ins>if (checkExtraThreshold(count)) {</ins>
<ins>                splitAndProcess(count);</ins>
<ins>                logDebugBatch(count);</ins>
<ins>                recordEntry(1);</ins>
<ins>                recordEntry(2);</ins>
<ins>                recordEntry(3);</ins>
<ins>                recordEntry(4);</ins>
<ins>            } else if (checkSecondaryThreshold(count)) {</ins>
<ins>                recordFallback(count);</ins>
<ins>                applySingleEntry(count);</ins>
<ins>                recordEntry(5);</ins>
<ins>                recordEntry(6);</ins>
<ins>            } else {</ins>
<ins>                notifyWorkerPool(count);</ins>
<ins>                flushIntermediateState(count);</ins>
<ins>            }</ins>
            handleBatch(count);
            total += count;
        }
        <ins>recordUnchanged(count);</ins>
    }
    recordMetric(total);
}
`)
	})

	t.Run("Zig", func(t *testing.T) {
		src := `fn process_records(flag: bool, count: i32) void {
    var total: i32 = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            handle_batch(count);
            total += count;
        }
        finish_records();
    }
    record_metric(total);
}
`
		dst := `fn process_records(flag: bool, count: i32) void {
    var total: i32 = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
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
            total += count;
        }
        record_unchanged(count);
    }
    record_metric(total);
}
`

		res, err := Run([]byte(src), []byte(dst), "test.zig", "test.zig", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn process_records(flag: bool, count: i32) void {
    var total: i32 = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            handle_batch(count);
            total += count;
        }
        <del>finish_records();</del>
    }
    record_metric(total);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn process_records(flag: bool, count: i32) void {
    var total: i32 = 0;
    if (flag) {
        total += 1;
    } else {
        if (count > 0) {
            <ins>switch (as_singleton_list(count)) {</ins>
<ins>                1 => {</ins>
<ins>                    var split = split_records(count);</ins>
<ins>                    if (split > 1) {</ins>
<ins>                        process_all(&split);</ins>
<ins>                    } else {</ins>
<ins>                        record_fallback(count);</ins>
<ins>                    }</ins>
<ins>                },</ins>
<ins>                else => {</ins>
<ins>                    record_fallback(count);</ins>
<ins>                },</ins>
<ins>            }</ins>
            handle_batch(count);
            total += count;
        }
        <ins>record_unchanged(count);</ins>
    }
    record_metric(total);
}
`)
	})
}

func TestPipeline_SameLineParameterDeclarationMoves(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `fn format_and_paint<'a>(
    format_data: &[PlaceholderData<'a>],
    style: &Style,
) {}
`
		dst := `fn format_and_paint<'a>(
    line_numbers_data: &'a NumbersData,
    style: &Style,
) {}
`

		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn format_and_paint<'a>(
    <del>format_data: &[PlaceholderData<'a>],</del>
    style: &Style,
) {}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn format_and_paint<'a>(
    <ins>line_numbers_data: &'a NumbersData,</ins>
    style: &Style,
) {}
`)
	})

	t.Run("TypeScript", func(t *testing.T) {
		src := `function formatAndPaint(
    formatData: Array<string>,
    style: Style,
) {}
`
		dst := `function formatAndPaint(
    lineNumbersData: string,
    style: Style,
) {}
`

		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function formatAndPaint(
    <del>formatData: Array<string>,</del>
    style: Style,
) {}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function formatAndPaint(
    <ins>lineNumbersData: string,</ins>
    style: Style,
) {}
`)
	})

	t.Run("Java", func(t *testing.T) {
		src := `class Test {
    void formatAndPaint(
        List<String> formatData,
        Style style
    ) {}
}
`
		dst := `class Test {
    void formatAndPaint(
        String lineNumbersData,
        Style style
    ) {}
}
`

		res, err := Run([]byte(src), []byte(dst), "test.java", "test.java", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `class Test {
    void formatAndPaint(
        <del>List<String> formatData,</del>
        Style style
    ) {}
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `class Test {
    void formatAndPaint(
        <ins>String lineNumbersData,</ins>
        Style style
    ) {}
}
`)
	})

	t.Run("Zig", func(t *testing.T) {
		src := `fn formatAndPaint(
    format_data: []const u8,
    style: Style,
) void {}
`
		dst := `fn formatAndPaint(
    line_numbers_data: u8,
    style: Style,
) void {}
`

		res, err := Run([]byte(src), []byte(dst), "test.zig", "test.zig", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn formatAndPaint(
    <del>format_data: []const u8,</del>
    style: Style,
) void {}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn formatAndPaint(
    <ins>line_numbers_data: u8,</ins>
    style: Style,
) void {}
`)
	})
}

func TestPipeline_LocalVarDeclarationTheftRecovery(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `fn set_widths() {
    opt.available_terminal_width = Term::stdout().size().1;
    let empty_builtin_features = HashMap::new();
}
`
		dst := `fn set_widths() {
    let term_stdout = Term::stdout();
    opt.available_terminal_width = term_stdout.size().1;
}
`
		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn set_widths() {
    opt.available_terminal_width = <mov>Term::stdout()</mov><del>.</del>size().1;
    <del>let empty_builtin_features = HashMap::new();</del>
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn set_widths() {
    <ins>let term_stdout = </ins><mov>Term::stdout()</mov><ins>;</ins>
    opt.available_terminal_width = <ins>term_stdout.</ins>size().1;
}
`)
	})

	t.Run("Go", func(t *testing.T) {
		src := `package main

func setWidths() {
	opt.availableTerminalWidth = TermStdout().size().one
	emptyBuiltinFeatures := HashMapNew()
}
`
		dst := `package main

func setWidths() {
	termStdout := TermStdout()
	opt.availableTerminalWidth = termStdout.size().one
}
`
		res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func setWidths() {
	opt.availableTerminalWidth = <mov>TermStdout()</mov><del>.</del>size().one
	<del>emptyBuiltinFeatures := HashMapNew()</del>
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func setWidths() {
	<ins>termStdout :=</ins> <mov>TermStdout()</mov>
	opt.availableTerminalWidth = <ins>termStdout.</ins>size().one
}
`)
	})

	t.Run("TypeScript", func(t *testing.T) {
		src := `function setWidths() {
    opt.availableTerminalWidth = Term.stdout().size().one;
    const emptyBuiltinFeatures = HashMap.create();
}
`
		dst := `function setWidths() {
    const termStdout = Term.stdout();
    opt.availableTerminalWidth = termStdout.size().one;
}
`
		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function setWidths() {
    opt.availableTerminalWidth = <mov>Term.stdout()</mov><del>.</del>size().one;
    <del>const emptyBuiltinFeatures = HashMap.create();</del>
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function setWidths() {
    <ins>const termStdout = </ins><mov>Term.stdout()</mov><ins>;</ins>
    opt.availableTerminalWidth = <ins>termStdout.</ins>size().one;
}
`)
	})
}

func TestPipeline_RecoverCohortSiblings_UnqualifiedUseDeclaration(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `pub mod integration_test_utils {
    use bytelines::ByteLines;
    use itertools;
    use crate::ansi;

    pub fn make_options() -> i32 {
        let default_limit = 42;
        default_limit
    }
}
`
		dst := `use bytelines::ByteLines;
use itertools;
use crate::ansi;

pub fn make_options() -> i32 {
    let default_limit = 42;
    default_limit
}
`

		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `<del>pub mod integration_test_utils {</del>
    <mov>use bytelines::ByteLines;</mov>
    <mov>use itertools;</mov>
    <mov>use crate::ansi;</mov>

    <mov>pub fn make_options() -> i32 {</mov>
<mov>        let default_limit = 42;</mov>
<mov>        default_limit</mov>
<mov>    }</mov>
<del>}</del>
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<mov>use bytelines::ByteLines;</mov>
<mov>use itertools;</mov>
<mov>use crate::ansi;</mov>

<mov>pub fn make_options() -> i32 {</mov>
<mov>    let default_limit = 42;</mov>
<mov>    default_limit</mov>
<mov>}</mov>
`)
	})

	t.Run("Cpp", func(t *testing.T) {
		src := `namespace integration_test_utils {
    using std::string;
    using std::vector;
    using std::map;

    int make_options() {
        int default_limit = 42;
        return default_limit;
    }
}
`
		dst := `using std::string;
using std::vector;
using std::map;

int make_options() {
    int default_limit = 42;
    return default_limit;
}
`

		res, err := Run([]byte(src), []byte(dst), "test.cpp", "test.cpp", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `<del>namespace integration_test_utils {</del>
    <mov>using std::string;</mov>
    <mov>using std::vector;</mov>
    <mov>using std::map;</mov>

    <mov>int make_options() {</mov>
<mov>        int default_limit = 42;</mov>
<mov>        return default_limit;</mov>
<mov>    }</mov>
<del>}</del>
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<mov>using std::string;</mov>
<mov>using std::vector;</mov>
<mov>using std::map;</mov>

<mov>int make_options() {</mov>
<mov>    int default_limit = 42;</mov>
<mov>    return default_limit;</mov>
<mov>}</mov>
`)
	})

	t.Run("TypeScript", func(t *testing.T) {
		src := `namespace integration_test_utils {
    import ByteLines = bytelines.ByteLines;
    import ansi = crate.ansi;
    import itertools = crate.itertools;

    export function make_options(): number {
        let default_limit = 42;
        return default_limit;
    }
}
`
		dst := `import ByteLines = bytelines.ByteLines;
import ansi = crate.ansi;
import itertools = crate.itertools;

export function make_options(): number {
    let default_limit = 42;
    return default_limit;
}
`

		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `<del>namespace integration_test_utils {</del>
    <mov>import ByteLines = bytelines.ByteLines;</mov>
    <mov>import ansi = crate.ansi;</mov>
    <mov>import itertools = crate.itertools;</mov>

    <mov>export function make_options(): number {</mov>
<mov>        let default_limit = 42;</mov>
<mov>        return default_limit;</mov>
<mov>    }</mov>
<del>}</del>
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<mov>import ByteLines = bytelines.ByteLines;</mov>
<mov>import ansi = crate.ansi;</mov>
<mov>import itertools = crate.itertools;</mov>

<mov>export function make_options(): number {</mov>
<mov>    let default_limit = 42;</mov>
<mov>    return default_limit;</mov>
<mov>}</mov>
`)
	})

	t.Run("Python", func(t *testing.T) {
		src := `class IntegrationTestUtils:
    from os import path
    import itertools
    from sys import version

    def make_options():
        default_limit = 42
        return default_limit
`
		dst := `from os import path
import itertools
from sys import version

def make_options():
    default_limit = 42
    return default_limit
`

		res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `<del>class IntegrationTestUtils:</del>
    <mov>from os import path</mov>
    <mov>import itertools</mov>
    <mov>from sys import version</mov>

    <mov>def make_options():</mov>
<mov>        default_limit = 42</mov>
<mov>        return default_limit</mov>
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<mov>from os import path</mov>
<mov>import itertools</mov>
<mov>from sys import version</mov>

<mov>def make_options():</mov>
<mov>    default_limit = 42</mov>
<mov>    return default_limit</mov>
`)
	})
}

func TestPipeline_ChainedMethodCall_WrapperUpdateTheft(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `fn render_lines() {
    let style = compute_style();
    let _ = Config {
        visible_lines: match self.matches.contains_id("diff") && self.matches.get_flag("diff") {
            _ => None,
        },
    };
    self.flush_buffer();
}
`
		dst := `fn render_lines() {
    let style = compute_style();
    let _ = Config {
        visible_lines: match self.matches.try_contains_id("diff").unwrap_or_default()
            && self.matches.get_flag("diff")
        {
            _ => None,
        },
    };
    self.flush_buffer();
}
`
		res, err := Run([]byte(src), []byte(dst), "app.rs", "app.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn render_lines() {
    let style = compute_style();
    let _ = Config {
        visible_lines: match self.matches.<upd>contains_id</upd>("diff") && self.matches.get_flag("diff") {
            _ => None,
        },
    };
    self.flush_buffer();
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `fn render_lines() {
    let style = compute_style();
    let _ = Config {
        visible_lines: match self.matches.<upd>try_contains_id</upd>("diff")<ins>.unwrap_or_default()</ins>
            && self.matches.get_flag("diff")
        {
            _ => None,
        },
    };
    self.flush_buffer();
}
`)
	})

	t.Run("Go", func(t *testing.T) {
		src := `package main

func renderLines() {
	style := computeStyle()
	_ = Config{
		VisibleLines: self.Matches.ContainsID("diff") && self.Matches.GetFlag("diff"),
	}
	self.flushBuffer()
}
`
		dst := `package main

func renderLines() {
	style := computeStyle()
	_ = Config{
		VisibleLines: self.Matches.TryContainsID("diff").UnwrapOrDefault() && self.Matches.GetFlag("diff"),
	}
	self.flushBuffer()
}
`
		res, err := Run([]byte(src), []byte(dst), "app.go", "app.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package main

func renderLines() {
	style := computeStyle()
	_ = Config{
		VisibleLines: self.Matches.<upd>ContainsID</upd>("diff") && self.Matches.GetFlag("diff"),
	}
	self.flushBuffer()
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package main

func renderLines() {
	style := computeStyle()
	_ = Config{
		VisibleLines: self.Matches.<upd>TryContainsID</upd>("diff")<ins>.UnwrapOrDefault()</ins> && self.Matches.GetFlag("diff"),
	}
	self.flushBuffer()
}
`)
	})

	t.Run("Lua", func(t *testing.T) {
		src := `local function render_lines()
    local style = compute_style()
    local config = {
        visible_lines = self.matches:contains_id("diff") and self.matches:get_flag("diff"),
    }
    self:flush_buffer()
end
`
		dst := `local function render_lines()
    local style = compute_style()
    local config = {
        visible_lines = self.matches:try_contains_id("diff"):unwrap_or_default() and self.matches:get_flag("diff"),
    }
    self:flush_buffer()
end
`
		res, err := Run([]byte(src), []byte(dst), "app.lua", "app.lua", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `local function render_lines()
    local style = compute_style()
    local config = {
        visible_lines = self.matches:<upd>contains_id</upd>("diff") and self.matches:get_flag("diff"),
    }
    self:flush_buffer()
end
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `local function render_lines()
    local style = compute_style()
    local config = {
        visible_lines = self.matches:<upd>try_contains_id</upd>("diff")<ins>:unwrap_or_default()</ins> and self.matches:get_flag("diff"),
    }
    self:flush_buffer()
end
`)
	})
}

func TestPipeline_Rust_ScopedUseListModification(t *testing.T) {
	src := `use std::collections::HashSet;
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
`
	dst := `use std::collections::HashSet;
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
`
	res, err := Run([]byte(src), []byte(dst), "app.rs", "app.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `use std::collections::HashSet;
use std::env;
use std::path::{Path, PathBuf};
<del>use std::str::FromStr;</del>

use atty::{self, Stream};

use crate::{
    clap_app,
    config::{get_args_from_config_file, <upd>get_args_from_env_var</upd>},
};
use clap::ArgMatches;
use console::Term;

pub fn execute_app() -> bool {
    clap_app();
    true
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `use std::collections::HashSet;
use std::env;
use std::path::{Path, PathBuf};

use atty::{self, Stream};

use crate::{
    clap_app,
    config::{get_args_from_config_file, <ins>get_args_from_env_opts_var,</ins> <upd>get_args_from_env_vars</upd>},
};
use clap::ArgMatches;
use console::Term;

pub fn execute_app() -> bool {
    clap_app();
    true
}
`)
}

func TestPipeline_InlinedVar_BinaryChain_NoSpuriousMoves(t *testing.T) {
	src := `package main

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
`

	dst := `package main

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
`

	res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package main

func check(r *Rules, n1 *Node) {
	var isIgnored bool
	<del>isStmtOrDecl := (r != nil && (r.IsStatement(n1.Type) || r.IsDeclaration(n1.Type))) ||</del>
<del>		(r == nil && (rules.IsStatement(n1.Type) || rules.IsDeclaration(n1.Type)))</del>
	if r != nil {
		isIgnored = r.IsDelimiter(n1.Type, n1.Label) ||
			r.IsOperatorLiteral(n1.Type) || r.IsIdentifier(n1.Type) ||
			(r.IsWrapper(n1.Type) && !<del>isStmtOrDecl</del>) || r.IsBlock(n1.Type) || r.IsFlattened(n1.Type) ||
			r.IsPunctuation(n1.Type) || r.IsPunctuation(n1.Label)
	} else {
		isIgnored = rules.IsDelimiter(n1.Type, n1.Label) ||
			rules.IsOperatorLiteral(n1.Type) || rules.IsIdentifier(n1.Type) ||
			(rules.IsWrapper(n1.Type) && !<del>isStmtOrDecl</del>) || rules.IsBlock(n1.Type) || rules.IsFlattened(n1.Type) ||
			rules.IsPunctuation(n1.Type) || rules.IsPunctuation(n1.Label)
	}
}
`

	expectedRight := `package main

func check(r *Rules, n1 *Node) {
	var isIgnored bool
	if r != nil {
		isIgnored = r.IsDelimiter(n1.Type, n1.Label) ||
			r.IsOperatorLiteral(n1.Type) || r.IsIdentifier(n1.Type) ||
			(r.IsWrapper(n1.Type) && !<ins>r.IsStatement(n1.Type) && !r.IsDeclaration(n1.Type)</ins>) ||
			r.IsBlock(n1.Type) || r.IsFlattened(n1.Type) ||
			r.IsPunctuation(n1.Type) || r.IsPunctuation(n1.Label)
	} else {
		isIgnored = rules.IsDelimiter(n1.Type, n1.Label) ||
			rules.IsOperatorLiteral(n1.Type) || rules.IsIdentifier(n1.Type) ||
			(rules.IsWrapper(n1.Type) && !<ins>rules.IsStatement(n1.Type) && !rules.IsDeclaration(n1.Type)</ins>) ||
			rules.IsBlock(n1.Type) || rules.IsFlattened(n1.Type) ||
			rules.IsPunctuation(n1.Type) || rules.IsPunctuation(n1.Label)
	}
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_InlinedVar_BinaryChain_Rust(t *testing.T) {
	src := `fn check(r: Option<&Rules>, n: &Node) {
	let is_stmt_or_decl = (r.is_some() && (is_stmt(n) || is_decl(n))) ||
		(r.is_none() && (is_stmt_legacy(n) || is_decl_legacy(n)));
	let is_ignored = is_delim(n) || is_op(n) || is_ident(n) ||
		(is_wrapper(n) && !is_stmt_or_decl) || is_block(n) || is_punct(n);
}
`

	dst := `fn check(r: Option<&Rules>, n: &Node) {
	let is_ignored = is_delim(n) || is_op(n) || is_ident(n) ||
		(is_wrapper(n) && !is_stmt(n) && !is_decl(n)) || is_block(n) || is_punct(n);
}
`

	res, err := Run([]byte(src), []byte(dst), "a.rs", "b.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `fn check(r: Option<&Rules>, n: &Node) {
	<del>let is_stmt_or_decl = (r.is_some() && (is_stmt(n) || is_decl(n))) ||</del>
<del>		(r.is_none() && (is_stmt_legacy(n) || is_decl_legacy(n)));</del>
	let is_ignored = is_delim(n) || is_op(n) || is_ident(n) ||
		(is_wrapper(n) && !<del>is_stmt_or_decl</del>) || is_block(n) || is_punct(n);
}
`

	expectedRight := `fn check(r: Option<&Rules>, n: &Node) {
	let is_ignored = is_delim(n) || is_op(n) || is_ident(n) ||
		(is_wrapper(n) && !<ins>is_stmt(n) && !is_decl(n)</ins>) || is_block(n) || is_punct(n);
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_RustTraitImplNameTheft(t *testing.T) {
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
	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `<del>impl<T: Clone> From<Vec<T>> for AlphaList<T> {</del>
<del>    fn from(items: Vec<T>) -> Self {</del>
<del>        let len = items.len();</del>
<del>        Self { items, len }</del>
<del>    }</del>
<del>}</del>

impl<T: Clone> From<Vec<T>> for BetaList<T> {
    fn from(items: Vec<T>) -> Self {
        let count = items.len();
        Self { items, count }
    }
}
`

	expectedRight := `<ins>impl<T: Debug> Into<Vec<T>> for GammaList<T> {</ins>
<ins>    fn into(self) -> Vec<T> {</ins>
<ins>        self.raw.into_iter().filter(|x| !format!("{:?}", x).is_empty()).collect()</ins>
<ins>    }</ins>
<ins>}</ins>

impl<T: Clone> From<Vec<T>> for BetaList<T> {
    fn from(items: Vec<T>) -> Self {
        let count = items.len();
        Self { items, count }
    }
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_RustGenericImplMethodRewrite(t *testing.T) {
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
	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `impl<T: <upd>Clone</upd>> From<Vec<T>> for AlphaList<T> {
    fn from(<del>items: Vec<T></del>) -> Self {
        <del>let mut buf = Vec::new();</del>
        <del>for x in items {</del>
<del>            buf.push(x);</del>
<del>        }</del>
        <del>Self(buf)</del>
    }
}

impl<T: <upd>Clone</upd>> From<Vec<T>> for BetaList<T> {
    fn from(<del>items: Vec<T></del>) -> Self {
        <del>let mut out = Vec::new();</del>
        <del>for x in items {</del>
<del>            out.push(x);</del>
<del>        }</del>
        <del>Self(out)</del>
    }
}
`

	expectedRight := `impl<T: <upd>Debug</upd>> From<Vec<T>> for AlphaList<T> {
    fn from(<ins>raw: &[T]</ins>) -> Self {
        <ins>Self::build(raw, true)</ins>
    }
}

impl<T: <upd>Debug</upd>> From<Vec<T>> for BetaList<T> {
    fn from(<ins>raw: &[T]</ins>) -> Self {
        <ins>Self::create(raw, 0)</ins>
    }
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_LuaModuleMethodDeclarationNames(t *testing.T) {
	src := `local M = {}

function M.encode(tbl, opts)
    local out = {}
    return out
end

function M:send(msg)
    self.socket:write(msg)
end
`
	dst := `local M = {}

function M.encode(payload, config)
    local serialized = json.stringify(payload)
    return serialized
end

function M:send(packet, flags)
    self.transport:flush(packet, flags)
end
`
	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `local M = {}

function M.encode(<del>tbl, opts</del>)
    local <upd>out</upd> = <del>{}</del>
    return <upd>out</upd>
end

function M:send(<del>msg</del>)
    self.<upd>socket:write(msg)</upd>
end
`

	expectedRight := `local M = {}

function M.encode(<ins>payload, config</ins>)
    local <upd>serialized</upd> = <ins>json.stringify(payload)</ins>
    return <upd>serialized</upd>
end

function M:send(<ins>packet, flags</ins>)
    self.<upd>transport:flush</upd>(<ins>packet,</ins> <upd>flags</upd>)
end
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_ForLoopInitVarTheft_Companion(t *testing.T) {
	src := []byte(`package p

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
`)
	dst := []byte(`package p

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
`)

	res, err := Run(src, dst, "main.go", "main.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeHighlights: true,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// dstDepth := 0 must be deleted, not moved into s := 0
	testutil.AssertTagged(t, string(src), toTestSpans(res.Envelope.LeftHighlights), `package p

func f() bool {
	<del>dstDepth := 0</del>
	<del>for dstDepth < 3 {</del>
<del>		dstDepth++</del>
<del>	}</del>

	<mov1>isStationaryPos := true</mov1>
	<mov>if </mov><mUpd>cond</mUpd><mov> {</mov>
		<mov>if isStationaryPos {</mov>
<mov>			return true</mov>
<mov>		}</mov>
		<mov>if otherCond {</mov>
<mov>			return true</mov>
<mov>		}</mov>
	<mov>}</mov>
	return false
}
`)

	testutil.AssertTagged(t, string(dst), toTestSpans(res.Envelope.RightHighlights), `package p

func f() bool {
	<ins>for totalDepth := 1; totalDepth <= 6; totalDepth++ {</ins>
		<ins>for s := 0; s <= totalDepth; s++ {</ins>
			<mov>if </mov><mUpd>cond2</mUpd><mov> {</mov>
				<mov1>isStationaryPos := true</mov1>
				<mov>if isStationaryPos {</mov>
<mov>					return true</mov>
<mov>				}</mov>
				<mov>if otherCond {</mov>
<mov>					return true</mov>
<mov>				}</mov>
			<mov>}</mov>
		<ins>}</ins>
	<ins>}</ins>
	return false
}
`)
}

func TestPipeline_PythonUnrelatedAssignmentTheft_Companion(t *testing.T) {
	t.Run("PythonIsomorphicRHS", func(t *testing.T) {
		src := `def set_widths(opt, config):
    apply_defaults(opt, config)
    opt.available_terminal_width = Term.stdout().size().one
    empty_builtin_features = HashMap.create()
    validate_bounds(opt)
`
		dst := `def set_widths(opt, config):
    apply_defaults(opt, config)
    term_stdout = Term.stdout()
    opt.available_terminal_width = term_stdout.size().one
    validate_bounds(opt)
`

		res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `def set_widths(opt, config):
    apply_defaults(opt, config)
    opt.available_terminal_width = <mov>Term.stdout()</mov><del>.</del>size().one
    <del>empty_builtin_features = HashMap.create()</del>
    validate_bounds(opt)
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `def set_widths(opt, config):
    apply_defaults(opt, config)
    <ins>term_stdout =</ins> <mov>Term.stdout()</mov>
    opt.available_terminal_width = <ins>term_stdout.</ins>size().one
    validate_bounds(opt)
`)
	})

	t.Run("GoPlainAssignment", func(t *testing.T) {
		src := `package p

func setWidths(opt *Opts, config *Config) {
	applyDefaults(opt, config)
	opt.availableTerminalWidth = Term.Stdout().Size().One
	emptyBuiltinFeatures = HashMap.Create()
	validateBounds(opt)
}
`
		dst := `package p

func setWidths(opt *Opts, config *Config) {
	applyDefaults(opt, config)
	termStdout = Term.Stdout()
	opt.availableTerminalWidth = termStdout.Size().One
	validateBounds(opt)
}
`

		res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `package p

func setWidths(opt *Opts, config *Config) {
	applyDefaults(opt, config)
	opt.availableTerminalWidth = <mov>Term.Stdout()</mov><del>.</del>Size().One
	<del>emptyBuiltinFeatures = HashMap.Create()</del>
	validateBounds(opt)
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package p

func setWidths(opt *Opts, config *Config) {
	applyDefaults(opt, config)
	<ins>termStdout =</ins> <mov>Term.Stdout()</mov>
	opt.availableTerminalWidth = <ins>termStdout.</ins>Size().One
	validateBounds(opt)
}
`)
	})
}

func TestPipeline_TopDown_ClosureAndSiblingDriftMonotonicity(t *testing.T) {
	t.Run("ClosureDeletion_SiblingCompositeLiterals", func(t *testing.T) {
		src := `package main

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
`
		dst := `package main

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
`
		res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		expectedLeft := `package main

func runSuite(t *testing.T) {
	setupSuite()
	t.Run("subtest", func(t *testing.T) {
		<del>t.Skip("skipping")</del>
		assertPairs(
			Item{A: "x", B: "<upd>old</upd>", C: 1},
			Item{A: "x", B: "<upd>old</upd>", C: 1},
		)
	})
	teardownSuite()
}
`
		expectedRight := `package main

func runSuite(t *testing.T) {
	setupSuite()
	t.Run("subtest", func(t *testing.T) {
		assertPairs(
			Item{A: "x", B: "<upd>new</upd>", C: 1},
			Item{A: "x", B: "<upd>new</upd>", C: 1},
		)
	})
	teardownSuite()
}
`
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
	})

	t.Run("CallArgumentDeletion_SiblingCompositeLiterals", func(t *testing.T) {
		src := `package main

func verifyItems() {
	setup()
	call(
		del(),
		Item{A: "x", B: "old", C: 1},
		Item{A: "x", B: "old", C: 1},
	)
	teardown()
}
`
		dst := `package main

func verifyItems() {
	setup()
	call(
		Item{A: "x", B: "new", C: 1},
		Item{A: "x", B: "new", C: 1},
	)
	teardown()
}
`
		res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		expectedLeft := `package main

func verifyItems() {
	setup()
	call(
		<del>del(),</del>
		Item{A: "x", B: "<upd>old</upd>", C: 1},
		Item{A: "x", B: "<upd>old</upd>", C: 1},
	)
	teardown()
}
`
		expectedRight := `package main

func verifyItems() {
	setup()
	call(
		Item{A: "x", B: "<upd>new</upd>", C: 1},
		Item{A: "x", B: "<upd>new</upd>", C: 1},
	)
	teardown()
}
`
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
	})

	t.Run("BlockStatementDeletion_SiblingCalls", func(t *testing.T) {
		src := `package main

func processAll() {
	setup()
	del()
	foo(Item{A: "x", B: "old", C: 1})
	foo(Item{A: "x", B: "old", C: 1})
	teardown()
}
`
		dst := `package main

func processAll() {
	setup()
	foo(Item{A: "x", B: "new", C: 1})
	foo(Item{A: "x", B: "new", C: 1})
	teardown()
}
`
		res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		expectedLeft := `package main

func processAll() {
	setup()
	<del>del()</del>
	foo(Item{A: "x", B: "<upd>old</upd>", C: 1})
	foo(Item{A: "x", B: "<upd>old</upd>", C: 1})
	teardown()
}
`
		expectedRight := `package main

func processAll() {
	setup()
	foo(Item{A: "x", B: "<upd>new</upd>", C: 1})
	foo(Item{A: "x", B: "<upd>new</upd>", C: 1})
	teardown()
}
`
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
	})
}

func TestPipeline_Lua_NestedCallUnwrap_IfElse(t *testing.T) {
	src := `describe('nvim_get_runtime_file', function()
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
`
	dst := `describe('nvim_get_runtime_file', function()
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
`

	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `describe('nvim_get_runtime_file', function()
  <del>local p = t.fix_slashes</del>
  it('can find files', function()
    local val = api.nvim_get_runtime_file('autoload/remote/*.vim', true)
    if endswith(val[1], 'define.vim') then
      ok(endswith(<del>p(</del>val[1]<del>)</del>, 'autoload/remote/define.vim'))
      ok(endswith(<del>p(</del>val[2]<del>)</del>, 'autoload/remote/host.vim'))
    else
      ok(endswith(<del>p(</del>val[1]<del>)</del>, 'autoload/remote/host.vim'))
      ok(endswith(<del>p(</del>val[2]<del>)</del>, 'autoload/remote/define.vim'))
    end
    eq(2, #val)
  end)
end)
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
}

func TestPipeline_Go_NestedCallUnwrap(t *testing.T) {
	src := `package main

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
`
	dst := `package main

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
`

	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package main

func verifyPaths(val []string) {
	<del>p := fixSlashes</del>
	if endswith(val[1], "define.vim") {
		ok(endswith(<del>p(</del>val[1]<del>)</del>, "autoload/remote/define.vim"))
		ok(endswith(<del>p(</del>val[2]<del>)</del>, "autoload/remote/host.vim"))
	} else {
		ok(endswith(<del>p(</del>val[1]<del>)</del>, "autoload/remote/host.vim"))
		ok(endswith(<del>p(</del>val[2]<del>)</del>, "autoload/remote/define.vim"))
	}
	println(len(val))
}
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
}

func TestPipeline_Lua_NoHollowKeywordMove(t *testing.T) {
	pad := strings.Repeat("\n", 100)
	src := "local helpers = require('test.gs_helpers')\n" + pad + `describe('revision buffers', function()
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
`
	dst := `local helpers = require('test.gs_helpers')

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
`

	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := "local helpers = require('test.gs_helpers')\n" + pad + `describe('revision buffers', function()
  it('keeps the encoding when writing', function()
    local expected = 'encoded'
    helpers.expectf(<del>function()</del>
<del>      eq(</del>
<del>        expected,</del>
<del>        exec_lua(function(root)</del>
<del>          return vim.system({ 'git', '-C', root, 'show', ':dummy.txt' }, { text = false }):wait().stdout</del>
<del>        end, helpers.scratch)</del>
<del>      )</del>
<del>      eq(false, exec_lua('return vim.bo.modified'))</del>
<del>    end</del>)
  end)
end)
`
	expectedRight := `local helpers = require('test.gs_helpers')

<ins>local function index_text()</ins>
<ins>  return exec_lua(function(root)</ins>
<ins>    local result = vim.system({ 'git', '-C', root, 'show', ':dummy.txt' }, { text = false }):wait()</ins>
<ins>    assert(result.code == 0, result.stderr)</ins>
<ins>    return result.stdout</ins>
<ins>  end, helpers.scratch)</ins>
<ins>end</ins>
` + pad + `describe('revision buffers', function()
  it('keeps the encoding when writing', function()
    local expected = 'encoded'
    helpers.expectf(<ins>function()</ins>
<ins>      eq(expected, index_text())</ins>
<ins>    end</ins>)
  end)
end)
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_InPlaceRenamedClosureWithExtractedSameNamedHelper(t *testing.T) {
	src := `package postprocess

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
`
	dst := `package postprocess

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
`

	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package postprocess

func isHollowBlockMove(src, dst *ASTNode, r *Rules) bool {
	if src.Parent == nil || dst.Parent == nil {
		return false
	}

	<upd>isStmtOrDecl</upd> := func(n *ASTNode) bool {
		if n == nil {
			return false
		}
		if r != nil {
			return <del>r.IsStatement(n.Type) || r.IsDeclaration(n.Type)</del>
		}
		return <del>rulesIsStatement(n.Type) ||</del> <upd>rulesIsDeclaration</upd>(n.Type)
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

	<del>isStmtOrDecl := func(n *ASTNode, r *Rules) bool</del> <mov>{</mov>
<mov>		if n == nil {</mov>
<mov>			return false</mov>
<mov>		}</mov>
<mov>		if r != nil {</mov>
<mov>			return r.IsStatement(n.Type) || r.IsDeclaration(n.Type)</mov>
<mov>		}</mov>
<mov>		return rulesIsStatement(n.Type) || rulesIsDeclaration(n.Type)</mov>
<mov>	}</mov>

	return isStmtOrDecl(srcRoot, r)
}
`
	expectedRight := `package postprocess

<ins>func isStmtOrDecl(n *ASTNode, r *Rules) bool</ins> <mov>{</mov>
<mov>	if n == nil {</mov>
<mov>		return false</mov>
<mov>	}</mov>
<mov>	if r != nil {</mov>
<mov>		return r.IsStatement(n.Type) || r.IsDeclaration(n.Type)</mov>
<mov>	}</mov>
<mov>	return rulesIsStatement(n.Type) || rulesIsDeclaration(n.Type)</mov>
<mov>}</mov>

func isHollowBlockMove(src, dst *ASTNode, r *Rules) bool {
	if src.Parent == nil || dst.Parent == nil {
		return false
	}

	<upd>isClosure</upd> := func(n *ASTNode) bool {
		if n == nil {
			return false
		}
		if r != nil {
			return <ins>r.IsClosure(n.Type)</ins>
		}
		return <upd>rulesIsClosure</upd>(n.Type)
	}

	if !isStmtOrDecl(src.Parent<ins>, r</ins>) && !isStmtOrDecl(dst.Parent<ins>, r</ins>) <ins>&& !isClosure(src.Parent) && !isClosure(dst.Parent)</ins> {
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
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_AssignToShortVarWithSiblingClosure(t *testing.T) {
	src := `package engine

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
`
	dst := `package engine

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
`

	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package engine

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
			<del>var dice float64</del>
			<del>if m != nil {</del>
				<mov>dice </mov><mUpd>=</mUpd><mov> m.DiceSrc(w1, w2)</mov>
			<del>}</del>

			<del>if sim > 0 || dice > 0 {</del>
				<mov>score := sim + dice</mov>
				<mov>if score > bestScore {</mov>
<mov>					bestScore = score</mov>
<mov>					bestW2 = w2</mov>
<mov>				}</mov>
			<del>}</del>
		}

		if bestW2 != nil {
			m.Add(w1, bestW2)
		}
	}
}
`
	expectedRight := `package engine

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
			<ins>if hasCrossSideOperatorMismatch(w1, w2, m, r) {</ins>
<ins>				continue</ins>
<ins>			}</ins>

			sim := substantiveLeafSimilarity(w1, w2, r)
			<mov>dice </mov><mUpd>:=</mUpd><mov> m.DiceSrc(w1, w2)</mov>
			<ins>if dice == 0 {</ins>
<ins>				if !isBlockLikeContainer(t1) &&</ins>
<ins>					slicesContainsFunc(u2.Descendants(), func(d2 *ASTNode) bool {</ins>
<ins>						src := m.Dst()[d2]</ins>
<ins>						return src != nil && t1.Contains(src) && !u1.Contains(src) && src != u1</ins>
<ins>					}) {</ins>
<ins>					continue</ins>
<ins>				}</ins>
<ins>				if !isBlockLikeContainer(t2) &&</ins>
<ins>					slicesContainsFunc(u1.Descendants(), func(d1 *ASTNode) bool {</ins>
<ins>						dst := m.Src()[d1]</ins>
<ins>						return dst != nil && t2.Contains(dst) && !u2.Contains(dst) && dst != u2</ins>
<ins>					}) {</ins>
<ins>					continue</ins>
<ins>				}</ins>
<ins>				if sim < 0.25 {</ins>
<ins>					continue</ins>
<ins>				}</ins>
<ins>				op1 := getOperatorNode(w1, r)</ins>
<ins>				op2 := getOperatorNode(w2, r)</ins>
<ins>				if op1 != nil && op2 != nil && op1.Label != op2.Label && sim < 0.50 {</ins>
<ins>					continue</ins>
<ins>				}</ins>
<ins>			}</ins>

			<mov>score := sim + dice</mov>
			<mov>if score > bestScore {</mov>
<mov>				bestScore = score</mov>
<mov>				bestW2 = w2</mov>
<mov>			}</mov>
		}

		if bestW2 != nil {
			m.Add(w1, bestW2)
		}
	}
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_AnonymousClosureVsNamedFunctionBody(t *testing.T) {
	src := `function processItems(items: Item[]) {
    logStart();
    for (const item of items) {
        validate(item);
        transform(item);
        emit(item);
    }
    logEnd();
}
`
	dst := `function runPipeline() {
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
`

	res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{})
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}
	if res.SrcAST == nil || res.DstAST == nil {
		t.Fatalf("unexpected nil AST")
	}

	expectedLeft := `function <upd>processItems</upd>(<del>items: Item[]</del>) {
    <mov>logStart();</mov>
    <mov>for (const item of items) {</mov>
<mov>        validate(item);</mov>
<mov>        transform(item);</mov>
<mov>        emit(item);</mov>
<mov>    }</mov>
    <mov>logEnd();</mov>
}
`
	expectedRight := `function <upd>runPipeline</upd>() {
    <ins>register((items: Item[]) => {</ins>
        <mov>logStart();</mov>
        <mov>for (const item of items) {</mov>
<mov>            validate(item);</mov>
<mov>            transform(item);</mov>
<mov>            emit(item);</mov>
<mov>        }</mov>
        <mov>logEnd();</mov>
    <ins>})</ins>;
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_DelimitedSiblingTriviaOrder(t *testing.T) {
	src := `fn test_span_cursor() -> Vec<Span> {
    let tests = vec![
        // Fourth span: [25, 30) insert
        Span { col: 29, want: Action::Insert },
        Span { col: 30, want: Action::None },

        // Fifth span: [35, 40) move_update
        Span { col: 35, want: Action::MoveUpdate },
        Span { col: 40, want: Action::None },

        // Past end of all spans
        Span { col: 41, want: Action::None },
        Span { col: 100, want: Action::None },
    ];
    tests
}
`
	dst := `fn test_span_cursor() -> Vec<Span> {
    let tests = vec![
        // Fourth span: [25, 30) insert
        Span { col: 29, want: Action::Insert },
        Span { col: 30, want: Action::None },

        // Past end of all spans
        Span { col: 31, want: Action::None },
        Span { col: 100, want: Action::None },
    ];
    tests
}
`

	res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{})
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}
	if res.SrcAST == nil || res.DstAST == nil {
		t.Fatalf("unexpected nil AST")
	}

	expectedLeft := `fn test_span_cursor() -> Vec<Span> {
    let tests = vec![
        // Fourth span: [25, 30) insert
        Span { col: 29, want: Action::Insert },
        Span { col: 30, want: Action::None },

        <del>// Fifth span: [35, 40) move_update</del>
        <del>Span { col: 35, want: Action::MoveUpdate },</del>
        <del>Span { col: 40, want: Action::None },</del>

        // Past end of all spans
        Span { col: <upd>41</upd>, want: Action::None },
        Span { col: 100, want: Action::None },
    ];
    tests
}
`
	expectedRight := `fn test_span_cursor() -> Vec<Span> {
    let tests = vec![
        // Fourth span: [25, 30) insert
        Span { col: 29, want: Action::Insert },
        Span { col: 30, want: Action::None },

        // Past end of all spans
        Span { col: <upd>31</upd>, want: Action::None },
        Span { col: 100, want: Action::None },
    ];
    tests
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_GlueHeaderMatchWithInnerStolenBody(t *testing.T) {
	src := `package engine

func BottomUp(t1Root *Node, m *Mapping) {
	for _, t1 := range t1Root.PostOrder() {
		if m.Has(t1) {
			continue
		}
		if len(t1.Children) == 0 {
			continue
		}

		if !hasMatchedChild(t1, m) {
			continue
		}

		candidates := findCandidates(t1, m)
		if len(candidates) == 0 {
			continue
		}
	}
}
`
	dst := `package engine

func BottomUp(t1Root *Node, m *Mapping) {
	for _, t1 := range t1Root.PostOrder() {
		if m.Has(t1) {
			continue
		}
		if len(t1.Children) == 0 {
			continue
		}

		assignDeclOnly := false
		if !hasMatchedChild(t1, m) {
			r := rulesFor(t1)
			inner := unwrapAssignment(t1, r)
			if inner == nil || inner == t1 || !hasMatchedChild(inner, m) {
				continue
			}
			assignDeclOnly = true
		}

		candidates := findCandidates(t1, m)
		if len(candidates) == 0 {
			continue
		}
	}
}
`

	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{})
	if err != nil {
		t.Fatalf("pipeline.Run failed: %v", err)
	}
	if res.SrcAST == nil || res.DstAST == nil {
		t.Fatalf("unexpected nil AST")
	}

	expectedLeft := `package engine

func BottomUp(t1Root *Node, m *Mapping) {
	for _, t1 := range t1Root.PostOrder() {
		if m.Has(t1) {
			continue
		}
		if len(t1.Children) == 0 {
			continue
		}

		if !hasMatchedChild(t1, m) {
			<del>continue</del>
		}

		candidates := findCandidates(t1, m)
		if len(candidates) == 0 {
			continue
		}
	}
}
`
	expectedRight := `package engine

func BottomUp(t1Root *Node, m *Mapping) {
	for _, t1 := range t1Root.PostOrder() {
		if m.Has(t1) {
			continue
		}
		if len(t1.Children) == 0 {
			continue
		}

		<ins>assignDeclOnly := false</ins>
		if !hasMatchedChild(t1, m) {
			<ins>r := rulesFor(t1)</ins>
			<ins>inner := unwrapAssignment(t1, r)</ins>
			<ins>if inner == nil || inner == t1 || !hasMatchedChild(inner, m) {</ins>
<ins>				continue</ins>
<ins>			}</ins>
			<ins>assignDeclOnly = true</ins>
		}

		candidates := findCandidates(t1, m)
		if len(candidates) == 0 {
			continue
		}
	}
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestGo_MovedFunctionParameterRename_AssertTagged(t *testing.T) {
	src := `package mathutil

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	return v
}

func sum(values []int) int {
	total := 0
	for _, n := range values {
		total += n
	}
	return total
}
`
	dst := `package mathutil

func sum(nums []int) int {
	total := 0
	for _, n := range nums {
		total += n
	}
	return total
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	return v
}
`

	res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package mathutil

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	return v
}

<mov>func sum(</mov><mUpd>values</mUpd><mov> []int) int {</mov>
<mov>	total := 0</mov>
<mov>	for _, n := range </mov><mUpd>values</mUpd><mov> {</mov>
<mov>		total += n</mov>
<mov>	}</mov>
<mov>	return total</mov>
<mov>}</mov>
`
	expectedRight := `package mathutil

<mov>func sum(</mov><mUpd>nums</mUpd><mov> []int) int {</mov>
<mov>	total := 0</mov>
<mov>	for _, n := range </mov><mUpd>nums</mUpd><mov> {</mov>
<mov>		total += n</mov>
<mov>	}</mov>
<mov>	return total</mov>
<mov>}</mov>

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	return v
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_LuaDeletedClosureDoesNotStealSibling(t *testing.T) {
	src := `local function execute()
    local validate = function()
        check()
    end
    local cleanup = function()
        stop()
    end
    use(validate)
    cleanup()
end
`
	dst := `local function execute()
    local cleanup = function()
        stop()
        check()
    end
    cleanup()
end
`
	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `local function execute()
    <del>local validate = function()</del>
<del>        check()</del>
<del>    end</del>
    local cleanup = function()
        stop()
    end
    <del>use(validate)</del>
    cleanup()
end
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `local function execute()
    local cleanup = function()
        stop()
        <ins>check()</ins>
    end
    cleanup()
end
`)
}

func TestIfElseWrapperGuard_Visual(t *testing.T) {
	src := `package p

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
`
	dst := `package p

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
`

	res, err := Run([]byte(src), []byte(dst), "a.go", "b.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package p

func f() float64 {
	if decl1 != nil <upd>&&</upd> decl2 != nil {
		diffScope := false
		<mov>if </mov><del>m.Src()[</del><mUpd>decl1</mUpd><del>]</del><mov> != nil && </mov><del>m.Src()[</del><mUpd>decl1</mUpd><del>]</del><mov> != decl2 {</mov>
<mov>			if !</mov><del>m.Src()[decl1].</del><mov>Contains(decl2) {</mov>
<mov>				diffScope = true</mov>
<mov>			}</mov>
<mov>		} else if </mov><del>m.Dst()[</del><mUpd>decl2</mUpd><del>]</del><mov> != nil && </mov><del>m.Dst()[</del><mUpd>decl2</mUpd><del>]</del><mov> != decl1 {</mov>
<mov>			if !</mov><del>m.Dst()[decl2].</del><mov>Contains(decl1) {</mov>
<mov>				diffScope = true</mov>
<mov>			}</mov>
<mov>		} else {</mov>
<mov>			name1 := getDeclarationName(decl1)</mov>
<mov>			name2 := getDeclarationName(decl2)</mov>
<mov>			if name1 != "" && name2 != "" && name1 != name2 && </mov><del>m.Src()[</del><mUpd>decl1</mUpd><del>]</del><mov> != decl2 {</mov>
<mov>				diffScope = true</mov>
<mov>			}</mov>
<mov>		}</mov>
		if diffScope {
			return -1.0
		}
	}
	return 0.0
}
`
	expectedRight := `package p

func f() float64 {
	if decl1 != nil <upd>||</upd> decl2 != nil {
		diffScope := false
		<ins>if decl1 == nil || decl2 == nil {</ins>
<ins>			diffScope = true</ins>
<ins>		} else {</ins>
			<ins>mappedDst := m.Src()[decl1]</ins>
			<ins>mappedSrc := m.Dst()[decl2]</ins>
			<mov>if </mov><mUpd>mappedDst</mUpd><mov> != nil && </mov><mUpd>mappedDst</mUpd><mov> != decl2 {</mov>
<mov>				if !</mov><ins>mappedDst.</ins><mov>Contains(decl2) {</mov>
<mov>					diffScope = true</mov>
<mov>				}</mov>
<mov>			} else if </mov><mUpd>mappedSrc</mUpd><mov> != nil && </mov><mUpd>mappedSrc</mUpd><mov> != decl1 {</mov>
<mov>				if !</mov><ins>mappedSrc.</ins><mov>Contains(decl1) {</mov>
<mov>					diffScope = true</mov>
<mov>				}</mov>
<mov>			} else {</mov>
<mov>				name1 := getDeclarationName(decl1)</mov>
<mov>				name2 := getDeclarationName(decl2)</mov>
<mov>				if name1 != "" && name2 != "" && name1 != name2 && </mov><mUpd>mappedDst</mUpd><mov> != decl2 {</mov>
<mov>					diffScope = true</mov>
<mov>				}</mov>
<mov>			}</mov>
		<ins>}</ins>
		if diffScope {
			return -1.0
		}
	}
	return 0.0
}
`

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestIfElseWrapperGuard_Visual_Rust(t *testing.T) {
	src := `fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64 {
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
`
	dst := `fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64 {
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
`

	res, err := Run([]byte(src), []byte(dst), "a.rs", "b.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64 {
    if decl1.is_some() <upd>&&</upd> decl2.is_some() {
        let mut diff_scope = false;
        <mov>if </mov><del>m.src(decl1).</del><mov>is_some() && </mov><del>m.src(decl1)</del><mov> != decl2 {</mov>
            <mov>if !</mov><del>m.src(decl1).</del><mov>unwrap().contains(decl2)</mov> <del>{</del>
                <mov>diff_scope = true;</mov>
            <del>}</del>
        <mov>} else if </mov><del>m.dst(decl2).</del><mov>is_some() && </mov><del>m.dst(decl2)</del><mov> != decl1 {</mov>
            <mov>if !</mov><del>m.dst(decl2).</del><mov>unwrap().contains(decl1)</mov> <del>{</del>
                <mov1>diff_scope = true;</mov1>
            <del>}</del>
        <mov>} else {</mov>
<mov>            let name1 = get_decl_name(decl1);</mov>
<mov>            let name2 = get_decl_name(decl2);</mov>
<mov>            if !name1.is_empty() && !name2.is_empty() && name1 != name2 && </mov><del>m.src(decl1)</del><mov> != decl2 {</mov>
<mov>                diff_scope = true;</mov>
<mov>            }</mov>
<mov>        }</mov>
        if diff_scope {
            return -1.0;
        }
    }
    0.0
}
`
	expectedRight := `fn f(decl1: Option<&Node>, decl2: Option<&Node>, m: &Mapping) -> f64 {
    if decl1.is_some() <upd>||</upd> decl2.is_some() {
        let mut diff_scope = false;
        <ins>if decl1.is_none() || decl2.is_none() {</ins>
<ins>            diff_scope = true;</ins>
<ins>        } else {</ins>
            <ins>let mapped_dst = m.src(decl1);</ins>
            <ins>let mapped_src = m.dst(decl2);</ins>
            <mov>if </mov><ins>mapped_dst.</ins><mov>is_some() && </mov><ins>mapped_dst</ins><mov> != decl2 {</mov>
                <mov>if !</mov><ins>mapped_dst.</ins><mov>unwrap().contains(decl2) </mov><ins>{</ins>
                    <mov1>diff_scope = true;</mov1>
                <ins>}</ins>
            <mov>} else if </mov><ins>mapped_src.</ins><mov>is_some() && </mov><ins>mapped_src</ins><mov> != decl1 {</mov>
                <mov>if !</mov><ins>mapped_src.</ins><mov>unwrap().contains(decl1) </mov><ins>{</ins>
                    <mov>diff_scope = true;</mov>
                <ins>}</ins>
            <mov>} else {</mov>
<mov>                let name1 = get_decl_name(decl1);</mov>
<mov>                let name2 = get_decl_name(decl2);</mov>
<mov>                if !name1.is_empty() && !name2.is_empty() && name1 != name2 && </mov><ins>mapped_dst</ins><mov> != decl2 {</mov>
<mov>                    diff_scope = true;</mov>
<mov>                }</mov>
<mov>            }</mov>
        <ins>}</ins>
        if diff_scope {
            return -1.0;
        }
    }
    0.0
}
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestIfElseWrapperGuard_Visual_JS(t *testing.T) {
	src := `function f(decl1, decl2, m) {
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
`
	dst := `function f(decl1, decl2, m) {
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
`

	res, err := Run([]byte(src), []byte(dst), "a.js", "b.js", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `function f(decl1, decl2, m) {
    if (decl1 != null <upd>&&</upd> decl2 != null) {
        let diffScope = false;
        <mov>if (</mov><del>m.src(decl1)</del><mov> != null && </mov><del>m.src(decl1)</del><mov> !== decl2) {</mov>
            <mov>if (!</mov><del>m.src(decl1).</del><mov>contains(decl2))</mov> <del>{</del>
                <mov>diffScope = true;</mov>
            <del>}</del>
        <mov>} else if (</mov><del>m.dst(decl2)</del><mov> != null && </mov><del>m.dst(decl2)</del><mov> !== decl1) {</mov>
            <mov>if (!</mov><del>m.dst(decl2).</del><mov>contains(decl1))</mov> <del>{</del>
                <mov1>diffScope = true;</mov1>
            <del>}</del>
        <mov>} else {</mov>
<mov>            const name1 = getDeclName(decl1);</mov>
<mov>            const name2 = getDeclName(decl2);</mov>
<mov>            if (name1 !== "" && name2 !== "" && name1 !== name2 && </mov><del>m.src(decl1)</del><mov> !== decl2) {</mov>
<mov>                diffScope = true;</mov>
<mov>            }</mov>
<mov>        }</mov>
        if (diffScope) {
            return -1.0;
        }
    }
    return 0.0;
}
`
	expectedRight := `function f(decl1, decl2, m) {
    if (decl1 != null <upd>||</upd> decl2 != null) {
        let diffScope = false;
        <ins>if (decl1 == null || decl2 == null) {</ins>
<ins>            diffScope = true;</ins>
<ins>        } else {</ins>
            <ins>const mappedDst = m.src(decl1);</ins>
            <ins>const mappedSrc = m.dst(decl2);</ins>
            <mov>if (</mov><ins>mappedDst</ins><mov> != null && </mov><ins>mappedDst</ins><mov> !== decl2) {</mov>
                <mov>if (!</mov><ins>mappedDst.</ins><mov>contains(decl2))</mov> <ins>{</ins>
                    <mov1>diffScope = true;</mov1>
                <ins>}</ins>
            <mov>} else if (</mov><ins>mappedSrc</ins><mov> != null && </mov><ins>mappedSrc</ins><mov> !== decl1) {</mov>
                <mov>if (!</mov><ins>mappedSrc.</ins><mov>contains(decl1))</mov> <ins>{</ins>
                    <mov>diffScope = true;</mov>
                <ins>}</ins>
            <mov>} else {</mov>
<mov>                const name1 = getDeclName(decl1);</mov>
<mov>                const name2 = getDeclName(decl2);</mov>
<mov>                if (name1 !== "" && name2 !== "" && name1 !== name2 && </mov><ins>mappedDst</ins><mov> !== decl2) {</mov>
<mov>                    diffScope = true;</mov>
<mov>                }</mov>
<mov>            }</mov>
        <ins>}</ins>
        if (diffScope) {
            return -1.0;
        }
    }
    return 0.0;
}
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestEngineCompanion_RustSuperKeywordUnrelatedLet(t *testing.T) {
	src := `fn compute() {
    let keep_before = 1;
    let old_val = super::alpha();
    let keep_after = 2;
}
`
	dst := `fn compute() {
    let keep_before = 1;
    let new_res = super::beta();
    let keep_after = 2;
}
`
	res, err := Run([]byte(src), []byte(dst), "a.rs", "b.rs", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `fn compute() {
    let keep_before = 1;
    <del>let old_val = super::alpha();</del>
    let keep_after = 2;
}
`
	expectedRight := `fn compute() {
    let keep_before = 1;
    <ins>let new_res = super::beta();</ins>
    let keep_after = 2;
}
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestPipeline_Python_TypeParameterAndReturnType(t *testing.T) {
	src := `class Box[T]:
    def __init__(self, label: str) -> None:
        self.label = label

    def get(self, x: T) -> T:
        return x
`
	dst := `class Box[K, V]:
    def __init__(self, label: str) -> None:
        self.label = label

    def get(self, x: K) -> list[K]:
        return [x]
`
	res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `class Box[<del>T</del>]:
    def __init__(self, label: str) -> None:
        self.label = label

    def get(self, x: <upd>T</upd>) -> <upd>T</upd>:
        return x
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `class Box[<ins>K, V</ins>]:
    def __init__(self, label: str) -> None:
        self.label = label

    def get(self, x: <upd>K</upd>) -> <ins>list[</ins><upd>K</upd><ins>]</ins>:
        return <ins>[</ins>x<ins>]</ins>
`)
}

func TestPipeline_Lua_GotoGuardCrossScope(t *testing.T) {
	src := `local function f(a)
  if a == nil then
    goto cleanup
  end
  work(a)
  ::cleanup::
end

local function g(b)
  other(b)
end
`
	dst := `local function f(a)
  work(a)
end

local function g(b)
  if b == nil then
    goto cleanup
  end
  other(b)
  ::cleanup::
end
`
	res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `local function f(a)
  <del>if a == nil then</del>
<del>    goto cleanup</del>
<del>  end</del>
  work(a)
  <del>::cleanup::</del>
end

local function g(b)
  other(b)
end
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `local function f(a)
  work(a)
end

local function g(b)
  <ins>if b == nil then</ins>
<ins>    goto cleanup</ins>
<ins>  end</ins>
  other(b)
  <ins>::cleanup::</ins>
end
`)
}

func TestPipeline_RustMacroEmptyStatementNoSteal(t *testing.T) {
	t.Run("InsertMacroInModTests", func(t *testing.T) {
		src := `mod tests {
    syntax!(literal1, "a", vec![Literal('a')]);
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
}
`
		dst := `mod tests {
    syntax!(literal1, "a", vec![Literal('a')]);
    syntax!(inserted, "x", vec![Literal('x')]);
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
}
`
		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `mod tests {
    syntax!(literal1, "a", vec![Literal('a')]);
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `mod tests {
    syntax!(literal1, "a", vec![Literal('a')]);
    <ins>syntax!(inserted, "x", vec![Literal('x')]);</ins>
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
}
`)
	})

	t.Run("MoveMacroInModTests", func(t *testing.T) {
		src := `mod tests {
    syntax!(literal1, "a", vec![Literal('a')]);
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
}
`
		dst := `mod tests {
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
    syntax!(literal1, "a", vec![Literal('a')]);
}
`
		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `mod tests {
    <mov>syntax!(literal1, "a", vec![Literal('a')]);</mov>
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `mod tests {
    syntax!(literal2, "ab", vec![Literal('a'), Literal('b')]);
    syntax!(any1, "?", vec![Any]);
    <mov>syntax!(literal1, "a", vec![Literal('a')]);</mov>
}
`)
	})
}

func TestPipeline_UnrelatedImportStatementsNotPaired(t *testing.T) {
	src := `import { a } from "./a.js";
import { b } from "./b.js";
import isVueSfcWithTypescriptScript from "./utilities/is-vue-sfc-with-typescript-script.js";

export function render(node) {
	return a(node) + b(node);
}
`
	dst := `import { printInterpolationExpression } from "./embed/interpolation.js";
import { a } from "./a.js";
import { b } from "./b.js";

export function render(node) {
	return a(node) + b(node);
}
`
	for _, filename := range []string{"embed.js", "embed.ts"} {
		t.Run(filename, func(t *testing.T) {
			res, err := Run([]byte(src), []byte(dst), filename, filename, DiffOptions{
				EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
			})
			if err != nil {
				t.Fatalf("Run failed: %v", err)
			}

			testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `import { a } from "./a.js";
import { b } from "./b.js";
<del>import isVueSfcWithTypescriptScript from "./utilities/is-vue-sfc-with-typescript-script.js";</del>

export function render(node) {
	return a(node) + b(node);
}
`)
			testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<ins>import { printInterpolationExpression } from "./embed/interpolation.js";</ins>
import { a } from "./a.js";
import { b } from "./b.js";

export function render(node) {
	return a(node) + b(node);
}
`)
		})
	}
}

func TestPipeline_JavaScriptCrossScopeDescribeTestBlockTheft(t *testing.T) {
	src := `describe('req.is()', function () {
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
`

	dst := `describe('req.is()', function () {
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
`

	res, err := Run([]byte(src), []byte(dst), "test.js", "test.js", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `describe('req.is()', function () {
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
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `describe('req.is()', function () {
  <ins>it('should return null when the request has no body, even if content-type matches', function (done) {</ins>
<ins>    var app = express()</ins>

<ins>    app.use(function (req, res) {</ins>
<ins>      res.json(req.is('application/json'))</ins>
<ins>    })</ins>

<ins>    request(app)</ins>
<ins>      .get('/')</ins>
<ins>      .type('application/json')</ins>
<ins>      .expect(200, 'null', done)</ins>
<ins>  })</ins>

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
    it('should return false<ins> for single type</ins>', function (done) {
      var app = express()

      app.use(function (req, res) {
        <ins>assert.strictEqual(req.get('Content-Type'), undefined)</ins>
        res.json(req.is('application/json'))
      })

      request(app)
      .post('/')
      .send('{}')
      <ins>.unset('Content-Type')</ins>
      .expect(200, 'false', done)
    })
  })
})
`)
}

func TestPipeline_GoCrossScopeSubtestBlockTheft(t *testing.T) {
	src := `package reqis

import "testing"

func TestReqIs(t *testing.T) {
	t.Run("when given a mime type", func(t *testing.T) {
		t.Run("should return the type when matching", func(t *testing.T) {
			app := express()
			app.Use(func(req, res any) {
				res.JSON(req.Is("application/json"))
			})
			request(app).Post("/").Expect(200, "true")
		})
	})

	t.Run("when content-type is not present", func(t *testing.T) {
		t.Run("should return false", func(t *testing.T) {
			app := express()

			app.Use(func(req, res any) {
				res.JSON(req.Is("application/json"))
			})

			request(app).
				Post("/").
				Send("{}").
				Expect(200, "false")
		})
	})
}
`
	dst := `package reqis

import "testing"

func TestReqIs(t *testing.T) {
	t.Run("should return null when no body, even if content-type matches", func(t *testing.T) {
		app := express()

		app.Use(func(req, res any) {
			res.JSON(req.Is("application/json"))
		})

		request(app).
			Get("/").
			Type("application/json").
			Expect(200, "null")
	})

	t.Run("when given a mime type", func(t *testing.T) {
		t.Run("should return the type when matching", func(t *testing.T) {
			app := express()
			app.Use(func(req, res any) {
				res.JSON(req.Is("application/json"))
			})
			request(app).Post("/").Expect(200, "true")
		})
	})

	t.Run("when content-type is not present", func(t *testing.T) {
		t.Run("should return false for single type", func(t *testing.T) {
			app := express()

			app.Use(func(req, res any) {
				assertEqual(req.Get("Content-Type"), "")
				res.JSON(req.Is("application/json"))
			})

			request(app).
				Post("/").
				Send("{}").
				Unset("Content-Type").
				Expect(200, "false")
		})
	})
}
`

	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `package reqis

import "testing"

func TestReqIs(t *testing.T) {
	<ins>t.Run("should return null when no body, even if content-type matches", func(t *testing.T) {</ins>
<ins>		app := express()</ins>

<ins>		</ins><mov>app.Use(func(req, res any) {</mov>
<mov>			res.JSON(req.Is("application/json"))</mov>
<mov>		})</mov>

<ins>		request(app).</ins>
<ins>			Get("/").</ins>
<ins>			Type("application/json").</ins>
<ins>			Expect(200, "null")</ins>
<ins>	})</ins>

	t.Run("when given a mime type", func(t *testing.T) {
		t.Run("should return the type when matching", func(t *testing.T) {
			app := express()
			app.Use(func(req, res any) {
				res.JSON(req.Is("application/json"))
			})
			request(app).Post("/").Expect(200, "true")
		})
	})

	t.Run("when content-type is not present", func(t *testing.T) {
		<ins>t.Run("should return false for single type", func(t *testing.T) {</ins>
<ins>			app := express()</ins>

<ins>			app.Use(func(req, res any) {</ins>
<ins>				assertEqual(req.Get("Content-Type"), "")</ins>
<ins>				res.JSON(req.Is("application/json"))</ins>
<ins>			})</ins>

<ins>			request(app).</ins>
<ins>				Post("/").</ins>
<ins>				Send("{}").</ins>
<ins>				Unset("Content-Type").</ins>
<ins>				Expect(200, "false")</ins>
<ins>		})</ins>
	})
}
`)
}

func TestPipeline_Recovery_CLoopInitializerInPlace(t *testing.T) {
	src := `static unsigned int zbtreeScores(zset *zs, sds *members, size_t count, double *scores) {
    unsigned int found = 0;
    for (unsigned int i = 0; i < count; i++) {
        if (zbtIndexFind(zs, hashes[i], (unsigned char *)members[i],
                         sdslen(members[i]), &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}
`
	dst := `static unsigned int zbtreeScoresRawWithHash(zset *zs, size_t count, uint64_t *hashes,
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
`
	res, err := Run([]byte(src), []byte(dst), "test.c", "test.c", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `static unsigned int <upd>zbtreeScores</upd>(zset *zs, <del>sds *members,</del> size_t count, double *scores) {
    unsigned int found = 0;
    for (unsigned int i = 0; i < count; i++) {
        if (zbtIndexFind(zs, hashes[i], <del>(unsigned char *)members[i],</del>
                         <del>sdslen(members[i]),</del> &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `static unsigned int <upd>zbtreeScoresRawWithHash</upd>(zset *zs, size_t count, <ins>uint64_t *hashes,</ins>
                                            <ins>const unsigned char **ptrs, size_t *lens,</ins>
                                            double *scores) {
    unsigned int found = 0;
    <ins>if (zs->member_rehash || table->size == 0) {</ins>
<ins>        for (unsigned int i = 0; i < count; i++) {</ins>
<ins>            if (zbtIndexFind(zs, hashes[i], ptrs[i], lens[i], &scores[i], NULL, NULL, NULL, NULL))</ins>
<ins>                found |= 1U << i;</ins>
<ins>        }</ins>
<ins>        return found;</ins>
<ins>    }</ins>
    <ins>unsigned int slow = 0;</ins>
    for (unsigned int i = 0; i < count; i++) {
        if (<ins>(slow & (1U << i)) &&</ins> zbtIndexFind(zs, hashes[i], <ins>ptrs[i], lens[i],</ins>
                                               &scores[i], NULL, NULL, NULL, NULL))
            found |= 1U << i;
    }
    return found;
}
`)
}

func TestPipeline_CrossFunctionLocalVarTheft(t *testing.T) {
	t.Run("Rust", func(t *testing.T) {
		src := `fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    let mut found = 0;
    for i in 0..n {
        if find_item(arr, i, None, None) {
            found |= 1 << i;
        }
    }
    found
}
`
		dst := `fn process_raw(arr: &[i32], n: usize, fast: bool) -> i32 {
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
`
		res, err := Run([]byte(src), []byte(dst), "test.rs", "test.rs", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    <del>let mut found = 0;</del>
    <mov>for i in 0..n {</mov>
<mov>        if find_item(arr, i, None, None) {</mov>
<mov>            found |= 1 << i;</mov>
<mov>        }</mov>
<mov>    }</mov>
    <del>found</del>
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<ins>fn process_raw(arr: &[i32], n: usize, fast: bool) -> i32 {</ins>
    <ins>let mut found = 0;</ins>
    <ins>if fast {</ins>
        <mov>for i in 0..n {</mov>
<mov>            if find_item(arr, i, None, None) {</mov>
<mov>                found |= 1 << i;</mov>
<mov>            }</mov>
<mov>        }</mov>
        <ins>return found;</ins>
    <ins>}</ins>
    <ins>let slow = 0;</ins>
    <ins>for i in 0..n {</ins>
<ins>        if (slow & (1 << i)) != 0 && find_item(arr, i, None, None) {</ins>
<ins>            found |= 1 << i;</ins>
<ins>        }</ins>
<ins>    }</ins>
    <ins>found</ins>
<ins>}</ins>

fn process(arr: &[i32], n: usize) -> i32 {
    if n == 0 { return 0; }
    <ins>process_raw(arr, n, true)</ins>
}
`)
	})

	t.Run("Lua", func(t *testing.T) {
		src := `local function process(arr, n)
    if n == 0 then return 0 end
    local found = 0
    for i = 1, n do
        if findItem(arr, i, nil, nil) then
            found = found + i
        end
    end
    return found
end
`
		dst := `local function processRaw(arr, n, fast)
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
`
		res, err := Run([]byte(src), []byte(dst), "test.lua", "test.lua", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `local function process(arr, n)
    if n == 0 then return 0 end
    <del>local found = 0</del>
    <mov>for i = 1, n do</mov>
<mov>        if findItem(arr, i, nil, nil) then</mov>
<mov>            found = found + i</mov>
<mov>        end</mov>
<mov>    end</mov>
    <mov>return found</mov>
end
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<ins>local function processRaw(arr, n, fast)</ins>
    <ins>local found = 0</ins>
    <ins>if fast then</ins>
        <mov>for i = 1, n do</mov>
<mov>            if findItem(arr, i, nil, nil) then</mov>
<mov>                found = found + i</mov>
<mov>            end</mov>
<mov>        end</mov>
        <mov>return found</mov>
<ins>    end</ins>
    <ins>local slow = 0</ins>
    <ins>for i = 1, n do</ins>
<ins>        if slow > 0 and findItem(arr, i, nil, nil) then</ins>
<ins>            found = found + i</ins>
<ins>        end</ins>
<ins>    end</ins>
    <ins>return found</ins>
<ins>end</ins>

local function process(arr, n)
    if n == 0 then return 0 end
    <ins>return processRaw(arr, n, true)</ins>
end
`)
	})

	t.Run("Python", func(t *testing.T) {
		src := `def process(arr, n):
    if n == 0:
        return 0
    found = 0
    for i in range(n):
        if find_item(arr, i, None, None):
            found += i
    return found
`
		dst := `def process_raw(arr, n, fast):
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
`
		res, err := Run([]byte(src), []byte(dst), "test.py", "test.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `def process(arr, n):
    if n == 0:
        return 0
    <del>found = 0</del>
    <mov>for i in range(n):</mov>
<mov>        if find_item(arr, i, None, None):</mov>
<mov>            found += i</mov>
    return <del>found</del>
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<ins>def process_raw(arr, n, fast):</ins>
    <ins>found = 0</ins>
    <ins>if fast:</ins>
        <mov>for i in range(n):</mov>
<mov>            if find_item(arr, i, None, None):</mov>
<mov>                found += i</mov>
        <ins>return found</ins>
    <ins>slow = 0</ins>
    <ins>for i in range(n):</ins>
<ins>        if slow > 0 and find_item(arr, i, None, None):</ins>
<ins>            found += i</ins>
    <ins>return found</ins>


def process(arr, n):
    if n == 0:
        return 0
    return <ins>process_raw(arr, n, True)</ins>
`)
	})
}

func TestPipeline_CrossFunctionTypedLocalVarTheft(t *testing.T) {
	t.Run("TypeScript", func(t *testing.T) {
		src := `function process(arr: number[], n: number): number {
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
`
		dst := `function processRaw(arr: number[], n: number, fast: boolean): number {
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
`
		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function process(arr: number[], n: number): number {
    if (n === 0) { return 0; }
    <del>let found: number = 0;</del>
    <del>let opt: Option<number> = null;</del>
    <mov>for (let i = 0; i < n; i++) {</mov>
<mov>        if (findItem(arr, i, null, null)) {</mov>
<mov>            found |= 1 << i;</mov>
<mov>        }</mov>
<mov>    }</mov>
    return <del>found;</del>
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<ins>function processRaw(arr: number[], n: number, fast: boolean): number {</ins>
    <ins>let found: number = 0;</ins>
    <ins>let opt: Option<number> = null;</ins>
    <ins>if (fast) {</ins>
        <mov>for (let i = 0; i < n; i++) {</mov>
<mov>            if (findItem(arr, i, null, null)) {</mov>
<mov>                found |= 1 << i;</mov>
<mov>            }</mov>
<mov>        }</mov>
        <ins>return found;</ins>
    <ins>}</ins>
    <ins>let slow: number = 0;</ins>
    <ins>for (let i = 0; i < n; i++) {</ins>
<ins>        if ((slow & (1 << i)) !== 0 && findItem(arr, i, null, null)) {</ins>
<ins>            found |= 1 << i;</ins>
<ins>        }</ins>
<ins>    }</ins>
    <ins>return found;</ins>
<ins>}</ins>

function process(arr: number[], n: number): number {
    if (n === 0) { return 0; }
    return <ins>processRaw(arr, n, true);</ins>
}
`)
	})

	t.Run("TypeScriptNontrivialTypedInitializer", func(t *testing.T) {
		src := `function process(arr: number[], a: number, b: number, c: number, d: number): number {
    if (arr.length === 0) { return 0; }
    let res: Option<number> = compute(a, b, c, d);
    let castVal = res as Option<number>;
    return unwrap(castVal);
}
`
		dst := `function processRaw(a: number, b: number, c: number, d: number): number {
    let res: Option<number> = compute(a, b, c, d);
    let castVal = res as Option<number>;
    return unwrap(castVal);
}

function process(arr: number[], a: number, b: number, c: number, d: number): number {
    if (arr.length === 0) { return 0; }
    return processRaw(a, b, c, d);
}
`
		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `function process(arr: number[], a: number, b: number, c: number, d: number): number {
    if (arr.length === 0) { return 0; }
    <mov>let res: Option<number> = compute(a, b, c, d);</mov>
    <mov>let castVal = res as Option<number>;</mov>
    <mov>return unwrap(castVal);</mov>
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `<ins>function processRaw(a: number, b: number, c: number, d: number): number {</ins>
    <mov>let res: Option<number> = compute(a, b, c, d);</mov>
    <mov>let castVal = res as Option<number>;</mov>
    <mov>return unwrap(castVal);</mov>
<ins>}</ins>

function process(arr: number[], a: number, b: number, c: number, d: number): number {
    if (arr.length === 0) { return 0; }
    <ins>return processRaw(a, b, c, d);</ins>
}
`)
	})
}

func TestPipeline_CppStaticCastRawStringVisual(t *testing.T) {
	rawLit := "R\"(function validate(data) {\n        if (data.a) {\n            return 1;\n        }\n    })\""
	src := "void validate() {\n    int prefix = 0;\n    auto s = static_cast<const char*>(" + rawLit + ");\n    (void)s;\n    (void)prefix;\n}\n"
	dst := "void validate() {\n    int prefix = 0;\n    auto s = " + rawLit + ";\n    (void)s;\n    (void)prefix;\n}\n"

	res, err := Run([]byte(src), []byte(dst), "test.cpp", "test.cpp", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights),
		"void validate() {\n    int prefix = 0;\n    auto s = <del>static_cast<const char*>(</del>"+rawLit+"<del>)</del>;\n    (void)s;\n    (void)prefix;\n}\n",
	)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
}

func TestPipeline_TypeScriptLeadingPipeUnionType(t *testing.T) {
	src := `export type SWRMutationConfiguration<Data, SWRData = any> = {
  revalidate?: boolean | ((data: Data) => boolean)
  populateCache?:
    | boolean
    | ((result: Data, currentData: SWRData | undefined) => SWRData)
  optimisticData?: SWRData | ((currentData?: SWRData) => SWRData)
  rollbackOnError?: boolean | ((error: unknown) => boolean)
}
`
	dst := `export type SWRMutationConfiguration<Data, SWRData = any> = {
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
`
	res, err := Run([]byte(src), []byte(dst), "types.ts", "types.ts", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `export type SWRMutationConfiguration<Data, SWRData = any> = {
  revalidate?: boolean | ((data: Data) => boolean)
  populateCache?:
    | boolean
    | ((result: Data, currentData: SWRData | undefined) => SWRData)
  optimisticData?: SWRData | ((currentData?: SWRData) => SWRData)
  rollbackOnError?: boolean | ((error: unknown) => boolean)
}
`)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `export type SWRMutationConfiguration<Data, SWRData = any> = {
  revalidate?: boolean | ((data: Data) => boolean)
  populateCache?:
    | boolean
    | ((result: Data, currentData: SWRData | undefined) => SWRData)
  <ins>// Forwarded to core mutate.</ins>
  optimisticData?:
    <ins>|</ins> SWRData
    | ((currentData?: SWRData<ins>, displayedData?: SWRData</ins>) => SWRData)
  rollbackOnError?: boolean | ((error: unknown) => boolean)
}
`)
}

func TestPipeline_SameOperatorChainMatch(t *testing.T) {
	t.Run("PythonAnd", func(t *testing.T) {
		src := "def check(a, b, c, d):\n    init = True\n    res = a and b\n    return init and res\n"
		dst := "def check(a, b, c, d):\n    init = True\n    res = c and a and b and d\n    return init and res\n"

		res, err := Run([]byte(src), []byte(dst), "old.py", "new.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), src)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights),
			"def check(a, b, c, d):\n    init = True\n    res = <ins>c and</ins> a and b <ins>and d</ins>\n    return init and res\n",
		)
	})

	t.Run("GoIfCondition", func(t *testing.T) {
		src := "package p\n\nfunc check(a, b, c, d bool) bool {\n\tres := false\n\tif a && b {\n\t\tres = true\n\t}\n\treturn res\n}\n"
		dst := "package p\n\nfunc check(a, b, c, d bool) bool {\n\tres := false\n\tif c && a && b && d {\n\t\tres = true\n\t}\n\treturn res\n}\n"

		res, err := Run([]byte(src), []byte(dst), "old.go", "new.go", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), src)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights),
			"package p\n\nfunc check(a, b, c, d bool) bool {\n\tres := false\n\tif <ins>c &&</ins> a && b <ins>&& d</ins> {\n\t\tres = true\n\t}\n\treturn res\n}\n",
		)
	})

	t.Run("PythonRenameInsert", func(t *testing.T) {
		src := "def check(a, b, c):\n    init = True\n    res = a and b\n    return init and res\n"
		dst := "def check(a, b, c):\n    init = True\n    res = c and a and b_renamed\n    return init and res\n"

		res, err := Run([]byte(src), []byte(dst), "old.py", "new.py", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights),
			"def check(a, b, c):\n    init = True\n    res = a and <upd>b</upd>\n    return init and res\n",
		)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights),
			"def check(a, b, c):\n    init = True\n    res = <ins>c and</ins> a and <upd>b_renamed</upd>\n    return init and res\n",
		)
	})
}

func TestPipeline_JSTSTSX_OptionalChainInterfaceRegexModifiers(t *testing.T) {
	t.Run("FullEngine_OptionalChainJS", func(t *testing.T) {
		src := `function getSerializer(ctx, status, contentType) {
  const header = "ok"
  const cached = ctx[kSchemaResponse][status][contentType]
  return cached.compile()
}
`
		dst := `function getSerializer(ctx, status, contentType) {
  const header = "ok"
  const cached = ctx[kSchemaResponse]?.[status]?.[contentType]
  return cached?.compile?.()
}
`
		res, err := Run([]byte(src), []byte(dst), "test.js", "test.js", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), src)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function getSerializer(ctx, status, contentType) {
  const header = "ok"
  const cached = ctx[kSchemaResponse]<ins>?.</ins>[status]<ins>?.</ins>[contentType]
  return cached<ins>?.</ins>compile<ins>?.</ins>()
}
`)
	})

	t.Run("FullEngine_OptionalChainTS", func(t *testing.T) {
		src := `function getSerializer(ctx: Record<string, any>, status: string, contentType: string) {
  const header = "ok";
  const cached = ctx[kSchemaResponse][status][contentType];
  return cached.compile();
}
`
		dst := `function getSerializer(ctx: Record<string, any>, status: string, contentType: string) {
  const header = "ok";
  const cached = ctx[kSchemaResponse]?.[status]?.[contentType];
  return cached?.compile?.();
}
`
		res, err := Run([]byte(src), []byte(dst), "test.ts", "test.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), src)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `function getSerializer(ctx: Record<string, any>, status: string, contentType: string) {
  const header = "ok";
  const cached = ctx[kSchemaResponse]<ins>?.</ins>[status]<ins>?.</ins>[contentType];
  return cached<ins>?.</ins>compile<ins>?.</ins>();
}
`)
	})

	t.Run("FullEngine_TSInterfaceBodyReorder", func(t *testing.T) {
		src := `export interface Config {
  host: string;
  port: number;
  debug: boolean;
  timeout: number;
}
`
		dst := `export interface Config {
  timeout: number;
  host: string;
  port: number;
  debug: boolean;
}
`
		res, err := Run([]byte(src), []byte(dst), "config.ts", "config.ts", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if len(res.Envelope.Actions) != 0 {
			t.Fatalf("expected zero actions for unordered interface_body reorder, got %+v", res.Envelope.Actions)
		}
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), src)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), dst)
	})

	t.Run("FullEngine_JSRegexAndModifiers", func(t *testing.T) {
		src := `const re = /foo\d+/gi
const ratio = total / count
const labels = { get: 1, set: 2, static: 3 }
class Foo {
  static bar () {
    return 1
  }
  get baz () {
    return this._baz
  }
}
`
		dst := `const re = /bar\d+/gi
const ratio = total / count
const labels = { get: 1, set: 2, static: 3 }
class Foo {
  bar () {
    return 1
  }
  set baz (v) {
    this._baz = v
  }
}
`
		res, err := Run([]byte(src), []byte(dst), "test.js", "test.js", DiffOptions{
			EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
		})
		if err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), `const re = /<upd>foo</upd>\d+/gi
const ratio = total / count
const labels = { get: 1, set: 2, static: 3 }
class Foo {
  <del>static</del> bar () {
    return 1
  }
  <del>get</del> baz () {
    <del>return</del> <mov>this._baz</mov>
  }
}
`)
		testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), `const re = /<upd>bar</upd>\d+/gi
const ratio = total / count
const labels = { get: 1, set: 2, static: 3 }
class Foo {
  bar () {
    return 1
  }
  <ins>set</ins> baz (<ins>v</ins>) {
    <mov>this._baz</mov> <ins>= v</ins>
  }
}
`)
	})
}

func TestUnmatchedCallWrapperMismatch_Visual_Go(t *testing.T) {
	src := `package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineMerged = dropBlankMoveSpans(lineMerged, fileBytes[lineIndex[line]:])
	}
	return lineMerged
}
`
	dst := `package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineBytes := fileBytes[lineIndex[line]:]
		lineMerged = dropBlankMoveSpans(lineMerged, lineBytes)
		lineMerged = mergeWhitespaceGaps(lineMerged, lineBytes)
	}
	return lineMerged
}
`
	res, err := Run([]byte(src), []byte(dst), "test.go", "test.go", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		lineMerged = dropBlankMoveSpans(lineMerged<del>,</del> <mov>fileBytes[lineIndex[line]:]</mov>)
	}
	return lineMerged
}
`
	expectedRight := `package p

func f(side string, lineMerged []int, fileBytes []byte, lineIndex []int, line int) []int {
	if side == "right" {
		<ins>lineBytes :=</ins> <mov>fileBytes[lineIndex[line]:]</mov>
		lineMerged = dropBlankMoveSpans(lineMerged<ins>, lineBytes</ins>)
		<ins>lineMerged = mergeWhitespaceGaps(lineMerged, lineBytes)</ins>
	}
	return lineMerged
}
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}

func TestUnmatchedCallAssignmentMismatch_Visual_ZigTry(t *testing.T) {
	src := `fn f(side: []const u8, line_merged: []const i32, file_bytes: []const u8, line_index: []const usize, line: usize) ![]const i32 {
    var out = line_merged;
    if (std.mem.eql(u8, side, "right")) {
        out = try dropBlankMoveSpans(out, file_bytes[line_index[line]..]);
    }
    return out;
}
`
	dst := `fn f(side: []const u8, line_merged: []const i32, file_bytes: []const u8, line_index: []const usize, line: usize) ![]const i32 {
    var out = line_merged;
    if (std.mem.eql(u8, side, "right")) {
        const line_bytes = try file_bytes[line_index[line]..];
        out = try dropBlankMoveSpans(out, line_bytes);
        out = try mergeWhitespaceGaps(out, line_bytes);
    }
    return out;
}
`
	res, err := Run([]byte(src), []byte(dst), "test.zig", "test.zig", DiffOptions{
		EnvelopeOpts: serialize.EnvelopeOptions{IncludeHighlights: true},
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	expectedLeft := `fn f(side: []const u8, line_merged: []const i32, file_bytes: []const u8, line_index: []const usize, line: usize) ![]const i32 {
    var out = line_merged;
    if (std.mem.eql(u8, side, "right")) {
        out = try dropBlankMoveSpans(out<del>,</del> <mov>file_bytes[line_index[line]..]</mov>);
    }
    return out;
}
`
	expectedRight := `fn f(side: []const u8, line_merged: []const i32, file_bytes: []const u8, line_index: []const usize, line: usize) ![]const i32 {
    var out = line_merged;
    if (std.mem.eql(u8, side, "right")) {
        <ins>const line_bytes = try </ins><mov>file_bytes[line_index[line]..]</mov><ins>;</ins>
        out = try dropBlankMoveSpans(out<ins>, line_bytes</ins>);
        <ins>out = try mergeWhitespaceGaps(out, line_bytes);</ins>
    }
    return out;
}
`
	testutil.AssertTagged(t, src, toTestSpans(res.Envelope.LeftHighlights), expectedLeft)
	testutil.AssertTagged(t, dst, toTestSpans(res.Envelope.RightHighlights), expectedRight)
}
