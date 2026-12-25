package postprocess

import (
	"cmp"
	"slices"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// findContainingStatement returns the statement or declaration that owns n,
// climbing past blocks and case clauses.
func findContainingStatement(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	r = cmp.Or(r, rules.Get(n.GetLanguage()))
	if r != nil {
		for curr := n; curr != nil; curr = curr.Parent {
			if r.IsBlock(curr.Type) || r.IsCaseClause(curr.Type) {
				continue
			}
			if r.IsStatement(curr.Type) || r.IsDeclaration(curr.Type) {
				return curr
			}
		}
		return nil
	}
	for curr := n; curr != nil; curr = curr.Parent {
		if rules.IsBlock(curr.Type) || rules.IsCaseClause(curr.Type) {
			continue
		}
		if rules.IsStatement(curr.Type) || rules.IsDeclaration(curr.Type) {
			return curr
		}
	}
	return nil
}

type subtreePair struct {
	src, dst *treesitter.ASTNode
}

type mappedPayloadSpan struct {
	src, dst *treesitter.ASTNode
}

// isStationaryMove reports whether a move stayed in place, accounting for transparent
// wrappers, expression shifts, and container provenance.
func isStationaryMove(node, dstNode *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, orderCache map[subtreePair][]mappedPayloadSpan) bool {
	if node == nil || dstNode == nil || node.Parent == nil || dstNode.Parent == nil {
		return false
	}
	srcParent := node.Parent
	dstParent := dstNode.Parent

	// If direct parents match, the node moved within the same container (like swapped arguments).
	if ms.Src()[srcParent] == dstParent {
		return false
	}

	if isStationaryExpressionMove(node, dstNode, ms, r, nil) {
		return true
	}

	if isBlockTailSemicolonTransition(node, dstNode, ms, r) {
		return true
	}

	// Can't be stationary if it hopped containers, like when dstParent mapped to an
	// old container that never held this node.
	isMergedSibling := isMergedSiblingContainer(srcParent, dstParent, ms)
	if mappedDstParent := ms.Dst()[dstParent]; mappedDstParent != nil && !mappedDstParent.Contains(node) && !isMergedSibling {
		return false
	}
	if mappedSrcParent := ms.Src()[srcParent]; mappedSrcParent != nil && !mappedSrcParent.Contains(dstNode) {
		return false
	}

	hasPos := (node.EndByte > 0 || node.StartRow > 0 || node.EndRow > 0) &&
		(dstNode.EndByte > 0 || dstNode.StartRow > 0 || dstNode.EndRow > 0)
	if hasPos && node.StartRow == dstNode.StartRow && node.EndRow == dstNode.EndRow &&
		node.StartCol == dstNode.StartCol && node.EndCol == dstNode.EndCol {
		if sameScopeDeclaration(node, dstNode, ms, r) {
			srcStmt := findContainingStatement(node.Parent, r)
			dstStmt := findContainingStatement(dstNode.Parent, r)
			crossStmt := srcStmt != nil && dstStmt != nil &&
				ms.Src()[srcStmt] != dstStmt &&
				!isStatementSlotEquivalent(srcStmt, dstStmt, node, dstNode, ms, r)
			if !crossStmt {
				return true
			}
		}
	}

	sameLine := node.StartRow == dstNode.StartRow
	if !sameLine {
		// When edits earlier in the file cause line drift, check if the
		// node kept its relative position inside its enclosing statement
		// or declaration.
		srcAnchor := engine.FindEnclosingStatement(node, r)
		dstAnchor := engine.FindEnclosingStatement(dstNode, r)
		if srcAnchor == nil || dstAnchor == nil || (ms.Src()[srcAnchor] != dstAnchor && ms.Dst()[dstAnchor] != srcAnchor) {
			srcAnchor = node.EnclosingContainerDeclaration(r)
			dstAnchor = dstNode.EnclosingContainerDeclaration(r)
		}
		if srcAnchor != nil && dstAnchor != nil && (ms.Src()[srcAnchor] == dstAnchor || ms.Dst()[dstAnchor] == srcAnchor) {
			sameLine = (int(node.StartRow) - int(srcAnchor.StartRow)) == (int(dstNode.StartRow) - int(dstAnchor.StartRow))
		}
	}

	if isStationarySpineMove(node, dstNode, ms, r, sameLine, orderCache) {
		return true
	}

	if isStationarySameOperatorChainMove(node, dstNode, ms, r) {
		return true
	}

	// Walk up past transparent wrappers to find the enclosing container.
	srcBase := srcParent
	srcChild := node
	dstBase := dstParent
	dstChild := dstNode

	canUnwrap := func(base, child *treesitter.ASTNode, isDst bool) bool {
		if base == nil || base.Parent == nil {
			return false
		}
		br := rules.Get(base.GetLanguage())
		isCall := (br != nil && br.IsCall(base.Type)) || (br == nil && rules.IsCall(base.Type))
		isArgOrNonFirst := func(n *treesitter.ASTNode) bool {
			f := n.FieldName()
			return f == "arguments" || f == "argument" || (f == "" && n.ChildIndex() != 0)
		}
		if isCall && !sameLine && isArgOrNonFirst(child) {
			return false
		}
		if base.Parent != nil {
			parentIsCall := (br != nil && br.IsCall(base.Parent.Type)) || (br == nil && rules.IsCall(base.Parent.Type))
			if parentIsCall && !sameLine && isArgOrNonFirst(base) {
				return false
			}
		}

		if base.IsWrapper() {
			return true
		}
		hasMapping := ms.Has(base)
		if isDst {
			hasMapping = ms.HasDst(base)
		}
		if !hasMapping && ((br != nil && br.IsBlock(base.Type)) || (br == nil && rules.IsBlock(base.Type))) {
			substantive := 0
			for _, bc := range base.Children {
				isPunct := (br != nil && (br.IsPunctuation(bc.Type) || br.IsOperatorLiteral(bc.Type))) ||
					(br == nil && (rules.IsPunctuation(bc.Type) || rules.IsOperatorLiteral(bc.Type)))
				if !isPunct {
					substantive++
					if substantive > 1 {
						break
					}
				}
			}
			if substantive <= 1 {
				if isDst {
					return ms.Dst()[base.Parent] == srcBase || ms.Dst()[base.Parent] == srcParent
				}
				return ms.Src()[base.Parent] == dstBase || ms.Src()[base.Parent] == dstParent
			}
		}

		isScaffolding := func(n *treesitter.ASTNode) bool {
			if n == nil {
				return false
			}
			if br != nil {
				return br.IsScaffolding(n.Type)
			}
			return rules.IsScaffolding(n.Type)
		}

		if !hasMapping && canUnwrapSubExpression(base) {
			parent := base.Parent
			isFirstChild := base.ChildIndex() == 0
			if !isFirstChild && parent != nil && ((br != nil && br.IsBlock(parent.Type)) || (br == nil && rules.IsBlock(parent.Type))) {
				isFirstChild = isSoleSubstantiveChild(parent, base, br)
			}
			if isDst {
				matches := ms.Dst()[parent] == srcBase || ms.Dst()[parent] == srcParent
				if !matches && isScaffolding(parent) {
					matches = ms.Dst()[parent.Parent] == srcBase || ms.Dst()[parent.Parent] == srcParent
				}
				return isFirstChild || matches
			}
			matches := ms.Src()[parent] == dstBase || ms.Src()[parent] == dstParent
			if !matches && isScaffolding(parent) {
				matches = ms.Src()[parent.Parent] == dstBase || ms.Src()[parent.Parent] == dstParent
			}
			return isFirstChild || matches
		}
		if canUnwrapSubExpression(base) {
			parent := base.Parent
			if isDst {
				matches := ms.Dst()[parent] == srcBase
				if !matches && isScaffolding(parent) {
					matches = ms.Dst()[parent.Parent] == srcBase
				}
				return ms.Dst()[base] != srcBase && matches
			}
			matches := ms.Src()[parent] == dstBase
			if !matches && isScaffolding(parent) {
				matches = ms.Src()[parent.Parent] == dstBase
			}
			return ms.Src()[base] != dstBase && matches
		}
		return false
	}

	type unwrapStep struct {
		base, child *treesitter.ASTNode
	}

	const maxUnwrapDepth = 3

	srcSteps := make([]unwrapStep, 1, maxUnwrapDepth+1)
	srcSteps[0] = unwrapStep{base: srcBase, child: srcChild}
	for canUnwrap(srcBase, srcChild, false) && srcBase.Parent != nil && len(srcSteps) <= maxUnwrapDepth {
		srcChild = srcBase
		srcBase = srcBase.Parent
		srcSteps = append(srcSteps, unwrapStep{base: srcBase, child: srcChild})
	}

	dstSteps := make([]unwrapStep, 1, maxUnwrapDepth+1)
	dstSteps[0] = unwrapStep{base: dstBase, child: dstChild}
	for canUnwrap(dstBase, dstChild, true) && dstBase.Parent != nil && len(dstSteps) <= maxUnwrapDepth {
		dstChild = dstBase
		dstBase = dstBase.Parent
		dstSteps = append(dstSteps, unwrapStep{base: dstBase, child: dstChild})
	}

	// Search unwrap steps in order of total depth (s + d) to find the closest shared
	// container without letting one side nest too deep.
	for totalDepth := 1; totalDepth <= maxUnwrapDepth*2; totalDepth++ {
		for s := 0; s <= totalDepth && s < len(srcSteps); s++ {
			d := totalDepth - s
			if d >= len(dstSteps) {
				continue
			}
			if s > 0 && d > 0 && max(s, d)-min(s, d) > 1 {
				continue
			}
			sStep := srcSteps[s]
			dStep := dstSteps[d]
			if ms.Src()[sStep.base] == dStep.base {
				srcField := sStep.child.FieldName()
				dstField := dStep.child.FieldName()
				if treesitter.IsMutuallyExclusiveField(srcField, dstField) {
					continue
				}
				slotConfirmed := srcField != "" && dstField != "" && srcField == dstField
				isStationaryPos := slotConfirmed ||
					sStep.child.ChildIndex() == dStep.child.ChildIndex() ||
					(sStep.child.ChildIndex() == len(sStep.base.Children)-1 && dStep.child.ChildIndex() == len(dStep.base.Children)-1) ||
					isMonotonicContainerChild(sStep.base, dStep.base, sStep.child, dStep.child, ms)
				if isStationaryPos || (!node.IsOpaque && (node.IsKeyword || (r != nil && r.IsKeyword(node.Type, node.Label))) && sameScopeDeclaration(sStep.base, dStep.base, ms, r)) {
					return true
				}
			}
		}
	}
	return false
}

// normalizeStationaryWrapperMoves drops false-positive Move actions when a wrapper
// (like friend_declaration or template_declaration) is added or removed around code that stayed in place.
func normalizeStationaryWrapperMoves(es *actions.EditScript, ms *engine.Mapping) *actions.EditScript {
	if es == nil || ms == nil {
		return es
	}

	orderCache := make(map[subtreePair][]mappedPayloadSpan)
	result := actions.NewEditScript()
	for _, a := range es.Actions() {
		if a.Type == actions.Move && a.Node != nil {
			dstNode := cmp.Or(a.DestNode, ms.Src()[a.Node])
			if dstNode != nil {
				r := rules.Get(a.Node.GetLanguage())
				if isStationaryMove(a.Node, dstNode, ms, r, orderCache) {
					continue
				}
			}
		}
		result.Add(a)
	}
	return result
}

// isStationaryExpressionMove reports whether a Move between expressions in the
// same statement only regroups operators or parens without reordering the
// underlying operands.
func isStationaryExpressionMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) bool {
	if src == nil || dst == nil || ms == nil || r == nil {
		return false
	}
	if len(src.Children) == 0 && len(dst.Children) == 0 {
		return false
	}
	if !r.IsExpression(src.Type) || !r.IsExpression(dst.Type) {
		return false
	}

	srcStmt := engine.FindEnclosingStatement(src, r)
	dstStmt := engine.FindEnclosingStatement(dst, r)
	isStatStmt := hasStationaryAncestorContainers(srcStmt, dstStmt, ms, r)
	isSlotEq := !isStatStmt && isStatementSlotEquivalent(srcStmt, dstStmt, src, dst, ms, r)
	if !isStatStmt && !isSlotEq {
		return false
	}
	// An expression isn't stationary if it shifted to a different line inside the statement.
	srcRel := int(src.StartRow) - int(srcStmt.StartRow)
	dstRel := int(dst.StartRow) - int(dstStmt.StartRow)
	rowDiff := max(srcRel-dstRel, dstRel-srcRel)
	// Multi-line formatting (like rustfmt splitting arguments) can push an expression
	// down a line or two. As long as it stayed inside the same immediate statement,
	// don't treat it as a move.
	maxAllowedDiff := 0
	if isSlotEq {
		maxAllowedDiff = 2
	} else if isStatStmt && rowDiff > 0 && rowDiff <= 2 {
		srcImm := engine.FindImmediateStatement(src, r)
		dstImm := engine.FindImmediateStatement(dst, r)
		if isStatementStationary(srcImm, dstImm, ms, r) {
			maxAllowedDiff = 2
		}
	}
	if rowDiff > maxAllowedDiff {
		return false
	}

	// FindEnclosingStatement returns the node itself if it sits directly under a block,
	// so check the parents to make sure neither side is a nested block of the statement.
	if engine.FindEnclosingStatement(src.Parent, r) != srcStmt || engine.FindEnclosingStatement(dst.Parent, r) != dstStmt {
		return false
	}

	var mappedSrcLeaves []*treesitter.ASTNode
	hasSurvivingPayloadInDst := false
	var srcLeaves []*treesitter.ASTNode
	if len(src.Children) == 0 {
		srcLeaves = []*treesitter.ASTNode{src}
	} else if src.Index != nil && src.PreSize > 0 {
		srcLeaves = src.Index.Nodes[src.ID+1 : src.ID+src.PreSize]
	} else {
		srcLeaves = src.Descendants()
	}
	for _, d := range srcLeaves {
		if len(d.Children) > 0 {
			continue
		}
		if _, isEv := evicted[d]; isEv {
			continue
		}
		if engine.FindEnclosingStatement(d, r) != srcStmt {
			continue
		}
		if dDst, ok := ms.Src()[d]; ok {
			if (!dstStmt.Contains(dDst) && dstStmt != dDst) || engine.FindEnclosingStatement(dDst, r) != dstStmt {
				return false
			}
			if isPayloadLeaf(d, r) {
				if dst == dDst || dst.Contains(dDst) {
					hasSurvivingPayloadInDst = true
				}
				mappedSrcLeaves = append(mappedSrcLeaves, d)
			}
		}
	}
	if !hasSurvivingPayloadInDst {
		return false
	}

	var dstLeaves []*treesitter.ASTNode
	if len(dst.Children) == 0 {
		dstLeaves = []*treesitter.ASTNode{dst}
	} else if dst.Index != nil && dst.PreSize > 0 {
		dstLeaves = dst.Index.Nodes[dst.ID+1 : dst.ID+dst.PreSize]
	} else {
		dstLeaves = dst.Descendants()
	}
	for _, dDst := range dstLeaves {
		if len(dDst.Children) > 0 {
			continue
		}
		if engine.FindEnclosingStatement(dDst, r) != dstStmt {
			continue
		}
		if dSrc, ok := ms.Dst()[dDst]; ok {
			if _, isEv := evicted[dSrc]; isEv {
				continue
			}
			if (!srcStmt.Contains(dSrc) && srcStmt != dSrc) || engine.FindEnclosingStatement(dSrc, r) != srcStmt {
				return false
			}
		}
	}

	var allMappedStmtLeaves []*treesitter.ASTNode
	var collectStmtLeaves func(n *treesitter.ASTNode)
	collectStmtLeaves = func(n *treesitter.ASTNode) {
		for _, c := range n.Children {
			if len(c.Children) == 0 {
				if _, isEv := evicted[c]; isEv {
					continue
				}
				if !isPayloadLeaf(c, r) {
					continue
				}
				if engine.FindEnclosingStatement(c, r) != srcStmt {
					continue
				}
				if cDst, ok := ms.Src()[c]; ok && (dstStmt.Contains(cDst) || dstStmt == cDst) && engine.FindEnclosingStatement(cDst, r) == dstStmt {
					allMappedStmtLeaves = append(allMappedStmtLeaves, c)
				}
				continue
			}
			if r.IsBlock(c.Type) || r.IsCaseClause(c.Type) || engine.FindEnclosingStatement(c, r) != srcStmt {
				continue
			}
			collectStmtLeaves(c)
		}
	}
	collectStmtLeaves(srcStmt)

	// Bail if any operand crossed over another operand in the statement.
	for _, d := range mappedSrcLeaves {
		dDst := ms.Src()[d]
		for _, o := range allMappedStmtLeaves {
			if o == d {
				continue
			}
			oDst := ms.Src()[o]
			if d.StartByte < o.StartByte && dDst.StartByte > oDst.StartByte {
				return false
			}
			if d.StartByte > o.StartByte && dDst.StartByte < oDst.StartByte {
				return false
			}
		}
	}

	return true
}

