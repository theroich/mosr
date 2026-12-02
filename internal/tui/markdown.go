package tui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	inlineCodeRe = regexp.MustCompile("`([^`]+)`")
	boldTextRe   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	orderedRe    = regexp.MustCompile(`^(\d+\.)\s+(.*)$`)
)

// renderMarkdown formats Markdown content cleanly to fit within width terminal columns.
func renderMarkdown(md string, width int) string {
	if width < 16 {
		width = 16
	}
	trimmed := strings.TrimSpace(strings.ReplaceAll(md, "\r\n", "\n"))
	if trimmed == "" {
		return lipgloss.NewStyle().Foreground(colorTextSubtle).Italic(true).Render("No additional content in SKILL.md.")
	}

	h1Style := lipgloss.NewStyle().Bold(true).Foreground(colorPrimarySoft)
	h2Style := lipgloss.NewStyle().Bold(true).Foreground(colorCyan)
	h3Style := lipgloss.NewStyle().Bold(true).Foreground(colorText)
	bodyStyle := lipgloss.NewStyle().Foreground(colorText)
	quoteStyle := lipgloss.NewStyle().Foreground(colorTextMuted).Italic(true)
	bulletStyle := lipgloss.NewStyle().Foreground(colorPrimarySoft).Bold(true)
	ruleStyle := lipgloss.NewStyle().Foreground(colorBorder)
	codeBlockStyle := lipgloss.NewStyle().
		Foreground(colorCyan).
		Background(colorCodeBg).
		Padding(0, 1)
	codeLangStyle := lipgloss.NewStyle().
		Foreground(colorTextMuted).
		Bold(true)

	lines := strings.Split(trimmed, "\n")
	var out []string
	inCode := false
	var codeLang string
	var codeLines []string

	flushCode := func() {
		if len(codeLines) == 0 {
			return
		}
		if codeLang != "" {
			out = append(out, codeLangStyle.Render("  "+codeLang))
		}
		blockW := width - 2
		if blockW < 12 {
			blockW = 12
		}
		wrappedCode := make([]string, 0, len(codeLines))
		for _, cl := range codeLines {
			wrappedCode = append(wrappedCode, truncateWidth(cl, blockW-2))
		}
		out = append(out, codeBlockStyle.Width(blockW).Render(strings.Join(wrappedCode, "\n")))
		codeLines = nil
		codeLang = ""
	}

	for _, rawLine := range lines {
		lineTrim := strings.TrimSpace(rawLine)
		if strings.HasPrefix(lineTrim, "```") {
			if !inCode {
				inCode = true
				codeLang = strings.TrimSpace(strings.TrimPrefix(lineTrim, "```"))
				codeLines = nil
			} else {
				inCode = false
				flushCode()
			}
			continue
		}
		if inCode {
			codeLines = append(codeLines, rawLine)
			continue
		}

		if lineTrim == "" {
			out = append(out, "")
			continue
		}

		if lineTrim == "---" || lineTrim == "***" || lineTrim == "___" {
			out = append(out, ruleStyle.Render(strings.Repeat("─", clampInt(width-2, 8, 60))))
			continue
		}

		switch {
		case strings.HasPrefix(lineTrim, "### "):
			txt := strings.TrimSpace(strings.TrimPrefix(lineTrim, "### "))
			out = append(out, h3Style.Render(ansi.Wordwrap(txt, width, "")))
		case strings.HasPrefix(lineTrim, "## "):
			txt := strings.TrimSpace(strings.TrimPrefix(lineTrim, "## "))
			out = append(out, h2Style.Render(ansi.Wordwrap(txt, width, "")))
		case strings.HasPrefix(lineTrim, "# "):
			txt := strings.TrimSpace(strings.TrimPrefix(lineTrim, "# "))
			out = append(out, h1Style.Render(ansi.Wordwrap(txt, width, "")))
		case strings.HasPrefix(lineTrim, "> "):
			txt := strings.TrimSpace(strings.TrimPrefix(lineTrim, "> "))
			wrapped := ansi.Wordwrap(txt, clampInt(width-4, 10, width), "")
			for _, wl := range strings.Split(wrapped, "\n") {
				out = append(out, bulletStyle.Render("▎ ")+quoteStyle.Render(wl))
			}
		case strings.HasPrefix(lineTrim, "- ") || strings.HasPrefix(lineTrim, "* "):
			txt := strings.TrimSpace(lineTrim[2:])
			rendered := styleInlineMarkdown(txt, bodyStyle)
			wrapped := ansi.Wordwrap(rendered, clampInt(width-4, 10, width), "")
			for i, wl := range strings.Split(wrapped, "\n") {
				if i == 0 {
					out = append(out, bulletStyle.Render(" • ")+wl)
				} else {
					out = append(out, "   "+wl)
				}
			}
		default:
			if m := orderedRe.FindStringSubmatch(lineTrim); len(m) == 3 {
				rendered := styleInlineMarkdown(m[2], bodyStyle)
				prefix := bulletStyle.Render(" " + m[1] + " ")
				pw := lipgloss.Width(prefix)
				wrapped := ansi.Wordwrap(rendered, clampInt(width-pw, 10, width), "")
				for i, wl := range strings.Split(wrapped, "\n") {
					if i == 0 {
						out = append(out, prefix+wl)
					} else {
						out = append(out, strings.Repeat(" ", pw)+wl)
					}
				}
				continue
			}
			rendered := styleInlineMarkdown(lineTrim, bodyStyle)
			out = append(out, ansi.Wordwrap(rendered, width, ""))
		}
	}

	if inCode {
		flushCode()
	}

	return strings.Join(out, "\n")
}

func styleInlineMarkdown(s string, base lipgloss.Style) string {
	codeStyle := lipgloss.NewStyle().Foreground(colorCyan).Bold(true)
	boldStyle := lipgloss.NewStyle().Foreground(colorText).Bold(true)

	res := inlineCodeRe.ReplaceAllStringFunc(s, func(match string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(match, "`"), "`")
		return codeStyle.Render(inner)
	})
	res = boldTextRe.ReplaceAllStringFunc(res, func(match string) string {
		inner := strings.TrimSuffix(strings.TrimPrefix(match, "**"), "**")
		return boldStyle.Render(inner)
	})
	return base.Render(res)
}
