package ui

import (
	"strings"

	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/width"
)

// PollAnswer is the reply to a poll.
type PollAnswer struct {
	Selected []int  // The indexes of the chosen options.
	Other    string // The free answer, if chosen.
	Skipped  bool
}

// Poll is a question with options and a free answer. It draws a window inside
// its own area, so that it can stay inside a panel.
type Poll struct {
	Title    string
	Question string
	Options  []string
	Multiple bool // Whether several options can be chosen.
	OnSubmit func(PollAnswer)

	checked []bool // One for each option, then one for the free answer.
	items   []*pollItem
	field   *TextField
	ok      Button
	skip    Button
	offset  int  // The first choice shown.
	typing  bool // Whether the free answer field has the focus.
}

const pollWidth = 56

func (p *Poll) init() {
	if p.checked != nil {
		return
	}
	p.checked = make([]bool, len(p.Options)+1)
	if !p.Multiple {
		p.checked[0] = true // With no options, this is the free answer.
	}
	for i := range p.Options {
		p.items = append(p.items, &pollItem{poll: p, index: i})
	}
	p.field = &TextField{OnChange: func(s string) {
		if s != "" {
			p.choose(len(p.Options))
		}
	}}
	p.ok = Button{Label: i18n.T("button.ok"), OnPress: p.submit}
	p.skip = Button{Label: i18n.T("button.skip"), OnPress: p.cancel}
}

// choose marks the choice at index i.
func (p *Poll) choose(i int) {
	if !p.Multiple {
		clear(p.checked)
	}
	p.checked[i] = true
}

// Answer returns the current reply, and false when nothing valid is chosen.
func (p *Poll) Answer() (PollAnswer, bool) {
	p.init()
	var a PollAnswer
	for i := range p.Options {
		if p.checked[i] {
			a.Selected = append(a.Selected, i)
		}
	}
	if p.checked[len(p.Options)] {
		a.Other = strings.TrimSpace(p.field.Text())
		// A free answer that is chosen but empty is not valid alone.
		if a.Other == "" && !p.Multiple {
			return a, false
		}
	}
	return a, len(a.Selected) > 0 || a.Other != ""
}

func (p *Poll) submit() {
	if a, ok := p.Answer(); ok && p.OnSubmit != nil {
		p.OnSubmit(a)
	}
}

func (p *Poll) cancel() {
	p.init()
	if p.OnSubmit != nil {
		p.OnSubmit(PollAnswer{Skipped: true})
	}
}

// HandleKey answers with enter and skips with escape.
func (p *Poll) HandleKey(k input.Key) bool {
	switch {
	case isKey(k, input.KeyEnter):
		// As on an option, enter in the field answers with what it holds.
		if p.typing && !p.Multiple {
			p.choose(len(p.Options))
		}
		p.submit()
	case isKey(k, input.KeyEscape):
		p.cancel()
	default:
		return pressHotkey(k, []*Button{&p.ok, &p.skip})
	}
	return true
}

// Hints describes the keys of the poll.
func (p *Poll) Hints() []Hint {
	hints := []Hint{{"enter", "answer"}, {"esc", "skip"}, {"up/down", "move"}}
	if p.Multiple {
		hints = append(hints, Hint{"space", "toggle"})
	}
	return hints
}

func (p *Poll) mark(i int) string {
	switch {
	case p.Multiple && p.checked[i]:
		return "[x] "
	case p.Multiple:
		return "[ ] "
	case p.checked[i]:
		return "(*) "
	}
	return "( ) "
}

// Draw shows the poll centered in the canvas.
func (p *Poll) Draw(c Canvas) {
	p.init()
	cw, ch := c.Size()
	w := min(pollWidth, cw-2)
	if w < 12 || ch < 6 {
		return
	}
	text := w - 6

	question := Wrap(p.Question, text)
	choices := len(p.Options) + 1
	// The frame, the title, the line above the buttons and the buttons take
	// five rows. A blank line follows the question when there is room.
	h := min(len(question)+choices+6, ch)
	blank := 0
	if h == len(question)+choices+6 {
		blank = 1
	}
	// A short area cuts the question before the choices.
	shown := max(min(len(question), h-5-blank-min(choices, 3)), 0)
	rows := max(h-5-blank-shown, 1)

	r := Rect{X: (cw - w) / 2, Y: (ch - h) / 2, W: w, H: h}
	c.Shadow(r)
	c = c.Sub(r).OnDialog().WithScope(p)
	c.Clear(c.Base())
	c.LineBox(c.Bounds().Inset(1, 0), c.Base())
	c.separator(1, h-3, w-2, c.Base())
	if p.Title != "" {
		c.Text(3, 1, Ellipsis(p.Title, text), c.Base())
	}
	for i := range shown {
		c.Text(3, 2+i, question[i], c.Base())
	}

	// Scroll so that the focused choice is visible.
	for i, item := range p.items {
		if c.Focused(item) {
			p.offset = max(min(p.offset, i), i-rows+1)
		}
	}
	p.typing = c.Focused(p.field)
	if p.typing {
		p.offset = max(min(p.offset, choices-1), choices-rows)
	}
	p.offset = max(min(p.offset, choices-rows), 0)

	// Choices out of view are given an empty area, so that they stay
	// reachable with the keyboard.
	top := 2 + shown + blank
	row := func(i int) Canvas {
		y := i - p.offset
		if y < 0 || y >= rows {
			return c.Sub(Rect{X: 3, Y: top})
		}
		return c.Sub(Rect{X: 3, Y: top + y, W: text, H: 1})
	}
	for i, item := range p.items {
		item.Draw(row(i))
	}

	other := row(len(p.Options))
	label := p.mark(len(p.Options)) + i18n.T("poll.other")
	if len(p.Options) == 0 {
		label = i18n.T("poll.answer")
	}
	other.Text(0, 0, label, other.Base())
	ow, oh := other.Size()
	at := width.String(label)
	p.field.Draw(other.Sub(Rect{X: at, W: max(ow-at, 0), H: oh}))

	setHotkeys([]*Button{&p.ok, &p.skip})
	total := p.ok.Width() + 2 + p.skip.Width()
	x := max((w-total)/2, 2)
	p.ok.Draw(c.Sub(Rect{X: x, Y: h - 2, W: p.ok.Width(), H: 1}))
	p.skip.Draw(c.Sub(Rect{X: x + p.ok.Width() + 2, Y: h - 2, W: p.skip.Width(), H: 1}))
}

// pollItem is one option of a poll.
type pollItem struct {
	poll  *Poll
	index int
}

// Draw shows the option.
func (i *pollItem) Draw(c Canvas) {
	focused := c.Interactive(i)
	mark := i.poll.mark(i.index)
	w, _ := c.Size()
	c.Text(0, 0, mark+Ellipsis(i.poll.Options[i.index], max(w-width.String(mark), 0)), focusStyle(c, focused))
}

// Handle chooses the option. With a single choice, enter also answers.
func (i *pollItem) Handle(ev input.Event) bool {
	p := i.poll
	_, click := isClick(ev)
	switch {
	case (click || isSpace(ev)) && p.Multiple:
		p.checked[i.index] = !p.checked[i.index]
	case click || isSpace(ev):
		p.choose(i.index)
	case isKey(ev, input.KeyEnter) && !p.Multiple:
		p.choose(i.index)
		p.submit()
	default:
		return false
	}
	return true
}
