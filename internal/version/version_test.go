package version

import "testing"

func TestReleaseComparison(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"v1.9.0", "v1.10.0", true},
		{"v2.0.0-rc.1", "v2.0.0", true},
		{"v1.0.0", "v2.0.0-rc.1", false},
		{"v2.0.0", "v2.0.0+build.1", false},
		{"v2.1.0", "v2.0.1", false},
		{Development, "v2.0.0", false},
		{"v1.0", "v2.0.0", false},
		{"v1.0.0", "v02.0.0", false},
	} {
		if got := Newer(tc.current, tc.latest); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v; want %v", tc.current, tc.latest, got, tc.want)
		}
	}
	if ValidBuild("v1.0.0+build.1") || ValidBuild("v1.0.0-rc.01") || !ValidBuild("v1.0.0-rc.1") {
		t.Fatal("invalid build-tag validation")
	}
}
