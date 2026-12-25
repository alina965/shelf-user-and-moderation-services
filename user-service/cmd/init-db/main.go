package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/alina965/user-service/internal/security"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	_ = godotenv.Load(".env")
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	password := os.Getenv("ADMIN_PASSWORD")
	hash := ""
	if password != "" {
		length := utf8.RuneCountInString(password)
		if !utf8.ValidString(password) || length < 8 || length > 32 {
			return errors.New("ADMIN_PASSWORD must contain 8 to 32 characters")
		}
		for _, character := range password {
			if !unicode.IsGraphic(character) {
				return errors.New("ADMIN_PASSWORD contains invalid characters")
			}
		}
		var err error
		hash, err = security.NewPasswordHasher().Hash(password)
		if err != nil {
			return fmt.Errorf("hash admin password: %w", err)
		}
	}
	schema, err := os.ReadFile("migrations/000001_init.sql")
	if err != nil {
		return fmt.Errorf("read database initialization: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var connection *pgx.Conn
	for {
		connection, err = pgx.Connect(ctx, databaseURL)
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return errors.New("database did not become available within 60 seconds")
		case <-time.After(time.Second):
		}
	}
	defer connection.Close(context.Background())
	if _, err := connection.Exec(ctx, "SELECT pg_advisory_lock(915732608)"); err != nil {
		return fmt.Errorf("lock database initialization: %w", err)
	}
	if _, err := connection.Exec(ctx, "SELECT set_config('app.initial_admin_password_hash', $1, false)", hash); err != nil {
		return fmt.Errorf("configure admin initialization: %w", err)
	}
	if _, err := connection.Exec(ctx, string(schema)); err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	var hasAdmin bool
	if err := connection.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE role = 'platform_moderator')").Scan(&hasAdmin); err != nil {
		return fmt.Errorf("check initial administrator: %w", err)
	}
	if !hasAdmin {
		return errors.New("set ADMIN_PASSWORD to create the initial administrator")
	}
	log.Println("Database initialized; administrator is available")
	return nil
}
