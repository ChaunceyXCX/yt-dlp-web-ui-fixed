package twitch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const twitchAPIURL = "https://api.twitch.tv/helix"

type Client struct {
	// a pointer, not a copy: the authentication manager caches the access
	// token behind a mutex, and every client must share that single cache
	authenticationManager *AuthenticationManager
	// apiURL is overridable in tests, production uses the constant below
	apiURL string
}

func NewTwitchClient(am *AuthenticationManager) *Client {
	return &Client{
		authenticationManager: am,
		apiURL:                twitchAPIURL,
	}
}

type streamResp struct {
	Data []struct {
		ID        string `json:"id"`
		UserName  string `json:"user_name"`
		Title     string `json:"title"`
		GameName  string `json:"game_name"`
		StartedAt string `json:"started_at"`
	} `json:"data"`
}

func (c *Client) doRequest(endpoint string, params map[string]string) ([]byte, error) {
	token, err := c.authenticationManager.GetAccessToken()
	if err != nil {
		return nil, err
	}

	reqURL := c.apiURL + endpoint
	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	req.URL.RawQuery = q.Encode()

	req.Header.Set("Client-Id", c.authenticationManager.GetClientId())
	req.Header.Set("Authorization", "Bearer "+token.Token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("twitch api request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("twitch api response could not be read: %w", err)
	}

	// an error payload is still valid JSON-less content: checking the status
	// here turns a cryptic "invalid character '<'" into a usable message
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("twitch api request failed (%s): %s", resp.Status, truncate(body, maxErrorBodyLen))
	}

	return body, nil
}

func (c *Client) PollStream(channel string, liveChannel chan<- *StreamInfo) error {
	body, err := c.doRequest("/streams", map[string]string{"user_login": channel})
	if err != nil {
		return err
	}

	var sr streamResp
	if err := json.Unmarshal(body, &sr); err != nil {
		return err
	}

	if len(sr.Data) == 0 {
		liveChannel <- &StreamInfo{UserName: channel, IsLive: false}
		return nil
	}

	s := sr.Data[0]
	started, _ := time.Parse(time.RFC3339, s.StartedAt)

	liveChannel <- &StreamInfo{
		ID:        s.ID,
		UserName:  s.UserName,
		Title:     s.Title,
		GameName:  s.GameName,
		StartedAt: started,
		IsLive:    true,
	}

	return nil
}
