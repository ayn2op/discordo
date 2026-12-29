package root

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/tview"
	"github.com/ayn2op/tview/cmd"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func dialogScreenText(t *testing.T, view tview.Widget, area tview.Rectangle) string {
	t.Helper()
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: vt.Col(area.Width), Y: vt.Row(area.Height)}))
	if err != nil {
		t.Fatal(err)
	}
	if err = screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	view.Draw(screen, area)
	return dialogScreenCells(screen, area)
}

func dialogScreenCells(screen tview.Screen, area tview.Rectangle) string {
	var text strings.Builder
	for y := 0; y < area.Height; y++ {
		for x := 0; x < area.Width; x++ {
			s, _, _ := screen.Get(x, y)
			text.WriteString(s)
		}
		text.WriteByte('\n')
	}
	return text.String()
}

type pickerBatchScreen struct {
	tview.Screen
	events chan tcell.Event
	frames int
	shown  bool
}

func (s *pickerBatchScreen) EventQ() chan tcell.Event { return s.events }

func (s *pickerBatchScreen) Show() {
	s.Screen.Show()
	s.frames++
	if s.frames == 2 {
		width, height := s.Size()
		s.shown = strings.Contains(dialogScreenCells(s, tview.Rectangle{Width: width, Height: height}), "Action 25")
		s.events <- tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)
		s.events <- tcell.NewEventKey(tcell.KeyF12, "", tcell.ModNone)
	}
}

type pickerBatchModel struct {
	Model
	activated *bool
}

func (pickerBatchModel) Init() tview.Cmd { return nil }

func (m pickerBatchModel) Update(msg tview.Msg) (pickerBatchModel, tview.Cmd) {
	if key, ok := msg.(tview.KeyMsg); ok && key.Key() == tcell.KeyF12 {
		return m, cmd.Quit{}
	}
	var command tview.Cmd
	m.Model, command = m.Model.Update(msg)
	if _, ok := command.(cmd.Quit); ok {
		*m.activated = true
	}
	return m, command
}

func TestDialogListWaitsForDrawBetweenEndAndEnter(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	choices := ui.DialogMsg{Text: "Activate a button?", List: true, Buttons: []ui.DialogButton{{Label: "Cancel"}}}
	for i := 1; i <= 25; i++ {
		choices.Buttons = append(choices.Buttons, ui.DialogButton{Label: fmt.Sprintf("Action %02d", i)})
	}
	choices.Buttons[25].Cmd = cmd.Quit{}
	m, _ = m.Update(choices)
	inner, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 80, Y: 24}))
	if err != nil {
		t.Fatal(err)
	}
	if err := inner.Init(); err != nil {
		t.Fatal(err)
	}
	screen := &pickerBatchScreen{Screen: inner, events: make(chan tcell.Event, 2)}
	defer close(screen.events)
	// tview drains both queued keys before the next Show. Retry only after Show.
	screen.events <- tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone)
	screen.events <- tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)
	var activated bool
	if err := tview.NewApplication(pickerBatchModel{Model: m, activated: &activated}, tview.WithScreen(screen)).Run(); err != nil {
		t.Fatal(err)
	}
	if activated && !screen.shown {
		t.Fatal("Enter activated Action 25 before a frame showed it")
	}
	if !activated {
		t.Fatal("Enter did not activate Action 25 after it was drawn")
	}
}

func TestDialogListInvalidatesDrawnSelection(t *testing.T) {
	for _, change := range []string{"navigate away and back", "filter to same action", "reopen", "resize message", "resize before message"} {
		t.Run(change, func(t *testing.T) {
			cfg := config.Default()
			m := NewModel(&cfg)
			choices := ui.DialogMsg{List: true, Buttons: []ui.DialogButton{{Label: "Cancel"}, {Label: "Action 1"}, {Label: "Action 2"}}}
			// At these widths an 80-column picker can have the same inner rectangle.
			area := tview.Rectangle{Width: 82, Height: 24}
			key := func(key tcell.Key, text string) tview.Msg {
				return m.dialogView().Handle(tcell.NewEventKey(key, text, tcell.ModNone), area)
			}
			press := func(k tcell.Key, text string) { m, _ = m.Update(key(k, text)) }
			m, _ = m.Update(choices)
			press(tcell.KeyDown, "")
			dialogScreenText(t, m.dialogView(), area)
			switch change {
			case "navigate away and back":
				press(tcell.KeyDown, "")
				press(tcell.KeyUp, "")
			case "filter to same action":
				press(tcell.KeyRune, "1")
			case "reopen":
				press(tcell.KeyEscape, "")
				m, _ = m.Update(choices)
				press(tcell.KeyDown, "")
			case "resize message":
				m, _ = m.Update(tcell.NewEventResize(83, 24))
			case "resize before message":
				area.Width++
			}
			if event, ok := key(tcell.KeyEnter, "").(dialogDoneMsg); ok {
				t.Fatalf("Enter selected action %d using a stale frame", event)
			}
			dialogScreenText(t, m.dialogView(), area)
			if event := key(tcell.KeyEnter, ""); event != dialogDoneMsg(1) {
				t.Fatalf("Enter after redraw = %#v, want action 1", event)
			}
		})
	}
}

