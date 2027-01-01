package engine

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// BottomUp pairs unmatched container nodes in post-order when they share matched
// children, running recovery on newly matched blocks.
func BottomUp(
	t1Root, t2Root *treesitter.ASTNode,
	m *Mapping,
	minDice float64,
) {
	for _, t1 := range t1Root.PostOrder() {
		if t1 == t1Root {
			if !m.Has(t1) && !m.HasDst(t2Root) {
				m.Add(t1, t2Root)
			}
			t2 := m.Src()[t1]
			if t2 != nil && hasUnmappedChild(t1, m.Has) && hasUnmappedChild(t2, m.HasDst) {
				Recover(t1, t2, m)
			}
			break
		}

		if m.Has(t1) {
			t2 := m.Src()[t1]
			if t2 != nil && hasUnmappedChild(t1, m.Has) && hasUnmappedChild(t2, m.HasDst) {
				Recover(t1, t2, m)
			}
			continue
		}

		if len(t1.Children) == 0 {
			continue
		}

		r := rulesFor(t1)
		assignDeclOnly := false
		if !hasMatchedChild(t1, m) {
			inner := cmp.Or(unwrapAssignmentStatement(t1, r), singleVarDeclarator(t1, r))
			if inner == nil || inner == t1 || !hasMatchedChild(inner, m) {
				continue
			}
			assignDeclOnly = true
		}

		candidates := findCandidatesWithCommonDescendants(t1, m)
		if assignDeclOnly {
			candidates = slices.DeleteFunc(candidates, func(c *treesitter.ASTNode) bool {
				return !isAssignToLocalVarPair(t1, c, r)
			})
		}
		t2 := candidate(t1, candidates, m)
		if t2 == nil {
			continue
		}

		sim := ChawatheSimilarity(t1, t2, m.Src())
		threshold := 1.0 / (1.0 + math.Log(float64((t1.Size()-1)+(t2.Size()-1))))
		if m.DiceSrc(t1, t2) >= minDice || sim >= threshold {
			m.Add(t1, t2)
			Recover(t1, t2, m)
		}
	}
	reconcileBodyBlocks(t1Root, m)
	reconcileClauseWrappers(t1Root, m)
}

// reconcileBodyBlocks re-aligns body blocks of matched constructs when an inner
// block claimed the body first during TopDown.
func reconcileBodyBlocks(t1Root *treesitter.ASTNode, m *Mapping) {
	r := rulesFor(t1Root)
	for _, p := range slices.Clone(m.Pairs) {
		t1, t2 := p.Src, p.Dst
		if t1 == nil || t2 == nil || m.Get(t1) != t2 {
			continue
		}
		body1 := findBodyBlock(t1, r)
		body2 := findBodyBlock(t2, r)
		if body1 == nil || body2 == nil {
			continue
		}
		mappedBody1 := m.Get(body1)
		if mappedBody1 == body2 {
			continue
		}
		// Forward case: body1 was mapped to an inner descendant inside body2.
		if mappedBody1 != nil && body2.Contains(mappedBody1) && !m.HasDst(body2) {
			m.Add(body1, body2)
			continue
		}
		// Reverse case: body2 was mapped from an inner descendant inside body1.
		mappedSrc2 := m.Dst()[body2]
		if mappedSrc2 != nil && body1.Contains(mappedSrc2) && !m.Has(body1) {
			m.Add(body1, body2)
		}
	}
}

// reconcileClauseWrappers pairs unmatched clause wrappers (e.g. else_clause, catch_clause)
// under matched parent constructs when their corresponding child body blocks are mapped,
// or when there is a unique matching clause candidate.
func reconcileClauseWrappers(t1Root *treesitter.ASTNode, m *Mapping) {
	if m == nil {
		return
	}
	r := rulesFor(t1Root)
	for _, p := range slices.Clone(m.Pairs) {
		t1, t2 := p.Src, p.Dst
		if t1 == nil || t2 == nil || m.Get(t1) != t2 || len(t1.Children) == 0 {
			continue
		}
		for _, c1 := range t1.Children {
			if m.Has(c1) {
				continue
			}
			isClause := (r != nil && r.IsClause(c1.Type)) || (r == nil && rules.IsClause(c1.Type))
			if !isClause {
				continue
			}
			var candidates []*treesitter.ASTNode
			for _, c2 := range t2.Children {
				if !m.HasDst(c2) && TypesMatch(c1.Type, c2.Type, r) {
					candidates = append(candidates, c2)
				}
			}
			if len(candidates) == 0 {
				continue
			}
			var best *treesitter.ASTNode
			b1 := findBodyBlock(c1, r)
			if b1 != nil && m.Has(b1) {
				mappedB1 := m.Get(b1)
				for _, c2 := range candidates {
					if findBodyBlock(c2, r) == mappedB1 {
						best = c2
						break
					}
				}
			}
			if best == nil && len(candidates) == 1 {
				best = candidates[0]
			}
			if best != nil {
				m.Add(c1, best)
				Recover(c1, best, m)
				b2 := findBodyBlock(best, r)
				if b1 != nil && b2 != nil && !m.Has(b1) && !m.HasDst(b2) && TypesMatch(b1.Type, b2.Type, r) {
					m.Add(b1, b2)
					Recover(b1, b2, m)
				}
				if b1 != nil && b2 != nil && m.Get(b1) == b2 {
					for p1, p2 := b1.Parent, b2.Parent; p1 != nil && p2 != nil && p1 != c1 && p2 != best; p1, p2 = p1.Parent, p2.Parent {
						if !m.Has(p1) && !m.HasDst(p2) && TypesMatch(p1.Type, p2.Type, r) {
							m.Add(p1, p2)
							Recover(p1, p2, m)
						}
					}
				}
			}
		}
	}
}

func findCandidatesWithCommonDescendants(t1 *treesitter.ASTNode, m *Mapping) []*treesitter.ASTNode {
	seen := make(map[*treesitter.ASTNode]struct{})
	var cands []*treesitter.ASTNode

	var r *rules.Rules
	if t1 != nil {
		r = rules.Get(t1.GetLanguage())
	}

	for _, d1 := range t1.Descendants() {
		if d2, ok := m.Src()[d1]; ok {
			for anc := d2.Parent; anc != nil; anc = anc.Parent {
				if _, ok := seen[anc]; ok {
					break
				}
				seen[anc] = struct{}{}
				if !m.HasDst(anc) && (TypesMatch(t1.Type, anc.Type, r) || isAssignToLocalVarPair(t1, anc, r)) {
					cands = append(cands, anc)
				}
			}
		}
	}
	return cands
}

func hasUnmappedChild(t *treesitter.ASTNode, hasFn func(*treesitter.ASTNode) bool) bool {
	for _, c := range t.Children {
		if !hasFn(c) {
			return true
		}
	}
	return false
}

// hasMatchedChild reports whether t1 has any child or compound identifier/wrapper/call descendant mapped in m.
func hasMatchedChild(t1 *treesitter.ASTNode, m *Mapping) bool {
	if t1 == nil || len(t1.Children) == 0 {
		return false
	}
	r := rulesFor(t1)
	canDescend := func(typ string) bool {
		if r != nil {
			return r.IsIdentifier(typ) || r.IsWrapper(typ) || r.IsCall(typ)
		}
		return rules.IsIdentifier(typ) || rules.IsWrapper(typ) || rules.IsCall(typ)
	}
	var hasDescendant func(*treesitter.ASTNode) bool
	hasDescendant = func(n *treesitter.ASTNode) bool {
		for _, ch := range n.Children {
			if m.Has(ch) {
				return true
			}
			if canDescend(ch.Type) && hasDescendant(ch) {
				return true
			}
		}
		return false
	}
	return slices.ContainsFunc(t1.Children, func(c *treesitter.ASTNode) bool {
		return m.Has(c) || (canDescend(c.Type) && hasDescendant(c))
	})
}

// AffinityWeights holds the scoring weights used to rank bottom-up candidates.
type AffinityWeights struct {
	Sim        float64 // Chawathe leaf similarity weight
	Dice       float64 // Subtree descendant Dice weight
	Scope      float64 // Scope proximity weight
	Pos        float64 // Sibling index alignment weight
	Label      float64 // Leaf label similarity weight
	KeyBonus   float64 // Exact key match bonus for pair nodes
	DepthCoeff float64 // Linear capped penalty coefficient for relative depth divergence
}

// DefaultAffinityWeights is the default set of scoring weights used by candidate selection.
// Exported so callers can use it as a baseline for language-specific tuning.
var DefaultAffinityWeights = AffinityWeights{
	Sim:        0.30,
	Dice:       0.25,
	Scope:      0.25,
	Pos:        0.10,
	Label:      0.10,
	KeyBonus:   0.35,
	DepthCoeff: 0.20,
}

