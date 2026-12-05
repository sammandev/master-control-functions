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
	created_at: '2026-01-01T00:00:00Z',
	updated_at: '2026-01-01T00:00:00Z'
};

const criterion = {
	...parameter,
	name: 'POWER',
	description: 'Minimum power',
	position: 1,
	required: false,
	type: 'double',
	value_pattern: ''
};

const script =
	'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=15&MODE=A=B&PEGARetryCount=0|POWER=-12&2G_TX_FIXTURE_SPEC-POWER=-3~5dB|1000|NEXT|FAIL';

function examples() {
	return [
		{
			id: 20,
			function_id: 7,
			script,
			meaning: 'Verify transmit power.',
			created_at: '2026-01-01T00:00:00Z',
			updated_at: '2026-01-01T00:00:00Z',
			script_issues: []
		},
		{
			id: 21,
			function_id: 7,
			script: 'SSH|SENDSTR_AND_WAITSTR|show status|ready|1000',
			meaning: '',
			created_at: '2026-01-01T00:00:00Z',
			updated_at: '2026-01-01T00:00:00Z',
			script_issues: []
		},
		{
			id: 22,
			function_id: 7,
			script: 'SSH|SENDSTR_AND_WAITSTR|a=b|ready|1000',
			meaning: 'Raw positional values may contain equals signs.',
			created_at: '2026-01-01T00:00:00Z',
			updated_at: '2026-01-01T00:00:00Z',
			script_issues: []
		},
		{
			id: 23,
			function_id: 7,
			script: 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|NULL|NULL|1000|NEXT|FAIL',
			meaning: 'No field usage.',
			created_at: '2026-01-01T00:00:00Z',
			updated_at: '2026-01-01T00:00:00Z',
			script_issues: []
		}
	];
}

async function installFixtureApi(page: Page) {
	const state = {
		examples: examples(),
		parameters: [parameter],
		criteria: [criterion],
		fieldWrites: [] as { method: string; path: string; body: Record<string, unknown> }[],
		deleted: [] as number[],
		puts: 0
	};
	await page.route('**/api/**', async (route) => {
		const request = route.request();
		const url = new URL(request.url());
		const path = url.pathname;
		const method = request.method();
		const json = (body: unknown, status = 200) =>
			route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });

		if (method === 'GET' && path === '/api/devices/WIFI_TEST/functions') {
			return json({ items: [fn], total: 1, page: 1, page_size: 50, selected: fn });
		}
		if (method === 'GET' && path === '/api/devices/WIFI_TEST') {
			return json({
				device_name: 'WIFI_TEST',
				source: 'DLL',
				description: '',
				created_at: '2026-01-01T00:00:00Z',
				updated_at: '2026-01-01T00:00:00Z'
			});
		}
		if (method === 'GET' && path === '/api/devices') {
			return json({
				items: [
					{
						device_name: 'WIFI_TEST',
						source: 'DLL',
						functions: 1,
						parameters: 1,
						criteria: 1,
						examples: state.examples.length
					}
				],
				total: 1
			});
		}
		if (method === 'GET' && path === '/api/functions/7/parameters')
			return json({ items: state.parameters });
		if (method === 'GET' && path === '/api/functions/7/criteria')
			return json({ items: state.criteria });
		if (
			(method === 'POST' || method === 'PUT') &&
			/^\/api\/functions\/7\/(parameters|criteria)(\/\d+)?$/.test(path)
		) {
			const body = request.postDataJSON() as Record<string, unknown>;
			state.fieldWrites.push({ method, path, body });
			const isParameter = path.includes('/parameters');
			const rows = isParameter ? state.parameters : state.criteria;
			const base = isParameter ? parameter : criterion;
			const id = method === 'PUT' ? Number(path.split('/').at(-1)) : 500 + state.fieldWrites.length;
			const row = { ...base, ...body, id, function_id: 7 } as typeof parameter;
			if (method === 'POST') rows.push(row);
			else {
				const index = rows.findIndex((item) => item.id === id);
				if (index >= 0) rows[index] = row;
			}
			return json(row);
		}
		if (method === 'GET' && path === '/api/functions/7/examples') {
			const pageNumber = Number(url.searchParams.get('page') ?? '1');
			const pageSize = Number(url.searchParams.get('page_size') ?? '20');
			const start = (pageNumber - 1) * pageSize;
			return json({
				items: state.examples.slice(start, start + pageSize),
				total: state.examples.length,
				page: pageNumber,
				page_size: pageSize
			});
		}
		if (method === 'PUT' && /^\/api\/functions\/7\/examples\/\d+$/.test(path)) {
			state.puts += 1;
			return json({});
		}
		if (method === 'DELETE' && /^\/api\/functions\/7\/examples\/\d+$/.test(path)) {
			const id = Number(path.split('/').at(-1));
			state.deleted.push(id);
			state.examples = state.examples.filter((row) => row.id !== id);
			return route.fulfill({ status: 204, body: '' });
		}
		if (method === 'GET' && path === '/api/functions/options') return json({ items: [] });
		if (method === 'GET' && path === '/api/functions/facets') {
			return json({
				sources: [],
				interfaces: [],
				categories: [],
				execution_roles: [],
				execution_phases: []
			});
		}
		return json({ items: [], total: 0, page: 1, page_size: 50 });
	});
	return state;
}

