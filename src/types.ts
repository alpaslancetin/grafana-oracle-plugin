import { DataSourceJsonData } from '@grafana/data';
import { DataQuery } from '@grafana/schema';

export type QueryFormat = 'table' | 'timeseries';

export interface OracleQuery extends DataQuery {
  rawSql?: string;
  format?: QueryFormat;
  timeColumn?: string;
  metricColumn?: string;
  rowLimit?: number;
  queryTimeoutSeconds?: number;
}

export const DEFAULT_QUERY: Partial<OracleQuery> = {
  format: 'table',
};

/** Hard caps enforced by the backend; mirrored here for UI validation. */
export const MAX_ROW_LIMIT = 10000;
export const MAX_QUERY_TIMEOUT_SECONDS = 120;
export const MAX_OPEN_CONNS = 20;
export const MAX_CACHE_TTL_SECONDS = 60;

export type ConnectionType = 'service' | 'sid';

/**
 * Options configured for each datasource instance. Only non-sensitive data —
 * the password lives exclusively in secureJsonData.
 */
export interface OracleDataSourceOptions extends DataSourceJsonData {
  host?: string;
  port?: number;
  connectionType?: ConnectionType;
  serviceName?: string;
  sid?: string;
  user?: string;
  queryTimeoutSeconds?: number;
  maxOpenConns?: number;
  maxIdleConns?: number;
  connMaxLifetimeMinutes?: number;
  connMaxIdleMinutes?: number;
  maxConcurrentQueries?: number;
  defaultRowLimit?: number;
  minQueryIntervalSeconds?: number;
  cacheEnabled?: boolean;
  cacheTTLSeconds?: number;
}

/** Sent to the backend only; never returned to the frontend. */
export interface OracleSecureJsonData {
  password?: string;
}
