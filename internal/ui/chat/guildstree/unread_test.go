package guildstree

import (
	"errors"
	"testing"

	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/arikawa/v3/gateway"
	"github.com/ayn2op/arikawa/v3/state"
	"github.com/ayn2op/arikawa/v3/state/store/defaultstore"
	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/ningen/v3"
	"github.com/ayn2op/ningen/v3/states/read"
	"github.com/ayn2op/tview"
	"github.com/ayn2op/tview/tree"
)

// The guild an unread test lays out: a forum holding a thread, and a text channel holding none.
var (
	unreadGuildID  = discord.GuildID(7)
	unreadGuild    = discord.Guild{ID: unreadGuildID, Name: "guild", OwnerID: discord.UserID(2)}
	forum          = discord.Channel{ID: 1, Name: "help", Type: discord.GuildForum, GuildID: unreadGuildID, Position: 1}
	forumThread    = discord.Channel{ID: 2, Name: "release", Type: discord.GuildPublicThread, GuildID: unreadGuildID, ParentID: forum.ID}
	plainChannel   = discord.Channel{ID: 3, Name: "general", Type: discord.GuildText, GuildID: unreadGuildID, Position: 2}
	unreadChannels = []discord.Channel{forum, forumThread, plainChannel}
)

// unreadState returns a model holding the guild's channels, with no node built yet.
// The user owns the guild, so every channel is one they may view.
func unreadState(t *testing.T) Model {
	t.Helper()
	s := ningen.FromState(state.NewWithStore("", defaultstore.New()))
	me := discord.User{ID: 2}
	err := errors.Join(
		s.MyselfSet(me, false),
		s.GuildSet(&unreadGuild, false),
		s.MemberSet(unreadGuildID, &discord.Member{User: me}, false),
		s.RoleSet(unreadGuildID, &discord.Role{ID: discord.RoleID(unreadGuildID)}, false),
	)
	for _, channel := range unreadChannels {
		err = errors.Join(err, s.ChannelSet(&channel, false))
	}
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	return NewModel(&cfg, s)
}

// buildUnreadTree lists the guild's channels and the threads of the forum, as expanding the guild and
// opening the forum do. The channels come from the store, so one written to since is read as it stands.
func buildUnreadTree(t *testing.T, m Model) {
	t.Helper()
	channels, err := m.state.Cabinet.Channels(unreadGuildID)
	if err != nil {
		t.Fatal(err)
	}

	m.createGuildNode(m.root, unreadGuild)
	guildNode := m.root.Children()[0]
	for _, channel := range channels {
		if !isThread(channel.Type) {
			m.createChannelNode(guildNode, channel)
		}
	}

	m.expandForum(m.channelNodes[forum.ID], forum)
}

// unreadTree returns a tree holding the guild's channels, with the threads of the forum listed.
func unreadTree(t *testing.T) Model {
	t.Helper()
	m := unreadState(t)
	buildUnreadTree(t, m)

	return m
}

// postToThread puts a message by someone else in thread, as its arrival does: the message is stored
// and the thread carries it as its last one.
func postToThread(t *testing.T, m Model, thread discord.Channel, id discord.MessageID) {
	t.Helper()
	thread.LastMessageID = id
	message := discord.Message{ID: id, ChannelID: thread.ID, GuildID: thread.GuildID, Author: discord.User{ID: 9}}
	if err := errors.Join(
		m.state.ChannelSet(&thread, true),
		m.state.MessageSet(&message, false),
	); err != nil {
		t.Fatal(err)
	}
}

// readThread marks every post in thread up to id as read, as opening it does. The ack comes from the
// gateway so that nothing is sent to Discord.
func readThread(m Model, thread discord.Channel, id discord.MessageID) {
	m.state.State.Call(&gateway.MessageAckEvent{ChannelID: thread.ID, MessageID: id})
}

// muteChannel mutes the channel for good, as the settings of the guild carrying the override do.
func muteChannel(m Model, channelID discord.ChannelID) {
	m.state.State.Call(&gateway.UserGuildSettingsUpdateEvent{
		UserGuildSetting: gateway.UserGuildSetting{
			GuildID:          unreadGuildID,
			ChannelOverrides: []gateway.UserChannelOverride{{ChannelID: channelID, Muted: true}},
		},
	})
}

