package engine

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// Recover aligns unmatched nodes inside a matched container pair.
// Small subtrees (< 20 nodes) run Zhang-Shasha tree edit distance unless they
// are structured constructs (delimited containers, wrappers, blocks, calls, assignments, or key-value pairs),
// which route to SimpleRecovery instead.
func Recover(t1, t2 *treesitter.ASTNode, m *Mapping) {
	if len(t1.Children) == 0 && len(t2.Children) == 0 {
		return
	}
	reclaimInParentIsomorphicChildren(t1, t2, m)
	r := rulesFor(t1)
	if isAssignToLocalVarPair(t1, t2, r) {
		n1 := cmp.Or(unwrapAssignmentStatement(t1, r), singleVarDeclarator(t1, r))
		n2 := cmp.Or(unwrapAssignmentStatement(t2, r), singleVarDeclarator(t2, r))
		if n1 != nil && n2 != nil && (n1 != t1 || n2 != t2) && !m.Has(n1) && !m.HasDst(n2) {
			m.Add(n1, n2)
			Recover(n1, n2, m)
			return
		}
	}
	if !shouldBypassZS(t1, t2, r) && t1.Size() < 20 && t2.Size() < 20 {
		RunZSRecovery(t1, t2, m)
		recoverAnchoredEmptyStatements(t1, nil, m, r)
	} else {
		SimpleRecovery(t1, t2, m)
	}
}

// shouldBypassZS reports whether container pair (t1, t2) should skip Zhang-Shasha
// tree edit distance and route directly to SimpleRecovery.
func shouldBypassZS(t1, t2 *treesitter.ASTNode, r *rules.Rules) bool {
	if t1.Parent == nil || t2.Parent == nil {
		return true
	}
	if isBlockNode(t1, r) || isBlockNode(t2, r) {
		return true
	}
	if (r != nil && (r.IsDelimitedContainer(t1.Type) || r.IsDelimitedContainer(t2.Type))) ||
		(r == nil && (rules.IsDelimitedContainer(t1.Type) || rules.IsDelimitedContainer(t2.Type))) {
		return true
	}
	if (r != nil && (r.IsWrapper(t1.Type) || r.IsWrapper(t2.Type))) ||
		(r == nil && (rules.IsWrapper(t1.Type) || rules.IsWrapper(t2.Type))) {
		return true
	}
	if (r != nil && (r.IsDeclarator(t1.Type) || r.IsDeclarator(t2.Type))) ||
		(r == nil && (rules.IsDeclarator(t1.Type) || rules.IsDeclarator(t2.Type))) {
		return true
	}
	if findBodyBlock(t1, r) != nil || findBodyBlock(t2, r) != nil {
		return true
	}
	// Route declaration containers holding local var specs (such as Go const_declaration)
	// to SimpleRecovery so canMatchDeclarations guards spec pairing.
	if hasLocalVarDeclChild(t1, r) || hasLocalVarDeclChild(t2, r) {
		return true
	}
	// If both nodes have a single child with the same type, skip tree edit distance and let recovery match them directly.
	if len(t1.Children) == 1 && len(t2.Children) == 1 && t1.Children[0].Type == t2.Children[0].Type {
		return true
	}
	// Keep argument alignment sequential for calls to the same function.
	isCall1 := (r != nil && r.IsCall(t1.Type)) || (r == nil && rules.IsCall(t1.Type))
	isCall2 := (r != nil && r.IsCall(t2.Type)) || (r == nil && rules.IsCall(t2.Type))
	if isCall1 && isCall2 {
		c1 := extractCalleeLabel(t1, r)
		c2 := extractCalleeLabel(t2, r)
		if c1 != "" && c1 == c2 {
			return true
		}
	}
	// Assignments with matching simple identifier LHS should align LHS and RHS separately.
	isAssign1 := (r != nil && r.IsAssignment(t1.Type)) || (r == nil && rules.IsAssignment(t1.Type))
	isAssign2 := (r != nil && r.IsAssignment(t2.Type)) || (r == nil && rules.IsAssignment(t2.Type))
	if isAssign1 && isAssign2 {
		lhs1 := assignmentLHSIdent(t1)
		lhs2 := assignmentLHSIdent(t2)
		if lhs1 != "" && lhs1 == lhs2 {
			return true
		}
	}
	// Align keys and values separately when the pair keys match.
	if r != nil && r.IsPair(t1.Type) && r.IsPair(t2.Type) {
		if k := getKeyLabel(t1); k != "" && k == getKeyLabel(t2) {
			return true
		}
	}
	return false
}

func hasLocalVarDeclChild(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil ||
		!matchRule(r, n.Type, (*rules.Rules).IsDeclaration, rules.IsDeclaration) ||
		matchRule(r, n.Type, (*rules.Rules).IsBlock, rules.IsBlock) {
		return false
	}
	return slices.ContainsFunc(n.Children, func(c *treesitter.ASTNode) bool {
		return matchRule(r, c.Type, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration)
	})
}

func assignmentLHSIdent(n *treesitter.ASTNode) string {
	if n == nil || len(n.Children) == 0 {
		return ""
	}
	first := n.Children[0]
	if first.Label != "" {
		return first.Label
	}
	if len(first.Children) == 1 && first.Children[0].Label != "" {
		return first.Children[0].Label
	}
	return ""
}

// reclaimInParentIsomorphicChildren steals back children of t2 that TopDown
// paired with a duplicate from another block, keeping them in-place under t1.
func reclaimInParentIsomorphicChildren(t1, t2 *treesitter.ASTNode, m *Mapping) {
	if t1 == nil || t2 == nil || m == nil || m.Src()[t1] != t2 {
		return
	}
	r := rulesFor(t1)
	for _, c1 := range t1.Children {
		if m.Has(c1) || c1.IsKeyword || isGlueToken(c1, r) || isContentlessLeafStatement(c1, r) {
			continue
		}
		for _, c2 := range t2.Children {
			if !Isomorphic(c1, c2) {
				continue
			}
			if !compatibleFieldAndRole(c1, c2) {
				continue
			}
			other1 := m.Dst()[c2]
			if other1 == nil || other1.Parent == t1 {
				continue
			}
			revokeSubtreeMatchUnder(other1, c2, m)
			addIsomorphicPairs(c1, c2, m)
			break
		}
	}
	// Symmetric case: c1 was stolen by TopDown into a foreign scope while c2 is unmapped.
	// Only reclaim when t1 and t2 themselves belong to the same parent scope.
	if isSameEnclosingScopeForReclaim(getEnclosingScopeDeclaration(t1, r), getEnclosingScopeDeclaration(t2, r), m, r) {
		for _, c1 := range t1.Children {
			if !m.Has(c1) || c1.IsKeyword || isGlueToken(c1, r) || isContentlessLeafStatement(c1, r) {
				continue
			}
			other2 := m.Src()[c1]
			if other2 == nil || other2.Parent == t2 || t2.Contains(other2) ||
				(isSameEnclosingScopeForReclaim(c1, other2, m, r) && other2.Parent != nil && m.HasDst(other2.Parent)) {
				continue
			}
			for _, c2 := range t2.Children {
				if m.HasDst(c2) || !Isomorphic(c1, c2) {
					continue
				}
				if !compatibleFieldAndRole(c1, c2) {
					continue
				}
				revokeSubtreeMatchUnder(c1, other2, m)
				addIsomorphicPairs(c1, c2, m)
				break
			}
		}
	}
}

// SimpleRecovery maps unmatched children inside container pair (t1, t2) using
// positional anchors, label/structural LCS, and unique-type matching.
func SimpleRecovery(t1, t2 *treesitter.ASTNode, m *Mapping) {
	matchDirectKeywords(t1, t2, m)
	reconcileDeclarationSignatures(t1, t2, m, rulesFor(t1))

	r := rulesFor(t1)
	recoverSandwichedNodes(t1, t2, m, r)

	matchIntroducingKeywords(t1, t2, m)

	isDelimited := (r != nil && r.IsDelimitedContainer(t1.Type)) || (r == nil && rules.IsDelimitedContainer(t1.Type))
	isBlock := isBlockNode(t1, r) || isBlockNode(t2, r)
	if (isDelimited && !isBlock) || hasLocalVarDeclChild(t1, r) {
		recoverDelimitedSiblingSequences(t1, t2, m, r)
	}

	uc1 := unmatchedMatchableChildren(t1, m.Has, r)
	uc2 := unmatchedMatchableChildren(t2, m.HasDst, r)

	for _, pair := range LCSLabel(uc1, uc2) {
		addIsomorphicPairs(pair[0], pair[1], m)
	}

	uc1 = unmatchedMatchableChildren(t1, m.Has, r)
	uc2 = unmatchedMatchableChildren(t2, m.HasDst, r)

	if !isDelimited || isBlock {
		for _, pair := range LCSStructure(uc1, uc2, m) {
			addIsomorphicPairs(pair[0], pair[1], m)
		}
	}

	recoverBlockStatements(t1, t2, m, r)
	if isBlock {
		recoverEquivalentCallStatements(t1, t2, m, r)
	}

	recoverTransparentWrappers(t1, t2, m, r)

	uc1 = unmatchedMatchableChildren(t1, m.Has, r)
	uc2 = unmatchedMatchableChildren(t2, m.HasDst, r)

	for _, pair := range uniqueTypePairs(uc1, uc2, m) {
		m.Add(pair[0], pair[1])
		Recover(pair[0], pair[1], m)
	}

	recoverBlockWrappedStatements(t1, t2, m, r)
	recoverAnchoredEmptyStatements(t1, t2, m, r)
}

