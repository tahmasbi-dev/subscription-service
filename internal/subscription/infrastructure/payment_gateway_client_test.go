package infrastructure

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewPaymentHTTPClient(t *testing.T) {
	client := NewPaymentHTTPClient("https://example.com", "secret")
	if client == nil {
		t.Fatal("client is nil")
	}
	if client.baseURL != "https://example.com" {
		t.Errorf("expected baseURL https://example.com, got %s", client.baseURL)
	}
	if client.secret != "secret" {
		t.Errorf("expected secret secret, got %s", client.secret)
	}
}

func TestPaymentHTTPClient_CreatePayment_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/v1/payments" {
			t.Errorf("expected /api/v1/payments, got %s", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Error("Content-Type header not set")
		}
		if r.Header.Get("X-API-Key") != "test-secret" {
			t.Error("X-API-Key header missing or wrong")
		}
		var req createPaymentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("failed to decode request: %v", err)
		}
		if req.UserID != "user123" {
			t.Errorf("expected user_id user123, got %s", req.UserID)
		}
		if req.Amount != 1000 {
			t.Errorf("expected amount 1000, got %d", req.Amount)
		}
		if req.Currency != "IRR" {
			t.Errorf("expected currency IRR, got %s", req.Currency)
		}
		if req.Description != "test description" {
			t.Errorf("expected description test description, got %s", req.Description)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"transaction_id": "txn_123",
			"redirect_url":   "https://example.com/pay/123",
		})
	}))
	defer server.Close()

	client := NewPaymentHTTPClient(server.URL, "test-secret")
	ctx := context.Background()
	txID, redirectURL, err := client.CreatePayment(ctx, "user123", 1000, "test description", map[string]string{"key": "value"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if txID != "txn_123" {
		t.Errorf("expected transaction_id txn_123, got %s", txID)
	}
	if redirectURL != "https://example.com/pay/123" {
		t.Errorf("expected redirect_url https://example.com/pay/123, got %s", redirectURL)
	}
}

func TestPaymentHTTPClient_CreatePayment_RetryableErrorThenSuccess(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"transaction_id": "txn_456",
			"redirect_url":   "https://example.com/pay/456",
		})
	}))
	defer server.Close()

	client := NewPaymentHTTPClient(server.URL, "test-secret")
	ctx := context.Background()
	start := time.Now()
	txID, redirectURL, err := client.CreatePayment(ctx, "user123", 1000, "desc", nil)
	duration := time.Since(start)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if txID != "txn_456" {
		t.Errorf("expected transaction_id txn_456, got %s", txID)
	}
	if redirectURL != "https://example.com/pay/456" {
		t.Errorf("expected redirect_url https://example.com/pay/456, got %s", redirectURL)
	}
	// With default retryDelay=500ms and exponential, the first retry sleeps ~1s, so duration > 500ms.
	if duration < 500*time.Millisecond {
		t.Errorf("expected at least 500ms sleep due to retry, got %v", duration)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
}

func TestPaymentHTTPClient_CreatePayment_NonRetryableClientError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	client := NewPaymentHTTPClient(server.URL, "test-secret")
	ctx := context.Background()
	_, _, err := client.CreatePayment(ctx, "user123", 1000, "desc", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	expected := "payment service returned status 400"
	if err.Error() != expected {
		t.Errorf("expected error %q, got %q", expected, err.Error())
	}
}

func TestPaymentHTTPClient_CreatePayment_Retryable429(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"transaction_id": "txn_789",
			"redirect_url":   "https://example.com/pay/789",
		})
	}))
	defer server.Close()

	client := NewPaymentHTTPClient(server.URL, "test-secret")
	ctx := context.Background()
	txID, _, err := client.CreatePayment(ctx, "user123", 1000, "desc", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if txID != "txn_789" {
		t.Errorf("expected transaction_id txn_789, got %s", txID)
	}
	if attempts != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts)
	}
}

func TestPaymentHTTPClient_CreatePayment_ContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewPaymentHTTPClient(server.URL, "test-secret")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	_, _, err := client.CreatePayment(ctx, "user123", 1000, "desc", nil)
	if err == nil {
		t.Fatal("expected context cancellation error, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestPaymentHTTPClient_CreatePayment_MaxRetriesExceeded(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := NewPaymentHTTPClient(server.URL, "test-secret")
	ctx := context.Background()
	_, _, err := client.CreatePayment(ctx, "user123", 1000, "desc", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	// The error is wrapped with "request failed: " prefix.
	expectedErr := "request failed: max retries exceeded: retryable status code: 500"
	if err.Error() != expectedErr {
		t.Errorf("expected error %q, got %q", expectedErr, err.Error())
	}
	// With default maxRetries=3, there are 4 attempts (0,1,2,3).
	if attempts != 4 {
		t.Errorf("expected 4 attempts, got %d", attempts)
	}
}

// ---------- ConfirmPayment tests (unchanged) ----------

func TestPaymentHTTPClient_ConfirmPayment_Success(t *testing.T) {
	client := NewPaymentHTTPClient("", "secret-key")
	payload := []byte(`{"id":"123"}`)
	expectedSig := computeHMAC(payload, "secret-key")
	err := client.ConfirmPayment(payload, expectedSig)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestPaymentHTTPClient_ConfirmPayment_MissingSignature(t *testing.T) {
	client := NewPaymentHTTPClient("", "secret-key")
	payload := []byte(`{"id":"123"}`)
	err := client.ConfirmPayment(payload, "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "missing signature" {
		t.Errorf("expected 'missing signature', got %q", err.Error())
	}
}

func TestPaymentHTTPClient_ConfirmPayment_InvalidSignature(t *testing.T) {
	client := NewPaymentHTTPClient("", "secret-key")
	payload := []byte(`{"id":"123"}`)
	err := client.ConfirmPayment(payload, "invalid")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "invalid signature" {
		t.Errorf("expected 'invalid signature', got %q", err.Error())
	}
}

func TestPaymentHTTPClient_ConfirmPayment_WrongSecret(t *testing.T) {
	client := NewPaymentHTTPClient("", "secret-key")
	payload := []byte(`{"id":"123"}`)
	wrongSig := computeHMAC(payload, "wrong-secret")
	err := client.ConfirmPayment(payload, wrongSig)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err.Error() != "invalid signature" {
		t.Errorf("expected 'invalid signature', got %q", err.Error())
	}
}

func computeHMAC(payload []byte, secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}
