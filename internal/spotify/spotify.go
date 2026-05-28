// Package spotify provides Spotify Web API integration for playlist creation.
package spotify

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	authURL  = "https://accounts.spotify.com/authorize"
	tokenURL = "https://accounts.spotify.com/api/token"
	apiBase  = "https://api.spotify.com/v1"
)

// Tokens holds Spotify OAuth tokens.
type Tokens struct {
	AccessToken  string    `toml:"spotify_access_token"`
	RefreshToken string    `toml:"spotify_refresh_token"`
	Expiry       time.Time `toml:"spotify_token_expiry"`
	ClientID     string    `toml:"spotify_client_id"`
}

// Client talks to the Spotify Web API.
type Client struct {
	accessToken string
	httpClient  *http.Client
}

// NewClient creates a client with a valid access token.
func NewClient(accessToken string) *Client {
	return &Client{
		accessToken: accessToken,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

// Track represents a Spotify track.
type Track struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URI  string `json:"uri"`
}

// Playlist represents a created Spotify playlist.
type Playlist struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ExternalURL string `json:"external_url"`
}

// SearchTrack finds the best matching track for a song + artist query.
func (c *Client) SearchTrack(ctx context.Context, song, artist string) (*Track, error) {
	q := fmt.Sprintf("track:%s artist:%s", song, artist)
	params := url.Values{
		"q":     {q},
		"type":  {"track"},
		"limit": {"1"},
	}

	var result struct {
		Tracks struct {
			Items []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
				URI  string `json:"uri"`
			} `json:"items"`
		} `json:"tracks"`
	}

	if err := c.get(ctx, "/search?"+params.Encode(), &result); err != nil {
		return nil, err
	}
	if len(result.Tracks.Items) == 0 {
		return nil, nil
	}
	t := result.Tracks.Items[0]
	return &Track{ID: t.ID, Name: t.Name, URI: t.URI}, nil
}

// GetCurrentUserID returns the authenticated user's Spotify ID.
func (c *Client) GetCurrentUserID(ctx context.Context) (string, error) {
	var result struct {
		ID string `json:"id"`
	}
	if err := c.get(ctx, "/me", &result); err != nil {
		return "", err
	}
	return result.ID, nil
}

// CreatePlaylist creates a new playlist on the user's account.
func (c *Client) CreatePlaylist(ctx context.Context, userID, name, description string, public bool) (*Playlist, error) {
	body := map[string]any{
		"name":        name,
		"description": description,
		"public":      public,
	}
	bodyJSON, _ := json.Marshal(body)

	var result struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		ExternalURLs struct {
			Spotify string `json:"spotify"`
		} `json:"external_urls"`
	}

	if err := c.post(ctx, fmt.Sprintf("/users/%s/playlists", userID), bodyJSON, &result); err != nil {
		return nil, err
	}
	return &Playlist{
		ID:          result.ID,
		Name:        result.Name,
		ExternalURL: result.ExternalURLs.Spotify,
	}, nil
}

// AddTracks adds tracks to a playlist. Spotify allows max 100 per request.
func (c *Client) AddTracks(ctx context.Context, playlistID string, trackURIs []string) error {
	for i := 0; i < len(trackURIs); i += 100 {
		end := i + 100
		if end > len(trackURIs) {
			end = len(trackURIs)
		}
		body, _ := json.Marshal(map[string]any{"uris": trackURIs[i:end]})
		if err := c.post(ctx, fmt.Sprintf("/playlists/%s/tracks", playlistID), body, nil); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", apiBase+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("spotify API %s: %s", resp.Status, string(b))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) post(ctx context.Context, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", apiBase+path, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("spotify API %s: %s", resp.Status, string(b))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// --- OAuth PKCE flow ---

// AuthorizePKCE runs OAuth PKCE authorization with a manual paste-back flow.
// Spotify requires https redirect URIs. After the user approves, the browser
// redirects to https://localhost:8888/callback which won't load — the user
// copies the full URL from the address bar and pastes it back here.
func AuthorizePKCE(ctx context.Context, clientID string) (*Tokens, error) {
	verifier, challenge, err := generatePKCE()
	if err != nil {
		return nil, fmt.Errorf("generating PKCE: %w", err)
	}

	redirectURI := "https://localhost:8888/callback"

	// Build auth URL
	scopes := "playlist-modify-private playlist-modify-public"
	state := randomString(16)
	authParams := url.Values{
		"client_id":             {clientID},
		"response_type":         {"code"},
		"redirect_uri":          {redirectURI},
		"scope":                 {scopes},
		"state":                 {state},
		"code_challenge_method": {"S256"},
		"code_challenge":        {challenge},
	}
	authorizationURL := authURL + "?" + authParams.Encode()

	fmt.Printf("\nOpen this URL in your browser to connect Spotify:\n\n  %s\n\n", authorizationURL)
	fmt.Printf("After you approve, the browser will redirect to a page that won't load.\n")
	fmt.Printf("Copy the entire URL from your browser's address bar and paste it here.\n\n")
	fmt.Printf("Paste redirect URL: ")

	// Read the pasted URL from stdin
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return nil, fmt.Errorf("no input received")
	}
	pastedURL := strings.TrimSpace(scanner.Text())

	if pastedURL == "" {
		return nil, fmt.Errorf("no URL pasted")
	}

	// Parse the code from the pasted URL
	parsed, err := url.Parse(pastedURL)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	if errParam := parsed.Query().Get("error"); errParam != "" {
		return nil, fmt.Errorf("authorization denied: %s", errParam)
	}

	code := parsed.Query().Get("code")
	if code == "" {
		return nil, fmt.Errorf("no authorization code found in URL — make sure you copied the full URL from the address bar")
	}

	if parsed.Query().Get("state") != state {
		return nil, fmt.Errorf("state mismatch — try running the command again")
	}

	// Exchange code for tokens
	tokenParams := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"code_verifier": {verifier},
	}

	resp, err := http.PostForm(tokenURL, tokenParams)
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token exchange failed (%s): %s", resp.Status, string(b))
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("parsing token response: %w", err)
	}

	return &Tokens{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		Expiry:       time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
		ClientID:     clientID,
	}, nil
}

// RefreshAccessToken uses a refresh token to get a new access token.
func RefreshAccessToken(clientID, refreshToken string) (*Tokens, error) {
	params := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	}

	resp, err := http.PostForm(tokenURL, params)
	if err != nil {
		return nil, fmt.Errorf("refresh request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("refresh failed (%s): %s", resp.Status, string(b))
	}

	var tokenResp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("parsing refresh response: %w", err)
	}

	// Spotify may or may not return a new refresh token
	if tokenResp.RefreshToken == "" {
		tokenResp.RefreshToken = refreshToken
	}

	return &Tokens{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		Expiry:       time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
		ClientID:     clientID,
	}, nil
}

func generatePKCE() (verifier, challenge string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(h[:])
	return verifier, challenge, nil
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}
