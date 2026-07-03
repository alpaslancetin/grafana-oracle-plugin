package plugin

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/custom/oracle/pkg/models"
)

func mockRowsDB(t testing.TB) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, mock
}

func queryFrame(t testing.TB, db *sql.DB, rowLimit int) (*data.Frame, bool) {
	t.Helper()
	rows, err := db.Query("SELECT x")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	frame, truncated, err := rowsToFrame(rows, rowLimit, "A")
	if err != nil {
		t.Fatal(err)
	}
	return frame, truncated
}

func TestRowsToFrameTypeMapping(t *testing.T) {
	db, mock := mockRowsDB(t)
	now := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	cols := []*sqlmock.Column{
		sqlmock.NewColumn("N").OfType("NUMBER", float64(0)).Nullable(true),
		sqlmock.NewColumn("V").OfType("VARCHAR2", "").Nullable(true),
		sqlmock.NewColumn("NV").OfType("NVARCHAR2", "").Nullable(true),
		sqlmock.NewColumn("C").OfType("CHAR", "").Nullable(true),
		sqlmock.NewColumn("D").OfType("DATE", time.Time{}).Nullable(true),
		sqlmock.NewColumn("TS").OfType("TIMESTAMP", time.Time{}).Nullable(true),
		sqlmock.NewColumn("TSTZ").OfType("TIMESTAMP WITH TIME ZONE", time.Time{}).Nullable(true),
		sqlmock.NewColumn("CL").OfType("CLOB", "").Nullable(true),
	}
	r := sqlmock.NewRowsWithColumnDefinition(cols...).
		AddRow(3.14, "text", "ntext", "ch", now, now, now, "clob-content").
		AddRow(nil, nil, nil, nil, nil, nil, nil, nil) // NULL for every type
	mock.ExpectQuery("SELECT x").WillReturnRows(r)

	frame, truncated := queryFrame(t, db, 100)
	if truncated {
		t.Error("unexpected truncation")
	}
	if len(frame.Fields) != 8 {
		t.Fatalf("expected 8 fields, got %d", len(frame.Fields))
	}

	wantTypes := []data.FieldType{
		data.FieldTypeNullableFloat64,
		data.FieldTypeNullableString,
		data.FieldTypeNullableString,
		data.FieldTypeNullableString,
		data.FieldTypeNullableTime,
		data.FieldTypeNullableTime,
		data.FieldTypeNullableTime,
		data.FieldTypeNullableString,
	}
	for i, want := range wantTypes {
		if frame.Fields[i].Type() != want {
			t.Errorf("field %d (%s): got type %v, want %v", i, frame.Fields[i].Name, frame.Fields[i].Type(), want)
		}
		if frame.Fields[i].Len() != 2 {
			t.Errorf("field %d: expected 2 rows", i)
		}
		if _, ok := frame.Fields[i].ConcreteAt(1); ok {
			t.Errorf("field %d: second row must be NULL", i)
		}
	}

	if v, _ := frame.Fields[0].ConcreteAt(0); v.(float64) != 3.14 {
		t.Errorf("NUMBER value mismatch: %v", v)
	}
	if v, _ := frame.Fields[4].ConcreteAt(0); !v.(time.Time).Equal(now) {
		t.Errorf("DATE value mismatch: %v", v)
	}
}

func TestRowsToFrameStopsAtRowLimit(t *testing.T) {
	db, mock := mockRowsDB(t)
	r := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("N").OfType("NUMBER", float64(0)))
	for i := 0; i < 50; i++ {
		r.AddRow(float64(i))
	}
	mock.ExpectQuery("SELECT x").WillReturnRows(r)

	frame, truncated := queryFrame(t, db, 10)
	if !truncated {
		t.Error("expected truncation flag")
	}
	if n, _ := frame.RowLen(); n != 10 {
		t.Errorf("expected 10 rows, got %d", n)
	}
}

func TestRowsToFrameTruncatesLargeCLOB(t *testing.T) {
	db, mock := mockRowsDB(t)
	huge := strings.Repeat("x", models.MaxCLOBBytes+1000)
	r := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("CL").OfType("CLOB", "")).AddRow(huge)
	mock.ExpectQuery("SELECT x").WillReturnRows(r)

	frame, _ := queryFrame(t, db, 10)
	v, ok := frame.Fields[0].ConcreteAt(0)
	if !ok {
		t.Fatal("expected value")
	}
	got := v.(string)
	if len(got) > models.MaxCLOBBytes+64 {
		t.Errorf("CLOB not truncated: len=%d", len(got))
	}
	if !strings.HasSuffix(got, "[truncated]") {
		t.Error("truncated CLOB must be marked")
	}
}

func TestRowsToFrameClosesRows(t *testing.T) {
	db, mock := mockRowsDB(t)
	r := sqlmock.NewRowsWithColumnDefinition(sqlmock.NewColumn("N").OfType("NUMBER", float64(0))).AddRow(1.0)
	mock.ExpectQuery("SELECT x").WillReturnRows(r).RowsWillBeClosed()

	rows, err := db.Query("SELECT x")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := rowsToFrame(rows, 10, "A"); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Errorf("close rows: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("rows not closed / expectations not met: %v", err)
	}
}

func makeTableFrame(n int, withMetric bool) *data.Frame {
	times := make([]*time.Time, n)
	vals := make([]*float64, n)
	metrics := make([]*string, n)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	names := []string{"cpu", "mem"}
	for i := 0; i < n; i++ {
		tv := base.Add(time.Duration(i/2) * time.Minute)
		v := float64(i)
		m := names[i%2]
		times[i] = &tv
		vals[i] = &v
		metrics[i] = &m
	}
	fields := []*data.Field{
		data.NewField("VAL", nil, vals),
		data.NewField("TS", nil, times),
	}
	if withMetric {
		fields = append(fields, data.NewField("HOST", nil, metrics))
	}
	return data.NewFrame("A", fields...)
}

