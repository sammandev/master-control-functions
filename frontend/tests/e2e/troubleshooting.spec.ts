import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test, type APIRequestContext } from '@playwright/test';

// Documentation-layout troubleshooting coverage. This replaces the pre-redesign
// pagination/sidebar contract with behavior-level coverage for the current
// grouped documentation navigation and guide reader.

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

async function createGuide(
	request: APIRequestContext,
	marker: string,
	overrides: Record<string, unknown> = {}
) {
	const res = await request.post('/api/troubleshooting', {
		data: {
			title: `${marker} guide`,
			description: `Operator summary for ${marker}.`,
			category: 'connection',
			device_name: 'WIFI_TEST',
			function_name: 'TX_MULTI_VERIFICATION',
			symptom: '> [!WARNING]\n> **Power loss** causes retries\n\n- Check cable',
			root_cause: `Long diagnostic context before ${marker} root cause marker and after.`,
			test_log_normal: 'normal log',
			test_log_debug: 'debug log',
			notes: 'Use **INI** quoting carefully.',
			steps: [
				{
					title: 'Inspect',
					instruction: 'Run **carefully**.',
					script_snippet: 'LINE 1\n  INDENTED',
					verification: 'Prompt **returns**'
				}
			],
			...overrides
		}
	});
	expect(res.status(), 'create troubleshooting guide').toBe(201);
	return (await res.json()) as { id: number; title: string };
}

test.beforeAll(async ({ request }) => {
	await seed(request);
});

test('opens a deep-linked guide with documentation outline and rendered Markdown', async ({
	page,
	request
}) => {
	const marker = `E2E_DOC_${Date.now()}`;
	const guide = await createGuide(request, marker);
	await page.goto(`/troubleshooting?guide=${guide.id}`);

	await expect(page.getByRole('heading', { name: guide.title })).toBeVisible();
	await expect(page.getByText('WIFI_TEST / TX_MULTI_VERIFICATION')).toBeVisible();
	const copyMainHeight = await page.locator('.copy-page-main').evaluate((el) => el.getBoundingClientRect().height);
	const copyTriggerHeight = await page
		.locator('.copy-page-menu-trigger')
		.evaluate((el) => el.getBoundingClientRect().height);
	expect(copyTriggerHeight).toBeCloseTo(copyMainHeight, 1);
	const resolutionDivider = await page.locator('#guide-resolution').evaluate((el) => {
		const style = getComputedStyle(el);
		return { width: style.borderTopWidth, style: style.borderTopStyle };
	});
	expect(resolutionDivider).toEqual({ width: '1px', style: 'solid' });
	await expect(page.getByText('Last updated')).toBeVisible();
	await expect(page.getByText('Power loss')).toBeVisible();
	await expect(page.getByText('WARNING')).toBeVisible();
	await expect(page.getByText('carefully', { exact: true })).toBeVisible();
	await expect(page.locator('.step-card pre')).toContainText('LINE 1');
	await expect(page.getByRole('navigation', { name: 'Page outline' })).toBeVisible();

	await page
		.getByRole('navigation', { name: 'Page outline' })
		.getByRole('link', { name: 'Possible causes' })
		.click();
	await expect(page).toHaveURL(/#guide-root-cause$/);
	await expect(page.locator('#guide-root-cause')).toContainText(`${marker} root cause marker`);
});

test('copies canonical Markdown for the selected guide', async ({ page, context, request }) => {
	const marker = `E2E_COPY_${Date.now()}`;
	const guide = await createGuide(request, marker);
	await context.grantPermissions(['clipboard-read', 'clipboard-write']);
	await page.goto(`/troubleshooting?guide=${guide.id}`);
	await expect(page.getByRole('heading', { name: guide.title })).toBeVisible();

	await page.getByRole('button', { name: 'Copy page options' }).click();
	await page.getByRole('menuitem', { name: 'Copy Markdown' }).click();
	await expect
		.poll(() => page.evaluate(() => navigator.clipboard.readText()))
		.toContain(`# ${guide.title}`);
	const copied = await page.evaluate(() => navigator.clipboard.readText());
	expect(copied).toContain('## Observed Symptom');
	expect(copied).toContain('```text\nLINE 1\n  INDENTED\n```');
});

test('submits one feedback vote with an optional note and renders aggregate counts', async ({
	page,
	request
}) => {
	const marker = `E2E_FEEDBACK_${Date.now()}`;
	const guide = await createGuide(request, marker);
	await page.goto(`/troubleshooting?guide=${guide.id}`);
	await expect(page.getByText('Was this guide helpful?')).toBeVisible();
	await expect(page.getByText('0 helpful')).toBeVisible();

	const yes = page.getByRole('button', { name: 'Yes' });
	await yes.focus();
	await expect(yes).toBeFocused();
	await page.keyboard.press('Enter');
	await page.getByLabel('Feedback note (optional)').fill('Resolved the verification failure');
	await page.getByRole('button', { name: 'Submit feedback' }).click();
	await expect(page.getByText('1 helpful')).toBeVisible();
	await expect(page.getByText('0 not helpful')).toBeVisible();

	const stored = await request.get(`/api/troubleshooting/${guide.id}`);
	const detail = (await stored.json()) as {
		feedback: { helpful_count: number; not_helpful_count: number };
	};
	expect(detail.feedback).toEqual({ helpful_count: 1, not_helpful_count: 0 });
});

test('search exposes highlighted snippets and type filtering for guide content', async ({
	page,
	request
}) => {
	const marker = `ZXQ_SNIPPET_${Date.now()}`;
	const guide = await createGuide(request, marker, {
		title: `Search target guide ${Date.now()}`,
		description: 'Guide used for root-cause search coverage.'
	});
	await page.goto('/');
	await page.getByRole('button', { name: /Search catalog/ }).click();
	await page.getByRole('button', { name: 'troubleshooting', exact: true }).click();
	await page.getByRole('combobox', { name: 'Search catalog' }).fill(marker);

	const result = page.getByRole('option', { name: new RegExp(guide.title) });
	await expect(result).toBeVisible();
	await expect(result.locator('mark').first()).toBeVisible();
	await expect(result).toContainText(`${marker} root cause marker`);
	await page.keyboard.press('Escape');
	await expect(page.getByRole('combobox', { name: 'Search catalog' })).toBeHidden();
});

test('mobile navigation leaves the guide canvas usable without horizontal overflow', async ({
	page,
	request
}) => {
	const marker = `E2E_MOBILE_${Date.now()}`;
	const guide = await createGuide(request, marker);
	await page.setViewportSize({ width: 390, height: 800 });
	await page.goto(`/troubleshooting?guide=${guide.id}`);
	await expect(page.getByRole('heading', { name: guide.title })).toBeVisible();

	await page.getByRole('button', { name: 'Toggle navigation' }).click();
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', true);
	await page.keyboard.press('Escape');
	await expect(page.locator('#main-content')).toHaveJSProperty('inert', false);
	const overflow = await page.evaluate(
		() => document.documentElement.scrollWidth - document.documentElement.clientWidth
	);
	expect(overflow).toBeLessThanOrEqual(0);
});
