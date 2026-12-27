package tailnet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrToken means that Tailscale does not take the token: it is wrong, too old,
// or not one of a person.
var ErrToken = errors.New("Tailscale does not accept this token")

// API does what a device cannot do for itself: share itself and remove others.
// Token is a personal one of the user, an OAuth client may not share devices.
type API struct {
	Token   string
	BaseURL string
	HTTP    *http.Client
}

func NewAPI(token string) API {
	return API{Token: strings.TrimSpace(token), BaseURL: "https://api.tailscale.com", HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Check asks for the invites of this device, the very right Kandoo needs.
func (a API) Check(ctx context.Context, deviceID string) error {
	return a.do(ctx, http.MethodGet, "/api/v2/device/"+url.PathEscape(deviceID)+"/device-invites", nil, nil)
}

// Share makes a link that lets one person see this one device and nothing else
// of the tailnet.
func (a API) Share(ctx context.Context, deviceID string) (link string, err error) {
	type want struct {
		MultiUse      bool `json:"multiUse"`
		AllowExitNode bool `json:"allowExitNode"`
	}
	var got []struct {
		InviteURL string `json:"inviteUrl"`
	}
	if err := a.do(ctx, http.MethodPost, "/api/v2/device/"+url.PathEscape(deviceID)+"/device-invites", []want{{}}, &got); err != nil {
		return "", err
	}
	if len(got) != 1 || got[0].InviteURL == "" {
		return "", errors.New("Tailscale returned no invite link")
	}
	return got[0].InviteURL, nil
}

// AcceptShare takes a share without a browser.
func (a API) AcceptShare(ctx context.Context, link string) error {
	return a.do(ctx, http.MethodPost, "/api/v2/device-invites/-/accept", map[string]string{"invite": link}, nil)
}

// Remove throws a device out of the tailnet. One that is gone already is fine.
func (a API) Remove(ctx context.Context, deviceID string) error {
	err := a.do(ctx, http.MethodDelete, "/api/v2/device/"+url.PathEscape(deviceID), nil, nil)
	if e, ok := errors.AsType[apiError](err); ok && e.status == http.StatusNotFound {
		return nil
	}
	return err
}

type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return fmt.Sprintf("Tailscale: %d %s", e.status, e.message) }

func (a API) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrToken
	case resp.StatusCode != http.StatusOK:
		e := apiError{status: resp.StatusCode}
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &m) == nil {
			e.message = m.Message
		}
		return e
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("answer of Tailscale: %w", err)
	}
	return nil
}