let fixture: Awaited<ReturnType<typeof installFixtureApi>>;

test.beforeEach(async ({ page }) => {
	fixture = await installFixtureApi(page);
});

test('Reference groups fields, collapses sections, and restores dialog focus', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	const reference = page.getByRole('tabpanel', { name: 'Reference' });
	await expect(page.getByRole('tab', { name: 'Reference' })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	for (const name of ['Parameters', 'Criteria', 'Examples']) {
		await expect(reference.getByRole('button', { name: `Collapse ${name}` })).toHaveAttribute(
			'aria-expanded',
			'true'
		);
	}
	await reference.getByRole('button', { name: 'Collapse Criteria' }).click();
	await expect(reference.getByRole('table', { name: 'Criteria' })).toBeHidden();
	await expect(reference.getByRole('table', { name: 'Parameters' })).toBeVisible();
	await reference.getByRole('button', { name: 'Expand Criteria' }).click();
	await reference.getByRole('table', { name: 'Parameters' }).getByText('Antenna port').click();
	const parameterDialog = page.getByRole('dialog', { name: 'Parameter Details' });
	await expect(parameterDialog).toBeVisible();
	await expect(parameterDialog.getByText('<port>', { exact: true })).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(reference.getByRole('button', { name: 'ANT', exact: true })).toBeFocused();
	await reference.getByRole('button', { name: 'POWER', exact: true }).press('Enter');
	await expect(page.getByRole('dialog', { name: 'Criteria Details' })).toContainText(
		'Minimum power'
	);
});

test('legacy criteria deep link selects Reference and highlights only the criterion row', async ({
	page
}) => {
	await page.goto('/devices/WIFI_TEST?function=7&tab=criteria&field=11');
	await expect(page.getByRole('tab', { name: 'Reference' })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.locator('#criteria-11')).toHaveClass(/highlighted/);
	await expect(page.locator('#parameters-11')).not.toHaveClass(/highlighted/);
});

test('legacy examples deep link selects Reference and highlights the example', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7&tab=examples&example=20');
	await expect(page.getByRole('tab', { name: 'Reference' })).toHaveAttribute(
		'aria-selected',
		'true'
	);
	await expect(page.locator('#example-20')).toHaveClass(/highlighted/);
});

