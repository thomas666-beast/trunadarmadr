package store

func countMigrations() int {
	e, _ := migrationFS.ReadDir("migrations")
	return len(e)
}
