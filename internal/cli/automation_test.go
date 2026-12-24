package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestAutomationCreateDailyDefaultsEnabled(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily SRE brief",
		"--team-id", "123",
		"--schedule", "daily",
		"--at", "08:30",
		"--prompt", "Summarize yesterday's incidents",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-daily] unexpected error: %v", err)
	}
	if stub.lastPath != "/safari/automation/rule/create" {
		t.Fatalf("[automation-create-daily] path = %q", stub.lastPath)
	}
	assertBody(t, stub.lastBody, "name", "Daily SRE brief")
	assertBody(t, stub.lastBody, "team_id", float64(123))
	assertBody(t, stub.lastBody, "cron_expr", "30 8 * * *")
	assertBody(t, stub.lastBody, "enabled", true)
	assertBody(t, stub.lastBody, "schedule_trigger_enabled", true)
	assertBody(t, stub.lastBody, "prompt", "Summarize yesterday's incidents")
}

func TestAutomationCreateExecutionDestinationWireContract(t *testing.T) {
	t.Run("omits server selected destination", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)

		_, err := execCommand(
			"automation", "create",
			"--name", "Daily SRE brief",
			"--prompt", "Summarize yesterday's incidents",
			"--json",
		)
		if err != nil {
			t.Fatalf("[automation-create-omitted-destination] unexpected error: %v", err)
		}
		for _, field := range []string{"run_in", "team_id"} {
			if _, ok := stub.lastBody[field]; ok {
				t.Fatalf("[automation-create-omitted-destination] %s must be omitted, body=%#v", field, stub.lastBody)
			}
		}
	})

	t.Run("sends explicit chat and personal scope", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)

		_, err := execCommand(
			"automation", "create",
			"--name", "Daily SRE brief",
			"--prompt", "Summarize yesterday's incidents",
			"--run-in", "current-chat",
			"--team-id", "0",
			"--json",
		)
		if err != nil {
			t.Fatalf("[automation-create-current-chat] unexpected error: %v", err)
		}
		assertBody(t, stub.lastBody, "run_in", "current-chat")
		assertBody(t, stub.lastBody, "team_id", float64(0))
	})

	t.Run("rejects invalid destination before request", func(t *testing.T) {
		saveAndResetGlobals(t)
		stub := newGFStub(t)

		_, err := execCommand(
			"automation", "create",
			"--name", "Daily SRE brief",
			"--prompt", "Summarize yesterday's incidents",
			"--run-in", "other-chat",
		)
		if err == nil || !strings.Contains(err.Error(), "--run-in must be current-chat or web") {
			t.Fatalf("[automation-create-invalid-destination] err = %v", err)
		}
		if stub.requests != 0 {
			t.Fatalf("[automation-create-invalid-destination] request must not reach API, requests=%d", stub.requests)
		}
	})
}

func TestAutomationScheduleHelpDocumentsTimezone(t *testing.T) {
	saveAndResetGlobals(t)

	for _, args := range [][]string{
		{"automation", "create", "--help"},
		{"automation", "update", "auto_123", "--help"},
	} {
		out, err := execCommand(args...)
		if err != nil {
			t.Fatalf("%v unexpected error: %v", args, err)
		}
		for _, want := range []string{
			"do not convert it to UTC",
			"--timezone",
			automationTimezoneNote,
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("%v help missing %q\n%s", args, want, out)
			}
		}
		if strings.Contains(out, "has no --timezone flag") {
			t.Fatalf("%v help still says the command has no --timezone flag\n%s", args, out)
		}
	}
}

func TestAutomationCreateHelpDocumentsFreshIMExecutionAndScheduleLimit(t *testing.T) {
	saveAndResetGlobals(t)

	out, err := execCommand("automation", "create", "--help")
	if err != nil {
		t.Fatalf("[automation-create-help] unexpected error: %v", err)
	}
	for _, want := range []string{
		"fresh execution session",
		"fresh IM thread",
		"Write the task prompt with the needed chat context",
		"say \"above\"",
		"scope no longer matches the rule",
		"skipped. War-room Automations keep their existing behavior",
		"The fastest supported schedule is once per hour",
		"wildcards, ranges, lists, and steps are unsupported",
		"Self-contained task prompt for the fresh AI SRE execution",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("[automation-create-help] missing %q\n%s", want, out)
		}
	}
}

