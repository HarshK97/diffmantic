package postprocess

import (
	"cmp"
	"maps"
	"slices"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// normalizeMovesByStructure demotes Move actions whose structural score is below
// their distance-based threshold into separate Delete + Insert actions, and drops
// the demoted nodes from the mapping to stop spurious updates downstream.
func normalizeMovesByStructure(es *actions.EditScript, ms *engine.Mapping) *actions.EditScript {
	if es == nil || ms == nil {
		return es
	}

	// Pass 1: Find moves to demote and collect nodes to evict from the mapping.
	// We have to do this first because Chawathe emits Update actions before Move,
	// and we need to drop those orphaned updates in Pass 2.
	toDemote := make(map[*treesitter.ASTNode]*treesitter.ASTNode)
	toDrop := make(map[*treesitter.ASTNode]struct{})
	demotedDescendants := make(map[*treesitter.ASTNode]struct{})
	evicted := make(map[*treesitter.ASTNode]struct{})

	explicitMoves := make(map[*treesitter.ASTNode]bool)
	promotedNodes := make(map[*treesitter.ASTNode]bool)
	for _, a := range es.Actions() {
		if a.Type == actions.Move && a.Node != nil {
			explicitMoves[a.Node] = true
			dstNode := cmp.Or(a.DestNode, ms.Src()[a.Node])
			if dstNode != nil {
				r := rules.Get(a.Node.GetLanguage())
				if r != nil {
					if isStationaryExpressionMove(a.Node, dstNode, ms, r, nil) {
						toDrop[a.Node] = struct{}{}
					} else if isTokenNode(a.Node, r) && !isParentConstructMoving(a.Node, ms, r, explicitMoves) {
						// Syntax tokens can't move on their own. If their enclosing statement
						// didn't move, drop the action so they stay as context; otherwise demote to delete+insert.
						srcStmt := engine.FindEnclosingStatement(a.Node, r)
						dstStmt := engine.FindEnclosingStatement(dstNode, r)
						if srcStmt != nil && dstStmt != nil && ms.Src()[srcStmt] == dstStmt && isStatementStationary(srcStmt, dstStmt, ms, r) {
							toDrop[a.Node] = struct{}{}
						} else {
							toDemote[a.Node] = dstNode
							evicted[a.Node] = struct{}{}
						}
					}
				}
			}
		}
	}

	// Protect small sibling moves travelling with a qualified anchor.
	cohortProtected := buildCohortProtected(es, ms)

	const maxDemotionRounds = 3
	for range maxDemotionRounds {
		changed := false
		for _, a := range es.Actions() {
			if a.Type != actions.Move || a.Node == nil {
				continue
			}
			if _, ok := toDrop[a.Node]; ok {
				continue
			}
			if _, ok := demotedDescendants[a.Node]; ok {
				continue
			}
			if _, already := toDemote[a.Node]; already {
				continue
			}
			dstNode := cmp.Or(a.DestNode, ms.Src()[a.Node])
			if dstNode == nil {
				continue
			}
			r := rules.Get(a.Node.GetLanguage())
			if r == nil {
				continue
			}
			// Demote isolated leaf moves jumping across deleted/inserted statements.
			// A lone leaf shouldn't show as a move when its enclosing statement was rewritten.
			if isIsolatedLeafCrossStatementMove(a.Node, dstNode, ms, r) {
				toDemote[a.Node] = dstNode
				evicted[a.Node] = struct{}{}
				changed = true
				continue
			}
			if cohortProtected[a.Node] {
				continue
			}
			if !shouldDemoteMove(a.Node, dstNode, ms, r, evicted) {
				continue
			}
			toDemote[a.Node] = dstNode
			evicted[a.Node] = struct{}{}
			changed = true

			// If a compound expression was split across statements, promote any
			// extracted clauses before evicting descendants so their moves survive.
			if isDecomposedExpressionMove(a.Node, dstNode, ms, r) {
				promoteDecomposedChildMoves(a.Node, dstNode, ms, r, explicitMoves, promotedNodes, es)
			}

			// Children without their own Move only moved as part of a.Node. Evict them
			// first so isSubtreeDemotion doesn't count them as surviving inside dstNode.
			for _, d := range a.Node.Descendants() {
				if dDst, ok := ms.Src()[d]; ok && dstNode.Contains(dDst) {
					if !explicitMoves[d] && !promotedNodes[d] {
						demotedDescendants[d] = struct{}{}
						evicted[d] = struct{}{}
					}
				}
			}

			deleteSubtree, insertSubtree := isSubtreeDemotion(a.Node, dstNode, ms, r, evicted)
			if deleteSubtree && insertSubtree {
				for _, d := range a.Node.Descendants() {
					if dDst, ok := ms.Src()[d]; ok && dstNode.Contains(dDst) {
						demotedDescendants[d] = struct{}{}
						evicted[d] = struct{}{}
					}
				}
			}
		}
		if !changed {
			break
		}
	}

	// Pass 2: Rebuild the edit script: demote flagged moves to delete+insert,
	// and drop any orphaned updates or nested moves inside those subtrees.
	result := actions.NewEditScript()
	var toRemove map[*treesitter.ASTNode]struct{}
	if len(toDemote) > 0 {
		toRemove = make(map[*treesitter.ASTNode]struct{}, len(toDemote)*2)
	}
	for _, a := range es.Actions() {
		if a.Node == nil {
			result.Add(a)
			continue
		}

		switch a.Type {
		case actions.Update:
			// Drop updates on nodes that are getting deleted anyway.
			if _, ok := evicted[a.Node]; ok {
				continue
			}
			result.Add(a)
		case actions.Move:
			if _, ok := toDrop[a.Node]; ok {
				continue
			}
			// Skip nested moves inside an ancestor that's already turned into a subtree delete+insert.
			if _, ok := demotedDescendants[a.Node]; ok {
				continue
			}
			dstNode, shouldDemote := toDemote[a.Node]
			if !shouldDemote {
				result.Add(a)
				continue
			}

			r := rules.Get(a.Node.GetLanguage())
			deleteSubtree, insertSubtree := isSubtreeDemotion(a.Node, dstNode, ms, r, evicted)

			result.Add(actions.Action{
				Type:    actions.Delete,
				Node:    a.Node,
				Parent:  a.Node.Parent,
				Subtree: deleteSubtree,
			})
			result.Add(actions.Action{
				Type:     actions.Insert,
				Node:     dstNode,
				Parent:   dstNode.Parent,
				Position: dstNode.ChildIndex(),
				Subtree:  insertSubtree,
			})
			// Queue evicted children for batch unmapping so later passes don't treat
			// them as matched. If the parent demotion wasn't a full-subtree delete/insert,
			// emit individual actions so they don't get lost from the edit script.
			for _, d := range a.Node.Descendants() {
				dDst, ok := ms.Src()[d]
				if !ok || !dstNode.Contains(dDst) {
					continue
				}
				if _, isEv := evicted[d]; !isEv {
					continue
				}
				if !deleteSubtree {
					result.Add(actions.Action{
						Type:   actions.Delete,
						Node:   d,
						Parent: d.Parent,
					})
				}
				if !insertSubtree {
					result.Add(actions.Action{
						Type:     actions.Insert,
						Node:     dDst,
						Parent:   dDst.Parent,
						Position: dDst.ChildIndex(),
					})
				}
				toRemove[d] = struct{}{}
			}
			toRemove[a.Node] = struct{}{}
		default:
			result.Add(a)
		}
	}

	if len(toRemove) > 0 {
		ms.RemoveSet(toRemove)
	}

	return result
}

// demoteWeakGlueUpdates turns weak one-sided moves around an updated operator or
// punctuation token back into delete+insert when the surviving side is too small to move on its own.
func demoteWeakGlueUpdates(es *actions.EditScript, ms *engine.Mapping) *actions.EditScript {
	if es == nil || ms == nil {
		return es
	}
	activeMoves := make(map[*treesitter.ASTNode]*treesitter.ASTNode)
	hasUpdates := false
	for _, a := range es.Actions() {
		if a.Type == actions.Move && a.Node != nil {
			if dst := cmp.Or(a.DestNode, ms.Src()[a.Node]); dst != nil {
				activeMoves[a.Node] = dst
			}
		} else if a.Type == actions.Update && a.Node != nil {
			hasUpdates = true
		}
	}
	if len(activeMoves) == 0 || !hasUpdates {
		return es
	}

	isInsideActiveMove := func(src, dst *treesitter.ASTNode) bool {
		for curr := src; curr != nil; curr = curr.Parent {
			if dstAnc, ok := activeMoves[curr]; ok {
				if dstAnc == dst || dstAnc.Contains(dst) {
					return true
				}
			}
		}
		return false
	}

	var glueDemoteSrc, demotedOps map[*treesitter.ASTNode]struct{}
	for _, a := range es.Actions() {
		if a.Type != actions.Update || a.Node == nil {
			continue
		}
		dstNode := cmp.Or(a.DestNode, ms.Src()[a.Node])
		if dstNode == nil || !isInsideActiveMove(a.Node, dstNode) {
			continue
		}
		if demoteSrc := weakGlueOperandMoves(a.Node, dstNode, ms, activeMoves); len(demoteSrc) > 0 {
			if glueDemoteSrc == nil {
				glueDemoteSrc = make(map[*treesitter.ASTNode]struct{})
				demotedOps = make(map[*treesitter.ASTNode]struct{})
			}
			maps.Copy(glueDemoteSrc, demoteSrc)
			demotedOps[a.Node] = struct{}{}
		}
	}
	if len(glueDemoteSrc) == 0 {
		return es
	}

	out := demoteWeakGlueMoves(es, ms, glueDemoteSrc, demotedOps)
	ms.RemoveSet(glueDemoteSrc)
	ms.RemoveSet(demotedOps)
	return out
}

// weakGlueOperandMoves checks if only one side of an updated operator or punctuation
// node moves into dstOp.Parent and is too weak to stand on its own. If so, it returns
// the moving nodes to demote.
func weakGlueOperandMoves(
	srcOp, dstOp *treesitter.ASTNode,
	ms *engine.Mapping,
	activeMoves map[*treesitter.ASTNode]*treesitter.ASTNode,
) map[*treesitter.ASTNode]struct{} {
	if srcOp == nil || dstOp == nil || srcOp.Parent == nil || dstOp.Parent == nil {
		return nil
	}
	r := rules.Get(srcOp.GetLanguage())
	if r == nil || (!r.IsOperatorLiteral(srcOp.Type) && !r.IsPunctuation(srcOp.Type)) {
		return nil
	}
	srcParent, dstParent := srcOp.Parent, dstOp.Parent
	srcIdx, dstIdx := srcOp.ChildIndex(), dstOp.ChildIndex()
	if srcIdx < 0 || dstIdx < 0 || srcIdx >= len(srcParent.Children) || dstIdx >= len(dstParent.Children) {
		return nil
	}

	leftMoves := siblingsMoveInto(srcParent.Children[:srcIdx], dstParent.Children[:dstIdx], ms)
	rightMoves := siblingsMoveInto(srcParent.Children[srcIdx+1:], dstParent.Children[dstIdx+1:], ms)
	if leftMoves == rightMoves {
		return nil
	}

	srcSide := srcParent.Children[srcIdx+1:]
	dstSide := dstParent.Children[dstIdx+1:]
	if leftMoves {
		srcSide = srcParent.Children[:srcIdx]
		dstSide = dstParent.Children[:dstIdx]
	}

	// Score the moving side: a single payload leaf (e.g. a lone identifier, even if
	// wrapped in a single-child list) has score 1.
	leafCount, singleLeaf := countSidePayloadLeaves(srcSide, dstSide, ms, r)
	score := 0
	var scoreNode, scoreDst *treesitter.ASTNode
	if leafCount == 1 && singleLeaf != nil {
		score = moveStructuralScore(singleLeaf, r, ms)
		scoreNode = singleLeaf
		scoreDst = ms.Src()[singleLeaf]
	} else {
		for _, sib := range srcSide {
			if hasMappedIntoAny(sib, dstSide, ms) {
				s := moveStructuralScore(sib, r, ms)
				if s > score {
					score = s
					scoreNode = sib
					scoreDst = ms.Src()[sib]
				}
			}
		}
	}
	if scoreNode == nil {
		return nil
	}
	if scoreDst == nil {
		scoreDst = dstParent
	}
	parentEvicted := map[*treesitter.ASTNode]struct{}{srcParent: {}}
	thresh := requiredMoveThreshold(scoreNode, scoreDst, ms, r, parentEvicted)
	if score >= thresh {
		return nil
	}

	demoteSrc := make(map[*treesitter.ASTNode]struct{})
	if activeMoves[srcParent] == dstParent {
		demoteSrc[srcParent] = struct{}{}
	}
	for _, sib := range srcSide {
		if partner, ok := ms.Src()[sib]; ok && inNodeSlice(partner, dstSide) {
			demoteSrc[sib] = struct{}{}
		}
		for _, d := range sib.Descendants() {
			if partner, ok := ms.Src()[d]; ok && inNodeSlice(partner, dstSide) {
				demoteSrc[d] = struct{}{}
			}
		}
	}
	return demoteSrc
}

func siblingsMoveInto(srcSibs, dstSibs []*treesitter.ASTNode, ms *engine.Mapping) bool {
	for _, s := range srcSibs {
		if hasMappedIntoAny(s, dstSibs, ms) {
			return true
		}
	}
	return false
}

func hasMappedIntoAny(n *treesitter.ASTNode, dstSibs []*treesitter.ASTNode, ms *engine.Mapping) bool {
	if partner, ok := ms.Src()[n]; ok && inNodeSlice(partner, dstSibs) {
		return true
	}
	for _, d := range n.Descendants() {
		if partner, ok := ms.Src()[d]; ok && inNodeSlice(partner, dstSibs) {
			return true
		}
	}
	return false
}

func inNodeSlice(target *treesitter.ASTNode, slice []*treesitter.ASTNode) bool {
	return slices.ContainsFunc(slice, func(s *treesitter.ASTNode) bool {
		return s == target || s.Contains(target)
	})
}

func countSidePayloadLeaves(srcSibs, dstSibs []*treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) (int, *treesitter.ASTNode) {
	count := 0
	var single *treesitter.ASTNode
	check := func(n *treesitter.ASTNode) {
		if !isPayloadLeaf(n, r) {
			return
		}
		if partner, ok := ms.Src()[n]; ok && inNodeSlice(partner, dstSibs) {
			count++
			single = n
		}
	}
	for _, s := range srcSibs {
		check(s)
		for _, d := range s.Descendants() {
			check(d)
		}
	}
	return count, single
}

// demoteWeakGlueMoves rewrites demoted glue moves into Delete+Insert pairs,
// drops orphaned Update actions on demoted nodes and operators, and emits
// Delete+Insert for any implicitly moved children that lacked a Move action.
func demoteWeakGlueMoves(
	es *actions.EditScript,
	ms *engine.Mapping,
	demoteSrc, demotedOps map[*treesitter.ASTNode]struct{},
) *actions.EditScript {
	res := actions.NewEditScript()
	handledMoves := make(map[*treesitter.ASTNode]struct{})
	emitDeleteInsert := func(src, dst *treesitter.ASTNode) {
		res.Add(actions.Action{
			Type:   actions.Delete,
			Node:   src,
			Parent: src.Parent,
		})
		if dst != nil {
			res.Add(actions.Action{
				Type:     actions.Insert,
				Node:     dst,
				Parent:   dst.Parent,
				Position: dst.ChildIndex(),
			})
		}
	}
	for _, a := range es.Actions() {
		if a.Type == actions.Move && a.Node != nil {
			if _, ok := demoteSrc[a.Node]; ok {
				handledMoves[a.Node] = struct{}{}
				emitDeleteInsert(a.Node, cmp.Or(a.DestNode, ms.Src()[a.Node]))
				continue
			}
		} else if a.Type == actions.Update && a.Node != nil {
			_, inSrc := demoteSrc[a.Node]
			_, inOps := demotedOps[a.Node]
			if inSrc || inOps {
				handledMoves[a.Node] = struct{}{}
				emitDeleteInsert(a.Node, cmp.Or(a.DestNode, ms.Src()[a.Node]))
				continue
			}
		}
		res.Add(a)
	}
	for n := range demoteSrc {
		if _, done := handledMoves[n]; !done {
			emitDeleteInsert(n, ms.Src()[n])
		}
	}
	return res
}

// isSubtreeDemotion checks whether demoting this move replaces the entire subtree,
// or just re-frames delimiters like () or {}.
func isSubtreeDemotion(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) (deleteSubtree, insertSubtree bool) {
	if src == nil || dst == nil || ms == nil {
		return false, false
	}
	isDelim := isDelimitedOrBlockContainer(src, r)

	hasSurvivingOutside := false
	for _, d := range src.Descendants() {
		if dDst, ok := ms.Src()[d]; ok && !dst.Contains(dDst) {
			hasSurvivingOutside = true
			break
		}
	}
	hasSurvivingInside := hasSurvivingMappedLeaves(src, dst, ms.Src(), evicted, r)
	deleteSubtree = len(src.Children) > 0 && (!isDelim || !hasSurvivingInside) && !hasSurvivingOutside

	hasSurvivingSrcOutside := false
	for _, d := range dst.Descendants() {
		if dSrc, ok := ms.Dst()[d]; ok && !src.Contains(dSrc) {
			hasSurvivingSrcOutside = true
			break
		}
	}
	isDstDelim := isDelimitedOrBlockContainer(dst, r)

	hasDstSurvivingInside := hasSurvivingMappedLeaves(dst, src, ms.Dst(), evicted, r)
	insertSubtree = len(dst.Children) > 0 && (!isDstDelim || !hasDstSurvivingInside) && !hasSurvivingSrcOutside

	return deleteSubtree, insertSubtree
}

// isIsolatedLeafCrossStatementMove checks if src is a leaf whose surrounding
// statement was rewritten, preventing misleading single-token moves.
func isIsolatedLeafCrossStatementMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || ms == nil || len(src.Children) > 0 {
		return false
	}
	if src.Parent != nil && dst.Parent != nil {
		// Sibling reordering under the same mapped parent is legitimate.
		if ms.Src()[src.Parent] == dst.Parent {
			return false
		}
		// Preserve one-hop container unwraps and reparents.
		if src.Parent.Parent != nil && ms.Src()[src.Parent.Parent] == dst.Parent {
			return false
		}
		if dst.Parent.Parent != nil && ms.Src()[src.Parent] == dst.Parent.Parent {
			return false
		}
	}
	srcStmt := engine.FindEnclosingStatement(src, r)
	dstStmt := engine.FindEnclosingStatement(dst, r)
	if srcStmt == nil || dstStmt == nil || srcStmt == src || dstStmt == dst {
		return false
	}
	isStmt1 := (r != nil && r.IsStatement(srcStmt.Type)) || (r == nil && rules.IsStatement(srcStmt.Type))
	isStmt2 := (r != nil && r.IsStatement(dstStmt.Type)) || (r == nil && rules.IsStatement(dstStmt.Type))
	if !isStmt1 || !isStmt2 {
		return false
	}
	// If the enclosing statements are mapped to each other, the statement wasn't rewritten.
	if ms.Src()[srcStmt] == dstStmt {
		return false
	}
	return true
}

