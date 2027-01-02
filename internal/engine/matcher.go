package engine

import (
	"cmp"
	"slices"
	"strings"

	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

type MatchResult struct {
	Mappings *Mapping
}

func Match(t1, t2 *treesitter.ASTNode, srcA, srcB []byte, part *LinePartition) *MatchResult {
	mappings := NewMapping()

	if t1 != nil && t2 != nil && Isomorphic(t1, t2) {
		addIsomorphicPairs(t1, t2, mappings)
		sortMappingsByPreOrder(mappings)
		return &MatchResult{Mappings: mappings}
	}

	if part == nil {
		part = NewLinePartition(srcA, srcB)
	}
	part.AttachRoots(t1, t2)

	minHeight := 2
	minDice := 0.5

	// Match AST nodes top-down, by declaration, and bottom-up using line partitioning.
	TopDown(t1, t2, minHeight, mappings, part)

	matchDeclarations(t1, t2, mappings)
	matchPairValues(t1, t2, mappings)

	BottomUp(t1, t2, mappings, minDice)
	ContestContainers(t1, t2, mappings, part)

	MatchUnmatchedLeaves(t1, t2, mappings, part)
	RollupMatchedContainers(t1, t2, mappings)
	reconcileClauseWrappers(t1, mappings)
	recoverPostRollupSiblings(t1, mappings)
	RecoverCohortSiblings(t1, t2, mappings)
	recoverPrecedingSiblingEmptyStatements(t1, mappings)
	MatchContainerKeywords(t1, t2, mappings)

	if !mappings.Has(t1) && !mappings.HasDst(t2) {
		mappings.Add(t1, t2)
	}

	RecoverGlueAnchors(mappings)
	RevokeOrphanedGlue(mappings)

	return &MatchResult{Mappings: mappings}
}

// MatchUnmatchedLeaves pairs unmatched leaf nodes of the same type and label using
// parent Dice similarity and positional scores to break ties. Leaves under unmatched
// parents are allowed if they share a matched ancestor.
func MatchUnmatchedLeaves(t1Root, t2Root *treesitter.ASTNode, m *Mapping, part *LinePartition) {
	r := rulesFor(t1Root)
	type leafKey struct {
		Type, Label string
		IsOpaque    bool
	}
	t2Leaves := make(map[leafKey][]*treesitter.ASTNode)
	for _, t2 := range t2Root.PostOrder() {
		if len(t2.Children) == 0 && t2.Label != "" && !t2.IsKeyword {
			t2Leaves[leafKey{t2.Type, t2.Label, t2.IsOpaque}] = append(t2Leaves[leafKey{t2.Type, t2.Label, t2.IsOpaque}], t2)
		}
	}

	type leafCandidate struct {
		t1       *treesitter.ASTNode
		t2       *treesitter.ASTNode
		posScore int
		dice     float64
	}

	type parentPair struct{ p1, p2 *treesitter.ASTNode }
	diceCache := make(map[parentPair]float64)
	var candidatesList []leafCandidate

	for _, t1 := range t1Root.PostOrder() {
		if m.Has(t1) || len(t1.Children) > 0 || t1.Label == "" || t1.IsKeyword {
			continue
		}

		near1 := NearestMatchedAncestor(t1, m, false)
		if near1 == nil {
			continue
		}

		candidates := t2Leaves[leafKey{t1.Type, t1.Label, t1.IsOpaque}]
		if len(candidates) == 0 {
			continue
		}

		t1Idx := t1.ChildIndex()
		f1 := t1.FieldName()
		decl1 := t1.EnclosingContainerDeclaration(r)
		near1InDecl := decl1 != nil && (near1 == decl1 || decl1.Contains(near1))
		pNear1 := m.Src()[near1]

		for _, t2 := range candidates {
			if m.HasDst(t2) {
				continue
			}
			if !CompatiblePairRoles(t1, t2) {
				continue
			}
			if !hasIdentifier(t1, r) && hasMismatchedNonContainerDecl(t1, t2, r, r) {
				continue
			}
			f2 := t2.FieldName()
			if f1 != "" && f2 != "" && treesitter.IsMutuallyExclusiveField(f1, f2) {
				continue
			}
			if part != nil && !part.CanMatch(t1, t2) {
				continue
			}
			near2 := NearestMatchedAncestor(t2, m, true)
			pNear2 := m.Dst()[near2]
			if isBlockNode(near1, r) && isBlockNode(near2, r) {
				if pNear1 != near2 && !near2.Contains(pNear1) && !near1.Contains(pNear2) {
					continue
				}
			}
			// Prevent a leaf anchored inside one container declaration from being stolen
			// by an unrelated, disjoint container declaration.
			decl2 := t2.EnclosingContainerDeclaration(r)
			if near1InDecl && decl2 != nil && pNear1 != nil {
				if pNear1 != decl2 && !decl2.Contains(pNear1) && !pNear1.Contains(decl2) {
					continue
				}
			}
			if decl1 != nil && decl2 != nil && near2 != nil && (near2 == decl2 || decl2.Contains(near2)) {
				if pNear2 != nil && pNear2 != decl1 && !decl1.Contains(pNear2) && !pNear2.Contains(decl1) {
					continue
				}
			}
			anc1, anc2 := SharedMatchedAncestor(t1, t2, m)
			if anc1 == nil || anc2 == nil {
				continue
			}
			if isContainmentInversion(t1, t2, anc1, anc2, m, r) {
				continue
			}

			parentMatched := t1.Parent != nil && t2.Parent != nil && m.Src()[t1.Parent] == t2.Parent

			samePositional := false
			if t1.Parent != nil && t2.Parent != nil {
				samePositional = t1Idx == t2.ChildIndex()
			}

			parentPositional := false
			if t1.Parent != nil && t2.Parent != nil &&
				t1.Parent.Parent != nil && t2.Parent.Parent != nil &&
				m.Src()[t1.Parent.Parent] == t2.Parent.Parent {
				p1Idx := t1.Parent.ChildIndex()
				p2Idx := t2.Parent.ChildIndex()
				if p1Idx >= 0 && p2Idx >= 0 {
					parentPositional = p1Idx == p2Idx
				}
			}

			siblingScore := 0
			if t1.Parent != nil && t2.Parent != nil && t1Idx >= 0 {
				if t2Idx := t2.ChildIndex(); t2Idx >= 0 {
					for _, offset := range []int{-1, 1} {
						i1, i2 := t1Idx+offset, t2Idx+offset
						if i1 >= 0 && i1 < len(t1.Parent.Children) && i2 >= 0 && i2 < len(t2.Parent.Children) {
							if areSiblingsMatched(t1.Parent.Children[i1], t2.Parent.Children[i2], m) {
								siblingScore += 500
							}
						}
					}
				}
			}

			isGlue := (r != nil && (r.IsOperatorLiteral(t1.Type) || r.IsPunctuation(t1.Type))) || (r == nil && (rules.IsOperatorLiteral(t1.Type) || rules.IsPunctuation(t1.Type)))
			if isGlue && !parentMatched && siblingScore == 0 {
				isExpression := t1.Parent != nil && t2.Parent != nil && ((r != nil && r.IsExpression(t1.Parent.Type)) || (r == nil && rules.IsExpression(t1.Parent.Type))) && TypesMatch(t1.Parent.Type, t2.Parent.Type, r)
				if !isExpression {
					continue
				}
			}

			posScore := 1
			if parentMatched {
				posScore += 1000
			}
			if parentPositional {
				posScore += 100
			}
			if samePositional {
				posScore += 10
			}
			if f1 != "" && f1 == f2 {
				posScore += 50
			}
			posScore += siblingScore

			d := 0.0
			if t1.Parent != nil && t2.Parent != nil {
				pair := parentPair{p1: t1.Parent, p2: t2.Parent}
				if cached, ok := diceCache[pair]; ok {
					d = cached
				} else {
					d = Dice(t1.Parent, t2.Parent, m.Src())
					diceCache[pair] = d
				}
			}

			// In block containers, don't let leaves bind across unrelated statements
			// unless their enclosing statements share enough structural similarity.
			isBlock := isBlockNode(anc1, r)
			p1 := FindEnclosingStatement(t1, r)
			p2 := FindEnclosingStatement(t2, r)
			isStmt1 := isStatementNode(p1, r)
			isStmt2 := isStatementNode(p2, r)
			if isBlock && isStmt1 && isStmt2 {
				stmtMatched := p1 == p2 || (m != nil && m.Src()[p1] == p2)
				if !stmtMatched && !parentMatched && siblingScore == 0 {
					var stmtDice float64
					pair := parentPair{p1: p1, p2: p2}
					if cached, ok := diceCache[pair]; ok {
						stmtDice = cached
					} else {
						stmtDice = Dice(p1, p2, m.Src())
						diceCache[pair] = stmtDice
					}
					if stmtDice < 0.30 {
						continue
					}
				}
			} else {
				depth1 := effectiveDepthTo(t1, anc1, r)
				depth2 := effectiveDepthTo(t2, anc2, r)
				singleArgWrap := (depth2 == 1 && isSingleArgCallChild(t1, anc1, r)) ||
					(depth1 == 1 && isSingleArgCallChild(t2, anc2, r))
				if !parentMatched && siblingScore == 0 && !singleArgWrap && d < 0.25 && (depth1 > 2 || depth2 > 2) {
					continue
				}
			}

			candidatesList = append(candidatesList, leafCandidate{
				t1:       t1,
				t2:       t2,
				posScore: posScore,
				dice:     d,
			})
		}
	}

	slices.SortStableFunc(candidatesList, func(a, b leafCandidate) int {
		if c := cmp.Compare(b.posScore, a.posScore); c != 0 {
			return c
		}
		if c := cmp.Compare(b.dice, a.dice); c != 0 {
			return c
		}
		if c := cmp.Compare(a.t1.StartByte, b.t1.StartByte); c != 0 {
			return c
		}
		return cmp.Compare(a.t2.StartByte, b.t2.StartByte)
	})

	for _, cand := range candidatesList {
		if m.Has(cand.t1) || m.HasDst(cand.t2) {
			continue
		}
		m.Add(cand.t1, cand.t2)
	}
}

// recoverPostRollupSiblings pairs remaining siblings (like trailing match arms or case clauses)
// in containers whose identity was established during rollup.
func recoverPostRollupSiblings(t1Root *treesitter.ASTNode, m *Mapping) {
	if t1Root == nil || m == nil {
		return
	}
	for _, t1 := range t1Root.PostOrder() {
		if !m.Has(t1) {
			continue
		}
		t2 := m.Src()[t1]
		if t2 != nil && hasUnmappedChild(t1, m.Has) && hasUnmappedChild(t2, m.HasDst) {
			Recover(t1, t2, m)
		}
	}
}

// RecoverCohortSiblings pairs unmatched statements that moved alongside an anchor
// into another block. Pass 1 handles exact isomorphic siblings.
// Pass 2 pairs relocated statements (like in extracted functions) that share
// assigned variable names or structural similarity, keeping relative order.
func RecoverCohortSiblings(t1Root, t2Root *treesitter.ASTNode, m *Mapping) {
	if t1Root == nil || t2Root == nil || m == nil {
		return
	}

	pairs := slices.Clone(m.Pairs)
	seenBlocks := make(map[[2]*treesitter.ASTNode]bool)

	// Pass 1: Exact unique isomorphic sibling recovery.
	for _, p := range pairs {
		src, dst := p.Src, p.Dst
		if src == nil || dst == nil || src.Parent == nil || dst.Parent == nil {
			continue
		}

		r := rulesFor(src)
		srcDecl := src.EnclosingContainerDeclaration(r)
		dstDecl := dst.EnclosingContainerDeclaration(r)
		if isSameEnclosingDeclaration(srcDecl, dstDecl, m) {
			continue
		}

		srcBlock := src.Parent
		dstBlock := dst.Parent
		if !isStatementContainer(srcBlock, r) || !isStatementContainer(dstBlock, r) {
			continue
		}

		blockPair := [2]*treesitter.ASTNode{srcBlock, dstBlock}
		if seenBlocks[blockPair] {
			continue
		}
		seenBlocks[blockPair] = true

		dstByType := make(map[string][]*treesitter.ASTNode)
		for _, dc := range dstBlock.Children {
			if !m.HasDst(dc) {
				dstByType[dc.Type] = append(dstByType[dc.Type], dc)
			}
		}

		for _, sc := range srcBlock.Children {
			if m.Has(sc) || sc.IsKeyword || isGlueToken(sc, r) || isContentlessLeafStatement(sc, r) {
				continue
			}
			candidates := dstByType[sc.Type]
			if len(candidates) == 0 {
				continue
			}

			var matches []*treesitter.ASTNode
			for _, dc := range candidates {
				if !m.HasDst(dc) && Isomorphic(sc, dc) {
					if treesitter.IsMutuallyExclusiveField(sc.FieldName(), dc.FieldName()) {
						continue
					}
					matches = append(matches, dc)
				}
			}
			if len(matches) != 1 {
				continue
			}
			m.Add(sc, matches[0])
			addIsomorphicPairs(sc, matches[0], m)
		}
	}

	// Pass 2: Pair statements moved cross-scope alongside existing anchors.
	// Find leftover siblings by matching assigned variables or structural shape.
	type cohortGroupKey struct {
		srcParent *treesitter.ASTNode
		dstParent *treesitter.ASTNode
	}

	var groupOrder []cohortGroupKey
	groups := make(map[cohortGroupKey][][2]*treesitter.ASTNode)
	for _, p := range m.Pairs {
		src, dst := p.Src, p.Dst
		if src == nil || dst == nil || src.Parent == nil || dst.Parent == nil {
			continue
		}
		r := rulesFor(src)
		if !isStatementOrDecl(src, r) {
			continue
		}
		srcDecl := src.EnclosingContainerDeclaration(r)
		dstDecl := dst.EnclosingContainerDeclaration(r)
		if isSameEnclosingDeclaration(srcDecl, dstDecl, m) {
			continue
		}
		if !isStatementContainer(src.Parent, r) || !isStatementContainer(dst.Parent, r) {
			continue
		}
		key := cohortGroupKey{srcParent: src.Parent, dstParent: dst.Parent}
		if _, exists := groups[key]; !exists {
			groupOrder = append(groupOrder, key)
		}
		groups[key] = append(groups[key], [2]*treesitter.ASTNode{src, dst})
	}

	for _, key := range groupOrder {
		if !canRecoverCohortGroup(groups[key]) {
			continue
		}
		srcParent := key.srcParent
		dstParent := key.dstParent
		r := rulesFor(srcParent)

		for _, anchor := range groups[key] {
			recoverUnmappedDescendantBlocks(anchor[0], anchor[1], m, r)
		}

		var unmappedSrc []*treesitter.ASTNode
		for _, sc := range srcParent.Children {
			if !m.Has(sc) && isStatementOrDecl(sc, r) {
				unmappedSrc = append(unmappedSrc, sc)
			}
		}

		var unmappedDst []*treesitter.ASTNode
		for _, dc := range dstParent.Children {
			if !m.HasDst(dc) && isStatementOrDecl(dc, r) {
				unmappedDst = append(unmappedDst, dc)
			}
		}

		if len(unmappedSrc) == 0 || len(unmappedDst) == 0 {
			continue
		}

		dstIdx := 0
		for _, sc := range unmappedSrc {
			names1 := getAssignmentTargetNames(sc, r)
			var bestDst *treesitter.ASTNode
			bestDstIdx := -1

			for j := dstIdx; j < len(unmappedDst); j++ {
				dc := unmappedDst[j]
				if m.HasDst(dc) {
					continue
				}
				if treesitter.IsMutuallyExclusiveField(sc.FieldName(), dc.FieldName()) {
					continue
				}
				if !TypesMatch(sc.Type, dc.Type, r) {
					continue
				}

				names2 := getAssignmentTargetNames(dc, r)
				if len(names1) > 0 && len(names2) > 0 {
					if slices.ContainsFunc(names1, func(n1 string) bool { return slices.Contains(names2, n1) }) {
						bestDst = dc
						bestDstIdx = j
						break
					}
				} else if len(names1) == 0 && len(names2) == 0 && len(groups[key]) >= 2 {
					sim := LeafSimilarity(sc, dc)
					if sim >= 0.40 {
						bestDst = dc
						bestDstIdx = j
						break
					}
				}
			}

			if bestDst != nil {
				// Drop existing matches for any children paired outside this statement pair.
				for _, d := range sc.Descendants() {
					if partner, ok := m.Src()[d]; ok {
						if !bestDst.Contains(partner) && partner != bestDst {
							m.Remove(d)
						}
					}
				}
				for _, d := range bestDst.Descendants() {
					if partner, ok := m.Dst()[d]; ok {
						if !sc.Contains(partner) && partner != sc {
							m.Remove(partner)
						}
					}
				}

				m.Add(sc, bestDst)
				Recover(sc, bestDst, m)
				recoverUnmappedDescendantBlocks(sc, bestDst, m, r)
				dstIdx = bestDstIdx + 1
			}
		}
	}
}

// canRecoverCohortGroup reports whether named statements can be recovered around these anchors.
// A single anchor is enough only for closure extraction; structural matching still needs two.
func canRecoverCohortGroup(anchors [][2]*treesitter.ASTNode) bool {
	if len(anchors) >= 2 {
		return true
	}
	if len(anchors) == 0 || anchors[0][1] == nil {
		return false
	}
	r := rulesFor(anchors[0][1])
	dstDecl := anchors[0][1].EnclosingContainerDeclaration(r)
	return r != nil && dstDecl != nil && r.IsClosure(dstDecl.Type)
}

// recoverUnmappedDescendantBlocks runs Recover on any mapped child blocks inside t1 and t2
// that still have unmapped nodes.
func recoverUnmappedDescendantBlocks(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	for _, d1 := range t1.Descendants() {
		if (r != nil && r.IsBlock(d1.Type)) || (r == nil && rules.IsBlock(d1.Type)) {
			if d2, ok := m.Src()[d1]; ok && t2.Contains(d2) {
				if hasUnmappedChild(d1, m.Has) && hasUnmappedChild(d2, m.HasDst) {
					Recover(d1, d2, m)
				}
			}
		}
	}
}

// isSameEnclosingDeclaration reports whether srcDecl and dstDecl represent the same
// enclosing scope: either both at top level (nil) or both enclosed in mapped declarations.
func isSameEnclosingDeclaration(srcDecl, dstDecl *treesitter.ASTNode, m *Mapping) bool {
	if srcDecl == nil || dstDecl == nil {
		return srcDecl == dstDecl
	}
	return m.Src()[srcDecl] == dstDecl
}

// isStatementContainer reports whether n is a block or contains statements or declarations.
func isStatementContainer(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if (r != nil && r.IsBlock(n.Type)) || (r == nil && rules.IsBlock(n.Type)) {
		return true
	}
	for _, c := range n.Children {
		if isStatementOrDecl(c, r) {
			return true
		}
	}
	return false
}

// isStatementOrDecl reports whether n is a statement or declaration node.
func isStatementOrDecl(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	return n.IsStatement() || (r != nil && r.IsDeclaration(n.Type)) || (r == nil && rules.IsDeclaration(n.Type))
}

// effectiveDepthTo counts hops from node up to anc, skipping single-child
// wrappers so different language grammars measure depth the same way.
func effectiveDepthTo(node, anc *treesitter.ASTNode, r *rules.Rules) int {
	if node == nil || anc == nil {
		return 0
	}
	depth := 0
	curr := node
	for curr != nil && curr != anc {
		if !isTransparentWrapper(curr, r) {
			depth++
		}
		curr = curr.Parent
	}
	return depth
}

func isSingleArgCallChild(leaf, anc *treesitter.ASTNode, r *rules.Rules) bool {
	if leaf == nil || leaf.Parent == nil || leaf.Parent.Parent == nil {
		return false
	}
	args := leaf.Parent
	call := args.Parent
	if call.Parent != anc {
		return false
	}
	isDelim := matchRule(r, args.Type, (*rules.Rules).IsDelimitedContainer, rules.IsDelimitedContainer)
	isCall := matchRule(r, call.Type, (*rules.Rules).IsCall, rules.IsCall)
	return isDelim && isCall && len(args.Children) == 1
}

// substantiveChild returns n's sole expression child if n is a transparent
// wrapper (e.g. `try_expression`, `await_expression`, or parens). Returns nil if n has
// multiple children, is a statement/block/call/tag, or sits under one.
// When allowLocalVarParent is true, wrappers directly under a LocalVarDeclaration are peeled.
// When skipTypeChildren is true, type children (such as C cast type_descriptor) are ignored.
func substantiveChild(n *treesitter.ASTNode, r *rules.Rules, allowLocalVarParent, skipTypeChildren bool) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if (r != nil && (r.IsDeclaration(n.Type) || r.IsBlock(n.Type) || r.IsStatement(n.Type) || r.IsJumpStatement(n.Type) || r.IsCall(n.Type) || r.IsTag(n.Type))) ||
		(r == nil && (rules.IsDeclaration(n.Type) || rules.IsBlock(n.Type) || rules.IsStatement(n.Type) || rules.IsJumpStatement(n.Type) || rules.IsCall(n.Type))) {
		return nil
	}
	if n.Parent != nil {
		parentIsCall := (r != nil && r.IsCall(n.Parent.Type)) || (r == nil && rules.IsCall(n.Parent.Type))
		parentIsDecl := (r != nil && r.IsDeclaration(n.Parent.Type)) || (r == nil && rules.IsDeclaration(n.Parent.Type))
		parentIsLocalVar := allowLocalVarParent && ((r != nil && r.IsLocalVarDeclaration(n.Parent.Type)) || (r == nil && rules.IsLocalVarDeclaration(n.Parent.Type)))
		if parentIsCall || (parentIsDecl && !parentIsLocalVar) {
			return nil
		}
	}
	isWrap := (r != nil && (r.IsWrapper(n.Type) || r.IsScaffolding(n.Type))) ||
		(r == nil && (rules.IsWrapper(n.Type) || rules.IsScaffolding(n.Type)))
	if !isWrap {
		return nil
	}
	var substantive *treesitter.ASTNode
	count := 0
	for _, c := range n.Children {
		if skipTypeChildren && ((r != nil && r.IsType(c.Type)) || (r == nil && rules.IsType(c.Type))) {
			continue
		}
		if isSubstantiveChild(c, r) {
			substantive = c
			count++
			if count > 1 {
				return nil
			}
		}
	}
	if count == 1 {
		return substantive
	}
	return nil
}

