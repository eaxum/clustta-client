package extensions

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	authRequestTimeout  = 30 * time.Second
	oidcCallbackTimeout = 5 * time.Minute
	oidcCallbackAddress = "127.0.0.1:43827"
	oidcCallbackPath    = "/oauth/callback"
)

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
	authentication, err := authenticationForEnvironment(manifest.Authentication, credentials["environment"])
	if err != nil {
		return AuthSession{Error: err.Error()}, err
	}
	apiURLValue := strings.TrimSpace(authentication.APIURL)
	if apiURLValue == "" {
		apiURLValue = strings.TrimSpace(credentials["api_url"])
	}
	apiURL, err := validateAPIURL(apiURLValue)
	if err != nil {
		return AuthSession{Error: err.Error()}, err
	}
	manifest.Authentication = authentication
	switch authentication.Type {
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
	case "oidc":
		return authenticateOIDC(authentication)
	default:
		return AuthSession{Error: "authentication method is not implemented"}, errors.New("authentication method is not implemented")
	}
}

func authenticationForEnvironment(spec AuthenticationSpec, environment string) (AuthenticationSpec, error) {
	switch strings.TrimSpace(environment) {
	case "", "live":
		return spec, nil
	case "development":
		if spec.DevelopmentAPIURL == "" || spec.DevelopmentIssuer == "" {
			return AuthenticationSpec{}, errors.New("extension does not declare a development environment")
		}
		spec.APIURL = spec.DevelopmentAPIURL
		spec.Issuer = spec.DevelopmentIssuer
		if spec.DevelopmentResource != "" {
			spec.Resource = spec.DevelopmentResource
		}
		return spec, nil
	default:
		return AuthenticationSpec{}, errors.New("unsupported integration environment")
	}
}

// RefreshOIDC rotates an OIDC refresh token without exposing it to extension code.
func RefreshOIDC(manifest Manifest, refreshToken string) (AuthSession, error) {
	if manifest.Authentication.Type != "oidc" {
		return AuthSession{}, errors.New("extension does not use OIDC authentication")
	}
	if strings.TrimSpace(refreshToken) == "" {
		return AuthSession{}, errors.New("OIDC refresh token is required")
	}
	discovery, err := discoverOIDC(manifest.Authentication.Issuer)
	if err != nil {
		return AuthSession{}, err
	}
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {manifest.Authentication.ClientID},
	}
	if manifest.Authentication.Resource != "" {
		form.Set("resource", manifest.Authentication.Resource)
	}
	session, err := exchangeOIDCToken(discovery.TokenEndpoint, form)
	if err != nil {
		return AuthSession{}, err
	}
	if session.RefreshToken == "" {
		session.RefreshToken = refreshToken
	}
	return session, nil
}

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
}

type oidcCallbackResult struct {
	code string
	err  error
}

func authenticateOIDC(spec AuthenticationSpec) (AuthSession, error) {
	discovery, err := discoverOIDC(spec.Issuer)
	if err != nil {
		return AuthSession{}, err
	}
	verifier, err := randomURLToken(32)
	if err != nil {
		return AuthSession{}, err
	}
	state, err := randomURLToken(24)
	if err != nil {
		return AuthSession{}, err
	}
	nonce, err := randomURLToken(24)
	if err != nil {
		return AuthSession{}, err
	}
	listener, err := net.Listen("tcp", oidcCallbackAddress)
	if err != nil {
		return AuthSession{}, fmt.Errorf("start OIDC callback server: %w", err)
	}
	callbackURL := "http://" + oidcCallbackAddress + oidcCallbackPath
	result := make(chan oidcCallbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+oidcCallbackPath, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		if request.URL.Query().Get("state") != state {
			http.Error(writer, "Authentication failed: invalid state.", http.StatusBadRequest)
			result <- oidcCallbackResult{err: errors.New("OIDC callback state did not match")}
			return
		}
		if providerError := request.URL.Query().Get("error"); providerError != "" {
			description := request.URL.Query().Get("error_description")
			fmt.Fprint(writer, "Authentication was not completed. You may close this window.")
			result <- oidcCallbackResult{err: fmt.Errorf("OIDC authorization failed: %s: %s", providerError, description)}
			return
		}
		code := request.URL.Query().Get("code")
		if code == "" {
			http.Error(writer, "Authentication failed: no authorization code.", http.StatusBadRequest)
			result <- oidcCallbackResult{err: errors.New("OIDC callback did not contain an authorization code")}
			return
		}
		fmt.Fprint(writer, "Authentication complete. You may close this window and return to Clustta.")
		result <- oidcCallbackResult{code: code}
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: authRequestTimeout}
	go func() {
		_ = server.Serve(listener)
	}()
	defer server.Close()

	challenge := sha256.Sum256([]byte(verifier))
	authorizationURL, err := url.Parse(discovery.AuthorizationEndpoint)
	if err != nil {
		return AuthSession{}, errors.New("OIDC authorization endpoint is invalid")
	}
	query := authorizationURL.Query()
	query.Set("response_type", "code")
	query.Set("client_id", spec.ClientID)
	query.Set("redirect_uri", callbackURL)
	query.Set("scope", strings.Join(spec.Scopes, " "))
	query.Set("state", state)
	query.Set("nonce", nonce)
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	query.Set("code_challenge_method", "S256")
	if spec.Resource != "" {
		query.Set("resource", spec.Resource)
	}
	authorizationURL.RawQuery = query.Encode()
	if err := openSystemBrowser(authorizationURL.String()); err != nil {
		return AuthSession{}, fmt.Errorf("open OIDC authorization page: %w", err)
	}

	select {
	case callback := <-result:
		if callback.err != nil {
			return AuthSession{}, callback.err
		}
		form := url.Values{
			"grant_type":    {"authorization_code"},
			"code":          {callback.code},
			"redirect_uri":  {callbackURL},
			"code_verifier": {verifier},
			"client_id":     {spec.ClientID},
		}
		if spec.Resource != "" {
			form.Set("resource", spec.Resource)
		}
		session, err := exchangeOIDCToken(discovery.TokenEndpoint, form)
		if err != nil {
			return AuthSession{}, err
		}
		if err := populateOIDCUser(&session, discovery.UserInfoEndpoint); err != nil {
			return AuthSession{}, err
		}
		return session, nil
	case <-time.After(oidcCallbackTimeout):
		return AuthSession{}, errors.New("OIDC authentication timed out")
	}
}

