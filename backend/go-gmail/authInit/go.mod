module example.com/authInit

go 1.26.0

require (
	github.com/Rishabh-Kapri/pennywise/backend/shared v0.0.0-00010101000000-000000000000
	github.com/joho/godotenv v1.5.1
	golang.org/x/oauth2 v0.38.0
)

require (
	github.com/cloudevents/sdk-go/v2 v2.15.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.2 // indirect
	go.uber.org/atomic v1.11.0 // indirect
	go.uber.org/multierr v1.1.0 // indirect
	go.uber.org/zap v1.10.0 // indirect
)

require (
	cloud.google.com/go/compute/metadata v0.3.0 // indirect
	github.com/GoogleCloudPlatform/functions-framework-go v1.9.2
)

replace github.com/Rishabh-Kapri/pennywise/backend/shared => ../../shared
