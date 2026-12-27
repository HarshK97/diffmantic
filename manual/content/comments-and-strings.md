---
title: Comments & Strings
description: Word-level comment diffing, moved doc comments, and edits inside string literals.
---

# Comments & Strings

Regular diffs flag the whole line when you fix a typo in a comment or change one word in a URL. `diffm` diffs both word by word.

## Word-level comment diffing

When you edit a comment, only the words that changed light up:

```diffm lang=go cmd="diffm before.go after.go"
package cache

// loadEntry fetches a cached value by key and returns nil on miss.
func loadEntry(key string) []byte {
	return store[key]
}
===
package cache

// loadEntry fetches a cached item by key and returns an error on miss.
func loadEntry(key string) []byte {
	return store[key]
}
```

## Comments move with their code

Comments attach to the code around them instead of mixing into the syntax tree. Editing a comment won't break matching on the function underneath, and moving a function carries its doc comment with it:

```diffm lang=go cmd="diffm before.go after.go"
package store

// loadUser reads a user record by ID.
func loadUser(id string) string {
	return "user:" + id
}

func saveUser(id string) error {
	return db.Save(id)
}

func deleteUser(id string) error {
	return db.Delete(id)
}
===
package store

func saveUser(id string) error {
	return db.Save(id)
}

func deleteUser(id string) error {
	return db.Delete(id)
}

// loadUser reads a user record by ID.
func loadUser(id string) string {
	return "user:" + id
}
```

## Ignoring comments

If you only want to review code changes, including suppressing comment-only diffs, pass `-C` or `--ignore-comments` (or set `DIFFM_IGNORE_COMMENTS=1`):

```sh
diffm -C old.go new.go
git diff | diffm --ignore-comments
```

## Word-level string diffing

Plain string literals are also diffed word by word, both on single lines and across multi-line strings:

```diffm lang=go cmd="diffm before.go after.go"
package client

func endpoint() string {
	return "https://api.example.com/v1/users"
}
===
package client

func endpoint() string {
	return "https://api.example.com/v2/accounts"
}
```

Python f-strings and t-strings are word-diffed as strings, while moved expressions inside them keep their move highlights. Other interpolated strings (like JavaScript/TypeScript template literals and Java string templates) aren't word-diffed as plain text: their interpolated expressions are diffed structurally, and static literal changes highlight the whole literal. Very long lines (over 120 tokens) fall back to a whole-line (or whole-string) highlight.
