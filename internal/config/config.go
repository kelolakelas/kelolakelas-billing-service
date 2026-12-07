package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"

	"github.com/kelolakelas/kelolakelas-billing-service/internal/domain"
	"github.com/kelolakelas/kelolakelas-billing-service/pkg/academic"
)

type Config struct {
	DatabaseURL                                string `mapstructure:"DATABASE_URL"`
	DBHost                                     string `mapstructure:"DB_HOST"`
	DBPort                                     string `mapstructure:"DB_PORT"`
	DBSSLMode                                  string `mapstructure:"DB_SSLMODE"`
	DBChannelBinding                           string `mapstructure:"DB_CHANNEL_BINDING"`
	DBUser                                     string `mapstructure:"DB_USER"`
	DBPassword                                 string `mapstructure:"DB_PASSWORD"`
	DBName                                     string `mapstructure:"DB_NAME"`
	Port                                       string `mapstructure:"PORT"`
	DuitkuAPIBaseURL                           string `mapstructure:"DUITKU_API_BASE_URL"`
	DuitkuHTTPTimeoutSeconds                   int    `mapstructure:"DUITKU_HTTP_TIMEOUT_SECONDS"`
	ResendHTTPTimeoutSeconds                   int    `mapstructure:"RESEND_HTTP_TIMEOUT_SECONDS"`
	DuitkuAPIKey                               string `mapstructure:"DUITKU_API_KEY"`
	DuitkuMerchantCode                         string `mapstructure:"DUITKU_MERCHANT_CODE"`
	DuitkuCallbackURL                          string `mapstructure:"DUITKU_CALLBACK_URL"`
	DuitkuReturnURL                            string `mapstructure:"DUITKU_RETURN_URL"`
	AcademicServiceURL                         string `mapstructure:"ACADEMIC_SERVICE_URL"`
	InternalServiceCredential                  string `mapstructure:"INTERNAL_SERVICE_CREDENTIAL"`
	JWTSecret                                  string `mapstructure:"JWT_SECRET"`
	SubscriptionWorkerEnabled                  bool   `mapstructure:"SUBSCRIPTION_WORKER_ENABLED"`
	SubscriptionWorkerIntervalMinutes          int    `mapstructure:"SUBSCRIPTION_WORKER_INTERVAL_MINUTES"`
	SubscriptionPaymentReminderIntervalDays    int    `mapstructure:"SUBSCRIPTION_PAYMENT_REMINDER_INTERVAL_DAYS"`
	SubscriptionPaymentExpiryPeriodDays        int    `mapstructure:"SUBSCRIPTION_PAYMENT_EXPIRY_PERIOD_DAYS"`
	SubscriptionGracePeriodDays                int    `mapstructure:"SUBSCRIPTION_GRACE_PERIOD_DAYS"`
	PaymentReconciliationWorkerEnabled         bool   `mapstructure:"PAYMENT_RECONCILIATION_WORKER_ENABLED"`
	PaymentReconciliationWorkerIntervalMinutes int    `mapstructure:"PAYMENT_RECONCILIATION_WORKER_INTERVAL_MINUTES"`
	PaymentReconciliationMaxAttempts           int    `mapstructure:"PAYMENT_RECONCILIATION_MAX_ATTEMPTS"`
	TransactionExpiryWorkerEnabled             bool   `mapstructure:"TRANSACTION_EXPIRY_WORKER_ENABLED"`
	TransactionExpiryWorkerIntervalMinutes     int    `mapstructure:"TRANSACTION_EXPIRY_WORKER_INTERVAL_MINUTES"`
	// TransactionClaimTimeoutMinutes is how long a transaction may stay in `creating`
	// before another request is allowed to take the invoice creation over. It is the
	// safety net for claims abandoned by a process that died mid-call; a claim that
	// fails while its caller is alive is released immediately instead of waiting.
	TransactionClaimTimeoutMinutes int    `mapstructure:"TRANSACTION_CLAIM_TIMEOUT_MINUTES"`
	ResendBaseURL                  string `mapstructure:"RESEND_BASE_URL"`
	ResendAPIKey                   string `mapstructure:"RESEND_API_KEY"`
	ResendFromEmail                string `mapstructure:"RESEND_FROM_EMAIL"`
	// IdentityGRPCHost is the identity gRPC address billing asks for the tenant
	// `billing:read` permission on transaction reads (KEL-57).
	IdentityGRPCHost string `mapstructure:"IDENTITY_GRPC_HOST"`
	// IdentityPermissionTimeoutMs bounds one permission check. When it elapses the read
	// is refused with 503 instead of waiting on identity.
	IdentityPermissionTimeoutMs int `mapstructure:"IDENTITY_PERMISSION_TIMEOUT_MS"`
	// ServerReadHeaderTimeout, ServerReadTimeout, ServerWriteTimeout and
	// ServerIdleTimeout configure the billing HTTP server in seconds (KEL-71).
	ServerReadHeaderTimeout int `mapstructure:"SERVER_READ_HEADER_TIMEOUT_SECONDS"`
	ServerReadTimeout       int `mapstructure:"SERVER_READ_TIMEOUT_SECONDS"`
	ServerWriteTimeout      int `mapstructure:"SERVER_WRITE_TIMEOUT_SECONDS"`
	ServerIdleTimeout       int `mapstructure:"SERVER_IDLE_TIMEOUT_SECONDS"`
	// WithdrawalMinimumAmount is the smallest tenant withdrawal request
	// accepted, in the smallest currency unit (KEL-143). A non-positive value
	// falls back to the default, so dust requests stay out.
	WithdrawalMinimumAmount int64 `mapstructure:"WITHDRAWAL_MINIMUM_AMOUNT"`
}

