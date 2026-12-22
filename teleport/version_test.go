package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestReleaseLine(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	image := regexp.MustCompile(`teleport-distroless:([0-9]+\.[0-9]+\.[0-9]+)@sha256:[a-f0-9]{64}`).FindStringSubmatch(read("Dockerfile"))
	if image == nil {
		t.Fatal("missing pinned Teleport image")
	}
	manifest := read("config.yaml")
	if !regexp.MustCompile(`(?m)^version: "` + regexp.QuoteMeta(image[1]) + `\.[0-9]+"$`).MatchString(manifest) {
		t.Fatal("app version must append a revision to the agent version")
	}
	var cfg struct {
		CustomManagers []struct {
			MatchStrings              []string
			AutoReplaceStringTemplate string
		}
		PackageRules []struct{ AllowedVersions string }
	}
	if err := json.Unmarshal([]byte(read("../renovate.json")), &cfg); err != nil {
		t.Fatal(err)
	}
	major, _, _ := strings.Cut(image[1], ".")
	if cfg.PackageRules[0].AllowedVersions != major+".x" {
		t.Fatal("Renovate must allow updates within the bundled Teleport major version")
	}
	manager := cfg.CustomManagers[0]
	match := regexp.MustCompile(manager.MatchStrings[0])
	sample := `version: "` + image[1] + `.12"`
	minorUpdate := major + ".99.0"
	next := strings.ReplaceAll(manager.AutoReplaceStringTemplate, "{{{newValue}}}", minorUpdate)
	if match.FindString(sample) != sample || match.FindStringSubmatch(sample)[1] != image[1] || match.ReplaceAllString(sample, next) != `version: "`+minorUpdate+`.0"` {
		t.Fatal("Renovate must reset the app revision on upstream changes")
	}
}
