package main

import (
	"html"
	"strconv"
	"strings"
)

type ansiStyle struct {
	bold      bool
	dim       bool
	italic    bool
	underline bool
	fg        string
}

func (s ansiStyle) classes() string {
	var parts []string
	if s.fg != "" {
		parts = append(parts, s.fg)
	}
	if s.bold {
		parts = append(parts, "diff-bold")
	}
	if s.dim {
		parts = append(parts, "diff-dim")
	}
	if s.italic {
		parts = append(parts, "diff-italic")
	}
	if s.underline {
		parts = append(parts, "diff-underline")
	}
	return strings.Join(parts, " ")
}

func (s *ansiStyle) applySGR(params string) {
	if params == "" {
		*s = ansiStyle{}
		return
	}
	for _, raw := range strings.Split(params, ";") {
		code := 0
		if raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				continue
			}
			code = n
		}
		switch code {
		case 0:
			*s = ansiStyle{}
		case 1:
			s.bold = true
		case 2:
			s.dim = true
		case 3:
			s.italic = true
		case 4:
			s.underline = true
		case 22:
			s.bold = false
			s.dim = false
		case 23:
			s.italic = false
		case 24:
			s.underline = false
		case 31:
			s.fg = "diff-delete"
		case 32:
			s.fg = "diff-insert"
		case 33:
			s.fg = "diff-update"
		case 35:
			s.fg = "diff-move-alt"
		case 36:
			s.fg = "diff-move"
		case 39:
			s.fg = ""
		case 90:
			s.fg = "diff-muted"
		case 94:
			s.fg = "diff-hdr"
		}
	}
}

// ansiToHTML converts 16-color ANSI SGR terminal output into flat, escaped HTML spans.
func ansiToHTML(input string) string {
	input = strings.ReplaceAll(input, "\r\n", "\n")

	var out strings.Builder
	out.Grow(len(input) * 2)

	var style ansiStyle
	openClass := ""

	closeSpan := func() {
		if openClass != "" {
			out.WriteString("</span>")
			openClass = ""
		}
	}

	writeText := func(seg string) {
		if seg == "" {
			return
		}
		wantClass := style.classes()
		if wantClass != openClass {
			closeSpan()
			if wantClass != "" {
				out.WriteString(`<span class="`)
				out.WriteString(wantClass)
				out.WriteString(`">`)
				openClass = wantClass
			}
		}
		out.WriteString(html.EscapeString(seg))
	}

	i := 0
	for i < len(input) {
		escIdx := strings.IndexByte(input[i:], '\x1b')
		if escIdx < 0 {
			writeText(input[i:])
			break
		}
		if escIdx > 0 {
			writeText(input[i : i+escIdx])
			i += escIdx
		}

		// Expect CSI sequence: ESC '[' params 'm' (or other final byte).
		if i+1 >= len(input) || input[i+1] != '[' {
			i++
			continue
		}
		j := i + 2
		for j < len(input) && input[j] >= 0x20 && input[j] <= 0x3f {
			j++
		}
		if j >= len(input) {
			break
		}
		if input[j] == 'm' {
			style.applySGR(input[i+2 : j])
		}
		i = j + 1
	}

	closeSpan()
	return out.String()
}
