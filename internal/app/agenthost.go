package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aptecstudio/apcode/internal/activity"
	"github.com/aptecstudio/apcode/internal/agent"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/input"
	"github.com/aptecstudio/apcode/internal/tools"
	"github.com/aptecstudio/apcode/internal/ui"
)

// post runs a function in the goroutine of the interface. The tests have no
// loop, so there the functions wait in a queue until flush runs them.
func (a *App) post(f func()) {
	if !a.inline {
		a.ui.Post(f)
		return
	}
	a.queueMu.Lock()
	a.queue = append(a.queue, f)
	a.queueMu.Unlock()
}

// flush runs the functions that were posted, in a test.
func (a *App) flush() {
	for {
		a.queueMu.Lock()
		queue := a.queue
		a.queue = nil
		a.queueMu.Unlock()
		if len(queue) == 0 {
			return
		}
		for _, f := range queue {
			f()
		}
	}
}

// agentHost is what the tools of an agent use to reach the user and the
// editor. Its methods are called from the goroutine of the agent: what they
// show is posted to the interface, and what needs an answer waits for it.
type agentHost struct {
	a    *App
	g    *agentPanel
	base int // The calls of the agent before this host, which share the conversation.
}

// newToolSet makes the tools of the agent of a panel.
func (g *agentPanel) newToolSet() (*tools.Set, error) {
	a := g.p.app
	var hidden []string
	for _, p := range a.config.Agents.Profiles {
		if p.CredentialsEnv != "" {
			hidden = append(hidden, p.CredentialsEnv)
		}
	}
	return tools.New(tools.Config{
		Root:        g.p.root,
		Permissions: g.profile.Permissions,
		Host:        &agentHost{a: a, g: g, base: g.calls},
		HideEnv:     hidden,
	})
}

// wait gives the answer of a dialog, or stops when the context ends, taking the
// dialog away.
func wait[T any](ctx context.Context, a *App, answer <-chan T, closeDialog func()) (T, error) {
	select {
	case v := <-answer:
		return v, nil
	case <-ctx.Done():
		a.post(closeDialog)
		var zero T
		return zero, ctx.Err()
	}
}

// Approve asks the user to allow a request.
func (h *agentHost) Approve(ctx context.Context, r tools.Request) (tools.Decision, error) {
	answer := make(chan tools.Decision, 1)
	var dialog *ui.Dialog
	h.a.post(func() {
		name, detail := h.g.profile.Name, ellipsize(r.Detail, 400)
		title, text := i18n.T("agents.approve_run_title"), i18n.T("agents.approve_run", name, detail)
		switch r.Kind {
		case tools.OutsideProject:
			title, text = i18n.T("agents.approve_outside_title"), i18n.T("agents.approve_outside", name, detail)
		case tools.ReadFiles:
			title, text = i18n.T("agents.approve_read_title"), i18n.T("agents.approve_read", name, detail)
		case tools.AgentPermission:
			title, text = i18n.T("agents.approve_agent_title"), i18n.T("agents.approve_agent", name, detail)
		}
		reply := func(d tools.Decision) func() {
			return func() {
				h.g.p.record(name, activity.Permission, fmt.Sprintf("%s -> %s", detail, decisionWord(d)))
				answer <- d
			}
		}
		dialog = h.a.ui.Message(title, text,
			&ui.Button{Label: i18n.T("agents.allow_once"), OnPress: reply(tools.Once)},
			&ui.Button{Label: i18n.T("agents.allow_session"), OnPress: reply(tools.Session)},
			&ui.Button{Label: i18n.T("agents.deny"), OnPress: reply(tools.Denied)})
		// Nothing is done by pressing enter at once, or escape.
		dialog.Default = 2
		dialog.OnCancel = reply(tools.Denied)
		h.a.ui.Focus(dialog.Buttons[2])
	})
	return wait(ctx, h.a, answer, func() {
		if dialog != nil {
			dialog.Close()
		}
	})
}

// ellipsize cuts a long text.
func ellipsize(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}

