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

func TestManifestProtocolVersion(t *testing.T) {
	const good = `{"appJsonVersion":"1.0","version":"99.0.0","author":"tester","appId":"tester.sample","appInfo":{"appName":"Sample"},"entry":"index.html"}`
	for _, tc := range []struct {
		name, raw, code string
		warn            bool
	}{
		{"high application version", good, "", false},
		{"future fields", `{"appJsonVersion":"2.0","futureField":{"yes":true}}`, UnsupportedManifestVersion, false},
		{"multi-digit major", `{"appJsonVersion":"10.0"}`, UnsupportedManifestVersion, false},
		{"major beyond integer range", `{"appJsonVersion":"99999999999999999999999999999.0"}`, UnsupportedManifestVersion, false},
		{"duplicate version", `{"appJsonVersion":"2.0","AppJsonVersion":"1.0"}`, "invalidManifest", false},
		{"nested duplicate", `{"appJsonVersion":"2.0","future":{"k":1,"k":2}}`, "invalidManifest", false},
		{"invalid JSON", `{"appJsonVersion":"2.0","future":}`, "invalidManifest", false},
		{"trailing JSON", `{"appJsonVersion":"2.0"}{}`, "invalidManifest", false},
		{"numeric version", `{"appJsonVersion":2.0}`, "invalidManifest", false},
		{"invalid protocol", `{"appJsonVersion":"2.bad"}`, "invalidManifest", false},
		{"new minor", strings.Replace(good, `"1.0"`, `"1.1","extended":{"x":true}`, 1), "", true},
		{"double-digit minor", strings.Replace(good, `"1.0"`, `"1.10"`, 1), "", true},
		{"invalid known type", strings.Replace(strings.Replace(good, `"1.0"`, `"1.2"`, 1), `"tester"`, `17`, 1), "invalidManifest", false},
		{"invalid entry path", strings.Replace(strings.Replace(good, `"1.0"`, `"1.2"`, 1), `"entry":"index.html"`, `"entry":"../index.html"`, 1), "invalidManifest", false},
		{"old major", strings.Replace(good, `"1.0"`, `"0.9"`, 1), "invalidManifest", false},
		{"strict 1.0", strings.Replace(good, `"1.0"`, `"1.0","unknown":true`, 1), "invalidManifest", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBundle(t.TempDir())
			if err := b.AddFile("index.html", strings.NewReader("<p>fixture</p>")); err != nil {
				t.Fatal(err)
			}
			if err := b.AddFile("app.json", strings.NewReader(tc.raw)); err != nil {
				t.Fatal(err)
			}
			err := b.Finish()
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				if got := len(b.ManifestWarnings()) == 1; got != tc.warn {
					t.Fatal("unexpected compatibility warning", b.ManifestWarnings())
				}
				return
			}
			if detail, ok := err.(*ImportError); !ok || detail.Code != tc.code {
				t.Fatalf("got %v, want %s", err, tc.code)
			}
		})
	}
}
