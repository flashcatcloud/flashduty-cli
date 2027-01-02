package cli

import (
	"encoding/json"
	"testing"
)

func TestServiceFaultSeriesJSON(t *testing.T) {
	saveAndResetGlobals(t)
	newRawStub(t, "application/json", []byte(`{"error":{"code":"OK"},"data":{"items":[
 {"red":{"server_fault_rate":0,"error_rate":1},"series":{"server_fault_rate":[0,null,0.3]}},
 {"red":{"fault_classification":"partial"}}
 ]}}`), true)
	stdout, _, err := execCommandSplit("o11y", "service-list", "--sort-by", "server_fault_rate", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Items []struct {
			Red    map[string]any `json:"red"`
			Series struct {
				Rates []*float64 `json:"server_fault_rate"`
			} `json:"series"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || got.Items[0].Red["server_fault_rate"] != float64(0) || got.Items[0].Red["error_rate"] != float64(1) {
		t.Fatalf("unexpected rates: %s", stdout)
	}
	rates := got.Items[0].Series.Rates
	if _, ok := got.Items[1].Red["server_fault_rate"]; ok || len(rates) != 3 || rates[0] == nil || *rates[0] != 0 || rates[1] != nil || rates[2] == nil || *rates[2] != 0.3 {
		t.Fatalf("missing data converted to zeros: %s", stdout)
	}
}