// getDecoratedTarget finds the declaration or statement an attribute attaches to.
// In Python, decorators sit with their target inside a wrapper; in Rust,
// attributes are preceding siblings in the enclosing scope.
func getDecoratedTarget(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil || n.Parent == nil || r == nil {
		return nil
	}
	// Wrapper container (e.g. Python decorated_definition wrapping decorators + function).
	if r.IsWrapper(n.Parent.Type) {
		for _, c := range n.Parent.Children {
			if c != n && !r.IsAttribute(c.Type) && (r.IsDeclaration(c.Type) || r.IsStatement(c.Type)) {
				return c
			}
		}
	}
	// Prefix sibling (e.g. Rust #[derive(...)] sitting right before a struct or fn).
	foundSelf := false
	for _, c := range n.Parent.Children {
		if c == n {
			foundSelf = true
			continue
		}
		if foundSelf {
			if r.IsAttribute(c.Type) {
				continue
			}
			if r.IsDeclaration(c.Type) || r.IsStatement(c.Type) {
				return c
			}
			return nil
		}
	}
	return nil
}

// shouldDemoteMove reports whether a Move action should be demoted to Delete+Insert
// based on structural significance scoring and scope-aware threshold comparison.
func shouldDemoteMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evictedOpt ...map[*treesitter.ASTNode]struct{}) bool {
	if src == nil || dst == nil || ms == nil || r == nil {
		return false
	}

	// Don't move decorators or attributes across different declarations.
	// If the annotated targets didn't match, demote the attribute move to delete+insert.
	if r.IsAttribute(src.Type) || r.IsAttribute(dst.Type) {
		srcTarget := getDecoratedTarget(src, r)
		dstTarget := getDecoratedTarget(dst, r)
		if srcTarget != nil && dstTarget != nil {
			if ms.Src()[srcTarget] != dstTarget {
				return true
			}
		} else if !sameScopeDeclaration(src, dst, ms, r) {
			return true
		}
	}

	// Syntax tokens cannot move independently when their parent construct does not move.
	if isTokenNode(src, r) && !isParentConstructMoving(src, ms, r, nil) {
		return true
	}

	var evicted map[*treesitter.ASTNode]struct{}
	if len(evictedOpt) > 0 {
		evicted = evictedOpt[0]
	}

	// Leave stationary expression moves alone here so normalizeStationaryWrapperMoves
	// can drop the Move in the next pass without evicting the mapping.
	if isStationaryExpressionMove(src, dst, ms, r, evicted) {
		return false
	}
	if isBlockTailSemicolonTransition(src, dst, ms, r) {
		return false
	}

	if isIsolatedLeafCrossStatementMove(src, dst, ms, r) {
		return true
	}

	// Don't move a renamed local variable declaration or assignment when its RHS was deleted or replaced.
	if isRenamedVarWithoutMovedRHS(src, dst, ms, r, evicted) {
		return true
	}

	// When an expression is split across statements, demote the outer container
	// if some of its clauses stayed behind in the original statement.
	if isDecomposedExpressionMove(src, dst, ms, r) {
		return true
	}

	// Drop moves with no surviving payload leaves in dst before the reparent rules
	// below can shield an empty shell (whether from cascade evictions, hollow
	// keyword matches, or children mapped elsewhere).
	if len(src.Children) > 0 && (hasPayloadLeaves(src, r) || hasPayloadLeaves(dst, r)) &&
		!hasSurvivingMappedLeaves(src, dst, ms.Src(), evicted, r) &&
		(hasMappedDescendantIn(src, dst, ms) ||
			hasMappedDescendantOutside(src, dst, ms.Src()) ||
			hasMappedDescendantOutside(dst, src, ms.Dst())) {
		return true
	}

	// Avoid keeping empty paired-tag shells (e.g. <h2>Old</h2> -> <h2><code>"center"</code></h2>)
	// when body content is entirely replaced, unless attributes anchor the tag.
	if isHollowTagMove(src, dst, ms, r, evicted) {
		return true
	}

	// Keep the move when an intermediate wrapper around src was removed
	// and src now sits directly inside the same matched outer container.
	if src.Parent != nil && dst.Parent != nil && src.Parent.Parent != nil && sameScopeDeclaration(src, dst, ms, r) {
		if !ms.Has(src.Parent) && ms.Src()[src.Parent.Parent] == dst.Parent {
			return false
		}
	}

	// Sibling relocation: src.Parent mapped to dst.Parent within the same enclosing declaration.
	// Skip if an earlier round already marked src.Parent for demotion.
	if src.Parent != nil && dst.Parent != nil && ms.Src()[src.Parent] == dst.Parent && sameScopeDeclaration(src, dst, ms, r) {
		if _, parentEvicted := evicted[src.Parent]; !parentEvicted {
			return false
		}
	}

	// Case clause body wrapped in or unwrapped from a block under the same mapped case clause.
	if src.Parent != nil && dst.Parent != nil && sameScopeDeclaration(src, dst, ms, r) {
		if r.IsCaseClause(src.Parent.Type) && ms.Src()[src.Parent] != nil && ms.Src()[src.Parent].Contains(dst) {
			return false
		}
		if r.IsCaseClause(dst.Parent.Type) && ms.Dst()[dst.Parent] != nil && ms.Dst()[dst.Parent].Contains(src) {
			return false
		}
	}

	// One-hop container reparent: a value was wrapped in a new node (like a key-value pair) under the same container.
	if src.Parent != nil && dst.Parent != nil && sameScopeDeclaration(src, dst, ms, r) {
		mappedSrcParent := ms.Src()[src.Parent]
		if mappedSrcParent != nil && dst.Parent.Parent == mappedSrcParent {
			if r.IsPair(dst.Parent.Type) || r.IsWrapper(dst.Parent.Type) {
				return false
			}
			// Keep unchanged operands of same-operator chains alive so the next pass
			// (normalizeStationaryWrapperMoves) drops the Move and leaves them as context:
			// either a leading-operator wrapper (e.g. TS/TSX or Rust `A | B` -> `| A | B`)
			// or a stationary outer operand of an extended chain (e.g. `A && B` -> `A && C && B`).
			if src.Parent.Type == dst.Parent.Type && dst.Parent.Type == dst.Parent.Parent.Type {
				srcOp := getBinaryOperatorLabel(src.Parent, r)
				dstOp := getBinaryOperatorLabel(dst.Parent, r)
				parentOp := getBinaryOperatorLabel(dst.Parent.Parent, r)
				if srcOp != "" && srcOp == dstOp && dstOp == parentOp {
					if !ms.HasDst(dst.Parent) &&
						src.ChildIndex() == dst.Parent.ChildIndex() &&
						isSoleSubstantiveChild(dst.Parent, dst, r) &&
						engine.Isomorphic(src, dst) {
						return false
					}
					isSamePos := src.ChildIndex() == dst.ChildIndex() ||
						(src.ChildIndex() == len(src.Parent.Children)-1 && dst.ChildIndex() == len(dst.Parent.Children)-1)
					if isSamePos {
						srcStmt := engine.FindEnclosingStatement(src, r)
						dstStmt := engine.FindEnclosingStatement(dst, r)
						if srcStmt != nil && dstStmt != nil && isStatementStationary(srcStmt, dstStmt, ms, r) {
							return false
						}
					}
				}
			}
		}
	}

	isDecl := r.IsDeclaration(src.Type) || r.IsDeclaration(dst.Type)
	isBlock := r.IsBlock(src.Type) || r.IsBlock(dst.Type)
	var srcBody, dstBody *treesitter.ASTNode
	if !isDecl && !isBlock {
		srcBody = findBodyBlock(src, r)
		dstBody = findBodyBlock(dst, r)
	}
	// For compound statements with a body (loops, conditionals), check how much of the
	// interior body survived. If the body was gutted or replaced across functions,
	// don't let a matching header turn it into a false move.
	if srcBody != nil || dstBody != nil {
		if srcBody == nil || dstBody == nil {
			return true
		}
		bodyRetention := computeMoveRetention(srcBody, dstBody, ms, r, evicted)
		if bodyRetention < 0.25 {
			// For if/else chains, an else/else-if branch may carry the surviving body
			// even when the first then-branch was rewritten.
			for _, ch := range src.Children {
				if r.IsClause(ch.Type) || ch.FieldName() == "alternative" {
					if altDst := ms.Src()[ch]; altDst != nil && dst.Contains(altDst) {
						if altRet := computeMoveRetention(ch, altDst, ms, r, evicted); altRet > bodyRetention {
							bodyRetention = altRet
						}
					}
				}
			}
		}
		if bodyRetention == 0.0 {
			return true
		}
		if !sameScopeDeclaration(src, dst, ms, r) && bodyRetention < 0.25 {
			return true
		}
	}

	isDelimContainer := isDelimitedOrBlockContainer(src, r) || isDelimitedOrBlockContainer(dst, r)
	isStructuralContainer := isDelimContainer || (!isDecl && (srcBody != nil || dstBody != nil))

	retention := -1.0

	// Don't move an empty container (like () or {}) when none of its contents move with it into dst.
	if isStructuralContainer && len(src.Children) > 0 {
		if !hasSurvivingMappedLeaves(src, dst, ms.Src(), evicted, r) {
			return true
		}

		// Cross-scope container moves need at least 25% leaf retention so matching
		// shells or boilerplate don't get paired across functions.
		if isDelimContainer && !sameScopeDeclaration(src, dst, ms, r) {
			if retention < 0 {
				retention = computeMoveRetention(src, dst, ms, r, evicted)
			}
			if retention < 0.25 {
				return true
			}
		}
	}

	score := moveStructuralScore(src, r, ms)
	threshold := requiredMoveThreshold(src, dst, ms, r, evicted)
	// When moving across functions or scopes, require the destination to have
	// enough mass on its own so a tiny snippet doesn't match a deleted block.
	if !sameScopeDeclaration(src, dst, ms, r) && !r.IsDeclaration(src.Type) {
		score = min(score, moveStructuralScore(dst, r, ms))
	}

	// Scale container scores by leaf retention so heavily rewritten blocks don't clear the threshold.
	if isStructuralContainer {
		if retention < 0 {
			retention = computeMoveRetention(src, dst, ms, r, evicted)
		}
		score = max(int(float64(score)*retention), 1)
	}

	// Anchor protection: don't let a demotion cascade drag down a solid node
	// if its own retention was fine before the cascade.
	const anchorScoreFloor = 30
	if score >= anchorScoreFloor && len(evicted) > 0 {
		if retention < 0 {
			retention = computeMoveRetention(src, dst, ms, r, evicted)
		}
		preEvictionRetention := computeMoveRetention(src, dst, ms, r, nil)
		if retention < preEvictionRetention && preEvictionRetention >= 0.5 {
			return false
		}
	}

	return score < threshold
}

