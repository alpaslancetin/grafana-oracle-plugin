package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// Hard caps. These are not user configurable: they protect the Oracle
// database no matter what is stored in the datasource JSON.
const (
	MaxQueryTimeoutSeconds = 120
	MaxOpenConnsCap        = 20
	MaxIdleConnsCap        = 10
	MaxConcurrentCap       = 16
	AbsoluteMaxRowLimit    = 10000
	MaxCacheTTLSeconds     = 60
	MaxCLOBBytes           = 256 * 1024 // CLOB values larger than this are truncated
	SlowQuerySeconds       = 5
)

// Defaults applied when a field is missing or zero.
const (
	DefaultPort              = 1521
	DefaultQueryTimeoutSecs  = 30
	DefaultMaxOpenConns      = 5
	DefaultMaxIdleConns      = 2
	DefaultConnLifetimeMins  = 15
	DefaultConnIdleMins      = 5
	DefaultMaxConcurrent     = 4
	DefaultRowLimit          = 1000
	DefaultMinIntervalSecs   = 5
	DefaultCacheTTLSeconds   = 10
	DefaultHealthTimeoutSecs = 10
)

type ConnectionType string

const (
	ConnectionService ConnectionType = "service"
	ConnectionSID     ConnectionType = "sid"
)

// Settings is the sanitized datasource configuration. All numeric values are
// clamped into safe ranges by LoadSettings, so consumers can trust them.
type Settings struct {
	Host           string         `json:"host"`
	Port           int            `json:"port"`
	ConnectionType ConnectionType `json:"connectionType"`
	ServiceName    string         `json:"serviceName"`
	SID            string         `json:"sid"`
	User           string         `json:"user"`

	QueryTimeoutSeconds     int  `json:"queryTimeoutSeconds"`
	MaxOpenConns            int  `json:"maxOpenConns"`
	MaxIdleConns            int  `json:"maxIdleConns"`
	ConnMaxLifetimeMinutes  int  `json:"connMaxLifetimeMinutes"`
	ConnMaxIdleMinutes      int  `json:"connMaxIdleMinutes"`
	MaxConcurrentQueries    int  `json:"maxConcurrentQueries"`
	DefaultRowLimit         int  `json:"defaultRowLimit"`
	MinQueryIntervalSeconds int  `json:"minQueryIntervalSeconds"`
	CacheEnabled            bool `json:"cacheEnabled"`
	CacheTTLSeconds         int  `json:"cacheTTLSeconds"`

	// Password comes from secureJsonData and must never be logged or
	// serialized back to the frontend.
	Password string `json:"-"`
}

func clamp(v, def, min, max int) int {
	if v == 0 {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// LoadSettings parses, validates and clamps datasource settings.
func LoadSettings(source backend.DataSourceInstanceSettings) (*Settings, error) {
	s := &Settings{}
	if err := json.Unmarshal(source.JSONData, s); err != nil {
		return nil, fmt.Errorf("could not unmarshal datasource settings: %w", err)
	}

	if s.Host == "" {
		return nil, errors.New("host is required")
	}
	if s.User == "" {
		return nil, errors.New("username is required")
	}
	switch s.ConnectionType {
	case ConnectionSID:
		if s.SID == "" {
			return nil, errors.New("SID is required for SID connection type")
		}
	case ConnectionService, "":
		s.ConnectionType = ConnectionService
		if s.ServiceName == "" {
			return nil, errors.New("service name is required for service connection type")
		}
	default:
		return nil, fmt.Errorf("unknown connection type %q", s.ConnectionType)
	}

	s.Port = clamp(s.Port, DefaultPort, 1, 65535)
	s.QueryTimeoutSeconds = clamp(s.QueryTimeoutSeconds, DefaultQueryTimeoutSecs, 1, MaxQueryTimeoutSeconds)
	s.MaxOpenConns = clamp(s.MaxOpenConns, DefaultMaxOpenConns, 1, MaxOpenConnsCap)
	s.MaxIdleConns = clamp(s.MaxIdleConns, DefaultMaxIdleConns, 0, MaxIdleConnsCap)
	if s.MaxIdleConns > s.MaxOpenConns {
		s.MaxIdleConns = s.MaxOpenConns
	}
	s.ConnMaxLifetimeMinutes = clamp(s.ConnMaxLifetimeMinutes, DefaultConnLifetimeMins, 1, 120)
	s.ConnMaxIdleMinutes = clamp(s.ConnMaxIdleMinutes, DefaultConnIdleMins, 1, 60)
	s.MaxConcurrentQueries = clamp(s.MaxConcurrentQueries, DefaultMaxConcurrent, 1, MaxConcurrentCap)
	s.DefaultRowLimit = clamp(s.DefaultRowLimit, DefaultRowLimit, 1, AbsoluteMaxRowLimit)
	s.MinQueryIntervalSeconds = clamp(s.MinQueryIntervalSeconds, DefaultMinIntervalSecs, 0, 3600)
	s.CacheTTLSeconds = clamp(s.CacheTTLSeconds, DefaultCacheTTLSeconds, 1, MaxCacheTTLSeconds)

	s.Password = source.DecryptedSecureJSONData["password"]
	if s.Password == "" {
		return nil, errors.New("password is required (set it in the datasource configuration)")
	}

	return s, nil
}

func (s *Settings) QueryTimeout() time.Duration {
	return time.Duration(s.QueryTimeoutSeconds) * time.Second
}

func (s *Settings) ConnMaxLifetime() time.Duration {
	return time.Duration(s.ConnMaxLifetimeMinutes) * time.Minute
}

func (s *Settings) ConnMaxIdleTime() time.Duration {
	return time.Duration(s.ConnMaxIdleMinutes) * time.Minute
}

func (s *Settings) CacheTTL() time.Duration {
	return time.Duration(s.CacheTTLSeconds) * time.Second
}

func (s *Settings) MinQueryInterval() time.Duration {
	return time.Duration(s.MinQueryIntervalSeconds) * time.Second
}