func TestAutomationCreateTimezone(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily SRE brief",
		"--schedule", "daily",
		"--at", "09:00",
		"--prompt", "Summarize yesterday's incidents",
		"--timezone", "Asia/Shanghai",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-timezone] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "timezone", "Asia/Shanghai")
}

func TestAutomationCreateExplicitEmptyTimezoneIsOmitted(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily SRE brief",
		"--prompt", "Summarize yesterday's incidents",
		"--timezone", "",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-empty-timezone] unexpected error: %v", err)
	}
	// CreateRequest.Timezone is a string with omitempty, so an explicit ""
	// is dropped. Update's pointer is what sends an empty string.
	if _, ok := stub.lastBody["timezone"]; ok {
		t.Fatalf("[automation-create-empty-timezone] empty string must not be on the wire, body=%#v", stub.lastBody)
	}
}

func TestAutomationCreateOmitsTimezone(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily SRE brief",
		"--prompt", "Summarize yesterday's incidents",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-omit-timezone] unexpected error: %v", err)
	}
	if _, ok := stub.lastBody["timezone"]; ok {
		t.Fatalf("[automation-create-omit-timezone] timezone must be omitted, body=%#v", stub.lastBody)
	}
}

func TestAutomationUpdateTimezone(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "update", "auto_123",
		"--timezone", "Asia/Tokyo",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-update-timezone] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "rule_id", "auto_123")
	assertBody(t, stub.lastBody, "timezone", "Asia/Tokyo")
	if _, ok := stub.lastBody["cron_expr"]; ok {
		t.Fatalf("[automation-update-timezone] cron_expr must stay omitted, body=%#v", stub.lastBody)
	}
}

func TestAutomationUpdateEmptyTimezoneIsSent(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "update", "auto_123",
		"--timezone", "",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-update-empty-timezone] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "timezone", "")
}

func TestAutomationUpdateOmitsTimezone(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "update", "auto_123",
		"--name", "Daily brief v2",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-update-omit-timezone] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "name", "Daily brief v2")
	if _, ok := stub.lastBody["timezone"]; ok {
		t.Fatalf("[automation-update-omit-timezone] timezone must stay nil, body=%#v", stub.lastBody)
	}
}

func TestSafariAutomationRuleUpdateTimezone(t *testing.T) {
	saveAndResetGlobals(t)

	help, err := execCommand("safari", "automation-rule-update", "--help")
	if err != nil {
		t.Fatalf("[safari-update-timezone] help: %v", err)
	}
	if !strings.Contains(help, "--timezone") {
		t.Fatalf("[safari-update-timezone] help missing --timezone\n%s", help)
	}

	stub := newGFStub(t)
	_, err = execCommand(
		"safari", "automation-rule-update", "arule_1",
		"--name", "kept",
		"--json",
	)
	if err != nil {
		t.Fatalf("[safari-update-timezone] omit: %v", err)
	}
	if _, ok := stub.lastBody["timezone"]; ok {
		t.Fatalf("[safari-update-timezone] omitted flag must not send timezone, body=%#v", stub.lastBody)
	}

	_, err = execCommand(
		"safari", "automation-rule-update", "arule_1",
		"--timezone", "",
		"--json",
	)
	if err != nil {
		t.Fatalf("[safari-update-timezone] empty: %v", err)
	}
	assertBody(t, stub.lastBody, "timezone", "")

	_, err = execCommand(
		"safari", "automation-rule-update", "arule_1",
		"--timezone", "Europe/London",
		"--json",
	)
	if err != nil {
		t.Fatalf("[safari-update-timezone] named: %v", err)
	}
	assertBody(t, stub.lastBody, "timezone", "Europe/London")
}

