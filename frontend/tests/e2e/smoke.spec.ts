import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { test, expect } from '@playwright/test';

// Broad smoke proof that the production-shaped server, seeded workbook,
// shell navigation and first Device workspace render together. Detailed
// ownership interactions live in function-ownership.spec.ts.

const workbook = join(
	dirname(fileURLToPath(import.meta.url)),
	'../../../backend/tests/testdata/Master_Control_V2_Script_Definition_Knowledge.xlsx'
);

test.beforeAll(async ({ request }) => {
	const res = await request.post('/api/import/reset', {
		multipart: {
			file: {
				name: 'Master_Control_V2_Script_Definition_Knowledge.xlsx',
				mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
				buffer: readFileSync(workbook)
			}
		}
	});
	expect(res.status(), 'fixture import').toBe(200);
});

test('application shell opens the redesigned Device catalog', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Devices' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Search catalog…' })).toBeVisible();
	for (const label of ['Sequence', 'Troubleshooting', 'Review', 'Import']) {
		await expect(
			page
				.getByRole('navigation', { name: 'Primary' })
				.getByRole('link', { name: label, exact: true })
		).toBeVisible();
	}
	await page
		.getByRole('link', { name: /WIFI_TEST/ })
		.first()
		.click();
	await expect(page).toHaveURL(/\/devices\/WIFI_TEST/);
	await page.getByRole('textbox', { name: 'Filter functions' }).fill('TX_MULTI_VERIFICATION');
	await expect(page.getByRole('button', { name: /TX_MULTI_VERIFICATION/ })).toBeVisible();
});
