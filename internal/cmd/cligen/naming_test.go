package main

import "testing"

func TestDashboardTagsGenerateDistinctServices(t *testing.T) {
	if got := serviceName("Monitors/Dashboards"); got != "Dashboards" {
		t.Fatalf("Monitors service = %s", got)
	}
	if got := serviceName("RUM/Dashboards"); got != "RumDashboards" {
		t.Fatalf("RUM service = %s", got)
	}
}

// TestEveryOperationResolvesToSDKMethod checks that each operation the
// generator collects names a method the compiled SDK has. emitService skips an
// unresolved one with only a warning, so a naming drift between the CLI and
// the SDK would otherwise drop commands silently.
func TestEveryOperationResolvesToSDKMethod(t *testing.T) {
	services, sdk := loadRealServices(t)
	n := 0
	for _, s := range services {
		for _, o := range s.Ops {
			n++
			if _, ok := sdk[s.Name][o.Method]; !ok {
				t.Errorf("%s (%s %s): %s.%s is not an SDK method", o.OpID, o.HTTP, o.Path, s.Name, o.Method)
			}
		}
	}
	if n == 0 {
		t.Fatal("no operations collected")
	}
}
