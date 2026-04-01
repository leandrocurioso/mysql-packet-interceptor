package tests

import (
	"context"
	"database/sql"
	"dbproxy/internal/config"
	"dbproxy/internal/observer"
	"dbproxy/internal/policy"
	"dbproxy/internal/proxy"
	"fmt"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
)

func TestMain(m *testing.M) {
	observer.InitLogger()

	cfg := &config.Config{
		MySQL: config.ProxyConfig{
			ListenAddr:  "0.0.0.0:3307",
			BackendAddr: "127.0.0.1:3306",
			Enabled:     true,
		},
		Postgres: config.ProxyConfig{
			ListenAddr:  "0.0.0.0:5433",
			BackendAddr: "127.0.0.1:5432",
			Enabled:     true,
		},
	}

	policy.StartEngine()

	srv := proxy.NewServer(cfg)
	srv.Start()

	time.Sleep(1 * time.Second)

	m.Run()
}

func waitForDB(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var pingErr error
	for i := 0; i < 15; i++ {
		if pingErr = db.PingContext(ctx); pingErr == nil {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("Failed to ping database through proxy after retries: %v", pingErr)
}

// --- Postgres Tests ---

func TestPostgresSimpleQuery(t *testing.T) {
	db, err := sql.Open("postgres", "host=localhost port=5433 user=testuser password=testpassword dbname=testdb sslmode=disable")
	if err != nil {
		t.Fatalf("Failed to open postgres: %v", err)
	}
	defer db.Close()
	waitForDB(t, db)

	_, err = db.Exec("CREATE TABLE IF NOT EXISTS pg_simple (id INT, name TEXT)")
	if err != nil {
		t.Fatalf("Failed to create table: %v", err)
	}

	_, err = db.Exec("INSERT INTO pg_simple VALUES (1, 'Alice')")
	if err != nil {
		t.Fatalf("Failed to insert: %v", err)
	}

	rows, err := db.Query("SELECT * FROM pg_simple")
	if err != nil {
		t.Fatalf("Failed to query: %v", err)
	}
	defer rows.Close()

	_, err = db.Exec("DROP TABLE IF EXISTS pg_simple")
	if err != nil {
		t.Fatalf("Failed to drop table: %v", err)
	}

	fmt.Println("Postgres simple query tests passed!")
}

func TestPostgresPreparedStatements(t *testing.T) {
	db, err := sql.Open("postgres", "host=localhost port=5433 user=testuser password=testpassword dbname=testdb sslmode=disable")
	if err != nil {
		t.Fatalf("Failed to open postgres: %v", err)
	}
	defer db.Close()
	waitForDB(t, db)

	_, err = db.Exec("CREATE TABLE IF NOT EXISTS pg_prep (id INT, name TEXT, score FLOAT8)")
	if err != nil {
		t.Fatalf("Failed to create table: %v", err)
	}

	// Parameterized inserts trigger Parse → Bind → Execute → Sync
	stmt, err := db.Prepare("INSERT INTO pg_prep VALUES ($1, $2, $3)")
	if err != nil {
		t.Fatalf("Failed to prepare: %v", err)
	}
	defer stmt.Close()

	testData := []struct {
		id    int
		name  string
		score float64
	}{
		{1, "Alice", 95.5},
		{2, "Bob", 87.3},
		{3, "Charlie", 72.0},
	}

	for _, d := range testData {
		_, err = stmt.Exec(d.id, d.name, d.score)
		if err != nil {
			t.Fatalf("Failed to execute prepared insert: %v", err)
		}
	}

	// Parameterized query
	queryStmt, err := db.Prepare("SELECT name, score FROM pg_prep WHERE id = $1")
	if err != nil {
		t.Fatalf("Failed to prepare select: %v", err)
	}
	defer queryStmt.Close()

	var name string
	var score float64
	err = queryStmt.QueryRow(2).Scan(&name, &score)
	if err != nil {
		t.Fatalf("Failed to query row: %v", err)
	}
	if name != "Bob" || score != 87.3 {
		t.Fatalf("Unexpected result: name=%s score=%f", name, score)
	}

	_, err = db.Exec("DROP TABLE IF EXISTS pg_prep")
	if err != nil {
		t.Fatalf("Failed to drop table: %v", err)
	}

	fmt.Println("Postgres prepared statement tests passed!")
}

// --- MySQL Tests ---

func TestMySQLSimpleQuery(t *testing.T) {
	db, err := sql.Open("mysql", "testuser:testpassword@tcp(localhost:3307)/testdb")
	if err != nil {
		t.Fatalf("Failed to open mysql: %v", err)
	}
	defer db.Close()
	waitForDB(t, db)

	_, err = db.Exec("CREATE TABLE IF NOT EXISTS my_simple (id INT, name VARCHAR(100))")
	if err != nil {
		t.Fatalf("Failed to create table: %v", err)
	}

	_, err = db.Exec("INSERT INTO my_simple VALUES (1, 'Alice')")
	if err != nil {
		t.Fatalf("Failed to insert: %v", err)
	}

	rows, err := db.Query("SELECT * FROM my_simple")
	if err != nil {
		t.Fatalf("Failed to query: %v", err)
	}
	defer rows.Close()

	_, err = db.Exec("DROP TABLE IF EXISTS my_simple")
	if err != nil {
		t.Fatalf("Failed to drop table: %v", err)
	}

	fmt.Println("MySQL simple query tests passed!")
}

func TestMySQLPreparedStatements(t *testing.T) {
	db, err := sql.Open("mysql", "testuser:testpassword@tcp(localhost:3307)/testdb")
	if err != nil {
		t.Fatalf("Failed to open mysql: %v", err)
	}
	defer db.Close()
	waitForDB(t, db)

	_, err = db.Exec("CREATE TABLE IF NOT EXISTS my_prep (id INT, name VARCHAR(100), score DOUBLE)")
	if err != nil {
		t.Fatalf("Failed to create table: %v", err)
	}

	// Parameterized inserts trigger COM_STMT_PREPARE → COM_STMT_EXECUTE
	stmt, err := db.Prepare("INSERT INTO my_prep VALUES (?, ?, ?)")
	if err != nil {
		t.Fatalf("Failed to prepare: %v", err)
	}
	defer stmt.Close()

	testData := []struct {
		id    int
		name  string
		score float64
	}{
		{1, "Alice", 95.5},
		{2, "Bob", 87.3},
		{3, "Charlie", 72.0},
	}

	for _, d := range testData {
		_, err = stmt.Exec(d.id, d.name, d.score)
		if err != nil {
			t.Fatalf("Failed to execute prepared insert: %v", err)
		}
	}

	// Parameterized select
	queryStmt, err := db.Prepare("SELECT name, score FROM my_prep WHERE id = ?")
	if err != nil {
		t.Fatalf("Failed to prepare select: %v", err)
	}
	defer queryStmt.Close()

	var name string
	var score float64
	err = queryStmt.QueryRow(2).Scan(&name, &score)
	if err != nil {
		t.Fatalf("Failed to query row: %v", err)
	}
	if name != "Bob" || score != 87.3 {
		t.Fatalf("Unexpected result: name=%s score=%f", name, score)
	}

	_, err = db.Exec("DROP TABLE IF EXISTS my_prep")
	if err != nil {
		t.Fatalf("Failed to drop table: %v", err)
	}

	fmt.Println("MySQL prepared statement tests passed!")
}
