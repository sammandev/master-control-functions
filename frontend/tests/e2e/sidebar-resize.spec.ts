import { expect, test, type Page } from '@playwright/test';

const fn = {
	id: 7,
	source: 'DLL',
	interface: 'WIFI_TEST',
	name: 'TX_MULTI_VERIFICATION',
	description: 'Verify transmit behavior.',
	convention: 2,
	category: 'RF',
	execution_role: 'verification',
	execution_phase: 'test',
	updated_at: '2026-01-01T00:00:00Z'
};
const parameter = {
	id: 11,
	function_id: 7,
	name: 'ANT',
	position: 2,
	required: true,
	description: 'Antenna port',
	type: 'int',
	unit: '',
	default_value: '15',
	allowed_values: '{15,16}',
	cardinality: 'ONE',
	value_pattern: '<port>',
	source_file: 'fixture',
	created_at: fn.updated_at,
	updated_at: fn.updated_at
};
const criterion = { ...parameter, name: 'POWER', description: 'Minimum power' };
const example = {
	id: 20,
	function_id: 7,
	script: 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=15|POWER=-12|1000|NEXT|FAIL',
	meaning: 'Verify transmit power.',
	created_at: fn.updated_at,
	updated_at: fn.updated_at,
	script_issues: []
};

const troubleshootingGuide = {
	id: 7,
	title: 'RX timeout on startup',
	description: 'Receiver startup problem.',
	category: 'connection',
	project_keys: [],
	device_name: 'WIFI_TEST',
	function_name: 'TX_MULTI_VERIFICATION',
	symptom: 'RX timeout appears in the startup log.',
	root_cause: 'Receiver initialization is incomplete.',
	final_solution: '',
	test_log_normal: '',
	test_log_debug: '',
	notes: '',
	steps: [
		{
			id: 70,
			position: 1,
			title: 'Check receiver state',
			instruction: 'Inspect receiver initialization.',
			script_snippet: '',
			verification: 'Startup completes.'
		}
	],
	created_at: fn.updated_at,
	updated_at: fn.updated_at,
	feedback: { helpful_count: 0, not_helpful_count: 0 }
};

async function installFixtureApi(page: Page) {
	await page.route('**/api/**', async (route) => {
		const request = route.request();
		if (request.method() !== 'GET') return route.fulfill({ status: 204, body: '' });
		const path = new URL(request.url()).pathname;
		const json = (body: unknown, status = 200) =>
			route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });

		if (path === '/api/devices/WIFI_TEST/functions') {
			return json({ items: [fn], total: 1, page: 1, page_size: 50, selected: fn });
		}
		if (path === '/api/devices/WIFI_TEST') {
			return json({
				device_name: 'WIFI_TEST',
				source: 'DLL',
				description: '',
				created_at: fn.updated_at,
				updated_at: fn.updated_at
			});
		}
		if (path === '/api/devices') {
			return json({
				items: [
					{
						device_name: 'WIFI_TEST',
						source: 'DLL',
						functions: 1,
						parameters: 1,
						criteria: 1,
						examples: 1
					}
				],
				total: 1
			});
		}
		if (path === '/api/functions/7/parameters') return json({ items: [parameter] });
		if (path === '/api/functions/7/criteria') return json({ items: [criterion] });
		if (path === '/api/functions/7/examples') {
			return json({ items: [example], total: 1, page: 1, page_size: 20 });
		}
		if (path === '/api/troubleshooting/7') return json(troubleshootingGuide);
		if (path === '/api/troubleshooting/7/related') return json({ items: [], total: 0 });
		if (path === '/api/troubleshooting/groups') {
			return json({ items: [], total: 0, page: 1, page_size: 20 });
		}
		if (path === '/api/troubleshooting')
			return json({ items: [], total: 0, page: 1, page_size: 20 });
		if (path === '/api/troubleshooting/devices') return json({ items: [] });
		if (path === '/api/troubleshooting/categories' || path === '/api/troubleshooting/projects') {
			return json({ items: [], total: 0 });
		}
		if (path === '/api/review') {
			return json({
				items: [],
				total: 0,
				page: 1,
				page_size: 50,
				global_functions: [],
				counts: { pending: 0, global_functions: 0 }
			});
		}
		if (path === '/api/mcp-readiness') {
			return json({
				items: [],
				counts: { ready: 0, bundle_ready: 0, not_ready: 0 },
				total: 0
			});
		}
		return json({ items: [], total: 0, page: 1, page_size: 50 });
	});
}