// isRenamedVarWithoutMovedRHS reports whether src and dst are variable declarations or
// assignments whose RHS didn't survive into dst, and either the variable was renamed or
// only a single LHS identifier survived.
func isRenamedVarWithoutMovedRHS(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) bool {
	if src == nil || dst == nil || ms == nil || r == nil {
		return false
	}
	srcNode := unwrapDeclOrAssign(src, r)
	dstNode := unwrapDeclOrAssign(dst, r)
	// When one side is a declarator with an assigned value and its partner is the same
	// declarator kind with the initializer deleted, unwrap the partner so we still demote.
	if srcNode != nil && dstNode == nil && r.IsDeclarator(srcNode.Type) && dst.Type == srcNode.Type {
		dstNode = dst
	} else if dstNode != nil && srcNode == nil && r.IsDeclarator(dstNode.Type) && src.Type == dstNode.Type {
		srcNode = src
	}
	srcTargets := assignmentTargetNodes(srcNode, r)
	dstTargets := assignmentTargetNodes(dstNode, r)
	if len(srcTargets) == 0 || len(dstTargets) == 0 {
		return false
	}
	sameTarget := false
	for _, st := range srcTargets {
		for _, dt := range dstTargets {
			if st.Label != "" && st.Label == dt.Label {
				sameTarget = true
				break
			}
		}
		if sameTarget {
			break
		}
	}
	srcVals := assignedValueNodes(srcNode, r)
	dstVals := assignedValueNodes(dstNode, r)
	if len(srcVals) == 0 || len(dstVals) == 0 {
		return !sameTarget
	}
	for _, sv := range srcVals {
		for _, dv := range dstVals {
			if sv == nil || dv == nil {
				continue
			}
			if engine.Isomorphic(sv, dv) {
				if partner, ok := ms.Src()[sv]; (!ok || partner == dv || dv.Contains(partner)) && !hasMappedDescendantOutside(sv, dv, ms.Src()) {
					return false
				}
			}
			if _, isEv := evicted[sv]; !isEv && isPayloadLeaf(sv, r) {
				if partner, ok := ms.Src()[sv]; ok && (partner == dv || dv.Contains(partner)) {
					if _, pEv := evicted[partner]; !pEv {
						return false
					}
				}
			}
			if hasSurvivingMappedLeaves(sv, dv, ms.Src(), evicted, r) {
				return false
			}
		}
	}
	if !sameTarget {
		return true
	}
	// Same target name with no surviving RHS: demote if only a single identifier
	// survives into dst (no type annotation or complex LHS expression).
	surviving := 0
	for _, d := range src.Descendants() {
		if !isPayloadLeaf(d, r) {
			continue
		}
		if _, isEv := evicted[d]; isEv {
			continue
		}
		if partner, ok := ms.Src()[d]; ok && dst.Contains(partner) {
			if _, pEv := evicted[partner]; !pEv {
				surviving++
			}
		}
	}
	return surviving <= 1
}

