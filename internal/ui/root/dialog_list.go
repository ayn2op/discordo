package root

import (
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/tview"
	"github.com/ayn2op/tview/box"
	"github.com/ayn2op/tview/center"
	"github.com/ayn2op/tview/layout"
	"github.com/ayn2op/tview/list"
	"github.com/ayn2op/tview/picker"
	"github.com/ayn2op/tview/text"
)

type dialogSearchMsg picker.SearchState

func (m Model) dialogListView() tview.Widget {
	style := m.cfg.Theme.Dialog.Style.Style
	items := make(picker.Items, len(m.dialog.Buttons))
	for i, button := range m.dialog.Buttons {
		items[i] = picker.Item{
			Content:    text.New(button.Label).Wrapping(text.WrappingWordOrGlyph).Style(style),
			FilterText: button.Label,
			Reference:  dialogDoneMsg(i),
		}
	}
	selection := ui.SelectionKeybind(m.cfg.Keybinds.Picker.SelectionKeybinds)
	p := picker.New(items, &m.dialogSearch).
		ListKeybind(func(key tview.KeyMsg) list.Action {
			if action := selection(key); action != list.ActionNone {
				return action
			}
			return list.DefaultKeybind(key)
		}).
		OnChange(func(s *picker.SearchState) tview.Msg { return dialogSearchMsg(*s) }).
		OnSelect(func(item picker.Item) tview.Msg { return item.Reference }).
		OnCancel(dialogDoneMsg(-1))
	selected, _ := m.dialogSearch.Selected(items)
	frame := box.New(p).
		Title(text.New(m.dialog.Text).Style(style)).
		Borders(tview.BordersAll).
		Background(style.GetBackground()).
		Width(layout.Fixed(m.cfg.Picker.Width)).
		Height(layout.Fixed(m.cfg.Picker.Height))
	return actionPicker{Widget: center.New(frame), frame: frame, selected: selected.Content, drawn: m.dialogDrawn}
}

// actionPicker accepts non-Cancel actions only from a frame showing the whole selected label.
type actionPicker struct {
	tview.Widget
	frame    box.Widget
	selected tview.Widget
	drawn    *tview.Rectangle
}

func (w actionPicker) Draw(screen tview.Screen, area tview.Rectangle) {
	w.Widget.Draw(screen, area)
	*w.drawn = tview.Rectangle{}
	size := w.frame.Layout(layout.Limits{Max: area.Size()})
	inner := w.frame.InnerArea(tview.Rectangle{Width: size.Width, Height: size.Height})
	// The picker takes two rows for the query and reserves one scrollbar column.
	if w.selected == nil || inner.Width < 3 || inner.Height <= 2 {
		return
	}
	label := w.selected.Layout(layout.Limits{Max: layout.Size{Width: inner.Width - 1}, Infinite: layout.Axes{Height: true}})
	if label.Height > 0 && label.Height <= inner.Height-2 {
		*w.drawn = area
	}
}

func (w actionPicker) Handle(msg tview.Msg, area tview.Rectangle) tview.Msg {
	if *w.drawn != area {
		*w.drawn = tview.Rectangle{}
	}
	if _, ok := msg.(tview.MouseMsg); ok {
		// Independent mouse scrolling can move the selected item out of view.
		return nil
	}
	out := w.Widget.Handle(msg, area)
	if action, ok := out.(dialogDoneMsg); ok && action > 0 && w.drawn.Width == 0 {
		// The model ignores this key while the dialog is open, but tview schedules a redraw.
		return msg
	}
	return out
}
