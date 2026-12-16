// Package api is the HTTP-only boundary used by local and SSH interfaces.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Error exposes a safe API failure and its HTTP status to terminal clients.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("API %d : %s", e.Status, e.Message) }

// Client holds one session's token; never share it across SSH users.
type Client struct {
	BaseURL, Token string
	HTTP           *http.Client
}

// New validates the destination and sets a finite request deadline.
func New(baseURL, token string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("API_URL doit être une URL HTTP(S) absolue sans identifiants, paramètres ou fragment")
	}
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// WithToken creates a session value without mutating an in-flight client.
func (c *Client) WithToken(token string) *Client { copy := *c; copy.Token = token; return &copy }

// Do exchanges JSON with the central API and propagates context cancellation.
func (c *Client) Do(ctx context.Context, method, path string, body, result any) error {
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		input = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, input)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("connexion à l’API impossible : %w", err)
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, 4<<20)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var failure struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(limited).Decode(&failure) != nil || failure.Error == "" {
			failure.Error = http.StatusText(response.StatusCode)
		}
		return &Error{Status: response.StatusCode, Message: failure.Error}
	}
	if response.StatusCode == 204 || result == nil {
		return nil
	}
	if err := json.NewDecoder(limited).Decode(result); err != nil {
		return fmt.Errorf("réponse API invalide : %w", err)
	}
	return nil
}
