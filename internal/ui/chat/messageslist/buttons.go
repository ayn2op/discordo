package messageslist

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/ayn2op/arikawa/v3/api"
	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/arikawa/v3/utils/httputil"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/tview"
	"github.com/ayn2op/tview/cmd"
)

const cancelButtonLabel = "Cancel"

type actionButton struct {
	customID       discord.ComponentID
	label, section string
}

// actionButtons returns only actions the picker can identify unambiguously.
func actionButtons(components discord.TopLevelComponents) []actionButton {
	var buttons []actionButton
	ids := make(map[discord.ComponentID]int)
	var visit func(discord.Component, string)
	visit = func(component discord.Component, section string) {
		switch c := component.(type) {
		case *discord.ContainerComponent:
			if c != nil {
				for _, child := range c.Components {
					visit(child, section)
				}
			}
		case *discord.SectionComponent:
			if c != nil {
				var text []string
				for _, child := range c.Components {
					if display, ok := child.(*discord.TextDisplayComponent); ok && display != nil {
						text = append(text, strings.Fields(display.Content)...)
					}
				}
				visit(c.Accessory, strings.Join(text, " "))
			}
		case *discord.ActionRowComponent:
			if c != nil {
				for _, child := range *c {
					visit(child, section)
				}
			}
		case *discord.ButtonComponent:
			if c == nil || c.CustomID == "" {
				return
			}
			ids[c.CustomID]++
			if c.Disabled || c.SKUID.IsValid() {
				return
			}
			if c.Style != nil && c.Style != discord.PrimaryButtonStyle() && c.Style != discord.SecondaryButtonStyle() && c.Style != discord.SuccessButtonStyle() && c.Style != discord.DangerButtonStyle() {
				return
			}
			label := strings.TrimSpace(c.Label)
			if c.Emoji != nil && c.Emoji.Name != "" {
				emoji := c.Emoji.Name
				if c.Emoji.ID.IsValid() {
					emoji = ":" + emoji + ":"
				}
				label = strings.TrimSpace(emoji + " " + label)
			}
			if label == "" {
				label = string(c.CustomID)
			}
			buttons = append(buttons, actionButton{c.CustomID, label, section})
		}
	}
	for _, component := range components {
		visit(component, "")
	}
	labelKey := func(label string) string { return strings.Join(strings.Fields(label), " ") }
	baseCounts := map[string]int{cancelButtonLabel: 1}
	for _, button := range buttons {
		baseCounts[labelKey(button.label)]++
	}
	counts := map[string]int{cancelButtonLabel: 1}
	for i := range buttons {
		button := &buttons[i]
		if baseCounts[labelKey(button.label)] > 1 && button.section != "" {
			context := []rune(button.section)
			if len(context) > 64 {
				// shortcut: show both ends; omit actions if their distinguishing text is only in the middle.
				button.section = string(context[:40]) + "…" + string(context[len(context)-23:])
			}
			button.label += " — " + button.section
		}
		counts[labelKey(button.label)]++
	}
	return slices.DeleteFunc(buttons, func(b actionButton) bool {
		return ids[b.customID] > 1 || counts[labelKey(b.label)] > 1 || labelKey(b.label) == ""
	})
}

func (m Model) showButtons() tview.Cmd {
	message, ok := m.selectedMessage()
	if !ok || m.channel == nil {
		return nil
	}
	snapshot, guildID := *message, m.channel.GuildID
	buttons := []ui.DialogButton{{Label: cancelButtonLabel}}
	for _, button := range actionButtons(snapshot.Components) {
		buttons = append(buttons, ui.DialogButton{Label: button.label, Cmd: cmd.Task(func() tview.Msg {
			err := clickButton(m.state.Client, m.state.Ready().SessionID, guildID, snapshot, button.customID)
			if err != nil {
				return ui.ErrorDialog("activate button", err)
			}
			return ui.DialogMsg{Text: "Button submitted. Check the channel for the application's response.", Buttons: []ui.DialogButton{{Label: "OK"}}}
		})})
	}
	if len(buttons) == 1 {
		return nil
	}
	return cmd.Task(func() tview.Msg {
		return ui.DialogMsg{Text: "Activate a button on the selected message?", Buttons: buttons, List: true}
	})
}

