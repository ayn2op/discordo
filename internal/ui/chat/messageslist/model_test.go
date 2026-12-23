package messageslist

import (
	"encoding/json"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/arikawa/v3/state"
	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/discordo/internal/ui/emojis"
	"github.com/ayn2op/ningen/v3"
	"github.com/ayn2op/tview"
	tviewimage "github.com/ayn2op/tview/image"
	"github.com/ayn2op/tview/layout"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
)

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg, err := config.Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// newTestModel returns a list showing channel 1, logged in as user 1.
func newTestModel(t *testing.T, cfg *config.Config) *Model {
	t.Helper()
	ml := NewModel(cfg, ningen.FromState(state.New("")))
	if err := ml.state.MyselfSet(discord.User{ID: 1}, false); err != nil {
		t.Fatal(err)
	}
	ml.channel = &discord.Channel{ID: 1}
	return &ml
}

func TestModelBuildItem(t *testing.T) {
	ml := newTestModel(t, testConfig(t))
	ml.setMessages([]discord.Message{{ID: 3}, {ID: 2}})
	// kept reports whether the newest message keeps the view it was shown with.
	kept := func() bool { return ml.items[ml.messageIndex(len(ml.items), -1)].view != nil }

	t.Run("oldest first", func(t *testing.T) {
		if ml.items[ml.messageIndex(-1, 1)].message.ID != 2 {
			t.Fatal("messages are not oldest first")
		}
	})
	t.Run("keeps the view", func(t *testing.T) {
		ml.buildItem(ml.messageIndex(len(ml.items), -1))
		if !kept() {
			t.Fatal("message view was not kept")
		}
	})
	t.Run("fetches older messages once at the top", func(t *testing.T) {
		t.Run("select top", func(t *testing.T) {
			if ml.selectTop() == nil {
				t.Fatal("older messages were not fetched on reaching the top")
			}
		})
		t.Run("select top again", func(t *testing.T) {
			if ml.selectTop() != nil {
				t.Fatal("older messages were fetched again")
			}
		})
		t.Run("select up at the top", func(t *testing.T) {
			if ml.selectUp() != nil {
				t.Fatal("older messages were fetched again")
			}
		})
	})
	t.Run("fetches older messages on clicking the top", func(t *testing.T) {
		ml.selectBottom()
		if _, cmd := ml.Update(listMsg(0)); cmd == nil {
			t.Fatal("clicking the top message did not fetch older messages")
		}
	})
	t.Run("prepend", func(t *testing.T) {
		ml.selectBottom()
		*ml, _ = ml.Update(olderMessagesLoadedMsg{channelID: 1, older: []discord.Message{{ID: 1}}})
		if selected, ok := ml.selectedMessage(); !ok || selected.ID != 3 || !kept() {
			t.Fatal("prepend lost selection or cached view")
		}
	})
	t.Run("delete", func(t *testing.T) {
		ml.deleteMessage(ml.messageIndex(-1, 1))
		if !kept() {
			t.Fatal("deletion discarded another message's view")
		}
	})
	t.Run("edit", func(t *testing.T) {
		ml.setMessage(ml.messageIndex(len(ml.items), -1), discord.Message{ID: 3, Content: "edited"})
		if kept() {
			t.Fatal("edit reused stale view")
		}
	})
	t.Run("invalidate", func(t *testing.T) {
		ml.buildItem(ml.messageIndex(len(ml.items), -1))
		ml.InvalidateRendered()
		if kept() {
			t.Fatal("global invalidation reused stale view")
		}
	})
	t.Run("reset", func(t *testing.T) {
		ml.reset()
		if len(ml.items) != 0 {
			t.Fatal("reset retained messages or rows")
		}
	})

	t.Run("layout", func(t *testing.T) {
		cfg := testConfig(t)
		cfg.UI.MessagesList.Compact = true
		ml := newTestModel(t, cfg)
		limits := layout.Limits{Max: layout.Size{Width: 80}, Infinite: layout.Axes{Height: true}}

		// The avatar is 2 rows, below the row of a reply.
		avatar := tviewimage.New(image.NewAlpha(image.Rect(0, 0, 4, 4))).Width(4).CellSize(1, 2)
		ml.images = map[discord.URL]tviewimage.Widget{avatarURL(discord.User{}): avatar}
		for _, test := range []struct {
			name        string
			messageType discord.MessageType
			want        int
		}{
			{"default", discord.DefaultMessage, 2},
			{"reply", discord.InlinedReplyMessage, 3},
		} {
			t.Run(test.name, func(t *testing.T) {
				ml.SetChannel(ml.channel, []discord.Message{{ID: 1, Type: test.messageType, Content: "hi"}})
				if got := ml.buildItem(ml.messageIndex(-1, 1)).Layout(limits).Height; got != test.want {
					t.Fatalf("height = %d, want %d", got, test.want)
				}
			})
		}
	})
}

