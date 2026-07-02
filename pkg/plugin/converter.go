package plugin

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/custom/oracle/pkg/models"
)

// Column kinds. Determined once from column metadata; the per-row loop is a
// plain switch with no reflection.
type colKind int

const (
	kindNumber colKind = iota
	kindString
	kindTime
	kindCLOB
)

type colPlan struct {
	name string
	kind colKind
}

// buildColumnPlans inspects column metadata exactly once.
func buildColumnPlans(colTypes []*sql.ColumnType) []colPlan {
	plans := make([]colPlan, len(colTypes))
	for i, ct := range colTypes {
		plans[i] = colPlan{name: ct.Name(), kind: classifyOracleType(ct.DatabaseTypeName())}
	}
	return plans
}

func classifyOracleType(dbType string) colKind {
	t := strings.ToUpper(dbType)
	switch {
	case strings.Contains(t, "CLOB"):
		return kindCLOB
	case t == "NUMBER" || t == "FLOAT" || t == "DOUBLE" || t == "INTEGER" ||
		strings.HasPrefix(t, "BINARY_") || strings.Contains(t, "DECIMAL") ||
		t == "IBFLOAT" || t == "IBDOUBLE":
		return kindNumber
	case t == "DATE" || strings.HasPrefix(t, "TIMESTAMP"):
		return kindTime
	default:
		// VARCHAR2, NVARCHAR2, CHAR, NCHAR, ROWID, RAW, ... — render as text.
		return kindString
	}
}

// rowsToFrame streams sql.Rows into a Grafana DataFrame. Rows are appended
// column-slice by column-slice with no intermediate copy of the full result
// set; scan destinations are allocated once and reused for every row. Reading
// stops at rowLimit even if the database returns more (defense in depth — the
// limit is normally already applied in SQL).
func rowsToFrame(rows *sql.Rows, rowLimit int, refID string) (*data.Frame, bool, error) {
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return nil, false, fmt.Errorf("reading column metadata: %w", err)
	}
	plans := buildColumnPlans(colTypes)
	nCols := len(plans)

	// Pre-size to a sane chunk; append grows amortized after that.
	capHint := rowLimit
	if capHint > 1024 {
		capHint = 1024
	}

	numberCols := make(map[int][]*float64, nCols)
	stringCols := make(map[int][]*string, nCols)
	timeCols := make(map[int][]*time.Time, nCols)

	// Reusable scan destinations — one allocation per column, not per row.
	scanDest := make([]interface{}, nCols)
	numBuf := make([]sql.NullFloat64, nCols)
	strBuf := make([]sql.NullString, nCols)
	timeBuf := make([]sql.NullTime, nCols)

	for i, p := range plans {
		switch p.kind {
		case kindNumber:
			numberCols[i] = make([]*float64, 0, capHint)
			scanDest[i] = &numBuf[i]
		case kindTime:
			timeCols[i] = make([]*time.Time, 0, capHint)
			scanDest[i] = &timeBuf[i]
		default:
			stringCols[i] = make([]*string, 0, capHint)
			scanDest[i] = &strBuf[i]
		}
	}

	rowCount := 0
	truncated := false
	for rows.Next() {
		if rowCount >= rowLimit {
			truncated = true
			break
		}
		if err := rows.Scan(scanDest...); err != nil {
			return nil, false, fmt.Errorf("scanning row %d: %w", rowCount, err)
		}
		for i, p := range plans {
			switch p.kind {
			case kindNumber:
				if numBuf[i].Valid {
					v := numBuf[i].Float64
					numberCols[i] = append(numberCols[i], &v)
				} else {
					numberCols[i] = append(numberCols[i], nil)
				}
			case kindTime:
				if timeBuf[i].Valid {
					v := timeBuf[i].Time
					timeCols[i] = append(timeCols[i], &v)
				} else {
					timeCols[i] = append(timeCols[i], nil)
				}
			case kindCLOB:
				if strBuf[i].Valid {
					v := strBuf[i].String
					if len(v) > models.MaxCLOBBytes {
						v = v[:models.MaxCLOBBytes] + "… [truncated]"
					}
					stringCols[i] = append(stringCols[i], &v)
				} else {
					stringCols[i] = append(stringCols[i], nil)
				}
			default:
				if strBuf[i].Valid {
					v := strBuf[i].String
					stringCols[i] = append(stringCols[i], &v)
				} else {
					stringCols[i] = append(stringCols[i], nil)
				}
			}
		}
		rowCount++
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("iterating rows: %w", err)
	}

	fields := make([]*data.Field, nCols)
	for i, p := range plans {
		switch p.kind {
		case kindNumber:
			fields[i] = data.NewField(p.name, nil, numberCols[i])
		case kindTime:
			fields[i] = data.NewField(p.name, nil, timeCols[i])
		default:
			fields[i] = data.NewField(p.name, nil, stringCols[i])
		}
	}

	frame := data.NewFrame(refID, fields...)
	return frame, truncated, nil
}

