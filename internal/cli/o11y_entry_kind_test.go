package cli

import (
	"io"
	"testing"

	flashduty "github.com/flashcatcloud/go-flashduty"
)

func TestServiceEntryKindBinding(t *testing.T) {
	var rule flashduty.O11yAlertRuleCreateRequest
	if err := genBindBody(io.Discard, map[string]any{
		"type": "service", "name": "Example", "folder_id": 1,
		"service": map[string]any{
			"service_name": "example-service", "operation_kind": "server", "measure": "error_rate",
			"window": 300, "op": ">", "levels": []any{map[string]any{"severity": "critical", "threshold": 1}},
		},
	}, &rule); err != nil {
		t.Fatal(err)
	}
	if s := rule.Service; s.OperationKind == nil || *s.OperationKind != "server" || s.Operation != nil {
		t.Fatalf("unexpected service filter: %+v", s)
	}

	var slo flashduty.O11ySLOUpdateRequest
	service := map[string]any{"operation_kind": "consumer", "operation": "process"}
	if err := genBindBody(io.Discard, map[string]any{
		"id": "example-id", "folder_id": 1, "version": 1, "target": 99.9, "name": "Example",
		"sli": map[string]any{"occurrences": map[string]any{"data_source": "service", "service": service}},
	}, &slo); err != nil {
		t.Fatal(err)
	}
	if s := slo.Sli.Occurrences.Service; s.OperationKind == nil || *s.OperationKind != "consumer" || s.Operation == nil || *s.Operation != "process" {
		t.Fatalf("unexpected SLO filter: %+v", s)
	}
}