// computeAffinity scores how well t1 matches candidate c. Returns -1.0 if hard constraints fail.
func computeAffinity(t1, c *treesitter.ASTNode, m *Mapping, w AffinityWeights, allowMappedDst bool) float64 {
	if !allowMappedDst && m.HasDst(c) {
		return -1.0
	}
	if !hasCommonDescendant(t1, c, m) {
		return -1.0
	}
	if !CompatiblePairRoles(t1, c) {
		return -1.0
	}

	r := rulesFor(t1)
	if !TypesMatch(t1.Type, c.Type, r) {
		if !isAssignToLocalVarPair(t1, c, r) {
			return -1.0
		}
		// Keep assignment-to-declaration pairing within matching enclosing owners
		// so an assignment inside an if/loop block cannot steal an outer declaration.
		checkOwnerPair := func(o1, o2 *treesitter.ASTNode) bool {
			if o1 == nil || o2 == nil {
				return true
			}
			if !TypesMatch(o1.Type, o2.Type, r) {
				return false
			}
			if mo1 := m.Get(o1); mo1 != nil && mo1 != o2 {
				return false
			}
			if mo2 := m.Dst()[o2]; mo2 != nil && mo2 != o1 {
				return false
			}
			return true
		}
		if t1.Parent != nil && c.Parent != nil {
			if !checkOwnerPair(t1.Parent, c.Parent) || !checkOwnerPair(t1.Parent.Parent, c.Parent.Parent) {
				return -1.0
			}
		}
	}

	// Don't pair a declaration with an assignment (like := vs +=) unless they touch
	// the same variable, otherwise extracting an expression into a temp var steals
	// the original statement.
	if t1.Type != c.Type && hasDisjointAssignmentTargets(t1, c, r) {
		return -1.0
	}

	// Keep control-flow header clauses (for/if/switch inits) from pairing across
	// incompatible constructs or stealing unrelated outer variable declarations.
	h1 := FindEnclosingHeaderConstruct(t1, r)
	h2 := FindEnclosingHeaderConstruct(c, r)
	if h1 != nil && h2 != nil {
		if !TypesMatch(h1.Type, h2.Type, r) {
			return -1.0
		}
		if mh1 := m.Get(h1); mh1 != nil && mh1 != h2 {
			return -1.0
		}
		if mh2 := m.Dst()[h2]; mh2 != nil && mh2 != h1 {
			return -1.0
		}
	} else if (h1 != nil) != (h2 != nil) {
		if hasDisjointAssignmentTargets(t1, c, r) {
			return -1.0
		}
		var mappedOther, unmappedNode *treesitter.ASTNode
		if h1 != nil {
			mappedOther, unmappedNode = m.Get(h1), c
		} else {
			mappedOther, unmappedNode = m.Dst()[h2], t1
		}
		if mappedOther != nil && unmappedNode.Parent != nil && mappedOther.Parent != unmappedNode.Parent && !mappedOther.Contains(unmappedNode) {
			return -1.0
		}
	}

	anc1 := NearestMatchedAncestor(t1, m, false)
	anc2 := NearestMatchedAncestor(c, m, true)
	cMatches := areAncestorsMatched(anc1, anc2, m)

	if t1.Parent != nil && c.Parent != nil && m.Get(t1.Parent) == c.Parent {
		if f1, fc := t1.FieldName(), c.FieldName(); f1 != "" && fc != "" && treesitter.IsMutuallyExclusiveField(f1, fc) {
			return -1.0
		}
	}

	// Keep small subtrees and syntactic wrappers inside their mapped scope.
	if !cMatches && (Height(t1) <= 2 || t1.IsWrapper() || (r != nil && r.IsWrapper(t1.Type))) {
		return -1.0
	}

	// Don't let an inner block claim an outer container when an outer ancestor matches the construct.
	if hasEnclosingConstructAncestor(t1, c, r) {
		return -1.0
	}
	// Don't let an inner construct steal an outer container when candidate c has
	// descendants that belong to an unmapped outer ancestor (or vice versa).
	if hasEnclosingConstructWithMappedDescendant(t1, c, m, r) {
		return -1.0
	}

	// If an outer expression wraps an inner one with a different operator (like || wrapping &&),
	// don't let the inner && jump out and match the outer ||.
	if hasEnclosingOperatorMismatch(t1, c, m, r) {
		return -1.0
	}

	// Don't let an inner binary expression steal a match when its unmapped parent
	// already has the shared operand on the same side.
	if hasCrossSideOperatorMismatch(t1, c, m, r) {
		return -1.0
	}

	// Don't pair compound expressions when their operands were split across separate
	// statements (e.g. an extracted guard clause).
	if hasSplitStatementDescendant(t1, c, m, r) {
		return -1.0
	}

	// Call containers must share callee tokens or non-block arguments; do not pair calls purely based on trailing blocks or callbacks.
	isCall := (r != nil && r.IsCall(t1.Type)) || (r == nil && rules.IsCall(t1.Type))
	if isCall && !hasCallCalleeOrArgMatch(t1, c, m, r) {
		return -1.0
	}
	if isCall && hasHollowEnclosingCall(t1, c, m, r) {
		return -1.0
	}
	if hasHollowEnclosingControlFlow(t1, c, m, r) {
		return -1.0
	}
	if hasHollowEnclosingSelector(t1, c, m, r) {
		return -1.0
	}

	// Reject call arguments across incompatible calls when the original callee survives in scope
	// or when an unmapped enclosing/inner call is a better fit.
	if hasIncompatibleCallParents(t1, c, m, r) {
		return -1.0
	}

	// Reject pairing an unmapped call against a non-call via a moved argument,
	// whether wrapped in single-child expressions or assigned to disjoint targets.
	if hasUnmatchedCallWrapperMismatch(t1, c, m, r) || hasUnmatchedCallAssignmentMismatch(t1, c, m, r) {
		return -1.0
	}

	// Don't pair across constructs if either side's header or body already belongs to a different block.
	if hasForeignBodyOwner(t1, c, m, r) || hasForeignHeaderOwner(t1, c, m, r) || hasForeignClosureBindingOwner(t1, c, m, r) {
		return -1.0
	}
	if hasForeignScopeConflict(t1, c, m) {
		return -1.0
	}

	// Don't pair with a candidate that has a different body, unless the candidate
	// wraps the mapped block and shares header tokens.
	body1 := findBodyBlock(t1, r)
	body2 := findBodyBlock(c, r)
	if body1 != nil && m.Has(body1) {
		mapped := m.Get(body1)
		if body2 == nil || (mapped != body2 && (!body2.Contains(mapped) || !hasHeaderMatch(t1, c, m, r))) {
			return -1.0
		}
	}
	if body2 != nil && m.HasDst(body2) {
		mappedSrc := m.Dst()[body2]
		if body1 == nil || (mappedSrc != body1 && (!body1.Contains(mappedSrc) || !hasHeaderMatch(t1, c, m, r))) {
			return -1.0
		}
	}

	// Don't match nodes across different functions unless the functions map
	// to each other or the nodes share >= 60% similarity.
	if hasCrossScopeMismatch(t1, c, m, r) {
		return -1.0
	}

	// Keep anonymous callbacks from matching unrelated named functions (and vice versa).
	if hasMismatchedDeclOrClosurePairing(t1, c, m, r, true /* checkChawathe */) {
		return -1.0
	}
	isBlock := (r != nil && (r.IsBlock(t1.Type) || r.IsBlock(c.Type))) ||
		(r == nil && (rules.IsBlock(t1.Type) || rules.IsBlock(c.Type)))
	if isBlock && t1.Parent != nil && c.Parent != nil &&
		findBodyBlock(t1.Parent, r) == t1 && findBodyBlock(c.Parent, r) == c &&
		isAnonymousClosureVsNamedContainer(t1.Parent, c.Parent, r) {
		return -1.0
	}

	// Markup elements and tags with different tag names must not match across different tags.
	tag1 := getTagName(t1)
	tag2 := getTagName(c)
	if tag1 != "" && tag2 != "" && tag1 != tag2 {
		return -1.0
	}

	sim := ChawatheSimilarity(t1, c, m.Src())
	dice := Dice(t1, c, m.Src())

	scopeScore := 0.5
	if anc1 == nil && anc2 == nil {
		scopeScore = 1.0
	} else if anc1 != nil && anc2 != nil {
		if m.Src()[anc1] == anc2 {
			scopeScore = 1.0
		} else {
			scopeScore = 0.0
		}
	}

	posScore := 1.0
	isUnordered := (t1.Parent != nil && t1.Parent.IsUnordered) || (c.Parent != nil && c.Parent.IsUnordered)
	if !isUnordered && t1.Parent != nil && c.Parent != nil {
		idx1 := t1.ChildIndex()
		idx2 := c.ChildIndex()
		maxLen := max(len(t1.Parent.Children), len(c.Parent.Children))
		if maxLen > 0 && idx1 >= 0 && idx2 >= 0 {
			absDiff := idx1 - idx2
			if absDiff < 0 {
				absDiff = -absDiff
			}
			posScore = 1.0 - float64(absDiff)/float64(maxLen)
		}
	}

	lblScore := LeafSimilarity(t1, c)

	keyBonus := 0.0
	isPair := (r != nil && r.IsPair(t1.Type)) || (r == nil && rules.IsPair(t1.Type))
	if isPair {
		if t1Key, cKey := getKeyLabel(t1), getKeyLabel(c); t1Key != "" && t1Key == cKey {
			keyBonus = w.KeyBonus
		}
	}

	opScore := 0.0
	isExpr := (r != nil && r.IsExpression(t1.Type)) || (r == nil && rules.IsExpression(t1.Type))
	if isExpr {
		op1 := findOperatorGlue(t1, r)
		op2 := findOperatorGlue(c, r)
		if op1 != nil && op2 != nil {
			if op1.Label == op2.Label {
				// Bonus for matching binary operators (e.g. keeping && with &&, || with ||)
				// to prevent operator inversion when condition chains expand.
				opScore = 0.25
			} else if hasMatchingOperatorCandidateInScope(t1, c, op1.Label, m, r) {
				// Penalize mismatched operators when a candidate with the correct operator
				// is available in scope, avoiding spurious operator mutates (e.g. < to >).
				opScore = -0.35
			}
		}
	}

	depthPenalty := 0.0
	if anc1 != nil && anc2 != nil {
		s1 := findActualEnclosingStatement(t1, r)
		s2 := findActualEnclosingStatement(c, r)
		inMappedStmt := isExpr && s1 != nil && s2 != nil && m.Src()[s1] == s2
		if !inMappedStmt && isExpr && s1 != nil && s2 != nil {
			for p1 := s1; p1 != nil && !inMappedStmt; p1 = findActualEnclosingStatement(p1, r) {
				if mappedP1 := m.Src()[p1]; mappedP1 != nil {
					for p2 := s2; p2 != nil; p2 = findActualEnclosingStatement(p2, r) {
						if mappedP1 == p2 {
							inMappedStmt = true
							break
						}
					}
				}
			}
		}
		if !inMappedStmt {
			d1 := effectiveDepthTo(t1, anc1, r)
			d2 := effectiveDepthTo(c, anc2, r)
			diff := math.Abs(float64(d1 - d2))
			depthPenalty = min(0.30, w.DepthCoeff*diff)
		}
	}

	return (w.Sim * sim) + (w.Dice * dice) + (w.Scope * scopeScore) + (w.Pos * posScore) + (w.Label * lblScore) + keyBonus + opScore - depthPenalty
}

// hasMappedCrossScopeMismatch reports whether t1 and c belong to different
// enclosing scopes where at least one scope is already mapped to another target
// and the nodes share < 60% similarity.
func hasMappedCrossScopeMismatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	decl1 := getEnclosingScopeDeclaration(t1, r)
	decl2 := getEnclosingScopeDeclaration(c, r)
	if decl1 == nil || decl2 == nil {
		return false
	}
	mappedDst := m.Src()[decl1]
	mappedSrc := m.Dst()[decl2]
	diffScope := (mappedDst != nil && mappedDst != decl2 && !mappedDst.Contains(decl2)) ||
		(mappedSrc != nil && mappedSrc != decl1 && !mappedSrc.Contains(decl1))
	if !diffScope {
		return false
	}
	return m.DiceSrc(t1, c) < 0.60 && ChawatheSimilarity(t1, c, m.Src()) < 0.60
}

// hasCrossScopeMismatch reports whether t1 and c reside in different enclosing
// scopes that are not mapped to each other and share < 60% similarity.
func hasCrossScopeMismatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	decl1 := getEnclosingScopeDeclaration(t1, r)
	decl2 := getEnclosingScopeDeclaration(c, r)
	if decl1 == nil && decl2 == nil {
		return false
	}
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
			if name1 == "" && name2 == "" {
				c1 := callScopeName(decl1, r)
				c2 := callScopeName(decl2, r)
				if c1 != "" && c2 != "" && c1 != c2 && !sameParentScope(decl1, decl2, m, r) {
					name1, name2 = c1, c2
				}
			} else {
				if name1 == "" {
					name1 = callScopeName(decl1, r)
				}
				if name2 == "" {
					name2 = callScopeName(decl2, r)
				}
			}
			if name1 != "" && name2 != "" && name1 != name2 && mappedDst != decl2 {
				diffScope = true
			}
		}
	}
	if !diffScope {
		return false
	}
	return m.DiceSrc(t1, c) < 0.60 && ChawatheSimilarity(t1, c, m.Src()) < 0.60
}

func sameParentScope(decl1, decl2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	p1 := getEnclosingScopeDeclaration(decl1, r)
	p2 := getEnclosingScopeDeclaration(decl2, r)
	if p1 == nil || p2 == nil {
		return p1 == nil && p2 == nil
	}
	if m.Src()[p1] == p2 || m.Dst()[p2] == p1 {
		return true
	}
	n1 := cmp.Or(getDeclarationName(p1), callScopeName(p1, r))
	n2 := cmp.Or(getDeclarationName(p2), callScopeName(p2, r))
	return n1 != "" && n1 == n2
}

// callScopeName returns a "callee:label" scope identifier when n is an anonymous
// closure passed as an argument to a labeled call (e.g. describe('...', fn) or
// t.Run("...", fn)), or "" otherwise.
func callScopeName(n *treesitter.ASTNode, r *rules.Rules) string {
	if n == nil {
		return ""
	}
	r = cmp.Or(r, rulesFor(n))
	isClosure := (r != nil && r.IsClosure(n.Type)) || (r == nil && rules.IsClosure(n.Type))
	if !isClosure {
		return ""
	}

	argChild := n
	curr := n.Parent
	for curr != nil {
		isDelim := (r != nil && r.IsDelimitedContainer(curr.Type)) || (r == nil && rules.IsDelimitedContainer(curr.Type))
		isWrap := (r != nil && r.IsWrapper(curr.Type)) || (r == nil && rules.IsWrapper(curr.Type))
		if !isDelim && !isWrap {
			break
		}
		argChild = curr
		curr = curr.Parent
	}
	if curr == nil || !isCallNode(curr, r) {
		return ""
	}
	callee := extractCalleeLabel(curr, r)
	if callee == "" {
		return ""
	}

	argContainer := argChild
	if argContainer == n {
		argContainer = curr
	}
	isStr := func(t string) bool {
		return r != nil && r.IsString(t)
	}
	for _, sibling := range argContainer.Children {
		if sibling == n || sibling.Contains(n) {
			break
		}
		if isStr(sibling.Type) && sibling.Label != "" {
			return callee + ":" + sibling.Label
		}
	}
	return ""
}

// isAnonymousClosureVsNamedContainer reports whether one node is an unnamed closure
// and the other is a named container declaration.
func isAnonymousClosureVsNamedContainer(t1, t2 *treesitter.ASTNode, r *rules.Rules) bool {
	if t1 == nil || t2 == nil {
		return false
	}
	isClosure1 := (r != nil && r.IsClosure(t1.Type)) || (r == nil && rules.IsClosure(t1.Type))
	isClosure2 := (r != nil && r.IsClosure(t2.Type)) || (r == nil && rules.IsClosure(t2.Type))
	isContDecl1 := (r != nil && r.IsContainerDeclaration(t1.Type)) || (r == nil && rules.IsContainerDeclaration(t1.Type))
	isContDecl2 := (r != nil && r.IsContainerDeclaration(t2.Type)) || (r == nil && rules.IsContainerDeclaration(t2.Type))
	name1 := getDeclarationName(t1)
	name2 := getDeclarationName(t2)
	return (isClosure1 && name1 == "" && isContDecl2 && name2 != "") ||
		(isClosure2 && name2 == "" && isContDecl1 && name1 != "")
}

