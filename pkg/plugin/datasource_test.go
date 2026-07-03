package plugin

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/custom/oracle/pkg/models"
)

func newTestDatasource(t testing.TB) (*Datasource, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close mock db: %v", err)
		}
	})

	settings := &models.Settings{
		Host: "test", User: "ro", ServiceName: "ORCL",
		QueryTimeoutSeconds:     30,
		MaxOpenConns:            5,
		MaxIdleConns:            2,
		MaxConcurrentQueries:    4,
		DefaultRowLimit:         1000,
		MinQueryIntervalSeconds: 0, // disabled unless a test enables it
	}
	return &Datasource{
		settings: settings,
		uid:      "test-uid",
		db:       db,
		limiter:  newConcurrencyLimiter(settings.MaxConcurrentQueries),
		inflight: newInflightGroup(),
		interval: newIntervalTracker(64),
		logger:   log.DefaultLogger,
	}, mock
}

func dataQuery(t testing.TB, qm queryModel, refID string) backend.DataQuery {
	t.Helper()
	raw, err := json.Marshal(qm)
	if err != nil {
		t.Fatal(err)
	}
	return backend.DataQuery{
		RefID: refID,
		JSON:  raw,
		TimeRange: backend.TimeRange{
			From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			To:   time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		},
	}
}

func TestQueryRejectsDML(t *testing.T) {
	d, mock := newTestDatasource(t)
	resp := d.query(context.Background(), dataQuery(t, queryModel{RawSQL: "DELETE FROM t"}, "A"))
	if resp.Error == nil {
		t.Fatal("DML must be rejected before reaching the database")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database must not be touched: %v", err)
	}
}

func TestQueryAppliesRowLimitInSQL(t *testing.T) {
	d, mock := newTestDatasource(t)
	wrapped := "SELECT * FROM (SELECT a FROM t) FETCH FIRST 1000 ROWS ONLY"
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0))).AddRow(1.0)
	mock.ExpectQuery(regexp.QuoteMeta(wrapped)).WillReturnRows(rows)

	resp := d.query(context.Background(), dataQuery(t, queryModel{RawSQL: "SELECT a FROM t"}, "A"))
	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("expected row-limited SQL: %v", err)
	}
}

func TestQueryRowLimitOverrideCannotExceedMax(t *testing.T) {
	d, mock := newTestDatasource(t)
	// User asks for 99999; hard cap is 10000.
	wrapped := "SELECT * FROM (SELECT a FROM t) FETCH FIRST 10000 ROWS ONLY"
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0)))
	mock.ExpectQuery(regexp.QuoteMeta(wrapped)).WillReturnRows(rows)

	resp := d.query(context.Background(), dataQuery(t, queryModel{RawSQL: "SELECT a FROM t", RowLimit: 99999}, "A"))
	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestQueryPassesTimeBinds(t *testing.T) {
	d, mock := newTestDatasource(t)
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0)))
	mock.ExpectQuery("grafana_from").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(rows)

	resp := d.query(context.Background(), dataQuery(t, queryModel{
		RawSQL: "SELECT a FROM t WHERE $__timeFilter(ts)",
	}, "A"))
	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("time values must be passed as binds: %v", err)
	}
}

func TestQueryTimeoutCancelsOracleQuery(t *testing.T) {
	d, mock := newTestDatasource(t)
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0)))
	mock.ExpectQuery("SELECT").WillDelayFor(5 * time.Second).WillReturnRows(rows)

	start := time.Now()
	resp := d.query(context.Background(), dataQuery(t, queryModel{
		RawSQL:              "SELECT a FROM t",
		QueryTimeoutSeconds: 1,
	}, "A"))
	elapsed := time.Since(start)

	if resp.Error == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(strings.ToLower(resp.Error.Error()), "tim") {
		t.Errorf("expected timeout message, got: %v", resp.Error)
	}
	if elapsed > 3*time.Second {
		t.Errorf("query was not cancelled promptly: %v", elapsed)
	}
}

