package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// releaseStampFlag marks a binary as an official release. fab-go and fab-kit
// record usage only when they carry it.
const releaseStampFlag = "-X main.telemetryRelease=true"

// A local build carries the same x.y.z version as a release, so the release
// stamp is the only thing that keeps a contributor's build from recording
// usage. It is set in exactly one place, the release workflow's build step.
// The justfile only passes it through, and the demo rig and CI never name it.
func TestOnlyTheReleaseWorkflowSetsTheReleaseStamp(t *testing.T) {
	root := filepath.Dir(findRepoFile(t, "justfile"))
	workflow := filepath.Join(".github", "workflows", "release.yml")

	body, err := os.ReadFile(filepath.Join(root, workflow))
	if err != nil {
		t.Fatal(err)
	}
	if want := "run: just build-all '" + releaseStampFlag + "'"; !strings.Contains(string(body), want) {
		t.Errorf("%s does not build with %q", workflow, want)
	}

	checked := 0
	check := func(rel string) {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		checked++
		if rel != workflow && strings.Contains(string(body), "telemetryRelease") {
			t.Errorf("%s names the release stamp: only %s may set it", rel, workflow)
		}
	}
	check("justfile")
	for _, dir := range []string{"scripts", ".github"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			check(rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked < 5 {
		t.Errorf("only %d build files checked", checked)
	}
}