func TestModelRebuildItems(t *testing.T) {
	for _, tt := range []struct {
		name       string
		separators bool
	}{
		{name: "separators_disabled", separators: false},
		{name: "separators_enabled", separators: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.DateSeparator.Enabled = tt.separators
			ml := newTestModel(t, cfg)
			var messages []discord.Message
			if err := json.Unmarshal([]byte(`[
   {"id":"3","timestamp":"2026-09-03T12:00:00Z"},
   {"id":"2","timestamp":"2026-09-02T12:00:00Z"},
   {"id":"1","timestamp":"2026-09-01T12:00:00Z"}
  ]`), &messages); err != nil {
				t.Fatal(err)
			}
			ml.setMessages(messages[:2])
			assertItems := func(t *testing.T, want ...discord.MessageID) {
				t.Helper()
				var got []discord.MessageID
				for i, item := range ml.items {
					if item.separator != nil {
						if !tt.separators || i+1 == len(ml.items) || ml.items[i+1].separator != nil {
							t.Fatalf("item %d: orphaned separator", i)
						}
					} else {
						got = append(got, item.message.ID)
					}
				}
				if !slices.Equal(got, want) {
					t.Fatalf("messages = %v, want %v", got, want)
				}
				expected := len(want)
				if tt.separators {
					expected *= 2
				}
				if len(ml.items) != expected {
					t.Fatalf("item count = %d, want %d", len(ml.items), expected)
				}
			}
			assertSelected := func(t *testing.T, want discord.MessageID) {
				t.Helper()
				message, ok := ml.selectedMessage()
				if !ok || message.ID != want {
					t.Fatalf("selected = %v, want %v", message, want)
				}
			}
			t.Run("set", func(t *testing.T) {
				assertItems(t, 2, 3)
			})
			t.Run("select top", func(t *testing.T) {
				ml.selectTop()
				assertSelected(t, 2)
			})
			t.Run("select down", func(t *testing.T) {
				ml.selectDown()
				assertSelected(t, 3)
			})
			t.Run("select up", func(t *testing.T) {
				ml.selectUp()
				assertSelected(t, 2)
			})
			t.Run("prepend older", func(t *testing.T) {
				*ml, _ = ml.Update(olderMessagesLoadedMsg{channelID: 1, older: messages[2:]})
				assertItems(t, 1, 2, 3)
				assertSelected(t, 2)
			})
			t.Run("delete the middle", func(t *testing.T) {
				ml.deleteMessage(ml.cursor)
				assertItems(t, 1, 3)
				assertSelected(t, 1)
			})
			t.Run("delete the first", func(t *testing.T) {
				ml.deleteMessage(ml.cursor)
				assertItems(t, 3)
				assertSelected(t, 3)
			})
			t.Run("delete the last", func(t *testing.T) {
				ml.deleteMessage(ml.cursor)
				assertItems(t)
				if ml.cursor != -1 {
					t.Fatal("empty list retained selection")
				}
			})
		})
	}
}