test('example usage groups named fields and keeps positional text raw', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	const reference = page.getByRole('tabpanel', { name: 'Reference' });
	const modern = page.locator('#example-20');
	await expect(modern.locator('code')).toHaveText(script);
	await expect(modern.getByLabel('Fields used in script').getByText('Parameters')).toBeVisible();
	await expect(
		modern.getByLabel('Fields used in script').getByText('ANT', { exact: true })
	).toBeVisible();
	await expect(
		modern.getByLabel('Fields used in script').getByText('MODE', { exact: true })
	).toBeVisible();
	await expect(
		modern.getByLabel('Fields used in script').getByText('PEGARetryCount', { exact: true })
	).toBeVisible();
	await expect(modern.getByLabel('Fields used in script').getByText('Criteria')).toBeVisible();
	await expect(
		modern.getByLabel('Fields used in script').getByText('POWER', { exact: true })
	).toBeVisible();
	await expect(
		modern
			.getByLabel('Fields used in script')
			.getByText('2G_TX_FIXTURE_SPEC-POWER', { exact: true })
	).toBeVisible();

	const exampleOrder = await modern.evaluate((card) => {
		const usage = card.querySelector('.example-usage');
		const pre = card.querySelector('pre');
		const meaning = card.querySelector('.meaning');
		return {
			usageBeforeScript: Boolean(
				usage && pre && usage.compareDocumentPosition(pre) & Node.DOCUMENT_POSITION_FOLLOWING
			),
			scriptBeforeMeaning: Boolean(
				pre && meaning && pre.compareDocumentPosition(meaning) & Node.DOCUMENT_POSITION_FOLLOWING
			)
		};
	});
	expect(exampleOrder).toEqual({ usageBeforeScript: true, scriptBeforeMeaning: true });

	const raw = page.locator('#example-21');
	await expect(raw.getByText('Raw parameters')).toBeVisible();
	await expect(raw.getByText('show status', { exact: true })).toBeVisible();
	await expect(raw.getByText('Raw criteria')).toBeVisible();
	await expect(raw.getByText('ready', { exact: true })).toBeVisible();
	await expect(raw.getByText('No description recorded.')).toBeVisible();
	await expect(page.locator('#example-22').getByText('a=b', { exact: true })).toBeVisible();
	await expect(page.locator('#example-23')).toContainText(
		'No parameters or criteria in this script.'
	);
	await expect(reference).toBeVisible();
});

test('copy action writes the exact script to the clipboard', async ({ page, context }) => {
	await context.grantPermissions(['clipboard-read', 'clipboard-write']);
	await page.goto('/devices/WIFI_TEST?function=7');
	await page.locator('#example-20').getByRole('button', { name: 'Copy example' }).click();
	await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(script);
});

test('example edit dialog carries the current value and Cancel sends no write', async ({
	page
}) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	await page.locator('#example-20').getByRole('button', { name: 'Edit example' }).click();
	const dialog = page.getByRole('dialog', { name: 'Edit Example' });
	await expect(dialog.getByLabel('Script')).toHaveValue(script);
	await expect(dialog.getByLabel('Meaning')).toHaveValue('Verify transmit power.');
	await dialog.getByRole('button', { name: 'Cancel' }).click();
	await expect(dialog).toBeHidden();
	expect(fixture.puts).toBe(0);
});

test('delete example requires confirmation and confirmed delete removes it', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	const card = page.locator('#example-20');
	await card.getByRole('button', { name: 'Delete example' }).click();
	const confirmation = page.getByRole('alertdialog', { name: 'Delete Example' });
	await expect(confirmation).toContainText('This removes the example from this Function.');
	await confirmation.getByRole('button', { name: 'Cancel' }).click();
	await expect(card).toBeVisible();
	expect(fixture.deleted).toEqual([]);

	await card.getByRole('button', { name: 'Delete example' }).click();
	await page
		.getByRole('alertdialog', { name: 'Delete Example' })
		.getByRole('button', { name: 'Delete example' })
		.click();
	await expect(page.locator('#example-20')).toHaveCount(0);
	await expect(page.locator('#example-21')).toBeVisible();
	expect(fixture.deleted).toEqual([20]);
});

