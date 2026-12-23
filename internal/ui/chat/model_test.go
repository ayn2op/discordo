package chat

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/arikawa/v3/gateway"
	"github.com/ayn2op/arikawa/v3/utils/httputil/httpdriver"
	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/discordo/internal/favorites"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/discordo/internal/ui/chat/messageslist"
	"github.com/ayn2op/discordo/internal/ui/images"
	"github.com/ayn2op/tview"
	"github.com/ayn2op/tview/cmd"
	tviewimage "github.com/ayn2op/tview/image"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func newTestModel(t *testing.T) *Model {
	t.Helper()
	cfg, err := config.Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(cfg, "")
	// Bookmarks go to a file of the test's own, not to the one the user running the tests has.
	m.favorites = favorites.Open(filepath.Join(t.TempDir(), "favorites.toml"))
	return &m
}

// recorder answers every API request with no content, recording the paths deleted, so that a test
// may see what was asked of Discord without reaching it.
type recorder struct {
	deleted []string
}

// recordRequests makes the model's API requests go to a recorder rather than Discord, and returns it.
func recordRequests(m *Model) *recorder {
	rec := &recorder{}
	m.state.Client.Client.Client = rec
	return rec
}

func (r *recorder) NewRequest(ctx context.Context, method, url string) (httpdriver.Request, error) {
	return httpdriver.NewMockRequestWithContext(ctx, method, url, nil, nil), nil
}

func (r *recorder) Do(req httpdriver.Request) (httpdriver.Response, error) {
	if request, ok := req.(*httpdriver.MockRequest); ok && request.Method == http.MethodDelete {
		r.deleted = append(r.deleted, request.GetPath())
	}

	return httpdriver.NewMockResponse(httpdriver.NoContent, nil, nil), nil
}

// chatArea is the area the whole chat is laid out in to press a key in it, and maxCommandHops bounds how
// many commands one key may set off, so a loop of them fails the test rather than hanging it.
var chatArea = tview.Rectangle{Width: 120, Height: 40}

const maxCommandHops = 16

// press feeds key to the view and returns every message it and its commands produce, as the event loop does.
func press(t *testing.T, m *Model, key tview.Msg) []tview.Msg {
	t.Helper()
	var produced []tview.Msg
	pending := []tview.Msg{m.View().Handle(key, chatArea)}
	for range maxCommandHops {
		if len(pending) == 0 {
			return produced
		}

		msg := pending[0]
		pending = pending[1:]
		if msg == nil {
			continue
		}

		produced = append(produced, msg)

		var command tview.Cmd
		*m, command = m.Update(msg)
		pending = append(pending, runTasks(command)...)
	}

	t.Fatal("the commands a key set off did not settle")
	return nil
}

// runTasks runs every task in command, flattening batches, and returns the messages they come back with.
func runTasks(command tview.Cmd) []tview.Msg {
	switch command := command.(type) {
	case cmd.Task:
		return []tview.Msg{command()}
	case cmd.Batch:
		var msgs []tview.Msg
		for _, command := range command {
			msgs = append(msgs, runTasks(command)...)
		}
		return msgs
	}

	return nil
}

// composerSize is the area the composer is drawn in to read what it shows.
var composerSize = tview.Rectangle{Width: 40, Height: 5}

// composerText returns everything the composer draws, including its title.
func composerText(t *testing.T, m *Model) string {
	t.Helper()
	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: vt.Col(composerSize.Width), Y: vt.Row(composerSize.Height)}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()

	m.composer.View().Draw(screen, composerSize)

	var drawn strings.Builder
	for y := range composerSize.Height {
		for x := range composerSize.Width {
			str, _, _ := screen.Get(x, y)
			drawn.WriteString(str)
		}
	}
	return drawn.String()
}

// drain applies msg and whatever the commands it returns produce, as the event loop does.
func drain(t *testing.T, m *Model, msg tview.Msg) {
	t.Helper()
	pending := []tview.Msg{msg}
	for range maxCommandHops {
		if len(pending) == 0 {
			return
		}

		msg := pending[0]
		pending = pending[1:]
		if msg == nil {
			continue
		}

		var command tview.Cmd
		*m, command = m.Update(msg)
		pending = append(pending, runTasks(command)...)
	}

	t.Fatal("the commands did not settle")
}

