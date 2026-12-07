package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alina965/moderation-service/internal/domain"
)

type HTTPClient struct {
	URL   string
	Token string
	HTTP  *http.Client
}

func NewHTTPClient(address, token string) (*HTTPClient, error) {
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("invalid service URL")
	}
	if len(token) < 32 || strings.ContainsAny(token, " \r\n\t") {
		return nil, errors.New("service token must contain at least 32 bytes and no whitespace")
	}
	return &HTTPClient{URL: strings.TrimRight(address, "/"), Token: token, HTTP: &http.Client{Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *HTTPClient) Call(ctx context.Context, method, path string, body, output any) error {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return errors.New("dependency unavailable")
	}
	defer response.Body.Close()
	data, err = io.ReadAll(io.LimitReader(response.Body, 2*1024*1024+1))
	if err != nil || len(data) > 2*1024*1024 {
		return errors.New("invalid dependency response")
	}
	if response.StatusCode != http.StatusOK {
		var envelope struct {
			Error domain.APIError `json:"error"`
		}
		if json.Unmarshal(data, &envelope) != nil || envelope.Error.Code == "" {
			return errors.New("invalid dependency error")
		}
		return &domain.RemoteError{Status: response.StatusCode, APIError: envelope.Error}
	}
	if err := json.Unmarshal(data, output); err != nil {
		return errors.New("invalid dependency response")
	}
	return nil
}