// isTransparentWrapper reports whether n wraps a single expression inside
// punctuation (like parens) or operators (like `?`, `try`, or `await`).
func isTransparentWrapper(n *treesitter.ASTNode, r *rules.Rules) bool {
	return substantiveChild(n, r, false, false) != nil
}

// unwrapTransparentWrapper peels off single-child wrappers (like try_expression,
// await_expression, or parens) down to the inner expression.
func unwrapTransparentWrapper(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	curr := n
	for {
		sub := substantiveChild(curr, r, false, false)
		if sub == nil {
			break
		}
		curr = sub
	}
	return curr
}

// areSiblingsMatched reports whether sibling nodes s1 and s2 are matched directly
// or through single-child intermediate containers (e.g. expression_list -> identifier).
func areSiblingsMatched(s1, s2 *treesitter.ASTNode, m *Mapping) bool {
	if s1 == nil || s2 == nil || m == nil {
		return false
	}
	if m.Src()[s1] == s2 {
		return true
	}
	k1, k2 := s1, s2
	for len(k1.Children) == 1 {
		k1 = k1.Children[0]
	}
	for len(k2.Children) == 1 {
		k2 = k2.Children[0]
	}
	return m.Src()[k1] == k2
}

// MatchContainerKeywords maps unmapped keyword children between mapped parent containers.
func MatchContainerKeywords(t1Root, t2Root *treesitter.ASTNode, m *Mapping) {
	for _, p1 := range t1Root.PostOrder() {
		p2 := m.Src()[p1]
		if p2 == nil {
			continue
		}
		matchDirectKeywords(p1, p2, m)
	}
}

