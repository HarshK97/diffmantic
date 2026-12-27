package treesitter

import (
	"cmp"
	"strings"

	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// IngestFlatAST converts the flat node buffer into a full ASTNode tree,
// applying language rules, labels, subtree hashes, and parent-edge fields.
// The symbols and fields tables are indexed by native symbol and field IDs.
func IngestFlatAST(nodes []FlatNode, symbols, fields []string, src []byte, langName string) *ASTNode {
	if len(nodes) == 0 {
		return nil
	}

	r := rules.Get(langName)
	srcLen := uint32(len(src))

	slab := make([]ASTNode, len(nodes))
	flatToAST := make([]*ASTNode, len(nodes))
	flatTrivia := make([]SyntaxTriviaBlock, len(nodes))
	ctx := ingestContext{
		nodes:      nodes,
		symbols:    symbols,
		src:        src,
		langName:   langName,
		rules:      r,
		srcLen:     srcLen,
		flatToAST:  flatToAST,
		flatTrivia: flatTrivia,
		slab:       slab,
	}
	root := buildFromIndex(0, nil, &ctx)
	if root != nil {
		root.Language = langName
		root.ParseErrorCount = ctx.errCount
		root.HasError = ctx.errCount > 0
		root.ComputeHashes()
		index := ensureIndex(root, ctx.slabIdx)
		index.Fields = fields
		hasElided := r != nil && r.HasElided()
		for flatIdx, astNode := range flatToAST {
			if astNode == nil || astNode.Index != index {
				continue
			}
			index.SyntaxTrivia[astNode.ID] = flatTrivia[flatIdx]
			fn := &nodes[flatIdx]
			// Skip elided wrappers when matching the CST parent; leave flattened grandchildren unattached.
			pIdx := fn.ParentIdx
			if hasElided {
				for pIdx != FlatNodeNone && int(pIdx) < len(nodes) && flatToAST[pIdx] == nil {
					pIdx = nodes[pIdx].ParentIdx
				}
			}
			if astNode.Parent != nil && pIdx != FlatNodeNone && int(pIdx) < len(flatToAST) && flatToAST[pIdx] == astNode.Parent {
				index.ChildFields[astNode.ID] = fn.FieldID
			}
		}
		attachTrivia(root, nodes, symbols, src, langName, r, flatToAST)
	}
	return root
}

type ingestContext struct {
	nodes      []FlatNode
	symbols    []string
	src        []byte
	langName   string
	rules      *rules.Rules
	srcLen     uint32
	flatToAST  []*ASTNode
	flatTrivia []SyntaxTriviaBlock
	slab       []ASTNode
	slabIdx    int
	errCount   int
}

func (c *ingestContext) allocNode() *ASTNode {
	if c.slabIdx < len(c.slab) {
		n := &c.slab[c.slabIdx]
		c.slabIdx++
		return n
	}
	return &ASTNode{}
}

func buildFromIndex(idx uint32, parent *ASTNode, ctx *ingestContext) *ASTNode {
	nodes := ctx.nodes
	if int(idx) >= len(nodes) {
		return nil
	}
	symbols := ctx.symbols
	src := ctx.src
	r := ctx.rules
	srcLen := ctx.srcLen
	flatToAST := ctx.flatToAST
	flatTrivia := ctx.flatTrivia

	fn := &nodes[idx]
	isError := (fn.Flags & FlatNodeError) != 0
	isMissing := (fn.Flags & FlatNodeMissing) != 0
	isOpaque := isError && !isMissing && qualifiesOpaqueError(idx, ctx)

	var rawType string
	if isError {
		rawType = "ERROR"
	} else if int(fn.TypeID) < len(symbols) {
		rawType = symbols[fn.TypeID]
	}
	if isMissing {
		rawType = "MISSING " + rawType
	}

	isLeaf := isOpaque || fn.ChildCount == 0 || (r != nil && r.IsFlattened(rawType))
	var label string
	if isLeaf {
		start, end := min(fn.StartByte, srcLen), min(fn.EndByte, srcLen)
		start = min(start, end)
		label = strings.TrimSpace(string(src[start:end]))
	}

	if isError && !isOpaque {
		ctx.errCount++
	}

	if !isOpaque && r != nil && r.IsIgnored(rawType, label) {
		return nil
	}

	node := ctx.allocNode()
	node.Type = rawType
	node.Parent = parent
	node.StartByte = fn.StartByte
	node.EndByte = fn.EndByte
	node.StartRow = fn.StartRow
	node.StartCol = fn.StartCol
	node.EndRow = fn.EndRow
	node.EndCol = fn.EndCol
	node.IsOpaque = isOpaque
	flatToAST[idx] = node

	if isLeaf {
		node.Label = label
	}

	if isOpaque {
		// Leave descendants out of flatToAST so comments inside roll up to this node.
		return node
	}

	if r != nil {
		if alias, ok := r.Alias(node.Type, label); ok {
			node.Type = alias
		}
		if isLeaf && r.IsKeyword(node.Type, label) {
			node.IsKeyword = true
		}
		if r.IsUnordered(node.Type) {
			node.IsUnordered = true
		}
	}

	isContainer := (r != nil && (r.IsContainer(node.Type) || r.IsContainer(rawType))) || (r == nil && (rules.IsContainer(node.Type) || rules.IsContainer(rawType)))
	if isContainer {
		oStart, oEnd, cStart, cEnd := scanContainerDelims(fn, ctx)
		flatTrivia[idx].OpeningStart = oStart
		flatTrivia[idx].OpeningEnd = oEnd
		flatTrivia[idx].ClosingStart = cStart
		flatTrivia[idx].ClosingEnd = cEnd
	}

	appendASTChildren(fn.FirstChildIdx, node, ctx)

	if r != nil && r.IsFlattened(rawType) {
		var flattenedChildren []*ASTNode
		for _, child := range node.Children {
			flattenedChildren = append(flattenedChildren, child.Children...)
			for _, grandchild := range child.Children {
				grandchild.Parent = node
			}
		}
		node.Children = flattenedChildren
	}

	return node
}

func isElidedFlatNode(idx uint32, nodes []FlatNode, symbols []string, r *rules.Rules) bool {
	if r == nil || !r.HasElided() || int(idx) >= len(nodes) {
		return false
	}
	fn := &nodes[idx]
	// Keep the root so we always return a tree, and keep error/missing nodes visible for fallback.
	if fn.ParentIdx == FlatNodeNone || (fn.Flags&(FlatNodeError|FlatNodeMissing)) != 0 {
		return false
	}
	if int(fn.TypeID) >= len(symbols) {
		return false
	}
	return r.IsElided(symbols[fn.TypeID])
}

func appendASTChildren(firstChildIdx uint32, parent *ASTNode, ctx *ingestContext) {
	nodes := ctx.nodes
	symbols := ctx.symbols
	src := ctx.src
	r := ctx.rules
	srcLen := ctx.srcLen
	hasElided := r != nil && r.HasElided()

	childIdx := firstChildIdx
	for childIdx != FlatNodeNone && int(childIdx) < len(nodes) {
		cfn := &nodes[childIdx]

		if hasElided && isElidedFlatNode(childIdx, nodes, symbols, r) {
			appendASTChildren(cfn.FirstChildIdx, parent, ctx)
			childIdx = cfn.NextSiblingIdx
			continue
		}

		if child := buildFromIndex(childIdx, parent, ctx); child != nil {
			parent.Children = append(parent.Children, child)

			nextIdx := nextEffectiveSibling(childIdx, nodes, symbols, r)
			for nextIdx != FlatNodeNone && int(nextIdx) < len(nodes) {
				nfn := &nodes[nextIdx]
				var nType string
				if int(nfn.TypeID) < len(symbols) {
					nType = symbols[nfn.TypeID]
				}
				isComment := (r != nil && r.IsComment(nType)) || (r == nil && rules.IsComment(nType))
				if isComment || nType == "\n" {
					nextIdx = nextEffectiveSibling(nextIdx, nodes, symbols, r)
					continue
				}
				break
			}
			if nextIdx != FlatNodeNone && int(nextIdx) < len(nodes) {
				pfn := &nodes[nextIdx]
				var pType string
				if int(pfn.TypeID) < len(symbols) {
					pType = symbols[pfn.TypeID]
				}
				var pText string
				if pfn.ChildCount == 0 && pfn.StartByte < srcLen {
					pStart, pEnd := min(pfn.StartByte, srcLen), min(pfn.EndByte, srcLen)
					if pStart <= pEnd {
						pText = string(src[pStart:pEnd])
					}
				}
				pTok := cmp.Or(pText, pType)
				isSep := r.IsTrailingSeparator(pTok)
				if pfn.ChildCount == 0 && pfn.EndByte > pfn.StartByte && isSep {
					ctx.flatTrivia[childIdx].TrailingStart = pfn.StartByte
					ctx.flatTrivia[childIdx].TrailingEnd = pfn.EndByte
				}
			}
		}
		childIdx = cfn.NextSiblingIdx
	}
}

func firstEffectiveChild(parentIdx uint32, nodes []FlatNode, symbols []string, r *rules.Rules) uint32 {
	if parentIdx == FlatNodeNone || int(parentIdx) >= len(nodes) {
		return FlatNodeNone
	}
	cur := nodes[parentIdx].FirstChildIdx
	if r == nil || !r.HasElided() {
		return cur
	}
	for cur != FlatNodeNone && int(cur) < len(nodes) && isElidedFlatNode(cur, nodes, symbols, r) {
		if first := nodes[cur].FirstChildIdx; first != FlatNodeNone && int(first) < len(nodes) {
			cur = first
			continue
		}
		return nextEffectiveSibling(cur, nodes, symbols, r)
	}
	return cur
}

func nextEffectiveSibling(idx uint32, nodes []FlatNode, symbols []string, r *rules.Rules) uint32 {
	if idx == FlatNodeNone || int(idx) >= len(nodes) {
		return FlatNodeNone
	}
	if r == nil || !r.HasElided() {
		return nodes[idx].NextSiblingIdx
	}
	cur := idx
	descend := false
	for {
		if descend && isElidedFlatNode(cur, nodes, symbols, r) {
			if first := nodes[cur].FirstChildIdx; first != FlatNodeNone && int(first) < len(nodes) {
				cur = first
				continue
			}
		} else if descend {
			return cur
		}
		if next := nodes[cur].NextSiblingIdx; next != FlatNodeNone && int(next) < len(nodes) {
			cur = next
			descend = true
			continue
		}
		pIdx := nodes[cur].ParentIdx
		if pIdx == FlatNodeNone || int(pIdx) >= len(nodes) || !isElidedFlatNode(pIdx, nodes, symbols, r) {
			return FlatNodeNone
		}
		cur = pIdx
		descend = false
	}
}

func qualifiesOpaqueError(idx uint32, ctx *ingestContext) bool {
	nodes := ctx.nodes
	symbols := ctx.symbols
	r := ctx.rules
	fn := &nodes[idx]

	// Reject root and top-level ERROR nodes so file-level syntax errors still fall back.
	pIdx := fn.ParentIdx
	for pIdx != FlatNodeNone && int(pIdx) < len(nodes) && isElidedFlatNode(pIdx, nodes, symbols, r) {
		pIdx = nodes[pIdx].ParentIdx
	}
	if pIdx == FlatNodeNone || int(pIdx) >= len(nodes) || nodes[pIdx].ParentIdx == FlatNodeNone {
		return false
	}

	// Cap at two rows before scanning descendants so large multi-line errors bail in O(1).
	if fn.EndRow < fn.StartRow || fn.EndRow-fn.StartRow > 1 {
		return false
	}

	// Skip ERROR nodes wrapping statements, declarations, blocks, or nested errors.
	for k := idx + 1; k < uint32(len(nodes)) && nodes[k].ParentIdx != FlatNodeNone && nodes[k].ParentIdx >= idx; k++ {
		dn := &nodes[k]
		if (dn.Flags & (FlatNodeError | FlatNodeMissing)) != 0 {
			return false
		}
		var dType string
		if int(dn.TypeID) < len(symbols) {
			dType = symbols[dn.TypeID]
		}
		if r != nil {
			if r.IsStatement(dType) || r.IsDeclaration(dType) || r.IsBlock(dType) {
				return false
			}
		} else if rules.IsStatement(dType) || rules.IsDeclaration(dType) || rules.IsBlock(dType) {
			return false
		}
	}

	start, end := min(fn.StartByte, ctx.srcLen), min(fn.EndByte, ctx.srcLen)
	start = min(start, end)
	if !scanOpaqueDelimiters(ctx.src[start:end]) {
		return false
	}

	// Allow indentation blocks (no opening delimiter), but reject when any enclosing
	// bracketed container is unclosed or lost its closing delimiter to the error.
	cur := fn.ParentIdx
	for cur != FlatNodeNone && int(cur) < len(nodes) {
		anc := &nodes[cur]
		var aType string
		if int(anc.TypeID) < len(symbols) {
			aType = symbols[anc.TypeID]
		}
		isContainer := (r != nil && r.IsContainer(aType)) || (r == nil && rules.IsContainer(aType))
		if isContainer {
			_, openingEnd, closingStart, _ := scanContainerDelims(anc, ctx)
			if (openingEnd > 0 && closingStart == 0) || (closingStart > 0 && fn.EndByte > closingStart) {
				return false
			}
		}
		cur = anc.ParentIdx
	}

	return true
}

func scanContainerDelims(pfn *FlatNode, ctx *ingestContext) (openingStart, openingEnd, closingStart, closingEnd uint32) {
	nodes := ctx.nodes
	symbols := ctx.symbols
	r := ctx.rules
	src := ctx.src
	srcLen := ctx.srcLen

	foundOpening := false
	childIdx := pfn.FirstChildIdx
	for childIdx != FlatNodeNone && int(childIdx) < len(nodes) {
		cfn := &nodes[childIdx]
		cTerminal := cfn.ChildCount == 0
		cAnonymous := (cfn.Flags & FlatNodeNamed) == 0
		var cType string
		if int(cfn.TypeID) < len(symbols) {
			cType = symbols[cfn.TypeID]
		}
		var cText string
		if cTerminal && cfn.StartByte < srcLen {
			start, end := min(cfn.StartByte, srcLen), min(cfn.EndByte, srcLen)
			if start <= end {
				cText = string(src[start:end])
			}
		}
		if cTerminal && (cAnonymous || (r != nil && r.IsIgnored(cType, cText))) {
			tok := cmp.Or(cText, cType)
			if !foundOpening && r.IsOpeningDelimiter(tok) && cfn.EndByte > cfn.StartByte {
				openingStart = cfn.StartByte
				openingEnd = cfn.EndByte
				foundOpening = true
			} else if r.IsClosingDelimiter(tok) && cfn.EndByte > cfn.StartByte {
				if tok != "|" || (foundOpening && cfn.StartByte >= openingEnd) {
					closingStart = cfn.StartByte
					closingEnd = cfn.EndByte
				}
			}
		}
		childIdx = cfn.NextSiblingIdx
	}
	return openingStart, openingEnd, closingStart, closingEnd
}

func scanOpaqueDelimiters(src []byte) bool {
	semis := 0
	for _, b := range src {
		switch b {
		case '{', '}':
			return false
		case ';':
			semis++
			if semis > 1 {
				return false
			}
		}
	}
	return true
}

func attachTrivia(root *ASTNode, nodes []FlatNode, symbols []string, src []byte, langName string, r *rules.Rules, flatToAST []*ASTNode) {
	if root == nil || len(nodes) == 0 {
		return
	}
	srcLen := uint32(len(src))

	isComment := func(nodeType string) bool {
		if r != nil {
			return r.IsComment(nodeType)
		}
		return rules.IsComment(nodeType)
	}
	isOuterDocMarker := func(nodeType string) bool {
		if r != nil {
			return r.IsOuterDocCommentMarker(nodeType)
		}
		return rules.IsOuterDocCommentMarker(nodeType)
	}
	isInnerDocMarker := func(nodeType string) bool {
		if r != nil {
			return r.IsInnerDocCommentMarker(nodeType)
		}
		return rules.IsInnerDocCommentMarker(nodeType)
	}
	isExplicitDocDecl := func(nodeType string) bool {
		if r != nil {
			return r.IsExplicitDocDeclaration(nodeType)
		}
		return rules.IsExplicitDocDeclaration(nodeType)
	}

	type commentSiblingInfo struct {
		prevCode         uint32
		nextCode         uint32
		separatedByBlank bool
	}

	var (
		lastCodeByParent map[uint32]uint32
		siblingTrivia    map[uint32]commentSiblingInfo
		commentRun       []uint32
	)
	scanParentSiblings := func(pIdx uint32) {
		// Scan each parent's effective children once so trailing and leading
		// comment lookups stay O(N) on comment-heavy blocks.
		if _, scanned := lastCodeByParent[pIdx]; scanned {
			return
		}
		if lastCodeByParent == nil {
			lastCodeByParent = make(map[uint32]uint32)
			siblingTrivia = make(map[uint32]commentSiblingInfo)
		}
		flushRun := func(nextCode uint32, separated bool) {
			for _, cIdx := range commentRun {
				info := siblingTrivia[cIdx]
				info.nextCode = nextCode
				info.separatedByBlank = separated
				siblingTrivia[cIdx] = info
			}
			commentRun = commentRun[:0]
		}

		lastCode := FlatNodeNone
		var runEndRow uint32
		sIdx := firstEffectiveChild(pIdx, nodes, symbols, r)
		for sIdx != FlatNodeNone && int(sIdx) < len(nodes) {
			sType := ""
			if int(nodes[sIdx].TypeID) < len(symbols) {
				sType = symbols[nodes[sIdx].TypeID]
			}
			if isComment(sType) {
				if len(commentRun) > 0 && nodes[sIdx].StartRow > runEndRow+1 {
					flushRun(FlatNodeNone, true)
				}
				siblingTrivia[sIdx] = commentSiblingInfo{prevCode: lastCode, nextCode: FlatNodeNone}
				commentRun = append(commentRun, sIdx)
				if len(commentRun) == 1 {
					runEndRow = effectiveEndRow(&nodes[sIdx])
				} else {
					runEndRow = max(runEndRow, effectiveEndRow(&nodes[sIdx]))
				}
			} else if sType != "\n" {
				if r == nil || (!r.IsDelimiter(sType, sType) && !r.IsPunctuation(sType)) {
					if len(commentRun) > 0 {
						if nodes[sIdx].StartRow > runEndRow+1 {
							flushRun(FlatNodeNone, true)
						} else {
							flushRun(sIdx, false)
						}
					}
					lastCode = sIdx
				}
			}
			sIdx = nextEffectiveSibling(sIdx, nodes, symbols, r)
		}
		if len(commentRun) > 0 {
			flushRun(FlatNodeNone, false)
		}
		lastCodeByParent[pIdx] = lastCode
	}
	lookupSiblingTrivia := func(pIdx, commentIdx uint32) (commentSiblingInfo, bool) {
		if pIdx == FlatNodeNone || int(pIdx) >= len(nodes) {
			return commentSiblingInfo{prevCode: FlatNodeNone, nextCode: FlatNodeNone}, false
		}
		scanParentSiblings(pIdx)
		if info, ok := siblingTrivia[commentIdx]; ok {
			return info, true
		}
		// Fall back to the parent's last code sibling for comments nested under
		// ignored or opaque nodes.
		return commentSiblingInfo{prevCode: lastCodeByParent[pIdx], nextCode: FlatNodeNone}, false
	}

	for idx := range nodes {
		fn := &nodes[idx]
		var rawType string
		if int(fn.TypeID) < len(symbols) {
			rawType = symbols[fn.TypeID]
		}
		if !isComment(rawType) {
			continue
		}

		// Skip child comments whose ancestor is already a comment (e.g. Rust doc_comment wrapping line_comment)
		isChildComment := false
		for pIdx := fn.ParentIdx; pIdx != FlatNodeNone && int(pIdx) < len(nodes); pIdx = nodes[pIdx].ParentIdx {
			pType := ""
			if int(nodes[pIdx].TypeID) < len(symbols) {
				pType = symbols[nodes[pIdx].TypeID]
			}
			if isComment(pType) {
				isChildComment = true
				break
			}
		}
		if isChildComment {
			continue
		}

		start := min(fn.StartByte, srcLen)
		end := min(fn.EndByte, srcLen)
		start = min(start, end)
		cb := &CommentBlock{
			Type:      rawType,
			Text:      string(src[start:end]),
			StartByte: start,
			EndByte:   end,
			StartRow:  int(fn.StartRow),
			StartCol:  int(fn.StartCol),
			EndRow:    int(fn.EndRow),
			EndCol:    int(fn.EndCol),
			Language:  langName,
			IsComment: true,
		}

		// 1. Find the CST parent node and its nearest ASTNode
		pIdx := fn.ParentIdx
		for pIdx != FlatNodeNone && int(pIdx) < len(nodes) && flatToAST[pIdx] == nil {
			pIdx = nodes[pIdx].ParentIdx
		}
		parentAST := root
		if pIdx != FlatNodeNone && int(pIdx) < len(nodes) && flatToAST[pIdx] != nil {
			parentAST = flatToAST[pIdx]
		}
		cb.ContainerNode = parentAST

		// Trailing trivia: attach to the preceding code node on the same line.
		sibInfo, sibCached := lookupSiblingTrivia(pIdx, uint32(idx))
		lastPrevIdx := sibInfo.prevCode

		if lastPrevIdx != FlatNodeNone {
			prev := &nodes[lastPrevIdx]
			if prev.EndRow == fn.StartRow && prev.EndByte <= fn.StartByte {
				target := findLastASTNode(lastPrevIdx, nodes, flatToAST)
				if target != nil {
					if target.Parent != nil {
						cb.ParentType = target.Parent.Type
						cb.ParentStart = target.Parent.StartByte
						cb.ParentEnd = target.Parent.EndByte
						cb.ParentRow = int(target.Parent.StartRow)
						cb.ParentEndRow = int(target.Parent.EndRow)
					}
					if enc := findEnclosingDecl(target, r); enc != nil {
						setCommentScope(cb, enc, "body")
					} else if target.Parent != root && !isImportNodeOrInsideImport(target, r) {
						setCommentScope(cb, target, "")
					}
					cb.AnchorNode = target
					target.TrailingTrivia = append(target.TrailingTrivia, cb)
					continue
				}
			}
		}

		isOuterDoc := hasCommentMarkerChild(fn, nodes, symbols, isOuterDocMarker) || (r != nil && r.IsOuterDocCommentText(cb.Text))
		isInnerDoc := hasCommentMarkerChild(fn, nodes, symbols, isInnerDocMarker)

		// Leading trivia: attach to the next non-comment node in the same CST parent
		// unless separated by a blank line or marked as an inner doc comment.
		nextCodeIdx := sibInfo.nextCode
		separatedByBlank := sibInfo.separatedByBlank
		if !sibCached {
			nextCodeIdx = FlatNodeNone
			separatedByBlank = false
			lastEndRow := effectiveEndRow(fn)
			nextIdx := nextEffectiveSibling(uint32(idx), nodes, symbols, r)
			for nextIdx != FlatNodeNone && int(nextIdx) < len(nodes) {
				nType := ""
				if int(nodes[nextIdx].TypeID) < len(symbols) {
					nType = symbols[nodes[nextIdx].TypeID]
				}
				if isComment(nType) {
					if nodes[nextIdx].StartRow > lastEndRow+1 {
						separatedByBlank = true
						break
					}
					lastEndRow = max(lastEndRow, effectiveEndRow(&nodes[nextIdx]))
				} else if nType != "\n" {
					if r == nil || (!r.IsDelimiter(nType, nType) && !r.IsPunctuation(nType)) {
						if nodes[nextIdx].StartRow > lastEndRow+1 {
							separatedByBlank = true
						} else {
							nextCodeIdx = nextIdx
						}
						break
					}
				}
				nextIdx = nextEffectiveSibling(nextIdx, nodes, symbols, r)
			}
		}

		if !isInnerDoc && nextCodeIdx != FlatNodeNone {
			target := findASTNode(nextCodeIdx, nodes, flatToAST)
			if target != nil {
				if target.Parent != nil {
					cb.ParentType = target.Parent.Type
					cb.ParentStart = target.Parent.StartByte
					cb.ParentEnd = target.Parent.EndByte
					cb.ParentRow = int(target.Parent.StartRow)
					cb.ParentEndRow = int(target.Parent.EndRow)
				}

				isAttr := func(t string) bool {
					if r != nil {
						return r.IsAttribute(t)
					}
					return rules.IsAttribute(t)
				}
				isDecl := func(t string) bool {
					if r != nil {
						return r.IsDeclaration(t) && !r.IsLocalVarDeclaration(t) && !r.IsImport(t)
					}
					return rules.IsDeclaration(t) && !rules.IsLocalVarDeclaration(t) && !rules.IsImport(t)
				}
				isDelim := func(t string) bool {
					if r != nil {
						return r.IsDelimiter(t, t) || r.IsPunctuation(t)
					}
					return rules.IsDelimiter(t, t) || rules.IsPunctuation(t)
				}

				declTarget := target
				if isAttr(target.Type) {
					// When comments sit before an attribute or decorator, walk past any
					// stacked attributes and punctuation to bind directly to the declaration.
					currIdx := nextEffectiveSibling(nextCodeIdx, nodes, symbols, r)
					for currIdx != FlatNodeNone && int(currIdx) < len(nodes) {
						cType := ""
						if int(nodes[currIdx].TypeID) < len(symbols) {
							cType = symbols[nodes[currIdx].TypeID]
						}
						if isComment(cType) || cType == "\n" || isAttr(cType) || isDelim(cType) {
							currIdx = nextEffectiveSibling(currIdx, nodes, symbols, r)
							continue
						}
						if cand := findASTNode(currIdx, nodes, flatToAST); cand != nil && isDecl(cand.Type) {
							declTarget = cand
						}
						break
					}
				}

				if isDecl(declTarget.Type) && (!isExplicitDocDecl(declTarget.Type) || isOuterDoc) {
					if declTarget != target && declTarget.Parent != nil {
						cb.ParentType = declTarget.Parent.Type
						cb.ParentStart = declTarget.Parent.StartByte
						cb.ParentEnd = declTarget.Parent.EndByte
						cb.ParentRow = int(declTarget.Parent.StartRow)
						cb.ParentEndRow = int(declTarget.Parent.EndRow)
					}
					setCommentScope(cb, declTarget, "doc")
					cb.AnchorNode = declTarget
					declTarget.LeadingTrivia = append(declTarget.LeadingTrivia, cb)
					continue
				} else if enc := findEnclosingDecl(target.Parent, r); enc != nil {
					setCommentScope(cb, enc, "body")
				} else if parentAST != root && !isImportNodeOrInsideImport(parentAST, r) {
					setCommentScope(cb, parentAST, "body")
				}
				cb.AnchorNode = target
				target.LeadingTrivia = append(target.LeadingTrivia, cb)
				continue
			}
		}

		// Dangling trivia: falls back to the enclosing container if no sibling claimed it.
		cb.ParentType = parentAST.Type
		cb.ParentStart = parentAST.StartByte
		cb.ParentEnd = parentAST.EndByte
		cb.ParentRow = int(parentAST.StartRow)
		cb.ParentEndRow = int(parentAST.EndRow)
		if enc := findEnclosingDecl(parentAST, r); enc != nil {
			setCommentScope(cb, enc, "body")
		} else if parentAST != root && !isImportNodeOrInsideImport(parentAST, r) {
			setCommentScope(cb, parentAST, "body")
		}
		if !separatedByBlank && !isInnerDoc {
			cb.AnchorNode = parentAST
		}
		parentAST.DanglingTrivia = append(parentAST.DanglingTrivia, cb)
	}
}

func setCommentScope(cb *CommentBlock, decl *ASTNode, relPath string) {
	cb.EnclosingDecl = decl
	cb.DeclType = decl.Type
	cb.DeclStart = decl.StartByte
	cb.DeclEnd = decl.EndByte
	cb.RelativePath = relPath
}

func hasCommentMarkerChild(fn *FlatNode, nodes []FlatNode, symbols []string, match func(string) bool) bool {
	if fn == nil {
		return false
	}
	childIdx := fn.FirstChildIdx
	for childIdx != FlatNodeNone && int(childIdx) < len(nodes) {
		cfn := &nodes[childIdx]
		if int(cfn.TypeID) < len(symbols) && match(symbols[cfn.TypeID]) {
			return true
		}
		childIdx = cfn.NextSiblingIdx
	}
	return false
}

// effectiveEndRow subtracts 1 when a grammar includes the trailing newline in a line comment's span (EndCol == 0).
func effectiveEndRow(fn *FlatNode) uint32 {
	if fn.EndCol == 0 && fn.EndRow > fn.StartRow {
		return fn.EndRow - 1
	}
	return fn.EndRow
}

func findEnclosingDecl(n *ASTNode, r *rules.Rules) *ASTNode {
	for curr := n; curr != nil; curr = curr.Parent {
		isDecl := rules.IsDeclaration(curr.Type) && !rules.IsLocalVarDeclaration(curr.Type) && !rules.IsImport(curr.Type)
		if r != nil {
			isDecl = r.IsDeclaration(curr.Type) && !r.IsLocalVarDeclaration(curr.Type) && !r.IsImport(curr.Type)
		}
		if isDecl {
			return curr
		}
	}
	return nil
}

func isImportNodeOrInsideImport(n *ASTNode, r *rules.Rules) bool {
	for curr := n; curr != nil; curr = curr.Parent {
		if r != nil {
			if r.IsImport(curr.Type) {
				return true
			}
		} else if rules.IsImport(curr.Type) {
			return true
		}
	}
	return false
}

func findASTNode(idx uint32, nodes []FlatNode, flatToAST []*ASTNode) *ASTNode {
	if idx == FlatNodeNone || int(idx) >= len(nodes) {
		return nil
	}
	if n := flatToAST[idx]; n != nil {
		return n
	}
	child := nodes[idx].FirstChildIdx
	for child != FlatNodeNone && int(child) < len(nodes) {
		if n := findASTNode(child, nodes, flatToAST); n != nil {
			return n
		}
		child = nodes[child].NextSiblingIdx
	}
	return nil
}

func findLastASTNode(idx uint32, nodes []FlatNode, flatToAST []*ASTNode) *ASTNode {
	if idx == FlatNodeNone || int(idx) >= len(nodes) {
		return nil
	}
	if n := flatToAST[idx]; n != nil {
		return n
	}
	var last *ASTNode
	child := nodes[idx].FirstChildIdx
	for child != FlatNodeNone && int(child) < len(nodes) {
		if n := findLastASTNode(child, nodes, flatToAST); n != nil {
			last = n
		}
		child = nodes[child].NextSiblingIdx
	}
	return last
}
