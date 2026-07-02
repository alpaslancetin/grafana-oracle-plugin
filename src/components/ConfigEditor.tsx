import React, { ChangeEvent } from 'react';
import { Combobox, ComboboxOption, FieldSet, InlineField, InlineSwitch, Input, SecretInput } from '@grafana/ui';
import { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import {
  ConnectionType,
  MAX_CACHE_TTL_SECONDS,
  MAX_OPEN_CONNS,
  MAX_QUERY_TIMEOUT_SECONDS,
  MAX_ROW_LIMIT,
  OracleDataSourceOptions,
  OracleSecureJsonData,
} from '../types';

interface Props extends DataSourcePluginOptionsEditorProps<OracleDataSourceOptions, OracleSecureJsonData> {}

const connectionTypes: Array<ComboboxOption<ConnectionType>> = [
  { label: 'Service Name', value: 'service' },
  { label: 'SID', value: 'sid' },
];

const CONNECTION_LABEL_WIDTH = 18;
const WIDE_LABEL_WIDTH = 18;
const INPUT_WIDTH = 28;

export function ConfigEditor(props: Props) {
  const { onOptionsChange, options } = props;
  const { jsonData, secureJsonFields, secureJsonData } = options;

  const updateJson = (patch: Partial<OracleDataSourceOptions>) => {
    onOptionsChange({ ...options, jsonData: { ...jsonData, ...patch } });
  };

  const numberHandler =
    (key: keyof OracleDataSourceOptions, max?: number) => (event: ChangeEvent<HTMLInputElement>) => {
      const raw = parseInt(event.target.value, 10);
      let value: number | undefined = isNaN(raw) ? undefined : raw;
      if (value !== undefined && max !== undefined && value > max) {
        value = max;
      }
      if (value !== undefined && value < 0) {
        value = 0;
      }
      updateJson({ [key]: value });
    };

  const onPasswordChange = (event: ChangeEvent<HTMLInputElement>) => {
    onOptionsChange({ ...options, secureJsonData: { password: event.target.value } });
  };

  const onResetPassword = () => {
    onOptionsChange({
      ...options,
      secureJsonFields: { ...secureJsonFields, password: false },
      secureJsonData: { ...secureJsonData, password: '' },
    });
  };

  const connectionType = jsonData.connectionType ?? 'service';

  return (
    <>
      <FieldSet label="Connection">
        <InlineField label="Host" labelWidth={CONNECTION_LABEL_WIDTH} required interactive tooltip="Oracle server hostname or IP">
          <Input
            id="oracle-host"
            value={jsonData.host ?? ''}
            placeholder="oracle.example.com"
            width={INPUT_WIDTH}
            onChange={(e: ChangeEvent<HTMLInputElement>) => updateJson({ host: e.target.value })}
          />
        </InlineField>
        <InlineField label="Port" labelWidth={CONNECTION_LABEL_WIDTH} tooltip="Default 1521">
          <Input
            id="oracle-port"
            type="number"
            value={jsonData.port ?? 1521}
            width={INPUT_WIDTH}
            onChange={numberHandler('port', 65535)}
          />
        </InlineField>
        <InlineField label="Connect using" labelWidth={CONNECTION_LABEL_WIDTH}>
          <Combobox
            id="oracle-connection-type"
            options={connectionTypes}
            value={connectionType}
            width={INPUT_WIDTH}
            onChange={(v) => updateJson({ connectionType: v.value })}
          />
        </InlineField>
        {connectionType === 'service' ? (
          <InlineField label="Service Name" labelWidth={CONNECTION_LABEL_WIDTH} required>
            <Input
              id="oracle-service-name"
              value={jsonData.serviceName ?? ''}
              placeholder="ORCLPDB1"
              width={INPUT_WIDTH}
              onChange={(e: ChangeEvent<HTMLInputElement>) => updateJson({ serviceName: e.target.value })}
            />
          </InlineField>
        ) : (
          <InlineField label="SID" labelWidth={CONNECTION_LABEL_WIDTH} required>
            <Input
              id="oracle-sid"
              value={jsonData.sid ?? ''}
              placeholder="ORCL"
              width={INPUT_WIDTH}
              onChange={(e: ChangeEvent<HTMLInputElement>) => updateJson({ sid: e.target.value })}
            />
          </InlineField>
        )}
        <InlineField
          label="Username"
          labelWidth={CONNECTION_LABEL_WIDTH}
          required
          interactive
          tooltip="Use a dedicated READ-ONLY Oracle user with access limited to the tables you need"
        >
          <Input
            id="oracle-user"
            value={jsonData.user ?? ''}
            placeholder="grafana_ro"
            width={INPUT_WIDTH}
            onChange={(e: ChangeEvent<HTMLInputElement>) => updateJson({ user: e.target.value })}
          />
        </InlineField>
        <InlineField label="Password" labelWidth={CONNECTION_LABEL_WIDTH} required tooltip="Stored encrypted; never sent back to the browser">
          <SecretInput
            id="oracle-password"
            isConfigured={!!secureJsonFields?.password}
            value={secureJsonData?.password ?? ''}
            width={INPUT_WIDTH}
            onReset={onResetPassword}
            onChange={onPasswordChange}
          />
        </InlineField>
      </FieldSet>

      <FieldSet label="Query protection">
        <InlineField
          label="Query timeout (s)"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip={`Default 30, maximum ${MAX_QUERY_TIMEOUT_SECONDS}. Queries are cancelled on the Oracle side when the timeout elapses.`}
        >
          <Input
            id="oracle-query-timeout"
            type="number"
            placeholder="30"
            value={jsonData.queryTimeoutSeconds ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('queryTimeoutSeconds', MAX_QUERY_TIMEOUT_SECONDS)}
          />
        </InlineField>
        <InlineField
          label="Row limit"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip={`Default 1000. Applied on the Oracle side when a query has no limit. Hard maximum ${MAX_ROW_LIMIT}.`}
        >
          <Input
            id="oracle-row-limit"
            type="number"
            placeholder="1000"
            value={jsonData.defaultRowLimit ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('defaultRowLimit', MAX_ROW_LIMIT)}
          />
        </InlineField>
        <InlineField
          label="Max concurrency"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip="Default 4. Above this limit queries fail fast instead of queueing, protecting Oracle from load spikes."
        >
          <Input
            id="oracle-max-concurrent"
            type="number"
            placeholder="4"
            value={jsonData.maxConcurrentQueries ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('maxConcurrentQueries', 16)}
          />
        </InlineField>
        <InlineField
          label="Min interval (s)"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip="Default 5. A warning is shown when the same query runs more often than this (e.g. dashboard refresh set too low)."
        >
          <Input
            id="oracle-min-interval"
            type="number"
            placeholder="5"
            value={jsonData.minQueryIntervalSeconds ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('minQueryIntervalSeconds', 3600)}
          />
        </InlineField>
      </FieldSet>

      <FieldSet label="Connection pool">
        <InlineField
          label="Max open conns"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip={`Default 5, maximum ${MAX_OPEN_CONNS}. Keep this low — every open connection consumes Oracle server resources.`}
        >
          <Input
            id="oracle-max-open"
            type="number"
            placeholder="5"
            value={jsonData.maxOpenConns ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('maxOpenConns', MAX_OPEN_CONNS)}
          />
        </InlineField>
        <InlineField label="Max idle conns" labelWidth={WIDE_LABEL_WIDTH} tooltip="Default 2">
          <Input
            id="oracle-max-idle"
            type="number"
            placeholder="2"
            value={jsonData.maxIdleConns ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('maxIdleConns', MAX_OPEN_CONNS)}
          />
        </InlineField>
        <InlineField label="Lifetime (min)" labelWidth={WIDE_LABEL_WIDTH} tooltip="Default 15">
          <Input
            id="oracle-conn-lifetime"
            type="number"
            placeholder="15"
            value={jsonData.connMaxLifetimeMinutes ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('connMaxLifetimeMinutes', 120)}
          />
        </InlineField>
        <InlineField label="Idle timeout (min)" labelWidth={WIDE_LABEL_WIDTH} tooltip="Default 5">
          <Input
            id="oracle-conn-idle"
            type="number"
            placeholder="5"
            value={jsonData.connMaxIdleMinutes ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('connMaxIdleMinutes', 60)}
          />
        </InlineField>
      </FieldSet>

      <FieldSet label="Query cache (optional)">
        <InlineField
          label="Short-lived cache"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip="Serves identical queries from memory for a few seconds to absorb refresh storms. Disabled by default."
        >
          <InlineSwitch
            id="oracle-cache-enabled"
            value={jsonData.cacheEnabled ?? false}
            onChange={(e) => updateJson({ cacheEnabled: e.currentTarget.checked })}
          />
        </InlineField>
        <InlineField
          label="Cache TTL (s)"
          labelWidth={WIDE_LABEL_WIDTH}
          tooltip={`Default 10, maximum ${MAX_CACHE_TTL_SECONDS}`}
        >
          <Input
            id="oracle-cache-ttl"
            type="number"
            placeholder="10"
            disabled={!jsonData.cacheEnabled}
            value={jsonData.cacheTTLSeconds ?? ''}
            width={INPUT_WIDTH}
            onChange={numberHandler('cacheTTLSeconds', MAX_CACHE_TTL_SECONDS)}
          />
        </InlineField>
      </FieldSet>
    </>
  );
}
