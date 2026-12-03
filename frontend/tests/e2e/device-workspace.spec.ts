import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { test, expect, type APIRequestContext } from '@playwright/test';

// Device workspace header regression: one slim breadcrumb bar instead of the
// full page header, no duplicated location crumbs inside the workspace, and
// decluttered function rail cards.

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

	// Slim breadcrumb bar at top replaces the full docs page header.
	const bar = page.locator('.device-breadcrumb-bar');
	await expect(bar).toBeVisible();
	expect(await page.locator('.device-page .docs-page-header').count()).toBe(0);
	const breadcrumbText = (await page
		.locator('.device-breadcrumb-bar nav[aria-label="Breadcrumb"]')
		.innerText()).replace(/\s+/g, ' ');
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
