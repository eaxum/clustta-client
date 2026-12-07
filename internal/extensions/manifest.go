package extensions

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const (
	ManifestSchemaVersion = 1
	IntegrationAPIVersion = 1
)

var (
	extensionIDPattern      = regexp.MustCompile(`^[a-z0-9]+(?:[.-][a-z0-9]+)*$`)
	extensionVersionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$`)
	extensionMethodPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
)

// Manifest describes one installable Clustta extension.
type Manifest struct {
	SchemaVersion         int                `json:"schemaVersion"`
	ID                    string             `json:"id"`
	Name                  string             `json:"name"`
	Version               string             `json:"version"`
	MinimumClusttaVersion string             `json:"minimumClusttaVersion"`
	Entrypoint            string             `json:"entrypoint"`
	IntegrationAPIVersion int                `json:"integrationApiVersion"`
	Description           string             `json:"description,omitempty"`
	Developer             string             `json:"developer,omitempty"`
	Maintainer            string             `json:"maintainer,omitempty"`
	Icon                  string             `json:"icon,omitempty"`
	Capabilities          []string           `json:"capabilities"`
	NetworkHosts          []string           `json:"networkHosts"`
	Authentication        AuthenticationSpec `json:"authentication"`
	Mapping               *MappingSpec       `json:"mapping"`
}

// MappingSpec declares provider-owned directory presets, placeholders, and mapping UI flags.
type MappingSpec struct {
	DefaultPreset string                   `json:"defaultPreset"`
	DefaultStyle  string                   `json:"defaultStyle,omitempty"`
	Presets       []MappingPresetSpec      `json:"presets"`
	Placeholders  []MappingPlaceholderSpec `json:"placeholders"`
	Capabilities  MappingCapabilitiesSpec  `json:"capabilities"`
}

// MappingPresetSpec declares a named preset of default directory templates.
type MappingPresetSpec struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	Templates []MappingTemplateSpec `json:"templates"`
}

// MappingTemplateSpec declares a single default directory template inside a preset.
type MappingTemplateSpec struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Icon       string `json:"icon,omitempty"`
	EntityType string `json:"entityType"`
	Template   string `json:"template"`
}

// MappingPlaceholderSpec declares a supported template placeholder and sample preview value.
type MappingPlaceholderSpec struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	Icon       string `json:"icon,omitempty"`
	EntityType string `json:"entityType,omitempty"`
	Sample     string `json:"sample"`
}

// MappingCapabilitiesSpec declares which mapping modals and sections are supported.
type MappingCapabilitiesSpec struct {
	DirectoryMapping bool `json:"directoryMapping"`
	TaskOutputs      bool `json:"taskOutputs"`
	StatusMapping    bool `json:"statusMapping"`
	AssetTemplates   bool `json:"assetTemplates"`
}

// AuthenticationSpec declares the core-owned authentication exchange.
type AuthenticationSpec struct {
	Type                string            `json:"type"`
	APIURL              string            `json:"apiUrl,omitempty"`
	Issuer              string            `json:"issuer,omitempty"`
	DevelopmentAPIURL   string            `json:"developmentApiUrl,omitempty"`
	DevelopmentIssuer   string            `json:"developmentIssuer,omitempty"`
	DevelopmentResource string            `json:"developmentResource,omitempty"`
	ClientID            string            `json:"clientId,omitempty"`
	Scopes              []string          `json:"scopes,omitempty"`
	Resource            string            `json:"resource,omitempty"`
	Header              string            `json:"header,omitempty"`
	Scheme              string            `json:"scheme,omitempty"`
	Login               *AuthRequestSpec  `json:"login,omitempty"`
	Validation          *AuthRequestSpec  `json:"validation,omitempty"`
	Response            *AuthResponseSpec `json:"response,omitempty"`
}

// AuthRequestSpec describes an authentication HTTP request without secrets.
type AuthRequestSpec struct {
	Method string            `json:"method"`
	Path   string            `json:"path"`
	Fields map[string]string `json:"fields,omitempty"`
}

// AuthResponseSpec maps provider response fields into a Clustta session.
type AuthResponseSpec struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken,omitempty"`
	UserID       string `json:"userId"`
	UserName     string `json:"userName"`
	UserEmail    string `json:"userEmail"`
}