// matchDirectKeywords pairs unmapped keyword and scaffolding keyword children between p1 and p2.
func matchDirectKeywords(p1, p2 *treesitter.ASTNode, m *Mapping) {
	if p1 == nil || p2 == nil || m == nil {
		return
	}
	for _, c1 := range p1.Children {
		if m.Has(c1) {
			continue
		}
		if c1.IsKeyword {
			k2 := findMatchingKeywordChild(p1, p2, c1, m)
			if k2 != nil {
				m.Add(c1, k2)
			}
		} else if c1.IsScaffolding() && len(c1.Children) == 1 && c1.Children[0].IsKeyword {
			k2 := findMatchingScaffoldKeywordChild(p1, p2, c1, m)
			if k2 != nil {
				m.Add(c1, k2)
				m.Add(c1.Children[0], k2.Children[0])
			}
		}
	}
}

func findMatchingKeywordChild(p1, p2 *treesitter.ASTNode, k1 *treesitter.ASTNode, m *Mapping) *treesitter.ASTNode {
	if p1 == nil || p2 == nil || k1 == nil {
		return nil
	}
	k1Idx := k1.ChildIndex()
	var fallback *treesitter.ASTNode
	for _, c2 := range p2.Children {
		if c2.IsKeyword && c2.Type == k1.Type && !m.HasDst(c2) {
			if !isKeywordClauseConsistent(p1, p2, k1, c2, m) {
				continue
			}
			if c2.ChildIndex() == k1Idx {
				return c2
			}
			if fallback == nil {
				fallback = c2
			}
		}
	}
	return fallback
}

func findMatchingScaffoldKeywordChild(p1, p2 *treesitter.ASTNode, s1 *treesitter.ASTNode, m *Mapping) *treesitter.ASTNode {
	if p1 == nil || p2 == nil || s1 == nil || len(s1.Children) != 1 {
		return nil
	}
	k1 := s1.Children[0]
	s1Idx := s1.ChildIndex()
	var fallback *treesitter.ASTNode
	for _, c2 := range p2.Children {
		if c2.Type == s1.Type && len(c2.Children) == 1 && c2.Children[0].IsKeyword && c2.Children[0].Type == k1.Type && !m.HasDst(c2) && !m.HasDst(c2.Children[0]) {
			if !isKeywordClauseConsistent(p1, p2, s1, c2, m) {
				continue
			}
			if c2.ChildIndex() == s1Idx {
				return c2
			}
			if fallback == nil {
				fallback = c2
			}
		}
	}
	return fallback
}

