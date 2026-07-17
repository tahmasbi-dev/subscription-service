package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"subscription-service/pkg/httpx"
)

type PaymentHTTPClient struct {
	client  *httpx.Client
	baseURL string
	secret  string
}

func NewPaymentHTTPClient(baseURL, secret string) *PaymentHTTPClient {
	return &PaymentHTTPClient{
		client:  httpx.NewClient(httpx.WithTimeout(10 * time.Second)),
		baseURL: baseURL,
		secret:  secret,
	}
}

type createPaymentRequest struct {
	UserID      string            `json:"user_id"`
	Amount      int64             `json:"amount"`
	Currency    string            `json:"currency"`
	Description string            `json:"description"`
	Metadata    map[string]string `json:"metadata"`
	WebhookURL  string            `json:"webhook_url"`
}

func (c *PaymentHTTPClient) CreatePayment(ctx context.Context, userID string, amount int64, description string, metadata map[string]string) (string, string, error) {
	reqBody := createPaymentRequest{
		UserID:      userID,
		Amount:      amount,
		Currency:    "IRR",
		Description: description,
		Metadata:    metadata,
		WebhookURL:  "https://api.example.com/subscriptions/webhook/payment", // from config
	}
	data, _ := json.Marshal(reqBody)

	url := fmt.Sprintf("%s/api/v1/payments", c.baseURL)
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.secret)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("payment service error: %w", err)
	}
	defer resp.Body.Close()

	var result struct {
		TransactionID string `json:"transaction_id"`
		RedirectURL   string `json:"redirect_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", "", err
	}
	return result.TransactionID, result.RedirectURL, nil
}

func (c *PaymentHTTPClient) ConfirmPayment(payload []byte, signature string) error {
	// Implement HMAC verification using c.secret
	// ...
	return nil
}
