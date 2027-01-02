package cli

import (
	"encoding/json"
	"testing"
)

func TestServiceInfoRegressionBaselineJSON(t *testing.T) {
	saveAndResetGlobals(t)
	newRawStub(t, "application/json", []byte(`{
		"error":{"code":"OK"},
		"data":{
			"health":{"diagnostics":[{"kind":"deploy_regression","service_version":"v3","baseline_version":"v1",
				"baseline_share":0.9,"comparison_mode":"before_after","env":""}]},
			"version":{"deploys":[{"service_version":"v3","previous_version":"v2","env":""}]}
		}
	}`), true)
	stdout, _, err := execCommandSplit("o11y", "service-info", "--service-name", "checkout", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Health struct {
			Diagnostics []map[string]any `json:"diagnostics"`
		} `json:"health"`
		Version struct {
			Deploys []map[string]any `json:"deploys"`
		} `json:"version"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Version.Deploys) != 1 || got.Version.Deploys[0]["previous_version"] != "v2" ||
		len(got.Health.Diagnostics) != 1 {
		t.Fatalf("unexpected timeline or diagnostics: %s", stdout)
	}
	d := got.Health.Diagnostics[0]
	if _, old := d["previous_version"]; old || d["service_version"] != "v3" || d["baseline_version"] != "v1" ||
		d["baseline_share"] != 0.9 || d["comparison_mode"] != "before_after" || d["env"] != "" {
		t.Fatalf("unexpected regression diagnostic: %v", d)
	}
}
