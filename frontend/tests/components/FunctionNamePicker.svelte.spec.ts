import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import FunctionNamePicker from '../../src/lib/components/FunctionNamePicker.svelte';

afterEach(() => vi.restoreAllMocks());

function mockFunctions(items: { name: string; interface: string }[]) {
	return vi.spyOn(globalThis, 'fetch').mockResolvedValue(
		Response.json({
			items: items.map((item, index) => ({
				id: index + 1,
				source: 'DLL',
				interface: item.interface,
				name: item.name,
				description: '',
				convention: null,
				category: '',
				execution_role: '',
				execution_phase: '',
				created_at: '',
				updated_at: ''
			})),
			total: items.length,
			page: 1,
			page_size: 500
		})
	);
}

describe('FunctionNamePicker', () => {
	it('lists function names scoped to the device interface', async () => {
		const fetchMock = mockFunctions([
			{ name: 'TX_POWER', interface: 'WIFI_TEST' },
			{ name: 'RX_POWER', interface: 'WIFI_TEST' }
		]);

		render(FunctionNamePicker, {
			device: 'WIFI_TEST',
			value: '',
			onCreateFunction: vi.fn()
		});

		await page.getByRole('button', { name: 'Related Function Name: Select function' }).click();
		await expect.element(page.getByRole('option', { name: 'TX_POWER' })).toBeVisible();
		await expect.element(page.getByRole('option', { name: 'RX_POWER' })).toBeVisible();
		const url = String(fetchMock.mock.calls[0]?.[0]);
		expect(url).toContain('/api/functions?');
		expect(url).toContain('interface=WIFI_TEST');
	});

	it('selects an existing function name', async () => {
		mockFunctions([{ name: 'TX_POWER', interface: 'WIFI_TEST' }]);

		render(FunctionNamePicker, {
			device: 'WIFI_TEST',
			value: '',
			onCreateFunction: vi.fn()
		});

		await page.getByRole('button', { name: 'Related Function Name: Select function' }).click();
		await page.getByRole('option', { name: 'TX_POWER' }).click();
		await expect
			.element(page.getByRole('button', { name: 'Related Function Name: TX_POWER' }))
			.toBeVisible();
	});

	it('creates a new function from an unmatched search term', async () => {
		mockFunctions([{ name: 'TX_POWER', interface: 'WIFI_TEST' }]);
		const onCreateFunction = vi.fn().mockResolvedValue(undefined);

		render(FunctionNamePicker, {
			device: 'WIFI_TEST',
			value: '',
			onCreateFunction
		});

		await page.getByRole('button', { name: 'Related Function Name: Select function' }).click();
		await page.getByRole('combobox', { name: 'Search functions' }).fill('NEW_FN');
		await page.getByRole('button', { name: 'Create function “NEW_FN” on WIFI_TEST' }).click();
		await page.getByRole('combobox', { name: 'Source', exact: true }).click();
		await page.getByRole('option', { name: 'BUILT-IN', exact: true }).click();
		await page.getByRole('button', { name: 'Create', exact: true }).click();
		expect(onCreateFunction).toHaveBeenCalledWith('NEW_FN', 'BUILT-IN');
		await expect
			.element(page.getByRole('button', { name: 'Related Function Name: NEW_FN' }))
			.toBeVisible();
	});

	it('clears the value through the none option', async () => {
		mockFunctions([{ name: 'TX_POWER', interface: 'WIFI_TEST' }]);

		render(FunctionNamePicker, {
			device: 'WIFI_TEST',
			value: 'TX_POWER',
			onCreateFunction: vi.fn()
		});

		await page.getByRole('button', { name: 'Related Function Name: TX_POWER' }).click();
		await page.getByRole('option', { name: 'None (no function)' }).click();
		await expect
			.element(page.getByRole('button', { name: 'Related Function Name: Select function' }))
			.toBeVisible();
	});
});
