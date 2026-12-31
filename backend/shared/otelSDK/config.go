package otelSDK

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds the configuration required to initialize the OpenTelemetry SDK.
// It dictates the service identity and whether telemetry export is enabled.
type Config struct {
	ServiceName         string // The name of the service (e.g., "cipher", "go-gmail")
	ServiceVersion      string // The version of the service (e.g., "1.0.0")
	Environment         string // Deployment environment (e.g., "production", "development", "local")
	OtelSdkDisabled     bool
	LangfuseOtelEnabled bool
	LangfuseSecretKey   string
	LangfusePublicKey   string
	LangfuseURL         string
	// RecordText puts what models were sent and answered in traces: receipts,
	// bank messages and statements included. Only when every
	// destination traces go to is one's own server.
	RecordText bool
}

// Load reads environment variables and constructs a Config object.
// It attempts to load variables from a .env file if present.
// Defaults: ServiceName="otel", ServiceVersion="0.0.1", Enabled=false.
func Load() *Config {
	_ = godotenv.Load(".env")
	env := os.Getenv("RAILWAY_ENVIRONMENT_NAME")
	if env == "" {
		env = "local"
	}
	serviceName := "otel"
	if os.Getenv("SERVICE_NAME") != "" {
		serviceName = os.Getenv("SERVICE_NAME")
	}

	serviceVersion := "0.0.1"
	if os.Getenv("SERVICE_VERSION") != "" {
		serviceVersion = os.Getenv("SERVICE_VERSION")
	}

	sdkDisabled := "false"
	if os.Getenv("OTEL_SDK_DISABLED") != "" {
		sdkDisabled = os.Getenv("OTEL_SDK_DISABLED")
	}
	disabled, err := strconv.ParseBool(sdkDisabled)
	if err != nil {
		disabled = false
	}

	langfuseEnabled := "false"
	if os.Getenv("LANGFUSE_OTEL_ENABLED") != "" {
		langfuseEnabled = os.Getenv("LANGFUSE_OTEL_ENABLED")
	}
	langfuseEnabledBool, err := strconv.ParseBool(langfuseEnabled)
	if err != nil {
		langfuseEnabledBool = false
	}

	recordText, _ := strconv.ParseBool(os.Getenv("LANGFUSE_RECORD_TEXT"))

	return &Config{
		RecordText:          recordText,
		ServiceName:         serviceName,
		ServiceVersion:      serviceVersion,
		Environment:         env,
		OtelSdkDisabled:     disabled,
		LangfuseOtelEnabled: langfuseEnabledBool,
		LangfuseSecretKey:   os.Getenv("LANGFUSE_SECRET_KEY"),
		LangfusePublicKey:   os.Getenv("LANGFUSE_PUBLIC_KEY"),
		LangfuseURL:         os.Getenv("LANGFUSE_URL"),
	}
}

// redacted is the config with the Langfuse keys masked, for logging.
func (c Config) redacted() Config {
	if c.LangfuseSecretKey != "" {
		c.LangfuseSecretKey = "***"
	}
	if c.LangfusePublicKey != "" {
		c.LangfusePublicKey = "***"
	}
	return c
}