// DefaultIdentityPermissionTimeoutMs is used when IDENTITY_PERMISSION_TIMEOUT_MS is
// unset, zero, or negative.
const DefaultIdentityPermissionTimeoutMs = 3000

// Both provider calls have a finite bound even when the environment omits the knobs.
const DefaultProviderHTTPTimeoutSeconds = 10

// Defaults for the HTTP server timeouts, in seconds. They match the gateway, identity
// and academic. A zero, negative, or unset value uses the default; zero never disables a
// bound.
const (
	// DefaultServerReadHeaderTimeout closes a connection that stalls before sending its
	// headers (slowloris). The Duitku webhook route is public.
	DefaultServerReadHeaderTimeout = 5
	// DefaultServerReadTimeout bounds reading the whole request, body included.
	DefaultServerReadTimeout = 30
	// DefaultServerWriteTimeout must exceed the longest outbound call; see
	// applyServerTimeouts.
	DefaultServerWriteTimeout = 60
	// DefaultServerIdleTimeout bounds how long a kept-alive connection may sit idle.
	DefaultServerIdleTimeout = 120
)

// DefaultWithdrawalMinimumAmount is the smallest tenant withdrawal request
// accepted when WITHDRAWAL_MINIMUM_AMOUNT is unset or non-positive (KEL-143).
const DefaultWithdrawalMinimumAmount = int64(50000)

// maxDurationSeconds is the largest number of seconds a time.Duration can hold.
const maxDurationSeconds = int(int64(1<<63-1) / int64(time.Second))