func isKeywordClauseConsistent(p1, p2, k1, c2 *treesitter.ASTNode, m *Mapping) bool {
	if p1 == nil || p2 == nil || k1 == nil || c2 == nil {
		return false
	}
	k1Idx := k1.ChildIndex()
	c2Idx := c2.ChildIndex()

	var prev1, next1 *treesitter.ASTNode
	for i := k1Idx - 1; i >= 0; i-- {
		if !p1.Children[i].IsKeyword && !p1.Children[i].IsBracketOrParen() {
			prev1 = p1.Children[i]
			break
		}
	}
	for i := k1Idx + 1; i < len(p1.Children); i++ {
		if !p1.Children[i].IsKeyword && !p1.Children[i].IsBracketOrParen() {
			next1 = p1.Children[i]
			break
		}
	}

	var prev2, next2 *treesitter.ASTNode
	for i := c2Idx - 1; i >= 0; i-- {
		if !p2.Children[i].IsKeyword && !p2.Children[i].IsBracketOrParen() {
			prev2 = p2.Children[i]
			break
		}
	}
	for i := c2Idx + 1; i < len(p2.Children); i++ {
		if !p2.Children[i].IsKeyword && !p2.Children[i].IsBracketOrParen() {
			next2 = p2.Children[i]
			break
		}
	}

	// If k1 is preceded by an expression in p1 and c2 is preceded by an expression in p2,
	// ensure they share mapping overlap.
	if prev1 != nil && prev2 != nil {
		if hasMappedDescendant(prev1, m) && hasMappedDescendant(prev2, m) {
			if !hasSubtreeMappingOverlap(prev1, prev2, m) {
				return false
			}
		}
	}

	// If k1 is followed by an expression/statement in p1 and c2 is followed by an expression/statement in p2,
	// ensure they share mapping overlap.
	if next1 != nil && next2 != nil {
		if hasMappedDescendant(next1, m) && hasMappedDescendant(next2, m) {
			if !hasSubtreeMappingOverlap(next1, next2, m) {
				return false
			}
		}
	}

	return true
}

func hasMappedDescendant(n *treesitter.ASTNode, m *Mapping) bool {
	if n == nil || m == nil {
		return false
	}
	if m.Has(n) || m.HasDst(n) {
		return true
	}
	for _, l := range n.Leaves() {
		if m.Has(l) || m.HasDst(l) {
			return true
		}
	}
	return false
}

func hasSubtreeMappingOverlap(n1, n2 *treesitter.ASTNode, m *Mapping) bool {
	if n1 == nil || n2 == nil || m == nil {
		return false
	}
	if m.Src()[n1] == n2 || m.Dst()[n2] == n1 {
		return true
	}
	for _, l1 := range n1.Leaves() {
		if dst := m.Src()[l1]; dst != nil {
			for curr := dst; curr != nil; curr = curr.Parent {
				if curr == n2 {
					return true
				}
			}
		}
	}
	return false
}

// sortMappingsByPreOrder sorts mapped pairs by T1 pre-order index.
func sortMappingsByPreOrder(m *Mapping) {
	slices.SortStableFunc(m.Pairs, func(a, b MappingPair) int {
		return cmp.Compare(a.Src.ID, b.Src.ID)
	})
}

type decKey struct {
	name      string
	container string
}

// getEnclosingContainerName returns the scope name enclosing n so same-named
// declarations in different containers don't cross-match. It qualifies nested
// container declarations and named closures recursively as outer::inner
// (falling back to the wrapping declaration's name for anonymous containers
// like Zig `const Alpha = struct { ... }`), and for Go method_declaration
// extracts the receiver type from its leading parameter_list. Returns "" when
// n has no enclosing container.
func getEnclosingContainerName(n *treesitter.ASTNode, r *rules.Rules) string {
	if n == nil {
		return ""
	}
	qualify := func(curr *treesitter.ASTNode, name string) string {
		if outer := getEnclosingContainerName(curr, r); outer != "" {
			return outer + "::" + name
		}
		return name
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if matchRule(r, curr.Type, (*rules.Rules).IsClosure, rules.IsClosure) {
			currRL := ruleLookup{r: cmp.Or(r, rulesFor(curr))}
			bind := curr.Parent
			for bind != nil &&
				currRL.isWrapper(bind.Type) &&
				!currRL.isAssignment(bind.Type) &&
				!currRL.isLocalVar(bind.Type) &&
				!currRL.isDeclarator(bind.Type) &&
				!currRL.isPair(bind.Type) {
				bind = bind.Parent
			}
			closureName := getClosureDeclarationName(bind, currRL.r)
			if closureName == "" && bind != nil && currRL.isPair(bind.Type) {
				closureName = directIdentifierName(bind, currRL)
			}
			if closureName != "" {
				return qualify(curr, closureName)
			}
		}
		if matchRule(r, curr.Type, (*rules.Rules).IsContainerDeclaration, rules.IsContainerDeclaration) {
			currRL := ruleLookup{r: cmp.Or(r, rulesFor(curr))}
			name := directIdentifierName(curr, currRL)
			if name == "" {
				// Anonymous container bound to a named variable (Zig
				// `const Alpha = struct { ... }`): the name lives on the
				// wrapping declaration one level up.
				name = boundContainerName(curr.Parent, currRL, false)
			}
			if name != "" {
				return qualify(curr, name)
			}
			// Unnamed container (C++ template_declaration, Go standalone
			// type_declaration, bare anonymous struct): keep climbing so an
			// outer named container can still qualify inner declarations.
		}
		if currRL := (ruleLookup{r: cmp.Or(r, rulesFor(curr))}); currRL.isDelimitedContainer(curr.Type) {
			if name := delimitedContainerBoundName(curr, currRL); name != "" {
				return qualify(curr, name)
			}
		}
	}
	// Go: a method's receiver type lives in its leading parameter_list
	// (preceding the method's name identifier).
	if r != nil && r.IsContainerDeclaration(n.Type) {
		var firstParam *treesitter.ASTNode
		paramCount := 0
		firstParamIdx := -1
		firstIDIdx := -1
		for i, child := range n.Children {
			if r.IsDelimitedContainer(child.Type) {
				if paramCount == 0 {
					firstParam = child
					firstParamIdx = i
				}
				paramCount++
			} else if firstIDIdx == -1 && r.IsIdentifier(child.Type) {
				firstIDIdx = i
			}
		}
		if paramCount >= 2 && (firstIDIdx == -1 || firstParamIdx < firstIDIdx) {
			for _, sub := range firstParam.Leaves() {
				if r.IsType(sub.Type) && sub.Label != "" {
					return sub.Label
				}
			}
		}
	}
	return ""
}

type ruleLookup struct {
	r *rules.Rules
}

// delimitedContainerBoundName returns the enclosing variable or pair name for
// an unordered or pair-bearing delimited container (e.g. Python dict, TS
// object literal, or Go composite_literal wrapping a keyed literal_value).
func delimitedContainerBoundName(curr *treesitter.ASTNode, rl ruleLookup) string {
	if curr == nil || !rl.isDelimitedContainer(curr.Type) {
		return ""
	}
	isKeyed := (rl.r != nil && rl.r.IsUnordered(curr.Type)) || curr.IsUnordered
	if !isKeyed {
		hasPairChild := func(n *treesitter.ASTNode) bool {
			return slices.ContainsFunc(n.Children, func(ch *treesitter.ASTNode) bool {
				return rl.isPair(ch.Type)
			})
		}
		isKeyed = hasPairChild(curr) || slices.ContainsFunc(curr.Children, func(ch *treesitter.ASTNode) bool {
			return rl.isDelimitedContainer(ch.Type) && hasPairChild(ch)
		})
	}
	if !isKeyed {
		return ""
	}
	return boundContainerName(curr.Parent, rl, true)
}

// boundContainerName extracts the name of an anonymous container (such as a
// Zig struct or TS/JS object literal) from its enclosing declaration,
// declarator, assignment, or key-value pair, peeling transparent wrappers.
func boundContainerName(bind *treesitter.ASTNode, rl ruleLookup, skipContainerDecl bool) string {
	for bind != nil &&
		rl.isWrapper(bind.Type) &&
		(!rl.isDelimitedContainer(bind.Type) || (rl.r != nil && rl.r.IsAssignedValueField(bind.FieldName()) && len(bind.Children) == 1)) &&
		!rl.isAssignment(bind.Type) &&
		!rl.isLocalVar(bind.Type) &&
		!rl.isDeclarator(bind.Type) &&
		!rl.isPair(bind.Type) {
		bind = bind.Parent
	}
	if bind == nil {
		return ""
	}
	if skipContainerDecl && matchRule(rl.r, bind.Type, (*rules.Rules).IsContainerDeclaration, rules.IsContainerDeclaration) {
		return ""
	}
	if rl.isDecl(bind.Type) || rl.isLocalVar(bind.Type) || rl.isDeclarator(bind.Type) || rl.isAssignment(bind.Type) || rl.isPair(bind.Type) {
		return directIdentifierName(bind, rl)
	}
	return ""
}

// directIdentifierName returns the container's name from its own identifier,
// selector, declarator, or implementation children, or "". Lookup never
// descends into nested declarations (a struct's first method is not the
// struct's name). Java and C put the return type before the method name, so
// non-type identifiers win over type identifiers.
func directIdentifierName(n *treesitter.ASTNode, rl ruleLookup) string {
	if n == nil {
		return ""
	}
	if name := implementationName(n, rl); name != "" {
		return name
	}
	for _, child := range n.Children {
		if rl.isDeclSelector(child) {
			if txt := selectorText(child, rl.r); txt != "" {
				return txt
			}
		} else if rl.isID(child.Type) && !rl.isType(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child) {
			if txt := identifierText(child); txt != "" {
				return txt
			}
		}
	}
	for _, child := range n.Children {
		if rl.isDeclarator(child.Type) {
			if txt := findIdentifier(child, rl, 5); txt != "" {
				return txt
			}
		} else if rl.isWrapper(child.Type) && rl.r != nil && rl.r.IsAssignTargetField(child.FieldName()) && len(child.Children) == 1 {
			if txt := findIdentifier(child.Children[0], rl, 4); txt != "" {
				return txt
			}
		}
	}
	for _, child := range n.Children {
		if rl.isID(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child) {
			if txt := identifierText(child); txt != "" {
				return txt
			}
		}
	}
	return ""
}