func TestModelView(t *testing.T) {
	t.Run("typing in the channels picker", func(t *testing.T) {
		m := newTestModel(t)
		m.openPicker()
		area := tview.Rectangle{Width: 120, Height: 40}
		// The picker's action passes through the panes below it, which must leave it alone.
		msg := m.View().Handle(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModNone), area)
		if msg == nil {
			t.Fatal("typing produced no message")
		}
		if _, ok := msg.(paneMsg); ok {
			t.Fatalf("the picker's action was marked for a pane: %v", msg)
		}
		*m, _ = m.Update(msg)
	})

	t.Run("marking read in the inbox", func(t *testing.T) {
		m := newTestModel(t)
		m.toggleInbox()
		area := tview.Rectangle{Width: 120, Height: 40}
		// The key is not one the query takes, so it reaches the inbox through Update rather than being typed.
		key := tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModCtrl)
		if msg := m.View().Handle(key, area); msg != key {
			t.Fatalf("the inbox's key was taken by a widget: %v", msg)
		}
		if *m, _ = m.Update(key); m.overlay != overlayInbox {
			t.Fatal("marking read closed the inbox")
		}
	})
}

func TestModelToggleInbox(t *testing.T) {
	m := newTestModel(t)
	m.toggleInbox()
	if m.overlay != overlayInbox {
		t.Fatalf("overlay = %v, want the inbox", m.overlay)
	}

	m.toggleInbox()
	if m.overlay != overlayNone {
		t.Fatalf("overlay = %v, want none", m.overlay)
	}
}

func TestModelUpdate(t *testing.T) {
	t.Run("erasing an edited message and submitting deletes it", func(t *testing.T) {
		m := newTestModel(t)
		rec := recordRequests(m)
		// Only the author may delete their own message.
		if err := m.state.MyselfSet(discord.User{ID: 1}, false); err != nil {
			t.Fatal(err)
		}

		// The composer is only enabled where the user may send, which needs no permission in a direct message.
		channel := discord.Channel{ID: 1, Type: discord.DirectMessage}
		const content = "hello"
		m.messagesList.SetChannel(&channel, []discord.Message{{ID: 3, ChannelID: 1, Author: discord.User{ID: 1}, Content: content}})
		m.composer.SetChannel(&channel)
		m.setFocus(paneComposer)
		m.syncPanes()

		press(t, m, tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone))
		if !strings.Contains(composerText(t, m), "Editing") {
			t.Fatal("up did not start editing the last message")
		}

		for range content {
			press(t, m, tcell.NewEventKey(tcell.KeyBackspace2, "", tcell.ModNone))
		}

		for _, msg := range press(t, m, tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)) {
			if _, ok := msg.(ui.DialogMsg); ok {
				t.Fatal("submitting an erased edit asked to confirm the deletion")
			}
		}

		if want := "/channels/1/messages/3"; !slices.ContainsFunc(rec.deleted, func(path string) bool {
			return strings.HasSuffix(path, want)
		}) {
			t.Fatalf("deleted %v, want one of them to end in %q", rec.deleted, want)
		}
	})

	t.Run("deleting the edited message stops the edit", func(t *testing.T) {
		m := newTestModel(t)
		message := discord.Message{ID: 3, ChannelID: 1, Author: discord.User{ID: 1}}
		m.composer.StartEdit(message)
		if !strings.Contains(composerText(t, m), "Editing") {
			t.Fatal("the composer is not showing an edit to begin with")
		}

		*m, _ = m.Update(&gateway.MessageDeleteEvent{ID: message.ID, ChannelID: message.ChannelID})
		if strings.Contains(composerText(t, m), "Editing") {
			t.Fatal("the composer kept editing a deleted message")
		}
	})

	t.Run("a reminder time that cannot be read keeps its prompt open", func(t *testing.T) {
		m := newTestModel(t)
		drain(t, m, messageslist.ShowReminderPromptMsg{
			Set: func(string) (tview.Cmd, error) { return nil, errors.New("unreadable") },
		})
		if m.overlay != overlayReminderPrompt {
			t.Fatal("the prompt did not open")
		}

		// Typing a time it cannot read and submitting must leave the prompt up to be corrected.
		area := tview.Rectangle{Width: 120, Height: 40}
		for _, event := range []tview.Msg{
			tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone),
			tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone),
		} {
			drain(t, m, m.View().Handle(event, area))
		}

		if m.overlay != overlayReminderPrompt {
			t.Fatal("the prompt closed on a time it could not read")
		}
	})

	t.Run("typing expires unless extended", func(t *testing.T) {
		m := newTestModel(t)
		t.Run("extended", func(t *testing.T) {
			m.addTyper(1)
			m.addTyper(1)
			*m, _ = m.Update(typingExpiredMsg{userID: 1})
			if _, ok := m.typers[1]; !ok {
				t.Fatal("an extended typing indicator expired early")
			}
		})
		t.Run("expired", func(t *testing.T) {
			m.typers[1] = time.Now().Add(-time.Second)
			*m, _ = m.Update(typingExpiredMsg{userID: 1})
			if _, ok := m.typers[1]; ok {
				t.Fatal("the typing indicator did not expire")
			}
		})
	})
}

