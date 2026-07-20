package infrastructure

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
}

func (c *PaymentHTTPClient) CreatePayment(ctx context.Context, userID string, amount int64, description string, metadata map[string]string) (string, string, error) {
	reqBody := createPaymentRequest{
		UserID:      userID,
		Amount:      amount,
		Currency:    "IRR",
		Description: description,
		Metadata:    metadata,
	}
	data, err := json.Marshal(reqBody)
	if err != nil {
		return "", "", fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/api/v1/payments", c.baseURL)

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return "", "", fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.secret)

	// Use the request with custom headers; Do will handle retries.
	resp, err := c.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("payment service returned status %d", resp.StatusCode)
	}

	var result struct {
		TransactionID string `json:"transaction_id"`
		RedirectURL   string `json:"redirect_url"`
	}
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", "", fmt.Errorf("failed to decode response: %w", err)
	}
	return result.TransactionID, result.RedirectURL, nil
}

// ConfirmPayment remains unchanged.
func (c *PaymentHTTPClient) ConfirmPayment(payload []byte, signature string) error {
	if signature == "" {
		return errors.New("missing signature")
	}
	h := hmac.New(sha256.New, []byte(c.secret))
	if _, err := h.Write(payload); err != nil {
		return err
	}
	expected := hex.EncodeToString(h.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return errors.New("invalid signature")
	}
	return nil
}
