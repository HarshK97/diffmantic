package comments

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/HarshK97/diffmantic/internal/actions"
	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// DiffResult holds actions produced from diffing comments.
type DiffResult struct {
	Actions      []actions.Action
	LineMappings map[int]int
}

func isImportNode(node *treesitter.ASTNode, lang string) bool {
	if node == nil {
		return false
	}
	var r *rules.Rules
	if lang != "" {
		r = rules.Get(lang)
	}
	for curr := node; curr != nil; curr = curr.Parent {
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

func nextSurvivingSibling(node *treesitter.ASTNode, mapped map[*treesitter.ASTNode]*treesitter.ASTNode) *treesitter.ASTNode {
	if node == nil || node.Parent == nil {
		return nil
	}
	idx := slices.Index(node.Parent.Children, node)
	if idx < 0 {
		return nil
	}
	for _, sib := range node.Parent.Children[idx+1:] {
		if mapped[sib] != nil {
			return sib
		}
	}
	return nil
}

func isNextSurvivingSibling(start, target *treesitter.ASTNode, mapped map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
	return target != nil && nextSurvivingSibling(start, mapped) == target
}

func hasNoMappedSiblingAfter(node *treesitter.ASTNode, mapped map[*treesitter.ASTNode]*treesitter.ASTNode) bool {
	return nextSurvivingSibling(node, mapped) == nil
}

func isDanglingToUnmappedLeading(dangling, leading *CommentBlock, leadingMapped *treesitter.ASTNode, mappings *engine.Mapping, leadingIsSrc bool) bool {
	if dangling.AnchorNode != dangling.ContainerNode || dangling.ContainerNode == nil || leading.ContainerNode == nil {
		return false
	}
	if leadingMapped != nil || leading.AnchorNode.Parent != leading.ContainerNode || leading.EndByte > leading.AnchorNode.StartByte {
		return false
	}
	var mapped map[*treesitter.ASTNode]*treesitter.ASTNode
	if leadingIsSrc {
		mapped = mappings.Src()
	} else {
		mapped = mappings.Dst()
	}
	if mapped[leading.ContainerNode] == dangling.ContainerNode {
		return true
	}
	// In grammars like Lua where `block` ends at the last statement, a trailing comment before `end`
	// attaches to the parent construct (`leading.ContainerNode.Parent`), not the block itself.
	if leading.ContainerNode.Parent != nil && mapped[leading.ContainerNode.Parent] == dangling.ContainerNode {
		return hasNoMappedSiblingAfter(leading.AnchorNode, mapped)
	}
	return false
}

// hasAdjacentSiblingContinuity requires non-nil sc.AnchorNode and dc.AnchorNode.
func hasAdjacentSiblingContinuity(sc, dc *CommentBlock, dstOfSrc, srcOfDst *treesitter.ASTNode, mappings *engine.Mapping) bool {
	if isDanglingToUnmappedLeading(sc, dc, srcOfDst, mappings, false) ||
		isDanglingToUnmappedLeading(dc, sc, dstOfSrc, mappings, true) {
		return !crossesMappedSibling(sc, dc, mappings)
	}
	if sc.AnchorNode.Parent == nil || dc.AnchorNode.Parent == nil ||
		mappings.Src()[sc.AnchorNode.Parent] != dc.AnchorNode.Parent {
		return false
	}
	// Trailing inline comments belong to their own line, not the next sibling.
	if sc.EndByte > sc.AnchorNode.StartByte || dc.EndByte > dc.AnchorNode.StartByte {
		return false
	}
	if dstOfSrc != nil && srcOfDst == nil {
		return isNextSurvivingSibling(dc.AnchorNode, dstOfSrc, mappings.Dst()) ||
			(dc.AnchorNode.Contains(dstOfSrc) && !crossesMappedSibling(sc, dc, mappings))
	}
	if dstOfSrc == nil && srcOfDst != nil {
		return isNextSurvivingSibling(sc.AnchorNode, srcOfDst, mappings.Src()) ||
			(sc.AnchorNode.Contains(srcOfDst) && !crossesMappedSibling(sc, dc, mappings))
	}
	// Both anchors are either unmapped or mapped to different siblings (e.g. swapped statements).
	if dstOfSrc != nil && srcOfDst != nil &&
		(!dc.AnchorNode.Parent.Contains(dstOfSrc) || !sc.AnchorNode.Parent.Contains(srcOfDst)) {
		return false
	}
	return !crossesMappedSibling(sc, dc, mappings)
}

// isAnchorCompatible checks whether two comments attach to compatible anchors
// (the same mapped node, or matching leading comments on adjacent/swapped siblings).
func isAnchorCompatible(sc, dc *CommentBlock, mappings *engine.Mapping) bool {
	if mappings == nil || mappings.Src() == nil || mappings.Dst() == nil {
		return true
	}
	if sc == nil || dc == nil {
		return true
	}
	if sc.AnchorNode != nil && dc.AnchorNode != nil {
		dstOfSrc := mappings.Src()[sc.AnchorNode]
		srcOfDst := mappings.Dst()[dc.AnchorNode]
		if dstOfSrc == dc.AnchorNode {
			return true
		}
		if sc.Text == dc.Text {
			isRoot := sc.EnclosingDecl == nil && dc.EnclosingDecl == nil
			// Keep leading section comments anchored when unmapped imports change, but let trailing inline comments move with their import.
			if sc.EndByte <= sc.AnchorNode.StartByte && dc.EndByte <= dc.AnchorNode.StartByte &&
				isRoot && isImportNode(sc.AnchorNode, sc.Language) && isImportNode(dc.AnchorNode, dc.Language) &&
				dstOfSrc == nil && srcOfDst == nil {
				return !crossesMappedSibling(sc, dc, mappings)
			}
			// Keep body and root-level comments matched when a sibling right below them is added or removed.
			if (sc.RelativePath == "body" && dc.RelativePath == "body") ||
				(isRoot && sc.RelativePath == "" && dc.RelativePath == "") {
				return hasAdjacentSiblingContinuity(sc, dc, dstOfSrc, srcOfDst, mappings)
			}
		}
		return false
	}
	if crossesMappedSibling(sc, dc, mappings) {
		return false
	}
	if sc.AnchorNode == nil && dc.AnchorNode == nil {
		return true
	}
	if sc.Text == dc.Text {
		sameContainer := sc.ContainerNode != nil && dc.ContainerNode != nil &&
			mappings.Src()[sc.ContainerNode] == dc.ContainerNode
		// Let a blank-line comment match an identical attached one when the old anchor was deleted
		// or the blank line was toggled in the same container without crossing a surviving sibling.
		if sc.AnchorNode == nil && dc.AnchorNode != nil {
			return mappings.Dst()[dc.AnchorNode] == nil || sameContainer
		}
		if sc.AnchorNode != nil && dc.AnchorNode == nil {
			return mappings.Src()[sc.AnchorNode] == nil || sameContainer
		}
	}
	return false
}

func checkCrossedNodes(nodes []*treesitter.ASTNode, mapped map[*treesitter.ASTNode]*treesitter.ASTNode, otherContainer *treesitter.ASTNode, scStart, dcStart uint32, isSrc bool) bool {
	for _, child := range nodes {
		other := mapped[child]
		if other == nil {
			if checkCrossedNodes(child.Children, mapped, otherContainer, scStart, dcStart, isSrc) {
				return true
			}
			continue
		}
		// Ignore nodes moved in from or out to another container (e.g. an inlined helper function).
		if !otherContainer.Contains(other) {
			continue
		}
		var srcNode, dstNode *treesitter.ASTNode
		if isSrc {
			srcNode, dstNode = child, other
		} else {
			srcNode, dstNode = other, child
		}
		srcAfter := srcNode.StartByte > scStart
		srcBefore := srcNode.EndByte <= scStart
		dstAfter := dstNode.StartByte > dcStart
		dstBefore := dstNode.EndByte <= dcStart
		if (srcAfter && dstBefore) || (srcBefore && dstAfter) {
			return true
		}
	}
	return false
}

// crossesMappedSibling reports whether pairing sc and dc jumps over a surviving sibling in ContainerNode.
func crossesMappedSibling(sc, dc *CommentBlock, mappings *engine.Mapping) bool {
	if sc == nil || dc == nil || mappings == nil || mappings.Src() == nil || mappings.Dst() == nil {
		return false
	}
	if sc.ContainerNode == nil || dc.ContainerNode == nil {
		return false
	}
	checkPair := func(srcC, dstC *treesitter.ASTNode) bool {
		if srcC == nil || dstC == nil {
			return false
		}
		return checkCrossedNodes(srcC.Children, mappings.Src(), dstC, sc.StartByte, dc.StartByte, true) ||
			checkCrossedNodes(dstC.Children, mappings.Dst(), srcC, sc.StartByte, dc.StartByte, false)
	}
	if mappings.Src()[sc.ContainerNode] == dc.ContainerNode {
		return checkPair(sc.ContainerNode, dc.ContainerNode)
	}
	// Handle dangling-on-parent vs leading-in-block pairs (e.g. Lua function_declaration vs block).
	if sc.ContainerNode.Parent != nil && mappings.Src()[sc.ContainerNode.Parent] == dc.ContainerNode {
		return checkPair(sc.ContainerNode.Parent, dc.ContainerNode) ||
			checkPair(sc.ContainerNode, mappings.Src()[sc.ContainerNode])
	}
	if dc.ContainerNode.Parent != nil && mappings.Dst()[dc.ContainerNode.Parent] == sc.ContainerNode {
		return checkPair(sc.ContainerNode, dc.ContainerNode.Parent) ||
			checkPair(mappings.Dst()[dc.ContainerNode], dc.ContainerNode)
	}
	return false
}

func canonicalScopeKey(c *CommentBlock, mappings *engine.Mapping, isSource bool) string {
	if c == nil {
		return "root"
	}
	if c.ScopeKey != "" {
		return c.ScopeKey
	}
	if c.EnclosingDecl == nil {
		if c.RelativePath != "" {
			return "root:" + c.RelativePath
		}
		return "root"
	}

	if isSource {
		if mappings != nil && mappings.Src() != nil {
			if dstDecl, ok := mappings.Src()[c.EnclosingDecl]; ok && dstDecl != nil {
				return fmt.Sprintf("decl_%d:%s", dstDecl.ID, c.RelativePath)
			}
		}
		// Keep unmapped source declarations isolated so their comments don't leak into new declarations.
		return fmt.Sprintf("unmapped_src_%d:%s", c.EnclosingDecl.ID, c.RelativePath)
	}

	return fmt.Sprintf("decl_%d:%s", c.EnclosingDecl.ID, c.RelativePath)
}

// commentCandidate scores an unmapped source/destination comment pair for fuzzy matching.
type commentCandidate struct {
	i    int
	j    int
	sim  float64
	dist int
}

func fuzzyCommentThreshold(sc, dc *CommentBlock) float64 {
	srcIsMulti := strings.Contains(strings.TrimRight(sc.Text, "\r\n"), "\n")
	dstIsMulti := strings.Contains(strings.TrimRight(dc.Text, "\r\n"), "\n")
	if srcIsMulti && dstIsMulti {
		return 0.20
	}
	return 0.40
}

func applyFuzzyCommentMatches(candidates []commentCandidate, srcComments, dstComments []CommentBlock, srcMatched, dstMatched []bool, res *DiffResult) {
	slices.SortFunc(candidates, func(a, b commentCandidate) int {
		return cmp.Or(
			cmp.Compare(b.sim, a.sim),   // higher similarity first
			cmp.Compare(a.dist, b.dist), // closer line distance first
			cmp.Compare(a.i, b.i),
			cmp.Compare(a.j, b.j),
		)
	})

	matchedDst := make(map[int]int, min(len(srcComments), len(dstComments)))
	for _, cand := range candidates {
		if srcMatched[cand.i] || dstMatched[cand.j] {
			continue
		}
		srcMatched[cand.i] = true
		dstMatched[cand.j] = true
		matchedDst[cand.i] = cand.j
	}

	for i := range srcComments {
		if j, ok := matchedDst[i]; ok {
			diffCommentBlock(&srcComments[i], &dstComments[j], res)
		}
	}
}

// DiffComments matches and diffs comments between source and destination files using AST mapping awareness.
func DiffComments(srcComments, dstComments []CommentBlock, mappings *engine.Mapping) *DiffResult {
	res := &DiffResult{
		LineMappings: make(map[int]int),
	}
	if len(srcComments) == 0 && len(dstComments) == 0 {
		return res
	}

	srcMatched := make([]bool, len(srcComments))
	dstMatched := make([]bool, len(dstComments))

	// Pass 0a: Lock in exact text matches on the same mapped anchor first.
	if mappings != nil && mappings.Src() != nil {
		dstByAnchor := make(map[*treesitter.ASTNode][]int)
		for j := range dstComments {
			if dstComments[j].AnchorNode != nil {
				dstByAnchor[dstComments[j].AnchorNode] = append(dstByAnchor[dstComments[j].AnchorNode], j)
			}
		}

		for i := range srcComments {
			if srcMatched[i] || srcComments[i].AnchorNode == nil {
				continue
			}
			dstAnchor := mappings.Src()[srcComments[i].AnchorNode]
			if dstAnchor == nil {
				continue
			}
			sc := &srcComments[i]
			for _, j := range dstByAnchor[dstAnchor] {
				if dstMatched[j] {
					continue
				}
				dc := &dstComments[j]
				if sc.Text == dc.Text {
					srcMatched[i] = true
					dstMatched[j] = true
					nLines := min(commentLineCount(sc), commentLineCount(dc))
					for k := range nLines {
						res.LineMappings[sc.StartRow+k] = dc.StartRow + k
					}
					break
				}
			}
		}
	}

	// Pass 1: Match exact compatible comments in order within each scope.
	// Runs before Pass 0b so an exact unanchored match isn't stolen by a fuzzy anchor match,
	// while never letting a deleted sibling's comment steal an anchor's own edited comment.
	scopeSrcMap := make(map[string][]int)
	scopeDstMap := make(map[string][]int)
	for i := range srcComments {
		if srcMatched[i] {
			continue
		}
		key := canonicalScopeKey(&srcComments[i], mappings, true)
		scopeSrcMap[key] = append(scopeSrcMap[key], i)
	}
	for j := range dstComments {
		if dstMatched[j] {
			continue
		}
		key := canonicalScopeKey(&dstComments[j], mappings, false)
		scopeDstMap[key] = append(scopeDstMap[key], j)
	}

	hasUnmatchedAnchorFuzzy := func(sc, dc *CommentBlock) bool {
		if sc.AnchorNode == nil || dc.AnchorNode == nil || mappings == nil || mappings.Src() == nil || mappings.Dst() == nil {
			return false
		}
		if mappings.Src()[sc.AnchorNode] != nil {
			return false
		}
		srcOfDst := mappings.Dst()[dc.AnchorNode]
		if srcOfDst == nil {
			return false
		}
		for k := range srcComments {
			if srcMatched[k] || srcComments[k].AnchorNode != srcOfDst {
				continue
			}
			if stringSimilarity(srcComments[k].Text, dc.Text) >= fuzzyCommentThreshold(&srcComments[k], dc) {
				return true
			}
		}
		return false
	}

	for scopeKey, srcIdxs := range scopeSrcMap {
		dstIdxs := scopeDstMap[scopeKey]
		if len(dstIdxs) == 0 {
			continue
		}

		n := len(srcIdxs)
		m := len(dstIdxs)
		dp := make([][]int, n+1)
		for i := range dp {
			dp[i] = make([]int, m+1)
		}

		for i := 1; i <= n; i++ {
			si := srcIdxs[i-1]
			for j := 1; j <= m; j++ {
				dj := dstIdxs[j-1]
				if srcComments[si].Text == dstComments[dj].Text &&
					isAnchorCompatible(&srcComments[si], &dstComments[dj], mappings) &&
					!hasUnmatchedAnchorFuzzy(&srcComments[si], &dstComments[dj]) {
					dp[i][j] = dp[i-1][j-1] + 1
				} else {
					dp[i][j] = max(dp[i-1][j], dp[i][j-1])
				}
			}
		}

		// Step backwards through the DP table to pair up matched comments.
		i, j := n, m
		for i > 0 && j > 0 {
			si := srcIdxs[i-1]
			dj := dstIdxs[j-1]
			if srcComments[si].Text == dstComments[dj].Text &&
				isAnchorCompatible(&srcComments[si], &dstComments[dj], mappings) &&
				!hasUnmatchedAnchorFuzzy(&srcComments[si], &dstComments[dj]) &&
				dp[i][j] == dp[i-1][j-1]+1 {
				srcMatched[si] = true
				dstMatched[dj] = true
				sc := &srcComments[si]
				dc := &dstComments[dj]
				nLines := min(commentLineCount(sc), commentLineCount(dc))
				for k := range nLines {
					res.LineMappings[sc.StartRow+k] = dc.StartRow + k
				}
				i--
				j--
			} else if dp[i-1][j] >= dp[i][j-1] {
				i--
			} else {
				j--
			}
		}
	}

	// Pass 0b: Fuzzy-match remaining comments on the same mapped anchor.
	if mappings != nil && mappings.Src() != nil {
		dstByAnchor := make(map[*treesitter.ASTNode][]int)
		for j := range dstComments {
			if !dstMatched[j] && dstComments[j].AnchorNode != nil {
				dstByAnchor[dstComments[j].AnchorNode] = append(dstByAnchor[dstComments[j].AnchorNode], j)
			}
		}

		var anchorCandidates []commentCandidate
		for i := range srcComments {
			if srcMatched[i] || srcComments[i].AnchorNode == nil {
				continue
			}
			dstAnchor := mappings.Src()[srcComments[i].AnchorNode]
			if dstAnchor == nil {
				continue
			}
			sc := &srcComments[i]
			for _, j := range dstByAnchor[dstAnchor] {
				if dstMatched[j] {
					continue
				}
				dc := &dstComments[j]
				sim := stringSimilarity(sc.Text, dc.Text)
				if sim >= fuzzyCommentThreshold(sc, dc) {
					dist := max(sc.StartRow, dc.StartRow) - min(sc.StartRow, dc.StartRow)
					anchorCandidates = append(anchorCandidates, commentCandidate{
						i:    i,
						j:    j,
						sim:  sim,
						dist: dist,
					})
				}
			}
		}
		applyFuzzyCommentMatches(anchorCandidates, srcComments, dstComments, srcMatched, dstMatched, res)
	}

	// Pass 2: exact text across different scopes becomes delete + insert (we never emit actions.Move for comments).
	for i := range srcComments {
		if srcMatched[i] {
			continue
		}
		sc := &srcComments[i]
		bestJ := -1
		bestDist := 25 // keep the row window small so we don't jump across distant methods

		for j := range dstComments {
			if dstMatched[j] {
				continue
			}
			dc := &dstComments[j]
			if sc.Text == dc.Text && isAnchorCompatible(sc, dc, mappings) {
				dist := max(sc.StartRow, dc.StartRow) - min(sc.StartRow, dc.StartRow)
				if dist < bestDist {
					bestDist = dist
					bestJ = j
				}
			}
		}

		if bestJ >= 0 {
			srcMatched[i] = true
			dstMatched[bestJ] = true
			dc := &dstComments[bestJ]

			scKey := canonicalScopeKey(sc, mappings, true)
			dcKey := canonicalScopeKey(dc, mappings, false)
			if scKey == dcKey {
				nLines := min(commentLineCount(sc), commentLineCount(dc))
				for k := range nLines {
					res.LineMappings[sc.StartRow+k] = dc.StartRow + k
				}
			} else {
				res.Actions = append(res.Actions,
					actions.Action{
						Type: actions.Delete,
						Node: createCommentNode(sc, sc.Language),
					},
					actions.Action{
						Type: actions.Insert,
						Node: createCommentNode(dc, dc.Language),
					},
				)
			}
		}
	}

	// PASS 3: Fuzzy match edited comments in the same scope.
	var candidates []commentCandidate
	for i := range srcComments {
		if srcMatched[i] {
			continue
		}
		sc := &srcComments[i]
		scKey := canonicalScopeKey(sc, mappings, true)

		for j := range dstComments {
			if dstMatched[j] {
				continue
			}
			dc := &dstComments[j]
			dcKey := canonicalScopeKey(dc, mappings, false)

			if scKey != dcKey {
				continue
			}

			if !isAnchorCompatible(sc, dc, mappings) {
				continue
			}

			sim := stringSimilarity(sc.Text, dc.Text)
			if sim >= fuzzyCommentThreshold(sc, dc) {
				dist := max(sc.StartRow, dc.StartRow) - min(sc.StartRow, dc.StartRow)
				if dist <= 60 {
					candidates = append(candidates, commentCandidate{
						i:    i,
						j:    j,
						sim:  sim,
						dist: dist,
					})
				}
			}
		}
	}

	applyFuzzyCommentMatches(candidates, srcComments, dstComments, srcMatched, dstMatched, res)

	// Pass 4: leftovers become deletes or inserts.
	for i := range srcComments {
		if !srcMatched[i] {
			sc := &srcComments[i]
			node := createCommentNode(sc, sc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type: actions.Delete,
				Node: node,
			})
		}
	}

	for j := range dstComments {
		if !dstMatched[j] {
			dc := &dstComments[j]
			node := createCommentNode(dc, dc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type: actions.Insert,
				Node: node,
			})
		}
	}

	return res
}

