// Package tui is the interactive answer session that runs in a Rex side pane.
package tui

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Or-Priesender/rex-reply/internal/agent"
	"github.com/Or-Priesender/rex-reply/internal/prefetch"
	"github.com/Or-Priesender/rex-reply/internal/rexcli"
	"github.com/Or-Priesender/rex-reply/internal/transcript"
)

type Source struct {
	Target         string // Rex block of the Claude Code pane
	SessionID      string
	TranscriptPath string
	Cwd            string
}

type mode int

const (
	modeLoading mode = iota
	modeList
	modeEdit
	modeDiscuss
	modeReply
	modeHelp
)

type item struct {
	agent.Item
	answer  string
	skipped bool
	disc    *agent.Discussion
}

type model struct {
	src     Source
	cfg     agent.Config
	ctx     context.Context
	entries []transcript.Entry
	turn    transcript.Turn

	items  []*item
	cursor int
	mode   mode
	busy   string
	err    error
	status string
	quitOK bool

	width, height int
	list          viewport.Model
	view          viewport.Model
	input         textarea.Model
	spin          spinner.Model

	pending  string // question waiting for an answer in discuss mode
	resultFn func() error
}

type loadedMsg struct {
	entries []transcript.Entry
	turn    transcript.Turn
	items   []agent.Item
	took    time.Duration
	cached  bool
	err     error
}

type answerMsg struct {
	it  *item
	a   string
	err error
}

type resolvedMsg struct {
	it  *item
	a   string
	err error
}

var (
	cAccent = lipgloss.AdaptiveColor{Light: "#5A3FC0", Dark: "#B4A2FF"}
	cDim    = lipgloss.AdaptiveColor{Light: "#7A7A7A", Dark: "#8A8A8A"}
	cOK     = lipgloss.AdaptiveColor{Light: "#1F8A4C", Dark: "#5FD68A"}
	cWarn   = lipgloss.AdaptiveColor{Light: "#B5641B", Dark: "#F0A45D"}
	cErr    = lipgloss.AdaptiveColor{Light: "#C0392B", Dark: "#FF6B6B"}

	sTitle  = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sDim    = lipgloss.NewStyle().Foreground(cDim)
	sOK     = lipgloss.NewStyle().Foreground(cOK)
	sWarn   = lipgloss.NewStyle().Foreground(cWarn)
	sErr    = lipgloss.NewStyle().Foreground(cErr)
	sSel    = lipgloss.NewStyle().Bold(true)
	sKind   = lipgloss.NewStyle().Foreground(cAccent).Width(9)
	sQuote  = lipgloss.NewStyle().Foreground(cDim).Italic(true)
	sChoice = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sYou    = lipgloss.NewStyle().Foreground(cOK).Bold(true)
)

func Run(ctx context.Context, src Source, cfg agent.Config) error {
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.Prompt = "│ "
	ta.CharLimit = 0
	ta.SetHeight(3)
	ta.KeyMap.InsertNewline.SetKeys("alt+enter", "ctrl+j")

	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = lipgloss.NewStyle().Foreground(cAccent)

	m := &model{src: src, cfg: cfg, ctx: ctx, input: ta, spin: sp, mode: modeLoading, busy: "Reading the last reply"}
	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return err
	}
	for _, it := range m.items {
		if it.disc != nil {
			it.disc.Close()
		}
	}
	if m.resultFn != nil {
		return m.resultFn()
	}
	return nil
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, m.load())
}

