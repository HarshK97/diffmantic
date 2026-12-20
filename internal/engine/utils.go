package engine

import (
	"cmp"
	"slices"
	"strings"

	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// Height returns the height of a subtree rooted at n.
// A leaf has height 1.
func Height(n *treesitter.ASTNode) int {
	if n == nil {
		return 0
	}
	if len(n.Children) == 0 {
		return 1
	}
	maxH := 0
	for _, c := range n.Children {
		maxH = max(maxH, Height(c))
	}
	return maxH + 1
}

// TypesMatch checks if t1 and t2 are the same type, falling back to the
// language's equivalent_types rules when they're not.
func TypesMatch(t1, t2 string, r *rules.Rules) bool {
	if t1 == t2 {
		return true
	}
	if r != nil {
		return r.AreTypesEquivalent(t1, t2)
	}
	return false
}

func rulesFor(root *treesitter.ASTNode) *rules.Rules {
	if root == nil {
		return nil
	}
	lang := root.GetLanguage()
	if lang == "" {
		return nil
	}
	return rules.Get(lang)
}

// PairRole identifies whether a node acts as a key or a value inside a key-value pair.
type PairRole int

const (
	PairRoleNone PairRole = iota
	PairRoleKey
	PairRoleValue
)

// NodePairRole checks if n sits on the key or value side of a pair.
func NodePairRole(n *treesitter.ASTNode) PairRole {
	if n == nil {
		return PairRoleNone
	}
	r := rulesFor(n)
	if r == nil || len(r.Pairs) == 0 {
		return PairRoleNone
	}

	for curr := n; curr != nil && curr.Parent != nil; curr = curr.Parent {
		p := curr.Parent
		if slices.Contains(r.Pairs, p.Type) {
			switch curr.FieldName() {
			case "key", "name", "field":
				return PairRoleKey
			case "value":
				return PairRoleValue
			}
			idx := curr.ChildIndex()
			if idx == 0 {
				return PairRoleKey
			}
			if idx > 0 {
				return PairRoleValue
			}
			return PairRoleNone
		}
		if !curr.IsScaffolding() && curr != n {
			break
		}
	}
	return PairRoleNone
}

// Unquote strips surrounding quotes from s if the start and end match.
func Unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '`' && s[len(s)-1] == '`') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// CompatiblePairRoles reports whether n1 and n2 can match without crossing key/value boundaries.
func CompatiblePairRoles(n1, n2 *treesitter.ASTNode) bool {
	r1 := NodePairRole(n1)
	r2 := NodePairRole(n2)
	return r1 == PairRoleNone || r2 == PairRoleNone || r1 == r2
}

func areAncestorsMatched(anc1, anc2 *treesitter.ASTNode, m *Mapping) bool {
	return (anc1 == nil && anc2 == nil) || (anc1 != nil && anc2 != nil && m.Src()[anc1] == anc2)
}

// getTagName extracts the tag name (like "div" or "span") from markup elements and tags.
func getTagName(n *treesitter.ASTNode) string {
	if n == nil {
		return ""
	}
	r := rulesFor(n)
	if r == nil || !r.IsTag(n.Type) {
		return ""
	}
	for _, ch := range n.Children {
		if r.IsIdentifier(ch.Type) || r.IsExpression(ch.Type) {
			return identifierText(ch)
		}
		if r.IsTag(ch.Type) {
			if name := getTagName(ch); name != "" {
				return name
			}
		}
	}
	return ""
}

