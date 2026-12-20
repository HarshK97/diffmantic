package pipeline

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/comments"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/postprocess"
	"github.com/HarshK97/diffmantic/internal/serialize"
	"github.com/HarshK97/diffmantic/internal/treesitter"
)

// MaxASTFileSize caps the file size for AST parsing before falling back to line diffing.
const MaxASTFileSize = 1024 * 1024

// MaxASTNodes caps the native CST node count before Go AST ingestion and matching.
const MaxASTNodes = 100000

// DiffOptions configures parsing limits, comment handling, and output options.
type DiffOptions struct {
	ParseErrorLimit      int
	DisableErrorFallback bool
	DisableSizeLimit     bool
	MaxASTFileSize       int
	DisableNodeLimit     bool
	MaxASTNodes          int
	IsConflict           bool
	IgnoreComments       bool
	ForceBinary          bool
	ForceText            bool
	EnvelopeOpts         serialize.EnvelopeOptions
}

// DiffResult holds the computed ASTs, mappings, edit script, and serialized envelope.
type DiffResult struct {
	SrcBytes           []byte
	DstBytes           []byte
	SrcFile            string
	DstFile            string
	IsBinary           bool
	SrcAST             *treesitter.ASTNode
	DstAST             *treesitter.ASTNode
	MatchResult        *engine.MatchResult
	EditScript         *actions.EditScript
	Envelope           *serialize.Envelope
	FallbackAnnotation string
}

// IsBinary detects whether a byte buffer contains binary data (null bytes in the first 8000 bytes).
func IsBinary(data []byte) bool {
	sample := data
	if len(sample) > 8000 {
		sample = sample[:8000]
	}
	return bytes.IndexByte(sample, 0) != -1
}

// HasConflictMarkers checks if the buffer contains Git merge conflict markers.
func HasConflictMarkers(data []byte) bool {
	hasStart := bytes.HasPrefix(data, []byte("<<<<<<<")) || bytes.Contains(data, []byte("\n<<<<<<<"))
	hasEnd := bytes.Contains(data, []byte("\n>>>>>>>")) || bytes.Contains(data, []byte(">>>>>>>\n"))
	return hasStart && hasEnd
}

