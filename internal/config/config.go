// Package config загружает конфигурацию приложения из переменных окружения.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config — все настройки приложения, собранные из окружения.
type Config struct {
	AppPort string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	JWTSecret     string
	HMACSecret    string
	PGPPassphrase string

	// CreditMargin — маржа банка (в процентных пунктах), прибавляется к ключевой
	// ставке ЦБ РФ при расчёте процента по кредиту.
	CreditMargin float64

	// SchedulerInterval — как часто шедулер проверяет просроченные платежи.
	SchedulerInterval time.Duration

	LogLevel string

	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
}

// DSN возвращает строку подключения к PostgreSQL для драйвера lib/pq.
func (c *Config) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		c.DBHost, c.DBPort, c.DBUser, c.DBPassword, c.DBName, c.DBSSLMode,
	)
}

// Load читает конфигурацию из окружения, подставляя значения по умолчанию.
func Load() *Config {
	return &Config{
		AppPort: getenv("APP_PORT", "8080"),

		DBHost:     getenv("DB_HOST", "localhost"),
		DBPort:     getenv("DB_PORT", "5432"),
		DBUser:     getenv("DB_USER", "bank"),
		DBPassword: getenv("DB_PASSWORD", "bank"),
		DBName:     getenv("DB_NAME", "bank"),
		DBSSLMode:  getenv("DB_SSLMODE", "disable"),

		JWTSecret:     getenv("JWT_SECRET", "change-me-super-secret-key"),
		HMACSecret:    getenv("HMAC_SECRET", "change-me-hmac-secret"),
		PGPPassphrase: getenv("PGP_PASSPHRASE", "change-me-pgp-passphrase"),

		CreditMargin:      getenvFloat("CREDIT_MARGIN", 5),
		SchedulerInterval: getenvDuration("SCHEDULER_INTERVAL", 12*time.Hour),

		LogLevel: getenv("LOG_LEVEL", "debug"),

		SMTPHost:     getenv("SMTP_HOST", ""),
		SMTPPort:     getenv("SMTP_PORT", "587"),
		SMTPUser:     getenv("SMTP_USER", ""),
		SMTPPassword: getenv("SMTP_PASSWORD", ""),
		SMTPFrom:     getenv("SMTP_FROM", "noreply@bank.local"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getenvFloat читает число с плавающей точкой из окружения или возвращает fallback.
func getenvFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

// getenvDuration читает длительность (напр. "12h", "30s") из окружения или fallback.
func getenvDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
