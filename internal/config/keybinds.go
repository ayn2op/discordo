package config

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/ayn2op/tview/keybind"
)

type Keybind struct {
	keybind.Keybind
}

var _ toml.Unmarshaler = (*Keybind)(nil)

func (k *Keybind) UnmarshalTOML(value any) error {
	var keys []string
	switch value := value.(type) {
	case string:
		keys = []string{value}
	case []any:
		keys = stringValues(value)
	default:
		return nil
	}

	bound := keybind.New(keys...)
	// Keep displayed help key aligned with configured key(s).
	help := k.Help()
	if keys := bound.Keys(); len(keys) > 0 {
		help.Key = keys[0]
	}

	k.Keybind = bound.WithHelp(help.Key, help.Desc)
	return nil
}

// stringValues returns the strings in values, skipping anything else.
func stringValues(values []any) []string {
	var keys []string
	for _, value := range values {
		if key, ok := value.(string); ok {
			keys = append(keys, key)
		}
	}

	return keys
}

// MarshalTOML writes the keys as UnmarshalTOML reads them: one key as a string, an unbound keybind as an empty one, and several keys as a list.
func (k Keybind) MarshalTOML() ([]byte, error) {
	if keys := k.Keys(); len(keys) > 1 {
		return marshalKeys(keys)
	}
	return marshalKeys(strings.Join(k.Keys(), ""))
}

// marshalKeys writes keys as the JSON that TOML reads as a string or a list of them,
// leaving the keys that shift makes of the digits, such as &, as they are rather than escaping them.
func marshalKeys(keys any) ([]byte, error) {
	var marshaled bytes.Buffer
	encoder := json.NewEncoder(&marshaled)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(keys); err != nil {
		return nil, err
	}

	// The encoder ends what it writes with a newline, which has no place in a value.
	return bytes.TrimRight(marshaled.Bytes(), "\n"), nil
}

// Global returns the keybinds that act wherever the focus is.
func (k Keybinds) Global() []keybind.Keybind {
	global := []keybind.Keybind{
		k.ToggleGuildsTree.Keybind, k.ToggleMembersTree.Keybind, k.ToggleChannelsPicker.Keybind,
		k.ToggleMute.Keybind, k.ToggleDeafen.Keybind, k.LeaveVoice.Keybind,
		k.ToggleHelp.Keybind, k.ToggleFullHelp.Keybind, k.Suspend.Keybind,
		k.FocusGuildsTree.Keybind, k.FocusMembersTree.Keybind, k.FocusMessagesList.Keybind, k.FocusComposer.Keybind,
		k.FocusPrevious.Keybind, k.FocusNext.Keybind,
		k.ChannelBack.Keybind, k.ChannelForward.Keybind,
		k.Logout.Keybind, k.Quit.Keybind,
	}
	return append(global, k.favorites()...)
}

// favorites returns the keybinds of every favorite slot, those that open one and those that bookmark in one.
func (k Keybinds) favorites() []keybind.Keybind {
	configured := slices.Concat(k.Favorites, k.SetFavorites)
	favorites := make([]keybind.Keybind, 0, len(configured))
	for _, favorite := range configured {
		favorites = append(favorites, favorite.Keybind)
	}

	return favorites
}

// key builds a Keybind with desc as its help description, bound to keys, the first of which is shown in help. It is unbound if that is empty.
func key(desc string, keys ...string) Keybind {
	return Keybind{keybind.New(keys...).WithHelp(keys[0], desc)}
}

type ScrollKeybinds struct {
	// Scroll without changing the selection.
	ScrollUp     Keybind `toml:"scroll_up"`
	ScrollDown   Keybind `toml:"scroll_down"`
	ScrollTop    Keybind `toml:"scroll_top"`
	ScrollBottom Keybind `toml:"scroll_bottom"`
}

type SelectionKeybinds struct {
	SelectUp     Keybind `toml:"select_up"`
	SelectDown   Keybind `toml:"select_down"`
	SelectTop    Keybind `toml:"select_top"`
	SelectBottom Keybind `toml:"select_bottom"`
}

type PickerKeybinds struct {
	SelectionKeybinds
	Select Keybind `toml:"select"`
	Cancel Keybind `toml:"cancel"`
}

// InboxKeybinds are what the inbox takes besides a picker's keys, which select and cancel in it as in any other.
type InboxKeybinds struct {
	// Mark the messages of the highlighted channel read, removing it from the inbox.
	MarkRead Keybind `toml:"mark_read"`
	// Mark the messages of every channel listed read, emptying the inbox.
	MarkAllRead Keybind `toml:"mark_all_read"`
}

