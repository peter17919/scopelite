package store

import "testing"

func TestRebindPostgres(t *testing.T) {
	got := rebindPostgres(`INSERT INTO assets (a,b,c) VALUES (?,?,?) ON CONFLICT(type,value) DO UPDATE SET x = ?`)
	want := `INSERT INTO assets (a,b,c) VALUES ($1,$2,$3) ON CONFLICT(type,value) DO UPDATE SET x = $4`
	if got != want {
		t.Fatalf("rebind = %q, want %q", got, want)
	}
	if rebindPostgres("SELECT 1") != "SELECT 1" {
		t.Fatal("query without placeholders changed")
	}
}