func buttonAppID(message discord.Message) discord.AppID {
	if !message.ApplicationID.IsValid() && message.Author.Bot {
		return discord.AppID(message.Author.ID)
	}
	return message.ApplicationID
}

// buttonComponentIdentity keeps authored media URLs and descriptions but drops API response metadata.
func buttonComponentIdentity(component discord.Component) discord.Component {
	switch c := component.(type) {
	case *discord.ContainerComponent:
		v := *c
		v.Components = slices.Clone(c.Components)
		for i, child := range v.Components {
			v.Components[i] = buttonComponentIdentity(child)
		}
		return &v
	case *discord.SectionComponent:
		v := *c
		v.Accessory = buttonComponentIdentity(v.Accessory)
		return &v
	case *discord.ThumbnailComponent:
		v := *c
		v.Media = discord.UnfurledMediaitem{URL: c.Media.URL}
		return &v
	case *discord.MediaGalleryComponent:
		v := *c
		v.Items = slices.Clone(c.Items)
		for i := range v.Items {
			v.Items[i].Media = discord.UnfurledMediaitem{URL: v.Items[i].Media.URL}
		}
		return &v
	case *discord.FileComponent:
		v := *c
		v.File = discord.UnfurledMediaitem{URL: c.File.URL}
		v.Name, v.Size = "", 0
		return &v
	}
	return component
}

func clickButton(client *api.Client, sessionID string, guildID discord.GuildID, message discord.Message, customID discord.ComponentID) error {
	if sessionID == "" || !message.ID.IsValid() || !message.ChannelID.IsValid() || customID == "" {
		return fmt.Errorf("missing active session or message identity")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client = client.WithContext(ctx)
	// A click is not idempotent; never retry an uncertain submission automatically.
	client.Retries = 1
	// User clients refresh through history; the single-message route is bot-only.
	messages, err := client.MessagesAround(message.ChannelID, message.ID, 1)
	if err != nil {
		return fmt.Errorf("refresh message: %w", err)
	}
	index := slices.IndexFunc(messages, func(m discord.Message) bool { return m.ID == message.ID && m.ChannelID == message.ChannelID })
	if index < 0 {
		return fmt.Errorf("message is no longer available")
	}
	current := messages[index]
	appID := buttonAppID(current)
	if !appID.IsValid() {
		return fmt.Errorf("message has no application identity")
	}
	if appID != buttonAppID(message) || !message.EditedTimestamp.Time().Equal(current.EditedTimestamp.Time()) ||
		message.Content != current.Content || !slices.EqualFunc(message.Components, current.Components, func(a, b discord.TopLevelComponent) bool {
		return reflect.DeepEqual(buttonComponentIdentity(a), buttonComponentIdentity(b))
	}) {
		return fmt.Errorf("message or application changed; reopen the button picker")
	}
	if !slices.ContainsFunc(actionButtons(current.Components), func(b actionButton) bool { return b.customID == customID }) {
		return fmt.Errorf("button is not an unambiguous action")
	}
	payload := map[string]any{
		"type":           discord.ComponentInteractionType,
		"application_id": appID,
		"channel_id":     message.ChannelID,
		"message_id":     message.ID,
		"message_flags":  current.Flags,
		"session_id":     sessionID,
		"nonce":          discord.NewSnowflake(time.Now()).String(),
		"data":           map[string]any{"component_type": discord.ButtonComponentType, "custom_id": customID},
	}
	if guildID.IsValid() {
		payload["guild_id"] = guildID
	}
	return client.FastRequest("POST", api.Endpoint+"interactions", httputil.WithJSONBody(payload))
}