// hasMismatchedDeclOrClosurePairing blocks matching an anonymous closure with a
// named container declaration, and rejects renamed declarations or closures below 60% similarity.
func hasMismatchedDeclOrClosurePairing(
	t1, t2 *treesitter.ASTNode,
	m *Mapping,
	r *rules.Rules,
	checkChawathe bool,
) bool {
	if t1 == nil || t2 == nil || m == nil {
		return false
	}
	if isAnonymousClosureVsNamedContainer(t1, t2, r) {
		return true
	}
	const minSim = 0.60
	isClosure1 := (r != nil && r.IsClosure(t1.Type)) || (r == nil && rules.IsClosure(t1.Type))
	isClosure2 := (r != nil && r.IsClosure(t2.Type)) || (r == nil && rules.IsClosure(t2.Type))
	isDecl1 := (r != nil && r.IsDeclaration(t1.Type)) || (r == nil && rules.IsDeclaration(t1.Type))
	isDecl2 := (r != nil && r.IsDeclaration(t2.Type)) || (r == nil && rules.IsDeclaration(t2.Type))
	if !isClosure1 && !isClosure2 && !isDecl1 && !isDecl2 {
		return false
	}
	name1 := getDeclarationName(t1)
	name2 := getDeclarationName(t2)
	hasMismatch := name1 != name2 &&
		((name1 != "" && name2 != "") || (isClosure1 && isDecl2) || (isClosure2 && isDecl1))
	if hasMismatch {
		if m.DiceSrc(t1, t2) < minSim && (!checkChawathe || ChawatheSimilarity(t1, t2, m.Src()) < minSim) {
			return true
		}
	}
	return false
}

// hasForeignBodyOwner reports whether t1 or c belongs to an enclosing construct
// whose body block is already paired with an unrelated statement or block.
func hasForeignBodyOwner(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil {
		return false
	}
	r = cmp.Or(r, rulesFor(t1))

	if hasTagHeaderConflict(t1, c, m, r) {
		return true
	}

	isBlock := func(n *treesitter.ASTNode) bool {
		if n == nil {
			return false
		}
		if r != nil {
			return r.IsBlock(n.Type)
		}
		return rules.IsBlock(n.Type)
	}

	// Check if c's enclosing body is mapped to a source construct that doesn't contain t1.
	for curr := c; curr != nil && curr.Parent != nil; curr = curr.Parent {
		if isBlock(curr) || isInitOrVarAssignStmt(curr, r) {
			continue
		}
		p := curr.Parent
		if isBlock(p) {
			continue
		}
		for _, b := range p.Children {
			if !isBlock(b) {
				continue
			}
			if srcBody, ok := m.Dst()[b]; ok && srcBody.Parent != nil {
				t1Construct := t1
				if stmt1 := FindImmediateStatement(t1, r); stmt1 != nil && !isBlock(stmt1) {
					isDecl := (r != nil && r.IsDeclaration(stmt1.Type)) || (r == nil && rules.IsDeclaration(stmt1.Type))
					if !isDecl {
						t1Construct = stmt1
					}
				}
				if srcBody.Parent != t1 && !srcBody.Parent.Contains(t1) && !t1Construct.Contains(srcBody.Parent) {
					return true
				}
			}
		}
	}

	// Same check in reverse: ensure t1's enclosing body doesn't point outside c.
	for curr := t1; curr != nil && curr.Parent != nil; curr = curr.Parent {
		if isBlock(curr) || isInitOrVarAssignStmt(curr, r) {
			continue
		}
		p := curr.Parent
		if isBlock(p) {
			continue
		}
		for _, b := range p.Children {
			if !isBlock(b) {
				continue
			}
			if dstBody, ok := m.Src()[b]; ok && dstBody.Parent != nil {
				cConstruct := c
				if stmtC := FindImmediateStatement(c, r); stmtC != nil && !isBlock(stmtC) {
					isDecl := (r != nil && r.IsDeclaration(stmtC.Type)) || (r == nil && rules.IsDeclaration(stmtC.Type))
					if !isDecl {
						cConstruct = stmtC
					}
				}
				if dstBody.Parent != c && !dstBody.Parent.Contains(c) && !cConstruct.Contains(dstBody.Parent) {
					return true
				}
			}
		}
	}

	return false
}

// hasForeignScopeConflict reports whether candidate c (or t1) has more mapped descendants
// in a foreign declaration scope than in its own.
func hasForeignScopeConflict(t1, c *treesitter.ASTNode, m *Mapping) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	s1 := getScopeName(t1)
	sc := getScopeName(c)
	t1Decl := GetEnclosingDeclaration(t1)
	cDecl := GetEnclosingDeclaration(c)
	sameScope := t1Decl != nil && m.Src()[t1Decl] == cDecl
	if !sameScope && s1 != "" && sc != "" && s1 == sc {
		r := rulesFor(t1)
		t1Scope := cmp.Or(t1Decl, t1)
		cScope := cmp.Or(cDecl, c)
		sameScope = hasClosureChild(t1Scope, r) && hasClosureChild(cScope, r) && m.Src()[t1Scope] == cScope
	}
	if sameScope {
		return false
	}
	if s1 != "" {
		ownCount := 0
		foreignCount := 0
		dstMap := m.Dst()
		for _, d2 := range c.Descendants() {
			if d1, ok := dstMap[d2]; ok {
				if t1.Contains(d1) {
					ownCount++
				} else if sd := getScopeName(d1); sd == s1 {
					ownCount++
				} else if sd != "" {
					foreignCount++
				}
			}
		}
		if foreignCount > ownCount {
			return true
		}
	}
	if sc != "" {
		ownCount := 0
		foreignCount := 0
		srcMap := m.Src()
		for _, d1 := range t1.Descendants() {
			if d2, ok := srcMap[d1]; ok {
				if c.Contains(d2) {
					ownCount++
				} else if sd := getScopeName(d2); sd == sc {
					ownCount++
				} else if sd != "" {
					foreignCount++
				}
			}
		}
		if foreignCount > ownCount {
			return true
		}
	}
	return false
}

// hasHeaderMatch reports whether t1 and c share at least one mapped descendant
// outside of their body blocks (such as conditions, parameters, or header tokens).
func hasHeaderMatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil {
		return false
	}
	body1 := findBodyBlock(t1, r)
	body2 := findBodyBlock(c, r)

	isHeaderPartner := func(partner *treesitter.ASTNode) bool {
		return c.Contains(partner) && (body2 == nil || (partner != body2 && !body2.Contains(partner)))
	}

	for _, child := range t1.Children {
		if child == body1 {
			continue
		}
		if partner := m.Get(child); partner != nil && isHeaderPartner(partner) {
			return true
		}
		for _, d := range child.Descendants() {
			if partner := m.Get(d); partner != nil && isHeaderPartner(partner) {
				return true
			}
		}
	}
	return false
}

// hasForeignHeaderOwner reports whether either construct has condition or header
// tokens predominantly claimed by a foreign construct. A minority stray subexpression
// won't veto the pairing as long as it's outnumbered by tokens shared with the target construct.
func hasForeignHeaderOwner(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}

	unwrapExpr := func(n *treesitter.ASTNode) *treesitter.ASTNode {
		if n == nil {
			return nil
		}
		isExprStmt := (r != nil && r.IsExpressionStatement(n.Type)) || (r == nil && rules.IsExpressionStatement(n.Type))
		if isExprStmt && len(n.Children) > 0 {
			return n.Children[0]
		}
		return n
	}

	getConstruct := func(n *treesitter.ASTNode) *treesitter.ASTNode {
		if n == nil {
			return nil
		}
		if findBodyBlock(n, r) != nil {
			return unwrapExpr(n)
		}
		if n.Parent != nil && findBodyBlock(n.Parent, r) == n {
			return unwrapExpr(n.Parent)
		}
		return nil
	}

	constr1 := getConstruct(t1)
	constr2 := getConstruct(c)

	hasMismatch := func(constr, target *treesitter.ASTNode, mapped map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		if constr == nil || target == nil {
			return false
		}
		body := findBodyBlock(constr, r)
		hasLogicalHeader := headerHasLogicalOperator(constr, body, r)
		shared, foreign, sibling := 0, 0, 0

		checkNode := func(n *treesitter.ASTNode, isInit bool) {
			if mappedNode, ok := mapped[n]; ok {
				if target.Contains(mappedNode) || target == mappedNode {
					shared++
				} else if isInit || (hasLogicalHeader && isAdjacentSiblingGuardClause(target, mappedNode, r)) {
					// Don't treat sibling conditions or extracted control-flow init statements
					// as hard foreign owners when the remaining header shares tokens with target.
					sibling++
				} else {
					foreign++
				}
			}
		}

		for _, child := range constr.Children {
			if child == body || child.Contains(body) {
				continue
			}
			isClause := (r != nil && r.IsClause(child.Type)) || (r == nil && rules.IsClause(child.Type))
			if isClause {
				continue
			}
			isInit := isInitOrVarAssignStmt(child, r)
			checkNode(child, isInit)
			for _, d := range child.Descendants() {
				checkNode(d, isInit)
			}
		}
		effectiveForeign := foreign
		if shared == 0 {
			effectiveForeign += sibling
		}
		return effectiveForeign > 0 && effectiveForeign >= shared
	}

	if hasMismatch(constr2, cmp.Or(constr1, unwrapExpr(t1)), m.Dst()) {
		return true
	}
	if hasMismatch(constr1, cmp.Or(constr2, unwrapExpr(c)), m.Src()) {
		return true
	}

	return false
}

// enclosingClosureBinding resolves the closure associated with n (n itself if it is
// a closure, its parent closure if n is its body block, or its wrapped closure child)
// and walks up through wrappers to its enclosing assignment, local variable
// declaration, or declarator binding.
func enclosingClosureBinding(n *treesitter.ASTNode, r *rules.Rules) (closure, binding *treesitter.ASTNode) {
	if n == nil || r == nil {
		return nil, nil
	}

	switch {
	case r.IsClosure(n.Type):
		closure = n
	case n.Parent != nil && r.IsBlock(n.Type) && r.IsClosure(n.Parent.Type):
		closure = n.Parent
	case r.IsWrapper(n.Type) && len(n.Children) == 1 && r.IsClosure(n.Children[0].Type):
		closure = n.Children[0]
	default:
		return nil, nil
	}

	for curr := closure.Parent; curr != nil; curr = curr.Parent {
		if r.IsAssignment(curr.Type) || r.IsLocalVarDeclaration(curr.Type) || r.IsDeclarator(curr.Type) {
			return closure, curr
		}
		if !r.IsWrapper(curr.Type) {
			break
		}
	}
	return closure, nil
}

// hasForeignClosureBindingOwner reports whether t1 or c belongs to an assignment-
// or declaration-bound closure whose binding LHS is already claimed by a foreign
// node, or whose target name is disjoint and already exists on an unmapped sibling
// in t1's enclosing scope.
func hasForeignClosureBindingOwner(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rulesFor(t1))
	cl1, bind1 := enclosingClosureBinding(t1, r)
	cl2, bind2 := enclosingClosureBinding(c, r)
	if bind1 == nil && bind2 == nil {
		return false
	}

	hasForeignLHS := func(bind, cl, otherTarget *treesitter.ASTNode, mapped map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		if bind == nil || otherTarget == nil {
			return false
		}
		shared, foreign := 0, 0
		for _, child := range bind.Children {
			if child == cl || child.Contains(cl) || isGlueToken(child, r) || isOperatorGlue(child, r) {
				continue
			}
			if partner, ok := mapped[child]; ok {
				if otherTarget.Contains(partner) || otherTarget == partner {
					shared++
				} else {
					foreign++
				}
			}
			for _, d := range child.Descendants() {
				if partner, ok := mapped[d]; ok {
					if otherTarget.Contains(partner) || otherTarget == partner {
						shared++
					} else {
						foreign++
					}
				}
			}
		}
		return foreign > 0 && foreign >= shared
	}

	if hasForeignLHS(bind2, cl2, cmp.Or(bind1, t1), m.Dst()) {
		return true
	}
	if hasForeignLHS(bind1, cl1, cmp.Or(bind2, c), m.Src()) {
		return true
	}

	if bind1 != nil && bind2 != nil && hasDisjointAssignmentTargets(bind1, bind2, r) {
		if names2 := getAssignmentTargetNames(bind2, r); len(names2) > 0 {
			scope := bind1.Parent
			var root *treesitter.ASTNode
			for scope != nil && (r == nil || !r.IsBlock(scope.Type)) {
				root = scope
				scope = scope.Parent
			}
			scope = cmp.Or(scope, root)
			if scope != nil {
				for _, sib := range scope.Children {
					if sib == bind1 || sib.Contains(bind1) || m.Has(sib) {
						continue
					}
					if sibNames := getAssignmentTargetNames(sib, r); len(sibNames) > 0 {
						if slices.ContainsFunc(names2, func(n2 string) bool {
							return slices.Contains(sibNames, n2)
						}) {
							return true
						}
					}
				}
			}
		}
	}

	return false
}

