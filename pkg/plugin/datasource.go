package plugin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	go_ora "github.com/sijms/go-ora/v2"

	"github.com/custom/oracle/pkg/models"
)

var (
	_ backend.QueryDataHandler      = (*Datasource)(nil)
	_ backend.CheckHealthHandler    = (*Datasource)(nil)
	_ instancemgmt.InstanceDisposer = (*Datasource)(nil)
)

const (
	formatTable      = "table"
	formatTimeSeries = "timeseries"
)

// Datasource holds one connection pool per datasource instance. The pool is
// created once in NewDatasource and closed in Dispose — never per query.
type Datasource struct {
	settings *models.Settings
	uid      string
	db       *sql.DB
	limiter  *concurrencyLimiter
	inflight *inflightGroup
	cache    *queryCache // nil when caching is disabled
	interval *intervalTracker
	logger   log.Logger
}

// NewDatasource creates a datasource instance with a single bounded
// connection pool.
func NewDatasource(_ context.Context, dsis backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	settings, err := models.LoadSettings(dsis)
	if err != nil {
		return nil, err
	}

	connStr := buildConnString(settings)
	db, err := sql.Open("oracle", connStr)
	if err != nil {
		return nil, fmt.Errorf("opening oracle connection pool: %w", err)
	}
	db.SetMaxOpenConns(settings.MaxOpenConns)
	db.SetMaxIdleConns(settings.MaxIdleConns)
	db.SetConnMaxLifetime(settings.ConnMaxLifetime())
	db.SetConnMaxIdleTime(settings.ConnMaxIdleTime())

	d := &Datasource{
		settings: settings,
		uid:      dsis.UID,
		db:       db,
		limiter:  newConcurrencyLimiter(settings.MaxConcurrentQueries),
		inflight: newInflightGroup(),
		interval: newIntervalTracker(1024),
		logger:   log.DefaultLogger.With("dsUID", dsis.UID),
	}
	if settings.CacheEnabled {
		d.cache = newQueryCache(settings.CacheTTL(), 128)
	}
	return d, nil
}

// buildConnString builds the go-ora connection URL. The result contains the
// password and must never be logged.
func buildConnString(s *models.Settings) string {
	opts := map[string]string{}
	service := s.ServiceName
	if s.ConnectionType == models.ConnectionSID {
		service = ""
		opts["SID"] = s.SID
	}
	return go_ora.BuildUrl(s.Host, s.Port, service, s.User, s.Password, opts)
}

// Dispose closes the connection pool when the datasource is deleted or
// reconfigured.
func (d *Datasource) Dispose() {
	if d.db != nil {
		if err := d.db.Close(); err != nil {
			d.logger.Warn("closing connection pool", "error", err)
		}
	}
}

type queryModel struct {
	RawSQL              string `json:"rawSql"`
	Format              string `json:"format"`
	TimeColumn          string `json:"timeColumn"`
	MetricColumn        string `json:"metricColumn"`
	RowLimit            int    `json:"rowLimit"`
	QueryTimeoutSeconds int    `json:"queryTimeoutSeconds"`
}

// QueryData executes every query independently: one failing query does not
// discard the results of the others (partial failure support). Alert queries
// go through this same path and get the same protections.
func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	response := backend.NewQueryDataResponse()
	for _, q := range req.Queries {
		response.Responses[q.RefID] = d.query(ctx, q)
	}
	return response, nil
}