func diffCommentBlock(sc, dc *CommentBlock, res *DiffResult) {
	scratch := engine.AcquireWordDiffScratch()
	defer engine.ReleaseWordDiffScratch(scratch)

	srcTrimmed := strings.TrimRight(sc.Text, "\r\n")
	dstTrimmed := strings.TrimRight(dc.Text, "\r\n")

	srcIsMulti := strings.Contains(srcTrimmed, "\n")
	dstIsMulti := strings.Contains(dstTrimmed, "\n")

	if !srcIsMulti && !dstIsMulti {
		res.LineMappings[sc.StartRow] = dc.StartRow
		if sc.Text != dc.Text {
			ops := scratch.Diff(srcTrimmed, dstTrimmed)
			row := uint32(sc.StartRow)
			dstRow := uint32(dc.StartRow)
			srcCol := uint32(max(0, sc.StartCol))
			dstCol := uint32(max(0, dc.StartCol))
			emitCommentWordOps(ops, sc, dc, srcTrimmed, dstTrimmed, sc.StartByte, dc.StartByte, row, dstRow, srcCol, dstCol, res)
		}
		return
	}

	// Line-by-line diff for multiline comments.
	srcLines := strings.Split(srcTrimmed, "\n")
	dstLines := strings.Split(dstTrimmed, "\n")

	matchedA := engine.LineDiff(srcLines, dstLines)
	matchedB := make(map[int]int)
	for a, b := range matchedA {
		matchedB[b] = a
	}

	// Fuzzy match lines with small edits.
	for i := range srcLines {
		if _, ok := matchedA[i]; ok {
			continue
		}
		bestJ := -1
		bestSim := 0.45

		for j := range dstLines {
			if _, ok := matchedB[j]; ok {
				continue
			}
			sim := stringSimilarity(srcLines[i], dstLines[j])
			if sim > bestSim {
				bestSim = sim
				bestJ = j
			}
		}

		if bestJ >= 0 {
			matchedA[i] = bestJ
			matchedB[bestJ] = i
		}
	}

	for i, j := range matchedA {
		res.LineMappings[sc.StartRow+i] = dc.StartRow + j
	}

	srcOffsets := computeLineOffsets(sc.StartByte, srcLines)
	dstOffsets := computeLineOffsets(dc.StartByte, dstLines)

	for i := range srcLines {
		if j, ok := matchedA[i]; ok {
			if srcLines[i] != dstLines[j] {
				ops := scratch.Diff(srcLines[i], dstLines[j])
				row := uint32(sc.StartRow + i)
				dstRow := uint32(dc.StartRow + j)
				srcCol := uint32(0)
				if i == 0 {
					srcCol = uint32(max(0, sc.StartCol))
				}
				dstCol := uint32(0)
				if j == 0 {
					dstCol = uint32(max(0, dc.StartCol))
				}
				emitCommentWordOps(ops, sc, dc, srcLines[i], dstLines[j], srcOffsets[i][0], dstOffsets[j][0], row, dstRow, srcCol, dstCol, res)
			}
		}
	}

	for i := range srcLines {
		if _, ok := matchedA[i]; !ok {
			startByte, endByte := srcOffsets[i][0], srcOffsets[i][1]
			row := uint32(sc.StartRow + i)
			lineNode := createCommentWordNode(sc, srcLines[i], startByte, endByte, row, 0, uint32(len(srcLines[i])), sc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type: actions.Delete,
				Node: lineNode,
			})
		}
	}

	for j := range dstLines {
		if _, ok := matchedB[j]; !ok {
			startByte, endByte := dstOffsets[j][0], dstOffsets[j][1]
			row := uint32(dc.StartRow + j)
			lineNode := createCommentWordNode(dc, dstLines[j], startByte, endByte, row, 0, uint32(len(dstLines[j])), dc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type: actions.Insert,
				Node: lineNode,
			})
		}
	}
}