// getKeyLabel extracts the field or property identifier name from a pair, call, or shorthand property node.
func getKeyLabel(n *treesitter.ASTNode) string {
	if n == nil {
		return ""
	}
	r := rulesFor(n)
	if len(n.Children) == 0 {
		if r != nil && r.IsPair(n.Type) && n.Label != "" {
			return n.Label
		}
		return ""
	}
	if tag := getTagName(n); tag != "" {
		return tag
	}
	for _, child := range n.Children {
		fld := child.FieldName()
		if fld != "" && r != nil && r.IsPairKeyField(fld) {
			for _, desc := range child.PreOrder() {
				if desc.Label != "" && !r.IsPunctuation(desc.Label) && !r.IsIgnored(desc.Type, desc.Label) {
					return desc.Label
				}
			}
		}
	}
	isCall := (r != nil && r.IsCall(n.Type)) || (r == nil && rules.IsCall(n.Type))
	if isCall {
		for _, ch := range n.Children {
			isID := (r != nil && r.IsIdentifier(ch.Type)) || (r == nil && rules.IsIdentifier(ch.Type))
			if isID {
				return ch.Label
			}
		}
	}
	k := n.Children[0]
	if k.Label != "" && (r == nil || (!r.IsPunctuation(k.Label) && !r.IsIgnored(k.Type, k.Label))) {
		return k.Label
	}
	for _, desc := range k.Descendants() {
		if desc.Label != "" && (r == nil || (!r.IsPunctuation(desc.Label) && !r.IsIgnored(desc.Type, desc.Label))) {
			return desc.Label
		}
	}
	return ""
}

func isPositionalDelimitedPair(n *treesitter.ASTNode, r *rules.Rules) bool {
	return n != nil && r != nil && len(n.Children) == 1 && r.IsDelimitedContainer(n.Children[0].Type)
}

func commonMappedDescendants(t1, t2 *treesitter.ASTNode, m map[*treesitter.ASTNode]*treesitter.ASTNode) (common, lenS1, lenS2 int) {
	lenS2 = max(0, t2.Size()-1)
	if lenS2 == 0 {
		return 0, max(0, t1.Size()-1), 0
	}
	var s1 []*treesitter.ASTNode
	if t1 != nil && t1.Index != nil && t1.PreSize > 0 {
		s1 = t1.Index.Nodes[t1.ID+1 : t1.ID+t1.PreSize]
	} else {
		s1 = t1.Descendants()
	}
	for _, d := range s1 {
		if mapped, ok := m[d]; ok && t2.Contains(mapped) {
			common++
		}
	}
	return common, len(s1), lenS2
}

// Dice computes the Dice similarity coefficient between two subtrees
// given the current mapping set m (maps T1 nodes -> T2 nodes).
//
// dice(t1, t2, m) = 2 × |{t ∈ s(t1) | (t, t2') ∈ m for some t2'}| / (|s(t1)| + |s(t2)|)
func Dice(t1, t2 *treesitter.ASTNode, m map[*treesitter.ASTNode]*treesitter.ASTNode) float64 {
	common, lenS1, lenS2 := commonMappedDescendants(t1, t2, m)
	denom := float64(lenS1 + lenS2)
	if denom == 0 {
		return 0
	}
	return 2.0 * float64(common) / denom
}

// ChawatheSimilarity computes the Chawathe similarity coefficient between two subtrees
// given the current mapping set m (maps T1 nodes -> T2 nodes).
//
// chawathe(t1, t2, m) = |{t ∈ s(t1) | (t, t2') ∈ m for some t2'}| / max(|s(t1)|, |s(t2)|)
func ChawatheSimilarity(t1, t2 *treesitter.ASTNode, m map[*treesitter.ASTNode]*treesitter.ASTNode) float64 {
	common, lenS1, lenS2 := commonMappedDescendants(t1, t2, m)
	maxDesc := max(lenS1, lenS2)
	if maxDesc == 0 {
		return 0
	}
	return float64(common) / float64(maxDesc)
}

// Isomorphic returns true if both subtrees match in type, label, and structure.
func Isomorphic(a, b *treesitter.ASTNode) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Hash == 0 {
		a.ComputeHashes()
	}
	if b.Hash == 0 {
		b.ComputeHashes()
	}
	return a.Hash == b.Hash
}

// StructureIsomorphic returns true if both subtrees match in shape and node types, ignoring leaf labels.
func StructureIsomorphic(a, b *treesitter.ASTNode) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.IsOpaque || b.IsOpaque {
		return a.IsOpaque && b.IsOpaque && a.Type == b.Type && a.Label == b.Label
	}
	ra := rulesFor(a)
	rb := rulesFor(b)
	aComment := (ra != nil && ra.IsComment(a.Type)) || (ra == nil && rules.IsComment(a.Type))
	bComment := (rb != nil && rb.IsComment(b.Type)) || (rb == nil && rules.IsComment(b.Type))
	if aComment || bComment {
		if a.Type != b.Type {
			return false
		}
		return CommentSimilarity(a.Label, b.Label) >= 0.4
	}
	if a.StructureHash == 0 {
		a.ComputeHashes()
	}
	if b.StructureHash == 0 {
		b.ComputeHashes()
	}
	return a.StructureHash == b.StructureHash
}