func (m *model) load() tea.Cmd {
	src, cfg, ctx := m.src, m.cfg, m.ctx
	return func() tea.Msg {
		start := time.Now()
		entries, err := transcript.Entries(src.TranscriptPath)
		if err != nil {
			return loadedMsg{err: err}
		}
		turn, err := transcript.LastTurn(entries)
		if err != nil {
			return loadedMsg{err: err}
		}
		wait, cancel := context.WithTimeout(ctx, 45*time.Second)
		items, ok := prefetch.Lookup(wait, src.SessionID, turn)
		cancel()
		if ok {
			return loadedMsg{entries: entries, turn: turn, items: items, took: time.Since(start), cached: true}
		}
		items, err = agent.Extract(ctx, cfg, src.Cwd, turn)
		if err == nil {
			_ = prefetch.Save(src.SessionID, turn, items)
		}
		return loadedMsg{entries: entries, turn: turn, items: items, took: time.Since(start), err: err}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(msg.Width - 2)
		m.layout()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case loadedMsg:
		m.busy = ""
		if msg.err != nil {
			m.err = msg.err
			m.mode = modeList
			return m, nil
		}
		m.entries, m.turn = msg.entries, msg.turn
		m.items = m.items[:0]
		for _, it := range msg.items {
			m.items = append(m.items, &item{Item: it})
		}
		m.cursor = 0
		m.mode = modeList
		m.status = fmt.Sprintf("Found %d points in %.1fs", len(m.items), msg.took.Seconds())
		if msg.cached {
			m.status = fmt.Sprintf("Found %d points (prefetched)", len(m.items))
		}
		if len(m.items) == 0 {
			m.status = "No open points found. Press a to add one from the clipboard, v to read the reply."
		}
		m.layout()
		return m, nil

	case answerMsg:
		m.busy, m.pending = "", ""
		if msg.err != nil {
			m.err = msg.err
		}
		m.layout()
		m.view.GotoBottom()
		return m, nil

	case resolvedMsg:
		m.busy = ""
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.startEdit(msg.a)
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.busy != "" && m.mode != modeDiscuss {
			return m, nil
		}
		m.err = nil
		switch m.mode {
		case modeList:
			return m.keyList(msg)
		case modeEdit:
			return m.keyEdit(msg)
		case modeDiscuss:
			return m.keyDiscuss(msg)
		case modeReply, modeHelp:
			return m.keyReader(msg)
		}
	}
	return m, nil
}

func (m *model) cur() *item {
	if m.cursor < 0 || m.cursor >= len(m.items) {
		return nil
	}
	return m.items[m.cursor]
}

func (m *model) keyList(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	it := m.cur()
	m.quitOK = m.quitOK && (k.String() == "q" || k.String() == "esc")
	switch k.String() {
	case "j", "down":
		m.move(1)
	case "k", "up":
		m.move(-1)
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = len(m.items) - 1
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if it != nil {
			n := int(k.Runes[0] - '1')
			if n < len(it.Choices) {
				it.answer, it.skipped = it.Choices[n], false
				m.nextOpen()
			}
		}
	case "e", "tab":
		if it != nil {
			m.startEdit(it.answer)
		}
	case "d":
		if it != nil {
			m.startDiscuss()
		}
	case "x":
		if it != nil {
			it.answer, it.skipped = "", false
		}
	case "s":
		if it != nil {
			it.skipped = !it.skipped
			if it.skipped {
				m.nextOpen()
			}
		}
	case "a":
		return m, m.addFromClipboard()
	case "v":
		m.mode = modeReply
		m.layout()
		m.view.GotoTop()
	case "?":
		m.mode = modeHelp
		m.layout()
		m.view.GotoTop()
	case "r":
		m.mode, m.busy = modeLoading, "Reading the last reply"
		return m, tea.Batch(m.spin.Tick, m.load())
	case "enter":
		return m.finish("paste")
	case "ctrl+s":
		return m.finish("send")
	case "y":
		return m.finish("copy")
	case "q", "esc":
		if m.answered() > 0 && !m.quitOK {
			m.quitOK = true
			m.status = "You have answers that are not sent. Press q again to drop them."
			return m, nil
		}
		return m, tea.Quit
	}
	m.layout()
	return m, nil
}

func (m *model) move(d int) {
	m.cursor = max(0, min(len(m.items)-1, m.cursor+d))
}

func (m *model) nextOpen() {
	for i := 1; i <= len(m.items); i++ {
		j := (m.cursor + i) % len(m.items)
		if m.items[j].answer == "" && !m.items[j].skipped {
			m.cursor = j
			return
		}
	}
}

func (m *model) answered() int {
	n := 0
	for _, it := range m.items {
		if it.answer != "" && !it.skipped {
			n++
		}
	}
	return n
}

