import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test, type APIRequestContext } from '@playwright/test';

const E2E_DIR = dirname(fileURLToPath(import.meta.url));
const FIXTURE = join(
	E2E_DIR,
	'../../../backend/tests/testdata/Master_Control_V2_Script_Definition_Knowledge.xlsx'
);

async function seed(request: APIRequestContext) {
	const workbook = readFileSync(FIXTURE);
	const res = await request.post('/api/import/reset', {
		multipart: {
			file: {
				name: 'Master_Control_V2_Script_Definition_Knowledge.xlsx',
				mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
				buffer: workbook
			}
		}
	});
	expect(res.status(), 'fixture import').toBe(200);
}

test.beforeAll(async ({ request }) => {
	await seed(request);
});

test('guides a guarded bulk script-key audit from review', async ({ page, request }) => {
	const name = `E2E_MCP_${Date.now()}`;
	const created = await request.post('/api/functions', {
		data: { source: 'DLL', interface: 'WIFI_TEST', name, convention: 2 }
	});
	expect(created.status()).toBe(201);
	const fn = (await created.json()) as { id: number };
	for (const [endpoint, field] of [
		['parameters', 'P_E2E'],
		['criteria', 'C_E2E']
	] as const) {
		const res = await request.post(`/api/functions/${fn.id}/${endpoint}`, {
			data: { name: field, type: 'int', value_pattern: '<v>' }
		});
		expect(res.status(), endpoint).toBe(201);
	}
	const grammar = await request.put(`/api/functions/${fn.id}/grammar`, {
		data: { encoding: 'named', scope: 'line', audited_by: 'e2e setup' }
	});
	expect(grammar.status()).toBe(200);

	await page.goto('/review');
	await page.getByRole('link', { name: 'MCP readiness' }).click();
	await expect(page).toHaveURL(/\/review\/mcp-readiness/);
	await expect(page.getByRole('heading', { name: 'MCP readiness' })).toBeVisible();
	await page.getByRole('textbox', { name: 'Search readiness queue' }).fill(name);
	const rowButton = page.getByRole('button', { name: new RegExp(name) });
	await rowButton.focus();
	await page.keyboard.press('Enter');
	await expect(page.getByText('Enter who audited this before saving.')).toHaveCount(0);
	await page.getByRole('checkbox', { name: `Select ${name} for bulk key audit` }).check();
	await page.getByRole('button', { name: 'Audit selected keys…' }).click();
	const dialog = page.getByRole('dialog', { name: 'Audit selected script keys' });
	await expect(dialog.getByText('parameter / P_E2E')).toBeVisible();
	await expect(dialog.getByText('criterion / C_E2E')).toBeVisible();
	const commit = dialog.getByRole('button', { name: 'Audit 2 keys across 1 Function' });
	await expect(commit).toBeDisabled();
	await dialog.getByRole('textbox', { name: 'Audited by' }).fill('Hall Man');
	await expect(commit).toBeEnabled();
	await commit.click();
	await expect(
		page.locator('[data-sonner-toast]').filter({ hasText: 'Audited 2 keys' })
	).toBeVisible();
	await expect(page.getByRole('button', { name: new RegExp(name) })).toBeVisible();
	const stored = await request.get(`/api/functions/${fn.id}/mcp-readiness`);
	const readiness = (await stored.json()) as { status: string };
	expect(readiness.status).toBe('ready');

	await page.setViewportSize({ width: 390, height: 800 });
	await page.reload();
	await expect(page.getByRole('heading', { name: 'MCP readiness' })).toBeVisible();
	const overflow = await page.evaluate(
		() => document.documentElement.scrollWidth - document.documentElement.clientWidth
	);
	expect(overflow).toBeLessThanOrEqual(1);
});
