import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { test, expect, type APIRequestContext } from '@playwright/test';

// Device workspace regression: breadcrumb lives inside the workspace header
// above the function name (no page-wide breadcrumb bar), no duplicated
// location crumbs, and decluttered function rail cards.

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
	expect(res.status(), 'device functions').toBe(200);
	const body = (await res.json()) as { items: Array<{ id: number; name: string }> };
	expect(body.items.length, 'TX_MULTI_VERIFICATION present').toBe(1);
	return body.items[0];
}

test.beforeAll(async ({ request }) => {
	await seed(request);
});

test('device workspace uses one slim breadcrumb bar and a decluttered rail', async ({
	page,
	request
}) => {
	const fn = await fixtureFunction(request);
	await page.goto(`/devices/WIFI_TEST?function=${fn.id}`);

	// No page-wide breadcrumb bar; the breadcrumb sits inside the workspace
	// header above the function name and carries the device type in parentheses.
	expect(await page.locator('.device-breadcrumb-bar').count()).toBe(0);
	expect(await page.locator('.device-page .docs-page-header').count()).toBe(0);
	const crumbs = page.locator('.workspace-breadcrumbs');
	await expect(crumbs).toBeVisible();
	const breadcrumbText = (await crumbs.innerText()).replace(/\s+/g, ' ');
	expect(breadcrumbText).toContain('Home');
	expect(breadcrumbText).toContain('WIFI_TEST');
	expect(breadcrumbText).toContain(fn.name);

	// Workspace header carries no duplicate location crumbs.
	expect(await page.locator('.workspace-head .crumbs').count()).toBe(0);

	// Rail cards show name and description without pill metadata.
	expect(await page.locator('.function-list .fn-meta').count()).toBe(0);

	// Search input keeps its filter behavior and shows the placeholder.
	const search = page.locator('.function-rail input[aria-label="Filter functions"]');
	await expect(search).toBeVisible();
	expect(await search.getAttribute('placeholder')).toBe('Filter functions');
});

test('device overview is the landing state and cards deep-link into the workspace', async ({
	page,
	request
}) => {
	const fn = await fixtureFunction(request);
	await page.goto('/devices/WIFI_TEST');

	// Landing shows the full-width overview, not the master-detail shell.
	const overview = page.locator('.device-overview');
	await expect(overview).toBeVisible();
	expect(await page.locator('.function-rail').count()).toBe(0);
	expect(page.url()).not.toContain('function=');

	// Header carries the device name with edit/delete actions.
	await expect(overview.getByRole('heading', { name: 'WIFI_TEST', level: 1 })).toBeVisible();
	await expect(overview.getByRole('button', { name: 'Edit' })).toBeVisible();
	await expect(overview.getByRole('button', { name: 'Delete' })).toBeVisible();

	// Cards carry the function description and an updated label.
	const card = overview.locator('.overview-card', { hasText: fn.name }).first();
	await expect(card).toBeVisible();
	await expect(card.locator('.overview-card-updated')).toContainText(/updated|ago|today|yesterday/);

	// Filtering narrows the grid through the same server-side search.
	const filter = overview.getByRole('textbox', { name: 'Filter functions' });
	await filter.fill('TX_MULTI_VERIFICATION');
	await expect(overview.locator('.overview-card').first()).toContainText(fn.name);
	expect(await overview.locator('.overview-card').count()).toBe(1);

	// Card click enters the workspace; the rail appears only in detail state.
	await card.click();
	await page.waitForURL(/function=/);
	await expect(page.locator('.function-rail')).toBeVisible();
	await expect(page.locator('.workspace-head h1')).toHaveText(fn.name);

	// The breadcrumb device segment returns to the overview.
	await page.locator('.workspace-breadcrumbs a', { hasText: 'WIFI_TEST' }).click();
	await expect(page.locator('.device-overview')).toBeVisible();
});
