import React from 'react';
import { render, screen, fireEvent } from '@testing-library/react';
import { ConfigEditor } from './ConfigEditor';
import { DataSourcePluginOptionsEditorProps } from '@grafana/data';
import { OracleDataSourceOptions, OracleSecureJsonData } from '../types';

type Props = DataSourcePluginOptionsEditorProps<OracleDataSourceOptions, OracleSecureJsonData>;

const makeProps = (overrides: Partial<Props> = {}): Props =>
  ({
    options: {
      id: 1,
      uid: 'x',
      orgId: 1,
      name: 'oracle',
      type: 'custom-oracle-datasource',
      typeName: 'Oracle',
      typeLogoUrl: '',
      access: 'proxy',
      url: '',
      user: '',
      database: '',
      basicAuth: false,
      basicAuthUser: '',
      isDefault: false,
      jsonData: {},
      secureJsonFields: {},
      readOnly: false,
      withCredentials: false,
    },
    onOptionsChange: jest.fn(),
    ...overrides,
  }) as unknown as Props;

describe('ConfigEditor', () => {
  it('renders connection, protection, pool and cache fields', () => {
    render(<ConfigEditor {...makeProps()} />);
    expect(screen.getByLabelText(/Host/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Port/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Username/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Query timeout/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Default row limit/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Max concurrent queries/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Max open connections/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Enable short-lived cache/)).toBeInTheDocument();
  });

  it('stores host in jsonData', () => {
    const props = makeProps();
    render(<ConfigEditor {...props} />);
    fireEvent.change(screen.getByLabelText(/Host/), { target: { value: 'db.example.com' } });
    expect(props.onOptionsChange).toHaveBeenCalledWith(
      expect.objectContaining({ jsonData: expect.objectContaining({ host: 'db.example.com' }) })
    );
  });

  it('stores password only in secureJsonData', () => {
    const props = makeProps();
    render(<ConfigEditor {...props} />);
    fireEvent.change(screen.getByLabelText(/Password/), { target: { value: 's3cret' } });
    const call = (props.onOptionsChange as jest.Mock).mock.calls.at(-1)![0];
    expect(call.secureJsonData).toEqual({ password: 's3cret' });
    expect(JSON.stringify(call.jsonData)).not.toContain('s3cret');
  });

  it('clamps query timeout to the 120s maximum', () => {
    const props = makeProps();
    render(<ConfigEditor {...props} />);
    fireEvent.change(screen.getByLabelText(/Query timeout/), { target: { value: '999' } });
    expect(props.onOptionsChange).toHaveBeenCalledWith(
      expect.objectContaining({ jsonData: expect.objectContaining({ queryTimeoutSeconds: 120 }) })
    );
  });

  it('clamps max open connections to 20', () => {
    const props = makeProps();
    render(<ConfigEditor {...props} />);
    fireEvent.change(screen.getByLabelText(/Max open connections/), { target: { value: '500' } });
    expect(props.onOptionsChange).toHaveBeenCalledWith(
      expect.objectContaining({ jsonData: expect.objectContaining({ maxOpenConns: 20 }) })
    );
  });

  it('clamps default row limit to 10000', () => {
    const props = makeProps();
    render(<ConfigEditor {...props} />);
    fireEvent.change(screen.getByLabelText(/Default row limit/), { target: { value: '99999' } });
    expect(props.onOptionsChange).toHaveBeenCalledWith(
      expect.objectContaining({ jsonData: expect.objectContaining({ defaultRowLimit: 10000 }) })
    );
  });

  it('shows SID field when connection type is sid', () => {
    const props = makeProps();
    props.options.jsonData.connectionType = 'sid';
    render(<ConfigEditor {...props} />);
    expect(screen.getByLabelText(/SID/)).toBeInTheDocument();
    expect(screen.queryByLabelText(/Service Name/)).not.toBeInTheDocument();
  });
});
