package infrastructure

import (
	"context"
	"errors"
)

// PaymentStub implements PaymentGateway with dummy responses
type PaymentStub struct {
	ShouldFail    bool
	TransactionID string
	RedirectURL   string
}

func NewPaymentStub() *PaymentStub {
	return &PaymentStub{
		ShouldFail:    false,
		TransactionID: "tx-id",
		RedirectURL:   "https://api.test.com/api/v1/payment/subscriptions",
	}
}

func (s *PaymentStub) CreatePayment(ctx context.Context, userID string, amount int64, description string, metadata map[string]string) (string, string, error) {
	if s.ShouldFail {
		return "", "", errors.New("payment service unavailable")
	}
	return s.TransactionID, s.RedirectURL, nil
}

func (s *PaymentStub) ConfirmPayment(payload []byte, signature string) error {
	return nil
}