func LoadConfig() (Config, error) {
	if err := godotenv.Load(); err != nil {
		slog.Warn("No .env file found by godotenv")
	}

	viper.SetConfigFile(".env")
	if err := viper.ReadInConfig(); err != nil {
		if !os.IsNotExist(err) {
			return Config{}, err
		}
		slog.Warn("No .env file found by Viper, using system environment variables")
	}

	viper.AutomaticEnv()
	for _, key := range []string{
		"DATABASE_URL", "DB_HOST", "DB_PORT", "DB_SSLMODE", "DB_CHANNEL_BINDING", "DB_USER", "DB_PASSWORD", "DB_NAME",
		"PORT", "DUITKU_API_BASE_URL", "DUITKU_HTTP_TIMEOUT_SECONDS", "RESEND_HTTP_TIMEOUT_SECONDS", "DUITKU_API_KEY", "DUITKU_MERCHANT_CODE",
		"DUITKU_CALLBACK_URL", "DUITKU_RETURN_URL", "ACADEMIC_SERVICE_URL", "INTERNAL_SERVICE_CREDENTIAL", "JWT_SECRET",
		"SUBSCRIPTION_WORKER_ENABLED", "SUBSCRIPTION_WORKER_INTERVAL_MINUTES", "SUBSCRIPTION_PAYMENT_REMINDER_INTERVAL_DAYS", "SUBSCRIPTION_PAYMENT_EXPIRY_PERIOD_DAYS", "SUBSCRIPTION_GRACE_PERIOD_DAYS", "PAYMENT_RECONCILIATION_WORKER_ENABLED", "PAYMENT_RECONCILIATION_WORKER_INTERVAL_MINUTES", "PAYMENT_RECONCILIATION_MAX_ATTEMPTS", "TRANSACTION_EXPIRY_WORKER_ENABLED", "TRANSACTION_EXPIRY_WORKER_INTERVAL_MINUTES", "TRANSACTION_CLAIM_TIMEOUT_MINUTES", "RESEND_BASE_URL", "RESEND_API_KEY", "RESEND_FROM_EMAIL", "IDENTITY_GRPC_HOST", "IDENTITY_PERMISSION_TIMEOUT_MS",
		"SERVER_READ_HEADER_TIMEOUT_SECONDS", "SERVER_READ_TIMEOUT_SECONDS", "SERVER_WRITE_TIMEOUT_SECONDS", "SERVER_IDLE_TIMEOUT_SECONDS",
		"WITHDRAWAL_MINIMUM_AMOUNT",
	} {
		if err := viper.BindEnv(key); err != nil {
			return Config{}, err
		}
	}

	baseURL, err := ResendBaseURL(viper.GetString("RESEND_BASE_URL"))
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return Config{}, err
	}
	config.ResendBaseURL = baseURL
	if err := applyDatabaseURL(&config); err != nil {
		return Config{}, err
	}

	if config.DBHost == "" {
		config.DBHost = "localhost"
	}
	if config.DBPort == "" {
		config.DBPort = "5432"
	}
	if config.DBSSLMode == "" {
		config.DBSSLMode = "disable"
	}
	if config.DBChannelBinding == "" {
		config.DBChannelBinding = "disable"
	}
	if err := validateChannelBinding(config.DBChannelBinding); err != nil {
		return Config{}, err
	}
	if config.DBUser == "" {
		config.DBUser = "postgres"
	}
	if config.DBPassword == "" {
		config.DBPassword = "postgres"
	}
	if config.DBName == "" {
		config.DBName = "kelolakelas_billing"
	}
	if config.Port == "" {
		config.Port = "8082"
	}
	if config.SubscriptionWorkerIntervalMinutes == 0 {
		config.SubscriptionWorkerIntervalMinutes = 1440
	}
	if config.SubscriptionPaymentReminderIntervalDays == 0 {
		config.SubscriptionPaymentReminderIntervalDays = 3
	}
	if config.SubscriptionPaymentExpiryPeriodDays == 0 {
		config.SubscriptionPaymentExpiryPeriodDays = 14
	}
	if config.SubscriptionGracePeriodDays <= 0 {
		config.SubscriptionGracePeriodDays = 7
	}
	if !viper.IsSet("PAYMENT_RECONCILIATION_WORKER_ENABLED") {
		config.PaymentReconciliationWorkerEnabled = true
	}
	if config.PaymentReconciliationWorkerIntervalMinutes == 0 {
		config.PaymentReconciliationWorkerIntervalMinutes = 1
	}
	if config.PaymentReconciliationMaxAttempts == 0 {
		config.PaymentReconciliationMaxAttempts = 10
	}
	if !viper.IsSet("TRANSACTION_EXPIRY_WORKER_ENABLED") {
		config.TransactionExpiryWorkerEnabled = true
	}
	if config.TransactionExpiryWorkerIntervalMinutes == 0 {
		config.TransactionExpiryWorkerIntervalMinutes = 5
	}
	if config.TransactionClaimTimeoutMinutes == 0 {
		config.TransactionClaimTimeoutMinutes = domain.DefaultTransactionClaimTimeoutMinutes
	}
	// A non-positive value falls back to the default, like the provider and
	// server timeouts; there is always a floor (KEL-143).
	if config.WithdrawalMinimumAmount <= 0 {
		config.WithdrawalMinimumAmount = DefaultWithdrawalMinimumAmount
	}
	if config.DuitkuAPIBaseURL == "" {
		config.DuitkuAPIBaseURL = "https://sandbox.duitku.com/webapi/api/merchant"
	}
	if config.DuitkuHTTPTimeoutSeconds <= 0 {
		config.DuitkuHTTPTimeoutSeconds = DefaultProviderHTTPTimeoutSeconds
	}
	if config.ResendHTTPTimeoutSeconds <= 0 {
		config.ResendHTTPTimeoutSeconds = DefaultProviderHTTPTimeoutSeconds
	}
	if config.DuitkuCallbackURL == "" {
		config.DuitkuCallbackURL = "http://localhost:" + config.Port + "/api/v1/billing/webhooks/duitku"
	}
	if config.DuitkuReturnURL == "" {
		config.DuitkuReturnURL = config.DuitkuCallbackURL
	}
	if config.AcademicServiceURL == "" {
		config.AcademicServiceURL = "http://localhost:8081"
	}
	config.IdentityGRPCHost = strings.TrimSpace(config.IdentityGRPCHost)
	if config.IdentityGRPCHost == "" {
		config.IdentityGRPCHost = "localhost:50051"
	}
	if config.IdentityPermissionTimeoutMs <= 0 {
		config.IdentityPermissionTimeoutMs = DefaultIdentityPermissionTimeoutMs
	}
	if err := applyServerTimeouts(&config); err != nil {
		return Config{}, err
	}
	if config.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	config.InternalServiceCredential = strings.TrimSpace(config.InternalServiceCredential)
	if config.InternalServiceCredential == "" {
		return Config{}, fmt.Errorf("INTERNAL_SERVICE_CREDENTIAL is required")
	}

	return config, nil
}