// hasStationaryAncestorContainers reports whether srcStmt and dstStmt are mapped to each other
// and stay inside the same enclosing containers up to their declaration.
func hasStationaryAncestorContainers(srcStmt, dstStmt *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if srcStmt == nil || dstStmt == nil || ms == nil || ms.Src()[srcStmt] != dstStmt {
		return false
	}
	if !sameScopeDeclaration(srcStmt, dstStmt, ms, r) {
		return false
	}
	srcDecl := srcStmt.EnclosingContainerDeclaration(r)
	curSrc, curDst := srcStmt, dstStmt
	for curSrc != nil && curDst != nil && curSrc != srcDecl {
		srcParent := curSrc.Parent
		dstParent := curDst.Parent
		if srcParent == nil && dstParent == nil {
			break
		}
		if srcParent == nil || dstParent == nil || ms.Src()[srcParent] != dstParent {
			return false
		}
		curSrc = srcParent
		curDst = dstParent
	}
	return true
}

// isStatementStationary reports whether a matched statement stayed in place
// structurally within its enclosing scope (ignoring line drift from edits above it).
func isStatementStationary(srcStmt, dstStmt *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if !hasStationaryAncestorContainers(srcStmt, dstStmt, ms, r) {
		return false
	}
	srcDecl := srcStmt.EnclosingContainerDeclaration(r)
	curSrc, curDst := srcStmt, dstStmt
	for curSrc != nil && curDst != nil && curSrc != srcDecl {
		srcParent := curSrc.Parent
		dstParent := curDst.Parent
		if srcParent == nil || dstParent == nil {
			break
		}
		for _, sib := range srcParent.Children {
			if sib == curSrc {
				continue
			}
			if sibDst := ms.Get(sib); sibDst != nil && sibDst.Parent == dstParent {
				if (curSrc.StartByte < sib.StartByte) != (curDst.StartByte < sibDst.StartByte) {
					return false
				}
			}
		}
		curSrc = srcParent
		curDst = dstParent
	}
	return true
}

