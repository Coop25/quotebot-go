package postgres

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// openTestDB connects to TEST_DATABASE_URL without running migrations.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatalf("connecting to test database: %v", err)
	}
	return db
}

func uniqueSuffix() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")
}

func TestMigrationRunsOnce(t *testing.T) {
	db := openTestDB(t)
	suffix := uniqueSuffix()
	table := "mig_test_" + suffix
	filename := suffix + "_create.sql"

	dir := t.TempDir()
	// No IF NOT EXISTS: a second run would fail if the file ran again.
	if err := os.WriteFile(filepath.Join(dir, filename), []byte("CREATE TABLE "+table+" (id int);"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DROP TABLE IF EXISTS " + table)
		db.Exec("DELETE FROM schema_migrations WHERE filename = $1", filename)
	})

	for i := 0; i < 2; i++ {
		if err := runMigrations(db, dir); err != nil {
			t.Fatalf("runMigrations pass %d: %v", i+1, err)
		}
	}

	var count int
	if err := db.QueryRow("SELECT count(*) FROM schema_migrations WHERE filename = $1", filename).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("schema_migrations rows for %s: got %d, want 1", filename, count)
	}
}

func TestMigrationFailureNotRecorded(t *testing.T) {
	db := openTestDB(t)
	filename := uniqueSuffix() + "_bad.sql"

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, filename), []byte("THIS IS NOT SQL;"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec("DELETE FROM schema_migrations WHERE filename = $1", filename) })

	if err := runMigrations(db, dir); err == nil {
		t.Fatal("runMigrations: want error for invalid SQL, got nil")
	}

	var count int
	if err := db.QueryRow("SELECT count(*) FROM schema_migrations WHERE filename = $1", filename).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("failed migration was recorded (%d rows)", count)
	}
}

func TestMetadataColumnsExist(t *testing.T) {
	a := newTestAccessor(t)
	rows, err := a.db.Query("SELECT added_by, created_at, author, said_on FROM quotes LIMIT 0")
	if err != nil {
		t.Fatalf("metadata columns missing: %v", err)
	}
	rows.Close()
}
