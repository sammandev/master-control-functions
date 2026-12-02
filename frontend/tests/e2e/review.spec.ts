import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { test, expect } from '@playwright/test';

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
	expect(res.status()).toBe(200);
});

test('review queue summarizes pending ownership recovery work', async ({ page, request }) => {
	const summary = (await (await request.get('/api/review/summary')).json()) as {
		pending: number;
		global_functions: number;
	};
	await page.goto('/review');
	await expect(page.getByRole('heading', { name: 'Review queue' })).toBeVisible();
	await expect(page.getByText(String(summary.pending)).first()).toBeVisible();
	await expect(page.getByText(String(summary.global_functions)).first()).toBeVisible();
	if (summary.pending > 0) {
		await expect(page.getByRole('button', { name: 'Place' }).first()).toBeVisible();
	}
});