// isStatementSlotEquivalent reports whether srcStmt and dstStmt occupy equivalent
// execution slots within the same mapped container (such as an expression_statement
// evolving in-place into a variable assignment, or vice versa) without moving.
func isStatementSlotEquivalent(srcStmt, dstStmt, src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if srcStmt == nil || dstStmt == nil || ms == nil || r == nil {
		return false
	}
	srcParent := srcStmt.Parent
	dstParent := dstStmt.Parent
	if srcParent == nil || dstParent == nil || ms.Src()[srcParent] != dstParent {
		return false
	}
	if !sameScopeDeclaration(srcStmt, dstStmt, ms, r) {
		return false
	}

	// If either statement is already mapped elsewhere, they're not evolving in place.
	if mappedDst, ok := ms.Src()[srcStmt]; ok && mappedDst != dstStmt {
		return false
	}
	if mappedSrc, ok := ms.Dst()[dstStmt]; ok && mappedSrc != srcStmt {
		return false
	}

	srcIsExprStmt := r.IsExpressionStatement(srcStmt.Type)
	dstIsExprStmt := r.IsExpressionStatement(dstStmt.Type)
	srcIsAssignOrDecl := r.IsLocalVarDeclaration(srcStmt.Type) || r.IsAssignment(srcStmt.Type)
	dstIsAssignOrDecl := r.IsLocalVarDeclaration(dstStmt.Type) || r.IsAssignment(dstStmt.Type)

	if (!srcIsExprStmt || !dstIsAssignOrDecl) && (!dstIsExprStmt || !srcIsAssignOrDecl) {
		return false
	}

	var exprStmt, assignStmt *treesitter.ASTNode
	var exprNode, assignNode *treesitter.ASTNode
	if srcIsExprStmt && dstIsAssignOrDecl {
		exprStmt, exprNode = srcStmt, src
		assignStmt, assignNode = dstStmt, dst
	} else {
		exprStmt, exprNode = dstStmt, dst
		assignStmt, assignNode = srcStmt, src
	}

	primaryExpr := primaryStatementExpression(exprStmt, r)
	primaryAssign := primaryAssignedExpression(assignStmt, r)
	if primaryExpr == nil || primaryAssign == nil {
		return false
	}
	if primaryExpr != exprNode || primaryAssign != assignNode {
		return false
	}

	for _, sib := range srcParent.Children {
		if sib == srcStmt {
			continue
		}
		if sibDst, ok := ms.Src()[sib]; ok && sibDst.Parent == dstParent {
			if (srcStmt.StartByte < sib.StartByte) != (dstStmt.StartByte < sibDst.StartByte) {
				return false
			}
		}
	}
	return true
}

