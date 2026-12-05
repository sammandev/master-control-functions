import { page } from 'vitest/browser';
import { afterEach, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import ComposePanel from '../../src/lib/components/ComposePanel.svelte';

const fields = {
	function: { source: 'DLL', interface: 'WIFI_TEST', name: 'TX_MULTI_VERIFICATION' },
	parameters: [
		{
			name: 'ANT',
			position: 1,
			required: true,
			device_name: 'WIFI_TEST',
			resolved: true,
			type: 'int',
			unit: '',
			default_value: '15',
			allowed_values: '',
			cardinality: 'SINGLE'
		}
	],
	criteria: []
};

afterEach(() => vi.restoreAllMocks());

function mockComposeApi(
	script = 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=15|NULL|10000|NEXT|FAIL',
	currentFields: () => typeof fields = () => fields
) {
	const calls: { url: string; method: string; body: string }[] = [];
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		const method = init?.method ?? 'GET';
		const body = String(init?.body ?? '');
		if (url === '/api/functions/7/compose/fields') return Response.json(currentFields());
		if (url === '/api/functions/7/compose' && method === 'POST') return Response.json({ script });
		if (url.startsWith('/api/sequences') && method === 'GET') {
			return Response.json({ items: [], total: 0, page: 1, page_size: 100 });
		}
		if (url === '/api/sequences' && method === 'POST') {
			calls.push({ url, method, body });
			return Response.json({ id: 3, name: 'TX smoke', description: '', steps: [] });
		}
		throw new Error(`Unexpected request: ${method} ${url}`);
	});
	return calls;
}

it('creates a sequence with the composed function step', async () => {
	const calls = mockComposeApi();
	render(ComposePanel, { fnId: 7 });
	await expect.element(page.getByRole('heading', { name: 'Compose' })).toBeVisible();
	await page.getByRole('textbox', { name: 'New sequence name' }).fill('TX smoke');
	await page.getByRole('button', { name: 'Create sequence' }).click();
	expect(calls).toHaveLength(1);
	expect(JSON.parse(calls[0].body)).toMatchObject({
		name: 'TX smoke',
		steps: [
			{
				function_source: 'DLL',
				function_interface: 'WIFI_TEST',
				function_name: 'TX_MULTI_VERIFICATION',
				parameters: { ANT: '15' },
				timeout_ms: '10000',
				flow: 'NEXT',
				on_fail: 'FAIL',
				device_name: 'WIFI_TEST'
			}
		]
	});
});

it('clears the stale script and disables saving while a revision composes', async () => {
	mockComposeApi();
	render(ComposePanel, { fnId: 7 });
	const save = page.getByRole('button', { name: 'Save as example' });
	const copy = page.getByRole('button', { name: 'Copy' });
	await expect.element(save).toBeEnabled();
	await expect.element(copy).toBeVisible();
	await page.getByRole('textbox', { name: /ANT/ }).fill('3');
	await expect.element(copy).not.toBeInTheDocument();
	await expect.element(save).toBeDisabled();
	await expect.element(save).toBeEnabled();
	await expect.element(copy).toBeVisible();
});

it('uses the current Function identity when a rename happens while Compose is open', async () => {
	let currentFields = fields;
	const calls = mockComposeApi(undefined, () => currentFields);
	render(ComposePanel, { fnId: 7 });
	await expect.element(page.getByRole('heading', { name: 'Compose' })).toBeVisible();
	currentFields = {
		...fields,
		function: { source: 'EXE', interface: 'WIFI_RENAMED', name: 'TX_RENAMED' }
	};
	await page.getByRole('textbox', { name: 'New sequence name' }).fill('TX smoke');
	await page.getByRole('button', { name: 'Create sequence' }).click();
	await expect.poll(() => calls.length).toBe(1);
	expect(JSON.parse(calls[0].body).steps[0]).toMatchObject({
		function_source: 'EXE',
		function_interface: 'WIFI_RENAMED',
		function_name: 'TX_RENAMED'
	});
});

it('locks the sequence destination while the step is being saved', async () => {
	const calls: string[] = [];
	let fieldsLookups = 0;
	let finishLookup: (() => void) | undefined;
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		const method = init?.method ?? 'GET';
		if (url === '/api/functions/7/compose/fields') {
			fieldsLookups++;
			if (fieldsLookups === 2) {
				return new Promise<Response>((resolve) => {
					finishLookup = () => resolve(Response.json(fields));
				});
			}
			return Response.json(fields);
		}
		if (url === '/api/functions/7/compose' && method === 'POST') {
			return Response.json({ script: 'script' });
		}
		if (url.startsWith('/api/sequences') && method === 'GET') {
			return Response.json({ items: [], total: 0, page: 1, page_size: 100 });
		}
		if (url === '/api/sequences' && method === 'POST') {
			calls.push(String(init?.body ?? ''));
			return Response.json({ id: 3, name: 'TX smoke', description: '', steps: [] });
		}
		throw new Error(`Unexpected request: ${method} ${url}`);
	});
	render(ComposePanel, { fnId: 7 });
	await expect.element(page.getByRole('heading', { name: 'Compose' })).toBeVisible();
	await page.getByRole('textbox', { name: 'New sequence name' }).fill('TX smoke');
	const create = document.querySelector<HTMLButtonElement>('.sequence-actions button');
	create?.click();
	create?.click();
	await expect.element(page.getByRole('button', { name: 'Choose sequence' })).toBeDisabled();
	finishLookup?.();
	await expect.poll(() => calls.length).toBe(1);
});

