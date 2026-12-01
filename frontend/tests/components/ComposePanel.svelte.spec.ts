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

function mockComposeApi(script = 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=15|NULL|10000|NEXT|FAIL') {
	const calls: { url: string; method: string; body: string }[] = [];
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		const method = init?.method ?? 'GET';
		const body = String(init?.body ?? '');
		if (url === '/api/functions/7/compose/fields') return Response.json(fields);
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
	await expect.element(save).toBeEnabled();
	await page.getByRole('textbox', { name: /ANT/ }).fill('3');
	await expect.element(save).toBeDisabled();
	await expect.element(save).toBeEnabled();
});