// primaryStatementExpression resolves the single evaluated expression of an
// expression statement, unwrapping single-child wrappers.
func primaryStatementExpression(stmt *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if stmt == nil || r == nil || !r.IsExpressionStatement(stmt.Type) {
		return nil
	}
	var exprCandidates []*treesitter.ASTNode
	for _, child := range stmt.Children {
		if child == nil || r.IsPunctuation(child.Type) || r.IsIgnored(child.Type, child.Label) {
			continue
		}
		exprCandidates = append(exprCandidates, child)
	}
	if len(exprCandidates) != 1 {
		return nil
	}
	return unwrapSingleChildWrapper(exprCandidates[0], r)
}

// Across tree-sitter grammars, the RHS value usually sits on the "value" or "right" field.
func primaryAssignedExpression(stmt *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	rhs := assignedValueNodes(stmt, r)
	if len(rhs) != 1 {
		return nil
	}
	return unwrapSingleChildWrapper(rhs[0], r)
}

func assignedValueNodes(stmt *treesitter.ASTNode, r *rules.Rules) []*treesitter.ASTNode {
	if stmt == nil || r == nil {
		return nil
	}
	var reflectedRHS []*treesitter.ASTNode
	for _, child := range stmt.Children {
		if r.IsAssignedValueField(child.FieldName()) {
			reflectedRHS = append(reflectedRHS, child)
		}
		if r.IsDeclarator(child.Type) || r.IsLocalVarDeclaration(child.Type) || r.IsAssignment(child.Type) {
			for _, gc := range child.Children {
				if r.IsAssignedValueField(gc.FieldName()) {
					reflectedRHS = append(reflectedRHS, gc)
				}
			}
		}
	}
	if len(reflectedRHS) > 0 {
		return reflectedRHS
	}

	assignContext := findAssignmentOperatorContext(stmt, r)
	if assignContext == nil {
		return nil
	}
	opIdx := slices.IndexFunc(assignContext.Children, func(child *treesitter.ASTNode) bool {
		return r.IsOperatorLiteral(child.Type) || r.IsTrailingSeparator(child.Type)
	})
	if opIdx == -1 {
		return nil
	}
	var rhsCandidates []*treesitter.ASTNode
	for _, child := range assignContext.Children[opIdx+1:] {
		if child == nil || r.IsPunctuation(child.Type) || r.IsIgnored(child.Type, child.Label) {
			continue
		}
		rhsCandidates = append(rhsCandidates, child)
	}
	return rhsCandidates
}

// findAssignmentOperatorContext finds the AST node directly containing the assignment operator
// (either stmt itself, or a declarator child).
func findAssignmentOperatorContext(stmt *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	for _, child := range stmt.Children {
		if r.IsOperatorLiteral(child.Type) || r.IsTrailingSeparator(child.Type) {
			return stmt
		}
	}
	for _, child := range stmt.Children {
		for _, grandChild := range child.Children {
			if r.IsOperatorLiteral(grandChild.Type) || r.IsTrailingSeparator(grandChild.Type) {
				return child
			}
		}
	}
	return nil
}

// unwrapSingleChildWrapper unwraps wrapper nodes (such as expression lists or parenthesized
// expressions) as long as they hold exactly one meaningful non-punctuation child.
func unwrapSingleChildWrapper(node *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	curr := node
	for curr != nil && r.IsWrapper(curr.Type) {
		var meaningful []*treesitter.ASTNode
		for _, child := range curr.Children {
			if child != nil && !r.IsPunctuation(child.Type) && !r.IsIgnored(child.Type, child.Label) {
				meaningful = append(meaningful, child)
			}
		}
		if len(meaningful) == 1 {
			curr = meaningful[0]
		} else {
			break
		}
	}
	return curr
}

// areChainedStatements reports whether base and parent belong to the same
// statement chain (like an if-else-if ladder).
func areChainedStatements(base, parent *treesitter.ASTNode, r *rules.Rules) bool {
	if base == nil || parent == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(base.GetLanguage()))
	isStmt := (r != nil && (r.IsStatement(base.Type) || r.IsClause(base.Type))) || (r == nil && rules.IsStatement(base.Type))
	if !isStmt {
		return false
	}
	// A chained statement in an if-else ladder must be in an alternative/clause slot,
	// never directly nested inside a construct's body block.
	if base.Parent != nil && r != nil && r.IsBlock(base.Parent.Type) {
		return false
	}
	effectiveParent := parent
	if effectiveParent.Parent != nil && ((r != nil && (r.IsClause(effectiveParent.Type) || r.IsScaffolding(effectiveParent.Type))) || (r == nil && rules.IsScaffolding(effectiveParent.Type))) {
		effectiveParent = effectiveParent.Parent
	}
	if r != nil {
		if r.AreTypesEquivalent(base.Type, effectiveParent.Type) {
			// In Go and similar grammars without an else_clause wrapper, the chained
			// if_statement must sit in the alternative position (after the condition and body).
			if base.Parent == effectiveParent {
				if f := base.FieldName(); f != "" {
					return f == "alternative"
				}
				if base.ChildIndex() <= 2 {
					return false
				}
			}
			return true
		}
		if r.IsClause(base.Type) && (r.IsStatement(effectiveParent.Type) || r.AreTypesEquivalent(base.Parent.Type, effectiveParent.Type)) {
			return true
		}
		return false
	}
	return base.Type == effectiveParent.Type
}