// NearestMatchedAncestor finds the closest ancestor of n that is present in the mapping.
// If isDst is true, it checks m.HasDst; otherwise it checks m.Has.
func NearestMatchedAncestor(n *treesitter.ASTNode, m *Mapping, isDst bool) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	curr := n.Parent
	for curr != nil {
		if isDst {
			if m.HasDst(curr) {
				return curr
			}
		} else {
			if m.Has(curr) {
				return curr
			}
		}
		curr = curr.Parent
	}
	return nil
}

// SharedMatchedAncestor finds the nearest pair of ancestors (a1, a2) of t1 and t2
// such that a1 in T1 is mapped to a2 in T2.
func SharedMatchedAncestor(t1, t2 *treesitter.ASTNode, m *Mapping) (*treesitter.ASTNode, *treesitter.ASTNode) {
	if t1 == nil || t2 == nil || m == nil {
		return nil, nil
	}
	dstToSrc := make(map[*treesitter.ASTNode]*treesitter.ASTNode)
	for curr1 := t1.Parent; curr1 != nil; curr1 = curr1.Parent {
		if target, ok := m.Src()[curr1]; ok {
			dstToSrc[target] = curr1
		}
	}
	if len(dstToSrc) == 0 {
		return nil, nil
	}

	for curr2 := t2.Parent; curr2 != nil; curr2 = curr2.Parent {
		if a1, ok := dstToSrc[curr2]; ok {
			return a1, curr2
		}
	}
	return nil, nil
}

// hasClosureChild reports whether n contains any closure descendant.
func hasClosureChild(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	isClosure := func(typ string) bool {
		if r != nil {
			return r.IsClosure(typ)
		}
		return rules.IsClosure(typ)
	}
	if n.Index != nil && n.PreSize > 1 {
		return slices.ContainsFunc(n.Index.Nodes[n.ID+1:n.ID+n.PreSize], func(d *treesitter.ASTNode) bool {
			return isClosure(d.Type)
		})
	}
	return slices.ContainsFunc(n.Descendants(), func(d *treesitter.ASTNode) bool {
		return isClosure(d.Type)
	})
}

// getClosureDeclarationName extracts the variable name assigning a closure (e.g. alignWindow := func(...)).
func getClosureDeclarationName(n *treesitter.ASTNode, r *rules.Rules) string {
	if n == nil {
		return ""
	}
	if r == nil {
		r = rulesFor(n)
	}
	isAssignOrDecl := (r != nil && (r.IsAssignment(n.Type) || r.IsLocalVarDeclaration(n.Type) || r.IsDeclarator(n.Type))) ||
		(r == nil && (rules.IsAssignment(n.Type) || rules.IsLocalVarDeclaration(n.Type) || rules.IsDeclarator(n.Type)))
	if !isAssignOrDecl || !hasClosureChild(n, r) {
		return ""
	}
	isAssignOp := func(child *treesitter.ASTNode) bool {
		if r != nil {
			return r.IsAssignment(child.Type) || r.IsOperatorLiteral(child.Type)
		}
		return rules.IsAssignment(child.Type) || rules.IsOperatorLiteral(child.Type)
	}
	isID := func(child *treesitter.ASTNode) bool {
		if r != nil {
			return r.IsIdentifier(child.Type)
		}
		return rules.IsIdentifier(child.Type)
	}
	isBlock := func(child *treesitter.ASTNode) bool {
		if r != nil {
			return r.IsBlock(child.Type)
		}
		return rules.IsBlock(child.Type)
	}
	for _, child := range n.Children {
		if isAssignOp(child) {
			break
		}
		if isBlock(child) {
			continue
		}
		for _, desc := range child.PreOrder() {
			if isID(desc) {
				if txt := identifierText(desc); txt != "" {
					return txt
				}
			}
		}
	}
	return ""
}

