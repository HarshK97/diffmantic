package engine

import (
	"cmp"
	"slices"
	"strings"

	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

type eqFunc func(a, b *treesitter.ASTNode) bool

// LCS computes the longest common subsequence of two node sequences using a custom equality predicate.
func LCS(seq1, seq2 []*treesitter.ASTNode, eq eqFunc) [][2]*treesitter.ASTNode {
	n := len(seq1)
	m := len(seq2)
	if n == 0 || m == 0 {
		return nil
	}

	stride := m + 1
	opt := make([]int, (n+1)*stride)
	for i := 1; i <= n; i++ {
		rowCurr := i * stride
		rowPrev := (i - 1) * stride
		for j := 1; j <= m; j++ {
			if eq(seq1[i-1], seq2[j-1]) {
				weight := seq1[i-1].Size()
				opt[rowCurr+j] = opt[rowPrev+j-1] + weight
			} else {
				opt[rowCurr+j] = max(opt[rowPrev+j], opt[rowCurr+j-1])
			}
		}
	}

	var pairs [][2]*treesitter.ASTNode
	i, j := n, m
	for i > 0 && j > 0 {
		rowCurr := i * stride
		rowPrev := (i - 1) * stride
		if eq(seq1[i-1], seq2[j-1]) {
			pairs = append(pairs, [2]*treesitter.ASTNode{seq1[i-1], seq2[j-1]})
			i--
			j--
		} else if opt[rowPrev+j] >= opt[rowCurr+j-1] {
			i--
		} else {
			j--
		}
	}

	slices.Reverse(pairs)
	return pairs
}

func compatibleFieldAndRole(a, b *treesitter.ASTNode) bool {
	return !treesitter.IsMutuallyExclusiveField(a.FieldName(), b.FieldName()) && CompatiblePairRoles(a, b)
}

// LCSLabel matches node sequences by type, label, and structure.
func LCSLabel(seq1, seq2 []*treesitter.ASTNode) [][2]*treesitter.ASTNode {
	return LCS(seq1, seq2, func(a, b *treesitter.ASTNode) bool {
		return Isomorphic(a, b) && compatibleFieldAndRole(a, b)
	})
}

// LCSStructure matches node sequences by type and shape (ignoring leaf labels),
// using child position, label similarity, and mapping state to resolve ambiguous matches.
func LCSStructure(seq1, seq2 []*treesitter.ASTNode, m *Mapping) [][2]*treesitter.ASTNode {
	pairs := LCS(seq1, seq2, func(a, b *treesitter.ASTNode) bool {
		return StructureIsomorphic(a, b) && compatibleFieldAndRole(a, b)
	})
	if len(pairs) == 0 {
		return pairs
	}

	dstUsed := make(map[*treesitter.ASTNode]bool, len(pairs))
	for _, p := range pairs {
		dstUsed[p[1]] = true
	}

	var filtered [][2]*treesitter.ASTNode
	for _, p := range pairs {
		src := p[0]
		current := p[1]
		best := current
		if hasMultipleStructuralMatches(src, seq2, current) {
			cand := bestStructuralPartner(src, seq2, current, dstUsed, m)
			if cand != nil {
				scoreCurr := scorePartner(src, current, src.ChildIndex(), m)
				scoreCand := scorePartner(src, cand, src.ChildIndex(), m)
				if scoreCand > scoreCurr {
					dstUsed[current] = false
					dstUsed[cand] = true
					best = cand
				}
			}
		}
		if scorePartner(src, best, src.ChildIndex(), m) >= 0 {
			filtered = append(filtered, [2]*treesitter.ASTNode{src, best})
		} else {
			dstUsed[best] = false
		}
	}

	return filtered
}

func hasMultipleStructuralMatches(src *treesitter.ASTNode, seq2 []*treesitter.ASTNode, exclude *treesitter.ASTNode) bool {
	count := 0
	for _, d := range seq2 {
		if d == exclude {
			continue
		}
		if StructureIsomorphic(src, d) && compatibleFieldAndRole(src, d) {
			count++
			if count >= 1 {
				return true
			}
		}
	}
	return false
}

func bestStructuralPartner(
	src *treesitter.ASTNode,
	seq2 []*treesitter.ASTNode,
	current *treesitter.ASTNode,
	dstUsed map[*treesitter.ASTNode]bool,
	m *Mapping,
) *treesitter.ASTNode {
	srcIdx := src.ChildIndex()
	var best *treesitter.ASTNode
	bestScore := scorePartner(src, current, srcIdx, m)
	for _, d := range seq2 {
		if d == current || dstUsed[d] {
			continue
		}
		if !StructureIsomorphic(src, d) || !compatibleFieldAndRole(src, d) {
			continue
		}
		s := scorePartner(src, d, srcIdx, m)
		if s > bestScore {
			bestScore = s
			best = d
		}
	}
	return best
}

func scorePartner(src, dst *treesitter.ASTNode, srcChildIdx int, m *Mapping) int {
	r := cmp.Or(rulesFor(src), rulesFor(dst))
	isDeclType := func(t string) bool {
		if r != nil {
			return r.IsDeclaration(t) || r.IsLocalVarDeclaration(t) || r.IsImport(t)
		}
		return rules.IsDeclaration(t) || rules.IsLocalVarDeclaration(t) || rules.IsImport(t)
	}
	isDecl := isDeclType(src.Type) || isDeclType(dst.Type)

	dstChildIdx := dst.ChildIndex()
	if isDecl {
		idxDiff := srcChildIdx - dstChildIdx
		if idxDiff < -2 || idxDiff > 2 {
			return -100
		}
		if !canMatchDeclarations(src, dst, m, r) {
			return -100
		}
	} else if isAssignmentStatement(src, r) && isAssignmentStatement(dst, r) && !canMatchAssignments(src, dst, r) {
		return -100
	} else if r != nil {
		if c1, c2 := primaryCall(src, r), primaryCall(dst, r); c1 != nil && c2 != nil && crossesMappedSibling(src, dst, srcChildIdx, dstChildIdx, m) {
			callee1, _ := extractCalleeAndReceiver(c1, r)
			callee2, _ := extractCalleeAndReceiver(c2, r)
			if !calleesCompatible(callee1, callee2) && callArgLeafSimilarity(c1, c2, r) == 0 {
				return -100
			}
		}
	}

	if !compatibleFieldAndRole(src, dst) {
		return -100
	}
	score := 0
	if f1, f2 := src.FieldName(), dst.FieldName(); f1 != "" && f2 != "" && f1 == f2 {
		score += 150
	}
	if srcChildIdx == dstChildIdx {
		score += 100
	}
	if src.Label == dst.Label && src.Label != "" {
		score += 50
	} else if src.Label != "" && dst.Label != "" {
		if strings.Contains(src.Label, dst.Label) || strings.Contains(dst.Label, src.Label) {
			score += 30
		}
	}
	return score
}

// primaryCall unwraps an expression_statement and any transparent wrapper around it,
// returning the inner call node when present.
func primaryCall(n *treesitter.ASTNode, r *rules.Rules) *treesitter.ASTNode {
	if n == nil || r == nil {
		return nil
	}
	if r.IsExpressionStatement(n.Type) {
		n = unwrapTransparentWrapper(statementPrimaryChild(n, r), r)
	}
	if n != nil && r.IsCall(n.Type) {
		return n
	}
	return nil
}

// callArgLeafSimilarity returns substantive leaf similarity across the calls'
// arguments (excluding callee, receiver, and type arguments) so a shared receiver
// or generic type parameter doesn't mask disjoint arguments.
func callArgLeafSimilarity(c1, c2 *treesitter.ASTNode, r *rules.Rules) float64 {
	if c1 == nil || c2 == nil || r == nil {
		return 0
	}
	collect := func(c *treesitter.ASTNode) map[string]int {
		leaves := make(map[string]int)
		sawCallee := false
		for _, ch := range c.Children {
			fn := ch.FieldName()
			if r.IsCalleeField(fn) {
				sawCallee = true
				continue
			}
			if r.IsReceiverField(fn) || r.IsTypeField(fn) || r.IsType(ch.Type) || r.IsScaffolding(ch.Type) || r.IsOperatorLiteral(ch.Type) || r.IsPunctuation(ch.Type) {
				continue
			}
			if !sawCallee && !r.IsDelimitedContainer(ch.Type) {
				sawCallee = true
				continue
			}
			for k, v := range ch.LeafLabels() {
				leaves[k] += v
			}
		}
		return leaves
	}
	return leafDice(collect(c1), collect(c2), func(label string) bool {
		return isSubstantiveLeaf(label, r)
	})
}

func crossesMappedSibling(src, dst *treesitter.ASTNode, srcIdx, dstIdx int, m *Mapping) bool {
	if src == nil || dst == nil || m == nil || src.Parent == nil || dst.Parent == nil {
		return false
	}
	if srcIdx < 0 || dstIdx < 0 {
		return false
	}
	var dstIndices map[*treesitter.ASTNode]int
	for i, s := range src.Parent.Children {
		if i == srcIdx {
			continue
		}
		d := m.Src()[s]
		if d == nil || d.Parent != dst.Parent {
			continue
		}
		if dstIndices == nil {
			dstIndices = make(map[*treesitter.ASTNode]int, len(dst.Parent.Children))
			for j, dc := range dst.Parent.Children {
				dstIndices[dc] = j
			}
		}
		if j, ok := dstIndices[d]; ok && (i-srcIdx)*(j-dstIdx) < 0 {
			return true
		}
	}
	return false
}
