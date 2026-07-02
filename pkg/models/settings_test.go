package models

import (
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func baseSource(jsonData string) backend.DataSourceInstanceSettings {
	return backend.DataSourceInstanceSettings{
		JSONData:                []byte(jsonData),
		DecryptedSecureJSONData: map[string]string{"password": "secret"},
	}
}

func TestLoadSettingsDefaults(t *testing.T) {
	s, err := LoadSettings(baseSource(`{"host":"db1","user":"ro","serviceName":"ORCL"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Port != 1521 {
		t.Errorf("default port: got %d", s.Port)
	}
	if s.QueryTimeoutSeconds != 30 {
		t.Errorf("default timeout: got %d", s.QueryTimeoutSeconds)
	}
	if s.MaxOpenConns != 5 || s.MaxIdleConns != 2 {
		t.Errorf("default pool: open=%d idle=%d", s.MaxOpenConns, s.MaxIdleConns)
	}
	if s.ConnMaxLifetimeMinutes != 15 || s.ConnMaxIdleMinutes != 5 {
		t.Errorf("default lifetimes: %d/%d", s.ConnMaxLifetimeMinutes, s.ConnMaxIdleMinutes)
	}
	if s.MaxConcurrentQueries != 4 {
		t.Errorf("default concurrency: %d", s.MaxConcurrentQueries)
	}
	if s.DefaultRowLimit != 1000 {
		t.Errorf("default row limit: %d", s.DefaultRowLimit)
	}
	if s.MinQueryIntervalSeconds != 5 {
		t.Errorf("default min interval: %d", s.MinQueryIntervalSeconds)
	}
	if s.CacheEnabled {
		t.Error("cache must be disabled by default")
	}
	if s.Password != "secret" {
		t.Error("password must come from secureJsonData")
	}
	if s.ConnectionType != ConnectionService {
		t.Errorf("default connection type: %s", s.ConnectionType)
	}
}

func TestLoadSettingsClampsAggressiveValues(t *testing.T) {
	s, err := LoadSettings(baseSource(`{
		"host":"db1","user":"ro","serviceName":"ORCL",
		"queryTimeoutSeconds": 9999,
		"maxOpenConns": 500,
		"maxIdleConns": 100,
		"maxConcurrentQueries": 1000,
		"defaultRowLimit": 999999,
		"cacheTTLSeconds": 3600
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.QueryTimeoutSeconds != MaxQueryTimeoutSeconds {
		t.Errorf("timeout not clamped: %d", s.QueryTimeoutSeconds)
	}
	if s.MaxOpenConns != MaxOpenConnsCap {
		t.Errorf("open conns not clamped: %d", s.MaxOpenConns)
	}
	if s.MaxIdleConns > s.MaxOpenConns {
		t.Errorf("idle conns exceed open conns: %d > %d", s.MaxIdleConns, s.MaxOpenConns)
	}
	if s.MaxConcurrentQueries != MaxConcurrentCap {
		t.Errorf("concurrency not clamped: %d", s.MaxConcurrentQueries)
	}
	if s.DefaultRowLimit != AbsoluteMaxRowLimit {
		t.Errorf("row limit not clamped: %d", s.DefaultRowLimit)
	}
	if s.CacheTTLSeconds != MaxCacheTTLSeconds {
		t.Errorf("cache TTL not clamped: %d", s.CacheTTLSeconds)
	}
}

func TestLoadSettingsRequiredFields(t *testing.T) {
	cases := []string{
		`{"user":"ro","serviceName":"ORCL"}`,          // missing host
		`{"host":"db1","serviceName":"ORCL"}`,         // missing user
		`{"host":"db1","user":"ro"}`,                  // missing service name
		`{"host":"db1","user":"ro","connectionType":"sid"}`, // missing SID
	}
	for _, jd := range cases {
		if _, err := LoadSettings(baseSource(jd)); err == nil {
			t.Errorf("expected error for %s", jd)
		}
	}
}

func TestLoadSettingsSIDConnection(t *testing.T) {
	s, err := LoadSettings(baseSource(`{"host":"db1","user":"ro","connectionType":"sid","sid":"XE"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.ConnectionType != ConnectionSID || s.SID != "XE" {
		t.Errorf("SID settings wrong: %+v", s)
	}
}

func TestLoadSettingsMissingPassword(t *testing.T) {
	src := backend.DataSourceInstanceSettings{
		JSONData:                []byte(`{"host":"db1","user":"ro","serviceName":"ORCL"}`),
		DecryptedSecureJSONData: map[string]string{},
	}
	if _, err := LoadSettings(src); err == nil {
		t.Error("missing password must be an error")
	}
}