// GetEnclosingDeclaration traverses up from n to find the nearest ancestor registered
// in rules.Declarations or rules.LocalVarDeclarations.
func GetEnclosingDeclaration(n *treesitter.ASTNode) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	lang := n.GetLanguage()
	r := rules.Get(lang)
	if r == nil || len(r.Declarations) == 0 {
		return nil
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if r.IsDeclaration(curr.Type) || r.IsLocalVarDeclaration(curr.Type) {
			return curr
		}
	}
	return nil
}

func isIdentifier(r *rules.Rules, typ string) bool {
	if r != nil {
		return r.IsIdentifier(typ)
	}
	return rules.IsIdentifier(typ)
}

func isContainerDeclaration(r *rules.Rules, typ string) bool {
	if r != nil {
		return r.IsContainerDeclaration(typ)
	}
	return rules.IsContainerDeclaration(typ)
}

func collectAncestorLabels(t *treesitter.ASTNode) map[string]bool {
	r := rulesFor(t)
	labels := make(map[string]bool, 8)
	curr := t.Parent
	for curr != nil {
		if name := getDeclarationName(curr); name != "" {
			labels[name] = true
		}
		if key := getKeyLabel(curr); key != "" {
			labels[key] = true
		}
		for _, child := range curr.Children {
			if child.Label != "" && isIdentifier(r, child.Type) {
				labels[child.Label] = true
			}
			if child.IsScaffolding() {
				for _, sub := range child.Children {
					if sub.Label != "" && isIdentifier(r, sub.Type) {
						labels[sub.Label] = true
					}
					if key := getKeyLabel(sub); key != "" {
						labels[key] = true
					}
				}
			}
		}
		if isContainerDeclaration(r, curr.Type) {
			break
		}
		curr = curr.Parent
	}
	return labels
}

func ancestorNameSimilarityFromMaps(labels1, labels2 map[string]bool) int {
	overlap := 0
	for l := range labels2 {
		if labels1[l] {
			overlap++
		}
	}
	return overlap
}

// AncestorNameSimilarity counts matching ancestor identifiers to break ties
// in top-down matching. Stops at the nearest container declaration so file-level
// globals don't leak into local scope comparisons.
func AncestorNameSimilarity(t1, t2 *treesitter.ASTNode) int {
	if t1 == nil || t2 == nil {
		return 0
	}
	return ancestorNameSimilarityFromMaps(collectAncestorLabels(t1), collectAncestorLabels(t2))
}

// CommentSimilarity returns the bigram Dice coefficient for two cleaned comment strings.
func CommentSimilarity(s1, s2 string) float64 {
	s1 = cleanComment(s1)
	s2 = cleanComment(s2)
	if s1 == "" && s2 == "" {
		return 1.0
	}
	if s1 == "" || s2 == "" {
		return 0.0
	}
	if s1 == s2 {
		return 1.0
	}

	b1 := makeBigrams(s1)
	b2 := makeBigrams(s2)
	if len(b1) == 0 || len(b2) == 0 {
		return 0.0
	}

	intersection := 0
	counts := make(map[string]int, len(b1))
	for _, bg := range b1 {
		counts[bg]++
	}
	for _, bg := range b2 {
		if counts[bg] > 0 {
			intersection++
			counts[bg]--
		}
	}

	return 2.0 * float64(intersection) / float64(len(b1)+len(b2))
}

func cleanComment(label string) string {
	return strings.Trim(strings.ToLower(label), "/#* \t\r\n")
}

func makeBigrams(s string) []string {
	var runes []rune
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			runes = append(runes, r)
		}
	}
	if len(runes) < 2 {
		return nil
	}
	bigrams := make([]string, len(runes)-1)
	for i := range len(runes) - 1 {
		bigrams[i] = string(runes[i : i+2])
	}
	return bigrams
}

func hasWordChar(s string) bool {
	for i := 0; i < len(s); i++ {
		if treesitter.IsWordChar(s[i]) {
			return true
		}
	}
	return false
}

