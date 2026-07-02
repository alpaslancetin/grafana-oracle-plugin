package plugin

import (
	"strings"
	"testing"
)

func TestValidateReadOnlyAllowsSelectAndWith(t *testing.T) {
	valid := []string{
		"SELECT 1 FROM DUAL",
		"select * from logs where created_at > sysdate - 1",
		"WITH t AS (SELECT 1 n FROM DUAL) SELECT n FROM t",
		"  \n\t SELECT col FROM tab",
		"-- leading comment\nSELECT 1 FROM DUAL",
		"/* block */ SELECT 1 FROM DUAL",
		"SELECT 'insert into x' AS txt FROM DUAL",           // keyword inside string literal
		"SELECT \"UPDATE\" FROM t",                          // keyword as quoted identifier
		"SELECT last_update, deleted_flag FROM t",           // keyword as identifier substring
		"SELECT updated_at FROM t WHERE name = 'O''Brien'",  // escaped quote
		"SELECT count(*) FROM t GROUP BY x",
	}
	for _, q := range valid {
		if err := validateReadOnly(q); err != nil {
			t.Errorf("expected valid, got error for %q: %v", q, err)
		}
	}
}

func TestValidateReadOnlyBlocksDMLAndDDL(t *testing.T) {
	invalid := []string{
		"INSERT INTO t VALUES (1)",
		"insert into t values (1)",
		"UPDATE t SET a = 1",
		"DELETE FROM t",
		"MERGE INTO t USING s ON (1=1)",
		"ALTER TABLE t ADD c NUMBER",
		"DROP TABLE t",
		"CREATE TABLE t (c NUMBER)",
		"TRUNCATE TABLE t",
		"GRANT SELECT ON t TO u",
		"REVOKE SELECT ON t FROM u",
		"BEGIN NULL; END;",
		"DECLARE x NUMBER; BEGIN NULL; END;",
		"CALL proc()",
		"EXEC proc",
		"EXECUTE IMMEDIATE 'drop table t'",
	}
	for _, q := range invalid {
		if err := validateReadOnly(q); err == nil {
			t.Errorf("expected error for %q, got nil", q)
		}
	}
}

func TestValidateReadOnlyBlocksEmbeddedKeywords(t *testing.T) {
	invalid := []string{
		"SELECT * FROM t FOR UPDATE",                     // row locking
		"SELECT * FROM t WHERE 1=1 LOCK TABLE t",         // nonsense but has LOCK
		"WITH x AS (SELECT 1 FROM DUAL) DELETE FROM t",   // WITH followed by DML
	}
	for _, q := range invalid {
		if err := validateReadOnly(q); err == nil {
			t.Errorf("expected error for %q, got nil", q)
		}
	}
}

func TestValidateReadOnlyBlocksMultipleStatements(t *testing.T) {
	invalid := []string{
		"SELECT 1 FROM DUAL; DROP TABLE t",
		"SELECT 1 FROM DUAL;",
		"SELECT 1 FROM DUAL ; SELECT 2 FROM DUAL",
	}
	for _, q := range invalid {
		err := validateReadOnly(q)
		if err == nil {
			t.Errorf("expected error for %q, got nil", q)
			continue
		}
		if !strings.Contains(err.Error(), ";") {
			t.Errorf("expected semicolon error for %q, got: %v", q, err)
		}
	}
	// Semicolon inside a string literal is data, not a statement separator.
	if err := validateReadOnly("SELECT 'a;b' FROM DUAL"); err != nil {
		t.Errorf("semicolon inside literal should be allowed: %v", err)
	}
}

func TestValidateReadOnlyCommentTricks(t *testing.T) {
	// A query that is only a comment must be rejected.
	if err := validateReadOnly("/* SELECT 1 FROM DUAL */"); err == nil {
		t.Error("comment-only query must be rejected")
	}
	if err := validateReadOnly("-- SELECT 1"); err == nil {
		t.Error("comment-only query must be rejected")
	}
	// DML after a comment must be caught.
	if err := validateReadOnly("/* harmless */ DROP TABLE t"); err == nil {
		t.Error("DDL after comment must be rejected")
	}
	// Statement separator hidden after a line comment on the next line.
	if err := validateReadOnly("SELECT 1 FROM DUAL -- x\n; DELETE FROM t"); err == nil {
		t.Error("semicolon after comment must be rejected")
	}
	// Unterminated constructs are rejected.
	if err := validateReadOnly("SELECT 'unterminated FROM DUAL"); err == nil {
		t.Error("unterminated literal must be rejected")
	}
	if err := validateReadOnly("SELECT 1 /* unterminated"); err == nil {
		t.Error("unterminated block comment must be rejected")
	}
}

func TestValidateReadOnlyEmpty(t *testing.T) {
	for _, q := range []string{"", "   ", "\n\t", "/* only comment */"} {
		if err := validateReadOnly(q); err == nil {
			t.Errorf("expected error for empty query %q", q)
		}
	}
}

func TestContainsRowLimitClause(t *testing.T) {
	cases := map[string]bool{
		"SELECT * FROM t FETCH FIRST 10 ROWS ONLY":           true,
		"SELECT * FROM t OFFSET 5 ROWS FETCH NEXT 10 ROWS ONLY": true,
		"SELECT * FROM t WHERE ROWNUM <= 10":                 true,
		"SELECT * FROM t":                                    false,
		"SELECT 'fetch first' FROM t":                        false, // inside literal
		"SELECT rownum_col FROM t":                           false, // identifier, not ROWNUM
	}
	for q, want := range cases {
		if got := containsRowLimitClause(q); got != want {
			t.Errorf("containsRowLimitClause(%q) = %v, want %v", q, got, want)
		}
	}
}
