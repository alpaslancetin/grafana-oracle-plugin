import { DataSource } from './datasource';
import { OracleQuery } from './types';
import { DataSourceInstanceSettings } from '@grafana/data';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({
    replace: (s?: string) => s?.replace('$host', 'web01'),
  }),
}));

const settings = {
  id: 1,
  uid: 'x',
  name: 'oracle',
  type: 'custom-oracle-datasource',
  jsonData: {},
  access: 'proxy',
  readOnly: false,
} as unknown as DataSourceInstanceSettings;

describe('DataSource', () => {
  const ds = new DataSource(settings as any);

  it('filters out empty queries so typing never hits Oracle', () => {
    expect(ds.filterQuery({ refId: 'A' } as OracleQuery)).toBe(false);
    expect(ds.filterQuery({ refId: 'A', rawSql: '   ' } as OracleQuery)).toBe(false);
    expect(ds.filterQuery({ refId: 'A', rawSql: 'SELECT 1 FROM DUAL' } as OracleQuery)).toBe(true);
  });

  it('filters out hidden queries', () => {
    expect(ds.filterQuery({ refId: 'A', rawSql: 'SELECT 1 FROM DUAL', hide: true } as OracleQuery)).toBe(false);
  });

  it('applies template variables to rawSql', () => {
    const out = ds.applyTemplateVariables(
      { refId: 'A', rawSql: "SELECT * FROM t WHERE host = '$host'" } as OracleQuery,
      {}
    );
    expect(out.rawSql).toContain('web01');
  });

  it('defaults to table format', () => {
    expect(ds.getDefaultQuery('panel' as any).format).toBe('table');
  });
});
