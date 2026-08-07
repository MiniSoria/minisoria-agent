package config

import (
	"os"
)

type Config struct {
	Environment string
	HTTPAddr    string
	APIBaseURL  string
}

func Load() Config {
	return Config{
		Environment: getenv("APP_ENV", "development"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8084"),
		APIBaseURL:  getenv("API_BASE_URL", "http://localhost:8083"),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