// findIdentifier returns the first identifier inside node up to depth levels
// deep, skipping blocks, delimited containers, and nested declarations.
func findIdentifier(node *treesitter.ASTNode, rl ruleLookup, depth int) string {
	if node == nil || depth <= 0 || rl.isSkip(node) || rl.isTypeField(node) || rl.isAssignedValue(node) {
		return ""
	}
	if rl.isID(node.Type) {
		if txt := identifierText(node); txt != "" {
			return txt
		}
	}
	for _, child := range node.Children {
		if txt := findIdentifier(child, rl, depth-1); txt != "" {
			return txt
		}
	}
	return ""
}

func matchRule(r *rules.Rules, t string, method func(*rules.Rules, string) bool, fallback func(string) bool) bool {
	if r != nil {
		return method(r, t)
	}
	return fallback(t)
}

func (l ruleLookup) isDecl(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsDeclaration, rules.IsDeclaration)
}

func (l ruleLookup) isLocalVar(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration)
}

func (l ruleLookup) isAssignment(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsAssignment, rules.IsAssignment)
}

func (l ruleLookup) isID(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsIdentifier, rules.IsIdentifier)
}

func (l ruleLookup) isType(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsType, rules.IsType)
}

func (l ruleLookup) isDeclarator(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsDeclarator, rules.IsDeclarator)
}

func (l ruleLookup) isImplementation(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsImplementation, rules.IsImplementation)
}

func (l ruleLookup) isSelector(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsSelector, rules.IsSelector)
}

func (l ruleLookup) isDeclSelector(child *treesitter.ASTNode) bool {
	return child != nil && l.isSelector(child.Type) && !l.isType(child.Type) &&
		!l.isTypeField(child) && !l.isAssignedValue(child)
}

func (l ruleLookup) isWrapper(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsWrapper, rules.IsWrapper)
}

func (l ruleLookup) isDelimitedContainer(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsDelimitedContainer, rules.IsDelimitedContainer)
}

func (l ruleLookup) isPair(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsPair, rules.IsPair)
}

func (l ruleLookup) isTypeField(n *treesitter.ASTNode) bool {
	return n != nil && l.r != nil && l.r.IsTypeField(n.FieldName())
}

func (l ruleLookup) isAssignedValue(n *treesitter.ASTNode) bool {
	return n != nil && l.r != nil && l.r.IsAssignedValueField(n.FieldName())
}

func (l ruleLookup) isContainer(t string) bool {
	return matchRule(l.r, t, (*rules.Rules).IsContainerDeclaration, rules.IsContainerDeclaration) ||
		matchRule(l.r, t, (*rules.Rules).IsClosure, rules.IsClosure)
}

func (l ruleLookup) isSkip(node *treesitter.ASTNode) bool {
	if l.isDeclarator(node.Type) {
		return false
	}
	if l.r != nil {
		return l.r.IsBlock(node.Type) || l.r.IsAttribute(node.Type) || l.r.IsDeclaration(node.Type) ||
			l.r.IsContainerDeclaration(node.Type) || l.r.IsDelimitedContainer(node.Type) ||
			(l.r.IsWrapper(node.Type) && !l.r.IsType(node.Type))
	}
	return rules.IsBlock(node.Type) || rules.IsAttribute(node.Type) || rules.IsDeclaration(node.Type) ||
		rules.IsContainerDeclaration(node.Type) || rules.IsDelimitedContainer(node.Type) ||
		(rules.IsWrapper(node.Type) && !rules.IsType(node.Type))
}

func matchDeclarations(t1Root, t2Root *treesitter.ASTNode, m *Mapping) {
	t1Decs := findDeclarations(t1Root)
	if len(t1Decs) == 0 {
		return
	}
	t2Decs := findDeclarations(t2Root)
	if len(t2Decs) == 0 {
		return
	}

	var u1 []*treesitter.ASTNode
	for _, d1 := range t1Decs {
		if !m.Has(d1) {
			u1 = append(u1, d1)
		}
	}
	if len(u1) == 0 {
		return
	}

	var u2 []*treesitter.ASTNode
	for _, d2 := range t2Decs {
		if !m.HasDst(d2) {
			u2 = append(u2, d2)
		}
	}
	if len(u2) == 0 {
		return
	}

	r := rulesFor(t1Root)
	rl := ruleLookup{r: r}

	t1Map := make(map[decKey][]*treesitter.ASTNode, len(u1))
	for _, d1 := range u1 {
		key := decKey{name: getDeclarationName(d1), container: getEnclosingContainerName(d1, r)}
		if key.name != "" {
			t1Map[key] = append(t1Map[key], d1)
		}
	}
	t2Map := make(map[decKey][]*treesitter.ASTNode, len(u2))
	for _, d2 := range u2 {
		key := decKey{name: getDeclarationName(d2), container: getEnclosingContainerName(d2, r)}
		if key.name != "" {
			t2Map[key] = append(t2Map[key], d2)
		}
	}

	for _, d2 := range t2Decs {
		if m.HasDst(d2) {
			continue
		}
		key := decKey{name: getDeclarationName(d2), container: getEnclosingContainerName(d2, r)}
		if key.name == "" {
			continue
		}

		d2List := t2Map[key]
		var matchingD2s []*treesitter.ASTNode
		for _, cand2 := range d2List {
			if TypesMatch(cand2.Type, d2.Type, r) {
				matchingD2s = append(matchingD2s, cand2)
			}
		}
		if len(matchingD2s) != 1 {
			continue
		}

		d1List, ok := t1Map[key]
		if !ok || len(d1List) == 0 {
			continue
		}

		var matchingD1s []*treesitter.ASTNode
		for _, d1 := range d1List {
			if TypesMatch(d1.Type, d2.Type, r) {
				matchingD1s = append(matchingD1s, d1)
			}
		}

		if len(matchingD1s) > 0 {
			bestD1 := matchingD1s[0]
			if len(matchingD1s) > 1 {
				// Prefer candidates already anchored to d2 by TopDown mappings, then
				// parent lexical similarity, before falling back to subtree size
				// (e.g., C/C++ forward declarations vs full definitions).
				d2Size := d2.Size()
				sizeDiff := func(node *treesitter.ASTNode) int {
					return max(node.Size()-d2Size, d2Size-node.Size())
				}
				bestDice := m.DiceSrc(bestD1, d2)
				bestParentSim := LeafSimilarity(bestD1.Parent, d2.Parent)
				bestDiff := sizeDiff(bestD1)
				for _, cand := range matchingD1s[1:] {
					candDice := m.DiceSrc(cand, d2)
					if candDice != bestDice {
						if candDice > bestDice {
							bestD1 = cand
							bestDice = candDice
							bestParentSim = LeafSimilarity(cand.Parent, d2.Parent)
							bestDiff = sizeDiff(cand)
						}
						continue
					}
					candParentSim := LeafSimilarity(cand.Parent, d2.Parent)
					if candParentSim != bestParentSim {
						if candParentSim > bestParentSim {
							bestD1 = cand
							bestParentSim = candParentSim
							bestDiff = sizeDiff(cand)
						}
						continue
					}
					if diff := sizeDiff(cand); diff < bestDiff {
						bestDiff = diff
						bestD1 = cand
					}
				}
			}
			m.Add(bestD1, d2)
			matchDeclarationBodies(bestD1, d2, m, r)
		}
	}

	countInnerDecls := func(parent *treesitter.ASTNode) int {
		count := 0
		for _, child := range parent.Children {
			if rl.isDecl(child.Type) && (rl.isWrapper(parent.Type) || !rl.isLocalVar(child.Type)) {
				count++
			}
		}
		return count
	}

	for _, p := range slices.Clone(m.Pairs) {
		d1, d2 := p.Src, p.Dst
		if !rl.isDecl(d1.Type) {
			continue
		}
		matchDeclarationBodies(d1, d2, m, r)
		// findDeclarations skips outer wrappers like Python's decorated_definition, so pair matching single-decl parents here.
		if d1.Parent == nil || d2.Parent == nil || m.Has(d1.Parent) || m.HasDst(d2.Parent) {
			continue
		}
		if d1.Parent.Type == d2.Parent.Type && rl.isDecl(d1.Parent.Type) &&
			countInnerDecls(d1.Parent) == 1 && countInnerDecls(d2.Parent) == 1 &&
			getDeclarationName(d1.Parent) == getDeclarationName(d1) {
			m.Add(d1.Parent, d2.Parent)
		}
	}
}

func matchDeclarationBodies(d1, d2 *treesitter.ASTNode, m *Mapping, rules *rules.Rules) {
	if d1 == nil || d2 == nil || m == nil {
		return
	}
	var b1, b2 *treesitter.ASTNode
	for _, c1 := range d1.Children {
		if isBlockNode(c1, rules) {
			b1 = c1
			break
		}
	}
	for _, c2 := range d2.Children {
		if isBlockNode(c2, rules) {
			b2 = c2
			break
		}
	}
	if b1 != nil && b2 != nil {
		if cur := m.Dst()[b2]; cur != nil && cur != b1 {
			m.Remove(cur)
		}
		if cur := m.Src()[b1]; cur != nil && cur != b2 {
			m.Remove(b1)
		}
		m.Add(b1, b2)
	}
}