// isInitOrVarAssignStmt reports whether n is a local variable declaration or assignment,
// such as a control-flow init statement that can move independently of its enclosing construct.
func isInitOrVarAssignStmt(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	if r != nil {
		return r.IsLocalVarDeclaration(n.Type) || r.IsAssignment(n.Type)
	}
	return rules.IsLocalVarDeclaration(n.Type) || rules.IsAssignment(n.Type)
}

// headerHasLogicalOperator reports whether the condition header of constr contains a logical operator (&&, ||, and, or).
// It inspects only children preceding the body block so else branches and body statements are never scanned.
func headerHasLogicalOperator(constr, body *treesitter.ASTNode, r *rules.Rules) bool {
	if constr == nil || body == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(constr.GetLanguage()))
	for _, child := range constr.Children {
		if child == body || child.Contains(body) {
			break
		}
		if hasLogicalOp(child, r) {
			return true
		}
	}
	return false
}

func hasLogicalOp(n *treesitter.ASTNode, r *rules.Rules) bool {
	if isLogicalOperator(n, r) {
		return true
	}
	for _, child := range n.Children {
		if hasLogicalOp(child, r) {
			return true
		}
	}
	return false
}

// isLogicalOperator reports whether n is an aliased logical operator token (&&, ||, and, or, ??).
func isLogicalOperator(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || len(n.Children) > 0 {
		return false
	}
	if r != nil {
		return r.IsLogicalOperator(n.Type)
	}
	return rules.IsLogicalOperator(n.Type)
}

// isAdjacentSiblingGuardClause reports whether mappedNode belongs to an adjacent sibling conditional statement
// in the same enclosing scope as target.
func isAdjacentSiblingGuardClause(target, mappedNode *treesitter.ASTNode, r *rules.Rules) bool {
	if target == nil || mappedNode == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(target.GetLanguage()), rules.Get(mappedNode.GetLanguage()))
	stmtTarget := FindEnclosingStatement(target, r)
	stmtMapped := FindEnclosingStatement(mappedNode, r)
	if stmtTarget == nil || stmtMapped == nil || stmtTarget == stmtMapped {
		return false
	}
	findConstructBody := func(stmt *treesitter.ASTNode) *treesitter.ASTNode {
		if b := findBodyBlock(stmt, r); b != nil {
			return b
		}
		for _, c := range stmt.Children {
			if b := findBodyBlock(c, r); b != nil {
				return b
			}
		}
		return nil
	}
	if findConstructBody(stmtTarget) == nil || findConstructBody(stmtMapped) == nil {
		return false
	}
	parent := stmtTarget.Parent
	if parent == nil || parent != stmtMapped.Parent {
		return false
	}

	idxTarget := stmtTarget.ChildIndex()
	idxMapped := stmtMapped.ChildIndex()
	if idxTarget == -1 || idxMapped == -1 {
		return false
	}

	minIdx := min(idxTarget, idxMapped)
	maxIdx := max(idxTarget, idxMapped)
	for i := minIdx + 1; i < maxIdx; i++ {
		c := parent.Children[i]
		isStmtOrDecl := (r != nil && (r.IsStatement(c.Type) || r.IsDeclaration(c.Type))) ||
			(r == nil && (rules.IsStatement(c.Type) || rules.IsDeclaration(c.Type)))
		if isStmtOrDecl {
			return false
		}
	}
	return true
}

// candidate finds the best unmatched node in T2 to pair with t1 using unified affinity scoring.
func candidate(
	t1 *treesitter.ASTNode,
	candidates []*treesitter.ASTNode,
	m *Mapping,
) *treesitter.ASTNode {
	var best *treesitter.ASTNode
	bestScore := -1.0

	for _, c := range candidates {
		score := computeAffinity(t1, c, m, DefaultAffinityWeights, false)
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	return best
}

func hasCommonDescendant(
	t1 *treesitter.ASTNode,
	c *treesitter.ASTNode,
	m *Mapping,
) bool {
	for _, d := range c.Descendants() {
		if t1Partner, ok := m.Dst()[d]; ok && t1.Contains(t1Partner) {
			return true
		}
	}
	return false
}

// RollupMatchedContainers pairs unmatched container nodes in post-order when their
// mapped children predominantly belong to the same unmatched parent container in T2.
func RollupMatchedContainers(t1Root, t2Root *treesitter.ASTNode, m *Mapping) {
	treesitter.EnsureIndex(t1Root)
	treesitter.EnsureIndex(t2Root)
	r := rulesFor(t1Root)
	parentCounts := make(map[*treesitter.ASTNode]int)
	checkedControlFlow := make(map[*treesitter.ASTNode]bool)
	for _, t1 := range t1Root.PostOrder() {
		if m.Has(t1) || len(t1.Children) == 0 {
			continue
		}

		clear(parentCounts)
		clear(checkedControlFlow)
		var bestParent *treesitter.ASTNode
		bestCount := 0
		isWrapper := (r != nil && r.IsWrapper(t1.Type)) || (r == nil && rules.IsWrapper(t1.Type))
		children := t1.Children
		// If a branch body got wrapped in braces, look inside so inner expressions still vote for t1.
		for _, c := range t1.Children {
			if !m.Has(c) && isBlockOrWrapper(c, r) {
				children = slices.Concat(t1.Children, c.Children)
				break
			}
		}

		for _, c := range children {
			if isGlueToken(c, r) {
				continue
			}
			c2, ok := m.Src()[c]
			if !ok || c2 == nil || c2.Parent == nil {
				continue
			}

			targetParent := c2.Parent
			if !TypesMatch(t1.Type, targetParent.Type, r) {
				for targetParent.Parent != nil && isBlockOrWrapper(targetParent, r) {
					if TypesMatch(t1.Type, targetParent.Parent.Type, r) {
						targetParent = targetParent.Parent
						break
					}
					targetParent = targetParent.Parent
				}
			}

			if !m.HasDst(targetParent) &&
				TypesMatch(t1.Type, targetParent.Type, r) &&
				!hasMappedCrossScopeMismatch(t1, targetParent, m, r) &&
				!hasForeignBodyOwner(t1, targetParent, m, r) &&
				!hasForeignHeaderOwner(t1, targetParent, m, r) &&
				!hasForeignClosureBindingOwner(t1, targetParent, m, r) {
				if hasDisjointAssignmentTargets(t1, targetParent, r) {
					continue
				}
				if hasAsymmetricOperatorOperands(t1, targetParent, c, m, r) {
					continue
				}
				if isWrapper && hasForeignMappedDescendants(t1, targetParent, m) {
					continue
				}
				if hasIncompatibleCallParents(t1, targetParent, m, r) {
					continue
				}
				if isCallNode(t1, r) && (!hasCallCalleeOrArgMatch(t1, targetParent, m, r) || hasHollowEnclosingCall(t1, targetParent, m, r)) {
					continue
				}
				hasHollow, checked := checkedControlFlow[targetParent]
				if !checked {
					hasHollow = hasHollowEnclosingControlFlow(t1, targetParent, m, r)
					checkedControlFlow[targetParent] = hasHollow
				}
				if hasHollow {
					continue
				}
				weight := c.Size()
				cnt := parentCounts[targetParent] + weight
				parentCounts[targetParent] = cnt
				if cnt > bestCount || (cnt == bestCount && isSuperiorCandidate(targetParent, bestParent, t1, m, r)) {
					bestCount = cnt
					bestParent = targetParent
				}
			}
		}

		if bestParent != nil {
			lineDist := int(t1.StartRow) - int(bestParent.StartRow)
			if lineDist < 0 {
				lineDist = -lineDist
			}

			isDecl := (r != nil && r.IsDeclaration(t1.Type)) || (r == nil && rules.IsDeclaration(t1.Type))
			srcBody := findBodyBlock(t1, r)
			dstBody := findBodyBlock(bestParent, r)
			if srcBody != nil && m.Has(srcBody) && m.Src()[srcBody] != dstBody {
				continue
			}
			if dstBody != nil && m.HasDst(dstBody) && m.Dst()[dstBody] != srcBody {
				continue
			}
			if srcBody != nil && dstBody != nil {
				isSandwiched := t1.Parent != nil && bestParent.Parent != nil && m.Get(t1.Parent) == bestParent.Parent && m.Src()[srcBody] == dstBody
				if !isSandwiched {
					if !isDecl && !hasHeaderMatch(t1, bestParent, m, r) {
						if m.DiceSrc(t1, bestParent) < 0.30 {
							continue
						}
						if !IsScopePreserved(m, t1, bestParent, r, r) && m.DiceSrc(t1, bestParent) < 0.60 {
							continue
						}
					}
				}
				if m.Src()[srcBody] != dstBody && m.DiceSrc(srcBody, dstBody) == 0 {
					if isDecl || lineDist >= 10 {
						continue
					}
				}
			}

			if hasMismatchedDeclOrClosurePairing(t1, bestParent, m, r, false /* checkChawathe */) {
				continue
			}
			if isDecl && m.DiceSrc(t1, bestParent) < 0.30 {
				continue
			}

			// Require 40% Dice so hollow attribute shells do not roll up across unrelated declarations.
			isAttr := (r != nil && r.IsAttribute(t1.Type)) || (r == nil && rules.IsAttribute(t1.Type))
			if isAttr && m.DiceSrc(t1, bestParent) < 0.40 {
				continue
			}

			m.Add(t1, bestParent)
			reconcileDeclarationSignatures(t1, bestParent, m, r)
			if srcBody != nil && dstBody != nil && !m.Has(srcBody) && !m.HasDst(dstBody) && TypesMatch(srcBody.Type, dstBody.Type, r) {
				m.Add(srcBody, dstBody)
				Recover(srcBody, dstBody, m)
			}
			if hasUnmappedChild(t1, m.Has) && hasUnmappedChild(bestParent, m.HasDst) {
				Recover(t1, bestParent, m)
			}
		}
	}
}

// isSuperiorCandidate breaks ties between candidate destination containers during rollup.
// Prefers candidates in the same enclosing scope, then closest by line distance,
// then earlier in AST pre-order.
func isSuperiorCandidate(cand, currBest, t1 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if currBest == nil {
		return true
	}
	if cand == nil {
		return false
	}

	// 1. Same enclosing scope wins.
	t1Decl := getEnclosingDeclarationWithRules(t1, r)
	candDecl := getEnclosingDeclarationWithRules(cand, r)
	currDecl := getEnclosingDeclarationWithRules(currBest, r)

	candSame := (candDecl == t1Decl && t1Decl != nil) || (m != nil && t1Decl != nil && m.Src()[t1Decl] == candDecl) || (t1Decl == nil && candDecl == nil)
	currSame := (currDecl == t1Decl && t1Decl != nil) || (m != nil && t1Decl != nil && m.Src()[t1Decl] == currDecl) || (t1Decl == nil && currDecl == nil)

	if candSame != currSame {
		return candSame
	}

	// 2. Closer line distance wins.
	candDist := m.AdjustedLineDistance(t1, cand)
	currDist := m.AdjustedLineDistance(t1, currBest)
	if candDist != currDist {
		return candDist < currDist
	}

	// 3. Earlier node in AST order breaks remaining ties.
	return cand.ID < currBest.ID
}

// getEnclosingDeclarationWithRules traverses up from n to find the nearest ancestor
// registered as a declaration in the provided rules or global registry.
func getEnclosingDeclarationWithRules(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if (r != nil && r.IsDeclaration(curr.Type)) || (r == nil && rules.IsDeclaration(curr.Type)) {
			return curr
		}
	}
	return nil
}

