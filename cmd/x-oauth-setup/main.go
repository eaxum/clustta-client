package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	authorizationEndpoint = "https://x.com/i/oauth2/authorize"
	tokenEndpoint         = "https://api.x.com/2/oauth2/token"
	defaultRedirectURI    = "http://127.0.0.1:8787/callback"
	defaultRepository     = "eaxum/clustta-client"
	defaultEnvironment    = "release-announcements"
	clientIDVariable      = "X_CLIENT_ID"
	refreshTokenSecret    = "X_REFRESH_TOKEN"
	oauthScopes           = "tweet.read tweet.write users.read offline.access"
	authorizationTimeout  = 5 * time.Minute
	requestTimeout        = 30 * time.Second
	githubCLIName         = "gh"
)

type options struct {
	clientID     string
	redirectURI  string
	repository   string
	environment  string
	noBrowser    bool
	clientSecret string
}

type callbackResult struct {
	code string
	err  error
}

type tokenResponse struct {
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
	Description  string `json:"error_description"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "X OAuth setup failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	settings := parseOptions()

	clientID, err := resolveClientID(settings)
	if err != nil {
		return err
	}

	clientSecret, err := resolveClientSecret(settings)
	if err != nil {
		return err
	}

	redirectURL, err := url.Parse(settings.redirectURI)
	if err != nil {
		return fmt.Errorf("parse redirect URI: %w", err)
	}
	if redirectURL.Scheme != "http" || redirectURL.Hostname() != "127.0.0.1" {
		return errors.New("redirect URI must use http://127.0.0.1")
	}

	verifier, err := randomURLSafeString(48)
	if err != nil {
		return fmt.Errorf("generate PKCE verifier: %w", err)
	}
	state, err := randomURLSafeString(32)
	if err != nil {
		return fmt.Errorf("generate OAuth state: %w", err)
	}

	listener, err := net.Listen("tcp", redirectURL.Host)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", redirectURL.Host, err)
	}
	defer listener.Close()

	callback := make(chan callbackResult, 1)
	server := callbackServer(redirectURL.Path, state, callback)
	go func() {
		if serveErr := server.Serve(listener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			select {
			case callback <- callbackResult{err: serveErr}:
			default:
			}
		}
	}()

	authorizationURL := buildAuthorizationURL(clientID, settings.redirectURI, state, verifier)
	fmt.Println("Opening X authorization in your browser...")
	if settings.noBrowser {
		fmt.Printf("Open this URL:\n%s\n", authorizationURL)
	} else if err := openBrowser(authorizationURL); err != nil {
		fmt.Printf("Could not open the browser automatically. Open this URL:\n%s\n", authorizationURL)
	}

	ctx, cancel := context.WithTimeout(context.Background(), authorizationTimeout)
	defer cancel()

	var result callbackResult
	select {
	case result = <-callback:
	case <-ctx.Done():
		return errors.New("timed out waiting for X authorization")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer shutdownCancel()
	_ = server.Shutdown(shutdownCtx)

	if result.err != nil {
		return result.err
	}

	refreshToken, err := exchangeAuthorizationCode(
		clientID,
		clientSecret,
		settings.redirectURI,
		verifier,
		result.code,
	)
	if err != nil {
		return err
	}

	if err := storeGitHubSecret(settings.repository, settings.environment, refreshToken); err != nil {
		return err
	}

	fmt.Printf(
		"Stored %s in the %s environment for %s.\n",
		refreshTokenSecret,
		settings.environment,
		settings.repository,
	)
	return nil
}

func parseOptions() options {
	var settings options
	flag.StringVar(&settings.clientID, "client-id", "", "X OAuth client ID; defaults to the GitHub environment variable")
	flag.StringVar(&settings.clientSecret, "client-secret", "", "X OAuth client secret; omit to enter it securely")
	flag.StringVar(&settings.redirectURI, "redirect-uri", defaultRedirectURI, "X OAuth callback URI")
	flag.StringVar(&settings.repository, "repo", defaultRepository, "GitHub repository")
	flag.StringVar(&settings.environment, "environment", defaultEnvironment, "GitHub environment")
	flag.BoolVar(&settings.noBrowser, "no-browser", false, "print the authorization URL instead of opening it")
	flag.Parse()
	return settings
}

func resolveClientID(settings options) (string, error) {
	if value := strings.TrimSpace(settings.clientID); value != "" {
		return value, nil
	}
	if value := strings.TrimSpace(os.Getenv(clientIDVariable)); value != "" {
		return value, nil
	}

	githubCLI, err := githubCLIPath()
	if err != nil {
		return "", err
	}
	command := exec.Command(
		githubCLI,
		"variable",
		"get",
		clientIDVariable,
		"--env",
		settings.environment,
		"--repo",
		settings.repository,
	)
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("read %s with gh: %w", clientIDVariable, err)
	}

	clientID := strings.TrimSpace(string(output))
	if clientID == "" {
		return "", fmt.Errorf("GitHub environment variable %s is empty", clientIDVariable)
	}
	return clientID, nil
}

func resolveClientSecret(settings options) (string, error) {
	if value := strings.TrimSpace(settings.clientSecret); value != "" {
		return value, nil
	}
	if value := strings.TrimSpace(os.Getenv("X_CLIENT_SECRET")); value != "" {
		return value, nil
	}
	return readSecret("X client secret: ")
}

func randomURLSafeString(byteCount int) (string, error) {
	randomBytes := make([]byte, byteCount)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(randomBytes), nil
}

func buildAuthorizationURL(clientID, redirectURI, state, verifier string) string {
	challenge := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {oauthScopes},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}
	return authorizationEndpoint + "?" + query.Encode()
}

func callbackServer(path, expectedState string, callback chan<- callbackResult) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc(path, func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		if oauthError := query.Get("error"); oauthError != "" {
			description := query.Get("error_description")
			if description == "" {
				description = oauthError
			}
			http.Error(writer, "X authorization was not completed. You can close this window.", http.StatusBadRequest)
			callback <- callbackResult{err: fmt.Errorf("X authorization failed: %s", description)}
			return
		}
		if query.Get("state") != expectedState {
			http.Error(writer, "OAuth state did not match. You can close this window.", http.StatusBadRequest)
			callback <- callbackResult{err: errors.New("OAuth state did not match")}
			return
		}
		code := query.Get("code")
		if code == "" {
			http.Error(writer, "Authorization code was missing. You can close this window.", http.StatusBadRequest)
			callback <- callbackResult{err: errors.New("authorization code was missing")}
			return
		}

		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(writer, "<h1>X authorization complete</h1><p>You can close this window and return to the terminal.</p>")
		callback <- callbackResult{code: code}
	})
	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

func exchangeAuthorizationCode(clientID, clientSecret, redirectURI, verifier, code string) (string, error) {
	form := url.Values{
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}

	request, err := http.NewRequest(http.MethodPost, tokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("create token request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(clientID, clientSecret)

	client := &http.Client{Timeout: requestTimeout}
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("exchange authorization code: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read token response: %w", err)
	}

	var token tokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return "", fmt.Errorf("decode token response with status %s", response.Status)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		message := token.Description
		if message == "" {
			message = token.Error
		}
		if message == "" {
			message = response.Status
		}
		return "", fmt.Errorf("X token exchange failed: %s", message)
	}
	if token.RefreshToken == "" {
		return "", errors.New("X did not return a refresh token; confirm offline.access is enabled")
	}
	return token.RefreshToken, nil
}

func storeGitHubSecret(repository, environment, refreshToken string) error {
	githubCLI, err := githubCLIPath()
	if err != nil {
		return err
	}
	command := exec.Command(
		githubCLI,
		"secret",
		"set",
		refreshTokenSecret,
		"--env",
		environment,
		"--repo",
		repository,
	)
	command.Stdin = strings.NewReader(refreshToken)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("store %s with gh: %w", refreshTokenSecret, err)
	}
	return nil
}

func githubCLIPath() (string, error) {
	path, err := exec.LookPath(githubCLIName)
	if err == nil {
		return path, nil
	}
	if runtime.GOOS != "windows" {
		return "", errors.New("gh is not available in PATH")
	}

	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	candidate := programFiles + `\GitHub CLI\gh.exe`
	if _, statErr := os.Stat(candidate); statErr == nil {
		return candidate, nil
	}
	return "", errors.New("gh is not available in PATH or the standard GitHub CLI install directory")
}

func openBrowser(address string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", address)
	case "darwin":
		command = exec.Command("open", address)
	default:
		command = exec.Command("xdg-open", address)
	}
	return command.Start()
}