func (m *model) addFromClipboard() tea.Cmd {
	out, err := exec.Command("pbpaste").Output()
	q := strings.TrimSpace(string(out))
	if err != nil || q == "" {
		m.err = fmt.Errorf("the clipboard is empty: select or copy text in the agent pane first")
		return nil
	}
	label := q
	if i := strings.IndexAny(label, "\n.?!"); i > 0 {
		label = label[:i]
	}
	m.items = append(m.items, &item{Item: agent.Item{Kind: agent.KindNote, Quote: q, Label: truncate(label, 60), Recommended: -1}})
	m.cursor = len(m.items) - 1
	m.startEdit("")
	return nil
}

func (m *model) startEdit(prefill string) {
	m.mode = modeEdit
	m.input.SetValue(prefill)
	m.input.CursorEnd()
	m.input.Focus()
	m.layout()
}

func (m *model) keyEdit(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.input.Blur()
		m.mode = modeList
		m.layout()
		return m, nil
	case "enter":
		if it := m.cur(); it != nil {
			it.answer, it.skipped = strings.TrimSpace(m.input.Value()), false
			if it.answer != "" {
				m.nextOpen()
			}
		}
		m.input.Blur()
		m.mode = modeList
		m.layout()
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(k)
	return m, cmd
}

func (m *model) startDiscuss() {
	it := m.cur()
	if it.disc == nil {
		it.disc = agent.NewDiscussion(m.cfg, m.src.Cwd, m.src.SessionID, m.entries, it.Quote)
	}
	m.mode = modeDiscuss
	m.input.SetValue("")
	m.input.Focus()
	m.layout()
	m.view.GotoBottom()
}

func (m *model) keyDiscuss(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	it := m.cur()
	switch k.String() {
	case "esc":
		m.input.Blur()
		m.mode = modeList
		m.layout()
		return m, nil
	case "pgup", "pgdown":
		var cmd tea.Cmd
		m.view, cmd = m.view.Update(k)
		return m, cmd
	case "ctrl+r":
		if m.busy != "" {
			return m, nil
		}
		if len(it.disc.Turns()) == 0 {
			m.err = fmt.Errorf("ask something first, or press esc and answer directly")
			return m, nil
		}
		m.input.Blur()
		m.busy = "Writing your answer"
		cfg, ctx, cwd, quote, turns := m.cfg, m.ctx, m.src.Cwd, it.Quote, it.disc.Turns()
		return m, tea.Batch(m.spin.Tick, func() tea.Msg {
			a, err := agent.Resolve(ctx, cfg, cwd, quote, turns)
			return resolvedMsg{it: it, a: a, err: err}
		})
	case "enter":
		q := strings.TrimSpace(m.input.Value())
		if q == "" || m.busy != "" {
			return m, nil
		}
		m.input.SetValue("")
		m.pending, m.busy = q, "Thinking"
		m.layout()
		m.view.GotoBottom()
		ctx, d := m.ctx, it.disc
		return m, tea.Batch(m.spin.Tick, func() tea.Msg {
			a, err := d.Ask(ctx, q)
			return answerMsg{it: it, a: a, err: err}
		})
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(k)
	return m, cmd
}

func (m *model) keyReader(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc", "q", "v", "?":
		m.mode = modeList
		m.layout()
		return m, nil
	}
	var cmd tea.Cmd
	m.view, cmd = m.view.Update(k)
	return m, cmd
}

func (m *model) finish(how string) (tea.Model, tea.Cmd) {
	text := m.compose()
	if text == "" {
		m.status = "Nothing to send yet. Answer at least one point."
		return m, nil
	}
	target := m.src.Target
	switch how {
	case "copy":
		m.resultFn = func() error {
			cmd := exec.Command("pbcopy")
			cmd.Stdin = strings.NewReader(text)
			return cmd.Run()
		}
	default:
		m.resultFn = func() error {
			if err := rexcli.Paste(target, text, how == "send"); err != nil {
				return err
			}
			return rexcli.Focus(target)
		}
	}
	return m, tea.Quit
}

func (m *model) compose() string {
	var b strings.Builder
	n := 0
	for _, it := range m.items {
		if it.answer == "" || it.skipped {
			continue
		}
		n++
		fmt.Fprintf(&b, "%d. > %s\n   %s\n\n", n, strings.ReplaceAll(it.Quote, "\n", "\n   > "), strings.ReplaceAll(it.answer, "\n", "\n   "))
	}
	if n == 0 {
		return ""
	}
	return "My answers to your last reply:\n\n" + strings.TrimRight(b.String(), "\n")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