test('mobile Reference contains long scripts without document horizontal overflow', async ({
	page
}) => {
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/devices/WIFI_TEST?function=7');
	await expect(page.getByRole('tabpanel', { name: 'Reference' })).toBeVisible();
	await expect(page.locator('#example-20').locator('pre')).toBeVisible();
	const table = page.getByRole('table', { name: 'Parameters' });
	const actions = table.getByRole('button', { name: 'Delete ANT' });
	await expect(actions).toBeVisible();
	const actionBounds = (await actions.boundingBox())!;
	expect(actionBounds.x + actionBounds.width).toBeLessThanOrEqual(390);
	const scrollRight = await actions.evaluate(
		(button) => button.closest('.table-scroll')?.getBoundingClientRect().right
	);
	expect(scrollRight).toBeLessThanOrEqual(390);
	expect(
		await page.locator('#example-20 pre').evaluate((block) => block.scrollWidth > block.clientWidth)
	).toBe(true);
	const widths = await page.evaluate(() => ({
		scroll: document.documentElement.scrollWidth,
		client: document.documentElement.clientWidth
	}));
	expect(widths.scroll).toBeLessThanOrEqual(widths.client);
});

test('section header whitespace toggles without triggering Add', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	for (const title of ['Parameters', 'Criteria', 'Examples']) {
		const region = page.getByRole('region', { name: title, exact: true });
		const header = region.locator('header');
		const box = (await header.boundingBox())!;
		const position = { x: Math.floor(box.width / 2), y: Math.floor(box.height / 2) };
		const backgroundBefore = await header.evaluate(
			(node) => getComputedStyle(node).backgroundColor
		);
		await header.hover({ position });
		expect(await header.evaluate((node) => getComputedStyle(node).backgroundColor)).toBe(
			backgroundBefore
		);
		await header.click({ position });
		await expect(
			region.getByRole('button', { name: `Expand ${title}`, exact: true })
		).toHaveAttribute('aria-expanded', 'false');
		await header.click({ position });
		await expect(
			region.getByRole('button', { name: `Collapse ${title}`, exact: true })
		).toHaveAttribute('aria-expanded', 'true');
	}

	const parameters = page.getByRole('region', { name: 'Parameters', exact: true });
	await parameters.getByRole('button', { name: 'Add parameter', exact: true }).click();
	await expect(page.getByRole('dialog', { name: /add parameter/i })).toBeVisible();
	await expect(
		parameters.getByRole('button', { name: 'Collapse Parameters', exact: true })
	).toHaveAttribute('aria-expanded', 'true');
});