// isQuotedLiteral keeps punctuation-only string literals like "" or ":" from
// getting dropped by word-character filters.
func isQuotedLiteral(s string) bool {
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		return first == last && (first == '"' || first == '\'' || first == '`')
	}
	return false
}

func leafSimilarityFromMaps(l1, l2 map[string]int) float64 {
	intersection, total1, total2 := 0, 0, 0
	for label, count1 := range l1 {
		if !hasWordChar(label) && !isQuotedLiteral(label) {
			continue
		}
		total1 += count1
		if count2, ok := l2[label]; ok {
			intersection += min(count1, count2)
		}
	}
	for label, count2 := range l2 {
		if hasWordChar(label) || isQuotedLiteral(label) {
			total2 += count2
		}
	}
	if total1+total2 == 0 {
		return 0.0
	}
	return 2.0 * float64(intersection) / float64(total1+total2)
}

// LeafSimilarity returns the Dice coefficient of non-trivial leaf labels between subtrees a and b.
func LeafSimilarity(a, b *treesitter.ASTNode) float64 {
	if a == nil || b == nil {
		return 0.0
	}
	return leafSimilarityFromMaps(a.LeafLabels(), b.LeafLabels())
}

// HasLongLeafToken reports whether a subtree contains any non-trivial leaf label with length > 3.
func HasLongLeafToken(n *treesitter.ASTNode) bool {
	if n == nil {
		return false
	}
	for label := range n.LeafLabels() {
		if len(label) > 3 && hasWordChar(label) {
			return true
		}
	}
	return false
}

// FindEnclosingScope climbs the parent hierarchy to find the nearest enclosing block, declaration, or wrapper.
func FindEnclosingScope(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r == nil && n.GetLanguage() != "" {
		r = rules.Get(n.GetLanguage())
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		isScope := (r != nil && (r.IsBlock(curr.Type) || r.IsDeclaration(curr.Type) || r.IsWrapper(curr.Type))) ||
			(r == nil && (rules.IsBlock(curr.Type) || rules.IsDeclaration(curr.Type) || rules.IsWrapper(curr.Type))) ||
			curr.Parent == nil
		if isScope {
			return curr
		}
	}
	return nil
}

// IsScopePreserved reports whether n1 and n2 reside within corresponding (mapped) enclosing scopes.
func IsScopePreserved(ms *Mapping, n1, n2 *treesitter.ASTNode, r1, r2 *rules.Rules) bool {
	if ms == nil || n1 == nil || n2 == nil {
		return false
	}
	s1 := FindEnclosingScope(n1, r1)
	s2 := FindEnclosingScope(n2, r2)
	if s1 == nil && s2 == nil {
		return true
	}
	if s1 == nil || s2 == nil {
		return false
	}
	return ms.Get(s1) == s2
}

// FindEnclosingStatement walks up from n to find the statement sitting
// directly under a block or root container.
func FindEnclosingStatement(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	r = cmp.Or(r, rules.Get(n.GetLanguage()))
	for curr := n; curr != nil && curr.Parent != nil; curr = curr.Parent {
		if isStatementBlock(curr.Parent, r) {
			isPunct := (r != nil && r.IsPunctuation(curr.Type)) || (r == nil && rules.IsPunctuation(curr.Type))
			if !isPunct {
				return curr
			}
		}
	}
	return n
}

// FindImmediateStatement returns the nearest enclosing statement or branch.
// Unlike FindEnclosingStatement, it stops at chained else-if branches or
// case clauses instead of climbing all the way to the enclosing block.
func FindImmediateStatement(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	r = cmp.Or(r, rules.Get(n.GetLanguage()))
	for curr := n; curr != nil; curr = curr.Parent {
		if isStatementOrBranch(curr, r) {
			return curr
		}
	}
	return n
}

