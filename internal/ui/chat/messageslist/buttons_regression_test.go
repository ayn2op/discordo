package messageslist

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/tview/cmd"
)

const sectionActions = `[{"type":9,"id":1,"components":[{"type":10,"id":2,"content":"Production"}],"accessory":{"type":2,"id":3,"style":1,"label":"Restart","custom_id":"create"}},{"type":9,"id":4,"components":[{"type":10,"id":5,"content":"Staging"}],"accessory":{"type":2,"id":6,"style":1,"label":"Restart","custom_id":"stage"}}]`

func TestNestedActionButtons(t *testing.T) {
	for _, tc := range []struct{ name, components string }{
		{"container", `[{"type":17,"components":[{"type":1,"components":[{"type":2,"style":1,"label":"Action","custom_id":"action"}]}]}]`},
		{"section_accessory", `[{"type":9,"components":[{"type":10,"content":"Action"}],"accessory":{"type":2,"style":1,"label":"Action","custom_id":"action"}}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m discord.Message
			if err := json.Unmarshal([]byte(`{"id":"2","channel_id":"1","flags":32768,"components":`+tc.components+`}`), &m); err != nil {
				t.Fatal(err)
			}
			if got := actionButtons(m.Components); len(got) != 1 {
				t.Fatalf("valid decoded V2 action buttons = %d, want 1", len(got))
			}
		})
	}
}

func TestEmojiDistinguishesButtons(t *testing.T) {
	var message discord.Message
	if err := json.Unmarshal([]byte(`{"id":"2","channel_id":"1","components":[{"type":1,"components":[{"type":2,"style":1,"label":"Vote","emoji":{"name":"🇦"},"custom_id":"vote:a"},{"type":2,"style":1,"label":"Vote","emoji":{"name":"🇧"},"custom_id":"vote:b"}]}]}`), &message); err != nil {
		t.Fatal(err)
	}
	ml := newTestModel(t, testConfig(t))
	ml.setMessages([]discord.Message{message})
	ml.selectBottom()
	task, ok := ml.showButtons().(cmd.Task)
	if !ok {
		t.Fatal("no dialog")
	}
	dialog, ok := task().(ui.DialogMsg)
	if !ok {
		t.Fatal("not a dialog")
	}
	if len(dialog.Buttons) != 3 {
		t.Fatalf("got %d choices, want Cancel and two actions", len(dialog.Buttons))
	}
	if dialog.Buttons[1].Label == dialog.Buttons[2].Label {
		t.Fatalf("distinct emoji actions render identically: %q and %q", dialog.Buttons[1].Label, dialog.Buttons[2].Label)
	}
}

func TestButtonPickerDistinguishesSectionTargets(t *testing.T) {
	var message discord.Message
	if err := json.Unmarshal([]byte(`{"id":"2","channel_id":"1","flags":32768,"components":`+sectionActions+`}`), &message); err != nil {
		t.Fatal(err)
	}
	ml := newTestModel(t, testConfig(t))
	ml.setMessages([]discord.Message{message})
	ml.selectBottom()
	task, ok := ml.showButtons().(cmd.Task)
	if !ok {
		t.Fatal("no button picker")
	}
	dialog := task().(ui.DialogMsg)
	if len(dialog.Buttons) != 3 {
		t.Fatalf("expected Cancel and both Section actions, got %+v", dialog.Buttons)
	}
	for i, target := range []string{"Production", "Staging"} {
		choice := dialog.Buttons[i+1]
		if choice.Cmd == nil || !strings.Contains(choice.Label, "Restart") || !strings.Contains(choice.Label, target) {
			t.Fatalf("expected actionable Restart for %s, got %+v", target, choice)
		}
	}
}

func TestButtonPickerBoundsLongSectionLabels(t *testing.T) {
	padding := strings.Repeat("additional context ", 90)
	for _, tc := range []struct {
		name, prod, stage string
		want              int
	}{
		{"leading targets", "Production " + padding, "Staging " + padding, 2},
		{"trailing targets", padding + "Production", padding + "Staging", 2},
		{"same visible excerpt", padding + "Production " + padding, padding + "Staging " + padding, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var components discord.TopLevelComponents
			fixture := strings.NewReplacer("Production", tc.prod, "Staging", tc.stage).Replace(sectionActions)
			if err := json.Unmarshal([]byte(fixture), &components); err != nil {
				t.Fatal(err)
			}
			buttons := actionButtons(components)
			if len(buttons) != tc.want {
				t.Fatalf("got %d actions, want %d", len(buttons), tc.want)
			}
			for i, button := range buttons {
				if len([]rune(button.label)) > 80 || !strings.Contains(button.label, []string{"Production", "Staging"}[i]) {
					t.Fatalf("action %d lacks a short, distinguishing label: %.100q", i, button.label)
				}
			}
		})
	}
}

func TestButtonPickerOmitsAmbiguousActions(t *testing.T) {
	var message discord.Message
	if err := json.Unmarshal([]byte(`{"id":"2","channel_id":"1","components":[{"type":1,"components":[{"type":2,"style":1,"label":"Restart","custom_id":"a"},{"type":2,"style":1,"label":"Restart","custom_id":"b"},{"type":2,"style":1,"label":"Cancel","custom_id":"c"},{"type":2,"style":1,"label":"View","custom_id":"view"},{"type":2,"style":1,"label":"Preview","custom_id":"collision"}]},{"type":1,"components":[{"type":2,"style":1,"label":"Archive","custom_id":"collision"}]}]}`), &message); err != nil {
		t.Fatal(err)
	}
	ml := newTestModel(t, testConfig(t))
	ml.setMessages([]discord.Message{message})
	ml.selectBottom()
	task, ok := ml.showButtons().(cmd.Task)
	if !ok {
		t.Fatal("no button picker for the unambiguous action")
	}
	dialog := task().(ui.DialogMsg)
	if len(dialog.Buttons) != 2 || dialog.Buttons[0].Label != "Cancel" || dialog.Buttons[0].Cmd != nil || dialog.Buttons[1].Label != "View" || dialog.Buttons[1].Cmd == nil {
		t.Fatalf("expected Cancel and View only, got %+v", dialog.Buttons)
	}
}