func emitCommentWordOps(ops []engine.WordOp, sc, dc *CommentBlock, srcText, dstText string, srcStartByte, dstStartByte, row, dstRow, srcCol, dstCol uint32, res *DiffResult) {
	for _, op := range ops {
		switch op.Action {
		case "update":
			srcNode := createCommentWordNode(sc, srcText[op.SrcStart:op.SrcEnd],
				srcStartByte+uint32(op.SrcStart), srcStartByte+uint32(op.SrcEnd),
				row, srcCol+uint32(op.SrcStart), srcCol+uint32(op.SrcEnd), sc.Language)
			dstNode := createCommentWordNode(dc, dstText[op.DstStart:op.DstEnd],
				dstStartByte+uint32(op.DstStart), dstStartByte+uint32(op.DstEnd),
				dstRow, dstCol+uint32(op.DstStart), dstCol+uint32(op.DstEnd), dc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type:     actions.Update,
				Node:     srcNode,
				DestNode: dstNode,
				Value:    dstText[op.DstStart:op.DstEnd],
			})
		case "delete":
			srcNode := createCommentWordNode(sc, srcText[op.SrcStart:op.SrcEnd],
				srcStartByte+uint32(op.SrcStart), srcStartByte+uint32(op.SrcEnd),
				row, srcCol+uint32(op.SrcStart), srcCol+uint32(op.SrcEnd), sc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type: actions.Delete,
				Node: srcNode,
			})
		case "insert":
			dstNode := createCommentWordNode(dc, dstText[op.DstStart:op.DstEnd],
				dstStartByte+uint32(op.DstStart), dstStartByte+uint32(op.DstEnd),
				dstRow, dstCol+uint32(op.DstStart), dstCol+uint32(op.DstEnd), dc.Language)
			res.Actions = append(res.Actions, actions.Action{
				Type: actions.Insert,
				Node: dstNode,
			})
		}
	}
}