// unwrapAssignmentStatement returns the assignment node for a standalone assignment
// or an expression statement wrapping one. Returns nil for an assignment directly
// inside an expression statement so pairing happens at the statement level instead.
func unwrapAssignmentStatement(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r == nil {
		r = rulesFor(n)
	}
	isAssign := func(t string) bool {
		return (r != nil && r.IsAssignment(t)) || (r == nil && rules.IsAssignment(t))
	}
	isExprStmt := func(t string) bool {
		return (r != nil && r.IsExpressionStatement(t)) || (r == nil && rules.IsExpressionStatement(t))
	}
	if isAssign(n.Type) {
		if n.Parent != nil && isExprStmt(n.Parent.Type) {
			return nil
		}
		return n
	}
	if !isExprStmt(n.Type) {
		return nil
	}
	var single *treesitter.ASTNode
	for _, c := range n.Children {
		isPunct := (r != nil && r.IsPunctuation(c.Type)) || (r == nil && rules.IsPunctuation(c.Type))
		if isPunct {
			continue
		}
		if single != nil {
			return nil
		}
		single = c
	}
	if single != nil && isAssign(single.Type) {
		return single
	}
	return nil
}

// singleVarDeclarator returns the sole declarator of a local variable declaration,
// or n itself if the grammar has no declarator wrapper. Returns nil for non-declarations
// or multi-variable declarations.
func singleVarDeclarator(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r == nil {
		r = rulesFor(n)
	}
	isLocalVar := (r != nil && r.IsLocalVarDeclaration(n.Type)) || (r == nil && rules.IsLocalVarDeclaration(n.Type))
	if !isLocalVar {
		return nil
	}
	var decl *treesitter.ASTNode
	for _, c := range n.Children {
		isDecl := (r != nil && r.IsDeclarator(c.Type)) || (r == nil && rules.IsDeclarator(c.Type))
		if isDecl {
			if decl != nil {
				return nil
			}
			decl = c
		}
	}
	if decl != nil {
		return decl
	}
	return n
}

// isAssignToLocalVarPair reports whether (a, b) pairs an assignment statement
// with a single-declarator local variable declaration in either direction.
// Skips field, member, and index assignments (e.g. obj.x = ...) since they mutate
// a container instead of binding a local.
func isAssignToLocalVarPair(a, b *treesitter.ASTNode, r *rules.Rules) bool {
	if a == nil || b == nil {
		return false
	}
	if r == nil {
		if r = rulesFor(a); r == nil {
			r = rulesFor(b)
		}
	}
	check := func(assignStmt, declStmt *treesitter.ASTNode) bool {
		assign := unwrapAssignmentStatement(assignStmt, r)
		if assign == nil || singleVarDeclarator(declStmt, r) == nil {
			return false
		}
		opIdx := slices.IndexFunc(assign.Children, func(c *treesitter.ASTNode) bool {
			return isOperatorGlue(c, r) && (c.Label == "=" || c.Label == ":=")
		})
		if opIdx <= 0 {
			return false
		}
		for _, lhs := range assign.Children[:opIdx] {
			for _, desc := range lhs.PreOrder() {
				isMember := (r != nil && (r.IsSelector(desc.Type) || r.IsIndexed(desc.Type))) ||
					(r == nil && (rules.IsSelector(desc.Type) || rules.IsIndexed(desc.Type)))
				if isMember {
					return false
				}
			}
		}
		return true
	}
	return check(a, b) || check(b, a)
}

// isStatementOrBranch reports whether n acts as a statement boundary or branch in the language CST.
// Attributes and decorators are treated as statements so FindImmediateStatement stops at the
// attribute rather than climbing into enclosing declarations.
func isStatementOrBranch(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil {
		return false
	}
	isStmt := (r != nil && (r.IsStatement(n.Type) || r.IsDeclaration(n.Type) || r.IsCaseClause(n.Type) || r.IsAttribute(n.Type))) ||
		(r == nil && (rules.IsStatement(n.Type) || rules.IsDeclaration(n.Type) || rules.IsCaseClause(n.Type) || rules.IsAttribute(n.Type)))
	if isStmt {
		return true
	}
	isBlock := func(t string) bool {
		return (r != nil && r.IsBlock(t)) || (r == nil && rules.IsBlock(t))
	}
	isCase := func(t string) bool {
		return (r != nil && r.IsCaseClause(t)) || (r == nil && rules.IsCaseClause(t))
	}
	if n.Parent != nil && !isBlock(n.Type) {
		if isBlock(n.Parent.Type) {
			return true
		}
		if isCase(n.Parent.Type) && isCaseClauseBody(n, r) {
			return true
		}
	}
	return false
}