func TestToTimeSeriesRequiresTimeColumn(t *testing.T) {
	frame := makeTableFrame(4, false)
	if _, err := toTimeSeries(frame, "", ""); err == nil {
		t.Error("missing time column must be an error")
	}
	if _, err := toTimeSeries(frame, "NOPE", ""); err == nil {
		t.Error("unknown time column must be an error")
	}
	if _, err := toTimeSeries(frame, "VAL", ""); err == nil {
		t.Error("non-time column must be an error")
	}
}

func TestToTimeSeriesRejectsVarcharTimeColumn(t *testing.T) {
	ts := "2026-01-01 00:00:00"
	val := 1.0
	frame := data.NewFrame("A",
		data.NewField("TS_TEXT", nil, []*string{&ts}),
		data.NewField("VAL", nil, []*float64{&val}),
	)

	_, err := toTimeSeries(frame, "TS_TEXT", "")
	if err == nil {
		t.Fatal("VARCHAR time column must be rejected")
	}
	if !strings.Contains(err.Error(), "not a DATE/TIMESTAMP") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestToTimeSeriesMovesTimeFirst(t *testing.T) {
	frame := makeTableFrame(4, false)
	out, err := toTimeSeries(frame, "ts", "") // case-insensitive
	if err != nil {
		t.Fatal(err)
	}
	if out.Fields[0].Name != "TS" {
		t.Errorf("time field must be first, got %s", out.Fields[0].Name)
	}
}

func TestToTimeSeriesKeepsExtraColumnsWithoutMetric(t *testing.T) {
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	val := 1.0
	status := "ok"
	frame := data.NewFrame("A",
		data.NewField("VAL", nil, []*float64{&val}),
		data.NewField("TS", nil, []*time.Time{&ts}),
		data.NewField("STATUS", nil, []*string{&status}),
	)

	out, err := toTimeSeries(frame, "TS", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Fields) != 3 {
		t.Fatalf("extra columns must not be dropped, got %d fields", len(out.Fields))
	}
	if out.Fields[0].Name != "TS" || out.Fields[1].Name != "VAL" || out.Fields[2].Name != "STATUS" {
		t.Fatalf("unexpected field order: %s, %s, %s", out.Fields[0].Name, out.Fields[1].Name, out.Fields[2].Name)
	}
}

func TestToTimeSeriesSplitsByMetricColumn(t *testing.T) {
	frame := makeTableFrame(8, true)
	out, err := toTimeSeries(frame, "TS", "HOST")
	if err != nil {
		t.Fatal(err)
	}
	// Wide frame: time + one value field per metric value.
	valueFields := 0
	for _, f := range out.Fields {
		if f.Type() == data.FieldTypeNullableFloat64 {
			valueFields++
		}
	}
	if valueFields != 2 {
		t.Errorf("expected 2 series (cpu, mem), got %d value fields", valueFields)
	}
}

func TestToTimeSeriesSortsUnsortedData(t *testing.T) {
	n := 6
	times := make([]*time.Time, n)
	vals := make([]*float64, n)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	order := []int{3, 0, 5, 1, 4, 2}
	for i, o := range order {
		tv := base.Add(time.Duration(o) * time.Minute)
		v := float64(o)
		times[i] = &tv
		vals[i] = &v
	}
	frame := data.NewFrame("A",
		data.NewField("TS", nil, times),
		data.NewField("VAL", nil, vals),
	)
	out, err := toTimeSeries(frame, "TS", "")
	if err != nil {
		t.Fatal(err)
	}
	var prev time.Time
	for i := 0; i < out.Fields[0].Len(); i++ {
		v, _ := out.Fields[0].ConcreteAt(i)
		cur := v.(time.Time)
		if i > 0 && cur.Before(prev) {
			t.Fatal("frame not sorted by time")
		}
		prev = cur
		// values must follow their timestamps
		val, _ := out.Fields[1].ConcreteAt(i)
		if int(val.(float64)) != int(cur.Sub(base)/time.Minute) {
			t.Fatalf("row %d: value %v does not match time %v", i, val, cur)
		}
	}
}

func benchmarkConversion(b *testing.B, rowCount int) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cols := []*sqlmock.Column{
		sqlmock.NewColumn("TS").OfType("TIMESTAMP", time.Time{}),
		sqlmock.NewColumn("VAL").OfType("NUMBER", float64(0)),
		sqlmock.NewColumn("NAME").OfType("VARCHAR2", ""),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		db, mock, err := sqlmock.New()
		if err != nil {
			b.Fatal(err)
		}
		r := sqlmock.NewRowsWithColumnDefinition(cols...)
		for j := 0; j < rowCount; j++ {
			r.AddRow(base.Add(time.Duration(j)*time.Second), float64(j), fmt.Sprintf("row-%d", j%10))
		}
		mock.ExpectQuery("SELECT x").WillReturnRows(r)
		rows, err := db.Query("SELECT x")
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()

		if _, _, err := rowsToFrame(rows, rowCount, "A"); err != nil {
			b.Fatal(err)
		}

		b.StopTimer()
		_ = rows.Close()
		_ = db.Close()
		b.StartTimer()
	}
}

func BenchmarkFrameConversion1000(b *testing.B)  { benchmarkConversion(b, 1000) }
func BenchmarkFrameConversion5000(b *testing.B)  { benchmarkConversion(b, 5000) }
func BenchmarkFrameConversion10000(b *testing.B) { benchmarkConversion(b, 10000) }