func (d *Datasource) query(ctx context.Context, q backend.DataQuery) backend.DataResponse {
	m := getMetrics()

	var qm queryModel
	if err := json.Unmarshal(q.JSON, &qm); err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, fmt.Sprintf("invalid query model: %v", err))
	}
	if strings.TrimSpace(qm.RawSQL) == "" {
		return backend.DataResponse{} // empty query — nothing to do
	}

	// 1. Read-only validation before anything touches the database.
	if err := validateReadOnly(qm.RawSQL); err != nil {
		m.errorsTotal.WithLabelValues(d.uid, "validation").Inc()
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}

	// 2. Macro expansion: time values become bind variables.
	expanded, binds, err := expandMacros(qm.RawSQL, q.TimeRange.From, q.TimeRange.To)
	if err != nil {
		m.errorsTotal.WithLabelValues(d.uid, "validation").Inc()
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}

	// 3. Effective limits: query overrides can only tighten, never exceed,
	// the datasource configuration.
	rowLimit := d.settings.DefaultRowLimit
	if qm.RowLimit > 0 {
		rowLimit = qm.RowLimit
	}
	if rowLimit > models.AbsoluteMaxRowLimit {
		rowLimit = models.AbsoluteMaxRowLimit
	}
	timeout := d.settings.QueryTimeout()
	if qm.QueryTimeoutSeconds > 0 {
		override := time.Duration(qm.QueryTimeoutSeconds) * time.Second
		if override < timeout {
			timeout = override
		}
	}

	finalSQL := applyRowLimit(expanded, rowLimit)

	format := qm.Format
	if format == "" {
		format = formatTable
	}

	key := queryKey(d.uid, finalSQL, format, rowLimit, q.TimeRange.From, q.TimeRange.To, binds)

	// 4. Refresh-interval guard: warn when the same query re-runs faster
	// than the configured minimum interval.
	tooFast := d.interval.tooSoon(key, d.settings.MinQueryInterval())

	// 5. Optional short-TTL cache.
	if d.cache != nil {
		if resp, ok := d.cache.get(key); ok {
			m.cacheHits.WithLabelValues(d.uid).Inc()
			return resp
		}
		m.cacheMisses.WithLabelValues(d.uid).Inc()
	}

	// 6. Merge identical in-flight queries so a refresh storm results in a
	// single Oracle execution.
	resp, deduped := d.inflight.do(ctx, key, timeout, func(execCtx context.Context) backend.DataResponse {
		return d.execute(execCtx, finalSQL, binds, rowLimit, format, qm, q.RefID)
	})
	if deduped {
		m.dedupedTotal.WithLabelValues(d.uid).Inc()
	}

	if d.cache != nil && !deduped {
		d.cache.put(key, resp)
	}

	// Deduplicated calls caused no extra Oracle load, so only the
	// initiating execution earns the refresh-rate warning.
	if tooFast && !deduped && resp.Error == nil {
		addNotice(&resp, data.NoticeSeverityWarning, fmt.Sprintf(
			"This query ran again within %s. Consider a dashboard refresh interval of at least %s to reduce Oracle load.",
			d.settings.MinQueryInterval(), d.settings.MinQueryInterval()))
	}
	return resp
}

// execute runs the SQL against Oracle with a context timeout, streams rows
// into a frame and records metrics. SQL text and bind values are never
// logged.
func (d *Datasource) execute(ctx context.Context, sqlText string, binds []interface{}, rowLimit int, format string, qm queryModel, refID string) backend.DataResponse {
	m := getMetrics()

	if err := d.limiter.acquire(ctx); err != nil {
		if errors.Is(err, errTooManyQueries) {
			m.errorsTotal.WithLabelValues(d.uid, "concurrency_limit").Inc()
			return backend.ErrDataResponse(backend.StatusTooManyRequests, err.Error())
		}
		m.errorsTotal.WithLabelValues(d.uid, "cancelled").Inc()
		return backend.ErrDataResponse(backend.StatusBadRequest, "query cancelled while waiting for a free slot")
	}
	defer d.limiter.release()

	m.activeQueries.WithLabelValues(d.uid).Set(float64(d.limiter.active()))
	m.waitingQueries.WithLabelValues(d.uid).Set(float64(d.limiter.waitingCount()))
	defer func() {
		m.activeQueries.WithLabelValues(d.uid).Set(float64(d.limiter.active()))
		stats := d.db.Stats()
		m.poolOpen.WithLabelValues(d.uid).Set(float64(stats.OpenConnections))
		m.poolIdle.WithLabelValues(d.uid).Set(float64(stats.Idle))
		m.poolInUse.WithLabelValues(d.uid).Set(float64(stats.InUse))
	}()

	start := time.Now()
	m.queriesTotal.WithLabelValues(d.uid).Inc()

	rows, err := d.db.QueryContext(ctx, sqlText, binds...)
	if err != nil {
		// Drivers wrap context expiry in their own errors; prefer the
		// context error so timeouts are categorized correctly.
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		return d.failResponse(err, start, refID)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			d.logger.Warn("failed to close rows", "error", err)
		}
	}() // always release the connection back to the pool

	frame, truncated, err := rowsToFrame(rows, rowLimit, refID)
	if err != nil {
		// Context errors surface through rows.Err as driver errors; check ctx.
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		return d.failResponse(err, start, refID)
	}

	if format == formatTimeSeries {
		frame, err = toTimeSeries(frame, qm.TimeColumn, qm.MetricColumn)
		if err != nil {
			m.errorsTotal.WithLabelValues(d.uid, "conversion").Inc()
			return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
		}
	}

	elapsed := time.Since(start)
	rowCount, _ := frame.RowLen()
	m.queryDuration.WithLabelValues(d.uid).Observe(elapsed.Seconds())
	m.rowsReturned.WithLabelValues(d.uid).Add(float64(rowCount))
	if elapsed >= models.SlowQuerySeconds*time.Second {
		m.slowTotal.WithLabelValues(d.uid).Inc()
		d.logger.Warn("slow query detected",
			"refID", refID, "durationMs", elapsed.Milliseconds(), "rows", rowCount)
	}

	resp := backend.DataResponse{Frames: data.Frames{frame}}
	if truncated {
		addNotice(&resp, data.NoticeSeverityInfo, fmt.Sprintf(
			"Result truncated to %d rows. Add filters or aggregate in SQL to narrow the result set.", rowLimit))
	}
	return resp
}

