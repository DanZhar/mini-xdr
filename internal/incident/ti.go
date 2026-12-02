package incident

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type TIClient struct {
	httpClient *http.Client
	endpoint   *url.URL
}

func NewTIClient(client *http.Client, baseURL string) (*TIClient, error) {
	base, err := url.Parse(baseURL)
	if err != nil || base.Hostname() == "" || base.User != nil ||
		(base.Scheme != "http" && base.Scheme != "https") || base.RawQuery != "" || base.Fragment != "" {
		return nil, fmt.Errorf("TI_BASE_URL must be an HTTP(S) base URL")
	}
	return &TIClient{httpClient: client, endpoint: base.JoinPath("indicators", "lookup")}, nil
}

func (c *TIClient) Match(ctx context.Context, value string) (bool, error) {
	endpoint := *c.endpoint
	endpoint.RawQuery = url.Values{"url": {value}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return false, fmt.Errorf("build TI lookup request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if requestErr, ok := err.(*url.Error); ok {
			err = requestErr.Err
		}
		return false, fmt.Errorf("request TI lookup: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false, nil
	case http.StatusOK:
		var indicator struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&indicator); err != nil {
			return false, fmt.Errorf("decode TI lookup response: %w", err)
		}
		if indicator.Type != "url" || indicator.Value != value {
			return false, fmt.Errorf("unexpected indicator in TI lookup response")
		}
		return true, nil
	default:
		return false, fmt.Errorf("TI lookup returned HTTP %d", resp.StatusCode)
	}
}
