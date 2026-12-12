package release

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	ChannelStable = "stable"
	ChannelBeta   = "beta"
	maxXPostRunes = 280
)

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

type Manifest struct {
	Version      string      `yaml:"version"`
	Channel      string      `yaml:"channel"`
	ReleaseDate  string      `yaml:"release_date"`
	PreviousTag  string      `yaml:"previous_tag"`
	Tag          string      `yaml:"tag"`
	CompareRange string      `yaml:"compare_range"`
	Headline     string      `yaml:"headline"`
	GitHub       GitHubCopy  `yaml:"github"`
	Canny        CannyCopy   `yaml:"canny"`
	Apple        StoreCopy   `yaml:"apple"`
	Microsoft    StoreCopy   `yaml:"microsoft"`
	ShortSummary string      `yaml:"short_summary"`
	Flathub      FlathubCopy `yaml:"flathub"`
	Website      WebsiteCopy `yaml:"website"`
	Social       SocialCopy  `yaml:"social"`
	Artifacts    Artifacts   `yaml:"artifacts"`
}

type GitHubCopy struct {
	Title string `yaml:"title"`
	Body  string `yaml:"body"`
}

type CannyCopy struct {
	Title string   `yaml:"title" json:"title"`
	Types []string `yaml:"types" json:"types"`
	Body  string   `yaml:"body" json:"body"`
}

type StoreCopy struct {
	Body string `yaml:"body"`
}

type FlathubCopy struct {
	Title string `yaml:"title"`
	Body  string `yaml:"body"`
}

type WebsiteCopy struct {
	ChangelogURL string           `yaml:"changelog_url"`
	Features     []WebsiteFeature `yaml:"features"`
}

type WebsiteFeature struct {
	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description" json:"description"`
	Icon        string `yaml:"icon" json:"icon"`
}

type SocialCopy struct {
	Discord string `yaml:"discord" json:"discord"`
	X       string `yaml:"x" json:"x"`
}

type Artifacts struct {
	Windows     string `yaml:"windows"`
	MacOS       string `yaml:"macos"`
	LinuxBinary string `yaml:"linux_binary"`
	LinuxDeb    string `yaml:"linux_deb"`
	LinuxRPM    string `yaml:"linux_rpm"`
}

func Load(path string) (Manifest, error) {
	input, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read release manifest: %w", err)
	}

	var manifest Manifest
	if err := yaml.Unmarshal(input, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parse release manifest: %w", err)
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func (manifest Manifest) Validate() error {
	var problems []string
	required := map[string]string{
		"version":                manifest.Version,
		"release_date":           manifest.ReleaseDate,
		"previous_tag":           manifest.PreviousTag,
		"tag":                    manifest.Tag,
		"compare_range":          manifest.CompareRange,
		"headline":               manifest.Headline,
		"github.title":           manifest.GitHub.Title,
		"github.body":            manifest.GitHub.Body,
		"canny.title":            manifest.Canny.Title,
		"canny.body":             manifest.Canny.Body,
		"apple.body":             manifest.Apple.Body,
		"microsoft.body":         manifest.Microsoft.Body,
		"short_summary":          manifest.ShortSummary,
		"flathub.title":          manifest.Flathub.Title,
		"flathub.body":           manifest.Flathub.Body,
		"website.changelog_url":  manifest.Website.ChangelogURL,
		"social.discord":         manifest.Social.Discord,
		"social.x":               manifest.Social.X,
		"artifacts.windows":      manifest.Artifacts.Windows,
		"artifacts.macos":        manifest.Artifacts.MacOS,
		"artifacts.linux_binary": manifest.Artifacts.LinuxBinary,
		"artifacts.linux_deb":    manifest.Artifacts.LinuxDeb,
		"artifacts.linux_rpm":    manifest.Artifacts.LinuxRPM,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			problems = append(problems, name+" is required")
		}
	}

	if !versionPattern.MatchString(manifest.Version) {
		problems = append(problems, "version must use semantic version syntax")
	}
	if manifest.Tag != "v"+manifest.Version {
		problems = append(problems, "tag must equal v"+manifest.Version)
	}
	if manifest.Channel != ChannelStable && manifest.Channel != ChannelBeta {
		problems = append(problems, "channel must be stable or beta")
	}
	isPrerelease := strings.Contains(manifest.Version, "-")
	if manifest.Channel == ChannelStable && isPrerelease {
		problems = append(problems, "stable releases cannot use a prerelease version")
	}
	if manifest.Channel == ChannelBeta && !isPrerelease {
		problems = append(problems, "beta releases require a prerelease version")
	}
	if _, err := time.Parse("2006-01-02", manifest.ReleaseDate); err != nil {
		problems = append(problems, "release_date must use YYYY-MM-DD")
	}
	expectedRange := manifest.PreviousTag + "..." + manifest.Tag
	if manifest.CompareRange != expectedRange {
		problems = append(problems, "compare_range must equal "+expectedRange)
	}
	if strings.Contains(strings.ToUpper(manifest.CompareRange), "HEAD") {
		problems = append(problems, "compare_range must not contain HEAD")
	}
	if len(manifest.Canny.Types) == 0 {
		problems = append(problems, "canny.types requires at least one type")
	}
	for _, entryType := range manifest.Canny.Types {
		if entryType != "new" && entryType != "improved" && entryType != "fixed" {
			problems = append(problems, "unsupported Canny type: "+entryType)
		}
	}
	if len(manifest.Website.Features) == 0 {
		problems = append(problems, "website.features requires at least one feature")
	}
	for index, feature := range manifest.Website.Features {
		if strings.TrimSpace(feature.Title) == "" || strings.TrimSpace(feature.Description) == "" {
			problems = append(problems, fmt.Sprintf("website.features[%d] requires title and description", index))
		}
	}
	if len([]rune(manifest.Social.X)) > maxXPostRunes {
		problems = append(problems, fmt.Sprintf("social.x exceeds %d characters", maxXPostRunes))
	}
	for name, artifact := range map[string]string{
		"windows":      manifest.Artifacts.Windows,
		"macos":        manifest.Artifacts.MacOS,
		"linux_binary": manifest.Artifacts.LinuxBinary,
		"linux_deb":    manifest.Artifacts.LinuxDeb,
		"linux_rpm":    manifest.Artifacts.LinuxRPM,
	} {
		if artifact != "" && !strings.Contains(artifact, manifest.Version) {
			problems = append(problems, "artifact "+name+" must contain the release version")
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("invalid release manifest:\n- %s", strings.Join(problems, "\n- "))
	}
	return nil
}

func (manifest Manifest) RenderGitHubNotes() string {
	return strings.TrimSpace(manifest.GitHub.Body) + "\n\n**Full Changelog**: `" + manifest.CompareRange + "`\n"
}

func (manifest Manifest) RenderAnnouncementJSON() (string, error) {
	payload := struct {
		Canny  CannyCopy  `json:"canny"`
		Social SocialCopy `json:"social"`
	}{
		Canny:  manifest.Canny,
		Social: manifest.Social,
	}
	content, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("render announcement JSON: %w", err)
	}
	return string(content) + "\n", nil
}

