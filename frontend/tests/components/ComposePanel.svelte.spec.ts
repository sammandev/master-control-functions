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

it('clears the stale script and disables saving while a revision composes', async () => {
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		const method = init?.method ?? 'GET';
		if (url === '/api/functions/7/compose/fields') return Response.json(fields);
		if (url === '/api/functions/7/compose' && method === 'POST') {
			return Response.json({
				script: 'DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=15|NULL|10000|NEXT|FAIL'
			});
		}
		throw new Error(`Unexpected request: ${method} ${url}`);
	});
	render(ComposePanel, { fnId: 7 });
	const save = page.getByRole('button', { name: 'Save as example' });
	await expect.element(save).toBeEnabled();
	await page.getByRole('textbox', { name: /ANT/ }).fill('3');
	await expect.element(save).toBeDisabled();
	await expect.element(save).toBeEnabled();
});