// applyServerTimeouts replaces non-positive server timeouts with their defaults, rejects
// values too large to become a time.Duration, and requires the write timeout to exceed the
// longest outbound wait a request may have. The Duitku webhook confirms the payment with
// Duitku, sends the outcome email and activates the enrollment in Academic inline, so a
// write timeout at or below that chain would cut a response still waiting on it.
// Loading fails instead of clamping a value the operator set deliberately.
//
// Provider timeouts must already hold their defaults when this runs.
func applyServerTimeouts(config *Config) error {
	for _, timeout := range []struct {
		key      string
		value    *int
		fallback int
	}{
		{"SERVER_READ_HEADER_TIMEOUT_SECONDS", &config.ServerReadHeaderTimeout, DefaultServerReadHeaderTimeout},
		{"SERVER_READ_TIMEOUT_SECONDS", &config.ServerReadTimeout, DefaultServerReadTimeout},
		{"SERVER_WRITE_TIMEOUT_SECONDS", &config.ServerWriteTimeout, DefaultServerWriteTimeout},
		{"SERVER_IDLE_TIMEOUT_SECONDS", &config.ServerIdleTimeout, DefaultServerIdleTimeout},
	} {
		if *timeout.value <= 0 {
			*timeout.value = timeout.fallback
		}
		if *timeout.value > maxDurationSeconds {
			return fmt.Errorf("%s (%d) is too large for a duration", timeout.key, *timeout.value)
		}
	}
	name, longest := config.LongestRequestOutboundTimeout()
	if time.Duration(config.ServerWriteTimeout)*time.Second <= longest {
		return fmt.Errorf("SERVER_WRITE_TIMEOUT_SECONDS (%d) must be greater than the longest outbound call timeout (%s: %s)",
			config.ServerWriteTimeout, name, longest)
	}
	return nil
}

// LongestRequestOutboundTimeout returns the longest time one request can wait on
// outbound calls, and where that bound comes from.
//
// The Duitku webhook makes three calls in sequence on the request context: the Duitku
// payment status check, the Resend outcome email, and the Academic enrollment activation.
// Its worst case is therefore their sum, which is at least the longest single call to
// Duitku or Academic. Transaction reads make one identity permission check.
func (c Config) LongestRequestOutboundTimeout() (string, time.Duration) {
	webhook := saturatingAdd(saturatingAdd(secondsDuration(c.DuitkuHTTPTimeoutSeconds), secondsDuration(c.ResendHTTPTimeoutSeconds)), academic.RequestTimeout)
	permission := time.Duration(c.IdentityPermissionTimeoutMs) * time.Millisecond
	if permission > webhook {
		return "IDENTITY_PERMISSION_TIMEOUT_MS", permission
	}
	return "Duitku webhook: DUITKU_HTTP_TIMEOUT_SECONDS + RESEND_HTTP_TIMEOUT_SECONDS + academic client timeout", webhook
}

const maxDuration = time.Duration(1<<63 - 1)

// secondsDuration converts seconds to a duration, saturating instead of overflowing so a
// huge provider timeout still compares as larger than any server timeout.
func secondsDuration(seconds int) time.Duration {
	if seconds > maxDurationSeconds {
		return maxDuration
	}
	return time.Duration(seconds) * time.Second
}

func saturatingAdd(a, b time.Duration) time.Duration {
	if a > maxDuration-b {
		return maxDuration
	}
	return a + b
}

func applyDatabaseURL(config *Config) error {
	if config.DatabaseURL == "" {
		return nil
	}
	databaseURL, err := url.Parse(config.DatabaseURL)
	if err != nil || (databaseURL.Scheme != "postgres" && databaseURL.Scheme != "postgresql") || databaseURL.Hostname() == "" || databaseURL.Path == "" {
		return fmt.Errorf("DATABASE_URL must be a valid PostgreSQL URL")
	}
	if config.DBHost == "" {
		config.DBHost = databaseURL.Hostname()
	}
	if config.DBPort == "" {
		config.DBPort = databaseURL.Port()
		if config.DBPort == "" {
			config.DBPort = "5432"
		}
	}
	if config.DBUser == "" && databaseURL.User != nil {
		config.DBUser = databaseURL.User.Username()
	}
	if config.DBPassword == "" && databaseURL.User != nil {
		config.DBPassword, _ = databaseURL.User.Password()
	}
	if config.DBName == "" {
		config.DBName = strings.TrimPrefix(databaseURL.Path, "/")
	}
	if config.DBSSLMode == "" {
		config.DBSSLMode = databaseURL.Query().Get("sslmode")
	}
	if config.DBChannelBinding == "" {
		config.DBChannelBinding = databaseURL.Query().Get("channel_binding")
	}
	return nil
}

func validateChannelBinding(value string) error {
	switch value {
	case "disable", "prefer", "require":
		return nil
	default:
		return fmt.Errorf("DB_CHANNEL_BINDING must be one of disable, prefer, or require")
	}
}
