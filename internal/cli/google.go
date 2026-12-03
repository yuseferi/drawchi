package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const driveScope = "https://www.googleapis.com/auth/drive.file"

type googleToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	Expiry       time.Time `json:"expiry"`
	ClientID     string    `json:"client_id"`
}

type oauthClient struct {
	hc           *http.Client
	deviceURL    string
	tokenURL     string
	clientID     string
	clientSecret string
	out          io.Writer
	pollWait     time.Duration // test override; 0 uses the server's interval
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func defaultOAuth(o options, out io.Writer) *oauthClient {
	return &oauthClient{
		hc:           &http.Client{Timeout: 30 * time.Second},
		deviceURL:    "https://oauth2.googleapis.com/device/code",
		tokenURL:     "https://oauth2.googleapis.com/token",
		clientID:     firstNonEmpty(o.googleClientID, os.Getenv("DRAWCHI_GOOGLE_CLIENT_ID")),
		clientSecret: firstNonEmpty(o.googleClientSecret, os.Getenv("DRAWCHI_GOOGLE_CLIENT_SECRET")),
		out:          out,
	}
}

func googleTokenPath() (string, error) {
	dir := os.Getenv("DRAWCHI_CONFIG_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "drawchi")
	}
	return filepath.Join(dir, "google-token.json"), nil
}

func loadGoogleToken() (*googleToken, error) {
	path, err := googleTokenPath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var token googleToken
	if json.Unmarshal(b, &token) != nil {
		return nil, nil
	}
	return &token, nil
}

func saveGoogleToken(token *googleToken) error {
	path, err := googleTokenPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(token)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".google-token-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(b)
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}

func (a *app) googleAccessToken(ctx context.Context, o options) (string, error) {
	if o.token != "" {
		return o.token, nil
	}
	if token := os.Getenv("DRAWCHI_GOOGLE_TOKEN"); token != "" {
		return token, nil
	}
	oauth := defaultOAuth(o, a.out)
	cached, err := loadGoogleToken()
	if err != nil {
		return "", err
	}
	if cached != nil {
		if cached.AccessToken != "" && time.Now().Before(cached.Expiry.Add(-time.Minute)) {
			return cached.AccessToken, nil
		}
		if cached.RefreshToken != "" && cached.ClientID == oauth.clientID {
			refreshed, err := oauth.refresh(ctx, cached.RefreshToken)
			if err == nil {
				if refreshed.RefreshToken == "" {
					refreshed.RefreshToken = cached.RefreshToken
				}
				refreshed.ClientID = oauth.clientID
				if err := saveGoogleToken(refreshed); err != nil {
					return "", err
				}
				return refreshed.AccessToken, nil
			}
		}
	}
	if oauth.clientID == "" {
		return "", errors.New("Google Drive needs an access token: use --token, DRAWCHI_GOOGLE_TOKEN, or --google-client-id for device sign-in")
	}
	token, err := oauth.deviceFlow(ctx)
	if err != nil {
		return "", err
	}
	if err := saveGoogleToken(token); err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

type deviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	Error           string `json:"error"`
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
}

func (o *oauthClient) postForm(ctx context.Context, endpoint string, form url.Values, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := o.hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if out != nil {
		_ = json.Unmarshal(b, out)
	}
	return resp.StatusCode, nil
}

func (o *oauthClient) deviceFlow(ctx context.Context) (*googleToken, error) {
	form := url.Values{"client_id": {o.clientID}, "scope": {driveScope}}
	var dc deviceCodeResponse
	status, err := o.postForm(ctx, o.deviceURL, form, &dc)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 || dc.DeviceCode == "" || dc.UserCode == "" {
		if dc.Error != "" {
			return nil, fmt.Errorf("Google device authorization failed: %s", dc.Error)
		}
		return nil, fmt.Errorf("Google device authorization failed (HTTP %d)", status)
	}
	verification := dc.VerificationURL
	if verification == "" {
		verification = "https://www.google.com/device"
	}
	fmt.Fprintf(o.out, "To connect Google Drive, open %s and enter code: %s\n", verification, dc.UserCode)
	interval := dc.Interval
	if interval == 0 {
		interval = 5
	}
	wait := time.Duration(interval) * time.Second
	if o.pollWait > 0 {
		wait = o.pollWait
	}
	expires := dc.ExpiresIn
	if expires <= 0 {
		expires = 900
	}
	deadline := time.Now().Add(time.Duration(expires) * time.Second)
	for {
		if time.Now().After(deadline) {
			return nil, errors.New("Google sign-in timed out")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		token, retry, err := o.poll(ctx, dc.DeviceCode)
		if err != nil {
			return nil, err
		}
		if retry {
			continue
		}
		token.ClientID = o.clientID
		return token, nil
	}
}

func (o *oauthClient) poll(ctx context.Context, deviceCode string) (*googleToken, bool, error) {
	form := url.Values{
		"client_id":     {o.clientID},
		"client_secret": {o.clientSecret},
		"device_code":   {deviceCode},
		"grant_type":    {"urn:ietf:params:oauth:grant-type:device_code"},
	}
	var raw tokenResponse
	status, err := o.postForm(ctx, o.tokenURL, form, &raw)
	if err != nil {
		return nil, false, err
	}
	if status >= 200 && status < 300 && raw.AccessToken != "" {
		return &googleToken{
			AccessToken:  raw.AccessToken,
			RefreshToken: raw.RefreshToken,
			Expiry:       time.Now().Add(time.Duration(raw.ExpiresIn) * time.Second),
		}, false, nil
	}
	switch raw.Error {
	case "authorization_pending", "slow_down":
		return nil, true, nil
	case "access_denied":
		return nil, false, errors.New("Google sign-in was cancelled")
	case "":
		return nil, false, fmt.Errorf("Google sign-in failed (HTTP %d)", status)
	default:
		return nil, false, fmt.Errorf("Google sign-in failed: %s", raw.Error)
	}
}

func (o *oauthClient) refresh(ctx context.Context, refreshToken string) (*googleToken, error) {
	form := url.Values{
		"client_id":     {o.clientID},
		"client_secret": {o.clientSecret},
		"refresh_token": {refreshToken},
		"grant_type":    {"refresh_token"},
	}
	var raw tokenResponse
	status, err := o.postForm(ctx, o.tokenURL, form, &raw)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 || raw.AccessToken == "" {
		if raw.Error != "" {
			return nil, fmt.Errorf("Google token refresh failed: %s", raw.Error)
		}
		return nil, fmt.Errorf("Google token refresh failed (HTTP %d)", status)
	}
	return &googleToken{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		Expiry:       time.Now().Add(time.Duration(raw.ExpiresIn) * time.Second),
	}, nil
}