test('field tables sort all rows before paginating independently', async ({ page }) => {
	fixture.parameters.splice(
		0,
		fixture.parameters.length,
		...Array.from({ length: 12 }, (_, i) => ({
			...parameter,
			id: i + 100,
			position: i + 1,
			name: `FIELD_${String(12 - i).padStart(2, '0')}`,
			required: i % 2 === 0
		}))
	);
	fixture.criteria.splice(
		0,
		fixture.criteria.length,
		...Array.from({ length: 12 }, (_, i) => ({
			...criterion,
			id: i + 200,
			position: i + 1,
			name: `CRIT_${String(12 - i).padStart(2, '0')}`,
			required: i % 2 === 0
		}))
	);
	await page.goto('/devices/WIFI_TEST?function=7');
	const parameters = page.getByRole('region', { name: 'Parameters', exact: true });
	const criteria = page.getByRole('region', { name: 'Criteria', exact: true });
	await expect(parameters.locator('tbody tr')).toHaveCount(10);
	await expect(parameters).toContainText('Showing 1-10 of 12');
	await expect(criteria).toContainText('Showing 1-10 of 12');
	await expect(parameters.getByRole('columnheader')).toHaveText([
		'Position',
		'Name',
		'Type',
		'Status',
		'Description',
		'Actions'
	]);
	const rangeBox = (await parameters
		.getByText('Showing 1-10 of 12', { exact: true })
		.boundingBox())!;
	const pageSizeBox = (await parameters
		.getByRole('combobox', { name: 'Parameters rows per page', exact: true })
		.boundingBox())!;
	const previousBox = (await parameters
		.getByRole('button', { name: 'Previous page', exact: true })
		.boundingBox())!;
	const pageNumberBox = (await parameters
		.getByRole('spinbutton', { name: 'Page number', exact: true })
		.boundingBox())!;
	const nextBox = (await parameters
		.getByRole('button', { name: 'Next page', exact: true })
		.boundingBox())!;
	expect(rangeBox.x + rangeBox.width).toBeLessThanOrEqual(pageSizeBox.x);
	expect(pageSizeBox.x + pageSizeBox.width).toBeLessThanOrEqual(previousBox.x);
	expect(previousBox.x + previousBox.width).toBeLessThanOrEqual(pageNumberBox.x);
	expect(pageNumberBox.x + pageNumberBox.width).toBeLessThanOrEqual(nextBox.x);

	const pageNumber = parameters.getByRole('spinbutton', { name: 'Page number', exact: true });
	await pageNumber.fill('2');
	await pageNumber.press('Enter');
	await expect(parameters.locator('tbody tr')).toHaveCount(2);
	await expect(parameters).toContainText('Showing 11-12 of 12');
	await expect(criteria).toContainText('Showing 1-10 of 12');
	await expect(criteria.locator('tbody tr').first()).toContainText('CRIT_12');
	await parameters.getByRole('button', { name: 'Previous page', exact: true }).click();
	await expect(parameters.locator('tbody tr')).toHaveCount(10);
	await pageNumber.fill('99');
	await pageNumber.press('Tab');
	await expect(pageNumber).toHaveValue('2');
	await parameters.getByRole('button', { name: 'Previous page', exact: true }).click();
	await expect(parameters).toContainText('Showing 1-10 of 12');

	const nameSort = parameters.getByRole('button', { name: 'Name', exact: true });
	await nameSort.click();
	await expect(parameters).toContainText('Showing 1-10 of 12');
	await expect(parameters.locator('tbody tr').first()).toContainText('FIELD_01');
	await expect(parameters.getByRole('columnheader', { name: 'Name', exact: true })).toHaveAttribute(
		'aria-sort',
		'ascending'
	);
	await nameSort.click();
	await expect(parameters.locator('tbody tr').first()).toContainText('FIELD_12');
	await expect(parameters.getByRole('columnheader', { name: 'Name', exact: true })).toHaveAttribute(
		'aria-sort',
		'descending'
	);

	await parameters.getByRole('button', { name: 'Status', exact: true }).click();
	const rows = parameters.locator('tbody tr');
	for (const index of [0, 1, 2, 3, 4, 5]) {
		await expect(rows.nth(index).locator('td').nth(3)).toHaveText('Optional');
	}
	for (const index of [6, 7, 8, 9]) {
		await expect(rows.nth(index).locator('td').nth(3)).toHaveText('Required');
	}
	const sizeSelect = parameters.getByRole('combobox', {
		name: 'Parameters rows per page',
		exact: true
	});
	await parameters.getByRole('button', { name: 'Next page', exact: true }).click();
	await sizeSelect.click();
	await expect(page.getByRole('option')).toHaveText(['5', '10', '20', '50']);
	await page.keyboard.press('Home');
	await page.keyboard.press('Enter');
	await expect(parameters.locator('tbody tr')).toHaveCount(5);
	await expect(parameters).toContainText('Showing 1-5 of 12');
});

test('field deep links open the page containing the highlighted row', async ({ page }) => {
	fixture.criteria.splice(
		0,
		fixture.criteria.length,
		...Array.from({ length: 12 }, (_, i) => ({
			...criterion,
			id: i + 200,
			position: i + 1,
			name: `DEEP_${String(i + 1).padStart(2, '0')}`
		}))
	);
	await page.goto('/devices/WIFI_TEST?function=7&tab=criteria&field=211');
	const criteria = page.getByRole('region', { name: 'Criteria', exact: true });
	await expect(criteria).toContainText('Showing 11-12 of 12');
	await expect(page.locator('#criteria-211')).toHaveClass(/highlighted/);
	await criteria.getByRole('button', { name: 'Previous page', exact: true }).click();
	await expect(criteria).toContainText('Showing 1-10 of 12');
	await expect(page.locator('#criteria-211')).toHaveCount(0);
});