// isContainmentInversion reports whether a candidate leaf sits in an
// outer wrapper around an already-mapped payload container.
// Matching it would incorrectly claim a leaf from inside that payload.
func isContainmentInversion(t1, t2, anc1, anc2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || t2 == nil || m == nil {
		return false
	}
	p2 := FindEnclosingStatement(t2, r)
	isBlock2 := (r != nil && r.IsBlock(p2.Type)) || (r == nil && rules.IsBlock(p2.Type))
	for curr1 := t1.Parent; curr1 != nil && curr1 != anc1; curr1 = curr1.Parent {
		if mappedDst, ok := m.Src()[curr1]; ok && mappedDst != nil {
			if (t2.Parent != nil && t2.Parent.Contains(mappedDst)) || (p2 != nil && !isBlock2 && p2.Contains(mappedDst)) {
				return true
			}
		}
	}
	p1 := FindEnclosingStatement(t1, r)
	isBlock1 := (r != nil && r.IsBlock(p1.Type)) || (r == nil && rules.IsBlock(p1.Type))
	for curr2 := t2.Parent; curr2 != nil && curr2 != anc2; curr2 = curr2.Parent {
		if mappedSrc, ok := m.Dst()[curr2]; ok && mappedSrc != nil {
			if (t1.Parent != nil && t1.Parent.Contains(mappedSrc)) || (p1 != nil && !isBlock1 && p1.Contains(mappedSrc)) {
				return true
			}
		}
	}
	return false
}

func isBlockNode(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r == nil {
		r = rulesFor(n)
	}
	if r != nil {
		return r.IsBlock(n.Type)
	}
	return rules.IsBlock(n.Type)
}

func isBlockOrWrapper(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r == nil {
		r = rulesFor(n)
	}
	if r != nil {
		return r.IsBlock(n.Type) || r.IsWrapper(n.Type)
	}
	return rules.IsBlock(n.Type) || rules.IsWrapper(n.Type)
}

func isStatementNode(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r != nil {
		return r.IsStatement(n.Type)
	}
	return rules.IsStatement(n.Type)
}

func findDeclarations(root *treesitter.ASTNode) []*treesitter.ASTNode {
	if root == nil {
		return nil
	}
	rl := ruleLookup{r: rulesFor(root)}

	var decs []*treesitter.ASTNode
	var traverse func(*treesitter.ASTNode)
	traverse = func(n *treesitter.ASTNode) {
		if n == nil {
			return
		}
		if rl.isDecl(n.Type) {
			// Skip outer wrappers like Python's decorated_definition, since returning both the
			// wrapper and the wrapped declaration gives matchDeclarations duplicate keys.
			hasDirectName := slices.ContainsFunc(n.Children, func(child *treesitter.ASTNode) bool {
				return (rl.isID(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child)) || rl.isDeclarator(child.Type) || rl.isDeclSelector(child)
			})
			hasInnerDecl := !rl.isLocalVar(n.Type) && !hasDirectName && slices.ContainsFunc(n.Children, func(child *treesitter.ASTNode) bool {
				return rl.isDecl(child.Type) && (rl.isWrapper(n.Type) || !rl.isLocalVar(child.Type))
			})
			if !hasInnerDecl {
				topLevel := true
				if rl.isLocalVar(n.Type) {
					// Only match file- or module-level variables here. Locals inside
					// functions should match as regular statements so we don't steal
					// variables across scopes or misalign renames.
					for curr := n.Parent; curr != nil; curr = curr.Parent {
						if rl.isContainer(curr.Type) && !rl.isWrapper(curr.Type) {
							topLevel = false
							break
						}
					}
				}
				if topLevel {
					decs = append(decs, n)
				}
			}
		}
		for _, child := range n.Children {
			if rl.isLocalVar(n.Type) && rl.isTypeField(child) {
				continue
			}
			traverse(child)
		}
	}
	traverse(root)
	return decs
}

// identifierText returns the node's label or joins its leaf tokens for compound identifiers.
func identifierText(node *treesitter.ASTNode) string {
	if node == nil {
		return ""
	}
	if node.Label != "" {
		return node.Label
	}
	var sb strings.Builder
	for _, leaf := range node.Leaves() {
		sb.WriteString(leaf.Label)
	}
	return sb.String()
}

// selectorText joins a selector expression's parts using the language's delimiter (e.g. "." or ":").
func selectorText(node *treesitter.ASTNode, r *rules.Rules) string {
	if node == nil {
		return ""
	}
	if len(node.Children) == 0 {
		return identifierText(node)
	}
	delim := r.SelectorDelimiter(node.Type)
	parts := make([]string, 0, len(node.Children))
	for _, child := range node.Children {
		if (r != nil && r.IsSelector(child.Type)) || (r == nil && rules.IsSelector(child.Type)) {
			if txt := selectorText(child, r); txt != "" {
				parts = append(parts, txt)
				continue
			}
		}
		if txt := identifierText(child); txt != "" {
			parts = append(parts, txt)
		}
	}
	return strings.Join(parts, delim)
}

// implementationName resolves the target (or "Trait for Target") name for an
// implementation block so distinct impls don't collide on a shared trait name.
func implementationName(n *treesitter.ASTNode, rl ruleLookup) string {
	if n == nil || !rl.isImplementation(n.Type) {
		return ""
	}
	var typeNodes []*treesitter.ASTNode
	for _, child := range n.Children {
		if rl.isType(child.Type) {
			typeNodes = append(typeNodes, child)
		}
	}
	if len(typeNodes) == 1 {
		return findTypeName(typeNodes[0], rl, 4)
	}
	if len(typeNodes) >= 2 {
		traitName := findTypeName(typeNodes[0], rl, 4)
		targetName := findTypeName(typeNodes[len(typeNodes)-1], rl, 4)
		if traitName != "" && targetName != "" {
			return traitName + " for " + targetName
		}
		return cmp.Or(targetName, traitName)
	}
	return ""
}

func findTypeName(node *treesitter.ASTNode, rl ruleLookup, depth int) string {
	if depth <= 0 || node == nil || rl.isSkip(node) {
		return ""
	}
	if rl.isType(node.Type) && (rl.isID(node.Type) || len(node.Children) == 0) {
		if txt := identifierText(node); txt != "" {
			return txt
		}
	}
	// Prefer nested type nodes over non-type identifiers like lifetimes in `&'a MyType`.
	for _, child := range node.Children {
		if rl.isType(child.Type) {
			if txt := findTypeName(child, rl, depth-1); txt != "" {
				return txt
			}
		}
	}
	for _, child := range node.Children {
		if !rl.isType(child.Type) {
			if txt := findTypeName(child, rl, depth-1); txt != "" {
				return txt
			}
		}
	}
	if rl.isID(node.Type) {
		return identifierText(node)
	}
	return ""
}

func getDeclarationName(n *treesitter.ASTNode) string {
	if n == nil {
		return ""
	}
	rl := ruleLookup{r: rulesFor(n)}

	if !rl.isDecl(n.Type) && !rl.isLocalVar(n.Type) {
		if rl.isID(n.Type) {
			return identifierText(n)
		}
		return ""
	}

	// Walk nested declarators (like C pointers or Java variable_declarator) before return/field types.
	for _, child := range n.Children {
		if rl.isDeclarator(child.Type) {
			if txt := findIdentifier(child, rl, 5); txt != "" {
				return txt
			}
		} else if rl.isWrapper(child.Type) && rl.r != nil && rl.r.IsAssignTargetField(child.FieldName()) && len(child.Children) == 1 {
			if txt := findIdentifier(child.Children[0], rl, 4); txt != "" {
				return txt
			}
		}
	}
	// Rust impl blocks wrap type names in generic_type and put the trait before the target type,
	// so read type children directly here to keep different targets from colliding on the same trait.
	if name := implementationName(n, rl); name != "" {
		return name
	}
	// Prefer non-type direct identifiers or LHS/name selectors over return/field type identifiers (e.g. Java method_declaration, Lua module methods).
	for _, child := range n.Children {
		if rl.isDeclSelector(child) {
			if txt := selectorText(child, rl.r); txt != "" {
				return txt
			}
		} else if rl.isID(child.Type) && !rl.isType(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child) {
			if txt := identifierText(child); txt != "" {
				return txt
			}
		}
	}
	// Use the root path as the declaration name for scoped imports (like `use crate::{...};`),
	// so editing inner items doesn't look like a whole-import rename.
	r := rl.r
	if (r != nil && r.IsImport(n.Type)) || (r == nil && rules.IsImport(n.Type)) {
		for _, child := range n.Children {
			if !child.IsOpaque && (child.IsKeyword || (r != nil && r.IsKeyword(child.Type, child.Label)) || (r == nil && rules.IsKeyword(child.Type, child.Label))) {
				continue
			}
			if rl.isWrapper(child.Type) && len(child.Children) >= 2 {
				hasTrailingList := slices.ContainsFunc(child.Children[1:], func(sub *treesitter.ASTNode) bool {
					if sub == nil {
						return false
					}
					return (r != nil && (r.IsUnordered(sub.Type) || r.IsDelimitedContainer(sub.Type))) ||
						(r == nil && rules.IsDelimitedContainer(sub.Type))
				})
				if hasTrailingList {
					if txt := identifierText(child.Children[0]); txt != "" {
						return txt
					}
				}
			}
		}
	}
	// Delegate wrappers like Python's decorated_definition to the wrapped declaration before scanning children.
	for _, child := range n.Children {
		if rl.isDecl(child.Type) && (rl.isWrapper(n.Type) || !rl.isLocalVar(child.Type)) {
			if name := getDeclarationName(child); name != "" {
				return name
			}
		}
	}
	for _, child := range n.Children {
		if rl.isID(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child) {
			if txt := identifierText(child); txt != "" {
				return txt
			}
		}
	}
	// Search non-type nested declarators (like Lua assignment_statement -> variable_list) before type wrappers (like Rust generic_type).
	for _, child := range n.Children {
		if !rl.isType(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child) {
			if txt := findIdentifier(child, rl, 3); txt != "" {
				return txt
			}
		}
	}
	for _, child := range n.Children {
		if rl.isType(child.Type) && !rl.isTypeField(child) && !rl.isAssignedValue(child) {
			if txt := findIdentifier(child, rl, 3); txt != "" {
				return txt
			}
		}
	}
	return ""
}

