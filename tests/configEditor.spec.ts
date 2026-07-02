import { test, expect } from '@grafana/plugin-e2e';
import { OracleDataSourceOptions, OracleSecureJsonData } from '../src/types';

test('smoke: should render config editor', async ({ createDataSourceConfigPage, readProvisionedDataSource, page }) => {
  const ds = await readProvisionedDataSource({ fileName: 'datasources.yml' });
  await createDataSourceConfigPage({ type: ds.type });
  await expect(page.getByLabel(/Host/)).toBeVisible();
  await expect(page.getByLabel(/Username/)).toBeVisible();
  await expect(page.getByLabel(/Password/)).toBeVisible();
});

test('"Save & test" should fail when required connection settings are missing', async ({
  createDataSourceConfigPage,
  readProvisionedDataSource,
}) => {
  const ds = await readProvisionedDataSource<OracleDataSourceOptions, OracleSecureJsonData>({
    fileName: 'datasources.yml',
  });
  const configPage = await createDataSourceConfigPage({ type: ds.type });
  // No host/user/password filled in — CheckHealth must report an error.
  await expect(configPage.saveAndTest()).not.toBeOK();
});