test('field dialog requires explicit status and nonblank description', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	const parameters = page.getByRole('region', { name: 'Parameters', exact: true });
	await parameters.getByRole('button', { name: 'Add parameter', exact: true }).click();
	const dialog = page.getByRole('dialog', { name: /add parameter/i });
	const required = dialog.getByRole('combobox', { name: 'Required', exact: true });
	await expect(required).toHaveText('Choose Required or Optional');
	await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('TEST_FIELD');
	await dialog
		.getByRole('textbox', { name: 'Description', exact: true })
		.fill('Useful description.');
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	expect(fixture.fieldWrites).toHaveLength(0);
	await expect(dialog).toBeVisible();
	await expect(required).toHaveAttribute('aria-invalid', 'true');
	await expect(required).toHaveAttribute('aria-describedby', 'field-required-error');

	await required.click();
	await page.getByRole('option', { name: 'Optional', exact: true }).click();
	await dialog.getByRole('textbox', { name: 'Description', exact: true }).fill('   ');
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(dialog.getByText('Enter a description.', { exact: true })).toBeVisible();
	expect(fixture.fieldWrites).toHaveLength(0);

	await dialog
		.getByRole('textbox', { name: 'Description', exact: true })
		.fill('Useful description.');
	await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('   ');
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(dialog.getByText('Enter a name.', { exact: true })).toBeVisible();
	expect(fixture.fieldWrites).toHaveLength(0);

	await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('TEST_FIELD');
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(dialog).toBeHidden();
	expect(fixture.fieldWrites).toHaveLength(1);
	expect(fixture.fieldWrites[0]).toMatchObject({
		method: 'POST',
		path: '/api/functions/7/parameters'
	});
	expect(fixture.fieldWrites[0].body).toMatchObject({
		name: 'TEST_FIELD',
		description: 'Useful description.',
		required: false
	});

	await page
		.getByRole('region', { name: 'Criteria', exact: true })
		.getByRole('button', { name: 'Edit POWER', exact: true })
		.click();
	const editDialog = page.getByRole('dialog', { name: /edit criteria/i });
	await expect(editDialog).toBeVisible();
	const editRequired = editDialog.getByRole('combobox', { name: 'Required', exact: true });
	await expect(editRequired).toHaveText('Optional');
	await editRequired.click();
	await page.getByRole('option', { name: 'Required', exact: true }).click();
	await editDialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(editDialog).toBeHidden();
	expect(fixture.fieldWrites).toHaveLength(2);
	expect(fixture.fieldWrites[1]).toMatchObject({
		method: 'PUT',
		path: '/api/functions/7/criteria/11'
	});
	expect(fixture.fieldWrites[1].body.required).toBe(true);
});

test('field dialogs reject duplicate positions using all rows of the same kind', async ({
	page
}) => {
	fixture.parameters.splice(
		0,
		fixture.parameters.length,
		...Array.from({ length: 12 }, (_, i) => ({
			...parameter,
			id: i + 100,
			position: i + 1,
			name: `POSITION_${i + 1}`
		})),
		{ ...parameter, id: 150, position: 20, name: 'POSITION_20' }
	);
	await page.goto('/devices/WIFI_TEST?function=7');
	await page
		.getByRole('region', { name: 'Parameters', exact: true })
		.getByRole('button', { name: 'Add parameter', exact: true })
		.click();
	const dialog = page.getByRole('dialog', { name: /add parameter/i });
	await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('NEW_POSITION');
	await dialog.getByRole('textbox', { name: 'Description', exact: true }).fill('Position check.');
	await dialog.getByRole('combobox', { name: 'Required', exact: true }).click();
	await page.getByRole('option', { name: 'Optional', exact: true }).click();
	await dialog.getByLabel('Position').fill('20');
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(dialog.getByText('Position 20 is already in use.', { exact: true })).toBeVisible();
	expect(fixture.fieldWrites).toHaveLength(0);
	await dialog.getByLabel('Position').fill('');
	await dialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(dialog).toBeHidden();
	expect(fixture.fieldWrites[0].body.position).toBeNull();

	await page
		.getByRole('region', { name: 'Criteria', exact: true })
		.getByRole('button', { name: 'Edit POWER', exact: true })
		.click();
	const editDialog = page.getByRole('dialog', { name: /edit criteria/i });
	await editDialog.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(editDialog).toBeHidden();
	expect(fixture.fieldWrites).toHaveLength(2);
	expect(fixture.fieldWrites[1].method).toBe('PUT');
});

