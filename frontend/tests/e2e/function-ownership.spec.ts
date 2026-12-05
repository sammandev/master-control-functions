import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { test, expect, type APIRequestContext } from '@playwright/test';

// Device → Function ownership redesign smoke suite. The disposable E2E
// database is reset with the real workbook; expected rows and counts are
// derived through the API rather than pinned to workbook literals.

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

async function fixtureFunction(request: APIRequestContext) {
	const res = await request.get(
		'/api/devices/WIFI_TEST/functions?search=TX_MULTI_VERIFICATION&page_size=1'
	);
	expect(res.status()).toBe(200);
	const body = (await res.json()) as { items: Array<{ id: number; name: string }> };
	expect(body.items.length, 'TX_MULTI_VERIFICATION present').toBe(1);
	return body.items[0];
}

test.beforeAll(async ({ request }) => {
	await seed(request);
});

test('home renders Device cards and opens the WIFI_TEST workspace', async ({ page, request }) => {
	const api = (await (await request.get('/api/devices')).json()) as {
		items: Array<{ device_name: string; functions: number }>;
	};
	const wifi = api.items.find((item) => item.device_name === 'WIFI_TEST');
	expect(wifi).toBeTruthy();

	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Devices' })).toBeVisible();
	const card = page.locator('.device-tile').filter({ hasText: 'WIFI_TEST' });
	await expect(card).toContainText(`${wifi!.functions}`);
	await card.getByRole('link', { name: 'WIFI_TEST', exact: true }).click();
	await expect(page).toHaveURL(/\/devices\/WIFI_TEST/);
	await expect(page.getByRole('heading', { name: 'WIFI_TEST', exact: true })).toBeVisible();
	await page.getByRole('textbox', { name: 'Filter functions' }).fill('TX_MULTI_VERIFICATION');
	await expect(page.getByRole('button', { name: /TX_MULTI_VERIFICATION/ })).toBeVisible();
});

test('opens a Device workspace whose name contains a percent sign', async ({ page, request }) => {
	const name = `E2E_PERCENT_${Date.now()}_%`;
	const created = await request.post('/api/devices', {
		data: { device_name: name, source: 'BUILT-IN' }
	});
	expect(created.status(), 'create percent-named device').toBe(201);

	await page.goto(`/devices/${encodeURIComponent(name)}`);
	await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
});

