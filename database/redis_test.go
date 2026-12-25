package database

import "testing"

func TestRedisOptions(t *testing.T) {
	tests := []struct {
		name, url, addr, password string
		db                        int
		tls                       bool
	}{
		{name: "bare address", url: "localhost:6379", addr: "localhost:6379"},
		{name: "url with index", url: "redis://cache:6380/2", addr: "cache:6380", db: 2},
		{name: "secured url", url: "rediss://:hunter2@cache:6380/0", addr: "cache:6380", password: "hunter2", tls: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := redisOptions(tt.url)
			if err != nil {
				t.Fatalf("redisOptions(%q) error = %v", tt.url, err)
			}
			if got.Addr != tt.addr || got.Password != tt.password || got.DB != tt.db || (got.TLSConfig != nil) != tt.tls {
				t.Errorf("redisOptions(%q) = addr %q, password %q, db %d, tls %t", tt.url, got.Addr, got.Password, got.DB, got.TLSConfig != nil)
			}
		})
	}

	if _, err := redisOptions("http://cache:6379"); err == nil {
		t.Error("redisOptions accepted an http URL")
	}
}