func TestModelSelectLastOwn(t *testing.T) {
	messages := []discord.Message{
		{ID: 1, ChannelID: 1, Author: discord.User{ID: 1}, Content: "old message"},
		{ID: 2, ChannelID: 1, Author: discord.User{ID: 1}, Content: "latest message"},
		{ID: 3, ChannelID: 1, Author: discord.User{ID: 2}, Content: "someone else"},
		{ID: 4, ChannelID: 1, Author: discord.User{ID: 1}, Type: discord.ChannelPinnedMessage, Content: "system"},
		{ID: 5, ChannelID: 1, Author: discord.User{ID: 1}},
	}
	for _, tt := range []struct {
		name     string
		messages []discord.Message
		want     string
	}{
		{"latest", messages, "latest message"},
		{"old", messages[:1], "old message"},
		{"no own message", messages[2:3], ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ml := newTestModel(t, testConfig(t))
			newest := slices.Clone(tt.messages)
			slices.Reverse(newest)
			ml.setMessages(newest)
			message, _ := ml.SelectLastOwn()
			selected, _ := ml.selectedMessage()
			if message.Content != tt.want || tt.want != "" && selected.Content != tt.want {
				t.Fatalf("returned %q, selected %v, want %q", message.Content, selected, tt.want)
			}
		})
	}
}