type TreeKeybinds struct {
	ScrollKeybinds
	// Scroll sideways to read names that are cut off.
	ScrollLeft  Keybind `toml:"scroll_left"`
	ScrollRight Keybind `toml:"scroll_right"`

	SelectionKeybinds
	// Select the highlighted text-based channel, or expand or collapse the highlighted node.
	SelectCurrent Keybind `toml:"select_current"`

	YankID Keybind `toml:"yank_id"`

	CollapseAll        Keybind `toml:"collapse_all"`
	CollapseParentNode Keybind `toml:"collapse_parent_node"`
	MoveToParentNode   Keybind `toml:"move_to_parent_node"`
}

type GuildsTreeKeybinds struct {
	TreeKeybinds
	// Highlight the previous or next unread guild or channel, wrapping around.
	SelectPreviousUnread Keybind `toml:"select_previous_unread"`
	SelectNextUnread     Keybind `toml:"select_next_unread"`
	// Join the highlighted voice channel to listen, or leave it.
	ToggleVoice Keybind `toml:"toggle_voice"`
	// Play the highlighted voice member louder or quieter.
	IncreaseVolume Keybind `toml:"increase_volume"`
	DecreaseVolume Keybind `toml:"decrease_volume"`
	// Mute the highlighted voice member, or unmute them to 100% if they are.
	ToggleMemberMute Keybind `toml:"toggle_member_mute"`
}

type MessagesListKeybinds struct {
	SelectionKeybinds
	ScrollKeybinds

	// Select the message that the selected message replies to.
	SelectReply Keybind `toml:"select_reply"`
	// Reply to the selected message.
	Reply Keybind `toml:"reply"`
	// Reply (with mention) to the selected message.
	ReplyMention Keybind `toml:"reply_mention"`

	Cancel Keybind `toml:"cancel"`
	Edit   Keybind `toml:"edit"`

	// Delete without confirmation. Unbound by default.
	Delete        Keybind `toml:"delete"`
	DeleteConfirm Keybind `toml:"delete_confirm"`

	// Open attachments with their associated application. MIME types outside the
	// allowlist require confirmation. Hyperlinks still use the browser.
	Open Keybind `toml:"open"`
	// Open attachments or hyperlinks in the browser.
	OpenInBrowser Keybind `toml:"open_in_browser"`
	// React to the selected message with an emoji picked from a list.
	React Keybind `toml:"react"`
	// Download one of the selected message's attachments.
	Download Keybind `toml:"download"`
	// Play, pause or resume the selected voice message.
	Play Keybind `toml:"play"`
	// Seek the voice message that is playing or paused.
	SeekBackward Keybind `toml:"seek_backward"`
	SeekForward  Keybind `toml:"seek_forward"`

	// Set a reminder for the selected message, due at a time picked from a list or typed in.
	Remind Keybind `toml:"remind"`

	// Yank (copy) the selected message's content/url/id.
	YankContent Keybind `toml:"yank_content"`
	YankURL     Keybind `toml:"yank_url"`
	YankID      Keybind `toml:"yank_id"`
}

