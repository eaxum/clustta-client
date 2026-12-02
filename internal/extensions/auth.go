package extensions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const authRequestTimeout = 30 * time.Second

// AuthSession is the provider-neutral result of a core-owned authentication flow.
type AuthSession struct {
	Success      bool
	UserID       string
	UserName     string
	UserEmail    string
	AccessToken  string
	RefreshToken string
	ExpiresAt    int64
	Error        string
}

// Authenticate performs a manifest-declared exchange without exposing credentials to JavaScript.
func Authenticate(manifest Manifest, credentials map[string]string) (AuthSession, error) {
	apiURL, err := validateAPIURL(credentials["api_url"])
	if err != nil {
		return AuthSession{Error: err.Error()}, err
	}
	switch manifest.Authentication.Type {
	case "password":
		return authenticatePassword(manifest.Authentication, apiURL, credentials)
	case "token":
		token := strings.TrimSpace(credentials["api_key"])
		if token == "" {
			return AuthSession{Error: "API key is required"}, errors.New("API key is required")
		}
		valid, validationErr := ValidateToken(manifest, token, apiURL)
		if validationErr != nil {
			return AuthSession{Error: validationErr.Error()}, validationErr
		}
		if !valid {
			return AuthSession{Error: "API key is invalid"}, errors.New("API key is invalid")
		}
		return AuthSession{Success: true, AccessToken: token}, nil
	default:
		return AuthSession{Error: "authentication method is not implemented"}, errors.New("authentication method is not implemented")
	}
}

// ValidateToken validates a stored token through the manifest-declared endpoint.
func ValidateToken(manifest Manifest, token, apiURL string) (bool, error) {
	if manifest.Authentication.Validation == nil {
		return false, errors.New("extension does not declare token validation")
	}
	baseURL, err := validateAPIURL(apiURL)
	if err != nil {
		return false, err
	}
	request, err := newAuthRequest(*manifest.Authentication.Validation, baseURL, nil)
	if err != nil {
		return false, err
	}
	applyAuthenticationHeader(request, manifest.Authentication, token)
	response, err := authHTTPClient(baseURL).Do(request)
	if err != nil {
		return false, fmt.Errorf("authentication validation failed: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxHTTPResponseSize))
	return response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices, nil
}

func authenticatePassword(spec AuthenticationSpec, apiURL string, credentials map[string]string) (AuthSession, error) {
	payload := make(map[string]string, len(spec.Login.Fields))
	for requestField, credentialField := range spec.Login.Fields {
		value := strings.TrimSpace(credentials[credentialField])
		if value == "" {
			errorMessage := fmt.Sprintf("%s is required", credentialField)
			return AuthSession{Error: errorMessage}, errors.New(errorMessage)
		}
		payload[requestField] = value
	}
	request, err := newAuthRequest(*spec.Login, apiURL, payload)
	if err != nil {
		return AuthSession{Error: err.Error()}, err
	}
	response, err := authHTTPClient(apiURL).Do(request)
	if err != nil {
		return AuthSession{Error: "failed to connect to integration server"}, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxHTTPResponseSize+1))
	if err != nil {
		return AuthSession{Error: err.Error()}, err
	}
	if len(data) > maxHTTPResponseSize {
		return AuthSession{Error: "authentication response is too large"}, errors.New("authentication response is too large")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		errorMessage := fmt.Sprintf("authentication failed with status %d", response.StatusCode)
		return AuthSession{Error: errorMessage}, errors.New(errorMessage)
	}
	var body any
	if err := json.Unmarshal(data, &body); err != nil {
		return AuthSession{Error: "invalid authentication response"}, err
	}
	result := AuthSession{
		Success:      true,
		AccessToken:  stringAtPath(body, spec.Response.AccessToken),
		RefreshToken: stringAtPath(body, spec.Response.RefreshToken),
		UserID:       stringAtPath(body, spec.Response.UserID),
		UserName:     stringAtPath(body, spec.Response.UserName),
		UserEmail:    stringAtPath(body, spec.Response.UserEmail),
	}
	if result.AccessToken == "" {
		return AuthSession{Error: "authentication response did not contain an access token"}, errors.New("authentication response did not contain an access token")
	}
	return result, nil
}

func newAuthRequest(spec AuthRequestSpec, apiURL string, payload any) (*http.Request, error) {
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, strings.TrimRight(apiURL, "/")+spec.Path, body)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	return request, nil
}

func applyAuthenticationHeader(request *http.Request, spec AuthenticationSpec, token string) {
	header := strings.TrimSpace(spec.Header)
	if header == "" {
		header = "Authorization"
	}
	value := token
	if scheme := strings.TrimSpace(spec.Scheme); scheme != "" {
		value = scheme + " " + value
	}
	request.Header.Set(header, value)
}

func authHTTPClient(apiURL string) *http.Client {
	base, _ := url.Parse(apiURL)
	return &http.Client{
		Timeout: authRequestTimeout,
		CheckRedirect: func(request *http.Request, _ []*http.Request) error {
			if base == nil || !strings.EqualFold(request.URL.Scheme, base.Scheme) || !strings.EqualFold(request.URL.Host, base.Host) {
				return errors.New("authentication redirect host is not allowed")
			}
			return nil
		},
	}
}

func validateAPIURL(value string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(value), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("integration API URL is invalid")
	}
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func stringAtPath(value any, path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	current := value
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, ok = object[segment]
		if !ok {
			return ""
		}
	}
	result, _ := current.(string)
	return result
}
