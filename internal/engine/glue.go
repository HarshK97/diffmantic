package engine

import (
	"cmp"
	"slices"

	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// RecoverGlueAnchors pairs unmapped parent containers when their operands or body
// blocks already match, keeping shared operators and recovering any remaining children.
func RecoverGlueAnchors(m *Mapping) {
	if m == nil {
		return
	}
	pairs := slices.Clone(m.Pairs)
	for _, p := range pairs {
		c1, c2 := p.Src, p.Dst
		if c1 == nil || c2 == nil {
			continue
		}
		if treesitter.IsMutuallyExclusiveField(c1.FieldName(), c2.FieldName()) {
			continue
		}
		r := rulesFor(c1)
		p1 := getEffectiveParent(c1, r)
		p2 := getEffectiveParent(c2, r)
		if p1 == nil || p2 == nil || m.Has(p1) || m.HasDst(p2) {
			continue
		}
		if treesitter.IsMutuallyExclusiveField(p1.FieldName(), p2.FieldName()) {
			continue
		}
		if !TypesMatch(p1.Type, p2.Type, r) {
			continue
		}
		if !isSameScope(p1, p2, m, r) {
			continue
		}
		lineDist := int(p1.StartRow) - int(p2.StartRow)
		if lineDist < 0 {
			lineDist = -lineDist
		}

		body1 := findBodyBlock(p1, r)
		body2 := findBodyBlock(p2, r)
		if body1 != nil && body2 != nil {
			isDecl := (r != nil && r.IsDeclaration(p1.Type)) || (r == nil && rules.IsDeclaration(p1.Type))

			// Matched body block in a control-flow statement or declaration.
			if m.Src()[body1] == body2 {
				if isAnonymousClosureVsNamedContainer(p1, p2, r) || hasDirectHeaderMappedToOtherConstruct(p1, body1, p2, body2, m, r) {
					continue
				}
				if isDecl {
					if m.DiceSrc(p1, p2) < 0.30 {
						continue
					}
				} else if lineDist > 10 {
					continue
				}
				m.Add(p1, p2)
				pairEnclosingExpressionStatements(p1, p2, m, r)
				pairKeywordGlue(p1, p2, m, r)
				if isDecl {
					reconcileDeclarationSignatures(p1, p2, m, r)
				}
				Recover(p1, p2, m)
				continue
			}

			// Matched condition or header when the body is unmapped or was claimed by an
			// inner descendant inside the target body block (re-aligned like reconcileBodyBlocks).
			body1StolenInsideBody2 := m.Has(body1) && !m.HasDst(body2) && body2.Contains(m.Get(body1))
			body2StolenInsideBody1 := m.HasDst(body2) && !m.Has(body1) && body1.Contains(m.Dst()[body2])
			if (!m.Has(body1) && !m.HasDst(body2)) || body1StolenInsideBody2 || body2StolenInsideBody1 {
				if isDecl || hasForeignHeaderOwner(p1, p2, m, r) {
					continue
				}
				if c1 != body1 && c2 != body2 && !isGlueToken(c1, r) {
					if lineDist > 2 || isBoilerplateCondition(c1, r) || isBoilerplateCondition(c2, r) {
						continue
					}
					m.Add(p1, p2)
					pairEnclosingExpressionStatements(p1, p2, m, r)
					if body1StolenInsideBody2 || body2StolenInsideBody1 {
						m.Add(body1, body2)
					}
					pairKeywordGlue(p1, p2, m, r)
					Recover(p1, p2, m)
					continue
				}
			}
		}

		// Binary or assignment expression with a matching operator.
		if isGlueToken(c1, r) {
			continue
		}
		op1 := findOperatorGlue(p1, r)
		op2 := findOperatorGlue(p2, r)
		if op1 != nil && op2 != nil && op1.Label == op2.Label && lineDist <= 10 {
			// Don't let a shared '=' (like a default value) pair unrelated declarations.
			if (isDeclarationLike(p1.Type, r) || isDeclarationLike(p2.Type, r)) && !canMatchDeclarations(p1, p2, m, r) {
				continue
			}
			if (c1.StartByte < op1.StartByte) != (c2.StartByte < op2.StartByte) {
				continue
			}
			stmt1 := findActualEnclosingStatement(p1, r)
			stmt2 := findActualEnclosingStatement(p2, r)
			if stmt1 != nil && stmt2 != nil {
				isCrossStatement := false
				if mapped1, ok := m.Src()[stmt1]; ok && mapped1 != stmt2 {
					isCrossStatement = true
				}
				if mapped2, ok := m.Dst()[stmt2]; ok && mapped2 != stmt1 {
					isCrossStatement = true
				}
				if isCrossStatement {
					// Don't anchor the operator across different statements unless the other operand also matches.
					if !hasMatchingOppositeOperand(p1, p2, op1, op2, c1.StartByte < op1.StartByte, m, r) {
						continue
					}
				}
			}
			if !m.Has(op1) && !m.HasDst(op2) {
				m.Add(op1, op2)
			}
			m.Add(p1, p2)
			Recover(p1, p2, m)
			continue
		}
	}
	sortMappingsByPreOrder(m)
}

// hasDirectHeaderMappedToOtherConstruct reports whether either construct has a
// direct non-body, non-glue child (such as a condition or header) already mapped
// to a different unmapped construct whose body encloses the other construct's body.
func hasDirectHeaderMappedToOtherConstruct(p1, body1, p2, body2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if p1 == nil || body1 == nil || p2 == nil || body2 == nil || m == nil {
		return false
	}
	return hasDirectionalHeaderConflict(p1, body1, p2, body2, m.Src(), m.Dst(), r) ||
		hasDirectionalHeaderConflict(p2, body2, p1, body1, m.Dst(), m.Src(), r)
}

func hasDirectionalHeaderConflict(
	fromP, fromBody, toP, toBody *treesitter.ASTNode,
	fromToMap, toMapped map[*treesitter.ASTNode]*treesitter.ASTNode,
	r *rules.Rules,
) bool {
	for _, ch := range fromP.Children {
		if ch == fromBody || isGlueToken(ch, r) {
			continue
		}
		mapped := fromToMap[ch]
		if mapped == nil {
			continue
		}
		other := getEffectiveParent(mapped, r)
		if other == nil || other == toP {
			continue
		}
		if _, used := toMapped[other]; used {
			continue
		}
		if TypesMatch(fromP.Type, other.Type, r) {
			if otherBody := findBodyBlock(other, r); otherBody != nil && otherBody.Contains(toBody) {
				return true
			}
		}
	}
	return false
}

// pairEnclosingExpressionStatements pairs single-child expression_statement
// wrappers around glue-recovered expressions (e.g., Rust if_expression) so
// Chawathe treats the statement as in-place rather than emitting a spurious Move.
func pairEnclosingExpressionStatements(p1, p2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	if p1 == nil || p2 == nil || m == nil || r == nil {
		return
	}
	ep1, ep2 := p1.Parent, p2.Parent
	if ep1 == nil || ep2 == nil || m.Has(ep1) || m.HasDst(ep2) {
		return
	}
	if !r.IsExpressionStatement(ep1.Type) || !r.IsExpressionStatement(ep2.Type) {
		return
	}
	if len(ep1.Children) != 1 || len(ep2.Children) != 1 {
		return
	}
	if !isSameScope(ep1, ep2, m, r) {
		return
	}
	m.Add(ep1, ep2)
}

// RevokeOrphanedGlue unmaps glue tokens (operators, punctuation, keywords)
// that matched across different containers, and drops moving containers that
// are held solely by glue. Glue can help anchor stationary constructs, but it
// shouldn't move on its own or drag an unmapped container into a new scope.
func RevokeOrphanedGlue(m *Mapping) {
	if m == nil {
		return
	}

	for _, p := range slices.Clone(m.Pairs) {
		src, dst := p.Src, p.Dst
		if src == nil || dst == nil || src.Parent == nil {
			continue
		}
		if !m.Has(src) || m.Src()[src] != dst {
			continue
		}
		r := rulesFor(src)
		if !isGlueToken(src, r) {
			continue
		}
		if dst.Parent != nil && m.Src()[src.Parent] == dst.Parent {
			srcParent := src.Parent
			dstParent := dst.Parent
			lineDist := int(srcParent.StartRow) - int(dstParent.StartRow)
			if lineDist < 0 {
				lineDist = -lineDist
			}

			isJump := (r != nil && r.IsJumpStatement(srcParent.Type)) || (r == nil && rules.IsJumpStatement(srcParent.Type))
			hasNonGlue := hasNonGlueChildren(srcParent, r) || hasNonGlueChildren(dstParent, r)
			hasPayload := hasAnyMatchedNonGlueChild(srcParent, dstParent, m, r)

			// If a container has code inside but none of its children matched, it's only
			// held by glue tokens like keywords. Don't let it drift across lines or scopes.
			if !isJump && hasNonGlue && !hasPayload && lineDist > 2 {
				revokeSubtreeMatchUnder(srcParent, dstParent, m)
				continue
			}
			isMoving := isMovingScope(srcParent, dstParent, m)
			if isMoving {
				if !isJump && hasNonGlue && !hasPayload {
					revokeSubtreeMatchUnder(srcParent, dstParent, m)
					continue
				}
				if isJump && !hasNonGlue {
					if srcParent.Parent == nil || m.Src()[srcParent.Parent] != dstParent.Parent {
						revokeSubtreeMatchUnder(srcParent, dstParent, m)
						continue
					}
				} else if !hasMatchedDirectNonGlueChild(srcParent, dstParent, m, r) {
					revokeSubtreeMatchUnder(srcParent, dstParent, m)
					continue
				}
			}
			continue
		}
		if isSiblingGlueBound(src, dst, m, r) {
			continue
		}
		m.Remove(src)
	}
	sortMappingsByPreOrder(m)
}

func isMovingScope(src, dst *treesitter.ASTNode, m *Mapping) bool {
	if src == nil || dst == nil || m == nil {
		return false
	}
	r := rulesFor(src)
	srcStmt := FindEnclosingStatement(src, r)
	dstStmt := FindEnclosingStatement(dst, r)
	// Changes staying inside the same matched statement haven't moved scope.
	if srcStmt != nil && dstStmt != nil && src != srcStmt && dst != dstStmt && m.Src()[srcStmt] == dstStmt {
		return false
	}
	if src.Parent != nil && (dst.Parent == nil || m.Src()[src.Parent] != dst.Parent) {
		return true
	}
	srcDecl := getEnclosingScopeDeclaration(src, r)
	dstDecl := getEnclosingScopeDeclaration(dst, r)
	if srcDecl != nil && (dstDecl == nil || m.Src()[srcDecl] != dstDecl) {
		return true
	}
	return false
}

func getEnclosingScopeDeclaration(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	r = cmp.Or(r, rulesFor(n))
	isContainer := func(t string) bool {
		if r != nil {
			return r.IsContainerDeclaration(t) || r.IsClosure(t)
		}
		return rules.IsContainerDeclaration(t) || rules.IsClosure(t)
	}
	isDecl := func(t string) bool {
		if r != nil {
			return !r.IsLocalVarDeclaration(t) && r.IsDeclaration(t)
		}
		return !rules.IsLocalVarDeclaration(t) && rules.IsDeclaration(t)
	}

	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if isContainer(curr.Type) {
			return curr
		}
	}
	// Fall back to general declarations if we're not inside a function or container.
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if isDecl(curr.Type) {
			return curr
		}
	}
	return nil
}

