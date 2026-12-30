---
title: Colors & Moves
description: All five semantic colors, the 2-color move system, and directional move badges.
---

# Colors & Moves

`diffm` uses five semantic colors to tell you *what* kind of change happened at a glance: deletions, additions, in-place updates, and two colors for moved code.

| Color | Meaning |
| :--- | :--- |
| **Red** | Deleted code |
| **Green** | Added code |
| **Yellow** | In-place update (bold yellow, or bold italic yellow inside a moved block) |
| **Cyan** | Primary moved code |
| **Magenta** | Alternating moved code (when nearby or swapped blocks move independently) |

## Additions and deletions (Green & Red)

When you add or remove parameters, expressions, or statements without moving anything from elsewhere in the file, `diffm` highlights them in **green** (inserted) and **red** (deleted).

```diffm lang=go cmd="diffm before.go after.go"
package auth

func checkToken(token string) bool {
	if token == "legacy" {
		return true
	}
	if len(token) < 8 {
		return false
	}
	return verifySignature(token)
}
===
package auth

func checkToken(token string, allowGuest bool) bool {
	if allowGuest {
		return true
	}
	if len(token) < 8 {
		return false
	}
	return verifySignature(token)
}
```

## In-place updates (Yellow)

When a node stays in the same structural spot (like changing a literal, renaming a variable, or swapping an operator), only the changed token lights up in **yellow**. The rest of the line stays plain context.

```diffm lang=go cmd="diffm before.go after.go"
package config

func defaultTimeout() int {
	retries := 3
	timeoutSec := 10
	return retries * timeoutSec
}
===
package config

func defaultTimeout() int {
	retries := 5
	timeoutSec := 30
	return retries * timeoutSec
}
```

Here, `3` → `5` and `10` → `30` are highlighted in yellow, while `retries :=` and `timeoutSec :=` stay quiet.

## Moves with inline edits (Cyan + Yellow)

Code rarely moves without a tweak or two. When you move a block *and* edit something inside it, `diffm` colors the moved structure **cyan** and highlights the edited tokens inside it in **yellow** (bold italic yellow in your terminal).

```diffm lang=go cmd="diffm before.go after.go"
package handler

func processOrder(ctx Context, req OrderReq) error {
	items := loadItems(req.ID)
	total := calcTotal(items)
	if !req.HasToken() {
		logWarn("missing token", req.ID)
		return ErrUnauthorized
	}
	return chargeCard(ctx, total)
}
===
package handler

func processOrder(ctx Context, req OrderReq) error {
	if !req.HasAuthToken() {
		logWarn("unauthorized", req.ID)
		return ErrUnauthorized
	}
	items := loadItems(req.ID)
	total := calcTotal(items)
	return chargeCard(ctx, total)
}
```

The `if !req.HasToken()` guard moved up from line 6 to line 4 in **cyan**, while `HasToken` → `HasAuthToken` and `"missing token"` → `"unauthorized"` stand out in **yellow**.

## Moves with additions and deletions

You can also add or delete code inside a moved block without losing move tracking. The moved shell stays **cyan**, while added tokens or lines show in **green** and removed ones show in **red**:

```diffm lang=go cmd="diffm before.go after.go"
package report

func buildReport(rows []Row) string {
	if len(rows) == 0 {
		logDebug("empty rows")
		return "empty"
	}
	header := defaultHeader()
	summary := summarize(rows)
	body := formatRows(rows)
	return header + "\n" + summary + "\n" + body
}
===
package report

func buildReport(rows []Row, title string) string {
	header := defaultHeader()
	summary := summarize(rows)
	body := formatRows(rows)
	if len(rows) == 0 {
		return formatEmpty(title)
	}
	return header + "\n" + summary + "\n" + body
}
```

The `if len(rows) == 0` guard moved down to line 7 in **cyan**. Inside it, `logDebug("empty rows")` and `"empty"` are **red**, while `, title string` and `formatEmpty(title)` are **green**.

## The 2-color move system (Cyan & Magenta)

`diffm` uses two move colors (**cyan** and **magenta**) based on how moves interact and change.