func TestAutomationCreateWarRoomOnly(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "War room responder",
		"--war-room-trigger",
		"--war-room-channel-ids", "3521074710131,3521074710132",
		"--war-room-filters", `[[{"key":"severity","oper":"IN","vals":["Critical","Warning"]}]]`,
		"--prompt", "Triage the incident inside the war room",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-war-room-only] unexpected error: %v", err)
	}
	if stub.lastPath != "/safari/automation/rule/create" {
		t.Fatalf("[automation-create-war-room-only] path = %q", stub.lastPath)
	}
	assertBody(t, stub.lastBody, "cron_expr", automationHTTPPostOnlyCron)
	assertBody(t, stub.lastBody, "schedule_trigger_enabled", false)
	assertBody(t, stub.lastBody, "war_room_trigger_enabled", true)
	assertBody(t, stub.lastBody, "war_room_channel_ids", []any{float64(3521074710131), float64(3521074710132)})
	assertBody(t, stub.lastBody, "war_room_filters", []any{[]any{map[string]any{"key": "severity", "oper": "IN", "vals": []any{"Critical", "Warning"}}}})
}

func TestAutomationCreateWarRoomKeepsSchedule(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily war room check",
		"--schedule", "daily",
		"--at", "09:00",
		"--war-room-trigger",
		"--war-room-channel-ids", "3521074710131",
		"--prompt", "Check open war rooms",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-war-room-scheduled] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "cron_expr", "0 9 * * *")
	assertBody(t, stub.lastBody, "schedule_trigger_enabled", true)
	assertBody(t, stub.lastBody, "war_room_trigger_enabled", true)
}

func TestAutomationCreateWarRoomRequiresChannels(t *testing.T) {
	saveAndResetGlobals(t)
	newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Broken",
		"--war-room-trigger",
		"--prompt", "missing filters",
		"--json",
	)
	if err == nil || !strings.Contains(err.Error(), "--war-room-trigger requires --war-room-channel-ids") {
		t.Fatalf("[automation-create-war-room-missing-filters] err = %v", err)
	}
}

func TestAutomationCreateWarRoomOmitsUnsetFilters(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Plain daily",
		"--schedule", "daily",
		"--at", "09:00",
		"--prompt", "plain",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-war-room-omitted] unexpected error: %v", err)
	}
	for _, field := range []string{"war_room_trigger_enabled", "war_room_channel_ids", "war_room_filters"} {
		if _, ok := stub.lastBody[field]; ok {
			t.Fatalf("[automation-create-war-room-omitted] %s must be omitted, body=%#v", field, stub.lastBody)
		}
	}
}

func TestAutomationUpdateWarRoomTrigger(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "update", "auto_123",
		"--enable-war-room-trigger",
		"--war-room-channel-ids", "3521074710131",
		"--war-room-filters", `[[{"key":"severity","oper":"IN","vals":["Critical"]}]]`,
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-update-war-room] unexpected error: %v", err)
	}
	if stub.lastPath != "/safari/automation/rule/update" {
		t.Fatalf("[automation-update-war-room] path = %q", stub.lastPath)
	}
	assertBody(t, stub.lastBody, "war_room_trigger_enabled", true)
	assertBody(t, stub.lastBody, "war_room_channel_ids", []any{float64(3521074710131)})
	assertBody(t, stub.lastBody, "war_room_filters", []any{[]any{map[string]any{"key": "severity", "oper": "IN", "vals": []any{"Critical"}}}})
}

func TestAutomationUpdateWarRoomTriggerConflict(t *testing.T) {
	saveAndResetGlobals(t)
	newGFStub(t)

	_, err := execCommand(
		"automation", "update", "auto_123",
		"--enable-war-room-trigger",
		"--disable-war-room-trigger",
		"--json",
	)
	if err == nil || !strings.Contains(err.Error(), "only one of --enable-war-room-trigger or --disable-war-room-trigger") {
		t.Fatalf("[automation-update-war-room-conflict] err = %v", err)
	}
}