type ComposerKeybinds struct {
	// Edit your newest editable message loaded in the current channel, with no age limit.
	// Only when the composer is empty, with no reply, attachments, or edit in progress.
	EditLast Keybind `toml:"edit_last"`
	// Paste from clipboard (supports both text and images).
	Paste Keybind `toml:"paste"`
	Send  Keybind `toml:"send"`
	// Insert a new line at the cursor.
	Newline Keybind `toml:"newline"`
	// Remove existing text or cancel reply.
	Cancel Keybind `toml:"cancel"`
	// Complete usernames when mentioning.
	TabComplete Keybind `toml:"tab_complete"`
	// Toggle whether a reply mentions its author.
	ToggleReplyMention Keybind `toml:"toggle_reply_mention"`
	Undo               Keybind `toml:"undo"`

	OpenEditor     Keybind `toml:"open_editor"`
	OpenFilePicker Keybind `toml:"open_file_picker"`

	// Move the cursor. Readline's keys, with shift added to those other keybinds take.
	// Shift with ctrl is told apart from ctrl alone only in terminals with an enhanced keyboard protocol, such as kitty's.
	CursorLeft  Keybind `toml:"cursor_left"`
	CursorRight Keybind `toml:"cursor_right"`
	CursorUp    Keybind `toml:"cursor_up"`
	CursorDown  Keybind `toml:"cursor_down"`
	LineStart   Keybind `toml:"line_start"`
	LineEnd     Keybind `toml:"line_end"`
	// Move over a word, a run of letters and digits, and what is before it.
	WordLeft  Keybind `toml:"word_left"`
	WordRight Keybind `toml:"word_right"`

	// Delete text. Readline's keys, with shift added to those other keybinds take.
	DeleteBackward Keybind `toml:"delete_backward"`
	DeleteForward  Keybind `toml:"delete_forward"`
	// Delete what word_left and word_right move over.
	DeleteWordBackward Keybind `toml:"delete_word_backward"`
	DeleteWordForward  Keybind `toml:"delete_word_forward"`
	// Delete back to the whitespace before the cursor.
	DeleteToSpaceBackward Keybind `toml:"delete_to_space_backward"`
	// Delete to the start or end of the line, or the newline there if the cursor is at it.
	// Readline deletes to the start of the line with ctrl+u, which is undo here, so it is on ctrl+j.
	DeleteToLineStart Keybind `toml:"delete_to_line_start"`
	DeleteToLineEnd   Keybind `toml:"delete_to_line_end"`
}

type AutocompleteKeybinds struct {
	SelectionKeybinds
}

type Keybinds struct {
	// Hide/show the guilds tree.
	ToggleGuildsTree Keybind `toml:"toggle_guilds_tree"`
	// Hide/show the members tree.
	ToggleMembersTree    Keybind `toml:"toggle_members_tree"`
	ToggleChannelsPicker Keybind `toml:"toggle_channels_picker"`
	// Hide/show the channels with unread messages, the newest mentions first.
	ToggleInbox Keybind `toml:"toggle_inbox"`
	// Start or stop sending what the microphone captures to the voice channel joined.
	ToggleMute Keybind `toml:"toggle_mute"`
	// Stop or start playing what is said in the voice channel joined. Stopping also mutes.
	ToggleDeafen Keybind `toml:"toggle_deafen"`
	LeaveVoice   Keybind `toml:"leave_voice"`
	// Hide/show keybind help.
	ToggleHelp Keybind `toml:"toggle_help"`
	// Switch between compact and full keybind help.
	ToggleFullHelp Keybind `toml:"toggle_full_help"`
	Suspend        Keybind `toml:"suspend"`

	FocusGuildsTree   Keybind `toml:"focus_guilds_tree"`
	FocusMembersTree  Keybind `toml:"focus_members_tree"`
	FocusMessagesList Keybind `toml:"focus_messages_list"`
	FocusComposer     Keybind `toml:"focus_composer"`

	// Cycle focus between the widgets.
	FocusPrevious Keybind `toml:"focus_previous"`
	FocusNext     Keybind `toml:"focus_next"`

	// Open the channel opened before the open one, or the one opened after it, as a browser goes back
	// and forward. The path is this session's own and is not kept between runs.
	// `channel_back` takes alt and the left arrow from the composer, where ctrl and an arrow still moves over a word.
	ChannelBack    Keybind `toml:"channel_back"`
	ChannelForward Keybind `toml:"channel_forward"`

	// Open the channel bookmarked in a favorite slot. Each entry in the list takes one slot, in order,
	// and an entry that is a list of keys takes any of them, so that a slot a terminal keeps a key of
	// for itself, such as a function key for its menus or alt with a digit for its own tabs, is still
	// reachable by the others. A digit with ctrl is last of the three: only terminals with an enhanced
	// keyboard protocol, such as kitty's, send it, and in the rest it is a key that never arrives.
	Favorites []Keybind `toml:"favorites"`
	// Bookmark the open channel in a favorite slot, or empty that slot when the channel is already bookmarked in it.
	// Bookmarks are the guild and channel ids alone, kept in favorites.toml next to this file, so a renamed channel stays bookmarked.
	// The keys are what shift makes of the digits, which is what a terminal sends for alt and shift with a digit.
	SetFavorites []Keybind `toml:"set_favorites"`

	Picker PickerKeybinds `toml:"picker"`
	// Only while the inbox is shown.
	Inbox InboxKeybinds `toml:"inbox"`
	// Only while focusing on the guilds tree.
	GuildsTree GuildsTreeKeybinds `toml:"guilds_tree"`
	// Only while focusing on the members tree.
	MembersTree TreeKeybinds `toml:"members_tree"`
	// Only while focusing on sent messages.
	MessagesList MessagesListKeybinds `toml:"messages_list"`
	// Only while typing a message.
	Composer ComposerKeybinds `toml:"composer"`
	// Only while the autocomplete is shown.
	Autocomplete AutocompleteKeybinds `toml:"autocomplete"`

	// Log out and remove the authentication token from keyring.
	// Requires re-login upon restart.
	Logout Keybind `toml:"logout"`
	Quit   Keybind `toml:"quit"`
}