### Alternating colors (Cyan + Magenta)

When two moves swap order, diverge from nearby lines, or converge within 2 lines of each other, `diffm` gives one **cyan** and the other **magenta** so you can track each block cleanly:

```diffm lang=go cmd="diffm before.go after.go"
package pipeline

func run() {
	validate()
	parse()
	save()
}
===
package pipeline

func run() {
	save()
	parse()
	validate()
}
```

Because `validate()` and `save()` flipped order within 2 lines of each other, `save()` is **cyan** and `validate()` is **magenta**.

### Same color for co-moving siblings

Siblings that move together in the same relative order share one group and one color (the largest group gets **cyan**). A moved block also inherits its enclosing function's color:

```diffm lang=go cmd="diffm before.go after.go"
package handler

func process(req Request) Response {
	user := loadUser(req.UserID)
	perms := loadPerms(user)
	if !perms.CanWrite {
		return forbidden()
	}
	if req.DryRun {
		return ok()
	}
	auditLog(req.ID)
	metricsInc("process")
	return save(req)
}
===
package handler

func process(req Request) Response {
	auditLog(req.ID)
	metricsInc("process")
	user := loadUser(req.UserID)
	perms := loadPerms(user)
	if !perms.CanWrite {
		return forbidden()
	}
	if req.DryRun {
		return ok()
	}
	return save(req)
}
```

`auditLog(req.ID)` and `metricsInc("process")` moved together from lines 12–13 up to lines 4–5 in the same order, so they share **cyan**. Notice also that `auditLog` gets the `→ L4` / `↳ L12` badge while `metricsInc` omits it.

### Large standalone moves

A single ungrouped move defaults to **cyan**:

```diffm lang=go cmd="diffm before.go after.go"
package server

func handle(req Request) Response {
	if !req.Valid() {
		logInvalid(req)
		return badRequest()
	}
	user := loadUser(req.UserID)
	perms := loadPerms(user)
	recordMetric(req.Path)
	return ok()
}
===
package server

func handle(req Request) Response {
	user := loadUser(req.UserID)
	perms := loadPerms(user)
	recordMetric(req.Path)
	if !req.Valid() {
		logInvalid(req)
		return badRequest()
	}
	return ok()
}
```

The 4-line `if !req.Valid()` block moved down on its own, so it renders in **cyan**.

### Moving out of a moved block

When a block moves *out* of a larger moved function (diverging from the same source lines), `diffm` colors the outer function **cyan** and the extracted block **magenta**:

```diffm lang=go cmd="diffm before.go after.go"
package order

func processOrder(o Order) error {
	if o.DryRun {
		logAudit(o)
		return nil
	}
	validateOrder(o)
	applyDiscount(o)
	reserveStock(o)
	chargeCard(o)
	return sendReceipt(o)
}

func cancelOrder(o Order) error {
	return markCanceled(o)
}

func refundOrder(o Order) error {
	return issueRefund(o)
}
===
package order

func cancelOrder(o Order) error {
	if o.DryRun {
		logAudit(o)
		return nil
	}
	return markCanceled(o)
}

func refundOrder(o Order) error {
	return issueRefund(o)
}

func processOrder(o Order) error {
	validateOrder(o)
	applyDiscount(o)
	reserveStock(o)
	chargeCard(o)
	return sendReceipt(o)
}
```

`processOrder` moved down to line 15 in **cyan** (`→ L15` / `↳ L3`), while `if o.DryRun` split out into `cancelOrder` in **magenta**.

## Directional move badges

Moved lines show a dim badge at the end of the line in the move's color: `→ L11` (moved *to* line 11) on the old side, and `↳ L3` (moved *from* line 3) on the new side.

To avoid clutter, `diffm` hides badges in three cases:

| Case | Behavior |
| :--- | :--- |
| **Nearby move** | Hidden when source and destination are within 15 aligned rows in the same hunk |
| **Flat sibling run** | Shown only on the first statement in a group (like `auditLog` above) |
| **Nested child** | Hidden on inner blocks when the enclosing parent move already has a badge |

