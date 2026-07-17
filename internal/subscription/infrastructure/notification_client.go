package infrastructure

import (
	"context"

	"subscription-service/pkg/httpx"
)

type NotificationHTTPClient struct {
	client  *httpx.Client
	baseURL string
	apiKey  string
}

func NewNotificationHTTPClient(baseURL, apiKey string) *NotificationHTTPClient {
	return &NotificationHTTPClient{
		client:  httpx.NewClient(),
		baseURL: baseURL,
		apiKey:  apiKey,
	}
}

func (c *NotificationHTTPClient) SendEmail(ctx context.Context, to, subject, body string) error {
	// HTTP call to notification service
	// ...
	return nil
}

func (c *NotificationHTTPClient) SendSMS(ctx context.Context, to, message string) error {
	// ...
	return nil
}

func (c *NotificationHTTPClient) SendPush(ctx context.Context, userID, title, body string) error {
	// ...
	return nil
}