// Review shows a change, and reports whether the user accepts it.
func (h *agentHost) Review(ctx context.Context, c tools.Change) (bool, error) {
	answer := make(chan bool, 1)
	var dialog *ui.Dialog
	h.a.post(func() {
		header := i18n.T("agents.review_edit", c.Path)
		switch {
		case c.Created:
			header = i18n.T("agents.review_new", c.Path)
		case c.Deleted:
			header = i18n.T("agents.review_delete", c.Path)
		}
		view := &diffView{lines: tools.Hunks(c.Lines, 3)}
		if h.unsaved(c.Path) {
			header += "\n" + i18n.T("agents.review_unsaved")
		}
		rows := 3
		dialog = &ui.Dialog{
			Title: i18n.T("agents.review_title"), Width: 90, Height: 30,
			Body: stack{{&ui.Label{Text: header}, rows}, {view, 100}},
		}
		reply := func(ok bool) func() {
			return func() {
				dialog.Close()
				h.g.p.record(h.g.profile.Name, activity.Review, fmt.Sprintf("%s -> %s", c.Path, acceptWord(ok)))
				answer <- ok
			}
		}
		dialog.Buttons = []*ui.Button{
			{Label: i18n.T("agents.apply"), OnPress: reply(true)},
			{Label: i18n.T("agents.reject"), OnPress: reply(false)},
		}
		dialog.Default = 1
		dialog.OnCancel = func() { answer <- false }
		h.a.ui.Open(dialog)
	})
	return wait(ctx, h.a, answer, func() {
		if dialog != nil {
			dialog.Close()
		}
	})
}

// unsaved reports whether a file of the project is open with changes that are
// not saved.
func (h *agentHost) unsaved(path string) bool {
	for _, d := range h.g.p.docs {
		if d.rel == path && d.modified() {
			return true
		}
	}
	return false
}

// Show tells about the progress of a call.
func (h *agentHost) Show(act tools.Activity) {
	h.a.post(func() {
		g := h.g
		call := h.base + act.ID
		g.calls = max(g.calls, call)
		state := agent.ToolRunning
		switch act.State {
		case tools.Done:
			state = agent.ToolDone
		case tools.Failed:
			state = agent.ToolFailed
		}
		g.conv.Activity(call, act.Title, act.Text, state)
		if state != agent.ToolRunning {
			g.p.record(g.profile.Name, activity.Tool, toolDetail(act.Title, act.Text, state))
		}
	})
}

// Changed tells that a file was written or deleted: the tree and the editor
// follow, unless the user has changes in the editor, which the conflict
// handling of saving takes care of.
func (h *agentHost) Changed(path string) {
	h.a.post(func() {
		p := h.g.p
		p.record(h.g.profile.Name, activity.Write, h.relative(path))
		p.tree.refresh()
		for _, d := range p.docs {
			if filepath.Clean(d.path) != filepath.Clean(path) && !sameFile(d.path, path) {
				continue
			}
			if !d.modified() {
				d.load()
			}
		}
		p.updateTabs()
		h.a.refreshGit()
	})
}

// relative gives a path of a file of the project as the project names it.
func (h *agentHost) relative(path string) string {
	if rel, err := filepath.Rel(h.g.p.root, path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}
	return path
}

func decisionWord(d tools.Decision) string {
	switch d {
	case tools.Once:
		return "once"
	case tools.Session:
		return "session"
	}
	return "denied"
}

func acceptWord(ok bool) string {
	if ok {
		return "accepted"
	}
	return "rejected"
}

// sameFile reports whether two paths lead to the same file.
func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// Open shows a file in the editor. The focus stays where it was, so that the
// user keeps writing.
func (h *agentHost) Open(rel string) error {
	h.a.post(func() {
		focused := h.a.ui.Focused()
		h.g.p.openFile(rel)
		h.a.ui.Focus(focused)
	})
	return nil
}

// Handoff gives a task to another agent of the project, after the user allows
// it. The other agent gets it as a message, and answers in its own panel.
func (h *agentHost) Handoff(ctx context.Context, to, task string) (string, error) {
	type outcome struct {
		text string
		err  error
	}
	answer := make(chan outcome, 1)
	var dialog *ui.Dialog
	h.a.post(func() {
		p, from := h.g.p, h.g
		target := p.agentFor(to, from)
		profile, hasProfile := h.a.config.Agents.Profile(to)
		switch {
		case to == from.profile.Name && target == nil:
			answer <- outcome{err: errors.New(i18n.T("agents.handoff_self"))}
			return
		case target == nil && !hasProfile:
			var names []string
			for _, other := range p.agents {
				if other != from {
					names = append(names, other.profile.Name)
				}
			}
			for _, pr := range h.a.config.Agents.Profiles {
				if pr.Name != from.profile.Name && !slices.Contains(names, pr.Name) {
					names = append(names, pr.Name)
				}
			}
			answer <- outcome{err: fmt.Errorf("there is no agent named %q; the agents are: %s", to, strings.Join(names, ", "))}
			return
		case target != nil && target.status == agentWorking:
			answer <- outcome{err: errors.New(i18n.T("agents.handoff_busy", to))}
			return
		}
		deliver := func(allowed bool) func() {
			return func() {
				p.record(from.profile.Name, activity.Handoff, fmt.Sprintf("-> %s: %s (%s)", to, task, acceptWord(allowed)))
				if !allowed {
					answer <- outcome{err: tools.ErrDenied}
					return
				}
				if target == nil {
					h.a.startAgent(p, profile)
					target = p.agents[len(p.agents)-1]
					// The new panel took the focus: it goes back to where it was.
					h.a.ui.Focus(from.input)
				}
				target.submit(i18n.T("agents.handoff_message", from.profile.Name, task), false)
				answer <- outcome{text: fmt.Sprintf("the task was handed over to %s, which answers in its own panel", to)}
			}
		}
		dialog = h.a.ui.Message(i18n.T("agents.handoff_title"),
			i18n.T("agents.handoff_text", from.profile.Name, to, ellipsize(task, 600)),
			&ui.Button{Label: i18n.T("agents.handoff_allow"), OnPress: deliver(true)},
			&ui.Button{Label: i18n.T("agents.deny"), OnPress: deliver(false)})
		dialog.Default = 1
		dialog.OnCancel = deliver(false)
		h.a.ui.Focus(dialog.Buttons[1])
	})
	out, err := wait(ctx, h.a, answer, func() {
		if dialog != nil {
			dialog.Close()
		}
	})
	if err != nil {
		return "", err
	}
	return out.text, out.err
}