func findTypeNode(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r == nil {
		r = rulesFor(n)
	}
	for _, child := range n.Children {
		isT := (r != nil && r.IsType(child.Type)) || (r == nil && rules.IsType(child.Type))
		if isT {
			return child
		}
	}
	for _, child := range n.Children {
		for _, sub := range child.Children {
			isT := (r != nil && r.IsType(sub.Type)) || (r == nil && rules.IsType(sub.Type))
			if isT {
				return sub
			}
		}
	}
	return nil
}

func hasSameFieldType(src, dst *treesitter.ASTNode, r *rules.Rules) bool {
	if src == nil || dst == nil {
		return false
	}
	if r == nil {
		r = cmp.Or(rulesFor(src), rulesFor(dst))
	}
	t1 := findTypeNode(src, r)
	t2 := findTypeNode(dst, r)
	if t1 == nil || t2 == nil {
		return false
	}
	if t1.Type != t2.Type {
		return false
	}
	if len(t1.Children) == 0 && len(t2.Children) == 0 {
		return t1.Label != "" && t1.Label == t2.Label
	}
	return StructureIsomorphic(t1, t2) && LeafSimilarity(t1, t2) == 1.0
}

func isStationarySlot(src, dst *treesitter.ASTNode, m *Mapping) bool {
	if src == nil || dst == nil {
		return false
	}
	diff := int(src.StartRow) - int(dst.StartRow)
	if src.Parent != nil && dst.Parent != nil {
		if src.Parent.Type != dst.Parent.Type {
			return false
		}
		// Don't cross-match fields across different parent structs or types.
		if src.Parent.Parent != nil && dst.Parent.Parent != nil {
			pName1 := getDeclarationName(src.Parent.Parent)
			pName2 := getDeclarationName(dst.Parent.Parent)
			if pName1 != "" && pName2 != "" && pName1 != pName2 {
				return false
			}
		}
		relSrc := int(src.StartRow) - int(src.Parent.StartRow)
		relDst := int(dst.StartRow) - int(dst.Parent.StartRow)
		diff = relSrc - relDst
	}
	if diff < -2 || diff > 2 {
		return false
	}

	// Keep sibling order monotonic: don't cross over already-mapped neighbors.
	if m != nil && src.Parent != nil && dst.Parent != nil {
		srcIdx := src.ChildIndex()
		dstIdx := dst.ChildIndex()
		srcMap := m.Src()

		for i := srcIdx - 1; i >= 0; i-- {
			sPrev := src.Parent.Children[i]
			if dPrev := srcMap[sPrev]; dPrev != nil && dPrev.Parent == dst.Parent {
				if dPrev.ChildIndex() > dstIdx {
					return false
				}
				break
			}
		}

		for i := srcIdx + 1; i < len(src.Parent.Children); i++ {
			sNext := src.Parent.Children[i]
			if dNext := srcMap[sNext]; dNext != nil && dNext.Parent == dst.Parent {
				if dNext.ChildIndex() < dstIdx {
					return false
				}
				break
			}
		}
	}

	return true
}

// unwrapSingleDeclaration follows nested non-declaration statement wrappers
// (such as TS/JS export_statement -> ambient_declaration) to the single
// wrapped declaration, or returns nil.
func unwrapSingleDeclaration(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil || isDeclarationLike(n.Type, r) {
		return nil
	}
	if !matchRule(r, n.Type, (*rules.Rules).IsWrapper, rules.IsWrapper) ||
		!matchRule(r, n.Type, (*rules.Rules).IsStatement, rules.IsStatement) {
		return nil
	}
	var decl *treesitter.ASTNode
	for _, ch := range n.Children {
		cand := ch
		if !isDeclarationLike(ch.Type, r) {
			cand = unwrapSingleDeclaration(ch, r)
		}
		if cand == nil {
			continue
		}
		if decl != nil {
			return nil
		}
		decl = cand
	}
	return decl
}

// isReExportStatement reports whether n is a non-declaration statement wrapper
// representing a re-export or export clause (such as TS/JS `export { foo } from './a'`,
// `export * from './a'`, `export * as ns from './a'`, or `export { foo }`).
func isReExportStatement(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || r == nil || isDeclarationLike(n.Type, r) || unwrapSingleDeclaration(n, r) != nil {
		return false
	}
	if !r.IsWrapper(n.Type) || !r.IsStatement(n.Type) {
		return false
	}
	hasExportClause := false
	hasModuleSource := false
	for _, ch := range n.Children {
		field := ch.FieldName()
		if r.IsAssignedValueField(field) {
			return false
		}
		if r.IsModuleSourceField(field) {
			hasModuleSource = true
		} else if r.IsUnordered(ch.Type) &&
			!r.IsWrapper(ch.Type) &&
			!r.IsDelimitedContainer(ch.Type) &&
			!r.IsTag(ch.Type) {
			hasExportClause = true
		}
	}
	return hasExportClause || hasModuleSource
}

func canMatchDeclarations(src, dst *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil {
		return false
	}
	if r == nil {
		r = cmp.Or(rulesFor(src), rulesFor(dst))
	}
	cSrc, cDst := src, dst
	u1, u2 := unwrapSingleDeclaration(src, r), unwrapSingleDeclaration(dst, r)
	reSrc := u1 == nil && isReExportStatement(src, r)
	reDst := u2 == nil && isReExportStatement(dst, r)
	if reSrc != reDst {
		return false
	}
	if u1 != nil || u2 != nil {
		if u1 == nil || u2 == nil || !TypesMatch(src.Type, dst.Type, r) {
			return false
		}
		cSrc, cDst = u1, u2
	}
	if !TypesMatch(cSrc.Type, cDst.Type, r) {
		return false
	}

	name1 := getDeclarationName(cSrc)
	name2 := getDeclarationName(cDst)
	if name1 != "" && name2 != "" && name1 == name2 {
		return true
	}

	// Functions, methods, and classes can't be renamed without at least partial name overlap.
	isContainer := matchRule(r, cSrc.Type, (*rules.Rules).IsContainerDeclaration, rules.IsContainerDeclaration) ||
		matchRule(r, cDst.Type, (*rules.Rules).IsContainerDeclaration, rules.IsContainerDeclaration)
	if isContainer {
		if name1 != "" && name2 != "" && (strings.Contains(name1, name2) || strings.Contains(name2, name1)) {
			return true
		}
		return false
	}

	// Check slot stationarity on the outer nodes so wrapped declarations use
	// enclosing-container position and siblings.
	if !isStationarySlot(src, dst, m) {
		return false
	}

	// Require renamed local vars to share an identifier word or substantive
	// non-type tokens so sharing a type alone doesn't pair unrelated bindings.
	isLocalVar := matchRule(r, cSrc.Type, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration) ||
		matchRule(r, cDst.Type, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration)
	if isLocalVar {
		return identifierWordOverlap(splitIdentifierWords(name1), splitIdentifierWords(name2)) > 0 ||
			substantiveLeafSimilarityExcludingTypes(cSrc, cDst, r) >= 0.30
	}

	// Re-exports skip nested keywords (like "as" or "type" inside export
	// clauses) so unrelated exports don't pair on syntax tokens. Regular
	// imports keep them because Rust path roots like "crate" are keywords.
	if reSrc {
		return hasSharedImportPath(cSrc, cDst, r, true)
	}
	isImport := matchRule(r, cSrc.Type, (*rules.Rules).IsImport, rules.IsImport) ||
		matchRule(r, cDst.Type, (*rules.Rules).IsImport, rules.IsImport)
	if isImport {
		return hasSharedImportPath(cSrc, cDst, r, false)
	}

	// Renamed struct fields only match if their types are identical.
	if hasSameFieldType(cSrc, cDst, r) {
		return true
	}

	// Bare identifiers need word overlap so rewritten calls don't pair unrelated names.
	isID := matchRule(r, cSrc.Type, (*rules.Rules).IsIdentifier, rules.IsIdentifier) ||
		matchRule(r, cDst.Type, (*rules.Rules).IsIdentifier, rules.IsIdentifier)
	if isID {
		return identifierWordOverlap(splitIdentifierWords(name1), splitIdentifierWords(name2)) > 0
	}

	return name1 == "" && name2 == ""
}

