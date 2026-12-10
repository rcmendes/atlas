package scripts_test

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The release workflow publishes the tarballs built by scripts/build-release.sh
// from tagged builds, so `go install` pins and the install script stay honest.
func TestReleaseWorkflowPublishesTaggedBuilds(t *testing.T) {
	raw, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		On struct {
			Push struct {
				Tags []string
			} `yaml:"push"`
		} `yaml:"on"`
		Permissions map[string]string `yaml:"permissions"`
	}
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tag := range wf.On.Push.Tags {
		if strings.Contains(tag, "v*") {
			found = true
		}
	}
	if !found {
		t.Error("release workflow must trigger on v* tags")
	}
	if wf.Permissions["contents"] != "write" {
		t.Error("release workflow needs contents: write to publish releases")
	}
	text := string(raw)
	for _, want := range []string{"build-release.sh", "GITHUB_REF_NAME", "checksums.txt", "gh release create"} {
		if !strings.Contains(text, want) {
			t.Errorf("release workflow missing %q", want)
		}
	}
}
