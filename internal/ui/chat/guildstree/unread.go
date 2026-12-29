package guildstree

import (
	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/ningen/v3"
	"github.com/ayn2op/tview/tree"
)

// unreadOpts are the options every unread check in the tree shares: a channel in a muted category
// still shows its posts, as only muting the channel itself puts them away.
var unreadOpts = ningen.UnreadOpts{IncludeMutedCategories: true}

// unreadIndication reports whether channel holds posts that were not read, working the verdict out
// again for a thread, which ningen always reads as read: Discord sends no read state for a thread
// until it is opened, and ningen counts a thread the user has not joined as muted.
func (m Model) unreadIndication(channel discord.Channel) ningen.UnreadIndication {
	indication := m.state.ChannelIsUnread(channel.ID, unreadOpts)
	if indication != ningen.ChannelRead || !isThread(channel.Type) {
		return indication
	}

	if m.threadIsMuted(channel) {
		return ningen.ChannelRead
	}

	// A thread that was never opened has no read state to go by, so only a post seen arriving marks
	// it: every thread is listed with a last post, read or not, and the store holds the posts of one
	// opened or written to since.
	readState := m.state.ReadState.ReadState(channel.ID)
	if readState == nil {
		messages, _ := m.state.Cabinet.Messages(channel.ID)
		if len(messages) > 0 {
			return ningen.ChannelUnread
		}

		return ningen.ChannelRead
	}

	if lastID := m.state.LastMessage(channel.ID); lastID.IsValid() && readState.LastMessageID < lastID {
		return ningen.ChannelUnread
	}

	return ningen.ChannelRead
}

// threadIsMuted reports whether the user muted thread or the channel it is in. Unlike ningen, a
// thread they have not joined is not muted: the tree lists it, so it still shows its posts.
func (m Model) threadIsMuted(thread discord.Channel) bool {
	if m.state.MutedState.Channel(thread.ID) {
		return true
	}

	if thread.ThreadMember != nil && thread.ThreadMember.Muted {
		return true
	}

	// The channel a thread is in is never a thread itself, so this does not come back here.
	return m.state.ChannelIsMuted(thread.ParentID, unreadOpts)
}

// channelIndication returns the unread indication of the channel node stands for together with the
// threads in it, which the tree keeps out of sight until the channel is opened and which would
// otherwise show their posts nowhere.
func (m Model) channelIndication(node *tree.Node, channel discord.Channel) ningen.UnreadIndication {
	indication := m.unreadIndication(channel)
	if indication == ningen.ChannelMentioned || isThread(channel.Type) {
		return indication
	}

	for _, thread := range m.threads(node, channel) {
		indication = max(indication, m.unreadIndication(thread))

		if indication == ningen.ChannelMentioned {
			break
		}
	}

	return indication
}

// guildIndication returns the unread indication of the guild, counting the threads in it that ningen
// reads as read. It stands in for GuildIsUnread, which asks ningen about each channel in turn.
func (m Model) guildIndication(guildID discord.GuildID) ningen.UnreadIndication {
	channels, err := m.state.Cabinet.Channels(guildID)
	if err != nil {
		return ningen.ChannelRead
	}

	indication := ningen.ChannelRead
	for _, channel := range channels {
		indication = max(indication, m.unreadIndication(channel))

		if indication == ningen.ChannelMentioned {
			break
		}
	}

	// A muted guild shows mentions and nothing else.
	if indication != ningen.ChannelMentioned && m.state.MutedState.Guild(guildID, false) {
		return ningen.ChannelRead
	}

	return indication
}

// threads returns the threads of the channel node stands for. The tree gives each a node of its own,
// so the ones listed under it answer without the store being read; only a forum, which is nothing but
// threads and lists them once it is opened, has none to go by until then.
func (m Model) threads(node *tree.Node, channel discord.Channel) []discord.Channel {
	children := node.Children()
	if len(children) == 0 {
		if channel.Type != discord.GuildForum {
			return nil
		}

		return m.threadsIn(channel)
	}

	threads := make([]discord.Channel, 0, len(children))
	for _, child := range children {
		if thread := m.nodeThread(child); thread != nil {
			threads = append(threads, *thread)
		}
	}

	return threads
}

// nodeThread returns the thread node stands for, or nil if it stands for none.
func (m Model) nodeThread(node *tree.Node) *discord.Channel {
	channelID, ok := node.Reference().(discord.ChannelID)
	if !ok {
		return nil
	}

	channel, err := m.state.Cabinet.Channel(channelID)
	if err != nil || !isThread(channel.Type) {
		return nil
	}

	return channel
}

// threadsIn returns the threads of channel as the store holds them, which costs a copy of every
// channel in its guild.
func (m Model) threadsIn(channel discord.Channel) []discord.Channel {
	channels, err := m.state.Cabinet.Channels(channel.GuildID)
	if err != nil {
		return nil
	}

	var threads []discord.Channel
	for _, candidate := range channels {
		if candidate.ParentID == channel.ID && isThread(candidate.Type) {
			threads = append(threads, candidate)
		}
	}

	return threads
}

// markThreadParent raises the mark on the channel thread is in, as the channel keeps the thread out
// of sight until it is opened. Only raises it: a thread never arrives read where the channel is not.
func (m Model) markThreadParent(thread discord.Channel) {
	indication := m.unreadIndication(thread)
	if indication == ningen.ChannelRead {
		return
	}

	parent, err := m.state.Cabinet.Channel(thread.ParentID)
	if err != nil {
		return
	}

	node := m.findNodeByRef(parent.ID)
	if node == nil {
		return
	}

	setNodeNameStyle(node, unreadStyle(max(indication, m.unreadIndication(*parent))))
}
