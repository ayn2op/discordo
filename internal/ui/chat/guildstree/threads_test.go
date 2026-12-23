package guildstree

import (
	"errors"
	"slices"
	"testing"

	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/arikawa/v3/state"
	"github.com/ayn2op/arikawa/v3/state/store/defaultstore"
	"github.com/ayn2op/discordo/internal/config"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/ningen/v3"
	"github.com/ayn2op/tview/tree"
)

// The guild a thread test lays out: a category holding a text channel with two threads and one with
// none. A thread carries no position, as Discord sends none, which sorts it before the channel it is in.
var (
	threadGuildID = discord.GuildID(7)
	category      = discord.Channel{ID: 1, Name: "chat", Type: discord.GuildCategory, GuildID: threadGuildID, Position: 1}
	textChannel   = discord.Channel{ID: 2, Name: "general", Type: discord.GuildText, GuildID: threadGuildID, ParentID: category.ID, Position: 2}
	quietChannel  = discord.Channel{ID: 3, Name: "quiet", Type: discord.GuildText, GuildID: threadGuildID, ParentID: category.ID, Position: 3}
	firstThread   = discord.Channel{ID: 4, Name: "release", Type: discord.GuildPublicThread, GuildID: threadGuildID, ParentID: textChannel.ID}
	secondThread  = discord.Channel{ID: 5, Name: "triage", Type: discord.GuildPrivateThread, GuildID: threadGuildID, ParentID: textChannel.ID}
)

// threadTree returns a tree holding the guild's channels, and the node of channel in it.
// The user owns the guild, so every channel is one they may view.
func threadTree(t *testing.T, channel discord.Channel) (Model, *tree.Node) {
	t.Helper()
	s := ningen.FromState(state.NewWithStore("", defaultstore.New()))
	me := discord.User{ID: 2}
	guild := discord.Guild{ID: threadGuildID, Name: "guild", OwnerID: me.ID}
	channels := []discord.Channel{category, textChannel, quietChannel, firstThread, secondThread}
	err := errors.Join(
		s.MyselfSet(me, false),
		s.GuildSet(&guild, false),
		s.MemberSet(guild.ID, &discord.Member{User: me}, false),
		s.RoleSet(guild.ID, &discord.Role{ID: discord.RoleID(guild.ID)}, false),
	)
	for _, c := range channels {
		err = errors.Join(err, s.ChannelSet(&c, false))
	}
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	m := NewModel(&cfg, s)
	m.createGuildNode(m.root, guild)
	// The tree is filled from the sorted list, as expanding the guild does.
	ui.SortGuildChannels(channels)
	m.createChannelNodes(m.root.Children()[0], channels)

	node := m.channelNodes[channel.ID]
	if node == nil {
		t.Fatalf("the tree has no node for %q", channel.Name)
	}

	return m, node
}

func TestModelSelectChannelWithThreads(t *testing.T) {
	t.Run("opening the channel loads its messages and lists its threads", func(t *testing.T) {
		m, node := threadTree(t, textChannel)
		if node.Expanded() {
			t.Fatal("the threads are listed before the channel is opened")
		}

		if command := m.selectNode(node); command == nil {
			t.Fatal("selecting a channel with threads did not load its messages")
		}

		// Threads carry no position, so the list is compared without one.
		got, want := names(node), []string{"› release", "› triage"}
		slices.Sort(got)
		if !equal(got, want) {
			t.Fatalf("threads = %q, want %q", got, want)
		}
		if !node.Expanded() {
			t.Fatal("the threads were not listed")
		}
	})

	t.Run("reopening the channel keeps its threads listed", func(t *testing.T) {
		m, node := threadTree(t, textChannel)
		m.selectNode(node)

		if command := m.selectNode(node); command == nil {
			t.Fatal("selecting the channel a second time did not load its messages")
		}
		if !node.Expanded() {
			t.Fatal("reopening the channel collapsed its threads")
		}
	})

	t.Run("a thread loads its own messages", func(t *testing.T) {
		m, node := threadTree(t, textChannel)
		m.selectNode(node)

		thread := m.channelNodes[firstThread.ID]
		if thread == nil {
			t.Fatal("the tree has no node for the thread")
		}
		if command := m.selectNode(thread); command == nil {
			t.Fatal("selecting a thread did not load its messages")
		}
	})

	t.Run("a channel without threads loads its messages", func(t *testing.T) {
		m, node := threadTree(t, quietChannel)
		if command := m.selectNode(node); command == nil {
			t.Fatal("selecting a channel without threads did not load its messages")
		}
	})
}