// canUnwrapSubExpression reports whether n is a lightweight wrapper (like parens
// or an if-else chain) that code can stay stationary across.
func canUnwrapSubExpression(n *treesitter.ASTNode) bool {
	if n == nil || n.Parent == nil {
		return false
	}
	r := rules.Get(n.GetLanguage())
	if r != nil {
		if r.IsPair(n.Type) || r.IsUnordered(n.Type) || r.IsBlock(n.Type) {
			return false
		}
		if r.IsDeclaration(n.Type) && !r.IsWrapper(n.Type) {
			return false
		}
		if r.IsStatement(n.Type) && !r.IsWrapper(n.Type) && !r.IsExpressionStatement(n.Type) {
			isExprContext := r.IsExpression(n.Type) && !r.IsBlock(n.Parent.Type) && !r.IsCaseClause(n.Parent.Type)
			if !isExprContext && !areChainedStatements(n, n.Parent, r) {
				return false
			}
		}
	} else {
		if rules.IsBlock(n.Type) {
			return false
		}
		if rules.IsStatement(n.Type) && !rules.IsExpressionStatement(n.Type) {
			isExprContext := rules.IsExpression(n.Type) && !rules.IsBlock(n.Parent.Type) && !rules.IsCaseClause(n.Parent.Type)
			if !isExprContext && !areChainedStatements(n, n.Parent, nil) {
				return false
			}
		}
	}
	return true
}

// isSoleSubstantiveChild reports whether target is the only non-punctuation, non-keyword child of parent.
func isSoleSubstantiveChild(parent, target *treesitter.ASTNode, r *rules.Rules) bool {
	if parent == nil || target == nil {
		return false
	}
	substantive := 0
	var sole *treesitter.ASTNode
	for _, c := range parent.Children {
		isPunct := (r != nil && (r.IsPunctuation(c.Type) || r.IsOperatorLiteral(c.Type))) ||
			(r == nil && (rules.IsPunctuation(c.Type) || rules.IsOperatorLiteral(c.Type)))
		if !isPunct && !c.IsKeyword {
			substantive++
			if substantive > 1 {
				return false
			}
			sole = c
		}
	}
	return substantive == 1 && sole == target
}

// normalizeWrapperDelimiterChanges emits non-subtree Insert or Delete actions when a mapped
// wrapper container (such as argument_list) gains or loses outer delimiter punctuation
// (such as optional parentheses in Ruby) around surviving mapped children.
func normalizeWrapperDelimiterChanges(es *actions.EditScript, ms *engine.Mapping) *actions.EditScript {
	if es == nil || ms == nil {
		return es
	}

	hasAction := make(map[*treesitter.ASTNode]bool)
	for _, a := range es.Actions() {
		if a.Node != nil {
			hasAction[a.Node] = true
		}
	}

	result := actions.NewEditScript()
	for _, a := range es.Actions() {
		result.Add(a)
	}

	for _, p := range ms.Pairs {
		srcNode, dstNode := p.Src, p.Dst
		if srcNode == nil || dstNode == nil {
			continue
		}
		if hasAction[srcNode] || hasAction[dstNode] {
			continue
		}
		r := rules.Get(srcNode.GetLanguage())
		if r == nil || !r.IsWrapper(srcNode.Type) || !r.IsWrapper(dstNode.Type) {
			continue
		}
		if len(srcNode.Children) == 0 || len(dstNode.Children) == 0 {
			continue
		}

		srcHasDelims := srcNode.StartByte < srcNode.Children[0].StartByte || srcNode.EndByte > srcNode.Children[len(srcNode.Children)-1].EndByte
		dstHasDelims := dstNode.StartByte < dstNode.Children[0].StartByte || dstNode.EndByte > dstNode.Children[len(dstNode.Children)-1].EndByte

		if !srcHasDelims && dstHasDelims {
			result.Add(actions.Action{
				Type:     actions.Insert,
				Node:     dstNode,
				Parent:   dstNode.Parent,
				Position: dstNode.ChildIndex(),
				Subtree:  false,
			})
		} else if srcHasDelims && !dstHasDelims {
			result.Add(actions.Action{
				Type:    actions.Delete,
				Node:    srcNode,
				Parent:  srcNode.Parent,
				Subtree: false,
			})
		}
	}

	return result
}

// sameScopeDeclaration reports whether src and dst reside within corresponding
// (mapped) enclosing container declarations (functions, methods, classes, structs).
func sameScopeDeclaration(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || ms == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(src.GetLanguage()))
	if r == nil {
		return false
	}
	srcDecl := src.EnclosingContainerDeclaration(r)
	dstDecl := dst.EnclosingContainerDeclaration(r)
	if srcDecl == nil && dstDecl == nil {
		return true
	}
	if srcDecl == nil || dstDecl == nil {
		return false
	}
	if ms.Src()[srcDecl] == dstDecl {
		return true
	}
	if r.IsClosure(dstDecl.Type) {
		p := dstDecl.EnclosingContainerDeclaration(r)
		for p != nil && r.IsClosure(p.Type) {
			p = p.EnclosingContainerDeclaration(r)
		}
		return p != nil && ms.Src()[srcDecl] == p
	}
	if r.IsClosure(srcDecl.Type) {
		p := srcDecl.EnclosingContainerDeclaration(r)
		for p != nil && r.IsClosure(p.Type) {
			p = p.EnclosingContainerDeclaration(r)
		}
		return p != nil && ms.Src()[p] == dstDecl
	}
	return false
}

// chainNodeOperator returns the operator text for a binary or leading-operator
// chain node. It requires an operator literal child so punctuation-heavy
// containers don't get treated as operator chains.
func chainNodeOperator(n *treesitter.ASTNode, r *rules.Rules) string {
	if n == nil || r == nil {
		return ""
	}
	if r.IsBlock(n.Type) || r.IsDelimitedContainer(n.Type) || r.IsPair(n.Type) ||
		r.IsUnordered(n.Type) || r.IsDeclaration(n.Type) || r.IsStatement(n.Type) {
		return ""
	}
	if len(n.Children) != 2 && len(n.Children) != 3 {
		return ""
	}
	for _, c := range n.Children {
		if r.IsOperatorLiteral(c.Type) && c.Label != "" {
			return c.Label
		}
	}
	return ""
}

func collectChainOperands(n *treesitter.ASTNode, chainType, op string, r *rules.Rules, out *[]*treesitter.ASTNode) {
	if n == nil {
		return
	}
	if n.Type == chainType && chainNodeOperator(n, r) == op {
		for _, c := range n.Children {
			if r.IsOperatorLiteral(c.Type) && c.Label == op {
				continue
			}
			collectChainOperands(c, chainType, op, r, out)
		}
		return
	}
	*out = append(*out, n)
}

