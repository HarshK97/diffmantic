package renderutil

import (
	"fmt"
	"io"
	"strings"

	"github.com/HarshK97/diffmantic/internal/color"
	"github.com/HarshK97/diffmantic/internal/serialize"
)

// CountLineStats returns the inserted, deleted, and updated line counts for the diff banner.
func CountLineStats(srcBytes, dstBytes []byte, env *serialize.Envelope, showStyleChanges bool, significantWhitespace bool) (int, int, int) {
	if env == nil || len(env.LineAlignment) == 0 {
		return 0, 0, 0
	}

	srcLines := strings.Split(string(srcBytes), "\n")
	dstLines := strings.Split(string(dstBytes), "\n")

	srcEndsWithNL := len(srcBytes) > 0 && srcBytes[len(srcBytes)-1] == '\n'
	dstEndsWithNL := len(dstBytes) > 0 && dstBytes[len(dstBytes)-1] == '\n'

	lastSrcLineIdx := len(srcLines) - 1
	if srcEndsWithNL && lastSrcLineIdx >= 0 && srcLines[lastSrcLineIdx] == "" {
		lastSrcLineIdx--
	}
	lastDstLineIdx := len(dstLines) - 1
	if dstEndsWithNL && lastDstLineIdx >= 0 && dstLines[lastDstLineIdx] == "" {
		lastDstLineIdx--
	}

	srcEOFLine := -1
	if srcEndsWithNL && len(srcLines) > 0 && srcLines[len(srcLines)-1] == "" {
		srcEOFLine = len(srcLines) - 1
	}
	dstEOFLine := -1
	if dstEndsWithNL && len(dstLines) > 0 && dstLines[len(dstLines)-1] == "" {
		dstEOFLine = len(dstLines) - 1
	}

	ins, del, upd := 0, 0, 0
	effectiveSW := env.IsFallback() && significantWhitespace

	for _, pair := range env.LineAlignment {
		left := pair.LeftLine
		right := pair.RightLine

		if srcEOFLine != -1 && left == srcEOFLine {
			if right == dstEOFLine || right == -1 {
				continue
			}
			left = -1
		}
		if dstEOFLine != -1 && right == dstEOFLine {
			if left == srcEOFLine || left == -1 {
				continue
			}
			right = -1
		}

		if left == -1 && right >= 0 {
			ins++
		} else if left >= 0 && right == -1 {
			del++
		} else if left >= 0 && right >= 0 {
			sText := ""
			if left < len(srcLines) {
				sText = srcLines[left]
			}
			dText := ""
			if right < len(dstLines) {
				dText = dstLines[right]
			}
			isEOFLine := left == lastSrcLineIdx && right == lastDstLineIdx
			isEOFChange := isEOFLine && srcEndsWithNL != dstEndsWithNL
			if sText != dText || isEOFChange {
				if showStyleChanges || isEOFChange || !serialize.EqualIgnoringStyle(sText, dText, effectiveSW) {
					upd++
				}
			}
		}
	}

	return ins, del, upd
}

// RenderFileBanner prints a header with the file path, change stats, and optional annotation.
func RenderFileBanner(path string, insertions, deletions, updates int, annotation string, colorMode bool, w io.Writer) error {
	if !colorMode {
		var stats string
		if insertions == 0 && deletions == 0 && updates == 0 {
			stats = "[Binary files differ]"
		} else if updates == 0 {
			stats = fmt.Sprintf("[+%d -%d]", insertions, deletions)
		} else {
			stats = fmt.Sprintf("[+%d -%d ~%d]", insertions, deletions, updates)
		}
		if annotation != "" {
			stats += "  " + annotation
		}
		_, err := fmt.Fprintf(w, "%s  %s\n", path, stats)
		return err
	}

	title := color.Bold + color.HeaderFg + path + color.Reset

	var statStr string
	if insertions == 0 && deletions == 0 && updates == 0 {
		statStr = fmt.Sprintf("[%sBinary files differ%s]", color.UpdateFg, color.Reset)
	} else if updates == 0 {
		statStr = fmt.Sprintf("[%s+%d%s %s-%d%s]",
			color.InsertFg, insertions, color.Reset,
			color.DeleteFg, deletions, color.Reset,
		)
	} else {
		statStr = fmt.Sprintf("[%s+%d%s %s-%d%s %s~%d%s]",
			color.InsertFg, insertions, color.Reset,
			color.DeleteFg, deletions, color.Reset,
			color.UpdateFg, updates, color.Reset,
		)
	}
	if annotation != "" {
		statStr += fmt.Sprintf("  %s%s%s", color.UpdateFg, annotation, color.Reset)
	}

	_, err := fmt.Fprintf(w, "%s  %s%s\n", title, statStr, color.Reset)
	return err
}