// ParseManifest decodes and validates an extension manifest.
func ParseManifest(data []byte) (Manifest, error) {
	manifest := Manifest{}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("invalid extension manifest: %w", err)
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// Validate checks the stable package contract before extension code is loaded.
func (m Manifest) Validate() error {
	if m.SchemaVersion != ManifestSchemaVersion {
		return fmt.Errorf("unsupported extension manifest version %d", m.SchemaVersion)
	}
	if !extensionIDPattern.MatchString(m.ID) {
		return errors.New("extension id must contain lowercase letters, numbers, dots, or hyphens")
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("extension name is required")
	}
	if !extensionVersionPattern.MatchString(m.Version) {
		return errors.New("extension version must use semantic versioning")
	}
	if m.IntegrationAPIVersion != IntegrationAPIVersion {
		return fmt.Errorf("unsupported integration API version %d", m.IntegrationAPIVersion)
	}
	if !isSafePackagePath(m.Entrypoint) || !strings.HasSuffix(strings.ToLower(m.Entrypoint), ".js") {
		return errors.New("extension entrypoint must be a package-relative JavaScript file")
	}
	if isPackageIcon(m.Icon) {
		if !isSafePackagePath(m.Icon) {
			return errors.New("extension icon must use a package-relative path")
		}
		extension := strings.ToLower(path.Ext(m.Icon))
		if extension != ".svg" && extension != ".png" && extension != ".webp" {
			return errors.New("extension icon must be an SVG, PNG, or WebP file")
		}
	}
	if len(m.Capabilities) == 0 {
		return errors.New("extension must declare at least one capability")
	}
	seenCapabilities := make(map[string]struct{}, len(m.Capabilities))
	for _, capability := range m.Capabilities {
		if !extensionIDPattern.MatchString(capability) {
			return fmt.Errorf("invalid extension capability %q", capability)
		}
		if _, exists := seenCapabilities[capability]; exists {
			return fmt.Errorf("duplicate extension capability %q", capability)
		}
		seenCapabilities[capability] = struct{}{}
	}
	for _, host := range m.NetworkHosts {
		if host == "$apiUrl" {
			continue
		}
		parsed, err := url.Parse(host)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.Path != "" {
			return fmt.Errorf("invalid extension network host %q", host)
		}
	}
	if err := m.Authentication.validate(); err != nil {
		return err
	}
	if m.Mapping == nil {
		return errors.New("extension mapping configuration is required")
	}
	return m.Mapping.validate()
}

func (m MappingSpec) validate() error {
	if strings.TrimSpace(m.DefaultPreset) == "" {
		return errors.New("mapping defaultPreset is required")
	}
	if m.DefaultStyle != "" && !isValidMappingStyle(m.DefaultStyle) {
		return fmt.Errorf("unsupported mapping defaultStyle %q", m.DefaultStyle)
	}
	if len(m.Presets) == 0 {
		return errors.New("mapping must declare at least one preset")
	}
	seenPresets := make(map[string]struct{}, len(m.Presets))
	for _, preset := range m.Presets {
		if err := preset.validate(); err != nil {
			return err
		}
		if _, exists := seenPresets[preset.ID]; exists {
			return fmt.Errorf("duplicate mapping preset %q", preset.ID)
		}
		seenPresets[preset.ID] = struct{}{}
	}
	if _, exists := seenPresets[m.DefaultPreset]; !exists {
		return fmt.Errorf("mapping defaultPreset %q does not match any declared preset", m.DefaultPreset)
	}
	if len(m.Placeholders) == 0 {
		return errors.New("mapping must declare at least one placeholder")
	}
	seenPlaceholders := make(map[string]struct{}, len(m.Placeholders))
	for _, placeholder := range m.Placeholders {
		if err := placeholder.validate(); err != nil {
			return err
		}
		if _, exists := seenPlaceholders[placeholder.Key]; exists {
			return fmt.Errorf("duplicate mapping placeholder %q", placeholder.Key)
		}
		seenPlaceholders[placeholder.Key] = struct{}{}
	}
	return nil
}

func (p MappingPresetSpec) validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("mapping preset id is required")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("mapping preset %q name is required", p.ID)
	}
	if len(p.Templates) == 0 {
		return fmt.Errorf("mapping preset %q must declare at least one template", p.ID)
	}
	seenTemplates := make(map[string]struct{}, len(p.Templates))
	for _, tmpl := range p.Templates {
		if strings.TrimSpace(tmpl.ID) == "" {
			return fmt.Errorf("mapping preset %q template id is required", p.ID)
		}
		if _, exists := seenTemplates[tmpl.ID]; exists {
			return fmt.Errorf("duplicate template id %q in mapping preset %q", tmpl.ID, p.ID)
		}
		seenTemplates[tmpl.ID] = struct{}{}
		if strings.TrimSpace(tmpl.Name) == "" || strings.TrimSpace(tmpl.EntityType) == "" || strings.TrimSpace(tmpl.Template) == "" {
			return fmt.Errorf("mapping template %q in preset %q requires name, entityType, and template", tmpl.ID, p.ID)
		}
	}
	return nil
}