func selectionKeybinds(up, down []string, top, bottom string) SelectionKeybinds {
	return SelectionKeybinds{
		SelectUp:     key("up", up...),
		SelectDown:   key("down", down...),
		SelectTop:    key("top", top),
		SelectBottom: key("btm", bottom),
	}
}

// favoriteDigits are the digits of the favorite slots, in the order they run on a keyboard,
// each with what shift makes of it, which is what a terminal sends for alt and shift with that digit.
var favoriteDigits = [...]struct{ digit, shifted string }{
	{"1", "!"}, {"2", "@"}, {"3", "#"}, {"4", "$"}, {"5", "%"},
	{"6", "^"}, {"7", "&"}, {"8", "*"}, {"9", "("}, {"0", ")"},
}

// favoriteSlots is how many channels can be bookmarked by default, one per digit.
const favoriteSlots = len(favoriteDigits)

// favoriteKeybinds binds a slot to every key a terminal may deliver it by, most widely sent first:
// the function key of its number, which takes no modifier; its digit with alt, for the keyboards whose
// function keys are themselves behind a modifier; and its digit with ctrl, which only terminals with an
// enhanced keyboard protocol send, and which does nothing in the rest rather than standing in the way.
func favoriteKeybinds() []Keybind {
	keybinds := make([]Keybind, 0, favoriteSlots)
	for slot, keys := range favoriteDigits {
		functionKey := "f" + strconv.Itoa(slot+1)
		keybinds = append(keybinds, key("favorite "+keys.digit, functionKey, "alt+"+keys.digit, "ctrl+"+keys.digit))
	}

	return keybinds
}

// setFavoriteKeybinds binds a slot to each digit with alt and shift.
func setFavoriteKeybinds() []Keybind {
	keybinds := make([]Keybind, 0, favoriteSlots)
	for _, keys := range favoriteDigits {
		keybinds = append(keybinds, key("set favorite "+keys.digit, "alt+"+keys.shifted))
	}

	return keybinds
}

func scrollKeybinds(up, down, top, bottom string) ScrollKeybinds {
	return ScrollKeybinds{
		ScrollUp:     key("scr up", up),
		ScrollDown:   key("scr down", down),
		ScrollTop:    key("scr top", top),
		ScrollBottom: key("scr btm", bottom),
	}
}