Pass `--annotations=false` to turn off move badges completely.

## Reading a real refactor

Toy swaps only get you so far. Real refactors mix red, green, and cyan on the same lines, jump across hunks, and collapse rewritten nested blocks all at once.

```diffm lang=go cmd="diffm before.go after.go"
package treesitter

func attachTrivia(nodes []FlatNode, symbols []string, r *rules.Rules) {
	isComment := func(nodeType string) bool {
		return nodeType == "comment"
	}

	for idx := range nodes {
		fn := &nodes[idx]
		rawType := symbols[fn.TypeID]
		if !isComment(rawType) {
			continue
		}
		pIdx := fn.Parent
		// Attach trailing comment to the preceding code sibling.
		lastPrevIdx := FlatNodeNone
		if pIdx != FlatNodeNone && int(pIdx) < len(nodes) {
			sIdx := firstEffectiveChild(pIdx, nodes, symbols, r)
			for sIdx != FlatNodeNone && sIdx != uint32(idx) && int(sIdx) < len(nodes) {
				sType := symbols[nodes[sIdx].TypeID]
				if !isComment(sType) && sType != "\n" {
					if r == nil || (!r.IsDelimiter(sType, sType) && !r.IsPunctuation(sType)) {
						lastPrevIdx = sIdx
					}
				}
				sIdx = nextEffectiveSibling(sIdx, nodes, symbols, r)
			}
		}
		if lastPrevIdx != FlatNodeNone {
			attachTrailing(lastPrevIdx, idx)
		}
	}
}
===
package treesitter

func attachTrivia(nodes []FlatNode, symbols []string, r *rules.Rules) {
	isComment := func(nodeType string) bool {
		return nodeType == "comment"
	}

	lastCodeByParent := make(map[uint32]uint32)
	prevByComment := make(map[uint32]uint32)
	lookupLastPrev := func(pIdx, commentIdx uint32) uint32 {
		if _, scanned := lastCodeByParent[pIdx]; !scanned {
			lastCode := FlatNodeNone
			sIdx := firstEffectiveChild(pIdx, nodes, symbols, r)
			for sIdx != FlatNodeNone && int(sIdx) < len(nodes) {
				sType := symbols[nodes[sIdx].TypeID]
				if isComment(sType) {
					prevByComment[sIdx] = lastCode
				} else if sType != "\n" {
					if r == nil || (!r.IsDelimiter(sType, sType) && !r.IsPunctuation(sType)) {
						lastCode = sIdx
					}
				}
				sIdx = nextEffectiveSibling(sIdx, nodes, symbols, r)
			}
			lastCodeByParent[pIdx] = lastCode
		}
		return prevByComment[commentIdx]
	}

	for idx := range nodes {
		fn := &nodes[idx]
		rawType := symbols[fn.TypeID]
		if !isComment(rawType) {
			continue
		}
		pIdx := fn.Parent
		// Attach trailing comment to the preceding code sibling.
		lastPrevIdx := lookupLastPrev(pIdx, uint32(idx))
		if lastPrevIdx != FlatNodeNone {
			attachTrailing(lastPrevIdx, idx)
		}
	}
}
```

It looks busy at first, so start with cyan. The `→ L11` and `↳ L17` badges connect the two hunks and show that the `if` and `for` loop moved up into `lookupLastPrev`. On that `if`, only `if` and `{` / `}` stayed cyan because the entire condition changed from `pIdx != FlatNodeNone && int(pIdx) < len(nodes)` (red) to `_, scanned := lastCodeByParent[pIdx]; !scanned` (green). Inside the moved `for` loop, `&& sIdx != uint32(idx)` was dropped in red, and the inner `if` turned completely red and green (braces included) because its branches inverted into an `if` / `else if`.

A plain line diff (`git diff`) deletes `for idx := range nodes {` through the outer `if` header up top (including the comment and `lastPrevIdx` lines) and re-adds them below, while keeping lines from the inner loop as plain context. `diffm` keeps that outer loop in place and marks the inner loop as moved into `lookupLastPrev`.
