package config

import (
	"errors"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr                string
	DatabaseURL         string
	UserServiceURL      string
	UserServiceToken    string
	CatalogServiceURL   string
	CatalogServiceToken string
}

func New(path string) (*Config, error) {
	_ = godotenv.Load(path)
	if os.Getenv("DATABASE_URL") == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8081"
	}
	return &Config{Addr: addr, DatabaseURL: os.Getenv("DATABASE_URL"), UserServiceURL: os.Getenv("USER_SERVICE_URL"), UserServiceToken: os.Getenv("USER_SERVICE_TOKEN"), CatalogServiceURL: os.Getenv("CATALOG_SERVICE_URL"), CatalogServiceToken: os.Getenv("CATALOG_SERVICE_TOKEN")}, nil
}
