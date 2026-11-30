import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import LinksPanel from '../../src/lib/components/LinksPanel.svelte';
import type { LinkRow } from '../../src/lib/links.ts';

function linkRow(overrides: Partial<LinkRow>): LinkRow {
	return {
		id: 0,
		function_source: 'SRC',
		function_name: 'FN',
		device_name: '',
		name: 'LINK',
		position: null,
		required: false,
		source_file: 'book.xlsx',
		resolved: true,
		definition_id: 1,
		created_at: '2026-01-01T00:00:00Z',
		updated_at: '2026-01-01T00:00:00Z',
		...overrides
	};
}

const rowA = linkRow({ id: 1, name: 'PARAM_A', device_name: 'WIFI_TEST', position: 1 });
const rowB = linkRow({ id: 2, name: 'PARAM_B', device_name: 'BLE_TEST', position: 2 });

function mockApi() {
	const puts: { url: string; body: Record<string, unknown> }[] = [];
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		if (init?.method === 'PUT') {
			puts.push({ url, body: JSON.parse(String(init.body)) });
			const row = url.endsWith('/1') ? rowA : rowB;
			return Response.json({ ...row, ...puts[puts.length - 1].body });
		}
		if (url.includes('/api/devices')) {
			return Response.json({ items: [] });
		}
		if (url.endsWith('/api/functions/7/parameter-links')) {
			return Response.json({ items: [rowA, rowB] });
		}
		return new Response('not found', { status: 404 });
	});
	return puts;
}

afterEach(() => vi.restoreAllMocks());

describe('LinksPanel', () => {
	it('keeps an open row edit when another row toggles required', async () => {
		const puts = mockApi();
		render(LinksPanel, {
			fnId: 7,
			kind: 'parameter-links',
			defKind: 'parameter-definitions',
			noun: 'parameter',
			onCountChange: vi.fn()
		});

		// Open the inline editor on row A and change its position.
		await page.getByRole('button', { name: 'Actions for PARAM_A' }).click();
		await page.getByRole('menuitem', { name: 'Edit' }).click();
		const positionInput = page.getByRole('spinbutton', { name: 'Position' });
		await positionInput.fill('9');

		// Toggle required on row B: it must not touch row A's edit form.
		await page.getByRole('checkbox', { name: 'Toggle required for PARAM_B' }).click();

		// Row A's editor still shows the user's edit.
		await expect.element(positionInput).toHaveValue(9);

		// Saving row A writes row A's edited values, not row B's.
		await page.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(puts).toHaveLength(2));

		const putB = puts.find((p) => p.url.endsWith('/parameter-links/2'));
		const putA = puts.find((p) => p.url.endsWith('/parameter-links/1'));
		expect(putB?.body).toMatchObject({ device_name: 'BLE_TEST', position: 2, required: true });
		expect(putA?.body).toMatchObject({ device_name: 'WIFI_TEST', position: 9, required: false });
	});
});
