import React from 'react';
import { render, screen, fireEvent } from '@testing-library/react';
import { QueryEditor } from './QueryEditor';
import { OracleQuery } from '../types';
import { DataSource } from '../datasource';

jest.mock('@grafana/ui', () => {
  const actual = jest.requireActual('@grafana/ui');
  return {
    ...actual,
    // Monaco does not run under jsdom; a textarea keeps the contract.
    CodeEditor: ({ value, onBlur }: { value: string; onBlur?: (v: string) => void }) => (
      <textarea
        data-testid="sql-editor"
        defaultValue={value}
        onBlur={(e) => onBlur?.(e.currentTarget.value)}
      />
    ),
  };
});

const makeProps = (query: Partial<OracleQuery> = {}) => {
  const onChange = jest.fn();
  const onRunQuery = jest.fn();
  const datasource = {
    instanceSettings: { jsonData: { queryTimeoutSeconds: 30, defaultRowLimit: 1000 } },
  } as unknown as DataSource;
  return {
    props: {
      query: { refId: 'A', ...query } as OracleQuery,
      onChange,
      onRunQuery,
      datasource,
    },
    onChange,
    onRunQuery,
  };
};

describe('QueryEditor', () => {
  it('renders SQL editor and options', () => {
    const { props } = makeProps({ rawSql: 'SELECT 1 FROM DUAL' });
    render(<QueryEditor {...(props as any)} />);
    expect(screen.getByTestId('sql-editor')).toBeInTheDocument();
    expect(screen.getByLabelText(/Row limit/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Timeout override/)).toBeInTheDocument();
  });

  it('never auto-runs the query on changes', () => {
    const { props, onRunQuery } = makeProps();
    render(<QueryEditor {...(props as any)} />);
    fireEvent.blur(screen.getByTestId('sql-editor'), { target: { value: 'SELECT 1 FROM DUAL' } });
    fireEvent.change(screen.getByLabelText(/Row limit/), { target: { value: '50' } });
    expect(onRunQuery).not.toHaveBeenCalled();
  });

  it('saves SQL on blur', () => {
    const { props, onChange } = makeProps();
    render(<QueryEditor {...(props as any)} />);
    fireEvent.blur(screen.getByTestId('sql-editor'), { target: { value: 'SELECT a FROM t' } });
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ rawSql: 'SELECT a FROM t' }));
  });

  it('clamps row limit to the hard maximum', () => {
    const { props, onChange } = makeProps();
    render(<QueryEditor {...(props as any)} />);
    fireEvent.change(screen.getByLabelText(/Row limit/), { target: { value: '999999' } });
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ rowLimit: 10000 }));
  });

  it('clamps timeout override to the absolute maximum', () => {
    const { props, onChange } = makeProps();
    render(<QueryEditor {...(props as any)} />);
    fireEvent.change(screen.getByLabelText(/Timeout override/), { target: { value: '600' } });
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ queryTimeoutSeconds: 120 }));
  });

  it('shows time and metric columns only for time series format', () => {
    const { props } = makeProps({ format: 'timeseries' });
    render(<QueryEditor {...(props as any)} />);
    expect(screen.getByLabelText(/Time column/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Metric column/)).toBeInTheDocument();
  });

  it('hides time series fields in table format', () => {
    const { props } = makeProps({ format: 'table' });
    render(<QueryEditor {...(props as any)} />);
    expect(screen.queryByLabelText(/Time column/)).not.toBeInTheDocument();
  });

  it('shows load-reduction guidance', () => {
    const { props } = makeProps();
    render(<QueryEditor {...(props as any)} />);
    expect(screen.getByText(/indexed date column/i)).toBeInTheDocument();
  });
});
