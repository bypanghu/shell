package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestScreenshotOutputPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	defaults := ScreenshotOutput{ScalePercent: 100, CornerRadius: 0}
	if got, err := Load(path); err != nil || got.ScreenshotOutput != defaults {
		t.Fatalf("missing settings file: output = %+v, %v; want %+v", got.ScreenshotOutput, err, defaults)
	}
	for _, tc := range []struct {
		name, outputJSON string
		want             ScreenshotOutput
	}{
		{"old settings", "", defaults},
		{"partially populated", `,"screenshot_output":{"corner_radius":24}`, ScreenshotOutput{ScalePercent: 100, CornerRadius: 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeScreenshotSettings(t, path, tc.outputJSON)
			if got, err := Load(path); err != nil || got.ScreenshotOutput != tc.want {
				t.Fatalf("output = %+v, %v; want %+v", got.ScreenshotOutput, err, tc.want)
			}
		})
	}

	s := Defaults()
	for _, output := range []ScreenshotOutput{
		{ScalePercent: 65, CornerRadius: 18},
		{ScalePercent: MinScreenshotScalePercent, CornerRadius: MaxScreenshotCornerRadius},
		defaults,
	} {
		s.ScreenshotOutput = output
		if err := Save(path, s); err != nil {
			t.Fatalf("save %+v: %v", output, err)
		}
		if got, err := Load(path); err != nil || got.ScreenshotOutput != output {
			t.Fatalf("reloaded output = %+v, %v; want %+v", got.ScreenshotOutput, err, output)
		}
	}
	for _, output := range []ScreenshotOutput{
		{ScalePercent: 0}, {ScalePercent: MinScreenshotScalePercent - 1}, {ScalePercent: MaxScreenshotScalePercent + 1},
		{ScalePercent: 100, CornerRadius: -1}, {ScalePercent: 100, CornerRadius: MaxScreenshotCornerRadius + 1},
	} {
		s.ScreenshotOutput = output
		if err := Save(path, s); err == nil {
			t.Fatalf("saved invalid value %+v", output)
		}
	}
	if got, err := Load(path); err != nil || got.ScreenshotOutput != defaults {
		t.Fatalf("invalid save replaced previous value: %+v, %v", got.ScreenshotOutput, err)
	}
	writeScreenshotSettings(t, path, fmt.Sprintf(`,"screenshot_output":{"scale_percent":%d}`, MaxScreenshotScalePercent+1))
	if _, err := Load(path); err == nil {
		t.Fatal("loaded invalid output scale")
	}
}

func writeScreenshotSettings(t *testing.T, path, fields string) {
	t.Helper()
	data := `{"version":1,"font":"Menlo","size":14,"profiles":[]` + fields + `}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