// toTimeSeries converts a table frame into a time-series frame. The time
// column is required and moved to the front. If metricColumn is set, the long
// frame is converted to wide so each metric value becomes its own series.
func toTimeSeries(frame *data.Frame, timeColumn, metricColumn string) (*data.Frame, error) {
	if timeColumn == "" {
		return nil, fmt.Errorf("time series format requires a time column")
	}
	timeIdx := -1
	for i, f := range frame.Fields {
		if strings.EqualFold(f.Name, timeColumn) {
			timeIdx = i
			break
		}
	}
	if timeIdx == -1 {
		return nil, fmt.Errorf("time column %q not found in query result", timeColumn)
	}
	if frame.Fields[timeIdx].Type() != data.FieldTypeNullableTime {
		return nil, fmt.Errorf("column %q is not a DATE/TIMESTAMP column", timeColumn)
	}

	// Move time column to index 0 (in place, no data copy).
	if timeIdx != 0 {
		f := frame.Fields[timeIdx]
		copy(frame.Fields[1:timeIdx+1], frame.Fields[0:timeIdx])
		frame.Fields[0] = f
	}

	// Long-to-wide requires ascending time order. Prefer ORDER BY in SQL;
	// sort here only as a fallback.
	if !timeSorted(frame.Fields[0]) {
		sortFrameByTime(frame)
	}

	if metricColumn != "" {
		metricIdx := -1
		for i, f := range frame.Fields {
			if strings.EqualFold(f.Name, metricColumn) {
				metricIdx = i
				break
			}
		}
		if metricIdx == -1 {
			return nil, fmt.Errorf("metric column %q not found in query result", metricColumn)
		}
		if frame.Fields[metricIdx].Type() != data.FieldTypeNullableString {
			return nil, fmt.Errorf("metric column %q must be a text column", metricColumn)
		}
		wide, err := data.LongToWide(frame, &data.FillMissing{Mode: data.FillModeNull})
		if err != nil {
			return nil, fmt.Errorf("converting to time series (add ORDER BY on the time column): %w", err)
		}
		return wide, nil
	}

	frame.Meta = &data.FrameMeta{Type: data.FrameTypeTimeSeriesWide}
	return frame, nil
}

func timeSorted(f *data.Field) bool {
	n := f.Len()
	var prev time.Time
	first := true
	for i := 0; i < n; i++ {
		v, ok := f.ConcreteAt(i)
		if !ok {
			continue
		}
		t := v.(time.Time)
		if !first && t.Before(prev) {
			return false
		}
		prev = t
		first = false
	}
	return true
}

// sortFrameByTime sorts all fields of the frame by the first (time) field.
// It allocates one permutation slice and one temporary field per column.
func sortFrameByTime(frame *data.Frame) {
	n := frame.Fields[0].Len()
	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	timeField := frame.Fields[0]
	sort.SliceStable(perm, func(a, b int) bool {
		va, oka := timeField.ConcreteAt(perm[a])
		vb, okb := timeField.ConcreteAt(perm[b])
		if !oka {
			return okb // nulls first
		}
		if !okb {
			return false
		}
		return va.(time.Time).Before(vb.(time.Time))
	})
	for ci, f := range frame.Fields {
		sorted := data.NewFieldFromFieldType(f.Type(), n)
		sorted.Name = f.Name
		sorted.Labels = f.Labels
		for i := 0; i < n; i++ {
			sorted.Set(i, f.At(perm[i]))
		}
		frame.Fields[ci] = sorted
	}
}
