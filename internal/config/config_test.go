package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	env := map[string]string{}
	read := func() (Config, error) { return load(func(k string) string { return env[k] }) }
	if _, err := read(); err == nil {
		t.Fatal("missing URL accepted")
	}
	env["DATABASE_URL"] = "postgres://localhost/test"
	c, err := read()
	if err != nil || c.Max != 10 || c.DB != 3*time.Second || c.Location != time.UTC || c.Addr != "127.0.0.1:8080" {
		t.Fatal("bad defaults", err)
	}
	for k, v := range map[string]string{"DB_MAX_CONNECTIONS": "0", "HTTP_READ_TIMEOUT": "bad", "DB_TIMEOUT": "15s", "CORS_ALLOWED_ORIGINS": "*", "APP_TIMEZONE": "Invalid/Zone"} {
		env[k] = v
		if _, err := read(); err == nil {
			t.Error("accepted", k)
		}
		delete(env, k)
	}
}
