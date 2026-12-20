package postprocess

import (
	"cmp"
	"slices"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// isDelimitedOrBlockContainer reports whether n is a block, wrapper, or delimited container.
func isDelimitedOrBlockContainer(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r != nil {
		return r.IsWrapper(n.Type) || r.IsBlock(n.Type) || r.IsDelimitedContainer(n.Type) || r.IsCaseClause(n.Type)
	}
	return rules.IsWrapper(n.Type) || rules.IsBlock(n.Type) || rules.IsDelimitedContainer(n.Type) || rules.IsCaseClause(n.Type)
}

// isPayloadLeaf reports whether d is a content leaf. Jump keywords (return,
// break, continue) count as payload so bare jumps contribute to their
// enclosing block's retention.
func isPayloadLeaf(d *treesitter.ASTNode, r *rules.Rules) bool {
	if d == nil || len(d.Children) > 0 {
		return false
	}
	if d.IsOpaque {
		return true
	}
	if d.Label == "" && (isDelimitedOrBlockContainer(d, r) ||
		(r != nil && r.IsScaffolding(d.Type)) ||
		(r == nil && rules.IsScaffolding(d.Type))) {
		return false
	}
	if (r != nil && (r.IsPunctuation(d.Type) || r.IsOperatorLiteral(d.Type))) ||
		(r == nil && (rules.IsPunctuation(d.Type) || rules.IsOperatorLiteral(d.Type))) {
		return false
	}
	isJumpParent := d.Parent != nil && ((r != nil && r.IsJumpStatement(d.Parent.Type)) || (r == nil && rules.IsJumpStatement(d.Parent.Type)))
	isKw := d.IsKeyword || (r != nil && r.IsKeyword(d.Type, d.Label)) || (r == nil && rules.IsKeyword(d.Type, d.Label))
	if isJumpParent && isKw {
		return true
	}
	if isKw {
		return false
	}
	return true
}

type leafSummary struct {
	total   int
	exact   int
	updated int
}

// summarizeMappedLeaves counts payload leaves in src and measures how many survived in dst.
func summarizeMappedLeaves(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) leafSummary {
	var s leafSummary
	if src == nil || ms == nil {
		return s
	}
	for _, d := range src.Descendants() {
		if !isPayloadLeaf(d, r) {
			continue
		}
		s.total++
		if _, isEv := evicted[d]; isEv {
			continue
		}
		if dDst, ok := ms.Src()[d]; ok {
			if dst != nil && !dst.Contains(dDst) {
				continue
			}
			if d.Label == dDst.Label {
				s.exact++
			} else {
				s.updated++
			}
		}
	}
	return s
}

// hasSurvivingMappedLeaves reports whether from has any payload leaf mapped to
// an unevicted descendant of to, short-circuiting on the first match.
func hasSurvivingMappedLeaves(from, to *treesitter.ASTNode, mapping map[*treesitter.ASTNode]*treesitter.ASTNode, evicted map[*treesitter.ASTNode]struct{}, r *rules.Rules) bool {
	if from == nil || to == nil || mapping == nil {
		return false
	}
	nodes := from.Descendants()
	if from.Index != nil && from.PreSize > 0 {
		nodes = from.Index.Nodes[from.ID+1 : from.ID+from.PreSize]
	}
	for _, d := range nodes {
		if !isPayloadLeaf(d, r) {
			continue
		}
		if _, isEv := evicted[d]; isEv {
			continue
		}
		if partner, ok := mapping[d]; ok && to.Contains(partner) {
			if _, isEv := evicted[partner]; isEv {
				continue
			}
			return true
		}
	}
	return false
}

// hasPayloadLeaves reports whether n has at least one payload leaf in its subtree.
func hasPayloadLeaves(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	nodes := n.Descendants()
	if n.Index != nil && n.PreSize > 0 {
		nodes = n.Index.Nodes[n.ID+1 : n.ID+n.PreSize]
	}
	for _, d := range nodes {
		if isPayloadLeaf(d, r) {
			return true
		}
	}
	return false
}

// hasMappedDescendantIn reports whether any descendant of src is mapped inside dst.
func hasMappedDescendantIn(src, dst *treesitter.ASTNode, ms *engine.Mapping) bool {
	if src == nil || dst == nil || ms == nil {
		return false
	}
	mapping := ms.Src()
	nodes := src.Descendants()
	if src.Index != nil && src.PreSize > 0 {
		nodes = src.Index.Nodes[src.ID+1 : src.ID+src.PreSize]
	}
	for _, d := range nodes {
		if partner, ok := mapping[d]; ok && dst.Contains(partner) {
			return true
		}
	}
	return false
}

// hasMappedDescendantOutside reports whether any descendant of from is mapped outside to.
func hasMappedDescendantOutside(from, to *treesitter.ASTNode, mapping map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
	if from == nil || to == nil || mapping == nil {
		return false
	}
	var nodes []*treesitter.ASTNode
	if from.Index != nil && from.PreSize > 0 {
		nodes = from.Index.Nodes[from.ID+1 : from.ID+from.PreSize]
	} else {
		nodes = from.Descendants()
	}
	return slices.ContainsFunc(nodes, func(d *treesitter.ASTNode) bool {
		partner, ok := mapping[d]
		return ok && !to.Contains(partner)
	})
}

// computeMoveRetention returns the fraction of payload leaves preserved between
// src and dst in [0.0, 1.0], counting updated leaves at half weight.
func computeMoveRetention(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) float64 {
	if src == nil || dst == nil || ms == nil {
		return 1.0
	}
	srcSummary := summarizeMappedLeaves(src, dst, ms, r, evicted)

	nDst := 0
	for _, d := range dst.Descendants() {
		if isPayloadLeaf(d, r) {
			nDst++
		}
	}
	nMax := max(srcSummary.total, nDst)
	if nMax == 0 {
		return 1.0
	}

	effectiveSurviving := float64(srcSummary.exact) + 0.5*float64(srcSummary.updated)
	return effectiveSurviving / float64(nMax)
}

// findBodyBlock returns the primary consequence/body block of a control-flow statement
// or an enclosed callback block inside a call expression.
func findBodyBlock(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	r = cmp.Or(r, rules.Get(n.GetLanguage()))
	for _, c := range n.Children {
		isBlock := (r != nil && r.IsBlock(c.Type)) || (r == nil && rules.IsBlock(c.Type))
		if isBlock {
			return c
		}
	}
	for _, c := range n.Children {
		isWrapOrClause := (r != nil && (r.IsWrapper(c.Type) || r.IsClause(c.Type))) ||
			(r == nil && (rules.IsWrapper(c.Type) || rules.IsClause(c.Type)))
		if isWrapOrClause {
			for _, inner := range c.Children {
				if (r != nil && r.IsBlock(inner.Type)) || (r == nil && rules.IsBlock(inner.Type)) {
					return inner
				}
			}
		}
	}
	if r != nil && !r.IsDeclaration(n.Type) && !r.IsBlock(n.Type) && r.IsCall(n.Type) {
		for _, child := range n.Children {
			if r.IsClosure(child.Type) {
				for _, body := range child.Children {
					if r.IsBlock(body.Type) {
						return body
					}
				}
			}
			for _, sub := range child.Children {
				if r.IsClosure(sub.Type) {
					for _, body := range sub.Children {
						if r.IsBlock(body.Type) {
							return body
						}
					}
				}
			}
		}
	}
	return nil
}

// findCall returns the first call expression found within a statement subtree, or nil.
func findCall(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r != nil && r.IsCall(n.Type) {
		return n
	}
	for _, c := range n.Children {
		if found := findCall(c, r); found != nil {
			return found
		}
	}
	return nil
}

// isTerminatingStatement reports whether stmt is a control-flow jump (return, break, etc.)
// or an execution-terminating call (os.Exit, panic, sys.exit, etc.).
func isTerminatingStatement(stmt *treesitter.ASTNode, r *rules.Rules) bool {
	if stmt == nil || r == nil {
		return false
	}
	if r.IsJumpStatement(stmt.Type) {
		return true
	}
	call := findCall(stmt, r)
	if call == nil {
		return false
	}
	path := treesitter.CalleePath(call)
	return r.IsTerminalCallPath(path)
}

// isFillerCallStatement reports whether stmt is a standalone call without its
// own control flow. These can sit next to an exit call (like a log before os.Exit)
// without turning the block into real business logic.
func isFillerCallStatement(stmt *treesitter.ASTNode, r *rules.Rules) bool {
	if stmt == nil || r == nil {
		return false
	}
	if r.IsCall(stmt.Type) {
		return true
	}
	if len(stmt.Children) != 1 {
		return false
	}
	return r.IsCall(stmt.Children[0].Type)
}

// isTrivialJumpBody reports whether a block is just early-exit boilerplate
// (returns, breaks, or os.Exit/panic, plus any preceding print or log calls).
func isTrivialJumpBody(body *treesitter.ASTNode, r *rules.Rules) bool {
	if body == nil {
		return true
	}
	stmtCount := 0
	nonFillerCount := 0
	hasTerminator := false
	check := func(s *treesitter.ASTNode) {
		stmtCount++
		switch {
		case isTerminatingStatement(s, r):
			hasTerminator = true
		case !isFillerCallStatement(s, r):
			nonFillerCount++
		}
	}
	for _, c := range body.Children {
		isPunct := (r != nil && r.IsPunctuation(c.Type)) || (r == nil && rules.IsPunctuation(c.Type))
		if !isPunct {
			check(c)
		}
	}
	return stmtCount > 0 && nonFillerCount == 0 && hasTerminator
}

// subtreeHeight returns the maximum depth of a subtree.
func subtreeHeight(n *treesitter.ASTNode) int {
	if n == nil || len(n.Children) == 0 {
		return 0
	}
	maxChild := 0
	for _, c := range n.Children {
		maxChild = max(maxChild, subtreeHeight(c))
	}
	return maxChild + 1
}

// subtreeLines returns the line span (EndRow - StartRow) of a node.
func subtreeLines(n *treesitter.ASTNode) uint32 {
	if n == nil {
		return 0
	}
	if n.EndRow >= n.StartRow {
		return n.EndRow - n.StartRow
	}
	return 0
}

// isTokenNode reports whether n is a bare syntactic token (operator literal, keyword, punctuation, or trailing separator).
func isTokenNode(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || r == nil || n.IsOpaque {
		return false
	}
	return r.IsOperatorLiteral(n.Type) ||
		r.IsPunctuation(n.Type) || (n.Label != "" && r.IsPunctuation(n.Label)) ||
		r.IsTrailingSeparator(n.Type) || (n.Label != "" && r.IsTrailingSeparator(n.Label)) ||
		n.IsKeyword || r.IsKeyword(n.Type, n.Label)
}

// isTypeOnlySpecifier reports whether node is a bodyless struct/enum/union specifier
// acting as a type reference inside a declaration or parameter rather than defining a type.
func isTypeOnlySpecifier(node *treesitter.ASTNode, r *rules.Rules) bool {
	if node == nil || r == nil || node.Parent == nil {
		return false
	}
	if !r.IsContainerDeclaration(node.Type) || findBodyBlock(node, r) != nil {
		return false
	}
	return r.IsLocalVarDeclaration(node.Parent.Type) || r.IsDeclaration(node.Parent.Type)
}

// isParentConstructMoving reports whether any parent or enclosing construct of src is moving.
func isParentConstructMoving(src *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, explicitMoves map[*treesitter.ASTNode]bool) bool {
	if src == nil || ms == nil || r == nil {
		return false
	}
	srcParentStmt := engine.FindEnclosingStatement(src, r)
	for curr := src.Parent; curr != nil; curr = curr.Parent {
		if explicitMoves != nil && explicitMoves[curr] {
			return true
		}
		mappedDst := ms.Src()[curr]
		if mappedDst == nil {
			continue
		}
		if r.IsDeclaration(curr.Type) {
			if !sameScopeDeclaration(curr, mappedDst, ms, r) {
				return true
			}
			break
		}
		if r.IsStatement(curr.Type) {
			if !isStatementStationary(curr, mappedDst, ms, r) {
				return true
			}
			break
		}
		if r.IsExpression(curr.Type) {
			if srcParentStmt != nil {
				dstParentStmt := engine.FindEnclosingStatement(mappedDst, r)
				if dstParentStmt != nil {
					if ms.Src()[srcParentStmt] != dstParentStmt || !isStatementStationary(srcParentStmt, dstParentStmt, ms, r) {
						return true
					}
				}
			}
		}
	}
	return false
}

// moveStructuralScore scores how structurally significant a node is.
//
//	S = BaseSize + 2*Height + 3*LineSpan + RoleBonus - BoilerplatePenalty
//
// Bare tokens are clamped to S=1. Declarations receive +40. Boilerplate bodies receive -20.
func moveStructuralScore(node *treesitter.ASTNode, r *rules.Rules, ms *engine.Mapping) int {
	if node == nil || r == nil {
		return 0
	}

	// Token clamp: bare tokens, operators, punctuation, keywords, separators, types, identifiers,
	// and bodyless type-specifier references inside declarations/parameters (e.g. `struct Config *x`).
	if isTokenNode(node, r) || r.IsType(node.Type) || r.IsIdentifier(node.Type) || isTypeOnlySpecifier(node, r) {
		return 1
	}

	size := node.Size()
	height := subtreeHeight(node)
	lines := subtreeLines(node)

	// If most of a container was deleted, score it by its surviving nodes so a
	// gutted block doesn't look like a real move.
	if ms != nil && (isDelimitedOrBlockContainer(node, r) || (!r.IsDeclaration(node.Type) && findBodyBlock(node, r) != nil)) {
		surviving := 0
		totalLeaves := 0
		for _, d := range node.Descendants() {
			if !isPayloadLeaf(d, r) {
				continue
			}
			totalLeaves++
			if ms.Has(d) || ms.HasDst(d) {
				surviving++
			}
		}
		if totalLeaves > 0 && surviving < totalLeaves {
			ratio := float64(surviving) / float64(totalLeaves)
			size = min(size, surviving*3)
			height = int(float64(height) * ratio)
			lines = uint32(float64(lines) * ratio)
		}
	}

	score := size + 2*height + 3*int(lines)

	// Role bonus.
	if r.IsDeclaration(node.Type) {
		score += 40
	} else if r.IsBlock(node.Type) {
		score += 10
	}

	// Boilerplate penalty: bodies consisting entirely of terminating statements.
	body := node
	if !r.IsBlock(node.Type) {
		body = findBodyBlock(node, r)
	}
	if body != nil && isTrivialJumpBody(body, r) && !hasSubstantiveIdenticalCondition(node, body, ms, r) {
		score -= 20
	}

	return max(score, 1)
}

// hasSubstantiveIdenticalCondition returns true when a control-flow statement has
// a real (non-sentinel) condition variable and moved with all its leaves intact,
// so we don't penalize short guard clauses like `if isReady { return true }`.
func hasSubstantiveIdenticalCondition(node, body *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if node == nil || body == nil || r == nil || ms == nil {
		return false
	}
	if r.IsBlock(node.Type) {
		return false
	}
	hasSubstantiveID := false
	for _, c := range node.Children {
		if c == body {
			break
		}
		for _, d := range c.PreOrder() {
			if r.IsIdentifier(d.Type) {
				lbl := d.Label
				if !r.IsSentinel(lbl) {
					hasSubstantiveID = true
					break
				}
			}
		}
		if hasSubstantiveID {
			break
		}
	}
	if !hasSubstantiveID {
		return false
	}
	dst := cmp.Or(ms.Src()[node], ms.Dst()[node])
	if dst == nil {
		return false
	}
	summary := summarizeMappedLeaves(node, dst, ms, r, nil)
	return summary.total > 0 && summary.exact == summary.total
}

// isControlFlowInitStatement checks whether a node is a local variable declaration or assignment
// sitting in the header (init clause) of a control-flow construct (if/for/switch) rather than its body.
func isControlFlowInitStatement(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || n.Parent == nil || r == nil {
		return false
	}
	p := n.Parent
	body := findBodyBlock(p, r)
	if body == n || (body != nil && body.Contains(n)) {
		return false
	}
	return r.IsLocalVarDeclaration(n.Type) || r.IsAssignment(n.Type)
}

// isInnerStatementBlock reports whether b is a statement block or case clause that is nested
// inside a control-flow statement rather than being the top-level body of a function or closure.
func isInnerStatementBlock(b *treesitter.ASTNode, r *rules.Rules) bool {
	if b == nil || r == nil || (!r.IsBlock(b.Type) && !r.IsCaseClause(b.Type)) {
		return false
	}
	if b.Parent == nil {
		return false
	}
	return !r.IsContainerDeclaration(b.Parent.Type) && !r.IsClosure(b.Parent.Type)
}

// requiredMoveThreshold computes the dynamic threshold T for a Move action
// based on construct mobility, scope preservation, and line distance.
func requiredMoveThreshold(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) int {
	if src == nil || dst == nil || ms == nil || r == nil {
		return 50
	}

	// Syntax tokens (operator literals, keywords, punctuation, trailing separators)
	// cannot move independently when their parent construct does not move.
	if isTokenNode(src, r) && !isParentConstructMoving(src, ms, r, nil) {
		return 50
	}

	// Intra-container reorder: src.Parent mapped to dst.Parent within the same enclosing declaration.
	if src.Parent != nil && dst.Parent != nil && ms.Src()[src.Parent] == dst.Parent && sameScopeDeclaration(src, dst, ms, r) {
		if _, parentEvicted := evicted[src.Parent]; !parentEvicted {
			return 1
		}
	}

	lineDist := int(src.StartRow) - int(dst.StartRow)
	if lineDist < 0 {
		lineDist = -lineDist
	}

	srcStmt := engine.FindEnclosingStatement(src, r)
	dstStmt := engine.FindEnclosingStatement(dst, r)

	// Control-flow init statements (like `if x := 1; ...`) count as their own statements.
	// Pulling one out of an if/for/switch header shouldn't be penalized with T=20 like a random expression.
	if isControlFlowInitStatement(src, r) {
		srcStmt = src
	}
	if isControlFlowInitStatement(dst, r) {
		dstStmt = dst
	}

	// Same-line inline shifts within the same enclosing scope.
	if lineDist == 0 && sameScopeDeclaration(src, dst, ms, r) {
		// If an expression jumps across different statement blocks, don't let a coincidental
		// same line number collapse the threshold to 1. That would let expressions
		// from deleted blocks steal matches in outer statements.
		isContainerMap := (r.IsStatement(src.Type) || r.IsDeclaration(src.Type) || r.IsBlock(src.Type) || r.IsDelimitedContainer(src.Type)) && ms.Get(src) == dst
		if !isContainerMap && ms.Get(srcStmt) != dstStmt && (src != srcStmt || dst != dstStmt) {
			srcBlock := srcStmt.Parent
			dstBlock := dstStmt.Parent
			if isInnerStatementBlock(srcBlock, r) || isInnerStatementBlock(dstBlock, r) {
				crossBlock := srcBlock != nil && dstBlock != nil &&
					srcBlock != dstBlock && ms.Src()[srcBlock] != dstBlock && ms.Dst()[dstBlock] != srcBlock
				if crossBlock {
					return 20
				}
			}
		}

		// Don't treat same-line shifts between different struct fields (crossKey)
		// or different declarations (crossDecl) as trivial moves. Without this,
		// a bare token like a lifetime, type, or identifier can "move" into
		// an unrelated parameter on the same line.
		crossKey := src.Parent != nil && dst.Parent != nil && r.IsPair(src.Parent.Type) && r.IsPair(dst.Parent.Type)
		if crossKey {
			return 5
		}
		srcDecl := engine.GetEnclosingDeclaration(src)
		dstDecl := engine.GetEnclosingDeclaration(dst)
		if srcDecl != nil && dstDecl != nil && ms.Get(srcDecl) != dstDecl {
			return 5
		}
		return 1
	}

	// Only apply T=20 when both sides are declarations. If only src is a
	// declaration, dst could be any arbitrary node and steal stubs or forward
	// declarations across distant files.
	if r.IsDeclaration(src.Type) && r.IsDeclaration(dst.Type) {
		return 20
	}

	// Moves within the same function or declaration.
	if sameScopeDeclaration(src, dst, ms, r) {
		// Moving an expression across statements or between containers in the same statement
		// (like pulling a field into another struct) needs a higher threshold (T=20) so small
		// tokens don't get stolen from deleted elements.
		//
		// Only real containers (blocks, literals) trigger the penalty. Non-containers like
		// calls or binary operators don't count, so unnested expressions can still move.
		if src != srcStmt || dst != dstStmt {
			if ms.Get(srcStmt) != dstStmt {
				if isLocalVariableExtraction(src, dst, srcStmt, dstStmt, ms, r) {
					return 1
				}
				return 20
			}
			if src.Parent != nil && dst.Parent != nil {
				if isDelimitedOrBlockContainer(dst.Parent, r) {
					if mapped := ms.Dst()[dst.Parent]; mapped != nil && !mapped.Contains(src) {
						return 20
					}
				}
				if isDelimitedOrBlockContainer(src.Parent, r) {
					if mapped := ms.Src()[src.Parent]; mapped != nil && !mapped.Contains(dst) {
						return 20
					}
				}
			}
		}
		// When expressions stay inside the same statement without jumping containers,
		// measure line drift relative to the statement so reordering sibling statements
		// doesn't inflate the move threshold.
		if src != srcStmt && dst != dstStmt && hasStationaryAncestorContainers(srcStmt, dstStmt, ms, r) {
			srcRel := int(src.StartRow) - int(srcStmt.StartRow)
			dstRel := int(dst.StartRow) - int(dstStmt.StartRow)
			stmtLineDist := max(srcRel-dstRel, dstRel-srcRel)
			return 4 + stmtLineDist/5
		}
		// Statements or reorders inside the same statement use mild distance scaling.
		// The floor of 4 lets small expressions like condition calls (S=4) still match.
		return 4 + lineDist/5
	}

	// Moves within 10 lines get mild scaling, but only if the source function
	// wasn't deleted and either both sides are whole statements or both enclosing
	// statements survived (so sub-statement fragments can't be plucked from
	// unmapped statements).
	if lineDist < 10 {
		allowMild := src == srcStmt && dst == dstStmt
		if !allowMild && srcStmt != nil && dstStmt != nil {
			_, srcEvicted := evicted[srcStmt]
			dstMappedSrc := ms.Dst()[dstStmt]
			_, dstEvicted := evicted[dstMappedSrc]
			allowMild = ms.Src()[srcStmt] != nil && !srcEvicted &&
				dstMappedSrc != nil && !dstEvicted
		}
		if allowMild {
			srcDecl := src.EnclosingContainerDeclaration(r)
			if srcDecl != nil && ms.Src()[srcDecl] != nil {
				return 4 + lineDist/5
			}
		}
	}

	// Cross-scope statements: severe distance penalty.
	return 50 + lineDist/10
}

// cohortKey groups moves by source parent and destination container.
type cohortKey struct {
	srcParent    *treesitter.ASTNode
	dstContainer *treesitter.ASTNode
}

// siblingBucketKey groups moves by exact source parent and destination parent blocks.
type siblingBucketKey struct {
	srcParent *treesitter.ASTNode
	dstParent *treesitter.ASTNode
}

// buildCohortProtected marks moves that shouldn't be demoted because they are
// moving alongside an anchor (Pass 1) or form a contiguous run of statements
// moving together (Pass 2).
func buildCohortProtected(es *actions.EditScript, ms *engine.Mapping) map[*treesitter.ASTNode]bool {
	const minCohortSize = 3

	groups := make(map[cohortKey][]*treesitter.ASTNode)
	for _, a := range es.Actions() {
		if a.Type != actions.Move || a.Node == nil || a.Node.Parent == nil {
			continue
		}
		dstNode := cmp.Or(a.DestNode, ms.Src()[a.Node])
		if dstNode == nil {
			continue
		}
		r := rules.Get(a.Node.GetLanguage())

		dstContainer := cmp.Or(dstNode.EnclosingContainerDeclaration(r), dstNode.Parent)
		if dstContainer == nil {
			continue
		}
		key := cohortKey{srcParent: a.Node.Parent, dstContainer: dstContainer}
		groups[key] = append(groups[key], a.Node)
	}

	protected := make(map[*treesitter.ASTNode]bool)
	for _, nodes := range groups {
		if len(nodes) < minCohortSize {
			continue
		}
		// At least one sibling must qualify on its own so unrelated boilerplate
		// doesn't drag the whole block along.
		hasAnchor := slices.ContainsFunc(nodes, func(n *treesitter.ASTNode) bool {
			dst := ms.Src()[n]
			r := rules.Get(n.GetLanguage())
			return moveStructuralScore(n, r, ms) >= requiredMoveThreshold(n, dst, ms, r, nil)
		})
		if !hasAnchor {
			continue
		}
		for _, n := range nodes {
			protected[n] = true
		}
	}

	// Pass 2: Protect runs of statements that move together without a large anchor,
	// such as extracted test setup or procedural helpers.
	const (
		minRunLength       = 4
		minEntropyFloor    = 20
		minCohortMassFloor = 120
		minStatementFloor  = 4
	)

	buckets := make(map[siblingBucketKey][]*treesitter.ASTNode)
	seen := make(map[*treesitter.ASTNode]bool)

	for _, a := range es.Actions() {
		if a.Type != actions.Move || a.Node == nil || a.Node.Parent == nil {
			continue
		}
		if protected[a.Node] || seen[a.Node] {
			continue
		}
		dstNode := cmp.Or(a.DestNode, ms.Src()[a.Node])
		if dstNode == nil || dstNode.Parent == nil {
			continue
		}
		r := rules.Get(a.Node.GetLanguage())
		isStmt := (r != nil && r.IsStatement(a.Node.Type)) || (r == nil && rules.IsStatement(a.Node.Type))
		if !isStmt {
			continue
		}
		seen[a.Node] = true
		key := siblingBucketKey{srcParent: a.Node.Parent, dstParent: dstNode.Parent}
		buckets[key] = append(buckets[key], a.Node)
	}

	for key, nodes := range buckets {
		if len(nodes) < minRunLength {
			continue
		}

		slices.SortFunc(nodes, func(a, b *treesitter.ASTNode) int {
			return cmp.Compare(a.ChildIndex(), b.ChildIndex())
		})

		runStart := 0
		for i := range nodes {
			isEnd := (i == len(nodes)-1) || (nodes[i+1].ChildIndex() != nodes[i].ChildIndex()+1)
			if !isEnd {
				continue
			}

			run := nodes[runStart : i+1]
			runStart = i + 1
			if len(run) < minRunLength {
				continue
			}

			// Destination statements must also be contiguous in the same block.
			dstContiguous := true
			for j := range len(run) - 1 {
				dstJ := ms.Src()[run[j]]
				dstNext := ms.Src()[run[j+1]]
				if dstJ == nil || dstNext == nil || dstJ.Parent != key.dstParent || dstNext.Parent != key.dstParent {
					dstContiguous = false
					break
				}
				if dstNext.ChildIndex() != dstJ.ChildIndex()+1 {
					dstContiguous = false
					break
				}
			}
			if !dstContiguous {
				continue
			}

			uniqueSymbols := make(map[string]struct{})
			collectiveScore := 0
			totalLineDist := 0

			for _, s := range run {
				dst := ms.Src()[s]
				r := rules.Get(s.GetLanguage())
				score := moveStructuralScore(s, r, ms)

				// Exclude control flow jumps and trivial jump bodies from collective mass.
				body := s
				isBlock := (r != nil && r.IsBlock(s.Type)) || (r == nil && rules.IsBlock(s.Type))
				if !isBlock {
					body = findBodyBlock(s, r)
				}
				isBoilerplate := (body != nil && isTrivialJumpBody(body, r)) || isTerminatingStatement(s, r)
				if score >= minStatementFloor && !isBoilerplate {
					collectiveScore += score
				}

				lineDist := max(int(s.StartRow)-int(dst.StartRow), int(dst.StartRow)-int(s.StartRow))
				totalLineDist += lineDist

				for _, d := range s.Descendants() {
					if isPayloadLeaf(d, r) && d.Label != "" {
						uniqueSymbols[d.Label] = struct{}{}
					}
				}
			}

			avgDist := totalLineDist / len(run)
			baseThresh := 50 + avgDist/10
			r0 := rules.Get(run[0].GetLanguage())
			if sameScopeDeclaration(run[0], ms.Src()[run[0]], ms, r0) {
				baseThresh = 4 + avgDist/5
			}
			requiredCollective := max(int(float64(baseThresh)*1.5), minCohortMassFloor)

			if collectiveScore >= requiredCollective && len(uniqueSymbols) >= minEntropyFloor {
				for _, s := range run {
					protected[s] = true
				}
			}
		}
	}

	return protected
}

// isLocalVariableExtraction checks whether an expression was extracted into a
// nearby local variable that replaces it in the original statement.
func isLocalVariableExtraction(src, dst, srcStmt, dstStmt *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || srcStmt == nil || dstStmt == nil || ms == nil || r == nil {
		return false
	}
	srcBlock := srcStmt.Parent
	dstBlock := dstStmt.Parent
	if srcBlock == nil || dstBlock == nil || ms.Src()[srcBlock] != dstBlock {
		return false
	}
	if !sameScopeDeclaration(src, dst, ms, r) {
		return false
	}

	// Skip small expressions and boilerplate (like len(s) or single identifiers) that shouldn't move.
	if moveStructuralScore(src, r, ms) < 6 {
		return false
	}

	// The target statement must be a local variable declaration or assignment.
	if !r.IsLocalVarDeclaration(dstStmt.Type) && !r.IsAssignment(dstStmt.Type) {
		return false
	}

	// The original statement that contained the expression must still exist in the new code.
	dstConsumerStmt := ms.Src()[srcStmt]
	if dstConsumerStmt == nil || dstConsumerStmt.Parent != dstBlock {
		return false
	}

	// The new declaration must appear right before the consumer statement (within two statements).
	idxDecl := dstStmt.ChildIndex()
	idxConsumer := dstConsumerStmt.ChildIndex()
	if idxDecl >= idxConsumer || idxConsumer-idxDecl > 2 {
		return false
	}
	if int(dstConsumerStmt.StartRow) < int(dstStmt.StartRow) || int(dstConsumerStmt.StartRow)-int(dstStmt.EndRow) > 2 {
		return false
	}

	// Collect variable names declared on the left-hand side of the new statement.
	var declaredNames []string
	for _, d := range dstStmt.Descendants() {
		if d.EndByte <= dst.StartByte && (r.IsIdentifier(d.Type) || (len(d.Children) == 0 && d.Label != "")) {
			if !d.IsOpaque && (r.IsKeyword(d.Type, d.Label) || r.IsOperatorLiteral(d.Type) || r.IsPunctuation(d.Type) || r.IsType(d.Type)) {
				continue
			}
			if d.Label != "" {
				declaredNames = append(declaredNames, d.Label)
			}
		}
	}
	if len(declaredNames) == 0 {
		return false
	}

	// Verify that the consumer statement uses one of the newly declared variables.
	matchedVar := slices.ContainsFunc(dstConsumerStmt.Descendants(), func(d *treesitter.ASTNode) bool {
		if (r.IsIdentifier(d.Type) || (len(d.Children) == 0 && d.Label != "")) && slices.Contains(declaredNames, d.Label) {
			_, mapped := ms.Dst()[d]
			return !mapped
		}
		return false
	})
	if !matchedVar {
		return false
	}

	// Only allow the move if this exact expression appears once in both old and new blocks.
	srcCount := 0
	for _, desc := range srcBlock.Descendants() {
		if desc.Type == src.Type && desc.Hash == src.Hash {
			srcCount++
			if srcCount > 1 {
				return false
			}
		}
	}
	if srcCount != 1 {
		return false
	}

	dstCount := 0
	for _, desc := range dstBlock.Descendants() {
		if desc.Type == dst.Type && desc.Hash == dst.Hash {
			dstCount++
			if dstCount > 1 {
				return false
			}
		}
	}
	return dstCount == 1
}

// isDecomposedExpressionMove checks whether src was split across statements while
// leaving some of its clauses behind in the original statement.
func isDecomposedExpressionMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || ms == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(src.GetLanguage()))
	if r == nil {
		return false
	}
	if (!r.IsExpression(src.Type) && !r.IsWrapper(src.Type)) || len(src.Children) == 0 {
		return false
	}

	srcStmt := engine.FindImmediateStatement(src, r)
	dstStmt := engine.FindImmediateStatement(dst, r)
	if srcStmt == nil || dstStmt == nil {
		return false
	}
	mappedSrcStmt := ms.Src()[srcStmt]
	if mappedSrcStmt == nil || mappedSrcStmt == dstStmt {
		return false
	}

	// If any content token stayed in the original statement outside dstStmt, the expression was split.
	isSplitLeaf := func(d *treesitter.ASTNode) bool {
		if !isPayloadLeaf(d, r) {
			return false
		}
		dDst, ok := ms.Src()[d]
		return ok && mappedSrcStmt.Contains(dDst) && !dstStmt.Contains(dDst)
	}
	if idx := src.Index; idx != nil && src.PreSize > 0 {
		return slices.ContainsFunc(idx.Nodes[src.ID+1:src.ID+src.PreSize], isSplitLeaf)
	}
	return slices.ContainsFunc(src.Descendants(), isSplitLeaf)
}
