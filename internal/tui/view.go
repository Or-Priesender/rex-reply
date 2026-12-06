package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

const helpText = `rex-reply answers the last reply of the Claude Code session in the pane beside this one.

List
  j/k, ↑/↓     move between points
  1-9          pick one of the suggested answers
  e, tab       write your own answer
  d            discuss this point with a side agent (the main session does not see it)
  s            skip this point
  x            clear the answer
  a            add a point from the clipboard (select text in the agent pane first)
  v            read the full reply
  r            read the reply again (after the agent wrote more)

Send
  enter        paste the answers into the agent's prompt (not sent, you can edit)
  ctrl+s       paste and send
  y            copy the answers to the clipboard
  q            quit

Discuss
  enter        ask           alt+enter  new line
  ctrl+r       turn the discussion into your answer (you can edit it)
  pgup/pgdown  scroll        esc        back to the list`

func (m *model) layout() {
	if m.width == 0 {
		return
	}
	w := m.width
	body := m.height - 4
	if m.mode == modeEdit || m.mode == modeDiscuss {
		body -= m.input.Height() + 1
	}
	body = max(body, 3)

	switch m.mode {
	case modeList, modeEdit, modeLoading:
		content, top, bottom := m.renderList(w)
		if m.list.Width != w || m.list.Height != body {
			m.list = viewport.New(w, body)
		}
		m.list.SetContent(content)
		if top < m.list.YOffset {
			m.list.SetYOffset(top)
		} else if bottom >= m.list.YOffset+body {
			m.list.SetYOffset(bottom - body + 1)
		}
	case modeDiscuss:
		m.setView(w, body, m.renderDiscussion(w))
	case modeReply:
		m.setView(w, body, wrap(m.turn.Reply, w-1))
	case modeHelp:
		m.setView(w, body, helpText)
	}
}

func (m *model) setView(w, h int, content string) {
	off := m.view.YOffset
	m.view = viewport.New(w, h)
	m.view.SetContent(content)
	m.view.SetYOffset(off)
}

func (m *model) renderList(w int) (content string, selTop, selBottom int) {
	var lines []string
	for i, it := range m.items {
		sel := i == m.cursor
		mark := sDim.Render("○")
		switch {
		case it.skipped:
			mark = sDim.Render("–")
		case it.answer != "":
			mark = sOK.Render("●")
		}
		pointer := "  "
		label := it.Label
		if sel {
			pointer = sTitle.Render("▸ ")
			label = sSel.Render(label)
		}
		if sel {
			selTop = len(lines)
		}
		lines = append(lines, pointer+mark+" "+sKind.Render(string(it.Kind))+label)
		if it.answer != "" && !it.skipped && !sel {
			lines = append(lines, "             "+sOK.Render("→ "+truncate(firstLine(it.answer), w-16)))
		}
		if sel {
			indent := "    "
			for _, l := range strings.Split(wrap(it.Quote, w-6), "\n") {
				lines = append(lines, indent+sQuote.Render(l))
			}
			if len(it.Choices) > 0 {
				lines = append(lines, "")
				for _, c := range m.choices(it, w-8) {
					lines = append(lines, indent+c)
				}
			}
			if it.answer != "" {
				lines = append(lines, "")
				for _, l := range strings.Split(wrap("→ "+it.answer, w-6), "\n") {
					lines = append(lines, indent+sOK.Render(l))
				}
			}
			if it.disc != nil && len(it.disc.Turns()) > 0 {
				lines = append(lines, indent+sDim.Render(fmt.Sprintf("%d messages in the discussion (d to open)", len(it.disc.Turns()))))
			}
			lines = append(lines, "")
			selBottom = len(lines) - 1
		}
	}
	return strings.Join(lines, "\n"), selTop, selBottom
}

func (m *model) choices(it *item, w int) []string {
	var out []string
	for i, c := range it.Choices {
		if i >= 9 {
			break
		}
		s := sChoice.Render(fmt.Sprintf("%d", i+1)) + " " + truncate(c, w)
		if i == it.Recommended {
			s += sWarn.Render(" ★ recommended")
		}
		out = append(out, s)
	}
	return out
}

func (m *model) renderDiscussion(w int) string {
	it := m.cur()
	var b strings.Builder
	b.WriteString(sTitle.Render("Discuss: "+it.Label) + "\n")
	b.WriteString(sQuote.Render(wrap(it.Quote, w-2)) + "\n")
	mode := "side agent with a summary of the session"
	if m.cfg.Fork {
		mode = "forked copy of the session"
	}
	b.WriteString(sDim.Render(fmt.Sprintf("%s · %s · the main session does not see this", m.cfg.DiscussModel, mode)) + "\n\n")
	for _, t := range it.disc.Turns() {
		b.WriteString(sYou.Render("you ") + wrap(t.Q, w-5) + "\n\n")
		b.WriteString(wrap(t.A, w-1) + "\n\n")
	}
	if m.pending != "" {
		b.WriteString(sYou.Render("you ") + wrap(m.pending, w-5) + "\n\n")
	}
	if len(it.disc.Turns()) == 0 && m.pending == "" {
		b.WriteString(sDim.Render("Ask anything about this point. Example: why this option and not the others?") + "\n")
	}
	return b.String()
}

func (m *model) View() string {
	if m.width == 0 {
		return ""
	}
	var b strings.Builder
	title := sTitle.Render("rex-reply")
	if n := len(m.items); n > 0 {
		title += sDim.Render(fmt.Sprintf("  %d/%d answered", m.answered(), n))
	}
	b.WriteString(title + "\n\n")

	switch m.mode {
	case modeLoading:
		b.WriteString(m.spin.View() + " " + m.busy + "…")
		return b.String()
	case modeList:
		b.WriteString(m.list.View())
	case modeEdit:
		b.WriteString(m.list.View() + "\n")
		b.WriteString(sDim.Render("Your answer (enter to save, esc to cancel)") + "\n")
		b.WriteString(m.input.View())
	case modeDiscuss:
		b.WriteString(m.view.View() + "\n")
		b.WriteString(sDim.Render("enter ask · ctrl+r use as answer · esc back") + "\n")
		b.WriteString(m.input.View())
	case modeReply, modeHelp:
		b.WriteString(m.view.View())
	}

	b.WriteString("\n" + m.statusLine() + "\n" + m.keyLine())
	return b.String()
}

func (m *model) statusLine() string {
	switch {
	case m.busy != "":
		return m.spin.View() + " " + m.busy + "…"
	case m.err != nil:
		return sErr.Render(truncate(m.err.Error(), m.width))
	default:
		return sDim.Render(truncate(m.status, m.width))
	}
}

func (m *model) keyLine() string {
	var k string
	switch m.mode {
	case modeList:
		k = "1-9 pick · e write · d discuss · s skip · enter paste · ctrl+s send · ? help"
	case modeReply, modeHelp:
		k = "↑/↓ scroll · esc back"
	default:
		return ""
	}
	return sDim.Render(truncate(k, m.width))
}

func wrap(s string, w int) string {
	if w < 10 {
		w = 10
	}
	return lipgloss.NewStyle().Width(w).Render(s)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
