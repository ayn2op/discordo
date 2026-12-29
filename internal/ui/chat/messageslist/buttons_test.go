package messageslist

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ayn2op/arikawa/v3/api"
	"github.com/ayn2op/arikawa/v3/discord"
	"github.com/ayn2op/discordo/internal/ui"
	"github.com/ayn2op/tview/cmd"
	"github.com/gdamore/tcell/v3"
)

func TestButtonsKeyOpensActionDialog(t *testing.T) {
	ml := newTestModel(t, testConfig(t))
	enabled := discord.TextButtonComponent(discord.PrimaryButtonStyle(), "Create ticket")
	disabled := discord.TextButtonComponent(discord.SecondaryButtonStyle(), "Disabled")
	disabled.Disabled = true
	link := discord.ButtonComponent{Style: discord.LinkButtonStyle("https://example.com"), Label: "Website"}
	ml.setMessages([]discord.Message{{ID: 2, ChannelID: 1, Author: discord.User{ID: 3, Bot: true}, Components: discord.Components(&enabled, &disabled, &link)}})
	ml.selectBottom()
	_, action := ml.Update(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone))
	if action == nil {
		t.Fatal("b did not expose the selected message's buttons")
	}
	task, ok := action.(cmd.Task)
	if !ok {
		t.Fatalf("expected dialog task, got %T", action)
	}
	dialog, ok := task().(ui.DialogMsg)
	if !ok || !dialog.List {
		t.Fatal("button action did not open a scrollable picker")
	}
	if len(dialog.Buttons) != 2 || dialog.Buttons[0].Label != "Cancel" || dialog.Buttons[1].Label != "Create ticket" {
		t.Fatalf("expected Cancel and enabled action only, got %+v", dialog.Buttons)
	}
	if dialog.Buttons[0].Cmd != nil {
		t.Fatal("Cancel must not perform a request")
	}
	if dialog.Buttons[1].Cmd == nil {
		t.Fatal("action button has no command")
	}
}

