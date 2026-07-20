package fxmodule

import (
	"subscription-service/internal/subscription/application"
	"subscription-service/internal/subscription/infrastructure"

	"go.uber.org/fx"
)

func ProvidePaymentClient(cfg *Config) application.PaymentGateway {
	var paymentGateway application.PaymentGateway
	if !cfg.Environment.Development {
		paymentGateway = infrastructure.NewPaymentHTTPClient(cfg.Payment.BaseURL, cfg.Payment.Secret)
	} else {
		paymentGateway = infrastructure.NewPaymentStub()
	}
	return paymentGateway
}

var PaymentModule = fx.Module("payment",
	fx.Provide(ProvidePaymentClient),
)
