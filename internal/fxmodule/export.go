package fxmodule

import (
	"go.uber.org/fx"
)

// AllModules exports all modules for easy importing.
var AllModules = fx.Options(
	LoggerModule,
	ConfigModule,
	DatabaseModule,
	OutboxModule,
	RepositoriesModule,
	AdaptersModule,
	HandlersModule,
	ServerModule,
	KafkaModule,
	KafkaConsumerModule,
	PaymentModule,
	CronModule,
	CacheModule,
	RoutesModule,
	MigrationModule,
)
