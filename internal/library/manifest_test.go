package library

import (
	"strings"
	"testing"
)

func TestNativeManifestValidation(t *testing.T) {
	const good = `{"appJsonVersion":"1.0","version":"1.0.0","author":"tester","appId":"tester.sample","appInfo":{"appName":"Sample"},"entry":"index.html","pages":[{"id":"focus","name":"Focus","uri":"?mode=focus#timer"}]}`
	for name, raw := range map[string]string{
		"valid":              good,
		"unknown permission": strings.Replace(good, `"version":`, `"permissions":[],"version":`, 1),
		"duplicate case":     strings.Replace(good, `"version":`, `"Version":"2.0.0","version":`, 1),
		"foreign ID":         strings.Replace(good, "tester.sample", "someone.sample", 1),
		"invalid version":    strings.Replace(good, "1.0.0", "1.00.0", 1),
		"escaped parent":     strings.Replace(good, "?mode=focus#timer", "%2e%2e/index.html", 1),
		"external page":      strings.Replace(good, "?mode=focus#timer", "https://example.com/", 1),
	} {
		t.Run(name, func(t *testing.T) {
			b := NewBundle(t.TempDir())
			if err := b.AddFile("index.html", strings.NewReader("<p>example</p>")); err != nil {
				t.Fatal(err)
			}
			if err := b.AddFile("app.json", strings.NewReader(raw)); err != nil {
				t.Fatal(err)
			}
			err := b.Finish()
			if name == "valid" {
				if err != nil || b.Manifest == nil || b.Default != "index.html" {
					t.Fatal(err, b.Manifest)
				}
			} else if err == nil {
				t.Fatal("invalid manifest accepted")
			}
		})
	}
}