func hasSharedImportPath(src, dst *treesitter.ASTNode, r *rules.Rules, skipNestedKeywords bool) bool {
	if src == nil || dst == nil {
		return false
	}
	if r == nil {
		r = cmp.Or(rulesFor(src), rulesFor(dst))
	}
	srcTokens := importPathTokens(src, r, skipNestedKeywords)
	if len(srcTokens) == 0 {
		return false
	}
	dstTokens := importPathTokens(dst, r, skipNestedKeywords)
	for t := range dstTokens {
		if _, ok := srcTokens[t]; ok {
			return true
		}
	}
	return false
}

func importPathTokens(n *treesitter.ASTNode, r *rules.Rules, skipNestedKeywords bool) map[string]struct{} {
	tokens := make(map[string]struct{})
	if n == nil {
		return tokens
	}
	for _, child := range n.Children {
		isKw := !child.IsOpaque && (child.IsKeyword || (r != nil && r.IsKeyword(child.Type, child.Label)) || (r == nil && rules.IsKeyword(child.Type, child.Label)))
		if isKw {
			continue
		}
		for _, leaf := range child.Leaves() {
			if leaf.Label == "" {
				continue
			}
			isLeafKw := skipNestedKeywords && !leaf.IsOpaque &&
				(leaf.IsKeyword || (r != nil && r.IsKeyword(leaf.Type, leaf.Label)) || (r == nil && rules.IsKeyword(leaf.Type, leaf.Label)))
			isPunct := !leaf.IsOpaque && ((r != nil && (r.IsPunctuation(leaf.Type) || r.IsPunctuation(leaf.Label))) ||
				(r == nil && (rules.IsPunctuation(leaf.Type) || rules.IsPunctuation(leaf.Label))))
			if isLeafKw || isPunct || isOperatorGlue(leaf, r) {
				continue
			}
			tokens[leaf.Label] = struct{}{}
		}
	}
	return tokens
}

func getParentPairKey(n *treesitter.ASTNode) string {
	r := rulesFor(n)
	if r == nil {
		return ""
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if r.IsPair(curr.Type) {
			return getKeyLabel(curr)
		}
	}
	return ""
}

type pairIndexKey struct {
	anc  *treesitter.ASTNode
	pKey string
	key  string
}

type pairContainerKey struct {
	pairIndexKey
	container string
}

// pairBoundContainerName returns the nearest enclosing named container binding
// (e.g. "a" for `a = {"call": ...}`) between pair and stopAnc, or "".
func pairBoundContainerName(pair, stopAnc *treesitter.ASTNode, r *rules.Rules) string {
	if pair == nil {
		return ""
	}
	rl := ruleLookup{r: cmp.Or(r, rulesFor(pair))}
	for curr := pair.Parent; curr != nil && curr != stopAnc; curr = curr.Parent {
		if name := delimitedContainerBoundName(curr, rl); name != "" {
			return name
		}
	}
	return ""
}

func matchPairValues(t1, t2 *treesitter.ASTNode, m *Mapping) {
	if m == nil || t1 == nil || t2 == nil {
		return
	}
	r := rulesFor(t1)
	if r == nil || len(r.Pairs) == 0 {
		return
	}

	t2PairsIndex := make(map[pairIndexKey][]*treesitter.ASTNode)
	t2Containers := make(map[pairContainerKey]int)

	for _, cand := range t2.PostOrder() {
		if !r.IsPair(cand.Type) || m.HasDst(cand) || isPositionalDelimitedPair(cand, r) {
			continue
		}
		k := getKeyLabel(cand)
		if k == "" {
			continue
		}
		anc := NearestMatchedAncestor(cand, m, true)
		pKey := getParentPairKey(cand)
		key := pairIndexKey{anc: anc, pKey: pKey, key: k}
		t2PairsIndex[key] = append(t2PairsIndex[key], cand)
		if cName := pairBoundContainerName(cand, anc, r); cName != "" {
			t2Containers[pairContainerKey{pairIndexKey: key, container: cName}]++
		}
	}

	t1Containers := make(map[pairContainerKey]int)
	for _, n1 := range t1.PostOrder() {
		if m.Has(n1) || !r.IsPair(n1.Type) || isPositionalDelimitedPair(n1, r) {
			continue
		}
		k := getKeyLabel(n1)
		if k == "" {
			continue
		}
		anc1 := NearestMatchedAncestor(n1, m, false)
		var mappedAnc2 *treesitter.ASTNode
		if anc1 != nil {
			mappedAnc2 = m.Src()[anc1]
		}
		key := pairIndexKey{anc: mappedAnc2, pKey: getParentPairKey(n1), key: k}
		if cName := pairBoundContainerName(n1, anc1, r); cName != "" {
			t1Containers[pairContainerKey{pairIndexKey: key, container: cName}]++
		}
	}

	for _, n1 := range t1.PostOrder() {
		if !r.IsPair(n1.Type) || isPositionalDelimitedPair(n1, r) {
			continue
		}

		var n2 *treesitter.ASTNode
		if m.Has(n1) {
			n2 = m.Src()[n1]
			if n2 == nil || !r.IsPair(n2.Type) {
				continue
			}
		} else {
			key1 := getKeyLabel(n1)
			if key1 == "" {
				continue
			}
			anc1 := NearestMatchedAncestor(n1, m, false)
			var mappedAnc2 *treesitter.ASTNode
			if anc1 != nil {
				mappedAnc2 = m.Src()[anc1]
			}
			pKey1 := getParentPairKey(n1)

			lookupKey := pairIndexKey{anc: mappedAnc2, pKey: pKey1, key: key1}
			candidates := t2PairsIndex[lookupKey]
			cName1 := pairBoundContainerName(n1, anc1, r)
			var bestCand *treesitter.ASTNode
			var bestScore float64
			var val1 *treesitter.ASTNode
			if len(n1.Children) >= 2 {
				val1 = n1.Children[len(n1.Children)-1]
			}
			v1Text := identifierText(val1)

			tag1 := getTagName(n1.Parent)

			for _, cand := range candidates {
				if m.HasDst(cand) {
					continue
				}
				cName2 := pairBoundContainerName(cand, mappedAnc2, r)
				if cName1 != "" && cName2 != "" && cName1 != cName2 {
					if t2Containers[pairContainerKey{pairIndexKey: lookupKey, container: cName1}] > 0 ||
						t1Containers[pairContainerKey{pairIndexKey: lookupKey, container: cName2}] > 0 {
						continue
					}
				}
				tag2 := getTagName(cand.Parent)
				if tag1 != "" && tag2 != "" && tag1 != tag2 {
					continue
				}
				if hasDelimitedContainerConflict(n1, cand, m, r) {
					continue
				}

				// If the parent or grandparent containers already matched, pair them directly.
				if n1.Parent != nil && cand.Parent != nil && m.Src()[n1.Parent] == cand.Parent {
					bestCand = cand
					bestScore = 1.0
					break
				}
				if n1.Parent != nil && cand.Parent != nil && n1.Parent.Parent != nil && cand.Parent.Parent != nil && m.Src()[n1.Parent.Parent] == cand.Parent.Parent {
					bestCand = cand
					bestScore = 1.0
					break
				}

				if val1 != nil && len(cand.Children) >= 2 {
					candVal := cand.Children[len(cand.Children)-1]
					v2Text := identifierText(candVal)
					if v1Text != "" && v1Text == v2Text {
						bestCand = cand
						bestScore = 1.0
						break
					}
					if Isomorphic(val1, candVal) {
						bestCand = cand
						bestScore = 1.0
						break
					}
					sim := max(CommentSimilarity(v1Text, v2Text), LeafSimilarity(val1, candVal))
					if sim > bestScore && sim >= 0.5 {
						bestScore = sim
						bestCand = cand
					}
				} else if val1 == nil && len(cand.Children) < 2 {
					if len(candidates) == 1 && (tag1 == "" || tag1 == tag2) {
						bestCand = cand
						bestScore = 1.0
						break
					}
				}
			}

			// If there's only one candidate under the same tag, treat it as an update.
			if bestCand == nil && len(candidates) == 1 && tag1 != "" && tag1 == getTagName(candidates[0].Parent) {
				bestCand = candidates[0]
			}

			if bestCand != nil {
				n2 = bestCand
				m.Add(n1, n2)
				if cName1 != "" {
					t1Containers[pairContainerKey{pairIndexKey: lookupKey, container: cName1}]--
				}
				if cName2 := pairBoundContainerName(n2, mappedAnc2, r); cName2 != "" {
					t2Containers[pairContainerKey{pairIndexKey: lookupKey, container: cName2}]--
				}
				if len(n1.Children) > 0 && len(n2.Children) > 0 {
					m.Add(n1.Children[0], n2.Children[0])
				}
			}
		}

		if n2 != nil && len(n1.Children) >= 2 && len(n2.Children) >= 2 {
			val1 := n1.Children[len(n1.Children)-1]
			val2 := n2.Children[len(n2.Children)-1]
			if !m.Has(val1) && !m.HasDst(val2) && TypesMatch(val1.Type, val2.Type, r) {
				m.Add(val1, val2)
			}
		}
	}
}