// hasMatchedDirectNonGlueChild reports whether srcParent and dstParent share
// enough non-glue code to treat the container as moved.
//
// A container qualifies if it shares a compound child (effective height >= 2),
// or is a standalone statement or sub-expression within a matched parent whose
// non-glue payload is either isomorphic or fully matched.
func hasMatchedDirectNonGlueChild(srcParent, dstParent *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if srcParent == nil || dstParent == nil || m == nil {
		return false
	}
	r = cmp.Or(r, rulesFor(srcParent), rulesFor(dstParent))
	isStmt := FindEnclosingStatement(srcParent, r) == srcParent && FindEnclosingStatement(dstParent, r) == dstParent
	parentMatched := isEnclosingContainerMatched(srcParent, dstParent, m, r)
	sameScope := isSameScopeDeclaration(srcParent, dstParent, m, r)
	if (isStmt || parentMatched || sameScope) && hasNonGlueChildren(srcParent, r) && Isomorphic(srcParent, dstParent) {
		return true
	}
	var nonGlueTotal, nonGlueMatched int
	for _, c := range srcParent.Children {
		if isGlueToken(c, r) {
			continue
		}
		nonGlueTotal++
		if dstC, ok := m.Src()[c]; ok && isDirectOrWrappedChild(dstC, dstParent, r) {
			if effectiveMatchedHeight(c, dstC, m, r) >= 2 {
				return true
			}
			nonGlueMatched++
		}
	}
	if !isStmt && !parentMatched && !sameScope {
		return false
	}
	var dstNonGlueTotal int
	for _, c := range dstParent.Children {
		if !isGlueToken(c, r) {
			dstNonGlueTotal++
		}
	}
	return nonGlueTotal > 0 && nonGlueMatched == nonGlueTotal && dstNonGlueTotal == nonGlueTotal
}