test('function workspace exposes Reference, compose and MCP readiness tabs', async ({
	page,
	request
}) => {
	const fn = await fixtureFunction(request);
	await page.goto(`/devices/WIFI_TEST?function=${fn.id}`);
	await expect(
		page.getByRole('heading', { name: 'TX_MULTI_VERIFICATION', exact: true })
	).toBeVisible();
	for (const tab of ['Reference', 'Compose', 'MCP readiness']) {
		await expect(page.getByRole('tab', { name: tab, exact: true })).toBeVisible();
	}
	const reference = page.getByRole('tabpanel', { name: 'Reference' });
	for (const section of ['Parameters', 'Criteria', 'Examples']) {
		await expect(reference.getByRole('heading', { name: section, exact: true })).toBeVisible();
	}
	await page.getByRole('tab', { name: 'Compose', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Compose', exact: true })).toBeVisible();
	await expect(page.getByRole('region', { name: 'Script preview' })).toBeVisible();
	await page.getByRole('tab', { name: 'MCP readiness', exact: true }).click();
	await expect(page.getByText(/MCP|readiness/i).first()).toBeVisible();
});

test('edits a Function-owned parameter in place', async ({ page, request }) => {
	const fn = await fixtureFunction(request);
	const fields = (await (await request.get(`/api/functions/${fn.id}/parameters`)).json()) as {
		items: Array<{ id: number; name: string; description: string }>;
	};
	const target = fields.items[0];
	expect(target).toBeTruthy();
	const marker = `edited ownership smoke ${Date.now()}`;

	await page.goto(`/devices/WIFI_TEST?function=${fn.id}&tab=parameters`);
	await page.getByRole('button', { name: `Edit ${target.name}` }).click();
	const dialog = page.getByRole('dialog', { name: `Edit parameter` });
	await dialog.getByLabel('Description').fill(marker);
	await dialog.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText(marker)).toBeVisible();
});

test('compose emits a script and saves it as a Function example', async ({ page, request }) => {
	const fn = await fixtureFunction(request);
	const fields = (await (await request.get(`/api/functions/${fn.id}/parameters`)).json()) as {
		items: Array<{ name: string; required: boolean; type: string; default_value: string | null }>;
	};
	const criteria = (await (await request.get(`/api/functions/${fn.id}/criteria`)).json()) as {
		items: Array<{ name: string; required: boolean; type: string; default_value: string | null }>;
	};
	await page.goto(`/devices/WIFI_TEST?function=${fn.id}&tab=compose`);
	const columns = page.locator('.field-column');
	for (const [column, rows] of [
		[columns.nth(0), fields.items],
		[columns.nth(1), criteria.items]
	] as const) {
		for (const field of rows.filter((item) => item.required)) {
			const input = column
				.locator('.compose-field', { hasText: field.name })
				.locator('input')
				.first();
			const numeric = field.type === 'int' ? /^-?\d+$/ : /^-?\d+(\.\d+)?$/;
			const fallback = field.type === 'int' ? '1' : field.type === 'double' ? '1.5' : 'AUTO';
			const value =
				field.type === 'string' || numeric.test(field.default_value ?? '')
					? field.default_value || fallback
					: fallback;
			await input.fill(value);
		}
	}
	await expect(page.locator('code').filter({ hasText: `|TX_MULTI_VERIFICATION|` })).toBeVisible({
		timeout: 10_000
	});
	await page.getByLabel('Meaning for saved example').fill(`ownership smoke ${Date.now()}`);
	await page.getByRole('button', { name: /Save as example/ }).click();
	await expect(
		page.locator('[data-sonner-toast]').filter({ hasText: 'Saved as a Function example' })
	).toBeVisible();
});

test('header search navigates to a function deep link', async ({ page, request }) => {
	const fn = await fixtureFunction(request);
	await page.goto('/');
	await page.getByRole('button', { name: /Search catalog/ }).click();
	await page.getByRole('combobox', { name: 'Search catalog' }).fill('TX_MULTI_VERIFICATION');
	const result = page.getByRole('option', { name: /TX_MULTI_VERIFICATION/ }).first();
	await expect(result).toBeVisible();
	await result.click();
	await expect(page).toHaveURL(new RegExp(`/devices/WIFI_TEST\\?function=${fn.id}`));
	await expect(
		page.getByRole('heading', { name: 'TX_MULTI_VERIFICATION', exact: true })
	).toBeVisible();
});

test('legacy catalog routes redirect into the redesigned shell', async ({ page }) => {
	for (const route of [
		'/devices',
		'/functions',
		'/parameter-definitions',
		'/criteria-definitions',
		'/examples'
	]) {
		await page.goto(route);
		await expect(page).toHaveURL(/\/$/);
	}
	await page.goto('/orphans');
	await expect(page).toHaveURL(/\/review$/);
});

test('mobile drawer keeps covered content inert and restores focus on Escape', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto('/');
	const toggle = page.getByRole('button', { name: 'Toggle navigation' });
	await expect(toggle).toBeVisible();
	await toggle.click();
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', true);
	await page.locator('#primary-sidebar a').first().focus();
	await page.keyboard.press('Escape');
	await expect(toggle).toBeFocused();
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', false);
});

test('closing or leaving mobile navigation re-enables the content canvas', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto('/');
	await page.getByRole('button', { name: 'Toggle navigation' }).click();
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', true);
	await page.setViewportSize({ width: 1280, height: 900 });
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', false);
});

test('header navigation closes the mobile drawer', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto('/review');
	await page.getByRole('button', { name: 'Toggle navigation' }).click();
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', true);
	await page.getByRole('link', { name: 'MasterControl Functions Database' }).click();
	await expect(page).toHaveURL(/\/$/);
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', false);
});