const importedRateFields = {
	function: { source: 'DLL', interface: 'WIFI_TEST', name: 'BRCM_PA_PREDICTION' },
	parameters: [
		{
			name: 'DATA_RATE',
			position: 1,
			required: true,
			device_name: 'WIFI_TEST',
			resolved: true,
			type: 'int',
			unit: '',
			default_value: 'MCS0\nOFDM6\nCCK11',
			allowed_values: '[0..99]',
			cardinality: 'SINGLE'
		}
	],
	criteria: [
		{
			name: 'PA_UPDATE_LIMIT_LOWER',
			position: 1,
			required: true,
			device_name: 'WIFI_TEST',
			resolved: true,
			type: 'float',
			unit: '',
			default_value: '',
			allowed_values: '',
			cardinality: 'SINGLE'
		},
		{
			name: 'PA_UPDATE_LIMIT_UPPER',
			position: 2,
			required: true,
			device_name: 'WIFI_TEST',
			resolved: true,
			type: 'float',
			unit: '',
			default_value: '',
			allowed_values: '',
			cardinality: 'SINGLE'
		}
	]
};

function mockImportedRateApi(serverError = false) {
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		const method = init?.method ?? 'GET';
		if (url === '/api/functions/7/compose/fields') return Response.json(importedRateFields);
		if (url === '/api/functions/7/compose' && method === 'POST') {
			if (serverError) {
				return Response.json({ error: 'compose service unavailable' }, { status: 500 });
			}
			const payload = JSON.parse(String(init?.body ?? '{}')) as {
				parameters: Record<string, string>;
				criteria: Record<string, string>;
			};
			const validation: Record<string, string> = {};
			if (payload.parameters.DATA_RATE !== 'MCS0') validation.DATA_RATE = 'must be an integer';
			if (!payload.criteria.PA_UPDATE_LIMIT_LOWER) {
				validation['criteria.PA_UPDATE_LIMIT_LOWER'] = 'is required';
			}
			if (!payload.criteria.PA_UPDATE_LIMIT_UPPER) {
				validation['criteria.PA_UPDATE_LIMIT_UPPER'] = 'is required';
			}
			if (Object.keys(validation).length) {
				return Response.json({ error: 'validation failed', fields: validation }, { status: 422 });
			}
			return Response.json({
				script: 'DLLWIFI_TEST|BRCM_PA_PREDICTION|DATA_RATE=MCS0|NULL|10000|NEXT|FAIL'
			});
		}
		if (url.startsWith('/api/sequences') && method === 'GET') {
			return Response.json({ items: [], total: 0, page: 1, page_size: 100 });
		}
		throw new Error(`Unexpected request: ${method} ${url}`);
	});
}

it('uses the first imported data rate default and lists missing criteria in the preview', async () => {
	mockImportedRateApi();
	render(ComposePanel, { fnId: 7 });
	const rate = page.getByRole('textbox', { name: /DATA_RATE/ });
	await expect.element(rate).toHaveValue('MCS0');
	const preview = page.getByRole('region', { name: 'Script preview' });
	await expect.element(preview.getByText(/PA_UPDATE_LIMIT_LOWER/)).toBeVisible();
	await expect.element(preview.getByText(/PA_UPDATE_LIMIT_UPPER/)).toBeVisible();
	await expect.element(page.getByRole('button', { name: 'Copy' })).not.toBeInTheDocument();
	const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
	await page.getByRole('textbox', { name: /PA_UPDATE_LIMIT_LOWER/ }).fill('-50');
	await page.getByRole('textbox', { name: /PA_UPDATE_LIMIT_UPPER/ }).fill('50');
	const quoted = '"DLLWIFI_TEST|BRCM_PA_PREDICTION|DATA_RATE=MCS0|NULL|10000|NEXT|FAIL"';
	await expect.element(preview.getByText(quoted)).toBeVisible();
	await expect.element(preview.getByText('Live preview')).not.toBeInTheDocument();
	await page.getByRole('button', { name: 'Copy' }).click();
	expect(writeText).toHaveBeenCalledWith(quoted);
});

it('shows the server compose error in the imported data rate preview', async () => {
	mockImportedRateApi(true);
	render(ComposePanel, { fnId: 7 });
	await expect
		.element(
			page.getByRole('region', { name: 'Script preview' }).getByText('compose service unavailable')
		)
		.toBeVisible();
});