// isSameScopeDeclaration reports whether src and dst belong to the same enclosing mapped declaration.
func isSameScopeDeclaration(src, dst *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || m == nil {
		return false
	}
	srcDecl := getEnclosingScopeDeclaration(src, r)
	dstDecl := getEnclosingScopeDeclaration(dst, r)
	return srcDecl != nil && dstDecl != nil && m.Src()[srcDecl] == dstDecl
}

// isEnclosingContainerMatched reports whether src and dst have effective parents
// that map to each other, unwrapping single-child wrappers.
func isEnclosingContainerMatched(src, dst *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || m == nil {
		return false
	}
	p1 := getEffectiveParent(src, r)
	p2 := getEffectiveParent(dst, r)
	if p1 == nil || p2 == nil {
		return false
	}
	return m.Src()[p1] == p2
}

func isDirectOrWrappedChild(node, parent *treesitter.ASTNode, r *rules.Rules) bool {
	if node == nil || parent == nil || node.Parent == nil {
		return false
	}
	if node.Parent == parent {
		return true
	}
	p := node.Parent
	isWrap := (r != nil && r.IsWrapper(p.Type)) || (r == nil && rules.IsWrapper(p.Type))
	return isWrap && p.Parent == parent
}

func effectiveMatchedHeight(c, dstC *treesitter.ASTNode, m *Mapping, r *rules.Rules) int {
	if c == nil || dstC == nil || m == nil {
		return 0
	}
	isWrap := (r != nil && r.IsWrapper(c.Type)) || (r == nil && rules.IsWrapper(c.Type))
	if isWrap && len(c.Children) == 1 {
		inner := c.Children[0]
		if dstInner, ok := m.Src()[inner]; ok && dstInner.Parent == dstC {
			return effectiveMatchedHeight(inner, dstInner, m, r)
		}
		return 0
	}
	return Height(c)
}