const handles = [
	{
		path: '/devices/WIFI_TEST?function=7',
		name: 'Resize Device Functions sidebar',
		id: 'device-functions-sidebar',
		deltaX: 64
	},
	{
		path: '/troubleshooting?guide=7',
		name: 'Resize Troubleshooting guides sidebar',
		id: 'troubleshooting-guides-sidebar',
		deltaX: 64
	},
	{
		path: '/troubleshooting?guide=7',
		name: 'Resize Guide outline sidebar',
		id: 'troubleshooting-guide-outline',
		deltaX: -64
	},
	{
		path: '/review',
		name: 'Resize Legacy Global Functions sidebar',
		id: 'legacy-global-functions-sidebar',
		deltaX: -64
	},
	{
		path: '/review/mcp-readiness',
		name: 'Resize MCP readiness detail sidebar',
		id: 'mcp-readiness-detail-sidebar',
		deltaX: -64
	}
] as const;

test.beforeEach(async ({ page }) => {
	await installFixtureApi(page);
	await page.setViewportSize({ width: 1440, height: 900 });
});

test('desktop workspace sidebars drag resize by 64 pixels', async ({ page }) => {
	for (const item of handles) {
		await page.goto(item.path);
		const handle = page.getByRole('separator', { name: item.name });
		await expect(handle).toBeVisible();
		await expect(handle).toHaveAttribute('aria-controls', item.id);
		const beforeValue = Number(await handle.getAttribute('aria-valuenow'));
		const pane = page.locator(`#${item.id}`);
		const beforeWidth = (await pane.boundingBox())!.width;
		const box = (await handle.boundingBox())!;
		const x = box.x + box.width / 2;
		const y = box.y + box.height / 2;
		await page.mouse.move(x, y);
		await page.mouse.down();
		await page.mouse.move(x + item.deltaX, y, { steps: 4 });
		await page.mouse.up();
		await expect(handle).toHaveAttribute('aria-valuenow', String(beforeValue + 64));
		const afterWidth = (await pane.boundingBox())!.width;
		expect(Math.abs(afterWidth - beforeWidth - 64)).toBeLessThanOrEqual(1);

		if (item.id === 'troubleshooting-guide-outline') {
			const dragged = Number(await handle.getAttribute('aria-valuenow'));
			await handle.press('ArrowLeft');
			await expect(handle).toHaveAttribute('aria-valuenow', String(dragged + 16));
			await handle.press('ArrowRight');
			await expect(handle).toHaveAttribute('aria-valuenow', String(dragged));
		}
	}
});

test('Device Functions separator supports bounded keyboard resizing', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	const handle = page.getByRole('separator', { name: 'Resize Device Functions sidebar' });
	await expect(handle).toBeVisible();
	await handle.focus();
	await handle.press('End');
	const max = Number(await handle.getAttribute('aria-valuemax'));
	await expect(handle).toHaveAttribute('aria-valuenow', String(max));
	const mainWidth = (await page.locator('.device-shell main').boundingBox())!.width;
	expect(mainWidth).toBeGreaterThanOrEqual(400);
	await handle.press('Home');
	const min = Number(await handle.getAttribute('aria-valuemin'));
	await expect(handle).toHaveAttribute('aria-valuenow', String(min));
	await handle.press('ArrowRight');
	await expect(handle).toHaveAttribute('aria-valuenow', String(min + 16));
	await handle.press('ArrowLeft');
	await expect(handle).toHaveAttribute('aria-valuenow', String(min));
});

test('Troubleshooting resize handles follow outline breakpoints', async ({ page }) => {
	const guides = page.getByRole('separator', { name: 'Resize Troubleshooting guides sidebar' });
	const outline = page.getByRole('separator', { name: 'Resize Guide outline sidebar' });
	await page.goto('/troubleshooting?guide=7');
	await expect(guides).toBeVisible();
	await expect(outline).toBeVisible();

	await page.setViewportSize({ width: 1024, height: 900 });
	await expect(guides).toBeVisible();
	await expect(outline).toBeHidden();

	await page.setViewportSize({ width: 390, height: 844 });
	await expect(guides).toBeHidden();
	await expect(outline).toBeHidden();
});

test('all workspace resize handles are omitted at mobile width', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 844 });
	for (const item of handles) {
		await page.goto(item.path);
		await expect(
			page.getByRole('separator', { name: item.name, includeHidden: true })
		).toBeHidden();
	}
});
