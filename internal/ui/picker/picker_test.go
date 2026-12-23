package picker

import (
	"path/filepath"
	"testing"

	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/tview"
	"github.com/ayn2op/tview/picker"
	"github.com/ayn2op/tview/text"
	"github.com/gdamore/tcell/v3"
)

func newTestModel(t *testing.T) Model {
	t.Helper()
	cfg, err := config.Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}

	m := NewModel(cfg, "Channels")
	m.SetItems(picker.Items{
		{Content: text.New("first"), FilterText: "first"},
		{Content: text.New("second"), FilterText: "second"},
	})
	return m
}

// press sends a key to the picker and applies the message it answers with, as the chat model does.
func press(t *testing.T, m Model, key tcell.Key) Model {
	t.Helper()
	area := tview.Rectangle{Width: 40, Height: 10}
	msg := m.View(func(picker.Item) tview.Msg { return nil }, nil).Handle(tcell.NewEventKey(key, "", tcell.ModNone), area)
	if msg == nil {
		t.Fatalf("key %v produced no message", key)
	}

	m, _ = m.Update(msg)
	return m
}

func selectedText(t *testing.T, m Model) string {
	t.Helper()
	item, ok := m.Selected()
	if !ok {
		t.Fatal("no item is selected")
	}
	return item.FilterText
}

// TestModelArrowSelection covers moving the selection with the arrow keys, which a picker leaves free by being typed into.
func TestModelArrowSelection(t *testing.T) {
	m := newTestModel(t)
	if got := selectedText(t, m); got != "first" {
		t.Fatalf("selected = %q, want the first item", got)
	}

	m = press(t, m, tcell.KeyDown)
	if got := selectedText(t, m); got != "second" {
		t.Fatalf("down selected %q, want the second item", got)
	}

	m = press(t, m, tcell.KeyUp)
	if got := selectedText(t, m); got != "first" {
		t.Fatalf("up selected %q, want the first item", got)
	}
}