func revokeSubtreeMatchUnder(srcNode, dstNode *treesitter.ASTNode, m *Mapping) {
	if srcNode == nil || dstNode == nil || m == nil {
		return
	}
	m.Remove(srcNode)
	for _, d := range srcNode.Descendants() {
		if dstD, ok := m.Src()[d]; ok && (dstD == dstNode || dstNode.Contains(dstD)) {
			m.Remove(d)
		}
	}
}

func isGlueToken(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || len(n.Children) > 0 || n.IsOpaque {
		return false
	}
	if (r != nil && r.IsType(n.Type)) || (r == nil && rules.IsType(n.Type)) {
		return false
	}
	if isOperatorGlue(n, r) {
		return true
	}
	if r != nil {
		return r.IsPunctuation(n.Type) || n.IsKeyword || r.IsKeyword(n.Type, n.Label)
	}
	return rules.IsPunctuation(n.Type) || n.IsKeyword || rules.IsKeyword(n.Type, n.Label)
}

func getEffectiveParent(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil || n.Parent == nil {
		return nil
	}
	p := n.Parent
	isWrap := (r != nil && r.IsWrapper(p.Type)) || (r == nil && rules.IsWrapper(p.Type))
	if isWrap && len(p.Children) == 1 && p.Parent != nil {
		return p.Parent
	}
	return p
}

func isSameScope(src, dst *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || m == nil {
		return false
	}
	srcStmt := FindEnclosingStatement(src, r)
	dstStmt := FindEnclosingStatement(dst, r)
	if srcStmt != nil && dstStmt != nil && m.Src()[srcStmt] == dstStmt {
		return true
	}
	srcDecl := getEnclosingScopeDeclaration(src, r)
	dstDecl := getEnclosingScopeDeclaration(dst, r)
	if srcDecl != nil && dstDecl != nil {
		return m.Src()[srcDecl] == dstDecl
	}
	return srcDecl == nil && dstDecl == nil
}

