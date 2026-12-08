package repo

import "testing"

func TestDatabaseIdentity(t *testing.T) {
	for _, tc := range []struct{ dsn, want string }{
		{"loopforge:secret@tcp(mysql:3306)/loopforge?parseTime=true", "tcp\x00mysql:3306\x00loopforge"},
		{"postgres://loopforge:secret@postgres:5432/loopforge?sslmode=disable", "postgres\x00postgres:5432\x00loopforge"},
		{"postgresql://u:p@db.internal/other", "postgres\x00db.internal\x00other"},
	} {
		got, err := DatabaseIdentity(tc.dsn)
		if err != nil || got != tc.want {
			t.Fatalf("DatabaseIdentity(%q) = %q, %v; want %q", tc.dsn, got, err, tc.want)
		}
	}
	a, _ := DatabaseIdentity("postgres://u:p@h:5432/a")
	b, _ := DatabaseIdentity("postgres://u:p@h:5432/b")
	if a == b {
		t.Fatal("different PostgreSQL databases share an identity")
	}
}