func TestDialogListKeepsActionsVisible(t *testing.T) {
	for _, area := range []tview.Rectangle{{Width: 80, Height: 24}, {Width: 40, Height: 10}} {
		t.Run(fmt.Sprintf("%dx%d", area.Width, area.Height), func(t *testing.T) {
			cfg := config.Default()
			m := NewModel(&cfg)
			choices := ui.DialogMsg{Text: "Activate a button?", List: true, Buttons: []ui.DialogButton{{Label: "Cancel"}}}
			for i := 1; i <= 25; i++ {
				choices.Buttons = append(choices.Buttons, ui.DialogButton{Label: fmt.Sprintf("Action %02d", i), Cmd: cmd.Task(func() tview.Msg { return nil })})
			}
			m, _ = m.Update(choices)
			for i, choice := range choices.Buttons {
				if i > 0 {
					event := m.dialogView().Handle(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModCtrl), area)
					m, _ = m.Update(event)
				}
				rendered := dialogScreenText(t, m.dialogView(), area)
				if !strings.Contains(rendered, choice.Label) {
					t.Fatalf("focused action %d (%q) invisible:\n%s", i, choice.Label, rendered)
				}
				event := m.dialogView().Handle(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), area)
				if event != dialogDoneMsg(i) {
					t.Fatalf("Enter selected %#v, want action %d", event, i)
				}
			}
		})
	}
}

func TestDialogListDoesNotActivateClippedAction(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m, _ = m.Update(ui.DialogMsg{Text: "Activate a button?", List: true, Buttons: []ui.DialogButton{{Label: "Cancel"}, {Label: strings.Repeat("Long action ", 7), Cmd: cmd.Task(func() tview.Msg { return nil })}}})
	area := tview.Rectangle{Width: 80, Height: 24}
	event := m.dialogView().Handle(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModCtrl), area)
	m, _ = m.Update(event)
	enter := tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)
	dialogScreenText(t, m.dialogView(), area)
	if event = m.dialogView().Handle(enter, area); event != dialogDoneMsg(1) {
		t.Fatalf("wide terminal selection = %#v, want action 1", event)
	}
	area = tview.Rectangle{Width: 20, Height: 5}
	dialogScreenText(t, m.dialogView(), area)
	event = m.dialogView().Handle(enter, area)
	_, action := m.Update(event)
	if action != nil {
		t.Fatal("Enter activated an action whose label does not fit")
	}
}

func TestDialogListCancelSearchAndReset(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	choices := ui.DialogMsg{Text: "Activate a button?", List: true, Buttons: []ui.DialogButton{{Label: "Cancel"}, {Label: "Action 25", Cmd: cmd.Task(func() tview.Msg { return nil })}}}
	area := tview.Rectangle{Width: 80, Height: 24}
	m, _ = m.Update(choices)
	event := m.dialogView().Handle(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), area)
	if event != dialogDoneMsg(0) {
		t.Fatalf("default choice = %#v, want Cancel", event)
	}
	canceled, action := m.Update(event)
	if canceled.dialog != nil || action != nil {
		t.Fatal("Cancel must close without a command")
	}
	for _, s := range []string{"2", "5"} {
		event = m.dialogView().Handle(tcell.NewEventKey(tcell.KeyRune, s, tcell.ModNone), area)
		m, _ = m.Update(event)
	}
	dialogScreenText(t, m.dialogView(), area)
	event = m.dialogView().Handle(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), area)
	if event != dialogDoneMsg(1) {
		t.Fatalf("filtered selection = %#v, want action 1", event)
	}
	selected, action := m.Update(event)
	if selected.dialog != nil || action == nil {
		t.Fatal("selection did not close and return its command")
	}
	m, _ = selected.Update(choices)
	event = m.dialogView().Handle(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), area)
	if event != dialogDoneMsg(0) {
		t.Fatalf("reopened choice = %#v, want Cancel", event)
	}
	event = m.dialogView().Handle(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), area)
	m, action = m.Update(event)
	if m.dialog != nil || action != nil {
		t.Fatal("Escape must close without a command")
	}
}