// isCaseClauseBody reports whether n is an expression or statement acting as the body of an enclosing case clause.
func isCaseClauseBody(n *treesitter.ASTNode, r *rules.Rules) bool {
	if n == nil || n.Parent == nil {
		return false
	}
	isPunct := !n.IsOpaque && (n.IsKeyword ||
		(r != nil && (r.IsPunctuation(n.Type) || r.IsOperatorLiteral(n.Type) || r.IsKeyword(n.Type, n.Label))) ||
		(r == nil && (rules.IsPunctuation(n.Type) || rules.IsOperatorLiteral(n.Type) || rules.IsKeyword(n.Type, n.Label))))
	if isPunct {
		return false
	}
	idx := slices.Index(n.Parent.Children, n)
	if idx < 0 {
		return false
	}
	if idx == len(n.Parent.Children)-1 {
		return true
	}
	isSep := func(c *treesitter.ASTNode) bool {
		if r != nil {
			return r.IsTrailingSeparator(c.Type)
		}
		return rules.IsTrailingSeparator(c.Type)
	}
	return slices.ContainsFunc(n.Parent.Children[:idx], isSep)
}

// findActualEnclosingStatement walks strictly up from n's parent to find an
// enclosing statement or branch, returning nil if n has no enclosing statement.
func findActualEnclosingStatement(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	r = cmp.Or(r, rules.Get(n.GetLanguage()))
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		if isStatementOrBranch(curr, r) {
			return curr
		}
	}
	return nil
}

// Treat case clauses as statement blocks because they hold statements directly without curly braces.
func isStatementBlock(p *treesitter.ASTNode, r *rules.Rules) bool {
	if p == nil {
		return false
	}
	if p.Parent == nil {
		return true
	}
	if r != nil {
		return r.IsBlock(p.Type) || r.IsCaseClause(p.Type)
	}
	return rules.IsBlock(p.Type) || rules.IsCaseClause(p.Type)
}

// getOperatorNode finds the operator or punctuation child in n. If grammar
// rules don't identify one and n has 3 children, it assumes a standard
// (left, op, right) infix layout and returns the middle child.
func getOperatorNode(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if (r != nil && (r.IsOperatorLiteral(c.Type) || r.IsPunctuation(c.Type))) ||
			(r == nil && (rules.IsOperatorLiteral(c.Type) || rules.IsPunctuation(c.Type))) {
			return c
		}
	}
	if len(n.Children) == 3 {
		return n.Children[1]
	}
	return nil
}

// findBodyBlock returns the first executable block child of n.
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
	return nil
}

// FindEnclosingHeaderConstruct returns the enclosing control-flow construct (like
// an if or for statement) if n is in its header rather than its body block.
func FindEnclosingHeaderConstruct(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r == nil {
		r = rulesFor(n)
	}
	for curr := n; curr.Parent != nil; curr = curr.Parent {
		if curr.FieldName() == "alternative" || findBodyBlock(curr, r) != nil {
			return nil
		}
		p := curr.Parent
		if (r != nil && r.IsBlock(p.Type)) || (r == nil && rules.IsBlock(p.Type)) {
			return nil
		}
		if (r != nil && r.IsDeclaration(p.Type)) || (r == nil && rules.IsDeclaration(p.Type)) {
			return nil
		}
		body := findBodyBlock(p, r)
		if body != nil && !body.Contains(curr) && body != curr {
			return p
		}
	}
	return nil
}

// declarationHeader returns the nearest ancestor container declaration
// if n sits in its signature/header rather than its body.
func declarationHeader(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil {
		return nil
	}
	if r == nil {
		r = rulesFor(n)
	}
	for curr := n.Parent; curr != nil; curr = curr.Parent {
		isContainer := (r != nil && (r.IsContainerDeclaration(curr.Type) || r.IsClosure(curr.Type))) ||
			(r == nil && (rules.IsContainerDeclaration(curr.Type) || rules.IsClosure(curr.Type)))
		if isContainer {
			body := findBodyBlock(curr, r)
			if body == nil {
				return nil
			}
			if body != n && !body.Contains(n) {
				return curr
			}
			return nil
		}
	}
	return nil
}
