// Package tui implements the modern, interactive Bubble Tea interface for MOSR.
package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Palette defines the adaptive dark/light color system for MOSR.
var (
	colorPrimary     = lipgloss.AdaptiveColor{Light: "#6D28D9", Dark: "#8B5CF6"}
	colorPrimarySoft = lipgloss.AdaptiveColor{Light: "#5B21B6", Dark: "#A78BFA"}
	colorCyan        = lipgloss.AdaptiveColor{Light: "#0891B2", Dark: "#22D3EE"}
	colorEmerald     = lipgloss.AdaptiveColor{Light: "#059669", Dark: "#34D399"}
	colorAmber       = lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"}
	colorRose        = lipgloss.AdaptiveColor{Light: "#E11D48", Dark: "#FB7185"}

	colorText        = lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"}
	colorTextMuted   = lipgloss.AdaptiveColor{Light: "#475569", Dark: "#94A3B8"}
	colorTextSubtle  = lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#64748B"}
	colorBorder      = lipgloss.AdaptiveColor{Light: "#CBD5E1", Dark: "#334155"}
	colorBorderFocus = lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#8B5CF6"}

	colorSurface      = lipgloss.AdaptiveColor{Light: "#F8FAFC", Dark: "#0F172A"}
	colorSurfaceCard  = lipgloss.AdaptiveColor{Light: "#F1F5F9", Dark: "#1E293B"}
	colorRowActive    = lipgloss.AdaptiveColor{Light: "#EDE9FE", Dark: "#2E1065"}
	colorRowSelected  = lipgloss.AdaptiveColor{Light: "#ECFDF5", Dark: "#064E3B"}
	colorCodeBg       = lipgloss.AdaptiveColor{Light: "#E2E8F0", Dark: "#1E293B"}
	colorPillBg       = lipgloss.AdaptiveColor{Light: "#E2E8F0", Dark: "#1E293B"}
	colorPrimaryBg    = lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#6D28D9"}
	colorCyanBg       = lipgloss.AdaptiveColor{Light: "#CFFAFE", Dark: "#164E63"}
	colorEmeraldBg    = lipgloss.AdaptiveColor{Light: "#D1FAE5", Dark: "#064E3B"}
	colorAmberBg      = lipgloss.AdaptiveColor{Light: "#FEF3C7", Dark: "#451A03"}
	colorRoseBg       = lipgloss.AdaptiveColor{Light: "#FFE4E6", Dark: "#4C0519"}
)

type styles struct {
	brandBadge     lipgloss.Style
	headerPill     lipgloss.Style
	repoPillOK     lipgloss.Style
	repoPillWarn   lipgloss.Style
	countPill      lipgloss.Style
	countPillZero  lipgloss.Style

	panelFocused   lipgloss.Style
	panelUnfocused lipgloss.Style
	panelTitle     lipgloss.Style
	panelSubtle    lipgloss.Style

	tabActive      lipgloss.Style
	tabInactive    lipgloss.Style

	keyCap         lipgloss.Style
	keyDesc        lipgloss.Style

	toastOK        lipgloss.Style
	toastWarn      lipgloss.Style
	toastErr       lipgloss.Style

	modalBox       lipgloss.Style
	modalTitle     lipgloss.Style
	modalLabel     lipgloss.Style
	modalHelp      lipgloss.Style
}

func newStyles() styles {
	return styles{
		brandBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(colorPrimaryBg).
			Padding(0, 1),
		headerPill: lipgloss.NewStyle().
			Foreground(colorText).
			Background(colorPillBg).
			Padding(0, 1),
		repoPillOK: lipgloss.NewStyle().
			Foreground(colorCyan).
			Background(colorCyanBg).
			Bold(true).
			Padding(0, 1),
		repoPillWarn: lipgloss.NewStyle().
			Foreground(colorAmber).
			Background(colorAmberBg).
			Bold(true).
			Padding(0, 1),
		countPill: lipgloss.NewStyle().
			Foreground(colorEmerald).
			Background(colorEmeraldBg).
			Bold(true).
			Padding(0, 1),
		countPillZero: lipgloss.NewStyle().
			Foreground(colorTextMuted).
			Background(colorPillBg).
			Padding(0, 1),

		panelFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorderFocus).
			Padding(0, 1),
		panelUnfocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),
		panelTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimarySoft),
		panelSubtle: lipgloss.NewStyle().
			Foreground(colorTextMuted),

		tabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(colorPrimaryBg).
			Padding(0, 1),
		tabInactive: lipgloss.NewStyle().
			Foreground(colorTextMuted).
			Background(colorPillBg).
			Padding(0, 1),

		keyCap: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimarySoft).
			Background(colorPillBg).
			Padding(0, 1),
		keyDesc: lipgloss.NewStyle().
			Foreground(colorTextMuted),

		toastOK: lipgloss.NewStyle().
			Foreground(colorEmerald).
			Bold(true),
		toastWarn: lipgloss.NewStyle().
			Foreground(colorAmber).
			Bold(true),
		toastErr: lipgloss.NewStyle().
			Foreground(colorRose).
			Bold(true),

		modalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorPrimary).
			Background(colorSurface).
			Padding(1, 2),
		modalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorPrimarySoft),
		modalLabel: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText),
		modalHelp: lipgloss.NewStyle().
			Foreground(colorTextMuted),
	}
}

func renderSourceBadge(src string) string {
	fg := colorTextMuted
	bg := colorPillBg
	switch src {
	case "agents":
		fg = colorPrimarySoft
		bg = colorRowActive
	case "opencode":
		fg = colorCyan
		bg = colorCyanBg
	case "claude":
		fg = colorAmber
		bg = colorAmberBg
	case "antigravity", "gemini":
		fg = colorEmerald
		bg = colorEmeraldBg
	case "cursor", "codex":
		fg = colorText
		bg = colorSurfaceCard
	}
	return lipgloss.NewStyle().
		Foreground(fg).
		Background(bg).
		Padding(0, 1).
		Render(src)
}

func renderTagBadge(label string, fg, bg lipgloss.AdaptiveColor) string {
	return lipgloss.NewStyle().
		Foreground(fg).
		Background(bg).
		Padding(0, 1).
		Render(label)
}

// truncateWidth safely truncates s to at most maxWidth terminal cells without splitting UTF-8 or ANSI codes.
func truncateWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	return ansi.Truncate(s, maxWidth, "…")
}

// clampInt constrains v within [lo, hi].
func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func shortPathDisplay(p string, maxWidth int) string {
	if maxWidth <= 4 {
		return truncateWidth(p, maxWidth)
	}
	if lipgloss.Width(p) <= maxWidth {
		return p
	}
	parts := strings.Split(p, "/")
	if len(parts) <= 2 {
		return truncateWidth(p, maxWidth)
	}
	tail := fmt.Sprintf("…/%s/%s", parts[len(parts)-2], parts[len(parts)-1])
	if lipgloss.Width(tail) <= maxWidth {
		return tail
	}
	return truncateWidth("…/"+parts[len(parts)-1], maxWidth)
}
