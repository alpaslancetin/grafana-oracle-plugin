import React, { ChangeEvent } from 'react';
import { Alert, CodeEditor, Combobox, ComboboxOption, InlineField, InlineFieldRow, Input } from '@grafana/ui';
import { QueryEditorProps } from '@grafana/data';
import { DataSource } from '../datasource';
import {
  MAX_QUERY_TIMEOUT_SECONDS,
  MAX_ROW_LIMIT,
  OracleDataSourceOptions,
  OracleQuery,
  QueryFormat,
} from '../types';

type Props = QueryEditorProps<DataSource, OracleQuery, OracleDataSourceOptions>;

const formats: Array<ComboboxOption<QueryFormat>> = [
  { label: 'Table', value: 'table' },
  { label: 'Time series', value: 'timeseries' },
];

/**
 * The editor never triggers query execution itself: queries run only when the
 * user presses the panel's Run/Refresh button. This prevents keystroke- or
 * blur-triggered load on Oracle.
 */
export function QueryEditor({ query, onChange, datasource }: Props) {
  const format = query.format ?? 'table';
  const dsTimeout = datasource.instanceSettings?.jsonData?.queryTimeoutSeconds ?? 30;

  const onNumber =
    (key: 'rowLimit' | 'queryTimeoutSeconds', max: number) => (event: ChangeEvent<HTMLInputElement>) => {
      const raw = parseInt(event.target.value, 10);
      let value: number | undefined = isNaN(raw) ? undefined : raw;
      if (value !== undefined && value > max) {
        value = max;
      }
      onChange({ ...query, [key]: value });
    };

  return (
    <div>
      <CodeEditor
        aria-label="SQL editor"
        language="sql"
        height="180px"
        value={query.rawSql ?? ''}
        showMiniMap={false}
        showLineNumbers={true}
        onBlur={(rawSql) => onChange({ ...query, rawSql })}
        onSave={(rawSql) => onChange({ ...query, rawSql })}
      />
      <InlineFieldRow>
        <InlineField label="Format" labelWidth={20}>
          <Combobox
            id="oracle-format"
            options={formats}
            value={format}
            width={24}
            onChange={(v) => onChange({ ...query, format: v.value })}
          />
        </InlineField>
        {format === 'timeseries' && (
          <>
            <InlineField label="Time column" labelWidth={20} required tooltip="DATE/TIMESTAMP column, ideally indexed">
              <Input
                id="oracle-time-column"
                value={query.timeColumn ?? ''}
                placeholder="e.g. CREATED_AT"
                width={24}
                onChange={(e: ChangeEvent<HTMLInputElement>) => onChange({ ...query, timeColumn: e.target.value })}
              />
            </InlineField>
            <InlineField label="Metric column" labelWidth={20} tooltip="Optional text column used to split series">
              <Input
                id="oracle-metric-column"
                value={query.metricColumn ?? ''}
                placeholder="optional"
                width={24}
                onChange={(e: ChangeEvent<HTMLInputElement>) => onChange({ ...query, metricColumn: e.target.value })}
              />
            </InlineField>
          </>
        )}
      </InlineFieldRow>
      <InlineFieldRow>
        <InlineField
          label="Row limit"
          labelWidth={20}
          tooltip={`Applied on the Oracle side. Cannot exceed the datasource maximum (${MAX_ROW_LIMIT}).`}
        >
          <Input
            id="oracle-query-row-limit"
            type="number"
            placeholder="datasource default"
            value={query.rowLimit ?? ''}
            width={24}
            onChange={onNumber('rowLimit', MAX_ROW_LIMIT)}
          />
        </InlineField>
        <InlineField
          label="Timeout override (s)"
          labelWidth={20}
          tooltip={`Can only lower the datasource timeout (${dsTimeout}s, absolute max ${MAX_QUERY_TIMEOUT_SECONDS}s).`}
        >
          <Input
            id="oracle-query-timeout"
            type="number"
            placeholder={String(dsTimeout)}
            value={query.queryTimeoutSeconds ?? ''}
            width={24}
            onChange={onNumber('queryTimeoutSeconds', MAX_QUERY_TIMEOUT_SECONDS)}
          />
        </InlineField>
      </InlineFieldRow>
      <Alert severity="info" title="Keep Oracle happy">
        Filter on an indexed date column with $__timeFilter(column), avoid wide time ranges and SELECT *, and add WHERE
        filters so the database does the heavy lifting. The query runs only when you press Run/Refresh.
      </Alert>
    </div>
  );
}