test('field row details and action clicks stay separate', async ({ page }) => {
	await page.goto('/devices/WIFI_TEST?function=7');
	const row = page.getByRole('table', { name: 'Parameters' }).locator('tbody tr').first();
	const actionCell = row.locator('.actions-column');
	const box = (await actionCell.boundingBox())!;
	await actionCell.click({ position: { x: 3, y: Math.floor(box.height / 2) } });
	await expect(page.getByRole('dialog')).toHaveCount(0);

	await row.getByRole('button', { name: 'Edit ANT', exact: true }).click();
	const editDialog = page.getByRole('dialog', { name: /edit parameter/i });
	await expect(editDialog).toBeVisible();
	await expect(editDialog.getByLabel('Name')).toHaveValue('ANT');
	await editDialog.getByRole('button', { name: 'Cancel' }).click();

	const descriptionCell = row.locator('.description-column');
	await descriptionCell.hover();
	await expect
		.poll(() => descriptionCell.evaluate((node) => getComputedStyle(node).backgroundColor))
		.not.toBe('rgba(0, 0, 0, 0)');
	const editButton = row.getByRole('button', { name: 'Edit ANT', exact: true });
	await editButton.hover();
	await expect
		.poll(() => descriptionCell.evaluate((node) => getComputedStyle(node).backgroundColor))
		.toBe('rgba(0, 0, 0, 0)');
	await expect
		.poll(() => editButton.evaluate((node) => getComputedStyle(node).backgroundColor))
		.not.toBe('rgba(0, 0, 0, 0)');

	await descriptionCell.click();
	const details = page.getByRole('dialog', { name: 'Parameter Details' });
	await expect(details).toBeVisible();
	await expect(details).toContainText('Antenna port');
	await expect(details.getByRole('heading', { name: 'Definition' })).toBeVisible();
	await expect(details.getByRole('heading', { name: 'Values & constraints' })).toBeVisible();
	await expect(details.getByRole('button', { name: 'Close', exact: true })).toHaveCount(0);
	await details.getByRole('button', { name: 'Close dialog' }).click();
	await expect(page.getByRole('button', { name: 'ANT', exact: true })).toBeFocused();
});
test('repeated header clicks keep the selected sort column', async ({ page }) => {
	fixture.parameters.splice(
		0,
		fixture.parameters.length,
		{ ...parameter, id: 301, position: 1, name: 'MID' },
		{ ...parameter, id: 302, position: 2, name: 'ZETA' },
		{ ...parameter, id: 303, position: 3, name: 'ALPHA' }
	);
	await page.goto('/devices/WIFI_TEST?function=7');
	const parameters = page.getByRole('region', { name: 'Parameters', exact: true });
	const table = parameters.getByRole('table', { name: 'Parameters' });
	const nameSort = parameters.getByRole('button', { name: 'Name', exact: true });
	for (const [firstName, ariaSort] of [
		['ALPHA', 'ascending'],
		['ZETA', 'descending'],
		['MID', null],
		['ALPHA', 'ascending']
	] as const) {
		await nameSort.click();
		const header = parameters.getByRole('columnheader', { name: 'Name', exact: true });
		if (ariaSort) await expect(header).toHaveAttribute('aria-sort', ariaSort);
		else {
			await expect(header).not.toHaveAttribute('aria-sort', /.+/);
			await expect(nameSort.locator('svg.lucide-arrow-up-down')).toBeVisible();
		}
		await expect(table.locator('tbody tr').first()).toContainText(firstName);
	}
	await expect(
		parameters.getByRole('columnheader', { name: 'Position', exact: true })
	).not.toHaveAttribute('aria-sort', /.+/);
	await expect(table).toBeVisible();
});
