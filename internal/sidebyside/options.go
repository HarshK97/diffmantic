// Package sidebyside renders aligned two-pane terminal diffs.
package sidebyside

// RenderOptions defines configuration for side-by-side rendering.
type RenderOptions struct {
	TerminalWidth                  int    // Detected or overridden terminal width (default 0 = auto)
	ContextLines                   int    // Context lines around hunks (default 3, -1 for full file)
	LineNumbers                    bool   // Show line number gutters
	Color                          bool   // Enable TrueColor ANSI escapes
	DisableAnnotations             bool   // Suppress AST move annotations and badges
	SuppressHunkFallbackAnnotation bool   // Stops hunk headers from repeating the fallback tag when the file banner already shows it
	FallbackAnnotation             string // Human-readable fallback notice displayed in hunk headers
	TabWidth                       int    // Spaces per tab stop (default 4)
	ForceSideBySide                bool   // Disable hybrid single-column layout and force 50/50 dual-column view
	ShowStyleChanges               bool   // Display changes that only differ in whitespace or formatting
}

// DefaultOptions returns standard settings for interactive terminals.
func DefaultOptions() RenderOptions {
	return RenderOptions{
		TerminalWidth:      0,
		ContextLines:       3,
		LineNumbers:        true,
		Color:              true,
		DisableAnnotations: false,
		TabWidth:           4,
		ForceSideBySide:    false,
	}
}
