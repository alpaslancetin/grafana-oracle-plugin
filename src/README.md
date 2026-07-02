# Oracle Data Source

Read-only Oracle data source for Grafana, designed to keep database load low.

## Highlights

- Only `SELECT` / `WITH` statements are accepted; DML, DDL, PL/SQL, `FOR UPDATE`,
  multiple statements and `;` are rejected before reaching the database.
- Row limits are applied on the Oracle side (`FETCH FIRST n ROWS ONLY`, default 1 000,
  hard max 10 000).
- Context-based query timeouts (default 30 s, max 120 s) cancel the Oracle query too.
- Small bounded connection pool per datasource, closed on reconfiguration.
- Concurrency limit with fail-fast behavior, duplicate in-flight query merging, and an
  optional short-TTL result cache.
- `$__timeFilter(column)`, `$__timeFrom()` and `$__timeTo()` macros expand to Oracle
  bind variables — no value interpolation.
- Passwords are stored in `secureJsonData` only; SQL text and credentials are never
  logged or exported in metrics.

## Recommended setup

Use a dedicated **read-only** Oracle account with `SELECT` grants limited to the tables
Grafana needs, make sure the columns used with `$__timeFilter` are indexed, avoid wide
time ranges and `SELECT *`, and keep dashboard refresh intervals at or above the
configured minimum query interval. The plugin bounds the damage of expensive SQL — it
cannot make a badly written query cheap.

## Example

```sql
SELECT sample_time, metric_name, value
FROM   app_metrics
WHERE  $__timeFilter(sample_time)
ORDER  BY sample_time
```

Set format to **Time series**, time column `SAMPLE_TIME`, metric column `METRIC_NAME`.