// cleanCommentContent strips comment syntax delimiters across all supported languages
// (//, /*, */, *, #, --) and trims leading and trailing whitespace.
func cleanCommentContent(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimSuffix(text, "*/")
	text = strings.TrimSpace(text)

	for {
		trimmed := false
		text = strings.TrimSpace(text)
		if strings.HasPrefix(text, "//") {
			text = strings.TrimLeft(text, "/")
			trimmed = true
		} else if strings.HasPrefix(text, "/*") {
			text = text[2:]
			trimmed = true
		} else if strings.HasPrefix(text, "--") {
			text = strings.TrimLeft(text, "-")
			trimmed = true
		} else if strings.HasPrefix(text, "#") {
			text = strings.TrimLeft(text, "#")
			trimmed = true
		} else if strings.HasPrefix(text, "*") {
			text = strings.TrimLeft(text, "*")
			trimmed = true
		}
		if !trimmed {
			break
		}
	}
	text = strings.TrimSuffix(text, "*/")
	return strings.TrimSpace(text)
}

// stringSimilarity computes bigram Dice similarity over substantive comment content
// after stripping language comment delimiters and whitespace.
func stringSimilarity(a, b string) float64 {
	cleanA := cleanCommentContent(a)
	cleanB := cleanCommentContent(b)

	if cleanA == cleanB {
		if len(cleanA) == 0 {
			return 0.0
		}
		return 1.0
	}

	// Short substantive content (< 4 chars) requires an exact match to prevent
	// false-positive bigram pairings on comments like "// ok" vs "// on".
	if len(cleanA) < 4 || len(cleanB) < 4 {
		return 0.0
	}

	bigramsA := make(map[string]int)
	for i := range len(cleanA) - 1 {
		bigramsA[cleanA[i:i+2]]++
	}
	bigramsB := make(map[string]int)
	for i := range len(cleanB) - 1 {
		bigramsB[cleanB[i:i+2]]++
	}
	intersection := 0
	for bg, countA := range bigramsA {
		if countB, ok := bigramsB[bg]; ok {
			intersection += min(countA, countB)
		}
	}
	total := (len(cleanA) - 1) + (len(cleanB) - 1)
	if total <= 0 {
		return 0.0
	}
	return (2.0 * float64(intersection)) / float64(total)
}

