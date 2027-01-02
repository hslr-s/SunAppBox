// appbox-version resolves and validates the tag for local and release builds.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"sun-appbox/internal/version"
)

func main() {
	if len(os.Args) == 2 {
		tag := os.Args[1]
		if tag != version.Development && !version.ValidBuild(tag) {
			fmt.Fprintln(os.Stderr, "expected a full vMAJOR.MINOR.PATCH build tag")
			os.Exit(2)
		}
		fmt.Println(tag)
		return
	}
	if len(os.Args) != 1 {
		os.Exit(2)
	}
	status, err := exec.Command("git", "status", "--porcelain").Output()
	if err == nil && len(status) == 0 {
		tags, err := exec.Command("git", "tag", "--points-at", "HEAD").Output()
		if err == nil {
			// Ignore tags unrelated to this project's releases.
			var valid []string
			for _, tag := range strings.Fields(string(tags)) {
				if version.ValidBuild(tag) {
					valid = append(valid, tag)
				}
			}
			if len(valid) == 1 {
				fmt.Println(valid[0])
				return
			}
		}
	}
	fmt.Println(version.Development)
}
