package serialize

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/HarshK97/diffmantic/internal/engine"
	"github.com/HarshK97/diffmantic/internal/treesitter"
	"github.com/HarshK97/diffmantic/internal/treesitter/rules"
)

// maxSpanGap caps the whitespace/punctuation byte gap bridged when merging adjacent spans on a line.
const maxSpanGap = 3

// HighlightSpan is a visual column range to color on a specific line.
type HighlightSpan struct {
	Line       int     `json:"line"`
	StartCol   int     `json:"start_col"`
	EndCol     int     `json:"end_col"`
	Action     string  `json:"action"` // "insert", "delete", "update", "move"
	ColorIndex int     `json:"-"`
	ActionRef  *Action `json:"-"`
}

func (s HighlightSpan) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{s.Line, s.StartCol, s.EndCol, s.Action})
}

func (s *HighlightSpan) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &[]any{&s.Line, &s.StartCol, &s.EndCol, &s.Action}); err != nil {
		return fmt.Errorf("invalid highlight span tuple: %w", err)
	}
	return nil
}

type internalSpan struct {
	startCol       int
	endCol         int
	action         string
	actRef         *Action
	moveColorIndex int
	isSubWord      bool
}

// DelimiterSpan tracks a closing delimiter (like a brace or bracket) for UI highlights.
type DelimiterSpan struct {
	StartByte uint32
	EndByte   uint32
	Action    string // "insert", "delete", "move"
	ActionRef *Action
}

type highlightBuildContext struct {
	srcBytes     []byte
	dstBytes     []byte
	srcLineIndex []int
	dstLineIndex []int
	alignment    []LineAlignmentPair
	mappings     *engine.Mapping
}

func isParentMapped(ms *engine.Mapping, node *treesitter.ASTNode, side string) bool {
	if ms == nil {
		// Direct BuildHighlightSpans callers without mappings stay conservative.
		return true
	}
	if node == nil || node.Parent == nil {
		return false
	}
	if side == "left" {
		return ms.Src()[node.Parent] != nil
	}
	return ms.Dst()[node.Parent] != nil
}

// BuildHighlightSpans returns pre-merged highlight spans for one side of a diff.
// It splits byte ranges across newlines and merges adjacent spans of the same
// action when separated only by small punctuation or whitespace gaps.
// Pass extraSpans to include closing delimiter highlights without adding extra actions.
func BuildHighlightSpans(fileBytes []byte, actions []Action, side string, extraSpans ...DelimiterSpan) []HighlightSpan {
	var ctx highlightBuildContext
	switch side {
	case "left":
		ctx.srcBytes = fileBytes
	case "right":
		ctx.dstBytes = fileBytes
	}
	return buildHighlightSpansWithContext(fileBytes, actions, side, ctx, extraSpans...)
}

