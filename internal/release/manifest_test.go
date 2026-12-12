package release

import (
	"strings"
	"testing"
)

func TestManifestValidation(t *testing.T) {
	manifest := validManifest()
	if err := manifest.Validate(); err != nil {
		t.Fatalf("validate manifest: %v", err)
	}
}

func TestManifestRejectsHeadCompareRange(t *testing.T) {
	manifest := validManifest()
	manifest.CompareRange = "v0.4.42...HEAD"
	if err := manifest.Validate(); err == nil {
		t.Fatal("expected HEAD compare range to be rejected")
	}
}

func TestManifestRequiresPrereleaseForBeta(t *testing.T) {
	manifest := validManifest()
	manifest.Channel = ChannelBeta
	if err := manifest.Validate(); err == nil {
		t.Fatal("expected stable version on beta channel to be rejected")
	}
}

func TestRenderReleaseCopyIncludesSocialSections(t *testing.T) {
	output := validManifest().RenderReleaseCopy()
	for _, heading := range []string{"## Website", "## Discord", "## X"} {
		if !strings.Contains(output, heading) {
			t.Fatalf("expected output to contain %s", heading)
		}
	}
}

func TestRenderAnnouncementJSON(t *testing.T) {
	output, err := validManifest().RenderAnnouncementJSON()
	if err != nil {
		t.Fatalf("render announcement JSON: %v", err)
	}
	for _, field := range []string{`"canny"`, `"social"`, `"discord"`} {
		if !strings.Contains(output, field) {
			t.Fatalf("expected output to contain %s", field)
		}
	}
}

func validManifest() Manifest {
	return Manifest{
		Version:      "0.4.43",
		Channel:      ChannelStable,
		ReleaseDate:  "2026-12-01",
		PreviousTag:  "v0.4.42",
		Tag:          "v0.4.43",
		CompareRange: "v0.4.42...v0.4.43",
		Headline:     "Release headline",
		GitHub:       GitHubCopy{Title: "Clustta 0.4.43", Body: "Release body"},
		Canny:        CannyCopy{Title: "Canny title", Types: []string{"new"}, Body: "Canny body"},
		Apple:        StoreCopy{Body: "Apple notes"},
		Microsoft:    StoreCopy{Body: "Microsoft notes"},
		ShortSummary: "Summary",
		Flathub:      FlathubCopy{Title: "Clustta 0.4.43", Body: "Flathub notes"},
		Website: WebsiteCopy{
			ChangelogURL: "https://example.com/changelog",
			Features:     []WebsiteFeature{{Title: "Feature", Description: "Description"}},
		},
		Social: SocialCopy{Discord: "Discord post", X: "X post"},
		Artifacts: Artifacts{
			Windows:     "clustta-0.4.43-windows-amd64.exe",
			MacOS:       "clustta-0.4.43-mackintosh.pkg",
			LinuxBinary: "clustta-0.4.43-linux-amd64",
			LinuxDeb:    "clustta-0.4.43-linux-amd64.deb",
			LinuxRPM:    "clustta-0.4.43-linux-amd64.rpm",
		},
	}
}