// isStationarySameOperatorChainMove reports whether src and dst kept their
// relative operand order inside a mapped same-type, same-operator chain (like a
// union type, intersection type, or_pattern, or binary expression gaining or
// losing a leading operator or extra members). When an operand shifts across a
// binary split (changing its local child index), it must keep its top-level
// child slot under the mapped chain anchor and preserve order against at least
// one other surviving operand.
func isStationarySameOperatorChainMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || src.Parent == nil || dst.Parent == nil || ms == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(src.GetLanguage()))
	if r == nil || r.IsOperatorLiteral(src.Type) || r.IsOperatorLiteral(dst.Type) {
		return false
	}
	sameLocalSlot := src.ChildIndex() == dst.ChildIndex()
	anchorSrc, anchorDst := findNearestCommonMappedAncestor(src, dst, ms, r)
	if anchorSrc == nil || anchorDst == nil || anchorSrc.Type != anchorDst.Type {
		return false
	}
	if src.Parent == anchorSrc && dst.Parent == anchorDst {
		return false
	}
	chainType := anchorSrc.Type
	op := chainNodeOperator(anchorSrc, r)
	if op == "" || chainNodeOperator(anchorDst, r) != op {
		return false
	}

	srcTop := src
	for curr := src.Parent; curr != nil && curr != anchorSrc; curr = curr.Parent {
		if curr.Type != chainType || chainNodeOperator(curr, r) != op {
			return false
		}
		if mapped := ms.Src()[curr]; mapped != nil && !mapped.Contains(dst) {
			return false
		}
		srcTop = curr
	}
	dstTop := dst
	for curr := dst.Parent; curr != nil && curr != anchorDst; curr = curr.Parent {
		if curr.Type != chainType || chainNodeOperator(curr, r) != op {
			return false
		}
		if mapped := ms.Dst()[curr]; mapped != nil && !mapped.Contains(src) {
			return false
		}
		dstTop = curr
	}
	if !sameLocalSlot && srcTop.ChildIndex() != dstTop.ChildIndex() {
		return false
	}

	var srcOps []*treesitter.ASTNode
	collectChainOperands(anchorSrc, chainType, op, r, &srcOps)
	checkedSurviving := 0
	for _, other := range srcOps {
		if other == src || src.Contains(other) || other.Contains(src) {
			continue
		}
		if otherDst := ms.Src()[other]; otherDst != nil && anchorDst.Contains(otherDst) {
			if (other.StartByte < src.StartByte) != (otherDst.StartByte < dst.StartByte) {
				return false
			}
			checkedSurviving++
			continue
		}
		var descendants []*treesitter.ASTNode
		if other.Index != nil && other.PreSize > 0 {
			descendants = other.Index.Nodes[other.ID+1 : other.ID+other.PreSize]
		} else {
			descendants = other.Descendants()
		}
		for _, d := range descendants {
			if dDst := ms.Src()[d]; dDst != nil && anchorDst.Contains(dDst) {
				if (d.StartByte < src.StartByte) != (dDst.StartByte < dst.StartByte) {
					return false
				}
				checkedSurviving++
			}
		}
	}
	if !sameLocalSlot && checkedSurviving == 0 {
		return false
	}
	return true
}

// isMonotonicContainerChild checks if the child keeps its relative position
// among surviving siblings in the matched container.
func isMonotonicContainerChild(srcBase, dstBase, srcChild, dstChild *treesitter.ASTNode, ms *engine.Mapping) bool {
	if srcBase == nil || dstBase == nil || srcChild == nil || dstChild == nil || ms == nil {
		return false
	}

	findEnclosingChild := func(parent, node *treesitter.ASTNode) *treesitter.ASTNode {
		curr := node
		for curr != nil && curr.Parent != parent {
			curr = curr.Parent
		}
		return curr
	}

	findMappedSibling := func(base, sib *treesitter.ASTNode, mapping map[*treesitter.ASTNode]*treesitter.ASTNode) *treesitter.ASTNode {
		if target := mapping[sib]; target != nil && base.Contains(target) {
			return findEnclosingChild(base, target)
		}
		for _, d := range sib.Descendants() {
			if target := mapping[d]; target != nil && base.Contains(target) {
				if c := findEnclosingChild(base, target); c != nil {
					return c
				}
			}
		}
		return nil
	}

	checkedSiblings := 0
	checkOrder := func(baseA, baseB, childA, childB *treesitter.ASTNode, mapping map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		idxA := childA.ChildIndex()
		idxB := childB.ChildIndex()
		for _, sibA := range baseA.Children {
			if sibA == childA {
				continue
			}
			sibB := findMappedSibling(baseB, sibA, mapping)
			if sibB == nil || sibB == childB {
				continue
			}
			if (sibA.ChildIndex() < idxA) != (sibB.ChildIndex() < idxB) {
				return false
			}
			checkedSiblings++
		}
		return true
	}

	if !checkOrder(srcBase, dstBase, srcChild, dstChild, ms.Src()) ||
		!checkOrder(dstBase, srcBase, dstChild, srcChild, ms.Dst()) {
		return false
	}
	return checkedSiblings > 0
}

// isBlockTailSemicolonTransition reports whether a move between src and dst is
// a transition between a block tail expression (directly under a block without a semicolon)
// and an expression_statement (under the same mapped block with a semicolon).
func isBlockTailSemicolonTransition(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || src.Parent == nil || dst.Parent == nil || ms == nil || r == nil {
		return false
	}
	// Direction 1: semicolon added (src in block -> dst in expression_statement in block)
	if r.IsBlock(src.Parent.Type) && r.IsExpressionStatement(dst.Parent.Type) &&
		dst.Parent.Parent != nil && r.IsBlock(dst.Parent.Parent.Type) &&
		ms.Src()[src.Parent] == dst.Parent.Parent {
		return isSoleSubstantiveChild(dst.Parent, dst, r)
	}
	// Direction 2: semicolon removed (src in expression_statement in block -> dst in block)
	if r.IsExpressionStatement(src.Parent.Type) && src.Parent.Parent != nil &&
		r.IsBlock(src.Parent.Parent.Type) && r.IsBlock(dst.Parent.Type) &&
		ms.Src()[src.Parent.Parent] == dst.Parent {
		return isSoleSubstantiveChild(src.Parent, src, r)
	}
	return false
}