func TestWaveformRail(t *testing.T) {
	waveform := make([]byte, 256)
	waveform[255] = 255

	if got, want := strings.Join(waveformRail(waveform), ""), strings.Repeat("▁", 28)+"█"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestModelMessageURLs(t *testing.T) {
	t.Run("schemes", func(t *testing.T) {
		ml := newTestModel(t, testConfig(t))
		message := discord.Message{Content: "[a](file:///etc/passwd) [b](ms-msdt:id) [c](HTTPS://example.com) https://example.org"}

		if got, want := ml.messageURLs(message, nil), []string{"HTTPS://example.com", "https://example.org"}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("embeds disabled", func(t *testing.T) {
		ml := newTestModel(t, testConfig(t))
		ml.cfg.UI.MessagesList.Embeds.Enabled = false
		message := discord.Message{Embeds: []discord.Embed{{URL: "https://example.org"}}}

		if got := ml.messageURLs(message, nil); len(got) != 0 {
			t.Errorf("got %q, want none while embeds are disabled", got)
		}
	})
}

func TestModelDrawLayout(t *testing.T) {
	cfg := testConfig(t)
	// A layout without a reference time is drawn as it is, whatever the time zone.
	cfg.Timestamps.Format = "T"
	ml := newTestModel(t, cfg)
	message := discord.Message{Author: discord.User{Username: "a"}, Content: "hi", EditedTimestamp: discord.NowTimestamp()}

	for _, test := range []struct {
		name    string
		compact bool
		want    string
	}{
		{"cozy", false, "a T (edited)\nhi"},
		{"compact", true, "T a hi (edited)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg.UI.MessagesList.Compact = test.compact

			var got strings.Builder
			for _, span := range ml.renderMessage(message, nil, tview.Style{}, false) {
				got.WriteString(span.Text)
			}

			if got.String() != test.want {
				t.Fatalf("got = %q, want = %q", got.String(), test.want)
			}
		})
		t.Run(test.name+" spaces around dimmed text in the base style", func(t *testing.T) {
			cfg.UI.MessagesList.Compact = test.compact
			for _, span := range ml.renderMessage(message, nil, tview.Style{}, false) {
				if span.Style.HasDim() && strings.TrimSpace(span.Text) != span.Text {
					t.Fatalf("dimmed span %q has spaces around it", span.Text)
				}
			}
		})
	}
}

func TestModelShouldGroup(t *testing.T) {
	start := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	message := func(author string, after time.Duration, typ discord.MessageType) discord.Message {
		return discord.Message{Type: typ, Author: discord.User{ID: 2, Username: author}, Timestamp: discord.NewTimestamp(start.Add(after)), Content: "hi"}
	}
	previous := message("a", 0, discord.DefaultMessage)
	for _, tt := range []struct {
		name     string
		previous discord.Message
		message  discord.Message
		want     bool
	}{
		{"same author", previous, message("a", 10*time.Minute, discord.DefaultMessage), true},
		{"after a reply", message("a", 0, discord.InlinedReplyMessage), message("a", time.Minute, discord.DefaultMessage), true},
		{"over the interval", previous, message("a", 10*time.Minute+time.Second, discord.DefaultMessage), false},
		{"renamed webhook", previous, message("b", time.Minute, discord.DefaultMessage), false},
		{"reply", previous, message("a", time.Minute, discord.InlinedReplyMessage), false},
		{"after a system message", message("a", 0, discord.ChannelPinnedMessage), message("a", time.Minute, discord.DefaultMessage), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := newTestModel(t, testConfig(t)).shouldGroup(&tt.previous, tt.message); got != tt.want {
				t.Fatalf("grouped = %v, want %v", got, tt.want)
			}
		})
	}

	cfg := testConfig(t)
	cfg.Timestamps.Enabled = false
	ml := newTestModel(t, cfg)
	t.Run("disabled", func(t *testing.T) {
		if cfg.UI.MessagesList.Grouping.Enabled = false; ml.shouldGroup(&previous, previous) {
			t.Fatal("grouped while disabled")
		}
	})

	cfg.UI.MessagesList.Grouping.Enabled = true
	// Newest first, as Discord sends them.
	ml.setMessages([]discord.Message{message("a", 2*time.Minute, discord.DefaultMessage), message("a", time.Minute, discord.DefaultMessage), previous})
	newest := ml.messageIndex(len(ml.items), -1)
	t.Run("only the first has a header", func(t *testing.T) {
		if !ml.items[newest].grouped || ml.items[ml.messageIndex(-1, 1)].grouped {
			t.Fatal("only the first message has a header")
		}
	})
	t.Run("grouped content", func(t *testing.T) {
		if got := ml.renderMessage(ml.items[newest].message, nil, tview.Style{}, true); len(got) != 1 || got[0].Text != "hi" {
			t.Fatalf("grouped message = %v, want only its content", got)
		}
	})
	t.Run("delete the first", func(t *testing.T) {
		ml.buildItem(ml.messageIndex(newest, -1))
		ml.deleteMessage(ml.messageIndex(-1, 1))
		if first := ml.messageIndex(-1, 1); ml.items[first].grouped || ml.items[first].view != nil {
			t.Fatal("deleting the first message did not give the next its header")
		}
	})
	t.Run("add", func(t *testing.T) {
		if ml.AddMessage(message("a", 3*time.Minute, discord.DefaultMessage)); !ml.items[len(ml.items)-1].grouped {
			t.Fatal("added message was not grouped")
		}
	})
}

func TestModelUpdate(t *testing.T) {
	ml := newTestModel(t, testConfig(t))
	ml.SetFocused(true)
	messages := make([]discord.Message, 20)
	for i := range messages {
		messages[i] = discord.Message{ID: discord.MessageID(len(messages) + 10 - i), Content: "hi"}
	}
	ml.setMessages(messages)
	area := tview.Rectangle{Width: 40, Height: 5}
	up := tview.MouseMsg{EventMouse: tcell.NewEventMouse(0, 0, tcell.ButtonNone, tcell.ModNone), Action: tview.MouseScrollUp}
	// scrollUp scrolls up a row and returns what fetching older messages that does, and whether it scrolled.
	scrollUp := func() (tview.Cmd, bool) {
		t.Helper()
		msg, ok := ml.listView().Handle(up, area).(scrollMsg)
		if !ok {
			return nil, false
		}
		var cmd tview.Cmd
		*ml, cmd = ml.Update(msg)
		return cmd, true
	}
	// scrollToTop scrolls to the top and returns how many times older messages were fetched on the way.
	scrollToTop := func() (fetches int) {
		t.Helper()
		for {
			cmd, scrolled := scrollUp()
			if !scrolled {
				return fetches
			}
			if cmd != nil {
				fetches++
			}
		}
	}

	t.Run("scrolling to the top fetches once", func(t *testing.T) {
		if fetches := scrollToTop(); fetches != 1 {
			t.Fatalf("scrolling to the top fetched %d times, want once", fetches)
		}
	})
	t.Run("at the top", func(t *testing.T) {
		if cmd, _ := scrollUp(); cmd != nil {
			t.Fatal("older messages were fetched again while at the top")
		}
	})

	older := []discord.Message{{ID: 1, Content: "hi"}, {ID: 2, Content: "hi"}}
	*ml, _ = ml.Update(olderMessagesLoadedMsg{channelID: 1, older: older})
	t.Run("after older messages", func(t *testing.T) {
		if cmd, _ := scrollUp(); cmd != nil {
			t.Fatal("older messages were fetched again before scrolling to the new top")
		}
		if ml.scrollState.Viewport().AbsoluteOffsetReversed().Y == 0 {
			t.Fatal("the older messages were scrolled into view rather than added above it")
		}
	})
	t.Run("scrolling to the new top fetches once", func(t *testing.T) {
		if fetches := scrollToTop(); fetches != 1 {
			t.Fatalf("scrolling to the new top fetched %d times, want once", fetches)
		}
	})
}

func TestModelReactionsView(t *testing.T) {
	ml := newTestModel(t, testConfig(t))
	custom := discord.Emoji{ID: 5, Name: "cat"}
	reactions := []discord.Reaction{{Count: 2, Emoji: discord.Emoji{Name: "ok"}}, {Count: 1, Emoji: custom}}
	draw := func() string {
		screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 20, Y: 1}))
		if err != nil {
			t.Fatal(err)
		}
		if err := screen.Init(); err != nil {
			t.Fatal(err)
		}
		defer screen.Fini()

		ml.reactionsView(reactions).Draw(screen, tview.Rectangle{Width: 20, Height: 1})
		var row strings.Builder
		for x := range 20 {
			str, _, _ := screen.Get(x, 0)
			row.WriteString(str)
		}
		return strings.TrimRight(row.String(), " ")
	}

	t.Run("names", func(t *testing.T) {
		if got := draw(); got != "ok 2 • cat 1" {
			t.Fatalf("reactions = %q", got)
		}
	})
	t.Run("emoji image", func(t *testing.T) {
		ml.images = map[discord.URL]tviewimage.Widget{emojis.URLFromID(custom.ID): tviewimage.New(image.NewAlpha(image.Rect(0, 0, 2, 2))).Width(2)}
		// The blank image takes two cells before the count.
		if got := draw(); got != "ok 2 •    1" {
			t.Fatalf("reactions = %q", got)
		}
	})
	t.Run("with name", func(t *testing.T) {
		ml.cfg.UI.MessagesList.Reactions.ShowEmojiName = true
		if got := draw(); got != "ok 2 •    cat 1" {
			t.Fatalf("reactions = %q", got)
		}
	})
	t.Run("with colons", func(t *testing.T) {
		ml.cfg.UI.MessagesList.Reactions.ColonsAroundName = true
		if got := draw(); got != "ok 2 •    :cat: 1" {
			t.Fatalf("reactions = %q", got)
		}
	})
}