func buildHighlightSpansWithContext(fileBytes []byte, actions []Action, side string, ctx highlightBuildContext, extraSpans ...DelimiterSpan) []HighlightSpan {
	if (len(actions) == 0 && len(extraSpans) == 0) || len(fileBytes) == 0 {
		return nil
	}

	var lineIndex []int
	if side == "left" && len(ctx.srcLineIndex) > 0 {
		lineIndex = ctx.srcLineIndex
	} else if side == "right" && len(ctx.dstLineIndex) > 0 {
		lineIndex = ctx.dstLineIndex
	} else {
		lineIndex = BuildLineIndex(fileBytes)
	}
	spansByLine := make(map[int][]internalSpan)
	var otherLineIndex []int
	if side == "left" {
		otherLineIndex = ctx.dstLineIndex
	} else {
		otherLineIndex = ctx.srcLineIndex
	}
	var scratch *engine.WordDiffScratch
	defer func() {
		if scratch != nil {
			engine.ReleaseWordDiffScratch(scratch)
		}
	}()

	// Only the outermost move of a relocated block gets spans. The nested
	// ones would paint the same color twice.
	skipNestedMove, enclosingMove := nestedMoveActions(actions)

	ensureWordDiffCtx := func() ([]int, []int) {
		if scratch == nil {
			scratch = engine.AcquireWordDiffScratch()
		}
		if otherLineIndex == nil {
			if side == "left" && len(ctx.dstBytes) > 0 {
				otherLineIndex = BuildLineIndex(ctx.dstBytes)
			} else if side == "right" && len(ctx.srcBytes) > 0 {
				otherLineIndex = BuildLineIndex(ctx.srcBytes)
			}
		}
		if side == "left" {
			return lineIndex, otherLineIndex
		}
		return otherLineIndex, lineIndex
	}

	var (
		handled         []bool
		coveredRanges   []byteRange
		childStrUpdates []int
	)
	for i := range actions {
		a := &actions[i]
		if a.Action == "update" && isEligibleStringUpdate(a) &&
			(len(a.ASTNode.Children) > 0 || len(a.DestASTNode.Children) > 0) {
			childStrUpdates = append(childStrUpdates, i)
		}
	}
	if len(childStrUpdates) > 0 {
		handled = make([]bool, len(actions))
		// Process widest strings first so an outer interpolated string covers nested ones.
		slices.SortFunc(childStrUpdates, func(i, j int) int {
			return cmp.Compare(byteRangeWidth(stringActionNodeRef(&actions[j], side)), byteRangeWidth(stringActionNodeRef(&actions[i], side)))
		})
		for _, i := range childStrUpdates {
			handled[i] = true
			a := &actions[i]
			ref := stringActionNodeRef(a, side)
			if ref == nil || isContainedInByteRanges(ref.StartByte, ref.EndByte, coveredRanges, fileBytes) {
				continue
			}
			srcLineIdx, dstLineIdx := ensureWordDiffCtx()
			prevCovered := len(coveredRanges)
			buildStringUpdateSpans(spansByLine, lineIndex, fileBytes, a, actions, side, ctx, srcLineIdx, dstLineIdx, scratch, &coveredRanges)
			if len(coveredRanges) > prevCovered {
				slices.SortFunc(coveredRanges, func(x, y byteRange) int {
					return cmp.Or(cmp.Compare(x.start, y.start), cmp.Compare(x.end, y.end))
				})
			}
		}
	}

	for i := range actions {
		if handled != nil && handled[i] {
			continue
		}
		a := &actions[i]
		switch a.Action {
		case "delete":
			if side == "left" && a.Node != nil {
				if isContainedInByteRanges(a.Node.StartByte, a.Node.EndByte, coveredRanges, fileBytes) {
					continue
				}
				sb, eb := absorbSyntacticDelimiters(fileBytes, a.Node.StartByte, a.Node.EndByte, a.Parent, a.ASTNode, isParentMapped(ctx.mappings, a.ASTNode, side))
				addSpan(spansByLine, lineIndex, fileBytes, sb, eb, "delete", a)
			}

		case "insert":
			if side == "right" && a.Node != nil {
				if isContainedInByteRanges(a.Node.StartByte, a.Node.EndByte, coveredRanges, fileBytes) {
					continue
				}
				sb, eb := absorbSyntacticDelimiters(fileBytes, a.Node.StartByte, a.Node.EndByte, a.Parent, a.ASTNode, isParentMapped(ctx.mappings, a.ASTNode, side))
				addSpan(spansByLine, lineIndex, fileBytes, sb, eb, "insert", a)
			}

		case "update":
			if ref := stringActionNodeRef(a, side); ref != nil && isContainedInByteRanges(ref.StartByte, ref.EndByte, coveredRanges, fileBytes) {
				continue
			}
			if isEligibleStringUpdate(a) {
				srcLineIdx, dstLineIdx := ensureWordDiffCtx()
				buildStringUpdateSpans(spansByLine, lineIndex, fileBytes, a, actions, side, ctx, srcLineIdx, dstLineIdx, scratch, nil)
				continue
			}
			if side == "left" && a.Node != nil {
				addSpan(spansByLine, lineIndex, fileBytes, a.Node.StartByte, a.Node.EndByte, "update", a)
			}
			if side == "right" && a.DestNode != nil {
				addSpan(spansByLine, lineIndex, fileBytes, a.DestNode.StartByte, a.DestNode.EndByte, "update", a)
			}

		case "move":
			if skipNestedMove[i] {
				continue
			}
			// Delimiters (like commas) around moved nodes aren't part of the move itself.
			// Delete them on the left and insert them on the right so they don't get painted as moves.
			if side == "left" && a.Node != nil {
				sb, eb := absorbSyntacticDelimiters(fileBytes, a.Node.StartByte, a.Node.EndByte, a.OldParent, a.ASTNode, isParentMapped(ctx.mappings, a.ASTNode, side))
				if sb < a.Node.StartByte {
					addSpan(spansByLine, lineIndex, fileBytes, sb, a.Node.StartByte, "delete", a)
				}
				addSpan(spansByLine, lineIndex, fileBytes, a.Node.StartByte, a.Node.EndByte, "move", a)
				if eb > a.Node.EndByte {
					addSpan(spansByLine, lineIndex, fileBytes, a.Node.EndByte, eb, "delete", a)
				}
			}
			if side == "right" {
				if dStart, dEnd, ok := actionDestBytes(a); ok {
					sb, eb := absorbSyntacticDelimiters(fileBytes, dStart, dEnd, a.Parent, a.DestASTNode, isParentMapped(ctx.mappings, a.DestASTNode, side))
					if sb < dStart {
						addSpan(spansByLine, lineIndex, fileBytes, sb, dStart, "insert", a)
					}
					addSpan(spansByLine, lineIndex, fileBytes, dStart, dEnd, "move", a)
					if eb > dEnd {
						addSpan(spansByLine, lineIndex, fileBytes, dEnd, eb, "insert", a)
					}
				}
			}
		}
	}

	for _, extra := range extraSpans {
		if (side == "left" && (extra.Action == "delete" || extra.Action == "move")) ||
			(side == "right" && (extra.Action == "insert" || extra.Action == "move")) {
			ref := extra.ActionRef
			if ref != nil && extra.Action == "move" {
				if enc := enclosingMove[ref]; enc != nil {
					ref = enc
				}
			}
			addSpan(spansByLine, lineIndex, fileBytes, extra.StartByte, extra.EndByte, extra.Action, ref)
		}
	}

	var result []HighlightSpan

	lines := slices.Sorted(maps.Keys(spansByLine))

	for _, line := range lines {
		lineSpans := spansByLine[line]
		if len(lineSpans) == 0 {
			continue
		}

		groups := make(map[string][]internalSpan)
		for _, s := range lineSpans {
			groups[s.action] = append(groups[s.action], s)
		}

		var lineMerged []internalSpan
		for _, actStr := range []string{"delete", "insert", "update", "move"} {
			gSpans := groups[actStr]
			if len(gSpans) == 0 {
				continue
			}
			slices.SortFunc(gSpans, func(a, b internalSpan) int {
				return cmp.Or(
					cmp.Compare(a.startCol, b.startCol),
					cmp.Compare(a.endCol, b.endCol),
				)
			})

			curr := gSpans[0]

			for i := 1; i < len(gSpans); i++ {
				next := gSpans[i]

				if next.startCol >= curr.startCol && next.endCol <= curr.endCol {
					if next.actRef != curr.actRef {
						closeTrailingDelimiter(&next, line, lineIndex, fileBytes)
						lineMerged = append(lineMerged, next)
					}
					continue
				}

				canMerge := false
				gap := next.startCol - curr.endCol
				if gap <= maxSpanGap {
					onlyNonChars := true
					if gap > 0 && line < len(lineIndex) {
						lineStart := lineIndex[line]
						gapStart := lineStart + curr.endCol
						gapEnd := lineStart + next.startCol
						if gapStart < len(fileBytes) && gapEnd <= len(fileBytes) {
							gapBytes := fileBytes[gapStart:gapEnd]
							onlyNonChars = isOnlyNonCharacters(gapBytes) &&
								areGapDelimitersBalanced(line, curr, i, gSpans, actStr, lineIndex, fileBytes)
						}
					}

					if onlyNonChars {
						canMerge = canMergeActionSpans(actStr, curr, next)
					}
				}

				if canMerge {
					if next.endCol > curr.endCol {
						// Preserve curr if next is a wider container starting at the same column.
						if curr.startCol == next.startCol && next.actRef != nil && curr.actRef != nil && next.actRef != curr.actRef {
							closeTrailingDelimiter(&curr, line, lineIndex, fileBytes)
							lineMerged = append(lineMerged, curr)
						}

						// Use the wider action reference so larger containers don't lose layering priority.
						if next.actRef != nil && curr.actRef != nil {
							currNodeLen := nodeLen(curr.actRef, side)
							nextNodeLen := nodeLen(next.actRef, side)
							if nextNodeLen > currNodeLen {
								curr.actRef = next.actRef
							}
						}
						curr.endCol = next.endCol
					}
				} else {
					closeTrailingDelimiter(&curr, line, lineIndex, fileBytes)
					lineMerged = append(lineMerged, curr)
					curr = next
				}
			}
			closeTrailingDelimiter(&curr, line, lineIndex, fileBytes)
			lineMerged = append(lineMerged, curr)
		}

		lineMerged = partitionLineSpans(lineMerged, side, lineIndex, fileBytes)
		lineEnd := len(fileBytes)
		if line+1 < len(lineIndex) {
			lineEnd = lineIndex[line+1]
		}
		lineBytes := fileBytes[lineIndex[line]:lineEnd]
		lineMerged = dropBlankMoveSpans(lineMerged, lineBytes)

		slices.SortFunc(lineMerged, func(a, b internalSpan) int {
			return cmp.Or(
				cmp.Compare(a.startCol, b.startCol),
				cmp.Compare(a.endCol, b.endCol),
				cmp.Compare(a.action, b.action),
			)
		})
		lineMerged = mergeWhitespaceGaps(lineMerged, lineBytes)

		for _, mSpan := range lineMerged {
			result = append(result, HighlightSpan{
				Line:       line,
				StartCol:   mSpan.startCol,
				EndCol:     mSpan.endCol,
				Action:     mSpan.action,
				ColorIndex: mSpan.moveColorIndex,
				ActionRef:  mSpan.actRef,
			})
		}
	}

	return result
}

