package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/agustinfranchetti/circleci-tui/internal/model"
)

// filterPalette is a modal dialog with five rows: Status, Branch, Repo,
// Ticket, and Mine only. The first four open a searchable dropdown of
// distinct values pulled from the loaded data. Mine is a checkbox toggle.
//
// Two display states:
//   - dropdown == nil: showing the row list, cursor moves between rows.
//   - dropdown != nil: that row's dropdown is open, cursor + typing flow
//     into it; pressing Enter inside the dropdown picks a value, Esc
//     cancels it, both close the dropdown and return to the row list.
type filterPalette struct {
	open   bool
	cursor int // 0=status 1=branch 2=repo 3=ticket 4=mine

	status string // "" = any
	branch string
	repo   string
	ticket string
	mineOn bool

	mineActor string

	dropdown *filterDropdown
}

type filterDropdown struct {
	title   string
	options []string // includes "" first as the "any" choice
	cursor  int
	search  textinput.Model
	visible []string
}

func newFilterPalette() filterPalette {
	return filterPalette{}
}

// openWith seeds the palette from the tree's current filter selections so
// closing without changes leaves the tree untouched.
func (p *filterPalette) openWith(t *model.Tree, mineActor string) {
	p.open = true
	p.cursor = 0
	p.dropdown = nil
	p.mineActor = mineActor
	p.status = string(t.StatusFilter())
	p.branch = t.BranchFilter()
	p.repo = t.RepoFilter()
	p.ticket = t.TicketFilter()
	p.mineOn = t.MineOnly()
}

func (p *filterPalette) close() {
	p.open = false
	p.dropdown = nil
}

// apply pushes the palette's selections to the tree.
func (p *filterPalette) apply(t *model.Tree) {
	t.SetStatusFilter(model.Status(p.status))
	t.SetBranchFilter(p.branch)
	t.SetRepoFilter(p.repo)
	t.SetTicketFilter(p.ticket)
	t.SetMineOnly(p.mineOn, p.mineActor)
}

// rowLabel returns the display label for the given filter row.
func (p *filterPalette) rowLabel(i int) string {
	switch i {
	case 0:
		return "Status"
	case 1:
		return "Branch"
	case 2:
		return "Repo"
	case 3:
		return "Ticket"
	case 4:
		return "Mine only"
	}
	return ""
}

// rowValue returns the current value (or "any") for the given filter row.
func (p *filterPalette) rowValue(i int) string {
	var v string
	switch i {
	case 0:
		v = p.status
	case 1:
		v = p.branch
	case 2:
		v = p.repo
	case 3:
		v = p.ticket
	case 4:
		if p.mineOn {
			return "[x] " + p.mineActor
		}
		return "[ ]"
	}
	if v == "" {
		return "any"
	}
	return v
}

// openDropdownAt opens a searchable dropdown for the given row using the
// tree's distinct-value enumerators. Returns false for rows that don't have
// a dropdown (e.g. mine).
func (p *filterPalette) openDropdownAt(i int, t *model.Tree) bool {
	var (
		title   string
		options []string
		current string
	)
	switch i {
	case 0:
		title = "Status"
		options = []string{"", "failed", "running", "on_hold", "success", "cancelled"}
		current = p.status
	case 1:
		title = "Branch"
		options = append([]string{""}, t.DistinctBranches()...)
		current = p.branch
	case 2:
		title = "Repo"
		options = append([]string{""}, t.DistinctRepos()...)
		current = p.repo
	case 3:
		title = "Ticket"
		options = append([]string{""}, t.DistinctTickets()...)
		current = p.ticket
	default:
		return false
	}
	ti := textinput.New()
	ti.Placeholder = "type to filter…"
	ti.Prompt = ""
	ti.CharLimit = 64
	ti.Focus()
	d := &filterDropdown{
		title:   title,
		options: options,
		search:  ti,
	}
	d.refilter()
	for j, o := range d.visible {
		if o == current {
			d.cursor = j
			break
		}
	}
	p.dropdown = d
	return true
}

func (d *filterDropdown) refilter() {
	q := strings.ToLower(strings.TrimSpace(d.search.Value()))
	d.visible = d.visible[:0]
	for _, o := range d.options {
		display := o
		if display == "" {
			display = "any"
		}
		if q == "" || strings.Contains(strings.ToLower(display), q) {
			d.visible = append(d.visible, o)
		}
	}
	if d.cursor >= len(d.visible) {
		d.cursor = 0
	}
}

func (d *filterDropdown) up() {
	if d.cursor > 0 {
		d.cursor--
	}
}

func (d *filterDropdown) down() {
	if d.cursor < len(d.visible)-1 {
		d.cursor++
	}
}

func (d *filterDropdown) selected() (string, bool) {
	if d.cursor < 0 || d.cursor >= len(d.visible) {
		return "", false
	}
	return d.visible[d.cursor], true
}