func isOperatorSymbol(s string) bool {
	if s == "" || s == ":" {
		return false
	}
	for _, ch := range s {
		switch ch {
		case '=', '+', '-', '*', '/', '%', '&', '|', '^', '<', '>', '!', '~', '?', ':', '@':
		default:
			return false
		}
	}
	return true
}

func isOperatorGlue(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || len(n.Children) > 0 || n.IsOpaque {
		return false
	}
	if (r != nil && r.IsType(n.Type)) || (r == nil && rules.IsType(n.Type)) {
		return false
	}
	if rules.IsDelimiter(n.Type, n.Label) {
		return false
	}
	if rules.IsOperatorLiteral(n.Type) {
		return true
	}
	return isOperatorSymbol(n.Label) || isOperatorSymbol(n.Type)
}

func findOperatorGlue(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if isOperatorGlue(c, r) {
			return c
		}
	}
	return nil
}

func pairKeywordGlue(p1, p2 *treesitter.ASTNode, m *Mapping, r *rules.Rules) {
	kw1 := findKeywordGlue(p1, r)
	kw2 := findKeywordGlue(p2, r)
	if kw1 != nil && kw2 != nil && kw1.Label == kw2.Label && !m.Has(kw1) && !m.HasDst(kw2) {
		m.Add(kw1, kw2)
	}
}

func findKeywordGlue(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if len(c.Children) == 0 && !c.IsOpaque && (c.IsKeyword || (r != nil && r.IsKeyword(c.Type, c.Label)) || (r == nil && rules.IsKeyword(c.Type, c.Label))) {
			return c
		}
	}
	return nil
}

func isUserVariable(leaf *treesitter.ASTNode, r *rules.Rules) bool {
	if leaf == nil || leaf.IsKeyword {
		return false
	}
	isID := (r != nil && r.IsIdentifier(leaf.Type)) || (r == nil && rules.IsIdentifier(leaf.Type))
	if !isID {
		return false
	}
	isSentinel := (r != nil && r.IsSentinel(leaf.Label)) || (r == nil && rules.IsSentinel(leaf.Label))
	return !isSentinel
}

func isBoilerplateCondition(c *treesitter.ASTNode, r *rules.Rules) bool {
	if c == nil || c.Size() <= 1 {
		return true
	}
	leaves := c.Leaves()
	if len(leaves) == 0 {
		return true
	}
	userVars := make(map[string]struct{})
	semanticTokens := 0
	for _, leaf := range leaves {
		isPunct := (r != nil && r.IsPunctuation(leaf.Type)) || (r == nil && rules.IsPunctuation(leaf.Type))
		if isPunct || rules.IsDelimiter(leaf.Type, leaf.Label) {
			continue
		}
		semanticTokens++
		if isUserVariable(leaf, r) {
			userVars[leaf.Label] = struct{}{}
		}
	}
	return semanticTokens <= 3 && len(userVars) <= 1
}

// hasAnyMatchedNonGlueChild reports whether srcParent and dstParent share at least one
// matched non-glue child, including single-child wrappers and nested path qualifiers.
func hasAnyMatchedNonGlueChild(srcParent, dstParent *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if srcParent == nil || dstParent == nil || m == nil {
		return false
	}
	for _, c := range srcParent.Children {
		if isGlueToken(c, r) {
			continue
		}
		if dstC, ok := m.Src()[c]; ok && dstC.Parent == dstParent {
			return true
		}
		isWrap := (r != nil && r.IsWrapper(c.Type)) || (r == nil && rules.IsWrapper(c.Type))
		if isWrap && len(c.Children) == 1 {
			inner := c.Children[0]
			if dstInner, ok := m.Src()[inner]; ok {
				if dstInner.Parent == dstParent || (dstInner.Parent != nil && dstInner.Parent.Parent == dstParent) {
					return true
				}
			}
		}
	}
	return hasNestedMatchedChild(srcParent, dstParent, m.Src(), r) ||
		hasNestedMatchedChild(dstParent, srcParent, m.Dst(), r)
}

