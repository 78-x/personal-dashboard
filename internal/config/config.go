package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

type Config struct {
	NewsMode, NewsSources     string
	NewsTimeout, NewsInterval time.Duration
	Addr, URL                 string
	Max                       int32
	Read, Write, Shutdown, DB time.Duration
	Origins                   []string
	Location                  *time.Location
}

func Load() (Config, error) {
	return load(os.Getenv)
}

func load(get func(string) string) (Config, error) {
	value := func(key, fallback string) string {
		if s := get(key); s != "" {
			return s
		}
		return fallback
	}
	c := Config{Addr: value("HTTP_ADDR", "127.0.0.1:8080"), URL: get("DATABASE_URL")}
	c.NewsMode = value("NEWS_MODE", "live")
	if c.NewsMode != "live" && c.NewsMode != "fixture" {
		return c, errors.New("invalid NEWS_MODE")
	}
	c.NewsSources = value("NEWS_SOURCES_FILE", "config/news_sources.json")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || len(u.Path) < 2 {
		return c, errors.New("invalid or missing DATABASE_URL")
	}
	n, err := strconv.ParseInt(value("DB_MAX_CONNECTIONS", "10"), 10, 32)
	if err != nil || n < 1 {
		return c, errors.New("invalid DB_MAX_CONNECTIONS")
	}
	c.Max = int32(n)
	c.Location, err = time.LoadLocation(value("APP_TIMEZONE", "UTC"))
	if err != nil {
		return c, errors.New("invalid APP_TIMEZONE")
	}
	for _, s := range strings.Split(get("CORS_ALLOWED_ORIGINS"), ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		o, e := url.Parse(s)
		if e != nil || o.Hostname() == "" || (o.Scheme != "http" && o.Scheme != "https") || s != o.Scheme+"://"+o.Host {
			return c, errors.New("invalid CORS_ALLOWED_ORIGINS")
		}
		c.Origins = append(c.Origins, s)
	}
	for _, d := range []struct {
		k, def string
		p      *time.Duration
	}{
		{"HTTP_READ_TIMEOUT", "10s", &c.Read}, {"HTTP_WRITE_TIMEOUT", "15s", &c.Write}, {"SHUTDOWN_TIMEOUT", "10s", &c.Shutdown}, {"DB_TIMEOUT", "3s", &c.DB},
		{"NEWS_REFRESH_INTERVAL", "15m", &c.NewsInterval}, {"NEWS_REQUEST_TIMEOUT", "5s", &c.NewsTimeout},
	} {
		*d.p, err = time.ParseDuration(value(d.k, d.def))
		if err != nil || *d.p <= 0 {
			return c, errors.New("invalid " + d.k)
		}
	}
	if c.DB >= c.Write {
		return c, errors.New("DB_TIMEOUT must be shorter than HTTP_WRITE_TIMEOUT")
	}
	return c, nil
}