// reconcileDeclarationSignatures keeps signature nodes (params, type params, return types)
// bound to their own function instead of letting an extracted helper steal them.
func reconcileDeclarationSignatures(t1, t2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if t1 == nil || t2 == nil || m == nil {
		return
	}
	if r == nil {
		r = rulesFor(t1)
	}
	isDecl := (r != nil && r.IsContainerDeclaration(t1.Type)) ||
		(r == nil && rules.IsContainerDeclaration(t1.Type))
	if !isDecl {
		return
	}

	body1 := findBodyBlock(t1, r)
	body2 := findBodyBlock(t2, r)
	if body1 == nil || body2 == nil {
		return
	}

	for _, c1 := range t1.Children {
		if c1 == body1 || body1.Contains(c1) {
			continue
		}
		if c1.Label != "" {
			continue
		}
		mappedC1 := m.Src()[c1]
		if mappedC1 != nil && mappedC1.Parent == t2 {
			continue
		}

		for _, c2 := range t2.Children {
			if c2 == body2 || body2.Contains(c2) {
				continue
			}
			if c2.Label != "" {
				continue
			}
			if !m.HasDst(c2) && TypesMatch(c1.Type, c2.Type, r) && CompatiblePairRoles(c1, c2) {
				if mappedC1 != nil {
					for _, d := range c1.Descendants() {
						m.Remove(d)
					}
					m.Remove(c1)
				}
				if Isomorphic(c1, c2) {
					addIsomorphicPairs(c1, c2, m)
				} else {
					m.Add(c1, c2)
					Recover(c1, c2, m)
				}
				break
			}
		}
	}
}

// ContestContainers reassigns T2 containers that got greedily claimed by an inner T1 node
// during bottom-up matching back to their proper outer T1 parent. If part is provided,
// it skips untouched Group 1 containers and keeps reassignments within line partition boundaries.
//
// Example: deleting an if-block can trick BottomUp into matching the if's inner block
// to the outer function body (if they share something like a throw). That leaves the
// real function body unmapped and generates a mess of spurious Move actions.
func ContestContainers(t1Root, t2Root *treesitter.ASTNode, m *Mapping, part *LinePartition) {
	dstMap := m.Dst()
	r := rulesFor(t1Root)

	for _, t2 := range t2Root.PostOrder() {
		if !m.HasDst(t2) || len(t2.Children) == 0 || t2.Parent == nil {
			continue
		}

		currentT1 := dstMap[t2]

		// Skip untouched Group 1 nodes: if t2 and currentT1 already sit on matching
		// untouched lines, nothing else can legally claim t2.
		if isG1B, startA := part.IsGroup1B(t2); isG1B && int(currentT1.StartRow) == startA {
			continue
		}

		t1MappedParent := dstMap[t2.Parent]
		if t1MappedParent == nil {
			continue
		}

		if currentT1.Parent == t1MappedParent {
			// Sibling Contest: T1 and unmapped candidates are siblings under t1MappedParent.
			// A sibling candidate can reclaim t2 if it is a significantly better match
			// than currentT1 (e.g. higher common descendants, higher Dice/affinity score,
			// or better positional alignment).
			var bestCandidate *treesitter.ASTNode
			bestScore := 0.0

			currCommon := -1
			currDice := -1.0
			currAffinity := -1.0

			for _, candidate := range t1MappedParent.Children {
				if candidate == currentT1 || (!TypesMatch(candidate.Type, t2.Type, r) && !isAssignToLocalVarPair(candidate, t2, r)) || m.Has(candidate) || !part.CanMatch(candidate, t2) {
					continue
				}

				candCommon, _, _ := commonMappedDescendants(candidate, t2, m.Src())
				if candCommon < 2 {
					continue
				}

				candDice := m.DiceSrc(candidate, t2)
				candAffinity := max(0, computeAffinity(candidate, t2, m, DefaultAffinityWeights, true))

				if currCommon < 0 {
					currCommon, _, _ = commonMappedDescendants(currentT1, t2, m.Src())
					currDice = m.DiceSrc(currentT1, t2)
					currAffinity = max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))
				}

				isSuperior := false
				if candCommon > currCommon && (candDice >= currDice || candAffinity >= currAffinity) {
					isSuperior = true
				} else if candDice > currDice && candAffinity > currAffinity {
					isSuperior = true
				} else if directKeyMatch(candidate, t2) && !directKeyMatch(currentT1, t2) {
					isSuperior = true
				}

				if isSuperior && candAffinity > bestScore {
					bestScore = candAffinity
					bestCandidate = candidate
				}
			}

			if bestCandidate == nil {
				continue
			}

			// Free any mapped descendants of t2 that originated from currentT1.
			for _, t2Desc := range t2.Descendants() {
				if srcLeaf := dstMap[t2Desc]; srcLeaf != nil && currentT1.Contains(srcLeaf) {
					m.Remove(srcLeaf)
				}
			}
			m.Remove(currentT1)
			m.Add(bestCandidate, t2)
			reconcileDeclarationSignatures(bestCandidate, t2, m, r)

			if hasUnmappedChild(bestCandidate, m.Has) && hasUnmappedChild(t2, m.HasDst) {
				Recover(bestCandidate, t2, m)
			}
			continue
		}

		// Vertical Contest: currentT1 sits deeper than expected (e.g. inside an inner if-block).
		// Find an unmapped peer under t1MappedParent at the expected depth to reclaim t2.
		var bestCandidate *treesitter.ASTNode
		bestScore := -1.0

		currCommon := -1
		currDice := -1.0
		currAffinity := -1.0

		for _, candidate := range t1MappedParent.Children {
			if (!TypesMatch(candidate.Type, t2.Type, r) && !isAssignToLocalVarPair(candidate, t2, r)) || m.Has(candidate) || !part.CanMatch(candidate, t2) {
				continue
			}

			if candidate.Contains(currentT1) {
				if isBlockNode(candidate, r) {
					bestCandidate = candidate
					break
				}
				if currCommon < 0 {
					currCommon, _, _ = commonMappedDescendants(currentT1, t2, m.Src())
					currDice = m.DiceSrc(currentT1, t2)
					currAffinity = max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))
				}
				if m.DiceSrc(candidate, t2) > currDice {
					bestCandidate = candidate
					break
				}
				continue
			}

			candCommon, _, _ := commonMappedDescendants(candidate, t2, m.Src())
			candDice := m.DiceSrc(candidate, t2)
			candAffinity := max(0, computeAffinity(candidate, t2, m, DefaultAffinityWeights, true))

			if currCommon < 0 {
				currCommon, _, _ = commonMappedDescendants(currentT1, t2, m.Src())
				currDice = m.DiceSrc(currentT1, t2)
				currAffinity = max(0, computeAffinity(currentT1, t2, m, DefaultAffinityWeights, true))
			}

			canReclaim := (candCommon > currCommon && (candDice >= currDice || candAffinity >= currAffinity)) ||
				(candDice > currDice && candAffinity > currAffinity) ||
				(directKeyMatch(candidate, t2) && !directKeyMatch(currentT1, t2))

			if canReclaim && candAffinity > bestScore {
				bestScore = candAffinity
				bestCandidate = candidate
			}
		}

		if bestCandidate == nil {
			continue
		}

		for _, c1 := range currentT1.Children {
			if c2 := m.Src()[c1]; c2 != nil && c2.Parent == t2 {
				m.Remove(c1)
			}
		}
		m.Remove(currentT1)
		m.Add(bestCandidate, t2)
		reconcileDeclarationSignatures(bestCandidate, t2, m, r)

		if hasUnmappedChild(bestCandidate, m.Has) && hasUnmappedChild(t2, m.HasDst) {
			Recover(bestCandidate, t2, m)
		}
	}
}

// directKeyMatch reports whether the primary key (first child, unwrapping single-child
// wrappers) of n1 matches n2 by identical label or subtree isomorphism.
func directKeyMatch(n1, n2 *treesitter.ASTNode) bool {
	if n1 == nil || n2 == nil || len(n1.Children) == 0 || len(n2.Children) == 0 {
		return false
	}
	c1 := n1.Children[0]
	c2 := n2.Children[0]
	for len(c1.Children) == 1 {
		c1 = c1.Children[0]
	}
	for len(c2.Children) == 1 {
		c2 = c2.Children[0]
	}
	if c1.Type == c2.Type && c1.Label != "" && c1.Label == c2.Label {
		return true
	}
	return Isomorphic(c1, c2)
}

// hasEnclosingConstructAncestor checks if an outer ancestor matches the peer's parent construct,
// preventing inner blocks from stealing outer containers during post-order traversal.
func hasEnclosingConstructAncestor(t1, c *treesitter.ASTNode, r *rules.Rules) bool {
	if r == nil || (!r.IsBlock(t1.Type) && !r.IsDeclaration(t1.Type) && !r.IsWrapper(t1.Type)) {
		return false
	}
	if t1.Parent != nil && c.Parent != nil && !TypesMatch(t1.Parent.Type, c.Parent.Type, r) {
		for anc := t1.Parent; anc != nil; anc = anc.Parent {
			if TypesMatch(anc.Type, c.Type, r) && anc.Parent != nil && TypesMatch(anc.Parent.Type, c.Parent.Type, r) {
				return true
			}
		}
		for anc := c.Parent; anc != nil; anc = anc.Parent {
			if TypesMatch(t1.Type, anc.Type, r) && anc.Parent != nil && TypesMatch(t1.Parent.Type, anc.Parent.Type, r) {
				return true
			}
		}
	}
	return false
}

// hasEnclosingConstructWithMappedDescendant checks whether matching t1 to c would let an inner
// construct steal an outer container during post-order traversal. This happens when candidate c
// already holds mapped children belonging to an unmapped ancestor of t1 (or vice versa).
func hasEnclosingConstructWithMappedDescendant(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	return hasEnclosingConstructSide(t1, c, m.Src(), m.Dst(), m.Has, r) ||
		hasEnclosingConstructSide(c, t1, m.Dst(), m.Src(), m.HasDst, r)
}