// findNearestCommonMappedAncestor finds the lowest mapped ancestor pair (srcA, dstA)
// such that ms.Src()[srcA] == dstA, bounded by the enclosing container declaration.
func findNearestCommonMappedAncestor(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) (*treesitter.ASTNode, *treesitter.ASTNode) {
	if src == nil || dst == nil || ms == nil {
		return nil, nil
	}
	if !sameScopeDeclaration(src, dst, ms, r) {
		return nil, nil
	}
	r = cmp.Or(r, rules.Get(src.GetLanguage()))
	enclosingScopeBound := func(n *treesitter.ASTNode, isDst bool) *treesitter.ASTNode {
		p := n.EnclosingContainerDeclaration(r)
		for p != nil && r != nil && r.IsClosure(p.Type) {
			mapped := ms.Has(p)
			if isDst {
				mapped = ms.HasDst(p)
			}
			if mapped {
				break
			}
			p = p.EnclosingContainerDeclaration(r)
		}
		return p
	}
	srcDecl := enclosingScopeBound(src, false)
	dstDecl := enclosingScopeBound(dst, true)

	var srcMappedAncestorsBuf [16]*treesitter.ASTNode
	srcMappedAncestors := srcMappedAncestorsBuf[:0]
	for curr := src.Parent; curr != nil; curr = curr.Parent {
		if ms.Has(curr) {
			srcMappedAncestors = append(srcMappedAncestors, curr)
		}
		if curr == srcDecl {
			break
		}
	}

	for curr := dst.Parent; curr != nil; curr = curr.Parent {
		if srcMatch := ms.Dst()[curr]; srcMatch != nil && slices.Contains(srcMappedAncestors, srcMatch) {
			return srcMatch, curr
		}
		if curr == dstDecl {
			break
		}
	}
	return nil, nil
}

// isStationarySpineMove checks whether src and dst connect to a shared mapped ancestor
// through wrappers or chained calls, without jumping across sibling branches.
func isStationarySpineMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, sameLine bool, orderCache map[subtreePair][]mappedPayloadSpan) bool {
	if src == nil || dst == nil || ms == nil || src.Parent == nil || dst.Parent == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(src.GetLanguage()))
	anchorSrc, anchorDst := findNearestCommonMappedAncestor(src, dst, ms, r)
	if anchorSrc == nil || anchorDst == nil {
		return false
	}

	// If either parent mapped to a completely different container, this isn't stationary.
	isMergedSibling := isMergedSiblingContainer(src.Parent, dst.Parent, ms)
	if mappedDstParent := ms.Dst()[dst.Parent]; mappedDstParent != nil && !mappedDstParent.Contains(src) && mappedDstParent != anchorSrc && !isMergedSibling {
		return false
	}
	if mappedSrcParent := ms.Src()[src.Parent]; mappedSrcParent != nil && !mappedSrcParent.Contains(dst) && mappedSrcParent != anchorDst {
		return false
	}

	srcSpine := []*treesitter.ASTNode{src}
	for curr := src.Parent; curr != nil && curr != anchorSrc; curr = curr.Parent {
		srcSpine = append(srcSpine, curr)
	}
	dstSpine := []*treesitter.ASTNode{dst}
	for curr := dst.Parent; curr != nil && curr != anchorDst; curr = curr.Parent {
		dstSpine = append(dstSpine, curr)
	}

	srcHops := len(srcSpine) - 1
	dstHops := len(dstSpine) - 1
	hasDynamicChain := hasSpineControlChain(srcSpine, anchorSrc, r) ||
		hasSpineControlChain(dstSpine, anchorDst, r) ||
		hasSpineReceiverChain(srcSpine, r) ||
		hasSpineReceiverChain(dstSpine, r)
	if !hasDynamicChain {
		if srcHops > 3 || dstHops > 3 || max(srcHops, dstHops)-min(srcHops, dstHops) > 1 {
			return false
		}
	}

	for i := 1; i < len(srcSpine); i++ {
		intermediate := srcSpine[i]
		child := srcSpine[i-1]
		if !isAdmissibleSpineNode(intermediate, child, anchorSrc, anchorDst, false, sameLine, ms, r) {
			return false
		}
	}
	for i := 1; i < len(dstSpine); i++ {
		intermediate := dstSpine[i]
		child := dstSpine[i-1]
		if !isAdmissibleSpineNode(intermediate, child, anchorDst, anchorSrc, true, sameLine, ms, r) {
			return false
		}
	}

	childInAnchorSrc := srcSpine[len(srcSpine)-1]
	childInAnchorDst := dstSpine[len(dstSpine)-1]

	srcField := childInAnchorSrc.FieldName()
	dstField := childInAnchorDst.FieldName()

	if treesitter.IsMutuallyExclusiveField(srcField, dstField) {
		return false
	}

	slotConfirmed := srcField != "" && dstField != "" && srcField == dstField

	isStationaryPos := slotConfirmed ||
		childInAnchorSrc.ChildIndex() == childInAnchorDst.ChildIndex() ||
		(childInAnchorSrc.ChildIndex() == len(anchorSrc.Children)-1 && childInAnchorDst.ChildIndex() == len(anchorDst.Children)-1) ||
		isMonotonicContainerChild(anchorSrc, anchorDst, childInAnchorSrc, childInAnchorDst, ms)

	if isStationaryPos {
		return preservesMappedOrderInSubtree(src, dst, childInAnchorSrc, childInAnchorDst, ms, r, orderCache)
	}

	if !src.IsOpaque && (src.IsKeyword || (r != nil && r.IsKeyword(src.Type, src.Label))) && sameScopeDeclaration(anchorSrc, anchorDst, ms, r) {
		return true
	}

	return false
}

// preservesMappedOrderInSubtree reports whether (src, dst) kept its left-to-right
// order relative to other surviving mapped nodes inside srcSubtree and dstSubtree.
func preservesMappedOrderInSubtree(src, dst, srcSubtree, dstSubtree *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, orderCache map[subtreePair][]mappedPayloadSpan) bool {
	if src == nil || dst == nil || srcSubtree == nil || dstSubtree == nil || ms == nil {
		return true
	}
	if srcSubtree == src && dstSubtree == dst {
		return true
	}
	key := subtreePair{src: srcSubtree, dst: dstSubtree}
	mapped, ok := orderCache[key]
	if !ok {
		r = cmp.Or(r, rules.Get(src.GetLanguage()))
		var descendants []*treesitter.ASTNode
		if srcSubtree.Index != nil && srcSubtree.PreSize > 0 {
			descendants = srcSubtree.Index.Nodes[srcSubtree.ID+1 : srcSubtree.ID+srcSubtree.PreSize]
		} else {
			descendants = srcSubtree.Descendants()
		}
		for _, o := range descendants {
			oDst, exists := ms.Src()[o]
			if !exists || (oDst != dstSubtree && !dstSubtree.Contains(oDst)) {
				continue
			}
			if len(o.Children) == 0 {
				if !isPayloadLeaf(o, r) {
					continue
				}
			} else if r != nil && (r.IsPunctuation(o.Type) || r.IsOperatorLiteral(o.Type) || r.IsComment(o.Type)) {
				continue
			}
			mapped = append(mapped, mappedPayloadSpan{src: o, dst: oDst})
		}
		if orderCache != nil {
			orderCache[key] = mapped
		}
	}
	for _, m := range mapped {
		if m.src == src || src.Contains(m.src) || m.src.Contains(src) {
			continue
		}
		if m.dst == dst || dst.Contains(m.dst) || m.dst.Contains(dst) {
			continue
		}
		if (src.StartByte < m.src.StartByte) != (dst.StartByte < m.dst.StartByte) {
			return false
		}
	}
	return true
}

