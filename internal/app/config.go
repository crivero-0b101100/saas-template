package app

import "os"

type Config struct {
	Addr        string
	DatabaseURL string
	SecureCookies bool
	AppBaseURL    string
	StripeSecretKey    string
	StripeWebhookSecret string
	StripePriceID       string
}

func LoadConfig() Config {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/maptrix?sslmode=disable"
	}

	secureCookies := parseBoolEnv("SECURE_COOKIES", false)
	appBaseURL := os.Getenv("APP_BASE_URL")
	if appBaseURL == "" {
		appBaseURL = "http://localhost:8080"
	}

	stripeSecretKey := os.Getenv("STRIPE_SECRET_KEY")
	stripeWebhookSecret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	stripePriceID := os.Getenv("STRIPE_PRICE_ID")

	return Config{
		Addr:        addr,
		DatabaseURL: dbURL,
		SecureCookies: secureCookies,
		AppBaseURL: appBaseURL,
		StripeSecretKey: stripeSecretKey,
		StripeWebhookSecret: stripeWebhookSecret,
		StripePriceID: stripePriceID,
	}
}

func parseBoolEnv(key string, fallback bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}

	switch val {
	case "1", "true", "TRUE", "yes", "YES", "on", "ON":
		return true
	case "0", "false", "FALSE", "no", "NO", "off", "OFF":
		return false
	default:
		return fallback
	}
}