func computeLineOffsets(baseOffset uint32, lines []string) [][2]uint32 {
	offsets := make([][2]uint32, len(lines))
	curr := baseOffset
	for i, l := range lines {
		start := curr
		end := curr + uint32(len(l))
		offsets[i] = [2]uint32{start, end}
		curr = end + 1 // +1 for '\n'
	}
	return offsets
}

func createCommentNode(c *CommentBlock, lang string) *treesitter.ASTNode {
	node := createSyntheticNode(c.Type, c.Text, c.StartByte, c.EndByte, uint32(c.StartRow), uint32(c.StartCol), uint32(c.EndRow), uint32(c.EndCol), lang)
	if c.ParentType != "" {
		parent := createSyntheticNode(c.ParentType, "", c.ParentStart, c.ParentEnd, uint32(c.ParentRow), 0, uint32(c.ParentEndRow), 0, lang)
		node.Parent = parent
		parent.Children = []*treesitter.ASTNode{node}
	}
	return node
}

func createCommentWordNode(c *CommentBlock, label string, startByte, endByte, row, startCol, endCol uint32, lang string) *treesitter.ASTNode {
	node := createSyntheticNode(c.Type, label, startByte, endByte, row, startCol, row, endCol, lang)
	if c.ParentType != "" {
		parent := createSyntheticNode(c.ParentType, "", c.ParentStart, c.ParentEnd, uint32(c.ParentRow), 0, uint32(c.ParentEndRow), 0, lang)
		node.Parent = parent
		parent.Children = []*treesitter.ASTNode{node}
	}
	return node
}

func createSyntheticNode(nodeType, label string, startByte, endByte, startRow, startCol, endRow, endCol uint32, lang string) *treesitter.ASTNode {
	return &treesitter.ASTNode{
		Type:      nodeType,
		Label:     label,
		StartByte: startByte,
		EndByte:   endByte,
		StartRow:  startRow,
		StartCol:  startCol,
		EndRow:    endRow,
		EndCol:    endCol,
		Language:  lang,
		Children:  make([]*treesitter.ASTNode, 0),
	}
}

func commentLineCount(c *CommentBlock) int {
	t := strings.TrimRight(c.Text, "\r\n")
	if t == "" {
		return 1
	}
	return strings.Count(t, "\n") + 1
}