// recoverSandwichedNodes matches unmatched children sitting between the same
// mapped anchors in t1 and t2.
func recoverSandwichedNodes(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || t2 == nil || len(t1.Children) == 0 || len(t2.Children) == 0 {
		return
	}

	type anchor struct {
		i, j int
	}
	var anchors []anchor
	for i, c1 := range t1.Children {
		c2 := m.Src()[c1]
		if c2 == nil || c2.Parent != t2 {
			continue
		}
		if j := c2.ChildIndex(); j >= 0 {
			anchors = append(anchors, anchor{i: i, j: j})
		}
	}

	n := len(anchors)
	if n == 0 {
		return
	}

	// Keep anchors strictly increasing on the right so we don't cross lines.
	dp := make([]int, n)
	prev := make([]int, n)
	for i := range dp {
		dp[i] = 1
		prev[i] = -1
	}
	bestLen := 0
	bestEnd := 0
	for i := range n {
		for k := 0; k < i; k++ {
			if anchors[k].j < anchors[i].j && dp[k]+1 > dp[i] {
				dp[i] = dp[k] + 1
				prev[i] = k
			}
		}
		if dp[i] > bestLen {
			bestLen = dp[i]
			bestEnd = i
		}
	}
	var monotonicAnchors []anchor
	for curr := bestEnd; curr != -1; curr = prev[curr] {
		monotonicAnchors = append(monotonicAnchors, anchors[curr])
	}
	slices.Reverse(monotonicAnchors)
	if len(monotonicAnchors) == 0 {
		return
	}

	type interval struct {
		iStart, iEnd int
		jStart, jEnd int
	}
	var intervals []interval

	// Leading interval before the first anchor
	first := monotonicAnchors[0]
	if first.i > 0 && first.j > 0 {
		intervals = append(intervals, interval{
			iStart: 0, iEnd: first.i,
			jStart: 0, jEnd: first.j,
		})
	}

	// Gaps between consecutive mapped anchors.
	for k := 0; k < len(monotonicAnchors)-1; k++ {
		curr := monotonicAnchors[k]
		next := monotonicAnchors[k+1]
		if next.i > curr.i+1 && next.j > curr.j+1 {
			intervals = append(intervals, interval{
				iStart: curr.i + 1, iEnd: next.i,
				jStart: curr.j + 1, jEnd: next.j,
			})
		}
	}

	// Trailing interval after the last anchor
	last := monotonicAnchors[len(monotonicAnchors)-1]
	if last.i < len(t1.Children)-1 && last.j < len(t2.Children)-1 {
		intervals = append(intervals, interval{
			iStart: last.i + 1, iEnd: len(t1.Children),
			jStart: last.j + 1, jEnd: len(t2.Children),
		})
	}

	for _, span := range intervals {
		unmapped1 := make([]*treesitter.ASTNode, 0, span.iEnd-span.iStart)
		for idx := span.iStart; idx < span.iEnd; idx++ {
			c := t1.Children[idx]
			if !m.Has(c) && isSubstantiveChild(c, r) {
				unmapped1 = append(unmapped1, c)
			}
		}

		unmapped2 := make([]*treesitter.ASTNode, 0, span.jEnd-span.jStart)
		for idx := span.jStart; idx < span.jEnd; idx++ {
			c := t2.Children[idx]
			if !m.HasDst(c) && isSubstantiveChild(c, r) {
				unmapped2 = append(unmapped2, c)
			}
		}

		if len(unmapped2) == 0 {
			continue
		}

		// When t2 has unmapped children in the interval and t1's corresponding
		// children were stolen into a foreign scope by TopDown, reclaim them
		// if t1 and t2's enclosing scopes share the same parent scope and they form a 1:1 structural match.
		if len(unmapped1) == 0 && isSameEnclosingScopeForReclaim(getEnclosingScopeDeclaration(t1, r), getEnclosingScopeDeclaration(t2, r), m, r) {
			var foreign1 []*treesitter.ASTNode
			for idx := span.iStart; idx < span.iEnd; idx++ {
				c := t1.Children[idx]
				if !isSubstantiveChild(c, r) {
					continue
				}
				other2 := m.Src()[c]
				if other2 != nil && !t2.Contains(other2) && !isSameEnclosingScopeForReclaim(c, other2, m, r) {
					foreign1 = append(foreign1, c)
				}
			}
			if len(foreign1) == len(unmapped2) {
				allReclaimable := true
				for k := range foreign1 {
					if !canReclaimForeignSandwichedNode(foreign1[k], unmapped2[k], t1, m, r) {
						allReclaimable = false
						break
					}
				}
				if allReclaimable {
					for k := range foreign1 {
						c1, c2 := foreign1[k], unmapped2[k]
						revokeSubtreeMatchUnder(c1, m.Src()[c1], m)
						pairSandwichedNodes(c1, c2, m, r)
					}
				}
			}
			continue
		}

		// Strictly require 1:1 correspondence for sandwiched intervals.
		if len(unmapped1) != len(unmapped2) {
			continue
		}

		// Only match when both sides have the exact same number of unmapped items,
		// and make sure every pair is valid before committing any of them.
		allValid := true
		for k := range unmapped1 {
			c1, c2 := unmapped1[k], unmapped2[k]
			if !canPairSandwichedNode(c1, c2, t1, m, r) {
				allValid = false
				break
			}
		}
		if allValid {
			for k := range unmapped1 {
				pairSandwichedNodes(unmapped1[k], unmapped2[k], m, r)
			}
		}
	}
}

func isSameEnclosingScopeForReclaim(c1, c2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if c1 == nil || c2 == nil || m == nil {
		return false
	}
	enc1 := getEnclosingScopeDeclaration(c1, r)
	enc2 := getEnclosingScopeDeclaration(c2, r)
	if enc1 == nil && enc2 == nil {
		return true
	}
	if enc1 == nil || enc2 == nil {
		return false
	}
	if mapped := m.Src()[enc1]; mapped != nil {
		return mapped == enc2
	}
	if mapped := m.Dst()[enc2]; mapped != nil {
		return mapped == enc1
	}
	// SimpleRecovery runs post-order before BottomUp visits enc1/enc2. If neither
	// scope is mapped yet, same-named scopes (e.g. sibling blocks in one function)
	// may still belong together, so don't treat them as foreign.
	name1 := cmp.Or(getDeclarationName(enc1), callScopeName(enc1, r))
	name2 := cmp.Or(getDeclarationName(enc2), callScopeName(enc2, r))
	return name1 != "" && name1 == name2
}

func canReclaimForeignSandwichedNode(c1, c2, parent *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if c1 == nil || c2 == nil || m == nil || m.HasDst(c2) {
		return false
	}
	if !TypesMatch(c1.Type, c2.Type, r) {
		return false
	}
	isParentBlock := parent != nil && ((r != nil && r.IsBlock(parent.Type)) || (r == nil && rules.IsBlock(parent.Type)))
	isStatement := (r != nil && r.IsStatement(c1.Type)) || (r == nil && rules.IsStatement(c1.Type))
	if !isParentBlock || !isStatement {
		return false
	}
	if (r != nil && (r.IsDeclaration(c1.Type) || r.IsLocalVarDeclaration(c1.Type))) ||
		(r == nil && (rules.IsDeclaration(c1.Type) || rules.IsLocalVarDeclaration(c1.Type))) {
		return false
	}
	w1 := unwrapTransparentWrapper(statementPrimaryChild(c1, r), r)
	w2 := unwrapTransparentWrapper(statementPrimaryChild(c2, r), r)
	if w1 == nil || w2 == nil || !TypesMatch(w1.Type, w2.Type, r) {
		return false
	}
	if findBodyBlock(w1, r) != nil || findBodyBlock(w2, r) != nil {
		return false
	}
	return max(substantiveLeafSimilarity(c1, c2, r), substantiveLeafSimilarity(w1, w2, r)) >= 0.50
}

func canPairSandwichedNode(c1, c2, parent *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if c1 == nil || c2 == nil || m == nil {
		return false
	}
	if m.Has(c1) || m.HasDst(c2) {
		return false
	}
	if !TypesMatch(c1.Type, c2.Type, r) {
		return false
	}

	if c1.Label != "" && Isomorphic(c1, c2) {
		return true
	}

	isBlock := (r != nil && r.IsBlock(c1.Type)) || (r == nil && rules.IsBlock(c1.Type))
	if isBlock {
		return true
	}

	isCase := (r != nil && r.IsCaseClause(c1.Type)) || (r == nil && rules.IsCaseClause(c1.Type))
	if isCase {
		return hasHeaderMatch(c1, c2, m, r) || m.DiceSrc(c1, c2) > 0 ||
			substantiveLeafSimilarity(c1, c2, r) > 0
	}

	isParentBlock := parent != nil && ((r != nil && r.IsBlock(parent.Type)) || (r == nil && rules.IsBlock(parent.Type)))
	isStatement := (r != nil && r.IsStatement(c1.Type)) || (r == nil && rules.IsStatement(c1.Type))

	if isParentBlock && isStatement {
		// Strictly prohibit pairing body-bearing statements or declarations in sandwiched recovery.
		// Body blocks need structural container affinity, and declarations are matched
		// exclusively by variable name in recoverBlockStatements.
		if (r != nil && (r.IsDeclaration(c1.Type) || r.IsLocalVarDeclaration(c1.Type))) ||
			(r == nil && (rules.IsDeclaration(c1.Type) || rules.IsLocalVarDeclaration(c1.Type))) {
			return false
		}
		if findBodyBlock(c1, r) != nil || findBodyBlock(c2, r) != nil {
			return false
		}

		// Bodyless statements (expression statements, macro calls):
		w1 := unwrapTransparentWrapper(statementPrimaryChild(c1, r), r)
		w2 := unwrapTransparentWrapper(statementPrimaryChild(c2, r), r)
		if w1 == nil || w2 == nil {
			return false
		}
		if !TypesMatch(w1.Type, w2.Type, r) {
			return false
		}
		if findBodyBlock(w1, r) != nil || findBodyBlock(w2, r) != nil {
			return false
		}

		sim := max(substantiveLeafSimilarity(c1, c2, r), substantiveLeafSimilarity(w1, w2, r))
		if sim > 0 {
			return true
		}
		if m != nil && (m.DiceSrc(c1, c2) > 0 || m.DiceSrc(w1, w2) > 0) {
			return true
		}
		return false
	}

	return false
}

func statementPrimaryChild(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil || len(n.Children) == 0 {
		return n
	}
	for _, c := range n.Children {
		if isSubstantiveChild(c, r) {
			return c
		}
	}
	return n.Children[0]
}

func pairSandwichedNodes(c1, c2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if c1.Label != "" && Isomorphic(c1, c2) {
		addIsomorphicPairs(c1, c2, m)
	} else {
		m.Add(c1, c2)
		Recover(c1, c2, m)
	}
}