func (p MappingPlaceholderSpec) validate() error {
	if len(p.Key) <= 2 || !strings.HasPrefix(p.Key, "<") || !strings.HasSuffix(p.Key, ">") {
		return fmt.Errorf("invalid mapping placeholder key %q", p.Key)
	}
	if strings.TrimSpace(p.Label) == "" || strings.TrimSpace(p.Sample) == "" {
		return fmt.Errorf("mapping placeholder %q requires label and sample", p.Key)
	}
	return nil
}

func isValidMappingStyle(style string) bool {
	switch style {
	case "lowercase", "uppercase", "capitalize", "kebab-case":
		return true
	default:
		return false
	}
}

func isPackageIcon(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && (strings.Contains(trimmed, "/") || path.Ext(trimmed) != "")
}

func (a AuthenticationSpec) validate() error {
	switch a.Type {
	case "password":
		if a.Login == nil || a.Response == nil {
			return errors.New("password authentication requires login and response mappings")
		}
	case "token":
	case "oidc":
		if strings.TrimSpace(a.Issuer) == "" || strings.TrimSpace(a.ClientID) == "" {
			return errors.New("OIDC authentication requires issuer and clientId")
		}
		issuer, err := url.Parse(a.Issuer)
		if err != nil || issuer.Scheme != "https" || issuer.Host == "" {
			return errors.New("OIDC issuer must be an HTTPS URL")
		}
		if !containsString(a.Scopes, "openid") {
			return errors.New("OIDC scopes must include openid")
		}
		if (a.DevelopmentAPIURL == "") != (a.DevelopmentIssuer == "") {
			return errors.New("OIDC development environment requires both developmentApiUrl and developmentIssuer")
		}
		if a.DevelopmentResource != "" && a.DevelopmentIssuer == "" {
			return errors.New("OIDC development resource requires a development environment")
		}
		if a.DevelopmentIssuer != "" {
			developmentIssuer, err := url.Parse(a.DevelopmentIssuer)
			if err != nil || developmentIssuer.Scheme != "https" || developmentIssuer.Host == "" {
				return errors.New("OIDC development issuer must be an HTTPS URL")
			}
			developmentAPIURL, err := url.Parse(a.DevelopmentAPIURL)
			if err != nil || developmentAPIURL.Scheme != "https" || developmentAPIURL.Host == "" {
				return errors.New("OIDC development API URL must be an HTTPS URL")
			}
			if a.DevelopmentResource != "" {
				developmentResource, err := url.Parse(a.DevelopmentResource)
				if err != nil || developmentResource.Scheme != "https" || developmentResource.Host == "" {
					return errors.New("OIDC development resource must be an HTTPS URL")
				}
			}
		}
	case "oauth2":
	case "none":
	default:
		return fmt.Errorf("unsupported authentication type %q", a.Type)
	}
	if a.Login != nil && !isSafeAPIPath(a.Login.Path) {
		return errors.New("authentication login path must be an absolute API path")
	}
	if a.Validation != nil && !isSafeAPIPath(a.Validation.Path) {
		return errors.New("authentication validation path must be an absolute API path")
	}
	return nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func isSafePackagePath(value string) bool {
	cleaned := strings.ReplaceAll(strings.TrimSpace(value), "\\", "/")
	return cleaned != "" && !strings.HasPrefix(cleaned, "/") && !strings.Contains(cleaned, "../") && cleaned != ".."
}

func isSafeAPIPath(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//")
}
