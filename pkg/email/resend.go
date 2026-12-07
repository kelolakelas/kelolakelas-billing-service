package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/kelolakelas/kelolakelas-billing-service/internal/config"
	"github.com/kelolakelas/kelolakelas-billing-service/internal/domain"
)

type ResendClient struct {
	apiKey, from string
	endpoint     string
	httpClient   *http.Client
}

func NewResendClient(apiKey, from string, timeout ...time.Duration) domain.EmailClient {
	client, _ := NewResendClientWithEndpoint(apiKey, from, "", timeout...)
	return client
}

func NewResendClientWithEndpoint(apiKey, from, endpoint string, timeout ...time.Duration) (domain.EmailClient, error) {
	base, err := config.ResendBaseURL(endpoint)
	if err != nil {
		return nil, err
	}
	bound := time.Duration(config.DefaultProviderHTTPTimeoutSeconds) * time.Second
	if len(timeout) > 0 && timeout[0] > 0 {
		bound = timeout[0]
	}
	return &ResendClient{apiKey: apiKey, from: from, endpoint: base + "emails", httpClient: &http.Client{Timeout: bound, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *ResendClient) Send(ctx context.Context, message domain.EmailMessage) error {
	if c.apiKey == "" || c.from == "" || message.To == "" {
		return fmt.Errorf("email provider is not configured or recipient is empty")
	}
	payload := map[string]interface{}{"from": c.from, "to": []string{message.To}, "subject": message.Subject, "html": message.HTML}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	if message.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", message.IdempotencyKey)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("email provider returned status %d", resp.StatusCode)
	}
	return nil
}