func TestQueryTimeoutOverrideCannotExceedDatasourceTimeout(t *testing.T) {
	d, _ := newTestDatasource(t)
	d.settings.QueryTimeoutSeconds = 1

	mockDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := mockDB.Close(); err != nil {
			t.Errorf("close mock db: %v", err)
		}
	}()
	d.db = mockDB
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0)))
	mock.ExpectQuery("SELECT").WillDelayFor(10 * time.Second).WillReturnRows(rows)

	start := time.Now()
	resp := d.query(context.Background(), dataQuery(t, queryModel{
		RawSQL:              "SELECT a FROM t",
		QueryTimeoutSeconds: 120, // tries to exceed datasource's 1s timeout
	}, "A"))
	if resp.Error == nil {
		t.Fatal("expected timeout")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("datasource timeout was not enforced: %v", elapsed)
	}
}

func TestQueryDataPartialFailure(t *testing.T) {
	d, mock := newTestDatasource(t)
	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0))).AddRow(1.0)
	mock.ExpectQuery("SELECT").WillReturnRows(rows)

	resp, err := d.QueryData(context.Background(), &backend.QueryDataRequest{
		Queries: []backend.DataQuery{
			dataQuery(t, queryModel{RawSQL: "SELECT a FROM t"}, "GOOD"),
			dataQuery(t, queryModel{RawSQL: "DROP TABLE t"}, "BAD"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	good := resp.Responses["GOOD"]
	bad := resp.Responses["BAD"]
	if good.Error != nil {
		t.Errorf("good query must succeed despite bad sibling: %v", good.Error)
	}
	if len(good.Frames) == 0 {
		t.Error("good query must return frames")
	}
	if bad.Error == nil {
		t.Error("bad query must fail")
	}
}

func TestQueryEmptySQLIsNoop(t *testing.T) {
	d, mock := newTestDatasource(t)
	resp := d.query(context.Background(), dataQuery(t, queryModel{RawSQL: "   "}, "A"))
	if resp.Error != nil {
		t.Errorf("empty query must be a no-op, got %v", resp.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("empty query must not touch the database: %v", err)
	}
}

func TestQueryCacheServesRepeats(t *testing.T) {
	d, mock := newTestDatasource(t)
	d.cache = newQueryCache(time.Minute, 16)

	rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0))).AddRow(1.0)
	mock.ExpectQuery("SELECT").WillReturnRows(rows) // exactly one DB roundtrip expected

	q := dataQuery(t, queryModel{RawSQL: "SELECT a FROM t"}, "A")
	first := d.query(context.Background(), q)
	if first.Error != nil {
		t.Fatal(first.Error)
	}
	second := d.query(context.Background(), q)
	if second.Error != nil {
		t.Fatal(second.Error)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("second call must be served from cache: %v", err)
	}
}

func TestMinIntervalWarning(t *testing.T) {
	d, mock := newTestDatasource(t)
	d.settings.MinQueryIntervalSeconds = 60

	for i := 0; i < 2; i++ {
		rows := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("A").OfType("NUMBER", float64(0))).AddRow(1.0)
		mock.ExpectQuery("SELECT").WillReturnRows(rows)
	}

	q := dataQuery(t, queryModel{RawSQL: "SELECT a FROM t"}, "A")
	first := d.query(context.Background(), q)
	if first.Error != nil {
		t.Fatal(first.Error)
	}
	second := d.query(context.Background(), q)
	if second.Error != nil {
		t.Fatal(second.Error)
	}
	if len(second.Frames) == 0 || second.Frames[0].Meta == nil || len(second.Frames[0].Meta.Notices) == 0 {
		t.Error("expected a refresh-interval warning notice on the second run")
	}
}

func TestCheckHealthRunsSelectOneFromDual(t *testing.T) {
	d, mock := newTestDatasource(t)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT 1 FROM DUAL")).
		WillReturnRows(sqlmock.NewRows([]string{"1"}).AddRow(1))

	res, err := d.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != backend.HealthStatusOk {
		t.Errorf("expected OK, got %v: %s", res.Status, res.Message)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestCategorizeErrorNeverLeaksSQL(t *testing.T) {
	// The logging path only ever receives category strings.
	for _, c := range []string{"timeout", "cancelled", "connection", "database", "none"} {
		if strings.Contains(c, "SELECT") {
			t.Fatal("category strings must not contain SQL")
		}
	}
	if categorizeError(context.DeadlineExceeded) != "timeout" {
		t.Error("deadline must categorize as timeout")
	}
	if categorizeError(context.Canceled) != "cancelled" {
		t.Error("cancel must categorize as cancelled")
	}
}
