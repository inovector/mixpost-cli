package cli

import (
	"reflect"
	"testing"
)

const groupUUID = "e427bc94-cfbc-4af7-8b0f-5a53b3b629a6"

const groupPayload = `{"id":1,"uuid":"e427bc94-cfbc-4af7-8b0f-5a53b3b629a6","name":"Client A","account_ids":[7,3]}`

func accountIDsOf(t *testing.T, body map[string]any) []float64 {
	t.Helper()
	raw, present := body["accounts"]
	if !present {
		t.Fatalf("body has no accounts: %v", body)
	}
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("accounts = %#v, want an array", raw)
	}
	ids := []float64{}
	for _, item := range items {
		ids = append(ids, item.(float64))
	}
	return ids
}

func TestAccountGroupCreateResolvesAccounts(t *testing.T) {
	api := newFakeAPI(map[string]string{
		"GET /accounts":        accountsPayload,
		"POST /account-groups": groupPayload,
	})
	_, stderr, code := run(t, api, "account-group", "create", "--name", "Client A", "--account", "acme,9")
	if code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}

	body := api.last(t, "POST", "/account-groups").Body
	if body["name"] != "Client A" {
		t.Errorf("name = %v", body["name"])
	}
	if got := accountIDsOf(t, body); !reflect.DeepEqual(got, []float64{9, 7}) && !reflect.DeepEqual(got, []float64{7, 9}) {
		t.Errorf("accounts = %v, want 7 and 9", got)
	}
}

func TestAccountGroupCreateWithoutAccountsSendsAnEmptySet(t *testing.T) {
	api := newFakeAPI(map[string]string{"POST /account-groups": groupPayload})
	if _, stderr, code := run(t, api, "account-group", "create", "--name", "Client A"); code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	if got := accountIDsOf(t, api.last(t, "POST", "/account-groups").Body); len(got) != 0 {
		t.Errorf("accounts = %v, want []", got)
	}
	if n := api.count("GET", "/accounts"); n != 0 {
		t.Errorf("%d account lookups were made for no accounts", n)
	}
}

func TestAccountGroupCreateRequiresAName(t *testing.T) {
	if _, _, code := run(t, newFakeAPI(nil), "account-group", "create"); code != ExitUsage {
		t.Errorf("exit code = %d, want %d", code, ExitUsage)
	}
}

func TestAccountGroupRenameLeavesTheAccountsOut(t *testing.T) {
	api := newFakeAPI(map[string]string{"PUT /account-groups/" + groupUUID: groupPayload})
	if _, stderr, code := run(t, api, "account-group", "update", groupUUID, "--name", "Renamed"); code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	body := api.last(t, "PUT", "/account-groups/"+groupUUID).Body
	if _, present := body["accounts"]; present || body["name"] != "Renamed" {
		t.Errorf("body = %v, want only the name", body)
	}
}

func TestAccountGroupUpdateReplacesOrEmptiesTheAccounts(t *testing.T) {
	api := newFakeAPI(map[string]string{"PUT /account-groups/" + groupUUID: groupPayload})

	if _, stderr, code := run(t, api, "account-group", "update", groupUUID, "--account", "9"); code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	if got := accountIDsOf(t, api.last(t, "PUT", "/account-groups/"+groupUUID).Body); !reflect.DeepEqual(got, []float64{9}) {
		t.Errorf("accounts = %v, want [9]", got)
	}

	if _, stderr, code := run(t, api, "account-group", "update", groupUUID, "--account", ""); code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	if got := accountIDsOf(t, api.last(t, "PUT", "/account-groups/"+groupUUID).Body); len(got) != 0 {
		t.Errorf("accounts = %v, want []", got)
	}
}

func TestAccountGroupUpdateAddsAndRemovesFromTheCurrentSet(t *testing.T) {
	api := newFakeAPI(map[string]string{
		"GET /accounts":                    accountsPayload,
		"GET /account-groups/" + groupUUID: groupPayload,
		"PUT /account-groups/" + groupUUID: groupPayload,
	})
	_, stderr, code := run(t, api, "account-group", "update", groupUUID, "--add-account", "acme-inc", "--add-account", "3", "--remove-account", "7")
	if code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	if got := accountIDsOf(t, api.last(t, "PUT", "/account-groups/"+groupUUID).Body); !reflect.DeepEqual(got, []float64{3, 9}) {
		t.Errorf("accounts = %v, want [3 9]", got)
	}
}

func TestAccountGroupUpdateRefusesConflictingOrMissingFlags(t *testing.T) {
	api := newFakeAPI(nil)
	cases := [][]string{
		{"account-group", "update", groupUUID},
		{"account-group", "update", groupUUID, "--account", "7", "--add-account", "9"},
	}
	for _, args := range cases {
		if _, _, code := run(t, api, args...); code != ExitUsage {
			t.Errorf("%v: exit code = %d, want %d", args, code, ExitUsage)
		}
	}
	if n := api.count("PUT", "/account-groups/"+groupUUID); n != 0 {
		t.Errorf("%d updates were sent", n)
	}
}

func TestAccountGroupDeleteSendsOneRequestPerGroup(t *testing.T) {
	other := "d7a96ce9-4c50-447f-91b3-1e36285e94fd"
	api := newFakeAPI(map[string]string{
		"DELETE /account-groups/" + groupUUID: `{"success":true}`,
		"DELETE /account-groups/" + other:     `{"success":true}`,
	})
	if _, stderr, code := run(t, api, "account-group", "delete", groupUUID, other, "--yes"); code != ExitOK {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr)
	}
	api.last(t, "DELETE", "/account-groups/"+groupUUID)
	api.last(t, "DELETE", "/account-groups/"+other)
}

func TestEditIDsKeepsOrderAndDropsRepeats(t *testing.T) {
	got := editIDs([]int{7, 3}, []int{3, 9, 9}, []int{7})
	if !reflect.DeepEqual(got, []int{3, 9}) {
		t.Errorf("editIDs = %v, want [3 9]", got)
	}
}