func hasEnclosingConstructSide(
	inner, target *treesitter.ASTNode,
	partnerMap, revPartnerMap map[*treesitter.ASTNode]*treesitter.ASTNode,
	hasInner func(*treesitter.ASTNode) bool,
	r *rules.Rules,
) bool {
	inSubtree := func(root, n *treesitter.ASTNode) bool {
		return root == n || root.Contains(n)
	}

	indexed := inner.Index != nil && inner.PreSize > 0 && target.Index != nil && target.PreSize > 0
	maxLeftID := int32(-1)
	minRightID := int32(math.MaxInt32)
	var outsideNodes []*treesitter.ASTNode

	if indexed {
		innerStart, innerEnd := inner.ID, inner.ID+inner.PreSize
		hasOutside := false
		for _, d2 := range target.Index.Nodes[target.ID+1 : target.ID+target.PreSize] {
			d1, ok := revPartnerMap[d2]
			if !ok || d1 == nil {
				continue
			}
			if d1.Index == inner.Index {
				if d1.ID >= innerStart && d1.ID < innerEnd {
					continue
				}
				hasOutside = true
				if d1.ID < innerStart {
					maxLeftID = max(maxLeftID, d1.ID)
				} else {
					minRightID = min(minRightID, d1.ID)
				}
			} else if !inSubtree(inner, d1) {
				hasOutside = true
				outsideNodes = append(outsideNodes, d1)
			}
		}
		if !hasOutside {
			return false
		}
	} else {
		for _, d2 := range target.Descendants() {
			if d1, ok := revPartnerMap[d2]; ok && d1 != nil && !inSubtree(inner, d1) {
				outsideNodes = append(outsideNodes, d1)
			}
		}
		if len(outsideNodes) == 0 {
			return false
		}
	}

	isCall := func(t string) bool {
		return (r != nil && r.IsCall(t)) || (r == nil && rules.IsCall(t))
	}
	isDelimited := func(t string) bool {
		return (r != nil && r.IsDelimitedContainer(t)) || (r == nil && rules.IsDelimitedContainer(t))
	}
	isBlock := func(t string) bool {
		return (r != nil && r.IsBlock(t)) || (r == nil && rules.IsBlock(t))
	}
	isDecl := func(t string) bool {
		return (r != nil && r.IsDeclaration(t)) || (r == nil && rules.IsDeclaration(t))
	}
	isWrapper := func(t string) bool {
		return (r != nil && r.IsWrapper(t)) || (r == nil && rules.IsWrapper(t))
	}
	isExpr := func(t string) bool {
		return (r != nil && r.IsExpression(t)) || (r == nil && rules.IsExpression(t))
	}
	hasBodyOverlapSlow := func(b1, b2 *treesitter.ASTNode) bool {
		for _, d := range b1.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == b2 || b2.Contains(p)) {
				return true
			}
		}
		return false
	}

	// Cached across inner's ancestors so we only inspect bodies once.
	bodyResolved := false
	var targetBody, innerBody *treesitter.ASTNode
	innerBodyChecked := false
	innerBodyOverlaps := false
	targetBodyIDsBuilt := false
	var targetBodyPartnerIDs []int32

	hasBodyOverlap := func(body *treesitter.ASTNode) bool {
		if body == nil {
			return false
		}
		if indexed && body.Index == inner.Index && targetBody.Index == target.Index && targetBody.PreSize > 0 {
			if body.PreSize <= 1 {
				return false
			}
			if !targetBodyIDsBuilt {
				targetBodyIDsBuilt = true
				for _, d2 := range target.Index.Nodes[targetBody.ID : targetBody.ID+targetBody.PreSize] {
					if d1, ok := revPartnerMap[d2]; ok && d1 != nil && d1.Index == inner.Index {
						targetBodyPartnerIDs = append(targetBodyPartnerIDs, d1.ID)
					}
				}
				slices.Sort(targetBodyPartnerIDs)
			}
			start, end := body.ID+1, body.ID+body.PreSize
			idx, _ := slices.BinarySearch(targetBodyPartnerIDs, start)
			return idx < len(targetBodyPartnerIDs) && targetBodyPartnerIDs[idx] < end
		}
		return hasBodyOverlapSlow(body, targetBody)
	}

	for a1 := inner.Parent; a1 != nil; a1 = a1.Parent {
		if hasInner(a1) || !TypesMatch(a1.Type, target.Type, r) {
			continue
		}
		containsOutside := false
		if indexed && a1.Index == inner.Index {
			// Because a1 strictly encloses inner, any d1 < innerStart is already < a1End,
			// and any d1 >= innerEnd is already > a1.ID, so one-sided bounds are exact.
			containsOutside = maxLeftID > a1.ID || minRightID < a1.ID+a1.PreSize
		}
		if !containsOutside && len(outsideNodes) > 0 {
			containsOutside = slices.ContainsFunc(outsideNodes, a1.Contains)
		}
		if !containsOutside {
			continue
		}

		if isCall(a1.Type) {
			c1 := extractCalleeLabel(a1, r)
			c2 := extractCalleeLabel(target, r)
			if c1 != "" && c2 != "" && calleesCompatible(c1, c2) {
				return true
			}
			continue
		}
		if isDelimited(a1.Type) {
			p1, p2 := a1.Parent, target.Parent
			if p1 != nil && p2 != nil && isCall(p1.Type) && isCall(p2.Type) {
				c1 := extractCalleeLabel(p1, r)
				c2 := extractCalleeLabel(p2, r)
				if c1 != "" && c2 != "" && calleesCompatible(c1, c2) {
					return true
				}
				continue
			}
			return true
		}
		if isDecl(a1.Type) {
			n1 := getDeclarationName(a1)
			n2 := getDeclarationName(target)
			if n1 != "" && n2 != "" && n1 == n2 {
				return true
			}
			continue
		}
		if outerBody := findBodyBlock(a1, r); outerBody != nil {
			if !bodyResolved {
				bodyResolved = true
				targetBody = findBodyBlock(target, r)
				innerBody = findBodyBlock(inner, r)
			}
			if targetBody != nil {
				if !innerBodyChecked {
					innerBodyChecked = true
					innerBodyOverlaps = hasBodyOverlap(innerBody)
				}
				// Do not let an unmapped outer wrapper block inner when inner already owns target's body.
				if innerBodyOverlaps {
					continue
				}
				if hasBodyOverlap(outerBody) {
					return true
				}
				continue
			}
		}
		if isExpr(a1.Type) {
			op1 := findOperatorGlue(a1, r)
			op2 := findOperatorGlue(target, r)
			if op1 != nil && op2 != nil {
				if op1.Label == op2.Label {
					return true
				}
				continue
			}
			return true
		}
		if isBlock(a1.Type) || isWrapper(a1.Type) {
			return true
		}
	}

	return false
}

// hasMatchingOperatorCandidateInScope reports whether another unmapped candidate in scope
// has matching operator glue and shares mapped descendants with t1.
func hasMatchingOperatorCandidateInScope(t1, c *treesitter.ASTNode, opLabel string, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || opLabel == "" || m == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(t1.GetLanguage()))
	anc2 := cmp.Or(NearestMatchedAncestor(c, m, true), c.Root())
	for _, d2 := range anc2.Descendants() {
		if d2 == c || m.HasDst(d2) || !TypesMatch(t1.Type, d2.Type, r) {
			continue
		}
		op := findOperatorGlue(d2, r)
		if op != nil && op.Label == opLabel && hasCommonDescendant(t1, d2, m) {
			return true
		}
	}
	return false
}

// isUnmatchedCallPair reports whether exactly one of ch1/ch2 is a call node and that
// call node is unmapped in m.
func isUnmatchedCallPair(ch1, ch2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	call1 := isCallNode(ch1, r)
	call2 := isCallNode(ch2, r)
	if call1 == call2 {
		return false
	}
	if call1 {
		return !m.Has(ch1)
	}
	return !m.HasDst(ch2)
}

// unwrapCallOperand peels expression wrappers (including under LocalVarDeclarations
// and ignoring cast type children) down to the inner operand.
func unwrapCallOperand(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	curr := n
	for {
		sub := substantiveChild(curr, r, true, true)
		if sub == nil {
			return curr
		}
		curr = sub
	}
}

// singleSubstantiveRHS returns the unwrapped RHS expression when nodes contains
// exactly one substantive node, or nil otherwise.
func singleSubstantiveRHS(nodes []*treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	var rhs *treesitter.ASTNode
	for _, ch := range nodes {
		if !isSubstantiveChild(ch, r) {
			continue
		}
		if rhs != nil {
			return nil
		}
		rhs = ch
	}
	return unwrapCallOperand(rhs, r)
}

// hasUnmatchedCallWrapperMismatch reports whether two single-child wrappers pair an
// unmapped call against a non-call (for example, Go's RHS expression_list around a call
// matching an extracted short_var_declaration's expression_list via a moved argument).
func hasUnmatchedCallWrapperMismatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(t1.GetLanguage()))
	rl := ruleLookup{r: r}
	if !rl.isWrapper(t1.Type) || !rl.isWrapper(c.Type) {
		return false
	}
	ch1 := unwrapCallOperand(t1, r)
	ch2 := unwrapCallOperand(c, r)
	if ch1 == t1 || ch2 == c {
		return false
	}
	return isUnmatchedCallPair(ch1, ch2, m, r)
}

// hasUnmatchedCallAssignmentMismatch keeps an extracted var assignment from stealing
// a call assignment with a different target name via a moved argument.
func hasUnmatchedCallAssignmentMismatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(t1.GetLanguage()))
	_, rhsNodes1 := getAssignmentSides(t1, r)
	_, rhsNodes2 := getAssignmentSides(c, r)
	if len(rhsNodes1) == 0 || len(rhsNodes2) == 0 {
		return false
	}
	rhs1 := singleSubstantiveRHS(rhsNodes1, r)
	rhs2 := singleSubstantiveRHS(rhsNodes2, r)
	if rhs1 == nil || rhs2 == nil || !hasDisjointAssignmentTargets(t1, c, r) {
		return false
	}
	return isUnmatchedCallPair(rhs1, rhs2, m, r)
}

// hasIncompatibleCallParents reports whether n1 and n2 are children of call nodes
// whose callees/arguments are incompatible or hit an unmapped enclosing/inner call.
func hasIncompatibleCallParents(n1, n2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if n1 == nil || n2 == nil || n1.Parent == nil || n2.Parent == nil {
		return false
	}
	if !isCallNode(n1.Parent, r) || !isCallNode(n2.Parent, r) {
		return false
	}
	if !hasCallCalleeOrArgMatch(n1.Parent, n2.Parent, m, r) {
		return true
	}
	return !calleesCompatible(extractCallCallee(n1.Parent, r), extractCallCallee(n2.Parent, r)) &&
		hasHollowEnclosingCall(n1.Parent, n2.Parent, m, r)
}

func isCallAncestorBoundary(anc *treesitter.ASTNode, r *rules.Rules) bool {
	if isBlockNode(anc, r) {
		return true
	}
	if r != nil {
		return r.IsDeclaration(anc.Type) || r.IsClosure(anc.Type) || (r.IsStatement(anc.Type) && !r.IsCall(anc.Type))
	}
	return rules.IsDeclaration(anc.Type) || rules.IsClosure(anc.Type) || (rules.IsStatement(anc.Type) && !rules.IsCall(anc.Type))
}

// hasHollowEnclosingCall blocks an outer call from stealing a match that fits an
// unmapped inner call, or an inner call from stealing one that fits an unmapped outer call.
func hasHollowEnclosingCall(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	if !isCallNode(t1, r) || !isCallNode(c, r) {
		return false
	}

	checkAncestor := func(inner, target *treesitter.ASTNode, hasPartner func(*treesitter.ASTNode) bool) bool {
		targetCallee := extractCallCallee(target, r)
		if targetCallee == "" {
			return false
		}
		innerCallee := extractCallCallee(inner, r)
		if innerCallee != "" && calleesCompatible(innerCallee, targetCallee) {
			return false
		}
		for anc := inner.Parent; anc != nil; anc = anc.Parent {
			if isCallAncestorBoundary(anc, r) {
				break
			}
			if isCallNode(anc, r) && !hasPartner(anc) {
				ancCallee := extractCallCallee(anc, r)
				if ancCallee != "" && calleesCompatible(ancCallee, targetCallee) {
					return true
				}
			}
		}
		return false
	}
	if checkAncestor(t1, c, m.Has) || checkAncestor(c, t1, m.HasDst) {
		return true
	}

	check := func(outer, target *treesitter.ASTNode, partnerMap map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		targetCallee := extractCallCallee(target, r)
		outerCallee := extractCallCallee(outer, r)
		desc := outer.Descendants()
		diceOuter := -1.0
		getDiceOuter := func() float64 {
			if diceOuter < 0 {
				diceOuter = Dice(outer, target, partnerMap)
			}
			return diceOuter
		}

		for _, inner := range desc {
			if inner == outer || !isCallNode(inner, r) || partnerMap[inner] != nil {
				continue
			}
			innerCallee := extractCallCallee(inner, r)

			isInnerBetter := false
			if targetCallee != "" && innerCallee != "" && calleesCompatible(targetCallee, innerCallee) {
				isInnerBetter = true
			} else if inner.Type == target.Type && outer.Type != target.Type {
				isInnerBetter = true
			} else if !calleesCompatible(outerCallee, targetCallee) {
				if Dice(inner, target, partnerMap) > getDiceOuter() {
					isInnerBetter = true
				}
			}
			if !isInnerBetter {
				continue
			}
			hasMappedDesc := false
			hasOutsideDesc := false
			for _, d := range desc {
				partner, ok := partnerMap[d]
				if !ok || (partner != target && !target.Contains(partner)) {
					continue
				}
				if inner == d || inner.Contains(d) {
					hasMappedDesc = true
				} else {
					hasOutsideDesc = true
					break
				}
			}
			if hasMappedDesc && !hasOutsideDesc {
				return true
			}
		}
		return false
	}

	return check(c, t1, m.Dst()) || check(t1, c, m.Src())
}

