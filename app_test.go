package main

import (
	"encoding/json"
	"os"
	"testing"
)

// A new bundle ID would make macOS treat existing installs as another app;
// a lower deployment target would advertise systems the VT plugin cannot run on.
func TestMacBundleIdentity(t *testing.T) {
	b, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var app struct {
		Identifier string
		MacOS      struct {
			MinimumSystemVersion string
			InfoPlist            struct{ NSLocalNetworkUsageDescription string }
		}
	}
	if err := json.Unmarshal(b, &app); err != nil {
		t.Fatal(err)
	}
	if app.Identifier != "dev.cyros.shell" || app.MacOS.MinimumSystemVersion != "13.0" || app.MacOS.InfoPlist.NSLocalNetworkUsageDescription == "" {
		t.Fatalf("unexpected macOS bundle metadata: %+v", app)
	}
}
