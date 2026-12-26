package main

import (
	"errors"
	"fmt"
	"log"
	"os"

	"medi-queue-backend/internal/database"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down" && os.Args[1] != "version") {
		log.Fatal("usage: go run ./cmd/migrate [up|down|version]")
	}
	if err := run(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func run(command string) error {
	if err := godotenv.Load(".env.local"); err != nil && !os.IsNotExist(err) {
		return errors.New("could not load .env.local")
	}
	_ = godotenv.Load()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := database.Open(url)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()

	// Keep migration state outside the public Supabase API schema.
	if _, err := pool.Exec("CREATE SCHEMA IF NOT EXISTS medi_migrations"); err != nil {
		return err
	}
	driver, err := pgx.WithInstance(pool, &pgx.Config{SchemaName: "medi_migrations"})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithDatabaseInstance("file://migrations", "pgx5", driver)
	if err != nil {
		driver.Close()
		return err
	}
	defer m.Close()

	switch command {
	case "up":
		err = m.Up()
	case "down":
		err = m.Steps(-1)
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Println("No migrations applied")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("version=%d dirty=%t\n", version, dirty)
	return nil
}