// hasHollowEnclosingControlFlow prevents a newly added outer wrapper construct
// (such as an early-return guard if-else) from stealing the identity of an inner
// construct that already holds the matching subtree.
func hasHollowEnclosingControlFlow(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rulesFor(t1))
	if !TypesMatch(t1.Type, c.Type, r) {
		return false
	}
	isClause := (r != nil && r.IsClause(t1.Type)) || (r == nil && rules.IsClause(t1.Type))
	isBlock := (r != nil && r.IsBlock(t1.Type)) || (r == nil && rules.IsBlock(t1.Type))
	if isClause || isBlock {
		checkHollowNested := func(outer, target *treesitter.ASTNode, partnerMap map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
			if isBlock && outer.Parent != nil {
				isDecl := (r != nil && (r.IsContainerDeclaration(outer.Parent.Type) || r.IsClosure(outer.Parent.Type))) ||
					(r == nil && (rules.IsContainerDeclaration(outer.Parent.Type) || rules.IsClosure(outer.Parent.Type)))
				if isDecl {
					return false
				}
			}
			outerDesc := outer.Descendants()
			for _, inner := range outerDesc {
				if inner == outer || partnerMap[inner] != nil || !TypesMatch(target.Type, inner.Type, r) {
					continue
				}
				innerMatches, outsideMatches := 0, 0
				for _, d := range outerDesc {
					p, ok := partnerMap[d]
					if !ok || (p != target && !target.Contains(p)) {
						continue
					}
					if d == inner || inner.Contains(d) {
						innerMatches++
					} else {
						outsideMatches++
					}
				}
				if isBlock {
					if innerMatches > 0 && outsideMatches == 0 {
						return true
					}
				} else if innerMatches > 0 && innerMatches > outsideMatches*2 {
					return true
				}
			}
			return false
		}
		if checkHollowNested(c, t1, m.Dst()) || checkHollowNested(t1, c, m.Src()) {
			return true
		}
	}
	if findBodyBlock(t1, r) == nil || findBodyBlock(c, r) == nil {
		return false
	}

	countBodyMatches := func(body, target *treesitter.ASTNode, partnerMap map[*treesitter.ASTNode]*treesitter.ASTNode) int {
		matches := 0
		for _, d := range body.Descendants() {
			if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
				matches++
			}
		}
		return matches
	}

	countHeaderMatches := func(outer, body, target *treesitter.ASTNode, partnerMap map[*treesitter.ASTNode]*treesitter.ASTNode) int {
		matches := 0
		for _, ch := range outer.Children {
			if ch == body || ch.IsKeyword {
				continue
			}
			isBranch := (r != nil && (r.IsBlock(ch.Type) || r.IsClause(ch.Type))) ||
				(r == nil && (rules.IsBlock(ch.Type) || rules.IsClause(ch.Type))) ||
				findBodyBlock(ch, r) != nil
			if isBranch {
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

	check := func(outer, target *treesitter.ASTNode, partnerMap map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		body := findBodyBlock(outer, r)
		bodyMatches := countBodyMatches(body, target, partnerMap)
		// An outer block with >= 8 matched descendants has real body continuity,
		// so it isn't a hollow wrapper even if an inner branch also matches.
		if bodyMatches >= 8 {
			return false
		}
		headerBodyMatches := bodyMatches + countHeaderMatches(outer, body, target, partnerMap)
		for _, inner := range outer.Descendants() {
			if inner == outer || partnerMap[inner] != nil {
				continue
			}
			if !TypesMatch(target.Type, inner.Type, r) || findBodyBlock(inner, r) == nil {
				continue
			}
			innerMatches := 0
			for _, d := range inner.Descendants() {
				if p, ok := partnerMap[d]; ok && (p == target || target.Contains(p)) {
					innerMatches++
				}
			}
			// Require the inner construct to hold more than 2x the outer header+body
			// matches so incidental shared condition tokens don't anchor a hollow guard.
			if innerMatches > 0 && innerMatches > headerBodyMatches*2 {
				return true
			}
		}
		return false
	}

	return check(c, t1, m.Dst()) || check(t1, c, m.Src())
}

// hasHollowEnclosingSelector stops nested field accesses (like a.b.c) from stealing
// matches across nesting levels, ensuring an inner selector doesn't steal an outer
// candidate while its true outer counterpart is still unmapped.
func hasHollowEnclosingSelector(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	isSelector := func(t string) bool {
		return (r != nil && r.IsSelector(t)) || (r == nil && rules.IsSelector(t))
	}
	if !isSelector(t1.Type) || !isSelector(c.Type) {
		return false
	}

	f1 := extractFieldLabel(t1)
	fC := extractFieldLabel(c)
	if f1 == fC || f1 == "" || fC == "" {
		return false
	}

	// Don't let an inner selector claim candidate if an unmapped outer ancestor has the matching field.
	checkAncestor := func(inner, target *treesitter.ASTNode, hasPartner func(*treesitter.ASTNode) bool) bool {
		targetField := extractFieldLabel(target)
		for anc := inner.Parent; anc != nil; anc = anc.Parent {
			if isSelector(anc.Type) && !hasPartner(anc) {
				if extractFieldLabel(anc) == targetField {
					return true
				}
			}
		}
		return false
	}
	if checkAncestor(t1, c, m.Has) || checkAncestor(c, t1, m.HasDst) {
		return true
	}

	// Don't let an outer selector swallow candidate if an unmapped inner child matches better.
	checkDescendant := func(outer, target *treesitter.ASTNode, partnerMap map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		targetField := extractFieldLabel(target)
		outerField := extractFieldLabel(outer)
		desc := outer.Descendants()
		diceOuter := -1.0
		getDiceOuter := func() float64 {
			if diceOuter < 0 {
				diceOuter = Dice(outer, target, partnerMap)
			}
			return diceOuter
		}

		for _, inner := range desc {
			if inner == outer || !isSelector(inner.Type) || partnerMap[inner] != nil {
				continue
			}
			innerField := extractFieldLabel(inner)
			isInnerBetter := (innerField == targetField && innerField != "" && outerField != targetField) ||
				calleesCompatible(targetField, innerField) ||
				(!calleesCompatible(outerField, targetField) && Dice(inner, target, partnerMap) > getDiceOuter())
			if !isInnerBetter {
				continue
			}
			hasMappedDesc, hasOutsideDesc := false, false
			for _, d := range desc {
				partner, ok := partnerMap[d]
				if !ok || (partner != target && !target.Contains(partner)) {
					continue
				}
				if inner == d || inner.Contains(d) {
					hasMappedDesc = true
				} else {
					hasOutsideDesc = true
					break
				}
			}
			if hasMappedDesc && !hasOutsideDesc {
				return true
			}
		}
		return false
	}

	return checkDescendant(c, t1, m.Dst()) || checkDescendant(t1, c, m.Src())
}

// extractFieldLabel extracts the field or member identifier label from selector node n.
func extractFieldLabel(n *treesitter.ASTNode) string {
	if n == nil || len(n.Children) < 2 {
		return ""
	}
	fieldChild := n.Children[len(n.Children)-1]
	if fieldChild.Label != "" {
		return fieldChild.Label
	}
	for _, gc := range fieldChild.Children {
		if gc.Label != "" {
			return gc.Label
		}
	}
	return ""
}

// hasCallCalleeOrArgMatch reports whether two call nodes share any matched tokens
// outside of trailing block/closure children, or share callee label similarity.
func hasCallCalleeOrArgMatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil {
		return false
	}
	callee1 := extractCalleeLabel(t1, r)
	callee2 := extractCalleeLabel(c, r)

	// Don't let a newly introduced helper steal t1 if the original callee
	// is still sitting unmapped in scope.
	if callee1 != "" && callee2 != "" && !calleesCompatible(callee1, callee2) {
		if hasUnmappedPeerWithCallee(c, callee1, m, r) {
			return false
		}
	}

	if m != nil {
		for _, d := range t1.Descendants() {
			if partner, ok := m.Src()[d]; ok && c.Contains(partner) {
				inBlock := false
				for anc := d; anc != nil && anc != t1; anc = anc.Parent {
					if (r != nil && r.IsBlock(anc.Type)) || (r == nil && rules.IsBlock(anc.Type)) {
						inBlock = true
						break
					}
				}
				if !inBlock {
					return true
				}
			}
		}
	}

	return calleesCompatible(callee1, callee2)
}

// calleesCompatible reports whether two callee names are identical or share a
// substantive substring prefix/suffix indicating a rename or refactor.
func calleesCompatible(c1, c2 string) bool {
	if c1 == "" || c2 == "" {
		return false
	}
	if c1 == c2 {
		return true
	}
	if len(c1) >= 4 && len(c2) >= 4 && (strings.Contains(c1, c2) || strings.Contains(c2, c1)) {
		return true
	}
	return false
}

// hasUnmappedPeerWithCallee reports whether an unmapped call with calleeName exists
// in the innermost block enclosing c (Case 48).
func hasUnmappedPeerWithCallee(c *treesitter.ASTNode, calleeName string, m *Mapping, r *rules.Rules) bool {
	if c == nil || calleeName == "" {
		return false
	}
	var scope *treesitter.ASTNode
	for anc := c.Parent; anc != nil; anc = anc.Parent {
		if (r != nil && r.IsBlock(anc.Type)) || (r == nil && rules.IsBlock(anc.Type)) {
			scope = anc
			break
		}
	}
	scope = cmp.Or(scope, c.Parent)
	if scope == nil {
		return false
	}

	for _, d := range scope.Descendants() {
		if d == c {
			continue
		}
		isCall := (r != nil && r.IsCall(d.Type)) || (r == nil && rules.IsCall(d.Type))
		if isCall && !m.HasDst(d) {
			if extractCalleeLabel(d, r) == calleeName {
				return true
			}
		}
	}
	return false
}

func extractCallCallee(n *treesitter.ASTNode, r *rules.Rules) string {
	if label := extractCalleeLabel(n, r); label != "" {
		return label
	}
	if n == nil {
		return ""
	}
	for _, c := range n.Children {
		isSelector := (r != nil && r.IsSelector(c.Type)) || (r == nil && rules.IsSelector(c.Type))
		if isSelector {
			for i := len(c.Children) - 1; i >= 0; i-- {
				if c.Children[i].Label != "" {
					return c.Children[i].Label
				}
			}
		}
	}
	return ""
}

func extractCalleeLabel(n *treesitter.ASTNode, r *rules.Rules) string {
	if n == nil {
		return ""
	}
	for _, c := range n.Children {
		isBlock := (r != nil && r.IsBlock(c.Type)) || (r == nil && rules.IsBlock(c.Type))
		isWrapper := (r != nil && r.IsWrapper(c.Type)) || (r == nil && rules.IsWrapper(c.Type))
		if isBlock || isWrapper {
			continue
		}
		if c.Label != "" {
			return c.Label
		}
		for _, gc := range c.Children {
			if gc.Label != "" {
				return gc.Label
			}
		}
	}
	return ""
}

// hasForeignMappedDescendants reports whether candidate contains a node mapped from outside t1.
func hasForeignMappedDescendants(t1, candidate *treesitter.ASTNode, m *Mapping) bool {
	if t1 == nil || candidate == nil || m == nil {
		return false
	}
	dstMap := m.Dst()
	for _, d2 := range candidate.Descendants() {
		if src := dstMap[d2]; src != nil {
			if !t1.Contains(src) {
				return true
			}
		}
	}
	return false
}

// hasDisjointAssignmentTargets reports whether t1 and c assign to completely disjoint
// target variables. Returns false if either node isn't an assignment or declaration, or
// if we couldn't resolve any target names.
func hasDisjointAssignmentTargets(t1, c *treesitter.ASTNode, r *rules.Rules) bool {
	names1 := getAssignmentTargetNames(t1, r)
	names2 := getAssignmentTargetNames(c, r)
	if len(names1) == 0 || len(names2) == 0 {
		return false
	}
	return !slices.ContainsFunc(names1, func(n1 string) bool {
		return slices.Contains(names2, n1)
	})
}

// getAssignmentTargetNames extracts variable names targeted on the LHS of an
// assignment or declaration statement.
func getAssignmentTargetNames(n *treesitter.ASTNode, r *rules.Rules) []string {
	if n == nil {
		return nil
	}
	if r == nil {
		r = rulesFor(n)
	}
	isAssign := (r != nil && r.IsAssignment(n.Type)) || (r == nil && rules.IsAssignment(n.Type))
	isDecl := (r != nil && r.IsLocalVarDeclaration(n.Type)) || (r == nil && rules.IsLocalVarDeclaration(n.Type))
	isDeclarator := (r != nil && r.IsDeclarator(n.Type)) || (r == nil && rules.IsDeclarator(n.Type))
	if !isAssign && !isDecl && !isDeclarator {
		if len(n.Children) == 1 {
			child := n.Children[0]
			isChildAssign := (r != nil && r.IsAssignment(child.Type)) || (r == nil && rules.IsAssignment(child.Type))
			isChildDecl := (r != nil && r.IsLocalVarDeclaration(child.Type)) || (r == nil && rules.IsLocalVarDeclaration(child.Type))
			isChildDeclarator := (r != nil && r.IsDeclarator(child.Type)) || (r == nil && rules.IsDeclarator(child.Type))
			if isChildAssign || isChildDecl || isChildDeclarator {
				return getAssignmentTargetNames(child, r)
			}
		}
		return nil
	}
	var collectTargets func(*treesitter.ASTNode, *[]string)
	collectTargets = func(node *treesitter.ASTNode, out *[]string) {
		if node == nil {
			return
		}
		// Skip type annotations, RHS values, and nested parameter declarations inside declarators.
		if r != nil && (r.IsTypeField(node.FieldName()) || r.IsAssignedValueField(node.FieldName()) ||
			(r.IsDeclaration(node.Type) && !r.IsLocalVarDeclaration(node.Type) && !r.IsDeclarator(node.Type))) {
			return
		}
		isID := (r != nil && r.IsIdentifier(node.Type)) || (r == nil && rules.IsIdentifier(node.Type))
		if isID && node.Label != "" {
			*out = append(*out, node.Label)
		}
		for _, ch := range node.Children {
			collectTargets(ch, out)
		}
	}

	var targetNames []string
	for _, child := range n.Children {
		fld := child.FieldName()
		if fld != "" && r != nil && r.IsAssignTargetField(fld) {
			collectTargets(child, &targetNames)
		}
	}
	if len(targetNames) > 0 {
		return targetNames
	}
	if opIdx := slices.IndexFunc(n.Children, func(child *treesitter.ASTNode) bool {
		return isOperatorGlue(child, r)
	}); opIdx >= 0 {
		for _, child := range n.Children[:opIdx] {
			collectTargets(child, &targetNames)
		}
		if len(targetNames) > 0 {
			return targetNames
		}
	}
	// Look inside declarators when `=` lives on an inner node (like init_declarator in C or var_spec in Go).
	for _, child := range n.Children {
		if opChildIdx := slices.IndexFunc(child.Children, func(gc *treesitter.ASTNode) bool {
			return isOperatorGlue(gc, r)
		}); opChildIdx >= 0 {
			for _, gc := range child.Children[:opChildIdx] {
				collectTargets(gc, &targetNames)
			}
		}
	}
	if len(targetNames) > 0 {
		return targetNames
	}
	return nil
}

func isLeftOperand(n, op, left *treesitter.ASTNode) bool {
	if left != nil {
		return n == left || left.Contains(n)
	}
	return n.StartByte < op.StartByte
}

// hasCrossSideOperatorMismatch reports whether an inner binary expression
// candidate crosses sides of its operator when an unmapped parent binary
// expression has the same operator type and already places the shared operand on that side.
func hasCrossSideOperatorMismatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	op1 := findOperatorGlue(t1, r)
	op2 := findOperatorGlue(c, r)
	if op1 == nil || op2 == nil {
		return false
	}
	sameSide := 0
	crossSide := 0
	var crossLeftToRight, crossRightToLeft bool
	t1Left := t1.ChildByFieldName("left")
	cLeft := c.ChildByFieldName("left")
	for _, d1 := range t1.Descendants() {
		if d1 == op1 {
			continue
		}
		d2, ok := m.Src()[d1]
		if !ok || d2 == op2 || !c.Contains(d2) {
			continue
		}
		left1 := isLeftOperand(d1, op1, t1Left)
		left2 := isLeftOperand(d2, op2, cLeft)
		if left1 == left2 {
			sameSide++
		} else {
			crossSide++
			if left1 {
				crossLeftToRight = true
			} else {
				crossRightToLeft = true
			}
		}
	}
	if sameSide > 0 || crossSide == 0 || (crossLeftToRight && crossRightToLeft) {
		return false
	}
	if t1.Parent != nil && !m.Has(t1.Parent) && TypesMatch(t1.Type, t1.Parent.Type, r) {
		if parentOp1 := findOperatorGlue(t1.Parent, r); parentOp1 != nil {
			if (t1.StartByte < parentOp1.StartByte) == crossRightToLeft {
				return true
			}
		}
	}
	if c.Parent != nil && !m.HasDst(c.Parent) && TypesMatch(c.Type, c.Parent.Type, r) {
		if parentOp2 := findOperatorGlue(c.Parent, r); parentOp2 != nil {
			if (c.StartByte < parentOp2.StartByte) == crossLeftToRight {
				return true
			}
		}
	}
	return false
}

