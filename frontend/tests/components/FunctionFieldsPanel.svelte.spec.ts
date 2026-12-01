import { page } from 'vitest/browser';
import { afterEach, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import FunctionFieldsPanel from '../../src/lib/components/FunctionFieldsPanel.svelte';

const field = {
	id: 11,
	function_id: 7,
	name: 'ANT',
	position: 2,
	required: true,
	description: 'Antenna port',
	type: 'int',
	unit: '',
	default_value: '15',
	allowed_values: '',
	cardinality: 'one',
	value_pattern: '',
	source_file: 'fixture',
	created_at: '2026-01-01T00:00:00Z',
	updated_at: '2026-01-01T00:00:00Z'
};

afterEach(() => vi.restoreAllMocks());

it('lists owned parameters and edits one in place', async () => {
	let putBody = '';
	let saved = false;
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		if (url === '/api/functions/7/parameters' && !init?.method) {
			return Response.json({
				items: [{ ...field, description: saved ? 'Edited antenna port' : field.description }]
			});
		}
		if (url === '/api/functions/7/parameters/11' && init?.method === 'PUT') {
			putBody = String(init.body);
			saved = true;
			return Response.json({ ...field, description: 'Edited antenna port' });
		}
		throw new Error(`Unexpected request: ${init?.method ?? 'GET'} ${url}`);
	});

	render(FunctionFieldsPanel, { fnId: 7, kind: 'parameters' });
	await expect.element(page.getByText('ANT')).toBeVisible();
	await expect.element(page.getByText('Antenna port')).toBeVisible();
	await page.getByRole('button', { name: 'Edit ANT' }).click();
	await page.getByRole('textbox', { name: 'Description' }).fill('Edited antenna port');
	await page.getByRole('spinbutton', { name: 'Position' }).fill('2');
	await page.getByRole('button', { name: 'Save' }).click();
	expect(JSON.parse(putBody)).toMatchObject({
		name: 'ANT',
		position: 2,
		required: true,
		description: 'Edited antenna port'
	});
	await expect.element(page.getByText('Edited antenna port')).toBeVisible();
});
