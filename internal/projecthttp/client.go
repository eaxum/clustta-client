// Package projecthttp applies the negotiated API version to project requests.
package projecthttp

import (
	"bytes"
	"clustta/internal/compatibility"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

var (
	negotiatedAPIs         sync.Map
	negotiatedCapabilities sync.Map
)

// Client sends project requests using a versioned API contract.
type Client struct {
	client *http.Client
}

func New(client *http.Client) *Client {
	if client == nil {
		client = http.DefaultClient
	}
	return &Client{client: client}
}

// Do sends a request through the current API unless the caller selected another version.
func (c *Client) Do(request *http.Request) (*http.Response, error) {
	if request == nil {
		return nil, fmt.Errorf("request is required")
	}
	explicitVersion := request.Header.Get(compatibility.APIVersionHeader) != ""
	if !explicitVersion {
		request.Header.Set(compatibility.APIVersionHeader, apiVersionForURL(request.URL))
	}
	response, err := c.client.Do(request)
	if err != nil || explicitVersion || response.StatusCode != http.StatusUpgradeRequired {
		return response, err
	}
	return c.retryWithSupportedAPI(request, response)
}

func (c *Client) retryWithSupportedAPI(request *http.Request, response *http.Response) (*http.Response, error) {
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return response, nil
	}
	response.Body.Close()
	response.Body = io.NopCloser(bytes.NewReader(body))

	var unsupported compatibility.UnsupportedAPIError
	if json.Unmarshal(body, &unsupported) != nil || len(unsupported.SupportedVersions) == 0 {
		return response, nil
	}
	api := compatibility.SelectHighestMutual(compatibility.APIInfo{
		SupportedVersions: unsupported.SupportedVersions,
	})
	if !containsVersion(unsupported.SupportedVersions, api.Version) ||
		api.Version == request.Header.Get(compatibility.APIVersionHeader) {
		return response, nil
	}

	retry := request.Clone(request.Context())
	if request.Body != nil {
		if request.GetBody == nil {
			return response, nil
		}
		retry.Body, err = request.GetBody()
		if err != nil {
			return response, nil
		}
	}
	retry.Header.Set(compatibility.APIVersionHeader, api.Version)
	storeAPI(request.URL, api.Version)
	return c.client.Do(retry)
}

func containsVersion(versions []string, expected string) bool {
	for _, version := range versions {
		if version == expected {
			return true
		}
	}
	return false
}

// RegisterAPI stores the negotiated API and capabilities for a Studio origin.
func RegisterAPI(studioURL string, info compatibility.APIInfo) {
	parsed, err := url.Parse(studioURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return
	}
	api := compatibility.SelectHighestMutual(info)
	if len(info.SupportedVersions) > 0 {
		storeAPI(parsed, api.Version)
	}
	caps := make(map[string]bool, len(api.Capabilities))
	for _, c := range api.Capabilities {
		caps[c] = true
	}
	negotiatedCapabilities.Store(parsed.Scheme+"://"+parsed.Host, caps)
}

// HasCapability reports whether the negotiated API for studioURL advertised cap.
// Unknown origins use legacy sync until discovery reports their capabilities.
func HasCapability(studioURL, cap string) bool {
	parsed, err := url.Parse(studioURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	raw, ok := negotiatedCapabilities.Load(parsed.Scheme + "://" + parsed.Host)
	if !ok {
		return false
	}
	caps, _ := raw.(map[string]bool)
	return caps[cap]
}

// SupportsReplicaSync reports whether studioURL advertises the RFC 054 replica sync capability.
func SupportsReplicaSync(studioURL string) bool {
	return HasCapability(studioURL, compatibility.ReplicaSyncCapability)
}

// VersionForURL returns the negotiated API version for a Studio URL.
func VersionForURL(studioURL string) string {
	parsed, err := url.Parse(studioURL)
	if err != nil {
		return compatibility.CurrentAPIVersion
	}
	return apiVersionForURL(parsed)
}

func apiVersionForURL(requestURL *url.URL) string {
	if requestURL != nil {
		origin := requestURL.Scheme + "://" + requestURL.Host
		if version, ok := negotiatedAPIs.Load(strings.TrimSuffix(origin, "/")); ok {
			return version.(string)
		}
	}
	return compatibility.CurrentAPIVersion
}

func storeAPI(requestURL *url.URL, version string) {
	if requestURL == nil || requestURL.Scheme == "" || requestURL.Host == "" {
		return
	}
	negotiatedAPIs.Store(requestURL.Scheme+"://"+requestURL.Host, version)
}
