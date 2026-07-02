import { DataSourceInstanceSettings, CoreApp, ScopedVars } from '@grafana/data';
import { DataSourceWithBackend, getTemplateSrv } from '@grafana/runtime';

import { OracleQuery, OracleDataSourceOptions, DEFAULT_QUERY } from './types';

export class DataSource extends DataSourceWithBackend<OracleQuery, OracleDataSourceOptions> {
  constructor(public instanceSettings: DataSourceInstanceSettings<OracleDataSourceOptions>) {
    super(instanceSettings);
  }

  getDefaultQuery(_: CoreApp): Partial<OracleQuery> {
    return DEFAULT_QUERY;
  }

  applyTemplateVariables(query: OracleQuery, scopedVars: ScopedVars) {
    return {
      ...query,
      rawSql: getTemplateSrv().replace(query.rawSql, scopedVars),
    };
  }

  /**
   * Empty queries never reach the backend, so typing in the editor does not
   * generate Oracle load until there is actual SQL to run.
   */
  filterQuery(query: OracleQuery): boolean {
    return !!query.rawSql?.trim() && !query.hide;
  }
}