// hasNestedMatchedChild checks whether a declaration or import has a nested, non-glue
// child (such as a shared path prefix) that maps into targetParent. This keeps modified
// imports like `use a::b::c;` -> `use a::b;` matched across line drift.
func hasNestedMatchedChild(parent, targetParent *treesitter.ASTNode, mapping map[*treesitter.ASTNode]*treesitter.ASTNode, r *rules.Rules) bool {
	if parent == nil || targetParent == nil || mapping == nil {
		return false
	}
	isDeclOrImport := (r != nil && (r.IsImport(parent.Type) || r.IsDeclaration(parent.Type))) ||
		(r == nil && (rules.IsImport(parent.Type) || rules.IsDeclaration(parent.Type)))
	if !isDeclOrImport {
		return false
	}
	for _, c := range parent.Children {
		isBlock := (r != nil && r.IsBlock(c.Type)) || (r == nil && rules.IsBlock(c.Type))
		if isGlueToken(c, r) || isBlock {
			continue
		}
		for _, d := range c.Descendants() {
			isDescBlock := (r != nil && r.IsBlock(d.Type)) || (r == nil && rules.IsBlock(d.Type))
			isDescStmt := (r != nil && r.IsStatement(d.Type)) || (r == nil && rules.IsStatement(d.Type))
			if isGlueToken(d, r) || isDescBlock || isDescStmt {
				continue
			}
			if targetD, ok := mapping[d]; ok && !isGlueToken(targetD, r) {
				if targetD.Parent == targetParent || (targetD.Parent != nil && targetD.Parent.Parent == targetParent) {
					return true
				}
			}
		}
	}
	return false
}

// hasNonGlueChildren reports whether n has any child that is not a glue token.
func hasNonGlueChildren(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	return slices.ContainsFunc(n.Children, func(c *treesitter.ASTNode) bool {
		return !isGlueToken(c, r)
	})
}

// isSiblingGlueBound keeps a glue token mapped across different parent
// containers when its immediately adjacent non-glue sibling in both trees is mapped.
func isSiblingGlueBound(src, dst *treesitter.ASTNode, m *Mapping, r *rules.Rules) bool {
	if src == nil || dst == nil || src.Parent == nil || dst.Parent == nil || m == nil {
		return false
	}
	srcIdx := src.ChildIndex()
	dstIdx := dst.ChildIndex()
	if srcIdx+1 < len(src.Parent.Children) && dstIdx+1 < len(dst.Parent.Children) {
		nextSrc := src.Parent.Children[srcIdx+1]
		nextDst := dst.Parent.Children[dstIdx+1]
		if !isGlueToken(nextSrc, r) && m.Src()[nextSrc] == nextDst {
			return true
		}
	}
	if srcIdx > 0 && dstIdx > 0 {
		prevSrc := src.Parent.Children[srcIdx-1]
		prevDst := dst.Parent.Children[dstIdx-1]
		if !isGlueToken(prevSrc, r) && m.Src()[prevSrc] == prevDst {
			return true
		}
	}
	return false
}

// hasMatchingOppositeOperand checks whether an operator container has mapped
// descendants on the opposite side of the operator from c1.
func hasMatchingOppositeOperand(p1, p2, op1, op2 *treesitter.ASTNode, c1Left bool, m *Mapping, r *rules.Rules) bool {
	if p1 == nil || p2 == nil || op1 == nil || op2 == nil || m == nil {
		return false
	}
	for _, ch1 := range p1.Children {
		if ch1 == op1 || isGlueToken(ch1, r) {
			continue
		}
		if (ch1.StartByte < op1.StartByte) == c1Left {
			continue // same side as c1
		}
		// ch1 is on the opposite side of op1
		if d2 := m.Src()[ch1]; d2 != nil && p2.Contains(d2) && (d2.StartByte < op2.StartByte) != c1Left {
			return true
		}
		for _, desc1 := range ch1.Descendants() {
			if d2 := m.Src()[desc1]; d2 != nil && p2.Contains(d2) && (d2.StartByte < op2.StartByte) != c1Left {
				return true
			}
		}
	}
	return false
}

func isDeclarationLike(nodeType string, r *rules.Rules) bool {
	return matchRule(r, nodeType, (*rules.Rules).IsDeclaration, rules.IsDeclaration) ||
		matchRule(r, nodeType, (*rules.Rules).IsLocalVarDeclaration, rules.IsLocalVarDeclaration) ||
		matchRule(r, nodeType, (*rules.Rules).IsImport, rules.IsImport)
}

func isDeclarationOrWrapped(n *treesitter.ASTNode, r *rules.Rules) bool {
	return n != nil && (isDeclarationLike(n.Type, r) || unwrapSingleDeclaration(n, r) != nil || isReExportStatement(n, r))
}
