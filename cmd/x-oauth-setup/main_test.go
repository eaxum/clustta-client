package main

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildAuthorizationURL(t *testing.T) {
	authorizationURL := buildAuthorizationURL(
		"client-id",
		defaultRedirectURI,
		"state-value",
		"verifier-value",
	)

	parsed, err := url.Parse(authorizationURL)
	require.NoError(t, err)
	require.Equal(t, authorizationEndpoint, parsed.Scheme+"://"+parsed.Host+parsed.Path)
	require.Equal(t, "code", parsed.Query().Get("response_type"))
	require.Equal(t, "client-id", parsed.Query().Get("client_id"))
	require.Equal(t, defaultRedirectURI, parsed.Query().Get("redirect_uri"))
	require.Equal(t, oauthScopes, parsed.Query().Get("scope"))
	require.Equal(t, "state-value", parsed.Query().Get("state"))
	require.Equal(t, "S256", parsed.Query().Get("code_challenge_method"))
	require.NotEmpty(t, parsed.Query().Get("code_challenge"))
}

func TestRandomURLSafeString(t *testing.T) {
	value, err := randomURLSafeString(32)

	require.NoError(t, err)
	require.NotEmpty(t, value)
	require.NotContains(t, value, "=")
}
