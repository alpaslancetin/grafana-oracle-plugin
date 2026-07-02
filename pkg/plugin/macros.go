package plugin

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Grafana macro expansion. All time values are passed to Oracle as bind
// variables — never interpolated into the SQL text — so macros cannot be used
// for SQL injection. The only text that is interpolated is the column name of
// $__timeFilter, which must pass a strict identifier whitelist.

const (
	bindFrom = "grafana_from"
	bindTo   = "grafana_to"
)

var macroRe = regexp.MustCompile(`\$__(timeFilter|timeFrom|timeTo)(?:\(([^)]*)\))?`)

// identRe allows plain Oracle identifiers, optionally schema-qualified:
// col, table.col, schema.table.col. Quoted identifiers and expressions are
// rejected on purpose.
var identRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_$#]*(\.[A-Za-z][A-Za-z0-9_$#]*){0,2}$`)

// expandMacros rewrites Grafana macros into Oracle SQL with named bind
// placeholders and returns the bind arguments to pass alongside the query.
func expandMacros(sqlText string, from, to time.Time) (string, []interface{}, error) {
	var (
		usesFrom bool
		usesTo   bool
		expandErr error
	)

	out := macroRe.ReplaceAllStringFunc(sqlText, func(m string) string {
		if expandErr != nil {
			return m
		}
		groups := macroRe.FindStringSubmatch(m)
		name, arg := groups[1], strings.TrimSpace(groups[2])
		switch name {
		case "timeFilter":
			if arg == "" {
				expandErr = fmt.Errorf("$__timeFilter requires a column argument, e.g. $__timeFilter(created_at)")
				return m
			}
			if !identRe.MatchString(arg) {
				expandErr = fmt.Errorf("$__timeFilter column %q is not a valid identifier", arg)
				return m
			}
			usesFrom, usesTo = true, true
			return fmt.Sprintf("%s >= :%s AND %s <= :%s", arg, bindFrom, arg, bindTo)
		case "timeFrom":
			usesFrom = true
			return ":" + bindFrom
		case "timeTo":
			usesTo = true
			return ":" + bindTo
		}
		return m
	})
	if expandErr != nil {
		return "", nil, expandErr
	}

	var binds []interface{}
	if usesFrom {
		binds = append(binds, sql.Named(bindFrom, from.UTC()))
	}
	if usesTo {
		binds = append(binds, sql.Named(bindTo, to.UTC()))
	}
	return out, binds, nil
}

// applyRowLimit wraps the query with an Oracle-side row limit unless the user
// already limits rows via FETCH FIRST/NEXT or ROWNUM. The limit value is an
// integer that has already been clamped by the caller, so interpolating it is
// safe (FETCH FIRST does not reliably accept bind variables on all Oracle
// versions/drivers).
func applyRowLimit(sqlText string, limit int) string {
	if containsRowLimitClause(sqlText) {
		return sqlText
	}
	trimmed := strings.TrimSpace(sqlText)
	return fmt.Sprintf("SELECT * FROM (%s) FETCH FIRST %d ROWS ONLY", trimmed, limit)
}
