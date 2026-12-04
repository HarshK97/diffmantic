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

Code rarely moves without a tweak or two. When you move a function or block *and* edit something inside it, `diffm` colors the moved structure **cyan** and highlights the edited tokens inside it in **yellow** (bold italic yellow in your terminal).

```diffm lang=go cmd="diffm before.go after.go"
package store

func loadUser(id string) string {
	return "user:" + id
}

func saveUser(id string, data string) {
	writeKey("user:"+id, data)
}

func deleteUser(id string) {
	removeKey("user:" + id)
}
===
package store

func saveUser(id string, data string) {
	writeKey("user:"+id, data)
}

func deleteUser(id string) {
	removeKey("user:" + id)
}

func loadUser(userID string) string {
	return "account:" + userID
}
```

`loadUser` moved from line 3 to line 11 (`→ L11` / `↳ L3`), so its signature and body are **cyan**, while `id` → `userID` and `"user"` → `"account"` stand out in **yellow**.

## Moves with additions and deletions

You can also add or delete code inside a moved function without losing move tracking. The moved shell stays **cyan**, while added tokens or lines show in **green** and removed ones show in **red**:

```diffm lang=go cmd="diffm before.go after.go"
package report

func buildReport(rows []Row) string {
	if len(rows) == 0 {
		return "empty"
	}
	logDebug("building report")
	return formatRows(rows)
}

func openReport(path string) error {
	return checkFile(path)
}

func closeReport(id string) error {
	return releaseLock(id)
}
===
package report

func openReport(path string) error {
	return checkFile(path)
}

func closeReport(id string) error {
	return releaseLock(id)
}

func buildReport(rows []Row, header string) string {
	if len(rows) == 0 {
		return "empty"
	}
	body := formatRows(rows)
	return header + "\n" + body
}
```

`buildReport` moved down to line 11 (`→ L11` / `↳ L3`) in **cyan**. Inside it, `logDebug("building report")` and the old `formatRows(rows)` expression are **red**, while `, header string`, `body := formatRows(rows)`, and `header + "\n" + body` are **green**.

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

Moved lines can show a dim, italic badge at the end of the line pointing to where the code came from or went:

- **`→ L11`** on the old side means this construct moved *to* line 11 in the new file.
- **`↳ L3`** on the new side means this construct moved *from* line 3 in the old file.

Badges use the same cyan or magenta color as the move itself.

To keep diffs from getting noisy, `diffm` suppresses badges automatically when:

- **The move is nearby**: Source and destination are in the same hunk and within 15 aligned rows of each other.
- **Statements move as a flat run**: When consecutive single-line statements move together in one group, only the first line gets a badge (just like `auditLog` and `metricsInc` above).
- **A parent already has one**: Child blocks or statements inside an already-badged parent move don't repeat badges.

You can turn off move badges completely with `--annotations=false`.