func TestAutomationCreateHTTPPostOnly(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Webhook triage",
		"--http-post-trigger",
		"--prompt", "Handle the posted payload",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-post-only] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "cron_expr", automationHTTPPostOnlyCron)
	assertBody(t, stub.lastBody, "enabled", true)
	assertBody(t, stub.lastBody, "schedule_trigger_enabled", false)
	assertBody(t, stub.lastBody, "http_post_trigger_enabled", true)
}

func TestAutomationUpdateMutableFields(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)
	stdinReader = strings.NewReader("updated prompt\n")

	_, err := execCommand(
		"automation", "update", "auto_123",
		"--disable",
		"--disable-schedule",
		"--enable-http-post-trigger",
		"--rotate-http-post-token",
		"--prompt-file", "-",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-update] unexpected error: %v", err)
	}
	if stub.lastPath != "/safari/automation/rule/update" {
		t.Fatalf("[automation-update] path = %q", stub.lastPath)
	}
	assertBody(t, stub.lastBody, "rule_id", "auto_123")
	assertBody(t, stub.lastBody, "enabled", false)
	assertBody(t, stub.lastBody, "schedule_trigger_enabled", false)
	assertBody(t, stub.lastBody, "http_post_trigger_enabled", true)
	assertBody(t, stub.lastBody, "rotate_http_post_trigger_token", true)
	assertBody(t, stub.lastBody, "prompt", "updated prompt")
	if _, ok := stub.lastBody["team_id"]; ok {
		t.Fatalf("[automation-update] team_id must not be sent by the friendly update command: %#v", stub.lastBody)
	}
}

func TestAutomationUpdateDoesNotExposeScopeFlag(t *testing.T) {
	saveAndResetGlobals(t)
	newGFStub(t)

	_, err := execCommand("automation", "update", "auto_123", "--team-id", "456")
	if err == nil {
		t.Fatal("[automation-update-scope] expected unknown flag error")
	}
	if !strings.Contains(err.Error(), "unknown flag: --team-id") {
		t.Fatalf("[automation-update-scope] err = %v", err)
	}
}

func TestSafariAutomationRuleUpdateDoesNotExposeExecutionTargetFlags(t *testing.T) {
	saveAndResetGlobals(t)
	newGFStub(t)

	for _, flag := range []string{"--team-id", "--run-in"} {
		_, err := execCommand("safari", "automation-rule-update", "auto_123", flag, "0")
		if err == nil || !strings.Contains(err.Error(), "unknown flag") {
			t.Fatalf("[safari-automation-update-target] %s err = %v", flag, err)
		}
	}
}

func TestAutomationFireSendsBearerToken(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)
	stub.data = map[string]any{
		"type":        "routine_fire",
		"session_id":  "sess_123",
		"session_url": "/safari/session/sess_123",
	}

	_, err := execCommand(
		"automation", "fire", "auttrig_123",
		"--token", "token-123",
		"--text", "manual test",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-fire] unexpected error: %v", err)
	}
	if stub.lastPath != "/safari/automation/triggers/auttrig_123/fire" {
		t.Fatalf("[automation-fire] path = %q", stub.lastPath)
	}
	if stub.lastAuthorization != "Bearer token-123" {
		t.Fatalf("[automation-fire] authorization = %q", stub.lastAuthorization)
	}
	assertBody(t, stub.lastBody, "text", "manual test")
}

func TestAutomationFireDoesNotExposeIgnoredDedupKey(t *testing.T) {
	saveAndResetGlobals(t)
	newGFStub(t)

	_, err := execCommand(
		"automation", "fire", "auttrig_123",
		"--token", "token-123",
		"--dedup-key", "once",
	)
	if err == nil || !strings.Contains(err.Error(), "unknown flag: --dedup-key") {
		t.Fatalf("expected dedup-key to be rejected, got %v", err)
	}
}