func defaultKeybinds() Keybinds {
	vi := selectionKeybinds([]string{"k", "up"}, []string{"j", "down"}, "g", "G")
	emacs := selectionKeybinds([]string{"ctrl+p"}, []string{"ctrl+n"}, "home", "end")
	// The autocomplete is typed into, so its letters are taken, but the arrows are free: up does not
	// edit the last message while suggestions are shown, and left and right stay with the cursor.
	completion := selectionKeybinds([]string{"ctrl+p", "up"}, []string{"ctrl+n", "down"}, "home", "end")
	tree := TreeKeybinds{
		SelectionKeybinds: vi,
		ScrollKeybinds:    scrollKeybinds("pgup", "pgdn", "home", "end"),
		ScrollLeft:        key("scr left", "h"),
		ScrollRight:       key("scr right", "l"),
		SelectCurrent:     key("select", "enter"),
		YankID:            key("copy id", "i"),

		CollapseAll:        key("collapse all", "_"),
		CollapseParentNode: key("collapse parent", "-"),
		MoveToParentNode:   key("parent", "p"),
	}
	return Keybinds{
		ToggleGuildsTree:     key("toggle guilds", "alt+g"),
		ToggleMembersTree:    key("toggle members", "alt+m"),
		ToggleChannelsPicker: key("channels picker", "ctrl+k"),
		// Discord opens its inbox with ctrl+i, which a terminal cannot tell from tab, so alt joins the other toggles instead.
		ToggleInbox:    key("inbox", "alt+i"),
		ToggleMute:     key("toggle mute", "alt+v"),
		ToggleDeafen:   key("toggle deafen", "alt+d"),
		LeaveVoice:     key("leave voice", "alt+l"),
		ToggleHelp:     key("toggle help", "alt+."),
		ToggleFullHelp: key("full help", "ctrl+."),
		Suspend:        key("suspend", "ctrl+z"),

		FocusGuildsTree:   key("guilds", "ctrl+g"),
		FocusMembersTree:  key("members", "ctrl+y"),
		FocusMessagesList: key("messages", "ctrl+t"),
		FocusComposer:     key("composer", "ctrl+i"),

		FocusPrevious: key("focus prev", "ctrl+h"),
		FocusNext:     key("focus next", "ctrl+l"),

		ChannelBack:    key("back", "alt+left"),
		ChannelForward: key("forward", "alt+right"),

		Favorites:    favoriteKeybinds(),
		SetFavorites: setFavoriteKeybinds(),

		Picker: PickerKeybinds{
			SelectionKeybinds: emacs,
			Select:            key("sel", "enter"),
			Cancel:            key("cancel", "esc"),
		},
		Inbox: InboxKeybinds{
			MarkRead:    key("mark read", "ctrl+r"),
			MarkAllRead: key("mark all read", "alt+r"),
		},
		GuildsTree: GuildsTreeKeybinds{
			TreeKeybinds:         tree,
			SelectPreviousUnread: key("prev unread", "K"),
			SelectNextUnread:     key("next unread", "J"),
			ToggleVoice:          key("join voice", "v"),
			IncreaseVolume:       key("volume up", ">"),
			DecreaseVolume:       key("volume down", "<"),
			ToggleMemberMute:     key("mute", "0"),
		},
		MembersTree: tree,
		MessagesList: MessagesListKeybinds{
			SelectionKeybinds: vi,
			ScrollKeybinds:    scrollKeybinds("K", "J", "home", "end"),

			SelectReply:  key("sel reply", "s"),
			Reply:        key("reply", "R"),
			ReplyMention: key("@reply", "r"),

			Cancel: key("cancel", "esc"),
			Edit:   key("edit", "e"),

			Delete:        key("force delete", ""),
			DeleteConfirm: key("delete", "d"),

			Open:          key("open", "o"),
			OpenInBrowser: key("open browser", "O"),
			React:         key("react", "a"),
			Download:      key("download", "D"),
			Play:          key("play", "p"),
			SeekBackward:  key("seek back", "h", "left"),
			SeekForward:   key("seek forward", "l", "right"),

			Remind: key("remind", "t"),

			YankContent: key("copy text", "y"),
			YankURL:     key("copy url", "u"),
			YankID:      key("copy id", "i"),
		},
		Composer: ComposerKeybinds{
			EditLast:           key("edit last", "up"),
			Paste:              key("paste", "ctrl+v"),
			Send:               key("send", "enter"),
			Newline:            key("nl", "shift+enter"),
			Cancel:             key("cancel", "esc"),
			TabComplete:        key("complete", "tab"),
			ToggleReplyMention: key("toggle @reply", "shift+tab"),
			Undo:               key("undo", "ctrl+u"),

			OpenEditor:     key("editor", "ctrl+e"),
			OpenFilePicker: key("attach", "ctrl+\\"),

			CursorLeft:  key("left", "ctrl+b"),
			CursorRight: key("right", "ctrl+f"),
			CursorUp:    key("up", "ctrl+p"),
			CursorDown:  key("down", "ctrl+n"),
			LineStart:   key("line start", "ctrl+a"),
			LineEnd:     key("line end", "ctrl+shift+e"),
			WordLeft:    key("word left", "alt+b"),
			WordRight:   key("word right", "alt+f"),

			DeleteBackward:        key("del back", "ctrl+shift+h"),
			DeleteForward:         key("del", "ctrl+shift+d"),
			DeleteWordBackward:    key("del word back", "alt+backspace"),
			DeleteWordForward:     key("del word", "alt+shift+d"),
			DeleteToSpaceBackward: key("del to space", "ctrl+w"),
			DeleteToLineStart:     key("del to line start", "ctrl+j"),
			DeleteToLineEnd:       key("del to line end", "ctrl+shift+k"),
		},
		Autocomplete: AutocompleteKeybinds{SelectionKeybinds: completion},

		Logout: key("logout", "ctrl+d"),
		Quit:   key("quit", "ctrl+c"),
	}
}
