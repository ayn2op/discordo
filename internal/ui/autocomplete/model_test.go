package autocomplete

import (
	"path/filepath"
	"testing"

	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/tview"
	tviewimage "github.com/ayn2op/tview/image"
	"github.com/ayn2op/tview/text"
	"github.com/gdamore/tcell/v3"
)

// item is an item drawn as its text.
type item string

func (i item) Insert() string { return string(i) }

func (i item) Line(map[discord.URL]tviewimage.Widget) []text.Span {
	return []text.Span{{Text: string(i)}}
}

func TestNewModel(t *testing.T) {
	t.Run("shows no items", func(t *testing.T) {
		if m := NewModel(nil); m.Visible() {
			t.Fatal("a new list shows items")
		}
	})
	t.Run("selects nothing", func(t *testing.T) {
		if _, ok := NewModel(nil).Selected(); ok {
			t.Fatal("a new list selected an item")
		}
	})
}

func TestModelUpdate(t *testing.T) {
	m := NewModel(nil)
	t.Run("items select the first", func(t *testing.T) {
		m, _ = m.Update(SetItemsMsg{"Emojis", []Item{item("😀"), item("😃")}})
		if item, ok := m.Selected(); !ok || item.Insert() != "😀" {
			t.Errorf("selected %v, %v, want the first item", item, ok)
		}
	})
	t.Run("no items hide the list", func(t *testing.T) {
		if m, _ = m.Update(SetItemsMsg{}); m.Visible() {
			t.Error("a hidden list shows items")
		}
	})
}

// press sends a key to the list and applies the message it answers with, as the composer does.
func press(t *testing.T, m Model, key tcell.Key) Model {
	t.Helper()
	msg := m.View().Handle(tcell.NewEventKey(key, "", tcell.ModNone), tview.Rectangle{Width: 40, Height: 10})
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
	return item.Insert()
}

// TestModelArrowSelection covers moving the selection with the arrow keys, which the composer
// leaves free while completing: up does not edit the last message while suggestions are shown.
func TestModelArrowSelection(t *testing.T) {
	cfg, err := config.Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}

	m := NewModel(cfg)
	m, _ = m.Update(SetItemsMsg{"Emojis", []Item{item("😀"), item("😃")}})

	m = press(t, m, tcell.KeyDown)
	if got := selectedText(t, m); got != "😃" {
		t.Fatalf("down selected %q, want the second item", got)
	}

	m = press(t, m, tcell.KeyUp)
	if got := selectedText(t, m); got != "😀" {
		t.Fatalf("up selected %q, want the first item", got)
	}
}