func TestModelCanReact(t *testing.T) {
	ml := newTestModel(t, testConfig(t))
	t.Run("dm", func(t *testing.T) {
		if ml.channel = (&discord.Channel{ID: 1, Type: discord.DirectMessage}); !ml.canReact() {
			t.Error("cannot react in a DM")
		}
	})
	t.Run("without permissions", func(t *testing.T) {
		// The permissions in the guild are unknown.
		if ml.channel = (&discord.Channel{ID: 2, GuildID: 3}); ml.canReact() {
			t.Error("can react without the permissions")
		}
	})
}

func TestModelSelectFirstAfter(t *testing.T) {
	// Messages arrive newest first, and the separator of a new day sits between them.
	messages := []discord.Message{
		{ID: 4, Timestamp: discord.NewTimestamp(time.Now())},
		{ID: 3, Timestamp: discord.NewTimestamp(time.Now().AddDate(0, 0, -1))},
		{ID: 2, Timestamp: discord.NewTimestamp(time.Now().AddDate(0, 0, -1))},
	}

	for _, tt := range []struct {
		name     string
		lastRead discord.MessageID
		want     discord.MessageID
	}{
		{"the oldest unread", 2, 3},
		{"past a separator", 3, 4},
		{"none when all are read", 4, 0},
		{"the oldest shown when none was read", 0, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ml := newTestModel(t, testConfig(t))
			ml.setMessages(messages)

			ml.SelectFirstAfter(tt.lastRead)

			message, ok := ml.selectedMessage()
			if tt.want == 0 {
				if ok {
					t.Fatalf("selected %d, want none", message.ID)
				}
				return
			}
			if !ok {
				t.Fatal("no message was selected")
			}
			if message.ID != tt.want {
				t.Errorf("selected %d, want %d", message.ID, tt.want)
			}
		})
	}
}