// isAssignmentOperator assumes container was already constrained by unwrapDeclOrAssign.
func isAssignmentOperator(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || r == nil || len(n.Children) > 0 || r.IsType(n.Type) {
		return false
	}
	return r.IsOperatorLiteral(n.Type)
}

func unwrapDeclOrAssign(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil || r == nil {
		return nil
	}
	if r.IsAssignment(n.Type) || r.IsLocalVarDeclaration(n.Type) {
		return n
	}
	if r.IsDeclarator(n.Type) && len(assignedValueNodes(n, r)) > 0 {
		return n
	}
	if len(n.Children) == 1 {
		child := n.Children[0]
		if r.IsAssignment(child.Type) || r.IsLocalVarDeclaration(child.Type) {
			return child
		}
	}
	return nil
}

// assignmentTargetNodes extracts LHS target identifier nodes of an unwrapped assignment,
// local variable declaration, or declarator with an assigned value, skipping type annotations
// and assigned RHS values.
func assignmentTargetNodes(n *treesitter.ASTNode, r *rules.Rules) []*treesitter.ASTNode {
	if n == nil || r == nil {
		return nil
	}

	var collectIDs func(*treesitter.ASTNode, *[]*treesitter.ASTNode)
	collectIDs = func(node *treesitter.ASTNode, out *[]*treesitter.ASTNode) {
		if node == nil || r.IsType(node.Type) || r.IsTypeField(node.FieldName()) || r.IsAssignedValueField(node.FieldName()) {
			return
		}
		if r.IsIdentifier(node.Type) && node.Label != "" {
			*out = append(*out, node)
		}
		for _, ch := range node.Children {
			collectIDs(ch, out)
		}
	}

	var targetNodes []*treesitter.ASTNode
	for _, child := range n.Children {
		if fld := child.FieldName(); fld != "" && r.IsAssignTargetField(fld) {
			collectIDs(child, &targetNodes)
		} else if r.IsDeclarator(child.Type) || r.IsLocalVarDeclaration(child.Type) || r.IsAssignment(child.Type) {
			for _, gc := range child.Children {
				if gf := gc.FieldName(); gf != "" && r.IsAssignTargetField(gf) {
					collectIDs(gc, &targetNodes)
				}
			}
		}
	}
	if len(targetNodes) > 0 {
		return targetNodes
	}

	collectTargetsBeforeOp(n, r, collectIDs, &targetNodes)
	if len(targetNodes) > 0 {
		return targetNodes
	}

	for _, child := range n.Children {
		if r.IsDeclarator(child.Type) || r.IsLocalVarDeclaration(child.Type) || r.IsAssignment(child.Type) {
			collectTargetsBeforeOp(child, r, collectIDs, &targetNodes)
		}
	}
	return targetNodes
}