// hasSpineControlChain checks whether any intermediate step on the spine is an if-else chain or clause.
func hasSpineControlChain(spine []*treesitter.ASTNode, anchor *treesitter.ASTNode, r *rules.Rules) bool {
	for i := 1; i < len(spine); i++ {
		n := spine[i]
		if r != nil && (r.IsClause(n.Type) || areChainedStatements(n, anchor, r)) {
			return true
		}
	}
	return false
}

// isMergedSiblingContainer reports whether dstParent and srcParent belong to
// sibling conditionals that were folded into a single consolidated construct.
// When an adjacent sibling was folded into this construct, its statements
// are not considered to have moved across containers.
func isMergedSiblingContainer(srcParent, dstParent *treesitter.ASTNode, ms *engine.Mapping) bool {
	if srcParent == nil || dstParent == nil || dstParent.Parent == nil {
		return false
	}
	if ms.Src()[srcParent] != nil {
		return false
	}
	mappedDstParent := ms.Dst()[dstParent]
	if mappedDstParent == nil || mappedDstParent == srcParent {
		return false
	}
	r := rules.Get(srcParent.GetLanguage())
	if r == nil || !r.IsBlock(srcParent.Type) || !r.IsBlock(dstParent.Type) || !r.IsBlock(mappedDstParent.Type) {
		return false
	}
	stmt1 := engine.FindEnclosingStatement(mappedDstParent, r)
	stmt2 := engine.FindEnclosingStatement(srcParent, r)
	dstStmt := engine.FindEnclosingStatement(dstParent, r)
	if stmt1 != nil && stmt2 != nil && dstStmt != nil && stmt1 != stmt2 {
		if ms.Src()[stmt2] != nil {
			return false
		}
		if stmt1.Parent != nil && stmt1.Parent == stmt2.Parent {
			if ms.Src()[stmt1] == dstStmt || ms.Dst()[dstStmt] == stmt1 {
				return true
			}
			c1 := mappedDstParent.Parent
			for c1 != nil && c1 != stmt1.Parent {
				if ms.Src()[c1] == dstParent.Parent || ms.Src()[c1] == dstStmt || ms.Dst()[dstParent.Parent] == c1 {
					return true
				}
				c1 = c1.Parent
			}
		}
	}
	p1 := mappedDstParent.Parent
	p2 := srcParent.Parent
	if p1 == nil || p2 == nil || ms.Src()[p2] != nil || p1.Parent == nil || p1.Parent != p2.Parent {
		return false
	}
	return ms.Src()[p1] == dstParent.Parent || ms.Dst()[dstParent.Parent] == p1
}

// isReceiverOrCalleeEdge checks whether child occupies a callee or receiver edge under parent.
func isReceiverOrCalleeEdge(parent, child *treesitter.ASTNode, r *rules.Rules) bool {
	if child == nil || parent == nil {
		return false
	}
	f := child.FieldName()
	if f != "" {
		if r != nil {
			if r.IsReceiverField(f) || r.IsCalleeField(f) {
				return true
			}
			if r.IsMemberField(f) {
				return false
			}
			return f == "name" && r.IsCall(parent.Type)
		}
		switch f {
		case "function", "object", "value", "operand", "receiver", "table":
			return true
		default:
			return false
		}
	}
	return child.ChildIndex() == 0
}

// hasSpineReceiverChain checks if the chain up to the anchor is just method calls or member accesses on this receiver.
func hasSpineReceiverChain(spine []*treesitter.ASTNode, r *rules.Rules) bool {
	if len(spine) <= 1 {
		return false
	}
	r = cmp.Or(r, rules.Get(spine[0].GetLanguage()))
	for i := 1; i < len(spine); i++ {
		parent := spine[i]
		child := spine[i-1]
		if r != nil {
			if !r.IsCall(parent.Type) && !r.IsExpression(parent.Type) {
				return false
			}
			if r.IsDelimitedContainer(parent.Type) {
				return false
			}
		}
		if !isReceiverOrCalleeEdge(parent, child, r) {
			return false
		}
	}
	return true
}

// isAdmissibleSpineNode checks if we can safely step through an unmapped node between child and anchor.
func isAdmissibleSpineNode(node, child, localAnchor, remoteAnchor *treesitter.ASTNode, isDst bool, sameLine bool, ms *engine.Mapping, r *rules.Rules) bool {
	if node == nil || child == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(node.GetLanguage()))

	// Bail if this node already mapped to something outside our target anchor.
	mapping := ms.Src()
	if isDst {
		mapping = ms.Dst()
	}
	if mapped := mapping[node]; mapped != nil && mapped != remoteAnchor && !remoteAnchor.Contains(mapped) {
		return false
	}

	// Make sure intermediate nodes don't pull in code mapped from outside the anchor.
	if node.Index != nil && node.PreSize > 0 {
		for i := node.ID + 1; i < node.ID+node.PreSize; i++ {
			d := node.Index.Nodes[i]
			if d == child || child.Contains(d) {
				continue
			}
			if mapped := mapping[d]; mapped != nil && !remoteAnchor.Contains(mapped) {
				return false
			}
		}
	} else {
		for _, d := range node.Descendants() {
			if d == child || child.Contains(d) {
				continue
			}
			if mapped := mapping[d]; mapped != nil && !remoteAnchor.Contains(mapped) {
				return false
			}
		}
	}

	if node.IsWrapper() {
		return true
	}

	if r != nil && (r.IsClause(node.Type) || areChainedStatements(node, localAnchor, r) || areChainedStatements(child, node, r)) {
		return true
	}

	if r != nil && r.IsBlock(node.Type) {
		substantive := 0
		for _, bc := range node.Children {
			if !r.IsPunctuation(bc.Type) && !r.IsOperatorLiteral(bc.Type) && !r.IsComment(bc.Type) {
				substantive++
			}
		}
		if substantive <= 1 {
			return true
		}
	}

	if canUnwrapSubExpression(node) {
		return true
	}

	if r != nil && (r.IsCall(node.Type) || r.IsExpression(node.Type)) {
		if r.IsCall(node.Type) {
			if f := child.FieldName(); f != "" {
				if (f == "arguments" || f == "argument") && !sameLine {
					return false
				}
				if r.IsCalleeField(f) || r.IsReceiverField(f) || (f == "name" && r.IsCall(node.Type)) {
					return true
				}
			} else if child.ChildIndex() != 0 && !sameLine {
				return false
			}
		}
		return true
	}

	return false
}