// threadFrom returns the thread as the store holds it, which is where its posts are counted from.
func threadFrom(t *testing.T, m Model, thread discord.Channel) discord.Channel {
	t.Helper()
	stored, err := m.state.Cabinet.Channel(thread.ID)
	if err != nil {
		t.Fatal(err)
	}

	return *stored
}

// refreshThread styles the tree as the read state of thread changing does.
func refreshThread(m Model, thread discord.Channel) {
	m.refreshReadState(&read.UpdateEvent{
		ReadState: gateway.ReadState{ChannelID: thread.ID},
		GuildID:   thread.GuildID,
	})
}

// nodeStyle returns the style of the name of node, which is its first span.
func nodeStyle(node *tree.Node) tview.Style {
	return node.Spans()[0].Style
}

func TestModelUnreadIndication(t *testing.T) {
	t.Run("a post in a thread leaves it unread", func(t *testing.T) {
		m := unreadTree(t)
		postToThread(t, m, forumThread, 10)

		if got := m.unreadIndication(threadFrom(t, m, forumThread)); got != ningen.ChannelUnread {
			t.Errorf("indication = %v, want unread %v", got, ningen.ChannelUnread)
		}
	})

	t.Run("a thread read once is unread again by a newer post", func(t *testing.T) {
		m := unreadTree(t)
		postToThread(t, m, forumThread, 10)
		// Opening the thread reads it, which is what leaves a read state behind.
		readThread(m, forumThread, 10)
		postToThread(t, m, forumThread, 11)

		if got := m.unreadIndication(threadFrom(t, m, forumThread)); got != ningen.ChannelUnread {
			t.Errorf("indication = %v, want unread %v", got, ningen.ChannelUnread)
		}
	})

	t.Run("a thread whose posts were all read is read", func(t *testing.T) {
		m := unreadTree(t)
		postToThread(t, m, forumThread, 10)
		readThread(m, forumThread, 10)

		if got := m.unreadIndication(threadFrom(t, m, forumThread)); got != ningen.ChannelRead {
			t.Errorf("indication = %v, want read %v", got, ningen.ChannelRead)
		}
	})

	t.Run("a thread listed with posts none of which were seen is read", func(t *testing.T) {
		m := unreadTree(t)
		// Discord lists every thread with a last post and sends no read state for one never opened.
		thread := forumThread
		thread.LastMessageID = 10
		if err := m.state.ChannelSet(&thread, true); err != nil {
			t.Fatal(err)
		}

		if got := m.unreadIndication(threadFrom(t, m, forumThread)); got != ningen.ChannelRead {
			t.Errorf("indication = %v, want read %v", got, ningen.ChannelRead)
		}
	})

	t.Run("a muted thread is read", func(t *testing.T) {
		m := unreadTree(t)
		muteChannel(m, forumThread.ID)
		postToThread(t, m, forumThread, 10)

		if got := m.unreadIndication(threadFrom(t, m, forumThread)); got != ningen.ChannelRead {
			t.Errorf("indication = %v, want read %v", got, ningen.ChannelRead)
		}
	})

	t.Run("a thread in a muted forum is read", func(t *testing.T) {
		m := unreadTree(t)
		muteChannel(m, forum.ID)
		postToThread(t, m, forumThread, 10)

		if got := m.unreadIndication(threadFrom(t, m, forumThread)); got != ningen.ChannelRead {
			t.Errorf("indication = %v, want read %v", got, ningen.ChannelRead)
		}
	})
}

func TestModelCreateChannelNode(t *testing.T) {
	t.Run("marks the forum of a thread that was already unread", func(t *testing.T) {
		m := unreadState(t)
		postToThread(t, m, forumThread, 10)

		buildUnreadTree(t, m)

		unread := unreadStyle(ningen.ChannelUnread)
		if got := nodeStyle(m.channelNodes[forumThread.ID]); got != unread {
			t.Errorf("thread style = %v, want the unread %v", got, unread)
		}
		if got := nodeStyle(m.channelNodes[forum.ID]); got != unread {
			t.Errorf("forum style = %v, want the unread %v", got, unread)
		}
	})
}