// updateKey routes a key event through the palette. Returns the (possibly
// mutated) palette plus a tea.Cmd from any embedded textinput, plus flags
// telling the caller to apply (Enter on the row list) or close.
func (p filterPalette) updateKey(msg tea.KeyMsg, keys KeyMap, t *model.Tree) (filterPalette, tea.Cmd, bool /*apply*/, bool /*close*/) {
	if p.dropdown != nil {
		// Dropdown is open — route keys to it.
		switch {
		case key.Matches(msg, keys.Cancel):
			p.dropdown = nil
			return p, nil, false, false
		case key.Matches(msg, keys.Toggle):
			if v, ok := p.dropdown.selected(); ok {
				switch p.cursor {
				case 0:
					p.status = v
				case 1:
					p.branch = v
				case 2:
					p.repo = v
				case 3:
					p.ticket = v
				}
			}
			p.dropdown = nil
			return p, nil, false, false
		case key.Matches(msg, keys.Up):
			p.dropdown.up()
			return p, nil, false, false
		case key.Matches(msg, keys.Down):
			p.dropdown.down()
			return p, nil, false, false
		}
		var cmd tea.Cmd
		p.dropdown.search, cmd = p.dropdown.search.Update(msg)
		p.dropdown.refilter()
		return p, cmd, false, false
	}

	// Row list mode.
	switch {
	case key.Matches(msg, keys.Cancel):
		return p, nil, false, true
	case key.Matches(msg, keys.Toggle):
		if p.cursor == 4 {
			// Mine — toggle the checkbox in place. Don't apply yet.
			p.mineOn = !p.mineOn
			return p, nil, false, false
		}
		// Open dropdown for the current row.
		p.openDropdownAt(p.cursor, t)
		return p, nil, false, false
	case key.Matches(msg, keys.Up):
		if p.cursor > 0 {
			p.cursor--
		}
		return p, nil, false, false
	case key.Matches(msg, keys.Down):
		if p.cursor < 4 {
			p.cursor++
		}
		return p, nil, false, false
	case msg.String() == "a":
		// Apply + close. Lower-case 'a' to avoid clobbering Enter (which
		// opens dropdowns) — Enter on the last row + 'a' is the explicit
		// apply gesture.
		return p, nil, true, true
	case msg.String() == " ":
		if p.cursor == 4 {
			p.mineOn = !p.mineOn
		}
		return p, nil, false, false
	case msg.String() == "x":
		switch p.cursor {
		case 0:
			p.status = ""
		case 1:
			p.branch = ""
		case 2:
			p.repo = ""
		case 3:
			p.ticket = ""
		case 4:
			p.mineOn = false
		}
		return p, nil, false, false
	}
	return p, nil, false, false
}

// render returns the modal as a string, sized to fit at most maxW × maxH.
// Pad the result with blank space externally to centre it on the screen.
func (p *filterPalette) render(theme Theme, maxW, maxH int) string {
	innerW := 56
	if maxW-8 < innerW {
		innerW = maxW - 8
	}
	if innerW < 36 {
		innerW = 36
	}

	var body string
	if p.dropdown != nil {
		body = p.renderDropdown(theme, innerW)
	} else {
		body = p.renderRows(theme, innerW)
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.AdaptiveColor{Dark: "#a78bfa", Light: "#7c3aed"}).
		Padding(1, 2).
		Width(innerW).
		Render(theme.Title.Render(" filter ") + "\n\n" + body)
	return box
}

func (p *filterPalette) renderRows(theme Theme, width int) string {
	var rows []string
	for i := 0; i < 5; i++ {
		caret := "  "
		labelStyle := theme.Muted
		if i == p.cursor {
			caret = theme.Title.Render("▸ ")
			labelStyle = theme.Header
		}
		label := labelStyle.Render(p.rowLabel(i)) + ":"
		value := p.rowValue(i)
		valueStyle := theme.Header
		if value == "any" || value == "[ ]" {
			valueStyle = theme.Muted
		}
		rows = append(rows, caret+padRight(label, 14)+valueStyle.Render(value))
	}
	hint := theme.Muted.Render(
		"↑↓ row · ⏎ open · space mine · x clear · a apply · esc close",
	)
	_ = width
	return strings.Join(rows, "\n") + "\n\n" + hint
}

func (p *filterPalette) renderDropdown(theme Theme, width int) string {
	d := p.dropdown
	header := theme.Header.Render(d.title) + theme.Muted.Render(" · type to filter")
	input := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.AdaptiveColor{Dark: "#374151", Light: "#d1d5db"}).
		Padding(0, 1).
		Width(width - 4).
		Render(d.search.View())

	const maxRows = 10
	start := 0
	if d.cursor >= maxRows {
		start = d.cursor - maxRows + 1
	}
	end := start + maxRows
	if end > len(d.visible) {
		end = len(d.visible)
	}

	var listLines []string
	for i := start; i < end; i++ {
		opt := d.visible[i]
		display := opt
		if display == "" {
			display = "any"
		}
		marker := "  "
		style := lipgloss.NewStyle()
		if i == d.cursor {
			marker = theme.Title.Render("▸ ")
			style = theme.Header.Reverse(true)
		}
		listLines = append(listLines, marker+style.Render(display))
	}
	if len(d.visible) == 0 {
		listLines = []string{theme.Muted.Render("  (no matches)")}
	}
	footer := theme.Muted.Render(
		"↑↓ option · ⏎ select · esc cancel  ·  " + countLine(len(d.visible), len(d.options)),
	)
	return strings.Join([]string{
		header,
		"",
		input,
		"",
		strings.Join(listLines, "\n"),
		"",
		footer,
	}, "\n")
}

func countLine(visible, total int) string {
	if visible == total {
		return ""
	}
	return ""
}

func padRight(s string, width int) string {
	pad := width - lipgloss.Width(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}