func collectTargetsBeforeOp(
	container *treesitter.ASTNode,
	r *rules.Rules,
	collectIDs func(*treesitter.ASTNode, *[]*treesitter.ASTNode),
	out *[]*treesitter.ASTNode,
) {
	opIdx := slices.IndexFunc(container.Children, func(c *treesitter.ASTNode) bool {
		return isAssignmentOperator(c, r)
	})
	if opIdx < 0 {
		return
	}
	for _, child := range container.Children[:opIdx] {
		if child.Label == ":" {
			break
		}
		collectIDs(child, out)
	}
}

// promoteDecomposedChildMoves turns extracted sub-expressions into standalone
// Move actions before their parent expression gets demoted and its children evicted.
func promoteDecomposedChildMoves(
	parent, dstNode *treesitter.ASTNode,
	ms *engine.Mapping,
	r *rules.Rules,
	explicitMoves map[*treesitter.ASTNode]bool,
	promotedNodes map[*treesitter.ASTNode]bool,
	es *actions.EditScript,
) {
	if parent == nil || dstNode == nil || ms == nil || r == nil {
		return
	}
	srcStmt := engine.FindImmediateStatement(parent, r)
	if srcStmt == nil {
		return
	}
	mappedSrcStmt := ms.Src()[srcStmt]
	if mappedSrcStmt == nil {
		return
	}
	for _, childSrc := range parent.Children {
		if childSrc.IsAnonymous() {
			continue
		}
		childDst, ok := ms.Src()[childSrc]
		if ok && childDst != nil {
			if !dstNode.Contains(childDst) && childDst != dstNode {
				if len(childSrc.Children) > 0 {
					promoteDecomposedChildMoves(childSrc, dstNode, ms, r, explicitMoves, promotedNodes, es)
				}
				continue
			}
			if isDecomposedExpressionMove(childSrc, childDst, ms, r) {
				promoteDecomposedChildMoves(childSrc, childDst, ms, r, explicitMoves, promotedNodes, es)
				continue
			}
			dstStmt := engine.FindImmediateStatement(childDst, r)
			if dstStmt == nil || mappedSrcStmt == dstStmt {
				continue
			}
			if !hasPayloadLeaves(childSrc, r) {
				continue
			}
			score := moveStructuralScore(childSrc, r, ms)
			thresh := requiredMoveThreshold(childSrc, childDst, ms, r, nil)
			if score < thresh {
				continue
			}
			promotedNodes[childSrc] = true
			for _, cd := range childSrc.Descendants() {
				promotedNodes[cd] = true
			}
			if !explicitMoves[childSrc] {
				explicitMoves[childSrc] = true
				es.Add(actions.Action{
					Type:     actions.Move,
					Node:     childSrc,
					DestNode: childDst,
					Parent:   childDst.Parent,
					Position: childDst.ChildIndex(),
					Subtree:  len(childSrc.Children) > 0,
				})
			}
		} else if len(childSrc.Children) > 0 {
			promoteDecomposedChildMoves(childSrc, dstNode, ms, r, explicitMoves, promotedNodes, es)
		}
	}
}

