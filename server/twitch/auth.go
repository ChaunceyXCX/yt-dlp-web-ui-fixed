package twitch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const (
	authURL = "https://id.twitch.tv/oauth2/token"

	// tokenExpirySkew renews the token slightly before it actually expires, so
	// that a poll never starts with a token that expires mid request
	tokenExpirySkew = time.Minute

	// maxErrorBodyLen bounds how much of an upstream error body ends up in the
	// logs, keeping a misbehaving proxy from flooding the journal
	maxErrorBodyLen = 256
)

type AuthResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	TokenType   string `json:"token_type"`
}

type AccessToken struct {
	Token  string
	Expiry time.Time
}

type AuthenticationManager struct {
	clientId     string
	clientSecret string
	tokenURL     string

	mu         sync.Mutex
	accesToken *AccessToken
	lastErr    error
}

func NewAuthenticationManager(clientId, clientSecret string) *AuthenticationManager {
	return &AuthenticationManager{
		clientId:     clientId,
		clientSecret: clientSecret,
		tokenURL:     authURL,
		accesToken:   &AccessToken{},
	}
}

// HasCredentials reports whether a client id and a client secret are configured.
//
// An empty pair can never produce a valid token: without this check the monitor
// retried the authentication on every tick and logged the same 400 forever.
func (a *AuthenticationManager) HasCredentials() bool {
	return a.clientId != "" && a.clientSecret != ""
}

// LastError returns the outcome of the latest authentication attempt, if any.
func (a *AuthenticationManager) LastError() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.lastErr
}

func (a *AuthenticationManager) GetAccessToken() (*AccessToken, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.accesToken != nil && a.accesToken.Token != "" && a.accesToken.Expiry.After(time.Now()) {
		return a.accesToken, nil
	}

	token, err := a.requestToken()
	if err != nil {
		a.lastErr = err
		return nil, err
	}

	a.lastErr = nil
	a.accesToken = token

	return token, nil
}

func (a *AuthenticationManager) requestToken() (*AccessToken, error) {
	data := url.Values{}
	data.Set("client_id", a.clientId)
	data.Set("client_secret", a.clientSecret)
	data.Set("grant_type", "client_credentials")

	resp, err := http.PostForm(a.tokenURL, data)
	if err != nil {
		return nil, fmt.Errorf("twitch token request failed: %w", err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return nil, fmt.Errorf("twitch token response could not be read: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		// Twitch answers 400 with {"status":400,"message":"invalid client"} when
		// the credentials are wrong: the body is the only way to tell the
		// operator what to fix
		return nil, fmt.Errorf("twitch token request failed (%s): %s", resp.Status, truncate(body, maxErrorBodyLen))
	}

	var auth AuthResponse
	if err := json.Unmarshal(body, &auth); err != nil {
		return nil, fmt.Errorf("twitch token response could not be decoded: %w", err)
	}

	if auth.AccessToken == "" {
		return nil, fmt.Errorf("twitch token response contained no access token (%s)", resp.Status)
	}

	return &AccessToken{
		Token:  auth.AccessToken,
		Expiry: time.Now().Add(time.Duration(auth.ExpiresIn)*time.Second - tokenExpirySkew),
	}, nil
}

func (a *AuthenticationManager) GetClientId() string {
	return a.clientId
}

func truncate(b []byte, max int) string {
	s := string(b)
	if len(s) > max {
		return s[:max] + "..."
	}

	return s
}