func (manifest Manifest) RenderReleaseCopy() string {
	sections := []string{
		"# Clustta " + manifest.Version + " Release Copy",
		fmt.Sprintf("## Release Inputs\n\n- Version: `%s`\n- Previous tag: `%s`\n- New version/tag: `%s`\n- Compare range: `%s`\n- Release headline: `%s`\n- Channel: `%s`\n- Canny types: `%s`", manifest.Version, manifest.PreviousTag, manifest.Tag, manifest.CompareRange, manifest.Headline, manifest.Channel, strings.Join(manifest.Canny.Types, ", ")),
		"## GitHub Release\n\n### " + manifest.GitHub.Title + "\n\n" + manifest.RenderGitHubNotes(),
		"## Canny Changelog\n\n### Title\n\n" + manifest.Canny.Title + "\n\n### Types\n\n`" + strings.Join(manifest.Canny.Types, ", ") + "`\n\n### Body\n\n" + strings.TrimSpace(manifest.Canny.Body),
		"## Apple App Store\n\n### What's New in This Version\n\n" + strings.TrimSpace(manifest.Apple.Body),
		"## Microsoft Store\n\n### Release Notes\n\n" + strings.TrimSpace(manifest.Microsoft.Body),
		"## Short Store Summary\n\n" + strings.TrimSpace(manifest.ShortSummary),
		"## Flathub Release\n\n### " + manifest.Flathub.Title + "\n\n" + strings.TrimSpace(manifest.Flathub.Body),
		"## Website\n\n" + renderWebsite(manifest.Website),
		"## Discord\n\n" + strings.TrimSpace(manifest.Social.Discord),
		"## X\n\n" + strings.TrimSpace(manifest.Social.X),
	}
	return strings.Join(sections, "\n\n") + "\n"
}

func renderWebsite(website WebsiteCopy) string {
	var builder strings.Builder
	builder.WriteString("- Changelog URL: `" + website.ChangelogURL + "`\n")
	for _, feature := range website.Features {
		builder.WriteString("- **" + feature.Title + "** - " + feature.Description)
		if feature.Icon != "" {
			builder.WriteString(" (`" + feature.Icon + "`)")
		}
		builder.WriteString("\n")
	}
	return strings.TrimSpace(builder.String())
}
