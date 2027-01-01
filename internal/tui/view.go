package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/kjhaber/mpm/internal/crypt"
	"github.com/kjhaber/mpm/internal/vault"
)

var (
	errBadPassword = crypt.ErrBadPassword
	readFile       = os.ReadFile

	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("62"))
	hintStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	msgStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	cursorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("62"))
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	badStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

func (m *Model) title() string {
	switch m.screen {
	case screenSecrets:
		return "mpm › " + m.repo
	case screenFields:
		return "mpm › " + m.repo + " › " + vault.SafeName(m.secret)
	case screenRepoFields:
		return "mpm › " + m.repo + " › fields"
	}
	return "mpm › repositories"
}

func (m *Model) hints() string {
	switch m.screen {
	case screenSecrets:
		return "enter open · n new · e new in editor · x delete · / filter · esc back · q quit"
	case screenFields:
		return "s show · c copy · p generate · e edit · / filter · esc back · q quit"
	case screenRepoFields:
		return "n new · x delete · u/d move · r toggle required · p pattern · esc back · q quit"
	}
	return "enter open · n new · x delete · f fields · / filter · esc quit · q quit"
}

func (m *Model) row(name string) string {
	switch m.screen {
	case screenFields:
		if m.revealed && m.revealName == name {
			return name + ": " + m.handle.Repo.Secrets[m.secret][name]
		}
	case screenRepoFields:
		req, _ := m.handle.Repo.GetAttrib(name, "required")
		pat, _ := m.handle.Repo.GetAttrib(name, "pattern")
		return fmt.Sprintf("%s  (required: %s, pattern: %s)", name, req, pat)
	}
	return vault.SafeName(name)
}

// promptIndicator is a live validity mark for checked prompts: ✓ when Enter would
// be accepted, ✗ when it would be refused.
func (m *Model) promptIndicator() string {
	if m.promptCheck == nil {
		return ""
	}
	if m.promptCheck(m.promptInput.Value()) != nil {
		return " " + badStyle.Render("✗")
	}
	return " " + okStyle.Render("✓")
}

// listWindow returns the [start, end) slice of n list rows to draw when fit rows
// are available, scrolling the persistent offset just enough to keep the cursor
// in view. fit <= 0 means the terminal size is unknown: draw everything.
func (m *Model) listWindow(n, fit int) (start, end int) {
	if fit <= 0 || n <= fit {
		m.offset = 0
		return 0, n
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+fit {
		m.offset = m.cursor - fit + 1
	}
	m.offset = min(max(m.offset, 0), n-fit)
	return m.offset, m.offset + fit
}

func (m *Model) footer() string {
	var b strings.Builder
	switch m.mode {
	case modePrompt:
		b.WriteString(m.promptLabel + m.promptInput.View() + m.promptIndicator() + "\n")
	case modeConfirm:
		b.WriteString(m.confirmLabel + " (y/N)\n")
	case modeFilter:
		b.WriteString(m.filterInput.View() + "\n")
	default:
		if m.query != "" {
			b.WriteString(hintStyle.Render("filter: "+m.query) + "\n")
		}
	}
	if m.msg != "" {
		b.WriteString(msgStyle.Render(m.msg) + "\n")
	}
	b.WriteString(hintStyle.Render(m.hints()))
	return b.String()
}

// View draws title, list and footer. With a known terminal height the list is
// windowed so title and footer stay on screen; the spacer lines around the list
// become "↑/↓ N more" markers when rows are hidden. There is no trailing newline:
// bubbletea would spend a terminal row on it.
func (m *Model) View() string {
	var b strings.Builder
	title := titleStyle.Render(m.title())
	footer := m.footer()
	b.WriteString(title + "\n")

	vis := m.visible()
	fit := 0
	if m.height > 0 {
		// title, spacer above the list, spacer below it, footer
		fit = max(m.height-lipgloss.Height(title)-2-lipgloss.Height(footer), 1)
	}
	start, end := m.listWindow(len(vis), fit)
	if start > 0 {
		b.WriteString(hintStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
	}
	b.WriteString("\n")
	if len(vis) == 0 {
		b.WriteString(hintStyle.Render("  (nothing here)") + "\n")
	}
	for i := start; i < end; i++ {
		row := m.row(m.items[vis[i]])
		if i == m.cursor {
			b.WriteString(cursorStyle.Render("> "+row) + "\n")
		} else {
			b.WriteString("  " + row + "\n")
		}
	}
	if end < len(vis) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("  ↓ %d more", len(vis)-end)))
	}
	b.WriteString("\n" + footer)
	return b.String()
}
