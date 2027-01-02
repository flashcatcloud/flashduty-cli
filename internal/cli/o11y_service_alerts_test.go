package cli

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestServiceAlertInstanceScopeJSON(t *testing.T) {
	saveAndResetGlobals(t)
	newRawStub(t, "application/json", []byte(`{
  "error":{"code":"OK"},"data":{
    "total":1,"related_only_count":1,"ambiguous_jobs":["worker"],
    "items":[{"severity":"Critical","related_only_reasons":["namespace","environment"]}]
  }
 }`), true)
	stdout, _, err := execCommandSplit("o11y", "alert-service-instance-list", "--data", `{"env":"prod","service_name":"checkout","service_namespace":"shop"}`, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Total   int      `json:"total"`
		Related int      `json:"related_only_count"`
		Jobs    []string `json:"ambiguous_jobs"`
		Items   []struct {
			Reasons []string `json:"related_only_reasons"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 1 || got.Related != 1 || !slices.Equal(got.Jobs, []string{"worker"}) ||
		len(got.Items) != 1 ||
		!slices.Equal(got.Items[0].Reasons, []string{"namespace", "environment"}) {
		t.Fatalf("service alert scope lost in CLI output: %s", stdout)
	}
}

func TestServiceInfoExplicitEmptyNamespace(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"flag", []string{"--service-name", "checkout", "--service-namespace", "", "--mode", "overview"}},
		{"data", []string{"--data", `{"service_name":"checkout","service_namespace":"","mode":"overview"}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saveAndResetGlobals(t)
			stub := newGFStub(t)
			args := append([]string{"o11y", "service-info", "--json"}, tc.args...)
			if _, _, err := execCommandSplit(args...); err != nil {
				t.Fatal(err)
			}
			if ns, ok := stub.lastBody["service_namespace"]; !ok || ns != "" {
				t.Fatalf("expected explicit empty service_namespace, got %v", stub.lastBody)
			}
		})
	}
}