func TestClickButtonRequest(t *testing.T) {
	const legacy = `{"id":"2","channel_id":"1","author":{"id":"3","bot":true},"content":"Create a ticket","edited_timestamp":null,"components":[{"type":1,"id":1,"components":[{"type":2,"id":2,"style":1,"label":"Create ticket","custom_id":"create"}]}]}`
	const sections = `{"id":"2","channel_id":"1","author":{"id":"3","bot":true},"application_id":"3","flags":32768,"components":` + sectionActions + `}`
	const gallery = `{"type":12,"items":[{"media":{"url":"https://example.com/source.png","proxy_url":"https://example.com/proxy-old.png","width":128,"height":128,"content_type":"image/png"}}]}`
	const thumbnail = `{"type":9,"components":[{"type":10,"content":"Illustration"}],"accessory":{"type":11,"media":{"url":"https://example.com/thumbnail.png","proxy_url":"https://example.com/proxy-old.png"}}}`
	const file = `{"type":13,"file":{"url":"attachment://guide.txt","proxy_url":"https://example.com/proxy-old.txt"},"name":"guide.txt","size":128}`
	withMedia := strings.TrimSuffix(sections, `]}`) + `,{"type":17,"components":[` + gallery + "," + thumbnail + "," + file + `]}]}`
	for _, tc := range []struct {
		name      string
		selected  string
		refreshed string
		id        string
		status    int
		wantPosts int
	}{
		{"legacy success", legacy, legacy, "create", 204, 1},
		{"section success", sections, sections, "create", 204, 1},
		{"media response metadata changed", withMedia, strings.NewReplacer("proxy-old", "proxy-new", `"width":128`, `"width":256`, `"size":128`, `"size":256`).Replace(withMedia), "create", 204, 1},
		{"gallery source changed", withMedia, strings.Replace(withMedia, "source.png", "different.png", 1), "create", 204, 0},
		{"same resolved app", legacy, strings.Replace(legacy, `"author":`, `"application_id":"3","author":`, 1), "create", 204, 1},
		{"disabled", legacy, strings.Replace(legacy, `"style":1`, `"style":1,"disabled":true`, 1), "create", 204, 0},
		{"removed", legacy, strings.Replace(legacy, `"custom_id":"create"`, `"custom_id":"other"`, 1), "create", 204, 0},
		{"renamed", legacy, strings.Replace(legacy, `"label":"Create ticket"`, `"label":"Archive records"`, 1), "create", 204, 0},
		{"changed app", sections, strings.Replace(sections, `"application_id":"3"`, `"application_id":"4"`, 1), "create", 204, 0},
		{"changed bot fallback", legacy, strings.Replace(legacy, `"id":"3"`, `"id":"4"`, 1), "create", 204, 0},
		{"changed section context", sections, strings.Replace(sections, `"content":"Production"`, `"content":"Sandbox"`, 1), "create", 204, 0},
		{"changed legacy context", legacy, strings.Replace(legacy, `"content":"Create a ticket"`, `"content":"Create an urgent alert"`, 1), "create", 204, 0},
		{"edited", legacy, strings.Replace(legacy, `"edited_timestamp":null`, `"edited_timestamp":"2026-11-30T12:00:00Z"`, 1), "create", 204, 0},
		{"forbidden", legacy, legacy, "create", 403, 1},
		{"no duplicate retry", legacy, legacy, "create", 500, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gets, posts atomic.Int32
			var selected discord.Message
			if err := json.Unmarshal([]byte(tc.selected), &selected); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "test-token" {
					t.Error("missing existing client authentication")
				}
				if r.Method == "GET" && r.URL.Path == "/channels/1/messages" && r.URL.Query().Get("around") == "2" {
					gets.Add(1)
					if _, err := fmt.Fprint(w, "["+tc.refreshed+"]"); err != nil {
						t.Error(err)
					}
					return
				}
				if r.Method != "POST" || r.URL.Path != "/interactions" {
					t.Errorf("unexpected route %s %s", r.Method, r.URL.Path)
					w.WriteHeader(404)
					return
				}
				posts.Add(1)
				var got map[string]any
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				for k, v := range map[string]any{"type": float64(3), "application_id": "3", "guild_id": "4", "channel_id": "1", "message_id": "2", "session_id": "session"} {
					if got[k] != v {
						t.Errorf("%s = %v, want %v", k, got[k], v)
					}
				}
				data, ok := got["data"].(map[string]any)
				if !ok || data["component_type"] != float64(2) || data["custom_id"] != tc.id {
					t.Errorf("invalid component data: %v", got["data"])
				}
				if got["message_flags"] != float64(selected.Flags) {
					t.Errorf("message_flags = %v, want %d", got["message_flags"], selected.Flags)
				}
				if got["nonce"] == nil {
					t.Error("missing interaction nonce")
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			old, oldChannels := api.Endpoint, api.EndpointChannels
			api.Endpoint = server.URL + "/"
			api.EndpointChannels = server.URL + "/channels/"
			defer func() { api.Endpoint, api.EndpointChannels = old, oldChannels }()
			err := clickButton(api.NewClient("test-token"), "session", 4, selected, discord.ComponentID(tc.id))
			if gets.Load() != 1 || posts.Load() != int32(tc.wantPosts) {
				t.Fatalf("GETs = %d, POSTs = %d, error = %v; want 1 GET and %d POSTs", gets.Load(), posts.Load(), err, tc.wantPosts)
			}
			if wantError := tc.wantPosts == 0 || tc.status != 204; (err != nil) != wantError {
				t.Fatalf("error = %v, wantError %v", err, wantError)
			}
		})
	}
}

func TestButtonsKeyWithoutActionIsNoOp(t *testing.T) {
	for _, selected := range []bool{false, true} {
		ml := newTestModel(t, testConfig(t))
		ml.setMessages([]discord.Message{{ID: 2, ChannelID: 1}})
		if selected {
			ml.selectBottom()
		}
		_, action := ml.Update(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone))
		if action != nil {
			t.Fatal("b must do nothing without an actionable selection")
		}
	}
}
