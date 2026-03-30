package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/go-sql-driver/mysql"
)

const dsn = "root:root@tcp(127.0.0.1:3307)/testdb"

func main() {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("failed to open connection: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("failed to ping: %v", err)
	}
	log.Println("connected to MySQL")

	// Create a table.
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS users (
		id INT AUTO_INCREMENT PRIMARY KEY,
		name VARCHAR(100) NOT NULL,
		email VARCHAR(100) NOT NULL
	)`)
	if err != nil {
		log.Fatalf("failed to create table: %v", err)
	}
	log.Println("table 'users' ready")

	// Insert some rows.
	names := []struct{ name, email string }{
		{"Alice", "alice@example.com"},
		{"Bob", "bob@example.com"},
		{"Charlie", "charlie@example.com"},
	}
	for _, n := range names {
		_, err := db.Exec("INSERT INTO users (name, email) VALUES (?, ?)", n.name, n.email)
		if err != nil {
			log.Fatalf("failed to insert: %v", err)
		}
	}
	log.Println("inserted 3 rows")

	// Query the rows back.
	rows, err := db.Query("SELECT id, name, email FROM users")
	if err != nil {
		log.Fatalf("failed to query: %v", err)
	}
	defer rows.Close()

	fmt.Println("\n--- users ---")
	for rows.Next() {
		var id int
		var name, email string
		if err := rows.Scan(&id, &name, &email); err != nil {
			log.Fatalf("failed to scan: %v", err)
		}
		fmt.Printf("  %d | %s | %s\n", id, name, email)
	}
	if err := rows.Err(); err != nil {
		log.Fatalf("row iteration error: %v", err)
	}
}