// Run executes the diffmantic semantic diff pipeline on in-memory buffers.
// It parses ASTs and computes line partitions concurrently.
func Run(srcBytes, dstBytes []byte, srcFile, dstFile string, opts DiffOptions) (*DiffResult, error) {
	envOpts := opts.EnvelopeOpts
	if !envOpts.IncludeActions && !envOpts.IncludeAlignment && !envOpts.IncludeHighlights {
		envOpts = serialize.EnvelopeOptions{
			IncludeActions:    true,
			IncludeAlignment:  true,
			IncludeHighlights: true,
		}
	}
	if !envOpts.SignificantWhitespace {
		envOpts.SignificantWhitespace = treesitter.DetectSignificantWhitespace(srcFile, dstFile)
	}

	if opts.ForceBinary || ((IsBinary(srcBytes) || IsBinary(dstBytes)) && !opts.ForceText) {
		return &DiffResult{
			SrcBytes: srcBytes,
			DstBytes: dstBytes,
			SrcFile:  srcFile,
			DstFile:  dstFile,
			IsBinary: true,
			Envelope: &serialize.Envelope{
				Version:  serialize.SchemaVersion,
				IsBinary: true,
			},
		}, nil
	}

	fallbackResult := func(reason serialize.FallbackReason, annotation string) (*DiffResult, error) {
		env := serialize.BuildLineDiffEnvelopeWithOptions(srcBytes, dstBytes, envOpts)
		env.FallbackReason = reason
		return &DiffResult{
			SrcBytes:           srcBytes,
			DstBytes:           dstBytes,
			SrcFile:            srcFile,
			DstFile:            dstFile,
			Envelope:           env,
			FallbackAnnotation: annotation,
		}, nil
	}

	langA, _ := treesitter.DetectLanguage(srcFile)
	langB, _ := treesitter.DetectLanguage(dstFile)

	if langA == nil && len(srcBytes) == 0 {
		langA = langB
	}
	if langB == nil && len(dstBytes) == 0 {
		langB = langA
	}

	// If either language is unknown or languages differ (cross-language diff),
	// fall back to clean line diffing without a terminal parse error annotation.
	if langA == nil || langB == nil || langA.Name != langB.Name {
		if langA == nil || langB == nil {
			return fallbackResult(serialize.FallbackReasonUnsupportedLanguage, "")
		}
		return fallbackResult(serialize.FallbackReasonMismatchedLanguages, "")
	}

	// Parse .h pairs as C++ first (its grammar is a near-superset of C) and
	// retry as C below if either side hits parse errors.
	isHeaderPair := langA.Name == "c" &&
		(treesitter.IsHeaderFile(srcFile) || len(srcBytes) == 0) &&
		(treesitter.IsHeaderFile(dstFile) || len(dstBytes) == 0)
	parseLang := langA.Name
	if isHeaderPair {
		parseLang = "cpp"
	}

	if opts.IsConflict || (HasConflictMarkers(srcBytes) || HasConflictMarkers(dstBytes)) {
		return fallbackResult(serialize.FallbackReasonConflict, serialize.FallbackAnnotationConflict)
	}

	maxSize := cmp.Or(opts.MaxASTFileSize, MaxASTFileSize)

	exceedsSize := !opts.DisableSizeLimit && (len(srcBytes) > maxSize || len(dstBytes) > maxSize)
	if exceedsSize {
		return fallbackResult(
			serialize.FallbackReasonFileSizeLimit,
			serialize.FormatFallbackAnnotationSizeLimit(max(len(srcBytes), len(dstBytes))),
		)
	}

	maxNodes := 0
	if !opts.DisableNodeLimit {
		maxNodes = cmp.Or(opts.MaxASTNodes, MaxASTNodes)
	}

	var (
		srcAST      *treesitter.ASTNode
		dstAST      *treesitter.ASTNode
		srcErr      error
		dstErr      error
		srcComments []comments.CommentBlock
		dstComments []comments.CommentBlock
		wg          sync.WaitGroup
	)

	wg.Go(func() {
		srcAST, srcErr = treesitter.ParseWithNodeLimit(srcBytes, parseLang, maxNodes)
		if !opts.IgnoreComments && srcAST != nil {
			srcComments = comments.ExtractComments(srcAST)
		}
	})
	wg.Go(func() {
		dstAST, dstErr = treesitter.ParseWithNodeLimit(dstBytes, parseLang, maxNodes)
		if !opts.IgnoreComments && dstAST != nil {
			dstComments = comments.ExtractComments(dstAST)
		}
	})

	part := engine.NewLinePartition(srcBytes, dstBytes)
	wg.Wait()

	var srcNodeErr, dstNodeErr *treesitter.NodeLimitError
	if errors.As(srcErr, &srcNodeErr) || errors.As(dstErr, &dstNodeErr) {
		maxCount := 0
		if srcNodeErr != nil {
			maxCount = srcNodeErr.Count
		}
		if dstNodeErr != nil && dstNodeErr.Count > maxCount {
			maxCount = dstNodeErr.Count
		}
		return fallbackResult(
			serialize.FallbackReasonNodeLimit,
			serialize.FormatFallbackAnnotationNodeLimit(maxCount),
		)
	}

	if isHeaderPair && srcAST != nil && dstAST != nil {
		if cppErrs := treesitter.ErrorNodeCount(srcAST) + treesitter.ErrorNodeCount(dstAST); cppErrs > 0 {
			var (
				cSrc, cDst       *treesitter.ASTNode
				cSrcErr, cDstErr error
				cWg              sync.WaitGroup
			)
			cWg.Go(func() {
				cSrc, cSrcErr = treesitter.ParseWithNodeLimit(srcBytes, "c", maxNodes)
			})
			cWg.Go(func() {
				cDst, cDstErr = treesitter.ParseWithNodeLimit(dstBytes, "c", maxNodes)
			})
			cWg.Wait()
			if cSrcErr == nil && cDstErr == nil && cSrc != nil && cDst != nil &&
				treesitter.ErrorNodeCount(cSrc)+treesitter.ErrorNodeCount(cDst) < cppErrs {
				srcAST, dstAST = cSrc, cDst
				if !opts.IgnoreComments {
					srcComments = comments.ExtractComments(srcAST)
					dstComments = comments.ExtractComments(dstAST)
				}
			}
		}
	}

	hasParseError := !opts.DisableErrorFallback && ((srcAST != nil && srcAST.ParseErrorCount > opts.ParseErrorLimit) ||
		(dstAST != nil && dstAST.ParseErrorCount > opts.ParseErrorLimit))

	if srcAST == nil || dstAST == nil || hasParseError {
		return fallbackResult(serialize.FallbackReasonParseError, serialize.FallbackAnnotationParseError)
	}

	matchResult := engine.Match(srcAST, dstAST, srcBytes, dstBytes, part)

	var (
		commentRes *comments.DiffResult
		es         *actions.EditScript
		wgPost     sync.WaitGroup
	)

	wgPost.Go(func() {
		es = actions.GenerateEditScript(srcAST, dstAST, matchResult.Mappings)
	})

	if !opts.IgnoreComments && (len(srcComments) > 0 || len(dstComments) > 0) {
		wgPost.Go(func() {
			commentRes = comments.DiffComments(srcComments, dstComments, matchResult.Mappings)
		})
	}

	wgPost.Wait()

	if commentRes != nil {
		for _, act := range commentRes.Actions {
			es.Add(act)
		}
		if len(commentRes.LineMappings) > 0 {
			envOpts.CommentLineMappings = commentRes.LineMappings
		}
	}

	es = postprocess.Run(es, matchResult.Mappings, srcAST, dstAST)

	env, err := serialize.BuildEnvelopeWithOptions(es, matchResult.Mappings, srcAST, dstAST, srcBytes, dstBytes, envOpts)
	if err != nil {
		return nil, fmt.Errorf("building envelope: %w", err)
	}

	return &DiffResult{
		SrcBytes:    srcBytes,
		DstBytes:    dstBytes,
		SrcFile:     srcFile,
		DstFile:     dstFile,
		SrcAST:      srcAST,
		DstAST:      dstAST,
		MatchResult: matchResult,
		EditScript:  es,
		Envelope:    env,
	}, nil
}

// RunFiles reads two files from disk and executes the diffmantic pipeline.
func RunFiles(fileA, fileB string, opts DiffOptions) (*DiffResult, error) {
	srcBytes, err := os.ReadFile(fileA)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", fileA, err)
	}
	dstBytes, err := os.ReadFile(fileB)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", fileB, err)
	}
	return Run(srcBytes, dstBytes, fileA, fileB, opts)
}