// recoverTransparentWrappers matches sibling expressions when one side is
// wrapped in an operator or parens (e.g. `foo()` vs `try foo()` or `await foo()`).
func recoverTransparentWrappers(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || t2 == nil || m == nil || len(t1.Children) == 0 || len(t2.Children) == 0 {
		return
	}

	uc1 := unmatchedChildren(t1, m.Has)
	uc2 := unmatchedChildren(t2, m.HasDst)
	if len(uc1) == 0 || len(uc2) == 0 {
		return
	}

	t1Block := isBlockLikeContainer(t1)
	t2Block := isBlockLikeContainer(t2)

	for _, u1 := range uc1 {
		if m.Has(u1) {
			continue
		}
		w1 := unwrapTransparentWrapper(u1, r)
		if m.Has(w1) {
			continue
		}

		var bestW2 *treesitter.ASTNode
		bestScore := 0.0

		for _, u2 := range uc2 {
			if m.HasDst(u2) {
				continue
			}
			w2 := unwrapTransparentWrapper(u2, r)
			if w1 == u1 && w2 == u2 {
				continue
			}
			if m.HasDst(w2) {
				continue
			}
			if !TypesMatch(w1.Type, w2.Type, r) || !compatibleFieldAndRole(u1, u2) || !compatibleFieldAndRole(w1, w2) {
				continue
			}
			if hasCrossSideOperatorMismatch(w1, w2, m, r) {
				continue
			}

			sim := substantiveLeafSimilarity(w1, w2, r)
			dice := m.DiceSrc(w1, w2)
			if dice == 0 {
				// In non-block containers like binary expressions, don't pair wrappers when
				// one side already holds a mapped child from another sibling.
				if (!t1Block && hasForeignSiblingDescendant(u2, t1, u1, m.Dst())) ||
					(!t2Block && hasForeignSiblingDescendant(u1, t2, u2, m.Src())) {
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
			if w1.Label != "" && Isomorphic(w1, bestW2) {
				addIsomorphicPairs(w1, bestW2, m)
			} else {
				m.Add(w1, bestW2)
				Recover(w1, bestW2, m)
			}
		}
	}
}

// hasForeignSiblingDescendant reports whether any descendant of sub already maps
// to a node inside container outside ownSibling.
func hasForeignSiblingDescendant(sub, container, ownSibling *treesitter.ASTNode, mapping map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
	if sub == nil || container == nil || mapping == nil {
		return false
	}
	var nodes []*treesitter.ASTNode
	if sub.Index != nil && sub.PreSize > 0 {
		nodes = sub.Index.Nodes[sub.ID+1 : sub.ID+sub.PreSize]
	} else {
		nodes = sub.Descendants()
	}
	return slices.ContainsFunc(nodes, func(d *treesitter.ASTNode) bool {
		partner := mapping[d]
		return partner != nil && container.Contains(partner) && !ownSibling.Contains(partner) && partner != ownSibling
	})
}

func isSubstantiveChild(c *treesitter.ASTNode, r *rules.Rules) bool {
	if c == nil {
		return false
	}
	if c.IsOpaque {
		return true
	}
	isPunct := (r != nil && (r.IsPunctuation(c.Type) || r.IsPunctuation(c.Label) || r.IsOperatorLiteral(c.Type) || r.IsIgnored(c.Type, c.Label))) ||
		(r == nil && (rules.IsPunctuation(c.Type) || rules.IsPunctuation(c.Label) || rules.IsOperatorLiteral(c.Type)))
	isKw := len(c.Children) == 0 && (c.IsKeyword || (r != nil && r.IsKeyword(c.Type, c.Label)) || (r == nil && rules.IsKeyword(c.Type, c.Label)))
	return !isKw && !isGlueToken(c, r) && !isPunct
}

// recoverDelimitedSiblingSequences aligns unmatched children inside non-block
// delimited containers using 2D sequence dynamic programming.
func recoverDelimitedSiblingSequences(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	uc1 := unmatchedSubstantiveChildren(t1, m.Has, r)
	uc2 := unmatchedSubstantiveChildren(t2, m.HasDst, r)
	n1, n2 := len(uc1), len(uc2)
	if n1 == 0 || n2 == 0 {
		return
	}

	dp := make([][]float64, n1+1)
	for i := range dp {
		dp[i] = make([]float64, n2+1)
	}

	sim := make([][]float64, n1)
	for i := range n1 {
		sim[i] = make([]float64, n2)
		for j := range n2 {
			if ok, score := canPairDelimitedSiblings(uc1[i], uc2[j], m, r); ok {
				sim[i][j] = score
			} else {
				sim[i][j] = -1.0
			}
		}
	}

	const gapPenalty = 0.20

	dp[0][0] = 0.0
	for i := 1; i <= n1; i++ {
		dp[i][0] = dp[i-1][0] - gapPenalty
	}
	for j := 1; j <= n2; j++ {
		dp[0][j] = dp[0][j-1] - gapPenalty
	}

	for i := 1; i <= n1; i++ {
		for j := 1; j <= n2; j++ {
			best := max(dp[i-1][j]-gapPenalty, dp[i][j-1]-gapPenalty)
			if s := sim[i-1][j-1]; s >= 0 {
				if diag := dp[i-1][j-1] + s; diag > best {
					best = diag
				}
			}
			dp[i][j] = best
		}
	}

	var matchedPairs [][2]*treesitter.ASTNode
	i, j := n1, n2
	for i > 0 && j > 0 {
		if s := sim[i-1][j-1]; s >= 0 && math.Abs(dp[i][j]-(dp[i-1][j-1]+s)) < 1e-6 {
			matchedPairs = append(matchedPairs, [2]*treesitter.ASTNode{uc1[i-1], uc2[j-1]})
			i--
			j--
		} else if math.Abs(dp[i][j]-(dp[i-1][j]-gapPenalty)) < 1e-6 {
			i--
		} else {
			j--
		}
	}
	slices.Reverse(matchedPairs)

	for _, pair := range matchedPairs {
		m.Add(pair[0], pair[1])
		Recover(pair[0], pair[1], m)
	}
}

// canPairDelimitedSiblings checks whether two unmatched sibling elements can pair,
// evaluating container isolation, callee compatibility, and leaf similarity.
func canPairDelimitedSiblings(u1, u2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) (bool, float64) {
	if u1 == nil || u2 == nil {
		return false, 0.0
	}
	if !TypesMatch(u1.Type, u2.Type, r) || !CompatiblePairRoles(u1, u2) {
		return false, 0.0
	}
	f1, f2 := u1.FieldName(), u2.FieldName()
	if treesitter.IsMutuallyExclusiveField(f1, f2) {
		return false, 0.0
	}
	p1, p2 := u1.Parent, u2.Parent
	if m != nil && (hasForeignSiblingDescendant(u2, p1, u1, m.Dst()) ||
		hasForeignSiblingDescendant(u1, p2, u2, m.Src())) {
		return false, 0.0
	}

	isCall1 := (r != nil && r.IsCall(u1.Type)) || (r == nil && rules.IsCall(u1.Type))
	isCall2 := (r != nil && r.IsCall(u2.Type)) || (r == nil && rules.IsCall(u2.Type))
	if isCall1 != isCall2 {
		return false, 0.0
	}

	isPair1 := r != nil && r.IsPair(u1.Type)
	isPair2 := r != nil && r.IsPair(u2.Type)
	if isPair1 != isPair2 {
		return false, 0.0
	}

	score := 1.0
	minThreshold := 0.50

	if isCall1 && isCall2 {
		callee1, rec1 := extractCalleeAndReceiver(u1, r)
		callee2, rec2 := extractCalleeAndReceiver(u2, r)

		if callee1 != "" && callee2 != "" && !calleesCompatible(callee1, callee2) {
			if hasUnmappedPeerWithCallee(u2, callee1, m, r) {
				return false, 0.0
			}
		}

		if callee1 == callee2 || calleesCompatible(callee1, callee2) {
			score = 1.0
		} else if rec1 != "" && rec1 == rec2 {
			score = 0.80
		} else {
			return false, 0.0
		}
	} else if isPair1 && isPair2 {
		// Positional pairs (like Lua table_constructor entries) have no key, so
		// score them by leaf similarity alone instead of running key-overlap checks.
		if isPositionalDelimitedPair(u1, r) || isPositionalDelimitedPair(u2, r) {
			leafSim := substantiveLeafSimilarity(u1, u2, r)
			if leafSim == 0 {
				return false, 0.0
			}
			score = leafSim
		} else {
			k1 := getKeyLabel(u1)
			k2 := getKeyLabel(u2)
			if m != nil && k1 != "" && k2 != "" && k1 != k2 {
				if hasUnmappedPeerWithKey(p2, k1, m.HasDst) || hasUnmappedPeerWithKey(p1, k2, m.Has) {
					return false, 0.0
				}
			}

			if k1 != "" && k1 == k2 {
				score = 1.0
			} else {
				words1 := splitIdentifierWords(k1)
				words2 := splitIdentifierWords(k2)
				overlap := identifierWordOverlap(words1, words2)
				u2Leaves := u2.LeafLabels()
				u1Leaves := u1.LeafLabels()
				if (k1 != "" && u2Leaves[k1] > 0) || (k2 != "" && u1Leaves[k2] > 0) {
					score = max(0.70, overlap)
					if isEarlierMatchingDescendant(u2, k1, p1) {
						score += 0.05
					}
				} else if overlap >= 0.50 {
					score = overlap
				} else {
					return false, 0.0
				}
			}
			minThreshold = 0.40
		}
	} else {
		isDecl := func(n, p *treesitter.ASTNode) bool {
			if isDeclarationLike(n.Type, r) {
				return true
			}
			if r != nil {
				return r.IsIdentifier(n.Type) && p != nil && r.IsDelimitedContainer(p.Type)
			}
			return rules.IsIdentifier(n.Type) && p != nil && rules.IsDelimitedContainer(p.Type)
		}
		isDecl1 := isDecl(u1, p1)
		isDecl2 := isDecl(u2, p2)
		if isDecl1 != isDecl2 {
			return false, 0.0
		}
		if isDecl1 {
			if !canMatchDeclarations(u1, u2, m, r) {
				return false, 0.0
			}
			name1 := getDeclarationName(u1)
			name2 := getDeclarationName(u2)
			if m != nil && name1 != "" && name2 != "" && name1 != name2 {
				if hasUnmappedPeerWithName(p2, name1, m.HasDst) || hasUnmappedPeerWithName(p1, name2, m.Has) {
					return false, 0.0
				}
			}
			isLocalVar := matchRule(r, u1.Type, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration) ||
				matchRule(r, u2.Type, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration)
			if name1 != "" && name1 == name2 {
				score = 1.0
			} else if name1 != "" && name2 != "" && (strings.Contains(name1, name2) || strings.Contains(name2, name1) ||
				(isLocalVar && identifierWordOverlap(splitIdentifierWords(name1), splitIdentifierWords(name2)) > 0)) {
				score = 0.80
			} else {
				score = 0.50
			}
			minThreshold = 0.40
		}
	}

	isDelim1 := (r != nil && r.IsDelimitedContainer(u1.Type)) || (r == nil && rules.IsDelimitedContainer(u1.Type))
	isDelim2 := (r != nil && r.IsDelimitedContainer(u2.Type)) || (r == nil && rules.IsDelimitedContainer(u2.Type))
	if isDelim1 != isDelim2 {
		return false, 0.0
	}
	if isDelim1 {
		// Empty delimited containers should only pair with other empty ones.
		// Otherwise sibling LCS can match an unrelated empty frame (like `()`
		// in `"".into()`) with a rewritten payload, stealing its highlights.
		if (len(u1.Children) == 0) != (len(u2.Children) == 0) {
			return false, 0.0
		}
		if len(u1.Children) == 0 && len(u2.Children) == 0 {
			return true, 1.0
		}

		leafSim := substantiveLeafSimilarity(u1, u2, r)
		if leafSim >= 0.40 {
			// Intentionally unclamped so matching leading trivia breaks 1.0 ties in the DP.
			if hasMatchingLeadingTrivia(u1, u2, r, r) {
				leafSim += 0.01
			}
			return true, leafSim
		}

		// When two containers share no tokens, only pair their delimiter frames
		// if their callers match (like Some("a") -> Some(b)). If the callers
		// differ completely, delete the old call and insert the new one.
		if hasMappedPrecedingCaller(u1, u2, m, r) {
			return true, 0.50 + 0.50*leafSim
		}
		return false, 0.0
	}

	leafSim := substantiveLeafSimilarity(u1, u2, r)
	if leafSim == 0 && len(u1.Children) == 0 && len(u2.Children) == 0 && Isomorphic(u1, u2) {
		leafSim = 1.0
	}
	compositeScore := 0.50*score + 0.50*leafSim
	if f1 != "" && f1 == f2 {
		compositeScore = min(1.0, compositeScore+0.10)
	}
	if compositeScore < minThreshold {
		return false, 0.0
	}
	// Intentionally unclamped so matching leading trivia breaks 1.0 ties in the DP.
	if hasMatchingLeadingTrivia(u1, u2, r, r) {
		compositeScore += 0.01
	}
	return true, compositeScore
}

// precedingCallerCandidate returns the callee sibling or closest preceding non-punctuation
// sibling of node under parent, or nil if none exists.
func precedingCallerCandidate(node *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if node == nil || node.Parent == nil {
		return nil
	}
	for _, c := range node.Parent.Children {
		if c == node {
			continue
		}
		if fn := c.FieldName(); r.IsCalleeField(fn) || fn == "function" || fn == "name" {
			return c
		}
	}
	idx := node.ChildIndex()
	if idx <= 0 {
		return nil
	}
	for i := idx - 1; i >= 0; i-- {
		sib := node.Parent.Children[i]
		if sib == nil {
			continue
		}
		if (r != nil && (r.IsPunctuation(sib.Type) || r.IsOperatorLiteral(sib.Type))) ||
			(r == nil && (rules.IsPunctuation(sib.Type) || rules.IsOperatorLiteral(sib.Type))) {
			continue
		}
		return sib
	}
	return nil
}

// hasMappedPrecedingCaller reports whether u1 and u2 have preceding caller/anchor siblings
// that are mapped to each other in m.
func hasMappedPrecedingCaller(u1, u2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	prev1 := precedingCallerCandidate(u1, r)
	prev2 := precedingCallerCandidate(u2, r)
	if prev1 == nil || prev2 == nil || m == nil {
		return false
	}
	return m.Src()[prev1] == prev2
}

func hasUnmappedPeerWithName(parent *treesitter.ASTNode, name string, hasFn func(*treesitter.ASTNode) bool) bool {
	if parent == nil || name == "" || hasFn == nil {
		return false
	}
	return slices.ContainsFunc(parent.Children, func(c *treesitter.ASTNode) bool {
		return !hasFn(c) && getDeclarationName(c) == name
	})
}

// hasUnmappedPeerWithKey reports whether parent contains an unmapped child matching key.
func hasUnmappedPeerWithKey(parent *treesitter.ASTNode, key string, hasFn func(*treesitter.ASTNode) bool) bool {
	if parent == nil || key == "" || hasFn == nil {
		return false
	}
	return slices.ContainsFunc(parent.Children, func(c *treesitter.ASTNode) bool {
		return !hasFn(c) && getKeyLabel(c) == key
	})
}

// isEarlierMatchingDescendant reports whether k1 appears earlier in target than any other sibling key from parent.
func isEarlierMatchingDescendant(target *treesitter.ASTNode, k1 string, parent *treesitter.ASTNode) bool {
	if target == nil || k1 == "" || parent == nil {
		return false
	}
	otherKeys := make(map[string]bool, len(parent.Children))
	for _, sib := range parent.Children {
		if key := getKeyLabel(sib); key != "" && key != k1 {
			otherKeys[key] = true
		}
	}
	for _, d := range target.Descendants() {
		if d.Label == k1 {
			return true
		}
		if otherKeys[d.Label] {
			return false
		}
	}
	return false
}

// splitIdentifierWords splits an identifier by delimiters and camelCase boundaries into lowercase words.
func splitIdentifierWords(s string) []string {
	var words []string
	cur := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '_' || r == '-' || r == ':' || r == '.' {
			if len(cur) > 0 {
				words = append(words, strings.ToLower(string(cur)))
				cur = cur[:0]
			}
			continue
		}
		if len(cur) > 0 && unicode.IsUpper(r) && !unicode.IsUpper(cur[len(cur)-1]) {
			words = append(words, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		words = append(words, strings.ToLower(string(cur)))
	}
	return words
}

// identifierWordOverlap returns the Sørensen–Dice multiset coefficient between two word lists.
func identifierWordOverlap(w1, w2 []string) float64 {
	if len(w1) == 0 || len(w2) == 0 {
		return 0.0
	}
	counts := make(map[string]int, len(w2))
	for _, w := range w2 {
		counts[w]++
	}
	common := 0
	for _, w := range w1 {
		if counts[w] > 0 {
			common++
			counts[w]--
		}
	}
	return 2.0 * float64(common) / float64(len(w1)+len(w2))
}

// unmatchedSubstantiveChildren collects non-keyword, non-glue, non-punctuation children of t.
func unmatchedSubstantiveChildren(t *treesitter.ASTNode, hasFn func(*treesitter.ASTNode) bool, r *rules.Rules) []*treesitter.ASTNode {
	var out []*treesitter.ASTNode
	isPunct := func(s string) bool {
		return (r != nil && r.IsPunctuation(s)) || (r == nil && rules.IsPunctuation(s))
	}
	for _, c := range t.Children {
		if hasFn(c) {
			continue
		}
		if !c.IsOpaque && (c.IsKeyword || isGlueToken(c, r) || isPunct(c.Type) || isPunct(c.Label)) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func extractReceiverLabel(node *treesitter.ASTNode, r *rules.Rules) string {
	if node == nil {
		return ""
	}
	if node.Label != "" {
		return node.Label
	}
	for _, d := range node.Descendants() {
		if d.Label != "" && (r == nil || (!r.IsType(d.Type) && !r.IsPunctuation(d.Type) && !r.IsOperatorLiteral(d.Type))) {
			return d.Label
		}
	}
	return ""
}

// extractCalleeAndReceiver extracts the function/method name and object receiver from a call node.
func extractCalleeAndReceiver(n *treesitter.ASTNode, r *rules.Rules) (callee string, receiver string) {
	if n == nil || len(n.Children) == 0 {
		return "", ""
	}
	if r != nil {
		var calleeNode, recFieldNode *treesitter.ASTNode
		for _, c := range n.Children {
			fn := c.FieldName()
			if calleeNode == nil && r.IsCalleeField(fn) {
				calleeNode = c
			}
			if recFieldNode == nil && r.IsReceiverField(fn) {
				recFieldNode = c
			}
		}
		if recFieldNode != nil {
			receiver = extractReceiverLabel(recFieldNode, r)
		}
		if calleeNode != nil {
			var memberNode, recNode *treesitter.ASTNode
			for _, sc := range calleeNode.Children {
				sf := sc.FieldName()
				if r.IsMemberField(sf) {
					memberNode = sc
				} else if r.IsReceiverField(sf) {
					recNode = sc
				}
			}
			if memberNode != nil {
				callee = memberNode.Label
			} else if calleeNode.Label != "" {
				callee = calleeNode.Label
			}
			if recNode != nil && receiver == "" {
				receiver = extractReceiverLabel(recNode, r)
			}
			return callee, receiver
		}
	}
	argIdx := -1
	for i, c := range n.Children {
		if (r != nil && r.IsDelimitedContainer(c.Type)) || (r == nil && rules.IsDelimitedContainer(c.Type)) {
			argIdx = i
			break
		}
	}
	if argIdx > 0 {
		prev := n.Children[argIdx-1]
		if (r != nil && r.IsIdentifier(prev.Type)) || (r == nil && rules.IsIdentifier(prev.Type)) {
			callee = prev.Label
			if argIdx > 1 {
				for _, c := range n.Children[0].Descendants() {
					if c.Label != "" {
						receiver = c.Label
						break
					}
				}
				if receiver == "" {
					receiver = n.Children[0].Label
				}
			}
			return callee, receiver
		}
	}
	target := n.Children[0]
	if len(target.Children) > 0 {
		for _, c := range target.Children {
			if c.Label != "" {
				if receiver == "" {
					receiver = c.Label
				}
				callee = c.Label
			}
		}
		if receiver == callee {
			receiver = ""
		}
		return callee, receiver
	}
	return target.Label, ""
}

func leafDice(l1, l2 map[string]int, include func(string) bool) float64 {
	intersection, total1, total2 := 0, 0, 0
	for label, count1 := range l1 {
		if include != nil && !include(label) {
			continue
		}
		total1 += count1
		if count2, ok := l2[label]; ok {
			intersection += min(count1, count2)
		}
	}
	for label, count2 := range l2 {
		if include == nil || include(label) {
			total2 += count2
		}
	}
	if total1+total2 == 0 {
		return 0.0
	}
	return 2.0 * float64(intersection) / float64(total1+total2)
}

func substantiveLeafSimilarity(a, b *treesitter.ASTNode, r *rules.Rules) float64 {
	if a == nil || b == nil {
		return 0.0
	}
	return leafDice(a.LeafLabels(), b.LeafLabels(), func(label string) bool {
		return isSubstantiveLeaf(label, r)
	})
}

// substantiveLeafSimilarityExcludingTypes skips type annotations outside RHS
// expressions so renamed variables don't pair on type alone.
func substantiveLeafSimilarityExcludingTypes(a, b *treesitter.ASTNode, r *rules.Rules) float64 {
	if a == nil || b == nil {
		return 0.0
	}
	l1 := make(map[string]int)
	l2 := make(map[string]int)
	var collect func(n *treesitter.ASTNode, inValue bool, out map[string]int)
	collect = func(n *treesitter.ASTNode, inValue bool, out map[string]int) {
		if n == nil {
			return
		}
		fld := n.FieldName()
		if r != nil && !inValue && r.IsTypeField(fld) {
			return
		}
		if r != nil && r.IsAssignedValueField(fld) {
			inValue = true
		}
		if len(n.Children) == 0 {
			if isSubstantiveLeaf(n.Label, r) {
				out[n.Label]++
			}
			return
		}
		for _, ch := range n.Children {
			collect(ch, inValue, out)
		}
	}
	collect(a, false, l1)
	collect(b, false, l2)
	return leafDice(l1, l2, nil)
}

func isAssignmentStatement(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r == nil {
		r = rulesFor(n)
	}
	isAssign := func(typ string) bool {
		if r != nil {
			return r.IsAssignment(typ)
		}
		return rules.IsAssignment(typ)
	}
	if isAssign(n.Type) {
		return true
	}
	isStmt := (r != nil && r.IsStatement(n.Type)) || (r == nil && rules.IsStatement(n.Type))
	return isStmt && len(n.Children) == 1 && isAssign(n.Children[0].Type)
}

func hasSubstantiveTargetOverlap(lhs1, lhs2 []string, r *rules.Rules) bool {
	type targetEntry struct {
		name  string
		words []string
	}
	var targets2 []targetEntry
	for _, name2 := range lhs2 {
		if isSubstantiveLeaf(name2, r) {
			targets2 = append(targets2, targetEntry{name: name2, words: splitIdentifierWords(name2)})
		}
	}
	if len(targets2) == 0 {
		return false
	}
	for _, name1 := range lhs1 {
		if !isSubstantiveLeaf(name1, r) {
			continue
		}
		words1 := splitIdentifierWords(name1)
		for _, t2 := range targets2 {
			if name1 == t2.name || identifierWordOverlap(words1, t2.words) > 0 {
				return true
			}
		}
	}
	return false
}

// canMatchAssignments keeps two unrelated assignments from pairing up unless
// their LHS targets share a word or at least 30% of their substantive non-type tokens match.
func canMatchAssignments(src, dst *treesitter.ASTNode, r *rules.Rules) bool {
	if src == nil || dst == nil {
		return false
	}
	if r == nil {
		r = cmp.Or(rulesFor(src), rulesFor(dst))
	}
	if hasSubstantiveTargetOverlap(getAssignmentTargetNames(src, r), getAssignmentTargetNames(dst, r), r) {
		return true
	}
	return substantiveLeafSimilarityExcludingTypes(src, dst, r) >= 0.30
}

func isSubstantiveLeaf(label string, r *rules.Rules) bool {
	if !hasWordChar(label) && !isQuotedLiteral(label) {
		return false
	}
	unquoted := Unquote(label)
	if unquoted == "" {
		return false
	}
	isStop := func(s string) bool {
		if r != nil {
			return r.IsKeyword(s, s) || r.IsSentinel(s) || r.IsPunctuation(s) || r.IsOperatorLiteral(s)
		}
		return rules.IsKeyword(s, s) || rules.IsSentinel(s) || rules.IsPunctuation(s) || rules.IsOperatorLiteral(s)
	}
	if isStop(unquoted) {
		return false
	}
	switch unquoted {
	case "0", "1", "self", "this":
		return false
	}
	return true
}

func unmatchedChildren(t *treesitter.ASTNode, hasFn func(*treesitter.ASTNode) bool) []*treesitter.ASTNode {
	var out []*treesitter.ASTNode
	for _, c := range t.Children {
		if !hasFn(c) {
			out = append(out, c)
		}
	}
	return out
}

// unmatchedMatchableChildren returns unmatched children of t excluding contentless
// leaf statements, which are paired separately by preceding-sibling anchoring.
func unmatchedMatchableChildren(t *treesitter.ASTNode, hasFn func(*treesitter.ASTNode) bool, r *rules.Rules) []*treesitter.ASTNode {
	var out []*treesitter.ASTNode
	for _, c := range t.Children {
		if !hasFn(c) && !isContentlessLeafStatement(c, r) {
			out = append(out, c)
		}
	}
	return out
}

// isContentlessLeafStatement reports whether n is a childless, labelless
// statement or scaffolding node (such as an empty_statement `;` in Rust/JS/Go)
// that carries no independent semantic identity.
func isContentlessLeafStatement(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || len(n.Children) > 0 || n.Label != "" || n.IsKeyword {
		return false
	}
	if isBlockNode(n, r) || isDelimitedContainerNode(n, r) {
		return false
	}
	scaffolding := (r != nil && r.IsScaffolding(n.Type)) || (r == nil && n.IsScaffolding())
	return isStatementNode(n, r) || scaffolding
}

// recoverAnchoredEmptyStatements pairs contentless leaf statements under t1
// when their immediately preceding sibling is already matched. If requiredDstParent
// is non-nil, the partner's preceding sibling must live directly under it.
func recoverAnchoredEmptyStatements(t1, requiredDstParent *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || m == nil {
		return
	}
	for i := 1; i < len(t1.Children); i++ {
		c1 := t1.Children[i]
		if m.Has(c1) || !isContentlessLeafStatement(c1, r) {
			continue
		}
		prev1 := t1.Children[i-1]
		prev2 := m.Src()[prev1]
		if prev2 == nil || prev2.Parent == nil {
			continue
		}
		if requiredDstParent != nil && prev2.Parent != requiredDstParent {
			continue
		}
		j := prev2.ChildIndex()
		if j < 0 || j+1 >= len(prev2.Parent.Children) {
			continue
		}
		c2 := prev2.Parent.Children[j+1]
		if m.HasDst(c2) || !Isomorphic(c1, c2) {
			continue
		}
		if treesitter.IsMutuallyExclusiveField(c1.FieldName(), c2.FieldName()) {
			continue
		}
		m.Add(c1, c2)
	}
}

// recoverPrecedingSiblingEmptyStatements pairs remaining contentless leaf
// statements across the tree whose immediately preceding sibling is matched
// (including statements that moved to another container).
func recoverPrecedingSiblingEmptyStatements(t1Root *treesitter.ASTNode, m *Mapping) {
	if t1Root == nil || m == nil {
		return
	}
	r := rulesFor(t1Root)
	for _, t1 := range t1Root.PreOrder() {
		recoverAnchoredEmptyStatements(t1, nil, m, r)
	}
}

func uniqueTypePairs(
	uc1, uc2 []*treesitter.ASTNode,
	m *Mapping,
) [][2]*treesitter.ASTNode {
	count1 := make(map[string][]*treesitter.ASTNode)
	count2 := make(map[string][]*treesitter.ASTNode)
	for _, c := range uc1 {
		count1[c.Type] = append(count1[c.Type], c)
	}
	for _, c := range uc2 {
		count2[c.Type] = append(count2[c.Type], c)
	}

	seen := make(map[string]bool)
	var pairs [][2]*treesitter.ASTNode
	for _, c := range uc1 {
		typ := c.Type
		if seen[typ] {
			continue
		}
		seen[typ] = true
		nodes1 := count1[typ]
		nodes2 := count2[typ]
		if len(nodes1) == 1 && len(nodes2) == 1 && CompatiblePairRoles(nodes1[0], nodes2[0]) {
			if treesitter.IsMutuallyExclusiveField(nodes1[0].FieldName(), nodes2[0].FieldName()) {
				continue
			}
			n1, n2 := nodes1[0], nodes2[0]
			if (n1.IsOpaque || n2.IsOpaque) && (!n1.IsOpaque || !n2.IsOpaque || n1.Label != n2.Label) {
				continue
			}
			p1, p2 := n1.Parent, n2.Parent
			r := rulesFor(n1)
			if (r != nil && r.IsExpression(n1.Type)) || (r == nil && rules.IsExpression(n1.Type)) {
				if cand1 := findUnwrappedExpressionCandidate(n1, n2, m, r); cand1 != nil {
					n1 = cand1
				} else if cand2 := findUnwrappedDstExpressionCandidate(n1, n2, m, r); cand2 != nil {
					n2 = cand2
				}
			}

			hasSiblingConflict := m != nil &&
				((p1 != nil && !isBlockLikeContainer(p1) && hasForeignSiblingDescendant(n2, p1, nodes1[0], m.Dst())) ||
					(p2 != nil && !isBlockLikeContainer(p2) && hasForeignSiblingDescendant(n1, p2, nodes2[0], m.Src())))
			if hasSiblingConflict {
				continue
			}

			isDecl := (r != nil && (r.IsDeclaration(n1.Type) || r.IsLocalVarDeclaration(n1.Type) || r.IsImport(n1.Type))) ||
				(r == nil && (rules.IsDeclaration(n1.Type) || rules.IsLocalVarDeclaration(n1.Type) || rules.IsImport(n1.Type)))
			if isDecl && !canMatchDeclarations(n1, n2, m, r) {
				continue
			}
			if !isDecl && isAssignmentStatement(n1, r) && isAssignmentStatement(n2, r) && !canMatchAssignments(n1, n2, r) {
				continue
			}
			isStmt := ((r != nil && r.IsStatement(n1.Type)) || (r == nil && rules.IsStatement(n1.Type))) && !isDecl
			diceSrc := 0.0
			if m != nil {
				diceSrc = m.DiceSrc(n1, n2)
			}
			// Skip body-bearing statements (like if/for) when headers don't match and no children are mapped yet.
			hasBodyBlock := findBodyBlock(n1, r) != nil && findBodyBlock(n2, r) != nil
			if isStmt && hasBodyBlock && !isomorphicHeader(n1, n2, r) && !labelIsomorphic(n1, n2) && diceSrc == 0.0 {
				continue
			}
			// Never let a hollow outer control-flow guard steal an inner construct in SimpleRecovery.
			cf1, cf2 := n1, n2
			if r != nil && r.IsExpressionStatement(cf1.Type) && r.IsExpressionStatement(cf2.Type) {
				cf1 = unwrapTransparentWrapper(statementPrimaryChild(cf1, r), r)
				cf2 = unwrapTransparentWrapper(statementPrimaryChild(cf2, r), r)
			}
			if hasHollowEnclosingControlFlow(cf1, cf2, m, r) {
				continue
			}
			isCall := (r != nil && r.IsCall(n1.Type)) || (r == nil && rules.IsCall(n1.Type))
			isPair := (r != nil && r.IsPair(n1.Type))
			isDelimitedContainer := p1 != nil && ((r != nil && r.IsDelimitedContainer(p1.Type)) || (r == nil && rules.IsDelimitedContainer(p1.Type)))
			if isDelimitedContainer && isCall {
				callee1, rec1 := extractCalleeAndReceiver(n1, r)
				callee2, rec2 := extractCalleeAndReceiver(n2, r)
				if !calleesCompatible(callee1, callee2) && (rec1 == "" || rec1 != rec2) {
					continue
				}
			} else if r != nil {
				if c1, c2 := primaryCall(n1, r), primaryCall(n2, r); c1 != nil && c2 != nil &&
					crossesMappedSibling(nodes1[0], nodes2[0], nodes1[0].ChildIndex(), nodes2[0].ChildIndex(), m) {
					callee1, _ := extractCalleeAndReceiver(c1, r)
					callee2, _ := extractCalleeAndReceiver(c2, r)
					if !calleesCompatible(callee1, callee2) && callArgLeafSimilarity(c1, c2, r) == 0 {
						continue
					}
				}
			}
			if isPair {
				k1 := getKeyLabel(n1)
				k2 := getKeyLabel(n2)
				if k1 != "" && k2 != "" && k1 != k2 {
					words1 := splitIdentifierWords(k1)
					words2 := splitIdentifierWords(k2)
					overlap := identifierWordOverlap(words1, words2)
					if overlap < 0.50 {
						n2Leaves := n2.LeafLabels()
						n1Leaves := n1.LeafLabels()
						if n2Leaves[k1] == 0 && n1Leaves[k2] == 0 {
							continue
						}
					}
				}
			}
			// Only pair empty delimited containers with other empty ones;
			// otherwise the check below lets one-sided empties slip through.
			if (r != nil && r.IsDelimitedContainer(n1.Type)) || (r == nil && rules.IsDelimitedContainer(n1.Type)) {
				if (len(n1.Children) == 0) != (len(n2.Children) == 0) {
					continue
				}
			}
			// Don't pair solitary identifiers with completely different names;
			// otherwise rewritten chains glue unrelated methods together.
			isID := (r != nil && r.IsIdentifier(n1.Type)) || (r == nil && rules.IsIdentifier(n1.Type))
			if isID && len(n1.Children) == 0 && len(n2.Children) == 0 {
				if n1.Label == "" || n2.Label == "" {
					continue
				}
				if n1.Label != n2.Label && identifierWordOverlap(splitIdentifierWords(n1.Label), splitIdentifierWords(n2.Label)) == 0 {
					continue
				}
			}
			if len(n1.Children) > 0 && len(n2.Children) > 0 {
				labels1 := n1.LeafLabels()
				labels2 := n2.LeafLabels()
				isDeclaration := isDecl
				isWrapper := ((r != nil && r.IsWrapper(n1.Type)) || (r == nil && rules.IsWrapper(n1.Type))) && !isDeclaration
				if !isWrapper {
					overlap := 0
					semanticOverlap := 0
					total1 := 0
					for k, v1 := range labels1 {
						total1 += v1
						if v2, ok := labels2[k]; ok {
							matched := min(v1, v2)
							overlap += matched
							isKw := (r != nil && r.IsKeyword(k, k)) || (r == nil && rules.IsKeyword(k, k))
							isPunct := (r != nil && (r.IsPunctuation(k) || r.IsOperatorLiteral(k))) ||
								(r == nil && (rules.IsPunctuation(k) || rules.IsOperatorLiteral(k)))
							if !isKw && !isPunct && k != "=" && k != ":=" && k != "*" && k != "&" {
								semanticOverlap += matched
							}
						}
					}
					total2 := 0
					for _, v2 := range labels2 {
						total2 += v2
					}
					isContainer := isDeclaration || hasBlockDescendant(n1, r) || hasBlockDescendant(n2, r)

					minRatio := 0.25
					var ratio float64
					if isContainer {
						denom := total1 + total2
						if denom == 0 {
							continue
						}
						minRatio = 0.50
						ratio = float64(2*overlap) / float64(denom)
					} else {
						denom := min(total1, total2)
						if denom == 0 {
							continue
						}
						ratio = float64(overlap) / float64(denom)
					}
					if ratio < minRatio {
						continue
					}
					tag1 := getTagName(n1)
					tag2 := getTagName(n2)
					if tag1 != "" && tag2 != "" && tag1 != tag2 {
						continue
					}
					if semanticOverlap == 0 && (isDeclaration || tag1 != "" || tag2 != "") {
						continue
					}
				}
			}
			pairs = append(pairs, [2]*treesitter.ASTNode{n1, n2})
		}
	}
	return pairs
}

// recoverBlockStatements pairs unmatched statements in the same block by matching
// the variables they assign to.
func recoverBlockStatements(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || t2 == nil || m == nil {
		return
	}
	if r == nil {
		r = rulesFor(t1)
	}
	isBlock1 := (r != nil && r.IsBlock(t1.Type)) || (r == nil && rules.IsBlock(t1.Type))
	isBlock2 := (r != nil && r.IsBlock(t2.Type)) || (r == nil && rules.IsBlock(t2.Type))
	if !isBlock1 || !isBlock2 {
		return
	}

	unmappedSrc := make([]*treesitter.ASTNode, 0, len(t1.Children))
	for _, c := range t1.Children {
		if !m.Has(c) && isStatementOrDecl(c, r) {
			unmappedSrc = append(unmappedSrc, c)
		}
	}

	unmappedDst := make([]*treesitter.ASTNode, 0, len(t2.Children))
	for _, c := range t2.Children {
		if !m.HasDst(c) && isStatementOrDecl(c, r) {
			unmappedDst = append(unmappedDst, c)
		}
	}

	if len(unmappedSrc) == 0 || len(unmappedDst) == 0 {
		return
	}

	// Cache extracted assignment target names per statement to avoid quadratic re-traversal.
	targetNames := make(map[*treesitter.ASTNode][]string, len(unmappedSrc)+len(unmappedDst))
	srcByTarget := make(map[string][]*treesitter.ASTNode)
	for _, sc := range unmappedSrc {
		names := getAssignmentTargetNames(sc, r)
		targetNames[sc] = names
		for _, name := range names {
			srcByTarget[name] = append(srcByTarget[name], sc)
		}
	}
	dstByTarget := make(map[string][]*treesitter.ASTNode)
	for _, dc := range unmappedDst {
		names := getAssignmentTargetNames(dc, r)
		targetNames[dc] = names
		for _, name := range names {
			dstByTarget[name] = append(dstByTarget[name], dc)
		}
	}

	// Pass 1: match statements that assign to the same variable, as long as that name is unique in the block.
	// Sort target names deterministically to prevent randomized Go map iteration order from altering pairings.
	for _, name := range slices.Sorted(maps.Keys(srcByTarget)) {
		srcList := srcByTarget[name]
		dstList := dstByTarget[name]
		if len(srcList) == 1 && len(dstList) == 1 {
			sc, dc := srcList[0], dstList[0]
			if !m.Has(sc) && !m.HasDst(dc) && (TypesMatch(sc.Type, dc.Type, r) || isAssignToLocalVarPair(sc, dc, r)) {
				m.Add(sc, dc)
				Recover(sc, dc, m)
			}
		}
	}

	remainingSrc := slices.DeleteFunc(unmappedSrc, m.Has)
	remainingDst := slices.DeleteFunc(unmappedDst, m.HasDst)

	if len(remainingSrc) == 0 || len(remainingDst) == 0 {
		return
	}

	// Pass 2: pair any remaining statements in order if they write to the same variable.
	dstIdx := 0
	for _, sc := range remainingSrc {
		if m.Has(sc) {
			continue
		}
		names1 := targetNames[sc]
		if len(names1) == 0 {
			continue
		}
		var bestDst *treesitter.ASTNode
		bestDstIdx := -1
		bestScore := 0.0

		for j := dstIdx; j < len(remainingDst); j++ {
			dc := remainingDst[j]
			if m.HasDst(dc) || (!TypesMatch(sc.Type, dc.Type, r) && !isAssignToLocalVarPair(sc, dc, r)) {
				continue
			}

			names2 := targetNames[dc]
			if len(names2) == 0 {
				continue
			}

			if slices.ContainsFunc(names1, func(n1 string) bool { return slices.Contains(names2, n1) }) {
				score := 10.0 + LeafSimilarity(sc, dc)
				if score > bestScore {
					bestScore = score
					bestDst = dc
					bestDstIdx = j
				}
			}
		}

		if bestDst != nil {
			m.Add(sc, bestDst)
			Recover(sc, bestDst, m)
			dstIdx = bestDstIdx + 1
		}
	}
}

// recoverEquivalentCallStatements pairs unmatched calls inside a block across
// equivalent call forms (e.g. Rust macro_invocation or Zig builtin_function vs
// call_expression). It runs after LCSStructure because StructureIsomorphic requires
// exact node types. Candidates need substantive leaf similarity >= 0.50, and a 2D
// monotonic DP prefers compatible callees so a weaker earlier call cannot steal
// a stronger match later in the block.
func recoverEquivalentCallStatements(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || t2 == nil || m == nil || r == nil {
		return
	}
	type callEntry struct {
		stmt *treesitter.ASTNode
		call *treesitter.ASTNode
		idx  int
	}
	var srcCalls, dstCalls []callEntry
	for i, c := range t1.Children {
		if m.Has(c) {
			continue
		}
		if call := primaryCall(c, r); call != nil {
			srcCalls = append(srcCalls, callEntry{stmt: c, call: call, idx: i})
		}
	}
	for j, c := range t2.Children {
		if m.HasDst(c) {
			continue
		}
		if call := primaryCall(c, r); call != nil {
			dstCalls = append(dstCalls, callEntry{stmt: c, call: call, idx: j})
		}
	}
	n, k := len(srcCalls), len(dstCalls)
	if n == 0 || k == 0 {
		return
	}

	stride := k + 1
	dp := make([]float64, (n+1)*stride)
	matchScore := make([]float64, n*k)
	for i := range n {
		s := srcCalls[i]
		callee1, _ := extractCalleeAndReceiver(s.call, r)
		for j := range k {
			d := dstCalls[j]
			if s.call.Type == d.call.Type || !TypesMatch(s.call.Type, d.call.Type, r) {
				continue
			}
			// Reject only when an already-mapped inner call points outside the candidate partner;
			// TopDown often matches an inner macro/call before this pass pairs the outer statements.
			if mapped := m.Src()[s.call]; mapped != nil && mapped != d.stmt && !d.stmt.Contains(mapped) {
				continue
			}
			if mapped := m.Dst()[d.call]; mapped != nil && mapped != s.stmt && !s.stmt.Contains(mapped) {
				continue
			}
			if crossesMappedSibling(s.stmt, d.stmt, s.idx, d.idx, m) {
				continue
			}
			if hasForeignSiblingDescendant(d.stmt, t1, s.stmt, m.Dst()) ||
				hasForeignSiblingDescendant(s.stmt, t2, d.stmt, m.Src()) {
				continue
			}
			sim := substantiveLeafSimilarity(s.call, d.call, r)
			if sim < 0.50 {
				continue
			}
			callee2, _ := extractCalleeAndReceiver(d.call, r)
			weight := sim
			if calleesCompatible(callee1, callee2) {
				weight += 1.0
			}
			matchScore[i*k+j] = weight
		}
	}

	for i := 1; i <= n; i++ {
		for j := 1; j <= k; j++ {
			best := max(dp[(i-1)*stride+j], dp[i*stride+(j-1)])
			if w := matchScore[(i-1)*k+(j-1)]; w > 0 {
				best = max(best, dp[(i-1)*stride+(j-1)]+w)
			}
			dp[i*stride+j] = best
		}
	}

	type pair struct{ i, j int }
	var matched []pair
	for i, j := n, k; i > 0 && j > 0; {
		w := matchScore[(i-1)*k+(j-1)]
		if w > 0 && dp[i*stride+j] == dp[(i-1)*stride+(j-1)]+w {
			matched = append(matched, pair{i: i - 1, j: j - 1})
			i--
			j--
		} else if dp[(i-1)*stride+j] >= dp[i*stride+(j-1)] {
			i--
		} else {
			j--
		}
	}
	slices.Reverse(matched)
	for _, p := range matched {
		s, d := srcCalls[p.i], dstCalls[p.j]
		if TypesMatch(s.stmt.Type, d.stmt.Type, r) {
			if !m.Has(s.stmt) && !m.HasDst(d.stmt) {
				m.Add(s.stmt, d.stmt)
				Recover(s.stmt, d.stmt, m)
			}
		} else if !m.Has(s.call) && !m.HasDst(d.call) {
			m.Add(s.call, d.call)
			Recover(s.call, d.call, m)
		}
	}
}

// recoverBlockWrappedStatements pairs unmatched statements across block braces inside
// matched case clauses (like `pat => expr` vs `pat => { expr }`).
func recoverBlockWrappedStatements(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || t2 == nil || m == nil {
		return
	}
	if r == nil {
		r = rulesFor(t1)
	}

	isCaseClause := (r != nil && (r.IsCaseClause(t1.Type) || r.IsCaseClause(t2.Type))) ||
		(r == nil && (rules.IsCaseClause(t1.Type) || rules.IsCaseClause(t2.Type)))
	if !isCaseClause {
		return
	}

	uc1 := unmatchedSubstantiveChildren(t1, m.Has, r)
	uc2 := unmatchedSubstantiveChildren(t2, m.HasDst, r)
	if len(uc1) == 0 || len(uc2) == 0 {
		return
	}

	// Old side is a bare statement, new side wraps it in a block.
	for _, c1 := range uc1 {
		if isBlockNode(c1, r) || m.Has(c1) {
			continue
		}
		for _, c2 := range uc2 {
			if !isBlockNode(c2, r) || m.HasDst(c2) {
				continue
			}
			inner2 := unwrapSingleStatementBlock(c2, r)
			if inner2 == nil || m.HasDst(inner2) {
				continue
			}
			target2 := inner2
			if r != nil && (r.IsExpressionStatement(inner2.Type) || r.IsWrapper(inner2.Type)) && len(inner2.Children) > 0 {
				first := inner2.Children[0]
				if TypesMatch(c1.Type, first.Type, r) {
					target2 = first
				}
			}
			if m.HasDst(target2) {
				continue
			}
			if (TypesMatch(c1.Type, target2.Type, r) || CompatiblePairRoles(c1, target2)) &&
				(LeafSimilarity(c1, target2) >= 0.40 || m.DiceSrc(c1, target2) >= 0.40) {
				m.Add(c1, target2)
				Recover(c1, target2, m)
				break
			}
		}
	}

	// Old side has a block, new side unwrapped it into a bare statement.
	for _, c1 := range uc1 {
		if !isBlockNode(c1, r) || m.Has(c1) {
			continue
		}
		inner1 := unwrapSingleStatementBlock(c1, r)
		if inner1 == nil || m.Has(inner1) {
			continue
		}
		target1 := inner1
		for _, c2 := range uc2 {
			if isBlockNode(c2, r) || m.HasDst(c2) {
				continue
			}
			currTarget := target1
			if r != nil && (r.IsExpressionStatement(inner1.Type) || r.IsWrapper(inner1.Type)) && len(inner1.Children) > 0 {
				first := inner1.Children[0]
				if TypesMatch(first.Type, c2.Type, r) {
					currTarget = first
				}
			}
			if m.Has(currTarget) {
				continue
			}
			if (TypesMatch(currTarget.Type, c2.Type, r) || CompatiblePairRoles(currTarget, c2)) &&
				(LeafSimilarity(currTarget, c2) >= 0.40 || m.DiceSrc(currTarget, c2) >= 0.40) {
				m.Add(currTarget, c2)
				Recover(currTarget, c2, m)
				break
			}
		}
	}
}

// unwrapSingleStatementBlock returns the single substantive statement or expression
// inside block b, or nil if b contains zero or multiple substantive children.
func unwrapSingleStatementBlock(b *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if b == nil {
		return nil
	}
	var target *treesitter.ASTNode
	for _, c := range b.Children {
		if c.IsKeyword || isGlueToken(c, r) {
			continue
		}
		if (r != nil && (r.IsPunctuation(c.Type) || r.IsOperatorLiteral(c.Type))) ||
			(r == nil && (rules.IsPunctuation(c.Type) || rules.IsOperatorLiteral(c.Type))) {
			continue
		}
		if target != nil {
			return nil // More than one substantive child.
		}
		target = c
	}
	return target
}

// hasBlockDescendant reports whether n or any descendant in its subtree is a block node.
func hasBlockDescendant(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if isBlockNode(n, r) {
		return true
	}
	if n.Index != nil && n.PreSize > 0 {
		for _, d := range n.Index.Nodes[n.ID+1 : n.ID+n.PreSize] {
			if isBlockNode(d, r) {
				return true
			}
		}
		return false
	}
	for _, c := range n.Children {
		if hasBlockDescendant(c, r) {
			return true
		}
	}
	return false
}

// isExpressionUnwrapBoundary reports whether c is a block, closure, statement, or
// declaration boundary that expression unwrapping must not descend into.
func isExpressionUnwrapBoundary(c *treesitter.ASTNode, r *rules.Rules) bool {
	if c == nil {
		return false
	}
	if r == nil {
		r = rulesFor(c)
	}
	if r != nil {
		return r.IsBlock(c.Type) || r.IsClosure(c.Type) || r.IsStatement(c.Type) || r.IsDeclaration(c.Type)
	}
	return rules.IsBlock(c.Type) || rules.IsClosure(c.Type) || rules.IsStatement(c.Type) || rules.IsDeclaration(c.Type)
}

// isBlockLikeContainer reports whether p is a block, declaration, or file root
// where multiple sibling constructs naturally coexist without sibling absorption conflicts.
func isBlockLikeContainer(p *treesitter.ASTNode) bool {
	if p == nil {
		return false
	}
	pr := rulesFor(p)
	if pr != nil {
		return pr.IsBlock(p.Type) || pr.IsDeclaration(p.Type) || p.Type == pr.DefaultRootType()
	}
	return rules.IsBlock(p.Type) || rules.IsDeclaration(p.Type)
}

// findUnwrappedExpressionCandidate searches compound for an inner expression
// that matches target better than compound's root. Without this, uniqueTypePairs
// binds to the outer || or && instead of the specific arm being checked.
func findUnwrappedExpressionCandidate(
	compound, target *treesitter.ASTNode,
	m *Mapping,
	r *rules.Rules,
) *treesitter.ASTNode {
	hasFn := func(d *treesitter.ASTNode) bool { return m != nil && m.Has(d) }
	typesMatchFn := func(d *treesitter.ASTNode) bool {
		return TypesMatch(d.Type, target.Type, r) && CompatiblePairRoles(d, target)
	}
	commonFn := func(d *treesitter.ASTNode) bool { return m != nil && hasCommonDescendant(d, target, m) }
	mismatchFn := func(d *treesitter.ASTNode) bool { return hasCrossSideOperatorMismatch(d, target, m, r) }
	return findBestExpressionMatch(compound, target, r, hasFn, typesMatchFn, commonFn, mismatchFn)
}

// findUnwrappedDstExpressionCandidate mirrors findUnwrappedExpressionCandidate
// when the compound expression is on dst instead of src.
func findUnwrappedDstExpressionCandidate(
	target, compound *treesitter.ASTNode,
	m *Mapping,
	r *rules.Rules,
) *treesitter.ASTNode {
	hasFn := func(d *treesitter.ASTNode) bool { return m != nil && m.HasDst(d) }
	typesMatchFn := func(d *treesitter.ASTNode) bool {
		return TypesMatch(target.Type, d.Type, r) && CompatiblePairRoles(target, d)
	}
	commonFn := func(d *treesitter.ASTNode) bool { return m != nil && hasCommonDescendant(target, d, m) }
	mismatchFn := func(d *treesitter.ASTNode) bool { return hasCrossSideOperatorMismatch(target, d, m, r) }
	return findBestExpressionMatch(compound, target, r, hasFn, typesMatchFn, commonFn, mismatchFn)
}

// findBestExpressionMatch picks the descendant in compound that best matches
// target by same-operator multiset Dice overlap. It skips mapped nodes,
// rejects structural mismatches, enforces a per-chain minOverlap floor, stops
// descending into same-operator descendants of a partial chain that doesn't
// cover all target leaves, and boosts candidates sharing mapped nodes.
func findBestExpressionMatch(
	compound, target *treesitter.ASTNode,
	r *rules.Rules,
	hasFn func(*treesitter.ASTNode) bool,
	typesMatchFn func(*treesitter.ASTNode) bool,
	commonFn func(*treesitter.ASTNode) bool,
	mismatchFn func(*treesitter.ASTNode) bool,
) *treesitter.ASTNode {
	if compound == nil || target == nil {
		return nil
	}
	targetOp := getOperatorNode(target, r)
	compoundOp := getOperatorNode(compound, r)

	// Only unwrap compound expressions when target has a concrete operator
	// and compound has an operator to inspect.
	if targetOp == nil || targetOp.Label == "" || compoundOp == nil {
		return nil
	}

	// If compound shares target's operator and isn't deeper,
	// compound itself is already the closest possible match.
	if targetOp.Label == compoundOp.Label && Height(compound) <= Height(target) {
		return nil
	}

	targetLabels := target.LeafLabels()
	totalTarget := sumLeafCounts(targetLabels)
	scoreNode := func(node *treesitter.ASTNode, overlap, total int) float64 {
		score := float64(2*overlap) / float64(total+totalTarget)
		if commonFn(node) {
			score += 10.0
		}
		return score
	}
	// Same operator on both sides: don't unwrap to a piece that drops leaves
	// compound shares with target (e.g. don't pick c && a over (c && a) && b
	// inside ((c && a) && b) && d).
	rootMinOverlap := 0
	rootBlockSameOp := false
	var bestCandidate *treesitter.ASTNode
	bestScore := 0.0
	if targetOp.Label == compoundOp.Label {
		compoundLabels := compound.LeafLabels()
		rootMinOverlap = leafOverlap(compoundLabels, targetLabels)
		rootBlockSameOp = rootMinOverlap < totalTarget
		if rootMinOverlap > 0 {
			if totalC := sumLeafCounts(compoundLabels); totalC+totalTarget > 0 {
				bestScore = scoreNode(compound, rootMinOverlap, totalC)
			}
		}
	}

	var search func(curr *treesitter.ASTNode, minOverlap int, blockSameOp bool)
	search = func(curr *treesitter.ASTNode, minOverlap int, blockSameOp bool) {
		for _, d := range curr.Children {
			if isExpressionUnwrapBoundary(d, r) {
				continue
			}
			dOp := getOperatorNode(d, r)
			isSameOp := dOp != nil && dOp.Label == targetOp.Label
			if isSameOp && blockSameOp {
				continue
			}
			eligible := !hasFn(d) && typesMatchFn(d)
			if eligible && mismatchFn != nil && mismatchFn(d) {
				continue
			}
			childMin := minOverlap
			childBlock := blockSameOp
			if isSameOp {
				dLabels := d.LeafLabels()
				overlap := leafOverlap(dLabels, targetLabels)
				if childMin == 0 {
					childMin = overlap
				}
				childBlock = overlap < totalTarget
				if eligible && overlap > 0 && overlap >= minOverlap {
					if totalD := sumLeafCounts(dLabels); totalD+totalTarget > 0 {
						score := scoreNode(d, overlap, totalD)
						if score > bestScore {
							bestScore = score
							bestCandidate = d
						}
					}
				}
			}
			search(d, childMin, childBlock)
		}
	}
	search(compound, rootMinOverlap, rootBlockSameOp)

	return bestCandidate
}

func sumLeafCounts(labels map[string]int) int {
	total := 0
	for _, v := range labels {
		total += v
	}
	return total
}

func leafOverlap(a, b map[string]int) int {
	overlap := 0
	for k, vA := range a {
		if vB, ok := b[k]; ok {
			overlap += min(vA, vB)
		}
	}
	return overlap
}

// matchIntroducingKeywords pairs keywords like "else" or "catch" that sit
// immediately before an already-matched sibling block, even when re-nesting
// changed one side's parent container.
func matchIntroducingKeywords(t1, t2 *treesitter.ASTNode, m *Mapping) {
	for idx2, c2 := range t2.Children {
		if idx2 == 0 {
			continue
		}
		c1 := m.Dst()[c2]
		if c1 == nil || c1.Parent == nil {
			continue
		}
		idx1 := c1.ChildIndex()
		if idx1 == 0 {
			continue
		}
		prev1 := c1.Parent.Children[idx1-1]
		prev2 := t2.Children[idx2-1]
		if !m.Has(prev1) && !m.HasDst(prev2) && prev1.Label == prev2.Label && prev1.Type == prev2.Type && (prev1.IsKeyword || prev2.IsKeyword) {
			m.Add(prev1, prev2)
		}
	}
	for idx1, c1 := range t1.Children {
		if idx1 == 0 {
			continue
		}
		c2 := m.Src()[c1]
		if c2 == nil || c2.Parent == nil {
			continue
		}
		idx2 := c2.ChildIndex()
		if idx2 == 0 {
			continue
		}
		prev1 := t1.Children[idx1-1]
		prev2 := c2.Parent.Children[idx2-1]
		if !m.Has(prev1) && !m.HasDst(prev2) && prev1.Label == prev2.Label && prev1.Type == prev2.Type && (prev1.IsKeyword || prev2.IsKeyword) {
			m.Add(prev1, prev2)
		}
	}
}

// isomorphicHeader checks if two statements share matching headers or conditions,
// ignoring their executable body blocks.
func isomorphicHeader(n1, n2 *treesitter.ASTNode, rOpt ...*rules.Rules) bool {
	if n1 == nil || n2 == nil {
		return false
	}
	var r *rules.Rules
	if len(rOpt) > 0 {
		r = rOpt[0]
	}
	r = cmp.Or(r, rulesFor(n1))
	if !TypesMatch(n1.Type, n2.Type, r) {
		return false
	}
	cond1 := n1.ChildByFieldName("condition")
	cond2 := n2.ChildByFieldName("condition")
	if cond1 != nil && cond2 != nil {
		if Isomorphic(cond1, cond2) {
			hasSemantic := slices.ContainsFunc(cond1.Leaves(), func(leaf *treesitter.ASTNode) bool {
				if r != nil {
					return !r.IsPunctuation(leaf.Type) && !r.IsOperatorLiteral(leaf.Type)
				}
				return !rules.IsPunctuation(leaf.Type) && !rules.IsOperatorLiteral(leaf.Type)
			})
			if hasSemantic {
				return true
			}
		}
	}
	body1 := findBodyBlock(n1, r)
	body2 := findBodyBlock(n2, r)
	if body1 == nil || body2 == nil {
		return false
	}
	var h1, h2 []*treesitter.ASTNode
	for _, c := range n1.Children {
		if c != body1 && !isBlockNode(c, r) {
			h1 = append(h1, c)
		}
	}
	for _, c := range n2.Children {
		if c != body2 && !isBlockNode(c, r) {
			h2 = append(h2, c)
		}
	}
	if len(h1) == 0 || len(h1) != len(h2) {
		return false
	}
	hasSemantic := false
	for i := range h1 {
		if !Isomorphic(h1[i], h2[i]) {
			return false
		}
		isPunct := (r != nil && (r.IsPunctuation(h1[i].Type) || r.IsOperatorLiteral(h1[i].Type))) ||
			(r == nil && (rules.IsPunctuation(h1[i].Type) || rules.IsOperatorLiteral(h1[i].Type)))
		if !h1[i].IsKeyword && !isPunct {
			hasSemantic = true
		}
	}
	return hasSemantic
}

// labelIsomorphic checks if two nodes share the same label or identical AST structure.
func labelIsomorphic(n1, n2 *treesitter.ASTNode) bool {
	if n1 == nil || n2 == nil {
		return false
	}
	if n1.Label != "" && n2.Label != "" {
		return n1.Label == n2.Label
	}
	return Isomorphic(n1, n2)
}
