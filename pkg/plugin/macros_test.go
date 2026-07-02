package plugin

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

var (
	tFrom = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tTo   = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
)

func TestExpandTimeFilter(t *testing.T) {
	out, binds, err := expandMacros("SELECT * FROM logs WHERE $__timeFilter(created_at)", tFrom, tTo)
	if err != nil {
		t.Fatal(err)
	}
	want := "SELECT * FROM logs WHERE created_at >= :grafana_from AND created_at <= :grafana_to"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
	if len(binds) != 2 {
		t.Fatalf("expected 2 binds, got %d", len(binds))
	}
	from := binds[0].(sql.NamedArg)
	to := binds[1].(sql.NamedArg)
	if from.Name != "grafana_from" || !from.Value.(time.Time).Equal(tFrom) {
		t.Errorf("bad from bind: %+v", from)
	}
	if to.Name != "grafana_to" || !to.Value.(time.Time).Equal(tTo) {
		t.Errorf("bad to bind: %+v", to)
	}
}

func TestExpandTimeFromTo(t *testing.T) {
	out, binds, err := expandMacros("SELECT * FROM t WHERE a >= $__timeFrom() AND a < $__timeTo()", tFrom, tTo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, ":grafana_from") || !strings.Contains(out, ":grafana_to") {
		t.Errorf("macros not expanded: %q", out)
	}
	if len(binds) != 2 {
		t.Fatalf("expected 2 binds, got %d", len(binds))
	}
}

func TestExpandOnlyFrom(t *testing.T) {
	_, binds, err := expandMacros("SELECT 1 FROM t WHERE a > $__timeFrom()", tFrom, tTo)
	if err != nil {
		t.Fatal(err)
	}
	if len(binds) != 1 {
		t.Fatalf("expected 1 bind when only $__timeFrom used, got %d", len(binds))
	}
}

func TestExpandNoMacros(t *testing.T) {
	out, binds, err := expandMacros("SELECT 1 FROM DUAL", tFrom, tTo)
	if err != nil {
		t.Fatal(err)
	}
	if out != "SELECT 1 FROM DUAL" || len(binds) != 0 {
		t.Errorf("query without macros must be unchanged and bind-free, got %q with %d binds", out, len(binds))
	}
}

func TestTimeFilterIdentifierValidation(t *testing.T) {
	valid := []string{"created_at", "t.created_at", "schema1.t.created_at", "COL_1", "c$x", "c#y"}
	for _, id := range valid {
		if _, _, err := expandMacros("SELECT 1 FROM t WHERE $__timeFilter("+id+")", tFrom, tTo); err != nil {
			t.Errorf("identifier %q should be valid: %v", id, err)
		}
	}
	invalid := []string{
		"",                        // missing
		"1col",                    // starts with digit
		"col; DROP TABLE t",       // injection attempt
		"col--",                   // comment
		"a.b.c.d",                 // too many parts
		"col '",                   // quote
		"TO_DATE(x)",              // expression
	}
	for _, id := range invalid {
		if _, _, err := expandMacros("SELECT 1 FROM t WHERE $__timeFilter("+id+")", tFrom, tTo); err == nil {
			t.Errorf("identifier %q should be rejected", id)
		}
	}
}

func TestApplyRowLimitWraps(t *testing.T) {
	out := applyRowLimit("SELECT a FROM t", 500)
	want := "SELECT * FROM (SELECT a FROM t) FETCH FIRST 500 ROWS ONLY"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestApplyRowLimitSkipsWhenAlreadyLimited(t *testing.T) {
	q1 := "SELECT a FROM t FETCH FIRST 10 ROWS ONLY"
	if out := applyRowLimit(q1, 500); out != q1 {
		t.Errorf("query with FETCH FIRST must not be wrapped, got %q", out)
	}
	q2 := "SELECT a FROM t WHERE ROWNUM <= 10"
	if out := applyRowLimit(q2, 500); out != q2 {
		t.Errorf("query with ROWNUM must not be wrapped, got %q", out)
	}
}

func BenchmarkExpandMacros(b *testing.B) {
	q := "SELECT ts, val FROM metrics WHERE $__timeFilter(ts) AND host = 'x' AND a > $__timeFrom()"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, _, err := expandMacros(q, tFrom, tTo); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkValidateReadOnly(b *testing.B) {
	q := "WITH t AS (SELECT ts, val FROM metrics WHERE ts > SYSDATE - 1) SELECT * FROM t WHERE val > 10 ORDER BY ts"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := validateReadOnly(q); err != nil {
			b.Fatal(err)
		}
	}
}