// getBinaryOperatorLabel returns the operator token text for a binary expression node.
func getBinaryOperatorLabel(n *treesitter.ASTNode, r *rules.Rules) string {
	if n == nil {
		return ""
	}
	r = cmp.Or(r, rules.Get(""))
	for _, c := range n.Children {
		if r.IsOperatorLiteral(c.Type) || r.IsPunctuation(c.Type) {
			return c.Label
		}
	}
	if len(n.Children) == 3 {
		return n.Children[1].Label
	}
	return ""
}

// isHollowTagMove also returns true when src has no body children and dst does
// (e.g. <h2></h2> -> <h2>New</h2>), skipping only empty-to-empty pairs.
func isHollowTagMove(src, dst *treesitter.ASTNode, ms *engine.Mapping, r *rules.Rules, evicted map[*treesitter.ASTNode]struct{}) bool {
	if src == nil || dst == nil || ms == nil || r == nil || len(r.Tags) == 0 {
		return false
	}
	if !r.IsTag(src.Type) || !r.IsTag(dst.Type) {
		return false
	}
	srcOpen, _, srcBody := engine.SplitTagElement(src, r)
	dstOpen, _, dstBody := engine.SplitTagElement(dst, r)
	if srcOpen == nil || dstOpen == nil || (len(srcBody) == 0 && len(dstBody) == 0) {
		return false
	}
	if hasTagAttributes(srcOpen, r) || hasTagAttributes(dstOpen, r) {
		return false
	}
	for _, b := range srcBody {
		if _, isEv := evicted[b]; isEv {
			continue
		}
		if partner, ok := ms.Src()[b]; ok && dst.Contains(partner) {
			if _, pEv := evicted[partner]; !pEv {
				return false
			}
		}
		if hasSurvivingMappedLeaves(b, dst, ms.Src(), evicted, r) {
			return false
		}
	}
	return true
}

func hasTagAttributes(openTag *treesitter.ASTNode, r *rules.Rules) bool {
	if openTag == nil || r == nil {
		return false
	}
	return slices.ContainsFunc(openTag.Children, func(ch *treesitter.ASTNode) bool {
		return r.IsPair(ch.Type)
	})
}