func discoverOIDC(issuer string) (oidcDiscovery, error) {
	discoveryURL := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	request, err := http.NewRequest(http.MethodGet, discoveryURL, nil)
	if err != nil {
		return oidcDiscovery{}, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := authHTTPClient(issuer).Do(request)
	if err != nil {
		return oidcDiscovery{}, fmt.Errorf("load OIDC discovery: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return oidcDiscovery{}, fmt.Errorf("OIDC discovery returned status %d", response.StatusCode)
	}
	discovery := oidcDiscovery{}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxHTTPResponseSize)).Decode(&discovery); err != nil {
		return oidcDiscovery{}, fmt.Errorf("decode OIDC discovery: %w", err)
	}
	if discovery.Issuer != strings.TrimRight(issuer, "/") {
		return oidcDiscovery{}, errors.New("OIDC discovery issuer did not match the configured issuer")
	}
	if discovery.AuthorizationEndpoint == "" || discovery.TokenEndpoint == "" {
		return oidcDiscovery{}, errors.New("OIDC discovery is missing required endpoints")
	}
	for _, endpoint := range []string{
		discovery.AuthorizationEndpoint,
		discovery.TokenEndpoint,
		discovery.UserInfoEndpoint,
	} {
		if endpoint != "" {
			if err := validateOIDCEndpoint(endpoint); err != nil {
				return oidcDiscovery{}, err
			}
		}
	}
	return discovery, nil
}

func validateOIDCEndpoint(endpoint string) error {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return errors.New("OIDC discovery contains an invalid endpoint")
	}
	return nil
}

func exchangeOIDCToken(endpoint string, form url.Values) (AuthSession, error) {
	request, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return AuthSession{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := authHTTPClient(endpoint).Do(request)
	if err != nil {
		return AuthSession{}, fmt.Errorf("exchange OIDC token: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxHTTPResponseSize+1))
	if err != nil {
		return AuthSession{}, err
	}
	if len(body) > maxHTTPResponseSize {
		return AuthSession{}, errors.New("OIDC token response is too large")
	}
	if response.StatusCode != http.StatusOK {
		return AuthSession{}, fmt.Errorf("OIDC token exchange returned status %d", response.StatusCode)
	}
	payload := struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return AuthSession{}, fmt.Errorf("decode OIDC token response: %w", err)
	}
	if payload.AccessToken == "" {
		return AuthSession{}, errors.New("OIDC token response did not contain an access token")
	}
	expiresAt := int64(0)
	if payload.ExpiresIn > 0 {
		expiresAt = time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second).Unix()
	}
	return AuthSession{
		Success:      true,
		AccessToken:  payload.AccessToken,
		RefreshToken: payload.RefreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func populateOIDCUser(session *AuthSession, endpoint string) error {
	if endpoint == "" || session.AccessToken == "" {
		return nil
	}
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+session.AccessToken)
	response, err := authHTTPClient(endpoint).Do(request)
	if err != nil {
		return fmt.Errorf("load OIDC user information: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("OIDC user information returned status %d", response.StatusCode)
	}
	user := struct {
		Subject  string `json:"sub"`
		Username string `json:"preferred_username"`
	}{}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxHTTPResponseSize)).Decode(&user); err != nil {
		return fmt.Errorf("decode OIDC user information: %w", err)
	}
	session.UserID = user.Subject
	session.UserName = user.Username
	return nil
}

func randomURLToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func openSystemBrowser(target string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	case "darwin":
		command = exec.Command("open", target)
	default:
		command = exec.Command("xdg-open", target)
	}
	return command.Start()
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