func dropBlankMoveSpans(spans []internalSpan, lineBytes []byte) []internalSpan {
	return slices.DeleteFunc(spans, func(s internalSpan) bool {
		return s.action == "move" && len(bytes.TrimSpace(lineBytes[s.startCol:s.endCol])) == 0
	})
}

// mergeWhitespaceGaps closes 1-3 byte whitespace gaps left when
// dropBlankMoveSpans strips a blank move span between adjacent inserts or deletes.
func mergeWhitespaceGaps(spans []internalSpan, lineBytes []byte) []internalSpan {
	if len(spans) < 2 {
		return spans
	}
	out := spans[:1]
	for _, s := range spans[1:] {
		prev := &out[len(out)-1]
		if (s.action == "insert" || s.action == "delete") && s.action == prev.action {
			if gap := s.startCol - prev.endCol; gap > 0 && gap <= maxSpanGap &&
				prev.endCol >= 0 && s.startCol <= len(lineBytes) &&
				len(bytes.TrimSpace(lineBytes[prev.endCol:s.startCol])) == 0 {
				prev.endCol = s.endCol
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// actionLineCount counts physical lines spanned by an action, trimming trailing whitespace
// so opening braces like "{\n\t" don't count as multiline.
func actionLineCount(act *Action, lineIndex []int, fileBytes []byte, side string) int {
	if act == nil || len(lineIndex) == 0 {
		return 0
	}
	var startByte, endByte uint32
	switch side {
	case "left":
		if act.OrigEndByte > act.OrigStartByte {
			startByte = act.OrigStartByte
			endByte = act.OrigEndByte
		} else if act.Node != nil {
			startByte = act.Node.StartByte
			endByte = act.Node.EndByte
		} else {
			return 0
		}
	case "right":
		if act.DestOrigEndByte > act.DestOrigStartByte {
			startByte = act.DestOrigStartByte
			endByte = act.DestOrigEndByte
		} else if act.DestStartByte != nil && act.DestEndByte != nil {
			startByte = *act.DestStartByte
			endByte = *act.DestEndByte
		} else if act.DestNode != nil {
			startByte = act.DestNode.StartByte
			endByte = act.DestNode.EndByte
		} else {
			return 0
		}
	default:
		return 0
	}

	for endByte > startByte && int(endByte) <= len(fileBytes) && endByte > 0 {
		b := fileBytes[endByte-1]
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' {
			endByte--
		} else {
			break
		}
	}

	sStart, _ := ByteToLineCol(lineIndex, startByte)
	sEnd, endCol := ByteToLineCol(lineIndex, endByte)
	if endCol == 0 && sEnd > sStart {
		sEnd--
	}
	if sEnd < sStart {
		return 0
	}
	return sEnd - sStart + 1
}

func addSpan(spans map[int][]internalSpan, lineIndex []int, fileBytes []byte, startByte, endByte uint32, actStr string, action *Action) {
	ForEachLineSpan(lineIndex, fileBytes, startByte, endByte, func(line, sc, ec int) {
		if line < len(lineIndex) {
			lineStart := lineIndex[line]
			sByte := lineStart + sc
			eByte := lineStart + ec
			if sByte < len(fileBytes) && eByte <= len(fileBytes) {
				if sc > 0 {
					for sByte < eByte && (fileBytes[sByte] == ' ' || fileBytes[sByte] == '\t') {
						sByte++
						sc++
					}
				}
				for eByte > sByte && (fileBytes[eByte-1] == ' ' || fileBytes[eByte-1] == '\t' || fileBytes[eByte-1] == '\r' || fileBytes[eByte-1] == '\n') {
					eByte--
					ec--
				}
			}
		}
		if ec > sc {
			spans[line] = append(spans[line], internalSpan{
				startCol: sc,
				endCol:   ec,
				action:   actStr,
				actRef:   action,
			})
		}
	})
}

// isOnlyNonCharacters reports whether b consists exclusively of ignorable
// gap trivia (spaces, commas) that may be bridged between highlight spans,
// rejecting word tokens, operators, and statement terminators (;).
func isOnlyNonCharacters(b []byte) bool {
	if bytes.ContainsAny(b, "<>=+-*/%!&|^~?;") {
		return false
	}
	for _, c := range b {
		if treesitter.IsWordChar(c) {
			return false
		}
	}
	return true
}

// nestedMoveActions drops inner moves when an outer move already covers them on both sides.
// If an inner piece broke away or got split up, it keeps its own move so both sides stay in sync.
// It returns action indices to skip and a map from skipped inner moves to their enclosing outer move.
func nestedMoveActions(actions []Action) (map[int]bool, map[*Action]*Action) {
	type moveRange struct {
		idx     int
		sStart  uint32
		sEnd    uint32
		dStart  uint32
		dEnd    uint32
		hasDest bool
	}
	type byteInterval struct {
		s uint32
		e uint32
	}

	var moves []moveRange
	var deletes []byteInterval
	var inserts []byteInterval

	for i := range actions {
		a := &actions[i]
		switch a.Action {
		case "delete":
			if a.Node != nil && a.Node.EndByte > a.Node.StartByte {
				deletes = append(deletes, byteInterval{s: a.Node.StartByte, e: a.Node.EndByte})
			}
		case "insert":
			if a.Node != nil && a.Node.EndByte > a.Node.StartByte {
				inserts = append(inserts, byteInterval{s: a.Node.StartByte, e: a.Node.EndByte})
			}
		case "move":
			if a.Node == nil || a.Node.EndByte <= a.Node.StartByte {
				continue
			}
			dStart, dEnd, hasDest := actionDestBytes(a)
			moves = append(moves, moveRange{
				idx:     i,
				sStart:  a.Node.StartByte,
				sEnd:    a.Node.EndByte,
				dStart:  dStart,
				dEnd:    dEnd,
				hasDest: hasDest,
			})
		}
	}

	// Sort by total span size descending so outermost moves are processed first.
	slices.SortFunc(moves, func(a, b moveRange) int {
		aLen := a.sEnd - a.sStart
		if a.hasDest {
			aLen += a.dEnd - a.dStart
		}
		bLen := b.sEnd - b.sStart
		if b.hasDest {
			bLen += b.dEnd - b.dStart
		}
		return cmp.Or(
			cmp.Compare(bLen, aLen),
			cmp.Compare(a.sStart, b.sStart),
		)
	})

	skip := make(map[int]bool)
	enclosing := make(map[*Action]*Action, len(moves))
	var kept []moveRange

	for _, r := range moves {
		var enclosingAct *Action
		for _, k := range kept {
			srcContained := k.sStart <= r.sStart && k.sEnd >= r.sEnd
			dstContained := true
			if k.hasDest && r.hasDest {
				dstContained = k.dStart <= r.dStart && k.dEnd >= r.dEnd
			} else if k.hasDest != r.hasDest {
				dstContained = false
			}

			if srcContained && dstContained {
				// If an inserted or deleted container sits between k and r, it takes precedence
				// over the outer move. Keep r so the container doesn't swallow it.
				hasInterveningDel := slices.ContainsFunc(deletes, func(del byteInterval) bool {
					return del.s <= r.sStart && del.e >= r.sEnd && k.sStart <= del.s && k.sEnd >= del.e
				})
				hasInterveningIns := k.hasDest && r.hasDest && slices.ContainsFunc(inserts, func(ins byteInterval) bool {
					return ins.s <= r.dStart && ins.e >= r.dEnd && k.dStart <= ins.s && k.dEnd >= ins.e
				})

				if !hasInterveningDel && !hasInterveningIns {
					enclosingAct = &actions[k.idx]
					break
				}
			}
		}

		if enclosingAct != nil {
			skip[r.idx] = true
			enclosing[&actions[r.idx]] = enclosingAct
			continue
		}
		kept = append(kept, r)
	}

	return skip, enclosing
}

func nodeRefsEqual(n1, n2 *NodeRef) bool {
	if n1 == n2 {
		return true
	}
	if n1 == nil || n2 == nil {
		return false
	}
	return n1.Tree == n2.Tree && n1.StartByte == n2.StartByte && n1.EndByte == n2.EndByte && n1.Type == n2.Type
}

func isAncestorRef(a, b *NodeRef) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Tree == b.Tree && a.StartByte <= b.StartByte && a.EndByte >= b.EndByte
}

func sharesLineage(n1, n2 *NodeRef) bool {
	return nodeRefsEqual(n1, n2) || isAncestorRef(n1, n2) || isAncestorRef(n2, n1)
}

func actionDestBytes(a *Action) (uint32, uint32, bool) {
	if a == nil {
		return 0, 0, false
	}
	if a.DestStartByte != nil && a.DestEndByte != nil && *a.DestEndByte > *a.DestStartByte {
		return *a.DestStartByte, *a.DestEndByte, true
	}
	if a.DestNode != nil && a.DestNode.EndByte > a.DestNode.StartByte {
		return a.DestNode.StartByte, a.DestNode.EndByte, true
	}
	return 0, 0, false
}

// nodeLen returns the AST byte range of an action on the specified side.
func nodeLen(a *Action, side string) int {
	if a == nil {
		return 0
	}
	if side == "left" {
		if a.OrigEndByte > a.OrigStartByte {
			return int(a.OrigEndByte - a.OrigStartByte)
		}
		if a.Node != nil {
			return int(a.Node.EndByte - a.Node.StartByte)
		}
	} else {
		if a.DestOrigEndByte > a.DestOrigStartByte {
			return int(a.DestOrigEndByte - a.DestOrigStartByte)
		}
		if a.Action == "insert" && a.OrigEndByte > a.OrigStartByte {
			return int(a.OrigEndByte - a.OrigStartByte)
		}
		if dStart, dEnd, ok := actionDestBytes(a); ok {
			return int(dEnd - dStart)
		}
		if a.Node != nil {
			return int(a.Node.EndByte - a.Node.StartByte)
		}
	}
	return 0
}

// spanASTLength returns the AST byte range for a span on the given side.
// Falls back to column width when no AST node is attached so spans can still be compared.
func spanASTLength(sp internalSpan, side string) int {
	if n := nodeLen(sp.actRef, side); n > 0 {
		return n
	}
	return sp.endCol - sp.startCol
}

// parseSpanActionPriority assigns tiebreaker priorities when two spans have identical AST lengths.
// Higher values win: move_update (5) > update (4) > move (3) > insert (2) > delete (1).
func parseSpanActionPriority(act string) int {
	switch act {
	case "move_update":
		return 5
	case "update":
		return 4
	case "move":
		return 3
	case "insert":
		return 2
	case "delete":
		return 1
	default:
		return 0
	}
}

// MaxUngroupedHighlightLines is how many lines a standalone move can span before
// dropping its contrasting color (slot 1 / Magenta) and falling back to Cyan (slot 0).
const MaxUngroupedHighlightLines = 3

// ResolveMoveColor picks the color slot for a move. Standalone moves keep slot 1
// (Magenta) up to 3 lines; larger ungrouped blocks collapse to slot 0 (Cyan).
// Grouped moves keep whatever color AssignMoveColors picked.
func ResolveMoveColor(act *Action, lineCount int) int {
	if act == nil {
		return 0
	}
	if act.GroupID == "" && (act.Subtree == nil || !*act.Subtree) && lineCount > MaxUngroupedHighlightLines {
		return 0
	}
	return act.MoveColorIndex
}

// partitionLineSpans resolves cross-action overlaps for a single line's spans.
func partitionLineSpans(spans []internalSpan, side string, lineIndex []int, fileBytes []byte) []internalSpan {
	resolveMoveColor := func(act *Action) int {
		lineCount := 0
		if act != nil {
			lineCount = max(act.SrcLineCount, act.DstLineCount)
		}
		if lineCount == 0 && len(lineIndex) > 0 {
			lineCount = actionLineCount(act, lineIndex, fileBytes, side)
		}
		return ResolveMoveColor(act, lineCount)
	}

	if len(spans) == 0 {
		return spans
	}
	if len(spans) == 1 {
		if spans[0].action == "move" {
			spans[0].moveColorIndex = resolveMoveColor(spans[0].actRef)
		}
		return spans
	}

	var hasOverlap bool
checkOverlap:
	for i := range len(spans) {
		for j := i + 1; j < len(spans); j++ {
			if spans[i].startCol < spans[j].endCol && spans[j].startCol < spans[i].endCol {
				hasOverlap = true
				break checkOverlap
			}
		}
	}
	if !hasOverlap {
		for i := range spans {
			if spans[i].action == "move" {
				spans[i].moveColorIndex = resolveMoveColor(spans[i].actRef)
			}
		}
		return spans
	}

	boundaries := make(map[int]struct{})
	for _, sp := range spans {
		boundaries[sp.startCol] = struct{}{}
		boundaries[sp.endCol] = struct{}{}
	}
	sortedBounds := slices.Sorted(maps.Keys(boundaries))

	var segments []internalSpan
	for i := range len(sortedBounds) - 1 {
		segStart := sortedBounds[i]
		segEnd := sortedBounds[i+1]
		if segStart >= segEnd {
			continue
		}

		var (
			winner   *internalSpan
			moveSpan *internalSpan
		)
		for j := range spans {
			sp := &spans[j]
			if sp.startCol <= segStart && sp.endCol >= segEnd {
				if sp.action == "move" {
					if moveSpan == nil || spanASTLength(*sp, side) < spanASTLength(*moveSpan, side) {
						moveSpan = sp
					}
				}
				if winner == nil {
					winner = sp
					continue
				}
				wAstLen := spanASTLength(*winner, side)
				sAstLen := spanASTLength(*sp, side)
				candWidth := sp.endCol - sp.startCol
				wCandWidth := winner.endCol - winner.startCol
				if sAstLen < wAstLen ||
					(sAstLen == wAstLen && candWidth < wCandWidth) ||
					(sAstLen == wAstLen && candWidth == wCandWidth && parseSpanActionPriority(sp.action) > parseSpanActionPriority(winner.action)) {
					winner = sp
				}
			}
		}
		if winner != nil {
			action := winner.action
			colorIdx := 0
			if action == "move" {
				colorIdx = resolveMoveColor(winner.actRef)
			} else if action == "update" && moveSpan != nil {
				action = "move_update"
				colorIdx = resolveMoveColor(moveSpan.actRef)
			}
			segments = append(segments, internalSpan{
				startCol:       segStart,
				endCol:         segEnd,
				action:         action,
				actRef:         winner.actRef,
				moveColorIndex: colorIdx,
			})
		}
	}

	if len(segments) == 0 {
		return spans
	}
	var coalesced []internalSpan
	cur := segments[0]
	for i := 1; i < len(segments); i++ {
		canCoalesce := segments[i].action == cur.action && segments[i].startCol == cur.endCol
		if canCoalesce && (cur.action == "move" || cur.action == "move_update") {
			// Don't merge move segments across different actions or color slots.
			if cur.actRef != segments[i].actRef || cur.moveColorIndex != segments[i].moveColorIndex {
				canCoalesce = false
			}
		}
		if canCoalesce {
			cur.endCol = segments[i].endCol
		} else {
			coalesced = append(coalesced, cur)
			cur = segments[i]
		}
	}
	coalesced = append(coalesced, cur)
	return coalesced
}

// absorbSyntacticDelimiters expands a span to cover adjacent member connectors
// (., ->, ::) or sequence commas so punctuation doesn't get left unhighlighted.
func absorbSyntacticDelimiters(fileBytes []byte, startByte, endByte uint32, parent *NodeRef, node *treesitter.ASTNode, parentMapped bool) (uint32, uint32) {
	if parent == nil || len(fileBytes) == 0 {
		return startByte, endByte
	}
	// Comments are trivia, so don't expand them onto adjacent commas, operators, or case colons.
	if node.IsComment() {
		return startByte, endByte
	}
	if startByte >= endByte {
		return startByte, endByte
	}
	if startByte < parent.StartByte || endByte > parent.EndByte {
		return startByte, endByte
	}
	fileLen := uint32(len(fileBytes))
	if startByte > fileLen || endByte > fileLen {
		return startByte, endByte
	}
	parentEnd := parent.EndByte
	if parentEnd > fileLen {
		parentEnd = fileLen
	}

	absorbedTrailing := false
	hasTrailingTrivia := false
	isSlice := rules.IsSlice(parent.Type)
	if node != nil {
		if r := rules.Get(node.GetLanguage()); r != nil {
			isSlice = r.IsSlice(parent.Type)
		}
	}
	preserveSliceColons := isSlice && parentMapped

	// Prefer CST trivia so comments between code and punctuation don't get swallowed.
	if node != nil {
		if trivia := node.SyntaxTrivia(); trivia != nil && trivia.TrailingEnd > trivia.TrailingStart {
			hasTrailingTrivia = true
			tStart := min(trivia.TrailingStart, parentEnd)
			tEnd := min(trivia.TrailingEnd, parentEnd)
			// Skip ":" when the parent slice node survives on the other side.
			skipSliceColon := preserveSliceColons && tStart < parentEnd && tEnd == tStart+1 && fileBytes[tStart] == ':'
			if !skipSliceColon && tEnd > tStart && tStart >= endByte {
				isOnlyWS := true
				for i := endByte; i < tStart; i++ {
					b := fileBytes[i]
					if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
						isOnlyWS = false
						break
					}
				}
				if isOnlyWS {
					endByte = tEnd
					absorbedTrailing = true
					if rules.IsDelimitedContainer(parent.Type) {
						for endByte < parentEnd && (fileBytes[endByte] == ' ' || fileBytes[endByte] == '\t') {
							endByte++
						}
					}
				}
			}
		}
	}

	// Fall back to scanning member operators (., ->, ::) so chained access doesn't leave dangling dots.
	if !absorbedTrailing && endByte < parentEnd {
		if !preserveSliceColons && endByte+2 <= parentEnd && fileBytes[endByte] == ':' && fileBytes[endByte+1] == ':' {
			endByte += 2
		} else if endByte+2 <= parentEnd && fileBytes[endByte] == '-' && fileBytes[endByte+1] == '>' {
			endByte += 2
		} else if fileBytes[endByte] == '.' {
			notNextDot := (endByte+1 >= fileLen || fileBytes[endByte+1] != '.')
			notPrevDot := (endByte == 0 || fileBytes[endByte-1] != '.')
			if notNextDot && notPrevDot {
				endByte++
			}
		}
	}

	if startByte > parent.StartByte {
		if !preserveSliceColons && startByte >= parent.StartByte+2 && fileBytes[startByte-2] == ':' && fileBytes[startByte-1] == ':' {
			startByte -= 2
		} else if startByte >= parent.StartByte+2 && fileBytes[startByte-2] == '-' && fileBytes[startByte-1] == '>' {
			startByte -= 2
		} else if fileBytes[startByte-1] == '.' {
			notPrevDot := (startByte < 2 || fileBytes[startByte-2] != '.')
			notNextDot := (startByte >= fileLen || fileBytes[startByte] != '.')
			if notPrevDot && notNextDot {
				startByte--
			}
		}
	}

	// Delimited containers: grab adjacent commas so deleting an element cleans up its separator.
	if rules.IsDelimitedContainer(parent.Type) {
		// Trailing comma fallback: eat the comma after the item if CST trivia didn't already catch it.
		if !absorbedTrailing && endByte < parentEnd {
			idx := endByte
			for idx < parentEnd && (fileBytes[idx] == ' ' || fileBytes[idx] == '\t') {
				idx++
			}
			if idx < parentEnd && fileBytes[idx] == ',' {
				idx++
				for idx < parentEnd && (fileBytes[idx] == ' ' || fileBytes[idx] == '\t') {
					idx++
				}
				endByte = idx
				absorbedTrailing = true
			}
		}

		// Leading comma: if this is the last element, absorb the preceding comma so we don't leave a trailing separator.
		if !absorbedTrailing && !hasTrailingTrivia && startByte > parent.StartByte {
			idx := startByte
			for idx > parent.StartByte && (fileBytes[idx-1] == ' ' || fileBytes[idx-1] == '\t') {
				idx--
			}
			if idx > parent.StartByte && fileBytes[idx-1] == ',' {
				idx--
				startByte = idx
			}
		}
	}

	// When a switch or match pattern changes, pull in the arrow or colon so it renders as a single edit.
	if !absorbedTrailing && rules.IsCaseClause(parent.Type) {
		if endByte < parentEnd {
			idx := endByte
			for idx < parentEnd && (fileBytes[idx] == ' ' || fileBytes[idx] == '\t') {
				idx++
			}
			matched := false
			if idx+2 <= parentEnd && fileBytes[idx] == '=' && fileBytes[idx+1] == '>' {
				idx += 2
				matched = true
			} else if idx+2 <= parentEnd && fileBytes[idx] == '-' && fileBytes[idx+1] == '>' {
				idx += 2
				matched = true
			} else if idx < parentEnd && fileBytes[idx] == ':' {
				idx++
				matched = true
			}
			if matched {
				for idx < parentEnd && (fileBytes[idx] == ' ' || fileBytes[idx] == '\t') {
					idx++
				}
				endByte = idx
			}
		}
	}

	return startByte, endByte
}

var (
	parenOpenSeq    = []byte("(")
	parenCloseSeq   = []byte(")")
	bracketOpenSeq  = []byte("[")
	bracketCloseSeq = []byte("]")
	braceOpenSeq    = []byte("{")
	braceCloseSeq   = []byte("}")
)

// closeTrailingDelimiter expands s to include matching closing brackets or parentheses
// when s contains unclosed opening delimiters.
func closeTrailingDelimiter(s *internalSpan, line int, lineIndex []int, fileBytes []byte) {
	if line >= len(lineIndex) {
		return
	}
	lineStart := lineIndex[line]
	sByte := lineStart + s.startCol
	eByte := lineStart + s.endCol
	if sByte >= eByte || sByte < 0 || eByte >= len(fileBytes) {
		return
	}
	for sByte < len(fileBytes) && eByte < len(fileBytes) {
		sub := fileBytes[sByte:eByte]
		nextChar := fileBytes[eByte]
		if nextChar == ')' && bytes.Count(sub, parenOpenSeq) > bytes.Count(sub, parenCloseSeq) {
			s.endCol++
			eByte++
		} else if nextChar == ']' && bytes.Count(sub, bracketOpenSeq) > bytes.Count(sub, bracketCloseSeq) {
			s.endCol++
			eByte++
		} else if nextChar == '}' && bytes.Count(sub, braceOpenSeq) > bytes.Count(sub, braceCloseSeq) {
			s.endCol++
			eByte++
		} else {
			break
		}
	}
}

// canMergeActionSpans checks whether two adjacent spans of the same action type can be merged.
func canMergeActionSpans(actStr string, curr, next internalSpan) bool {
	if actStr != "update" && actStr != "move" {
		return true
	}
	if curr.actRef == nil || next.actRef == nil || curr.isSubWord || next.isSubWord {
		return false
	}
	if curr.actRef.MoveColorIndex != next.actRef.MoveColorIndex {
		return false
	}
	if curr.actRef.GroupID != "" && curr.actRef.GroupID == next.actRef.GroupID {
		return true
	}
	if actStr == "update" {
		return sharesLineage(curr.actRef.Parent, next.actRef.Parent)
	}
	return sharesLineage(curr.actRef.Parent, next.actRef.Parent) &&
		sharesLineage(curr.actRef.OldParent, next.actRef.OldParent)
}

// areGapDelimitersBalanced checks whether merging across the gap keeps brackets
// balanced on the line.
// We only bridge an opening bracket if the merge chain covers everything through
// its matching closing bracket, and we only bridge a closing bracket if curr
// already opened it.
func areGapDelimitersBalanced(
	line int,
	curr internalSpan,
	nextIdx int,
	gSpans []internalSpan,
	actStr string,
	lineIndex []int,
	fileBytes []byte,
) bool {
	if line >= len(lineIndex) || nextIdx >= len(gSpans) {
		return true
	}
	lineStart := lineIndex[line]
	lineEnd := len(fileBytes)
	if line+1 < len(lineIndex) {
		lineEnd = min(lineEnd, lineIndex[line+1])
	}

	next := gSpans[nextIdx]
	gapStart := lineStart + curr.endCol
	gapEnd := lineStart + next.startCol
	if gapStart < 0 || gapEnd > lineEnd || gapStart >= gapEnd {
		return true
	}
	gapBytes := fileBytes[gapStart:gapEnd]
	if !bytes.ContainsAny(gapBytes, "()[]{}") {
		return true
	}

	sByte := max(lineStart+curr.startCol, lineStart)
	maxClosePos := -1

	for pos := gapStart; pos < gapEnd; pos++ {
		ch := fileBytes[pos]
		switch ch {
		case ')', ']', '}':
			var openSeq, closeSeq []byte
			switch ch {
			case ')':
				openSeq, closeSeq = parenOpenSeq, parenCloseSeq
			case ']':
				openSeq, closeSeq = bracketOpenSeq, bracketCloseSeq
			case '}':
				openSeq, closeSeq = braceOpenSeq, braceCloseSeq
			}
			sub := fileBytes[sByte:pos]
			if bytes.Count(sub, openSeq) <= bytes.Count(sub, closeSeq) {
				return false
			}
		case '(', '[', '{':
			var closeChar byte
			switch ch {
			case '(':
				closeChar = ')'
			case '[':
				closeChar = ']'
			case '{':
				closeChar = '}'
			}
			depth := 1
			closePos := -1
			for p := pos + 1; p < lineEnd; p++ {
				if fileBytes[p] == ch {
					depth++
				} else if fileBytes[p] == closeChar {
					depth--
					if depth == 0 {
						closePos = p
						break
					}
				}
			}
			if closePos < 0 {
				return false
			}
			maxClosePos = max(maxClosePos, closePos)
		}
	}

	if maxClosePos < 0 {
		return true
	}

	sim := internalSpan{
		startCol: curr.startCol,
		endCol:   max(curr.endCol, next.endCol),
		action:   actStr,
		actRef:   next.actRef,
	}
	closeTrailingDelimiter(&sim, line, lineIndex, fileBytes)

	for k := nextIdx + 1; k < len(gSpans); k++ {
		if lineStart+sim.endCol > maxClosePos {
			return true
		}
		cand := gSpans[k]
		if cand.endCol <= sim.endCol {
			continue
		}
		if cand.startCol > sim.endCol {
			kGap := cand.startCol - sim.endCol
			if kGap > maxSpanGap {
				break
			}
			kGapStart := lineStart + sim.endCol
			kGapEnd := lineStart + cand.startCol
			if kGapStart < 0 || kGapEnd > lineEnd {
				break
			}
			if !isOnlyNonCharacters(fileBytes[kGapStart:kGapEnd]) || !canMergeActionSpans(actStr, sim, cand) {
				break
			}
		}
		sim.endCol = cand.endCol
		sim.actRef = cand.actRef
		closeTrailingDelimiter(&sim, line, lineIndex, fileBytes)
	}

	return lineStart+sim.endCol > maxClosePos
}

type byteRange struct {
	start uint32
	end   uint32
}

func stringActionNodeRef(a *Action, side string) *NodeRef {
	if a == nil {
		return nil
	}
	if side == "left" {
		return a.Node
	}
	return a.DestNode
}

func byteRangeWidth(ref *NodeRef) uint32 {
	if ref == nil || ref.EndByte < ref.StartByte {
		return 0
	}
	return ref.EndByte - ref.StartByte
}

func isContainedInByteRanges(start, end uint32, ranges []byteRange, fileBytes []byte) bool {
	if end <= start || len(ranges) == 0 {
		return false
	}
	pos := start
	for _, r := range ranges {
		if r.end <= pos {
			continue
		}
		if r.start > pos {
			// Allow line-break-only gaps between per-line covered ranges so
			// multi-line children are suppressed without bridging uncovered lines.
			if int(r.start) > len(fileBytes) || !isOnlyLineBreaks(fileBytes[pos:r.start]) {
				return false
			}
		}
		if r.end >= end {
			return true
		}
		pos = r.end
	}
	return false
}

func isOnlyLineBreaks(b []byte) bool {
	for _, c := range b {
		if c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

func recordCoveredRange(covered *[]byteRange, start, end uint32) {
	if covered != nil && end > start {
		*covered = append(*covered, byteRange{start: start, end: end})
	}
}

func isEligibleStringUpdate(a *Action) bool {
	if a == nil || a.ASTNode == nil || a.DestASTNode == nil {
		return false
	}
	srcNode := a.ASTNode
	dstNode := a.DestASTNode
	r := rules.Get(srcNode.GetLanguage())
	return r != nil &&
		r.IsString(srcNode.Type) &&
		r.IsString(dstNode.Type)
}

func hasMultilineStringUpdate(actions []Action) bool {
	for i := range actions {
		a := &actions[i]
		if a.Action == "update" && isEligibleStringUpdate(a) {
			if a.ASTNode.StartRow != a.ASTNode.EndRow || a.DestASTNode.StartRow != a.DestASTNode.EndRow {
				return true
			}
		}
	}
	return false
}

func hasEnclosingMove(a *Action, actions []Action, side string) bool {
	if a == nil {
		return false
	}
	for i := range actions {
		m := &actions[i]
		if m.Action != "move" {
			continue
		}
		if side == "left" && a.Node != nil && m.Node != nil {
			if m.Node.StartByte <= a.Node.StartByte && m.Node.EndByte >= a.Node.EndByte {
				return true
			}
		} else if side == "right" && a.DestNode != nil {
			if dStart, dEnd, ok := actionDestBytes(m); ok {
				if dStart <= a.DestNode.StartByte && dEnd >= a.DestNode.EndByte {
					return true
				}
			}
		}
	}
	return false
}

func sliceNodeText(fileBytes []byte, node *treesitter.ASTNode, fallback string) string {
	if node != nil && len(fileBytes) > 0 && node.StartByte <= node.EndByte && int(node.EndByte) <= len(fileBytes) {
		return string(fileBytes[node.StartByte:node.EndByte])
	}
	return fallback
}

func lineClippedNodeRange(lineIndex []int, fileBytes []byte, line int, nodeStartByte, nodeEndByte uint32) (startCol, endCol int, textBytes []byte) {
	if line < 0 || line >= len(lineIndex) || len(fileBytes) == 0 {
		return 0, 0, nil
	}
	lineStart := lineIndex[line]
	lineEnd := len(fileBytes)
	if line+1 < len(lineIndex) {
		lineEnd = lineIndex[line+1]
	}
	for lineEnd > lineStart && (fileBytes[lineEnd-1] == '\n' || fileBytes[lineEnd-1] == '\r') {
		lineEnd--
	}
	clipStart := max(lineStart, int(nodeStartByte))
	clipEnd := min(lineEnd, int(nodeEndByte))
	if clipEnd <= clipStart {
		return 0, 0, nil
	}
	return clipStart - lineStart, clipEnd - lineStart, fileBytes[clipStart:clipEnd]
}

func addSubWordSpan(spansByLine map[int][]internalSpan, lineIndex []int, startByte, endByte uint32, actStr string, actRef *Action) {
	if endByte <= startByte || len(lineIndex) == 0 {
		return
	}
	line, sc := ByteToLineCol(lineIndex, startByte)
	ec := sc + int(endByte-startByte)
	if ec > sc {
		spansByLine[line] = append(spansByLine[line], internalSpan{
			startCol:  sc,
			endCol:    ec,
			action:    actStr,
			actRef:    actRef,
			isSubWord: true,
		})
	}
}

func buildStringUpdateSpans(
	spansByLine map[int][]internalSpan,
	lineIndex []int,
	fileBytes []byte,
	a *Action,
	actions []Action,
	side string,
	ctx highlightBuildContext,
	srcLineIdx []int,
	dstLineIdx []int,
	scratch *engine.WordDiffScratch,
	covered *[]byteRange,
) {
	nodeRef := stringActionNodeRef(a, side)
	if nodeRef == nil {
		return
	}

	srcNode := a.ASTNode
	dstNode := a.DestASTNode
	isMoved := hasEnclosingMove(a, actions, side)

	// Single-line strings can be diffed directly without line alignment.
	if srcNode.StartRow == srcNode.EndRow && dstNode.StartRow == dstNode.EndRow {
		srcText := sliceNodeText(ctx.srcBytes, srcNode, a.OldValue)
		dstText := sliceNodeText(ctx.dstBytes, dstNode, a.NewValue)
		ops := scratch.Diff(srcText, dstText)

		if scratch.CircuitBreakerTripped() || (isMoved && !scratch.HasMatchedTokens()) || (len(ops) == 0 && srcText != dstText) {
			addSpan(spansByLine, lineIndex, fileBytes, nodeRef.StartByte, nodeRef.EndByte, "update", a)
			return
		}

		for _, op := range ops {
			if side == "left" && op.Action != "insert" {
				sb := nodeRef.StartByte + uint32(op.SrcStart)
				eb := nodeRef.StartByte + uint32(op.SrcEnd)
				addSubWordSpan(spansByLine, lineIndex, sb, eb, op.Action, a)
			} else if side == "right" && op.Action != "delete" {
				sb := nodeRef.StartByte + uint32(op.DstStart)
				eb := nodeRef.StartByte + uint32(op.DstEnd)
				addSubWordSpan(spansByLine, lineIndex, sb, eb, op.Action, a)
			}
		}
		recordCoveredRange(covered, nodeRef.StartByte, nodeRef.EndByte)
		return
	}

	// Multi-line strings need line alignment so unchanged lines stay unhighlighted.
	if len(ctx.alignment) == 0 || len(ctx.srcBytes) == 0 || len(ctx.dstBytes) == 0 || len(srcLineIdx) == 0 || len(dstLineIdx) == 0 {
		addSpan(spansByLine, lineIndex, fileBytes, nodeRef.StartByte, nodeRef.EndByte, "update", a)
		return
	}

	for _, pair := range ctx.alignment {
		leftIn := pair.LeftLine >= int(srcNode.StartRow) && pair.LeftLine <= int(srcNode.EndRow)
		rightIn := pair.RightLine >= int(dstNode.StartRow) && pair.RightLine <= int(dstNode.EndRow)
		if !leftIn && !rightIn {
			continue
		}

		if leftIn && rightIn {
			sCol, sEndCol, sBytes := lineClippedNodeRange(srcLineIdx, ctx.srcBytes, pair.LeftLine, srcNode.StartByte, srcNode.EndByte)
			dCol, dEndCol, dBytes := lineClippedNodeRange(dstLineIdx, ctx.dstBytes, pair.RightLine, dstNode.StartByte, dstNode.EndByte)
			activeLine, activeCol, activeEndCol := pair.LeftLine, sCol, sEndCol
			if side == "right" {
				activeLine, activeCol, activeEndCol = pair.RightLine, dCol, dEndCol
			}
			var clipStart, clipEnd uint32
			if activeLine >= 0 && activeLine < len(lineIndex) && activeEndCol > activeCol {
				clipStart = uint32(lineIndex[activeLine] + activeCol)
				clipEnd = uint32(lineIndex[activeLine] + activeEndCol)
			}
			if bytes.Equal(sBytes, dBytes) {
				recordCoveredRange(covered, clipStart, clipEnd)
				continue
			}

			ops := scratch.Diff(string(sBytes), string(dBytes))
			if scratch.CircuitBreakerTripped() || (isMoved && !scratch.HasMatchedTokens()) || len(ops) == 0 {
				if side == "left" && sEndCol > sCol {
					spansByLine[pair.LeftLine] = append(spansByLine[pair.LeftLine], internalSpan{
						startCol: sCol,
						endCol:   sEndCol,
						action:   "update",
						actRef:   a,
					})
				} else if side == "right" && dEndCol > dCol {
					spansByLine[pair.RightLine] = append(spansByLine[pair.RightLine], internalSpan{
						startCol: dCol,
						endCol:   dEndCol,
						action:   "update",
						actRef:   a,
					})
				}
				continue
			}

			if side == "left" {
				for _, op := range ops {
					if op.Action == "insert" {
						continue
					}
					sc := sCol + op.SrcStart
					ec := sCol + op.SrcEnd
					if ec > sc {
						spansByLine[pair.LeftLine] = append(spansByLine[pair.LeftLine], internalSpan{
							startCol:  sc,
							endCol:    ec,
							action:    op.Action,
							actRef:    a,
							isSubWord: true,
						})
					}
				}
			} else if side == "right" {
				for _, op := range ops {
					if op.Action == "delete" {
						continue
					}
					sc := dCol + op.DstStart
					ec := dCol + op.DstEnd
					if ec > sc {
						spansByLine[pair.RightLine] = append(spansByLine[pair.RightLine], internalSpan{
							startCol:  sc,
							endCol:    ec,
							action:    op.Action,
							actRef:    a,
							isSubWord: true,
						})
					}
				}
			}
			recordCoveredRange(covered, clipStart, clipEnd)
			continue
		}

		if leftIn && side == "left" {
			sCol, sEndCol, _ := lineClippedNodeRange(srcLineIdx, ctx.srcBytes, pair.LeftLine, srcNode.StartByte, srcNode.EndByte)
			if sEndCol > sCol {
				spansByLine[pair.LeftLine] = append(spansByLine[pair.LeftLine], internalSpan{
					startCol:  sCol,
					endCol:    sEndCol,
					action:    "delete",
					actRef:    a,
					isSubWord: true,
				})
				if pair.LeftLine >= 0 && pair.LeftLine < len(lineIndex) {
					recordCoveredRange(covered, uint32(lineIndex[pair.LeftLine]+sCol), uint32(lineIndex[pair.LeftLine]+sEndCol))
				}
			}
		} else if rightIn && side == "right" {
			dCol, dEndCol, _ := lineClippedNodeRange(dstLineIdx, ctx.dstBytes, pair.RightLine, dstNode.StartByte, dstNode.EndByte)
			if dEndCol > dCol {
				spansByLine[pair.RightLine] = append(spansByLine[pair.RightLine], internalSpan{
					startCol:  dCol,
					endCol:    dEndCol,
					action:    "insert",
					actRef:    a,
					isSubWord: true,
				})
				if pair.RightLine >= 0 && pair.RightLine < len(lineIndex) {
					recordCoveredRange(covered, uint32(lineIndex[pair.RightLine]+dCol), uint32(lineIndex[pair.RightLine]+dEndCol))
				}
			}
		}
	}
}