// failResponse categorizes an error, records metrics and logs without SQL or
// bind values.
func (d *Datasource) failResponse(err error, start time.Time, refID string) backend.DataResponse {
	m := getMetrics()
	elapsed := time.Since(start)
	category := categorizeError(err)

	m.errorsTotal.WithLabelValues(d.uid, category).Inc()
	if category == "timeout" {
		m.timeoutsTotal.WithLabelValues(d.uid).Inc()
	}
	d.logger.Error("query failed",
		"refID", refID, "durationMs", elapsed.Milliseconds(), "category", category)

	switch category {
	case "timeout":
		return backend.ErrDataResponse(backend.StatusTimeout,
			"query timed out and was cancelled on the Oracle side; add filters, use an indexed date column, or increase the query timeout")
	case "cancelled":
		return backend.ErrDataResponse(backend.StatusBadRequest, "query was cancelled")
	case "connection":
		return backend.ErrDataResponse(backend.StatusBadGateway,
			fmt.Sprintf("could not reach Oracle: %v", err))
	default:
		return backend.ErrDataResponse(backend.StatusInternal, fmt.Sprintf("query failed: %v", err))
	}
}

func categorizeError(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "ORA-01013"):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		if netErr.Timeout() {
			return "timeout"
		}
		return "connection"
	}
	msg := err.Error()
	if strings.Contains(msg, "ORA-12") || // TNS errors
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "EOF") ||
		errors.Is(err, sql.ErrConnDone) {
		return "connection"
	}
	return "database"
}

// addNotice attaches a notice without mutating shared state. Responses can be
// shared between deduplicated in-flight callers and the cache, so the frame
// slice and the first frame's Meta are copied before modification (fields are
// immutable after creation and stay shared).
func addNotice(resp *backend.DataResponse, severity data.NoticeSeverity, text string) {
	frames := make(data.Frames, len(resp.Frames))
	copy(frames, resp.Frames)
	if len(frames) == 0 {
		frames = data.Frames{data.NewFrame("notice")}
	} else {
		frameCopy := *frames[0]
		meta := data.FrameMeta{}
		if frameCopy.Meta != nil {
			meta = *frameCopy.Meta
			meta.Notices = append([]data.Notice(nil), frameCopy.Meta.Notices...)
		}
		frameCopy.Meta = &meta
		frames[0] = &frameCopy
	}
	frame := frames[0]
	if frame.Meta == nil {
		frame.Meta = &data.FrameMeta{}
	}
	frame.Meta.Notices = append(frame.Meta.Notices, data.Notice{Severity: severity, Text: text})
	resp.Frames = frames
}

// CheckHealth runs a lightweight `SELECT 1 FROM DUAL` on the existing pool
// with a short timeout and bounded, backed-off retries — no connection storm
// on failure.
func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	healthCtx, cancel := context.WithTimeout(ctx, models.DefaultHealthTimeoutSecs*time.Second)
	defer cancel()

	var lastErr error
	backoff := 250 * time.Millisecond
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-healthCtx.Done():
				return &backend.CheckHealthResult{
					Status:  backend.HealthStatusError,
					Message: fmt.Sprintf("health check timed out: %v", lastErr),
				}, nil
			case <-time.After(backoff):
				backoff *= 4 // 250ms, 1s
			}
		}

		var one int
		lastErr = d.db.QueryRowContext(healthCtx, "SELECT 1 FROM DUAL").Scan(&one)
		if lastErr == nil {
			return &backend.CheckHealthResult{
				Status:  backend.HealthStatusOk,
				Message: "Successfully connected to Oracle",
			}, nil
		}
		if categorizeError(lastErr) != "connection" {
			break // don't retry logical errors (bad credentials etc.)
		}
	}

	return &backend.CheckHealthResult{
		Status:  backend.HealthStatusError,
		Message: fmt.Sprintf("connection test failed: %v", lastErr),
	}, nil
}