// hasEnclosingOperatorMismatch reports whether t1 and c have different operators while one
// encloses an unmapped expression with the other's operator.
func hasEnclosingOperatorMismatch(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(t1.GetLanguage()), rules.Get(c.GetLanguage()))
	isExpr1 := (r != nil && r.IsExpression(t1.Type)) || (r == nil && rules.IsExpression(t1.Type))
	isExpr2 := (r != nil && r.IsExpression(c.Type)) || (r == nil && rules.IsExpression(c.Type))
	if !isExpr1 || !isExpr2 {
		return false
	}
	op1 := findOperatorGlue(t1, r)
	op2 := findOperatorGlue(c, r)
	if op1 == nil || op2 == nil || op1.Label == op2.Label {
		return false
	}
	// If c has a different operator from t1, but c wraps an unmapped expression with t1's operator,
	// t1 belongs inside that inner expression instead of stealing the outer wrapper.
	for _, d2 := range c.Descendants() {
		if !m.HasDst(d2) {
			isD2Expr := (r != nil && r.IsExpression(d2.Type)) || (r == nil && rules.IsExpression(d2.Type))
			if isD2Expr {
				if opD2 := findOperatorGlue(d2, r); opD2 != nil && opD2.Label == op1.Label {
					return true
				}
			}
		}
	}
	// Same check in reverse: make sure t1 doesn't wrap an unmapped expression meant for c.
	for _, d1 := range t1.Descendants() {
		if !m.Has(d1) {
			isD1Expr := (r != nil && r.IsExpression(d1.Type)) || (r == nil && rules.IsExpression(d1.Type))
			if isD1Expr {
				if opD1 := findOperatorGlue(d1, r); opD1 != nil && opD1.Label == op2.Label {
					return true
				}
			}
		}
	}
	return false
}

// hasSplitStatementDescendant reports whether an operator expression has mapped
// operands that land in different statements outside candidate c (or vice versa).
func hasSplitStatementDescendant(t1, c *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(t1.GetLanguage()), rules.Get(c.GetLanguage()))
	op1 := findOperatorGlue(t1, r)
	op2 := findOperatorGlue(c, r)
	if op1 == nil || op2 == nil {
		return false
	}

	isInlinedVarDecl := func(stmt, target *treesitter.ASTNode, revMap map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		if stmt == nil || target == nil || revMap[stmt] != nil {
			return false
		}
		decl1 := stmt.EnclosingContainerDeclaration(r)
		decl2 := target.EnclosingContainerDeclaration(r)
		if decl1 != decl2 || (decl1 == nil && stmt.Root() != target.Root()) {
			return false
		}
		targetNames := getAssignmentTargetNames(stmt, r)
		if len(targetNames) == 0 {
			return false
		}
		var targetNodes []*treesitter.ASTNode
		if target.Index != nil && target.PreSize > 0 {
			targetNodes = target.Index.Nodes[target.ID : target.ID+target.PreSize]
		} else {
			targetNodes = target.PreOrder()
		}
		return slices.ContainsFunc(targetNodes, func(desc *treesitter.ASTNode) bool {
			isID := (r != nil && r.IsIdentifier(desc.Type)) || (r == nil && rules.IsIdentifier(desc.Type))
			return isID && desc.Label != "" && slices.Contains(targetNames, desc.Label)
		})
	}

	checkSplit := func(root, target *treesitter.ASTNode, targetMap, reverseMap map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
		var nodes []*treesitter.ASTNode
		if root.Index != nil {
			if root.PreSize > 1 {
				nodes = root.Index.Nodes[root.ID+1 : root.ID+root.PreSize]
			}
		} else {
			nodes = root.Descendants()
		}

		var stmtTarget *treesitter.ASTNode
		hasInside := false
		hasOutsideStmt := false

		for _, d1 := range nodes {
			d2, ok := targetMap[d1]
			if !ok {
				continue
			}
			if target.Contains(d2) || target == d2 {
				hasInside = true
			} else {
				stmtD2 := FindImmediateStatement(d2, r)
				if stmtTarget == nil {
					stmtTarget = FindImmediateStatement(target, r)
				}
				if stmtD2 != nil && stmtTarget != nil && stmtD2 != stmtTarget {
					if reverseMap == nil || !isInlinedVarDecl(stmtD2, target, reverseMap) {
						hasOutsideStmt = true
					}
				}
			}
			if hasInside && hasOutsideStmt {
				return true
			}
		}
		return false
	}

	if checkSplit(t1, c, m.Src(), nil) {
		return true
	}
	return checkSplit(c, t1, m.Dst(), m.Src())
}

// hasAsymmetricOperatorOperands reports whether t1 and c2Parent are binary or comparison
// operator expressions where only one side of the operator matches and the other side is
// unmapped or belongs to a foreign statement.
func hasAsymmetricOperatorOperands(t1, c2Parent, matchedChild *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if t1 == nil || c2Parent == nil || matchedChild == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rules.Get(t1.GetLanguage()), rules.Get(c2Parent.GetLanguage()))
	isExpr := (r != nil && r.IsExpression(t1.Type)) || (r == nil && rules.IsExpression(t1.Type))
	isStmt := (r != nil && r.IsStatement(t1.Type)) || (r == nil && rules.IsStatement(t1.Type))
	if !isExpr || isStmt {
		return false
	}

	op1 := findOperatorGlue(t1, r)
	op2 := findOperatorGlue(c2Parent, r)
	if op1 == nil || op2 == nil {
		return false
	}

	t1Left := t1.ChildByFieldName("left")
	p2Left := c2Parent.ChildByFieldName("left")

	cLeft := isLeftOperand(matchedChild, op1, t1Left)
	c2 := m.Src()[matchedChild]
	c2Left := cLeft
	if c2 != nil {
		c2Left = isLeftOperand(c2, op2, p2Left)
	}
	stmt1 := findActualEnclosingStatement(t1, r)
	stmt2 := findActualEnclosingStatement(c2Parent, r)
	isCrossStatement := false
	if stmt1 != nil && stmt2 != nil {
		if mapped1, ok := m.Src()[stmt1]; ok && mapped1 != stmt2 {
			isCrossStatement = true
		}
		if mapped2, ok := m.Dst()[stmt2]; ok && mapped2 != stmt1 {
			isCrossStatement = true
		}
	}

	d2Check := func(d2 *treesitter.ASTNode) bool {
		if d2 == nil || !c2Parent.Contains(d2) {
			return false
		}
		return isLeftOperand(d2, op2, p2Left) != c2Left
	}

	hasOppositeMatch := false
	for _, ch1 := range t1.Children {
		if ch1 == op1 || isGlueToken(ch1, r) {
			continue
		}
		if isLeftOperand(ch1, op1, t1Left) == cLeft {
			continue // same side
		}
		if d2 := m.Src()[ch1]; d2Check(d2) {
			hasOppositeMatch = true
			break
		}
		for _, desc1 := range ch1.Descendants() {
			if d2 := m.Src()[desc1]; d2Check(d2) {
				hasOppositeMatch = true
				break
			}
		}
		if hasOppositeMatch {
			break
		}
	}

	if !hasOppositeMatch {
		if isCrossStatement {
			return true
		}
		for _, ch1 := range t1.Children {
			if ch1 == op1 || isGlueToken(ch1, r) || isLeftOperand(ch1, op1, t1Left) == cLeft {
				continue
			}
			if d2 := m.Src()[ch1]; d2 != nil && !c2Parent.Contains(d2) {
				return true
			}
			for _, desc1 := range ch1.Descendants() {
				if d2 := m.Src()[desc1]; d2 != nil && !c2Parent.Contains(d2) {
					return true
				}
			}
		}
		for _, ch2 := range c2Parent.Children {
			if ch2 == op2 || isGlueToken(ch2, r) || isLeftOperand(ch2, op2, p2Left) == c2Left {
				continue
			}
			if s1 := m.Dst()[ch2]; s1 != nil && !t1.Contains(s1) {
				return true
			}
			for _, desc2 := range ch2.Descendants() {
				if s1 := m.Dst()[desc2]; s1 != nil && !t1.Contains(s1) {
					return true
				}
			}
		}
	}
	return false
}
