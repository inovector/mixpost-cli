package cli

import (
	"reflect"
	"testing"
)

const labelledPostUUID = "8eb4e98d-0000-4000-8000-000000000003"

// An Instagram post already labelled as a paid partnership.
const postWithInstagramLabel = `{
  "uuid": "8eb4e98d-0000-4000-8000-000000000003",
  "status": "draft",
  "accounts": [{"id": 7}],
  "tags": [],
  "versions": [
    {"account_id": 0, "is_original": true, "synced_with": null,
     "options": {"instagram": {"type": "post", "collaborators": [], "audio": null, "paid_partnership": true, "ai_generated": false}},
     "content": [{"body": "Sponsored", "media": [{"id": "4"}]}]}
  ],
  "scheduled_at": null
}`

func TestPostUpdateKeepsTheInstagramLabelsAndAddsNewOnes(t *testing.T) {
	api := newFakeAPI(map[string]string{
		"GET /posts/" + labelledPostUUID: postWithInstagramLabel,
		"PUT /posts/" + labelledPostUUID: `{}`,
	})

	_, stderr, code := run(t, api, "post", "update", labelledPostUUID, "--option", "instagram.ai_generated=true")
	if code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}

	version := api.last(t, "PUT", "/posts/"+labelledPostUUID).Body["versions"].([]any)[0].(map[string]any)
	instagram := version["options"].(map[string]any)["instagram"].(map[string]any)

	want := map[string]any{"paid_partnership": true, "ai_generated": true}
	got := map[string]any{"paid_partnership": instagram["paid_partnership"], "ai_generated": instagram["ai_generated"]}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("instagram labels = %v, want %v: an update sends the whole post back", got, want)
	}
	if instagram["type"] != "post" {
		t.Errorf("instagram type = %v, want the stored one", instagram["type"])
	}
}