func TestModelAddMessageOrNotify(t *testing.T) {
	for _, tt := range []struct {
		name          string
		focused       bool
		whenUnfocused bool
		want          bool
	}{
		{"focused", true, true, false},
		{"unfocused", false, true, true},
		{"unfocused but disabled", false, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel(t)
			m.cfg.Notifications.WhenUnfocused = tt.whenUnfocused
			// Loading an avatar is a command too.
			m.cfg.UI.MessagesList.Avatars.Preview = false
			m.setSelectedChannel(&discord.Channel{ID: 1})
			*m, _ = m.Update(tcell.NewEventFocus(tt.focused))
			command := m.addMessageOrNotify(&gateway.MessageCreateEvent{ID: 1, ChannelID: 1})
			if got := !empty(command); got != tt.want {
				t.Fatalf("notified = %v, want %v", got, tt.want)
			}
		})
	}
}

// empty reports whether command does nothing.
func empty(command tview.Cmd) bool {
	batch, ok := command.(cmd.Batch)
	if !ok {
		return command == nil
	}
	for _, command := range batch {
		if !empty(command) {
			return false
		}
	}
	return true
}

func TestModelCycleFocus(t *testing.T) {
	m := newTestModel(t)
	m.setSelectedChannel(&discord.Channel{ID: 1, GuildID: 2, Type: discord.GuildText})
	m.focused = paneGuildsTree

	// The composer is disabled without permission to send messages, so it is skipped.
	for _, test := range []struct {
		name  string
		step  pane
		panes []pane
	}{
		{"forward", 1, []pane{paneMessagesList, paneMembersTree, paneGuildsTree}},
		{"backward", -1, []pane{paneMembersTree, paneMessagesList, paneGuildsTree}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m.focused = paneGuildsTree
			for i, want := range test.panes {
				t.Run(fmt.Sprintf("step %d", i+1), func(t *testing.T) {
					if m.cycleFocus(test.step); m.focused != want {
						t.Fatalf("focused = %v, want %v", m.focused, want)
					}
				})
			}
		})
	}
}

func TestModelReloadImages(t *testing.T) {
	const url = "avatar.png"
	m := newTestModel(t)
	m.kitty, m.cellWidth, m.cellHeight = true, 9, 18
	m.images[url] = tviewimage.New(image.NewAlpha(image.Rect(0, 0, 1, 1)))
	cell := m.imageCell()

	t.Run("same cell size", func(t *testing.T) {
		m.reloadImages(cell)
		if len(m.images) != 1 {
			t.Fatal("images were dropped though the cell size did not change")
		}
	})

	t.Run("new cell size", func(t *testing.T) {
		m.cellWidth, m.cellHeight = 25, 49
		m.reloadImages(cell)
		if len(m.images) != 0 {
			t.Fatal("images sized for the old cell size were kept")
		}
	})

	t.Run("stale download", func(t *testing.T) {
		m.images[url] = tviewimage.New(image.NewAlpha(image.Rect(0, 0, 1, 1)))
		// Only an accepted image is sent to kitty.
		t.Run("for the old cell size", func(t *testing.T) {
			*m, _ = m.Update(images.LoadedMsg{URL: url, Image: m.images[url], Cell: cell})
			if m.kittyImages != 0 {
				t.Fatal("an image sized for the old cell size was shown")
			}
		})
		t.Run("for the cell size", func(t *testing.T) {
			*m, _ = m.Update(images.LoadedMsg{URL: url, Image: m.images[url], Cell: m.imageCell()})
			if m.kittyImages != 1 {
				t.Fatal("an image sized for the cell size was not shown")
			}
		})
	})
}