func TestSafariAutomationTriggerFirePathCommand(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"safari", "automation-triggers-{trigger_id}-fire", "auttrig_123",
		"--token", "token-123",
		"--data", `{"text":"from data"}`,
		"--json",
	)
	if err != nil {
		t.Fatalf("[safari-automation-trigger-fire] unexpected error: %v", err)
	}
	if stub.lastPath != "/safari/automation/triggers/auttrig_123/fire" {
		t.Fatalf("[safari-automation-trigger-fire] path = %q", stub.lastPath)
	}
	if stub.lastAuthorization != "Bearer token-123" {
		t.Fatalf("[safari-automation-trigger-fire] authorization = %q", stub.lastAuthorization)
	}
	assertBody(t, stub.lastBody, "text", "from data")
}

func TestAutomationCronHelpers(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		at       string
		weekday  string
		cron     string
		want     string
	}{
		{name: "hourly", schedule: "hourly", at: "00:15", want: "15 * * * *"},
		{name: "daily default", schedule: "daily", want: "0 9 * * *"},
		{name: "weekly", schedule: "weekly", at: "10:05", weekday: "fri", want: "5 10 * * 5"},
		{name: "cron", cron: "7 8 * * 1", want: "7 8 * * 1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveAutomationCron(tc.schedule, tc.at, tc.weekday, tc.cron)
			if err != nil {
				t.Fatalf("resolveAutomationCron() unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("resolveAutomationCron() = %q, want %q", got, tc.want)
			}
		})
	}
}

func assertBody(t *testing.T, body map[string]any, key string, want any) {
	t.Helper()
	got, ok := body[key]
	if !ok {
		t.Fatalf("missing body[%q] in %#v", key, body)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		var buf bytes.Buffer
		fmt.Fprintf(&buf, "body[%q] = %#v, want %#v\nfull body: %#v", key, got, want, body)
		t.Fatal(buf.String())
	}
}

func TestAutomationUpdateWarRoomFiltersClear(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand("automation", "update", "auto_123", "--war-room-filters", "[]", "--json")
	if err != nil {
		t.Fatalf("[automation-update-war-room-clear] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "war_room_filters", []any{})
}

func TestAutomationWarRoomFiltersRejectsInvalidJSON(t *testing.T) {
	saveAndResetGlobals(t)
	newGFStub(t)

	_, err := execCommand("automation", "update", "auto_123", "--war-room-filters", "Critical", "--json")
	if err == nil || !strings.Contains(err.Error(), "--war-room-filters must be a JSON array of condition groups") {
		t.Fatalf("[automation-war-room-filters-invalid] err = %v", err)
	}
}

func TestAutomationCreateModel(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily SRE brief",
		"--prompt", "Summarize yesterday's incidents",
		"--model", "pro",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-model] unexpected error: %v", err)
	}
	assertBody(t, stub.lastBody, "model", "pro")
}

func TestAutomationCreateOmitsModel(t *testing.T) {
	saveAndResetGlobals(t)
	stub := newGFStub(t)

	_, err := execCommand(
		"automation", "create",
		"--name", "Daily SRE brief",
		"--prompt", "Summarize yesterday's incidents",
		"--json",
	)
	if err != nil {
		t.Fatalf("[automation-create-omit-model] unexpected error: %v", err)
	}
	if _, ok := stub.lastBody["model"]; ok {
		t.Fatalf("[automation-create-omit-model] model must be omitted, body=%#v", stub.lastBody)
	}
}

func TestAutomationUpdateModel(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
		sent bool
	}{
		{"set", []string{"--model", "max"}, "max", true},
		{"restore-default", []string{"--model", ""}, "", true},
		{"keep", []string{"--name", "Daily brief v2"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saveAndResetGlobals(t)
			stub := newGFStub(t)

			args := append([]string{"automation", "update", "auto_123"}, tc.args...)
			if _, err := execCommand(append(args, "--json")...); err != nil {
				t.Fatalf("[automation-update-model] unexpected error: %v", err)
			}
			if !tc.sent {
				if _, ok := stub.lastBody["model"]; ok {
					t.Fatalf("[automation-update-model] model must stay omitted, body=%#v", stub.lastBody)
				}
				return
			}
			assertBody(t, stub.lastBody, "model", tc.want)
		})
	}
}
