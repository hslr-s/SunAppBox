// Package version defines the metadata shared by builds and the official release index.
package version

import (
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	Development = "devel"
	ProjectURL  = "https://github.com/hslr-s/SunAppBox"
	GuideURL    = ProjectURL + "#readme"
	IndexURL    = "https://sunappbox.github.io/store/version.json"
)

// BuildTag is set with -ldflags for tagged builds.
var BuildTag = Development

var fullVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+`)

func Valid(tag string) bool {
	return len(tag) <= 128 && fullVersion.MatchString(tag) && semver.IsValid(tag)
}

// Build tags are also used as Docker image tags, which cannot contain '+'.
func ValidBuild(tag string) bool {
	return Valid(tag) && !strings.Contains(tag, "+")
}

func Current() string {
	if ValidBuild(BuildTag) {
		return BuildTag
	}
	return Development
}

func Stable(tag string) bool {
	return Valid(tag) && semver.Prerelease(tag) == ""
}

func Newer(current, latest string) bool {
	return Valid(current) && Stable(latest) && semver.Compare(current, latest) < 0
}
