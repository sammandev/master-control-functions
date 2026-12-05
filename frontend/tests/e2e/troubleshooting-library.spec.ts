import { expect, test, type Page } from '@playwright/test';

const now = '2026-01-01T00:00:00Z';
const group = {
	device_name: 'WIFI_TEST',
	function_name: 'CHECK_RX',
	category: 'connection',
	project_keys: [],
	guide_count: 1
};
const listItem = {
	id: 7,
	title: 'RX timeout on startup',
	description: 'Receiver never completes startup.',
	category: 'connection',
	project_keys: [],
	device_name: 'WIFI_TEST',
	function_name: 'CHECK_RX',
	symptom: 'RX timeout appears in the startup log.',
	root_cause: 'Receiver initialization is incomplete.',
	final_solution: '',
	test_log_normal: '',
	test_log_debug: '',
	notes: '',
	step_count: 1,
	related_count: 0,
	created_at: now,
	updated_at: now
};
function detail(id: number, title = listItem.title) {
	return {
		...listItem,
		id,
		title,
		steps: [
			{
				id: id * 10,
				position: 1,
				title: 'Check receiver state',
				instruction: 'Inspect the receiver initialization result.',
				script_snippet: '',
				verification: 'Startup completes without a timeout.'
			}
		],
		feedback: { helpful_count: 0, not_helpful_count: 0 }
	};
}

async function installFixtureApi(page: Page) {
	const detailRequests: string[] = [];
	await page.route('**/api/**', async (route) => {
		const request = route.request();
		const url = new URL(request.url());
		const path = url.pathname;
		const json = (body: unknown, status = 200) =>
			route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
		if (request.method() !== 'GET') return json({}, 204);
		if (path === '/api/troubleshooting/groups') {
			const items = url.searchParams.get('search') === 'no match' ? [] : [group];
			return json({ items, total: items.length, page: 1, page_size: 20 });
		}
		if (path === '/api/troubleshooting/groups/guides') return json({ items: [listItem] });
		if (path === '/api/troubleshooting/7' || path === '/api/troubleshooting/99') {
			detailRequests.push(path);
			return json(
				detail(
					Number(path.split('/').pop()),
					path.endsWith('/99') ? 'Direct linked guide' : listItem.title
				)
			);
		}
		if (path === '/api/troubleshooting/7/related' || path === '/api/troubleshooting/99/related') {
			return json({ items: [], total: 0 });
		}
		if (path === '/api/troubleshooting/devices') return json({ items: ['WIFI_TEST'] });
		if (path === '/api/troubleshooting/categories') {
			return json({
				items: [
					{ key: 'connection', label: 'Connection', sort_order: 1, built_in: true, guide_count: 1 }
				],
				total: 1
			});
		}
		if (path === '/api/troubleshooting/projects') return json({ items: [], total: 0 });
		if (path === '/api/devices') {
			return json({
				items: [
					{
						device_name: 'WIFI_TEST',
						source: 'DLL',
						functions: 1,
						parameters: 0,
						criteria: 0,
						examples: 0
					}
				],
				total: 1
			});
		}
		return json({ items: [], total: 0, page: 1, page_size: 50 });
	});
	return detailRequests;
}

test('starts in the guide library and waits for an explicit guide choice', async ({ page }) => {
	const detailRequests = await installFixtureApi(page);
	await page.goto('/troubleshooting');
	await expect(page.getByRole('heading', { name: 'Troubleshooting', level: 1 })).toBeVisible();
	await expect(page.getByLabel('Search troubleshooting guides')).toBeVisible();
	await expect(
		page.locator('section[aria-label="Troubleshooting guide library"]').getByText('Search', {
			exact: true
		})
	).toBeVisible();
	const groupButton = page.getByRole('button', { name: /CHECK_RX/ });
	await expect(groupButton).toBeVisible();
	await expect(page.getByRole('complementary', { name: 'Guide outline' })).toHaveCount(0);
	expect(detailRequests).toEqual([]);

	await page.getByLabel('Search troubleshooting guides').fill('timeout');
	await page.waitForResponse(
		(response) =>
			response.url().includes('/api/troubleshooting/groups?') &&
			response.url().includes('search=timeout')
	);
	await groupButton.click();
	await expect(page.getByRole('heading', { name: 'Guide results' })).toBeVisible();
	const titleButton = page.getByRole('button', { name: /RX timeout on startup/ });
	await expect(titleButton).toBeVisible();
	expect(page.url()).not.toContain('guide=7');
	expect(detailRequests).toEqual([]);

	await titleButton.click();
	await expect(page).toHaveURL(/guide=7/);
	await expect(page.getByRole('heading', { name: 'RX timeout on startup' })).toBeVisible();
	await expect(page.getByRole('complementary', { name: 'Guide outline' })).toBeVisible();

	await page.getByRole('button', { name: 'Back to guides' }).click();
	await expect(page.getByRole('heading', { name: 'Troubleshooting', level: 1 })).toBeVisible();
	await expect(page.getByRole('complementary', { name: 'Guide outline' })).toHaveCount(0);
	await expect(page.getByLabel('Search troubleshooting guides')).toHaveValue('timeout');
	await expect(page.getByRole('heading', { name: 'Guide results' })).toBeVisible();
});

test('direct links open guides outside the current browse results and browser history round trips', async ({
	page
}) => {
	await installFixtureApi(page);
	await page.goto('/troubleshooting?guide=99');
	await expect(page.getByRole('heading', { name: 'Direct linked guide' })).toBeVisible();
	await expect(page.getByRole('complementary', { name: 'Guide outline' })).toBeVisible();

	await page.getByRole('button', { name: 'Back to guides' }).click();
	await expect(page.getByRole('heading', { name: 'Troubleshooting', level: 1 })).toBeVisible();
	await page.goBack();
	await expect(page.getByRole('heading', { name: 'Direct linked guide' })).toBeVisible();
	await page.goForward();
	await expect(page.getByRole('heading', { name: 'Troubleshooting', level: 1 })).toBeVisible();
});

test('narrow library has no horizontal overflow and empty results can be reset', async ({
	page
}) => {
	await page.setViewportSize({ width: 390, height: 760 });
	await installFixtureApi(page);
	await page.goto('/troubleshooting');
	await page.getByLabel('Search troubleshooting guides').fill('no match');
	await expect(
		page.getByText('No troubleshooting guides match the current filters.')
	).toBeVisible();
	await expect(page.getByRole('button', { name: 'Reset filters' })).toBeVisible();
	const overflow = await page.evaluate(
		() => document.documentElement.scrollWidth - document.documentElement.clientWidth
	);
	expect(overflow).toBeLessThanOrEqual(1);
	await page.getByRole('button', { name: 'Reset filters' }).click();
	await expect(page.getByRole('button', { name: /CHECK_RX/ })).toBeVisible();
	await page.getByRole('button', { name: /CHECK_RX/ }).click();
	await page.getByRole('button', { name: /RX timeout on startup/ }).click();
	await expect(page.getByRole('heading', { name: 'RX timeout on startup' })).toBeInViewport();
});