// Ask puts a poll to the user.
func (h *agentHost) Ask(ctx context.Context, q tools.Poll) (tools.Answer, error) {
	answer := make(chan tools.Answer, 1)
	var overlay *pollOverlay
	h.a.post(func() {
		overlay = &pollOverlay{Poll: &ui.Poll{
			Title:    i18n.T("agents.poll_title", h.g.profile.Name),
			Question: q.Question,
			Options:  q.Options,
			Multiple: q.Multiple,
		}}
		overlay.OnSubmit = func(a ui.PollAnswer) {
			h.a.ui.Close(overlay)
			reply := tools.Answer{Other: a.Other, Skipped: a.Skipped}
			for _, i := range a.Selected {
				reply.Selected = append(reply.Selected, q.Options[i])
			}
			answer <- reply
		}
		h.a.ui.Open(overlay)
	})
	return wait(ctx, h.a, answer, func() {
		if overlay != nil {
			h.a.ui.Close(overlay)
		}
	})
}

// pollOverlay shows a poll above the screen. The poll draws its own window.
type pollOverlay struct {
	*ui.Poll
}

// Bounds covers the screen, and the poll centers itself in it.
func (o *pollOverlay) Bounds(w, h int) ui.Rect {
	return ui.Rect{W: w, H: h}
}

// diffView shows the lines of a difference, which can be scrolled.
type diffView struct {
	lines  []tools.Line
	offset int
	height int
}

// Draw shows the lines, with the added ones and the removed ones in color.
func (v *diffView) Draw(c ui.Canvas) {
	w, h := c.Size()
	v.height = h
	c.Interactive(v)
	v.offset = max(min(v.offset, len(v.lines)-h), 0)
	th := c.Theme()
	for y := 0; y < h && v.offset+y < len(v.lines); y++ {
		l := v.lines[v.offset+y]
		style := c.Base()
		switch l.Op {
		case tools.Insert:
			style = th.Added
		case tools.Remove:
			style = th.Removed
		case tools.Hunk:
			c.Text(0, y, ui.Ellipsis(l.Text, w), c.Secondary())
			continue
		}
		c.Text(0, y, ui.Ellipsis(string(rune(l.Op))+" "+strings.ReplaceAll(l.Text, "\t", "    "), w), style)
	}
}

// HandleKey scrolls with the arrows and the page keys.
func (v *diffView) HandleKey(k input.Key) bool {
	if k.Mod != 0 {
		return false
	}
	page := max(v.height-1, 1)
	switch k.Code {
	case input.KeyUp:
		v.offset--
	case input.KeyDown:
		v.offset++
	case input.KeyPageUp:
		v.offset -= page
	case input.KeyPageDown:
		v.offset += page
	case input.KeyHome:
		v.offset = 0
	case input.KeyEnd:
		v.offset = len(v.lines)
	default:
		return false
	}
	v.offset = max(v.offset, 0)
	return true
}

// Handle scrolls with the wheel.
func (v *diffView) Handle(ev input.Event) bool {
	m, ok := ev.(input.Mouse)
	if !ok {
		return false
	}
	switch m.Button {
	case input.WheelUp:
		v.offset = max(v.offset-3, 0)
	case input.WheelDown:
		v.offset += 3
	default:
		return false
	}
	return true
}

// Hints describes the keys of the view.
func (v *diffView) Hints() []ui.Hint {
	return []ui.Hint{{Key: "up/down", Text: "scroll"}, {Key: "pgup/pgdn", Text: "scroll"}}
}
