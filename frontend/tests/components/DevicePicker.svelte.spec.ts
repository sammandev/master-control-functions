import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import DevicePicker from '../../src/lib/components/DevicePicker.svelte';

afterEach(() => vi.restoreAllMocks());

describe('DevicePicker', () => {
	it('loads devices when an initial summary list is empty', async () => {
		const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
			Response.json({
				items: [{ device_name: 'WIFI_TEST', functions: 0, parameters: 0, criteria: 0, examples: 0 }]
			})
		);

		render(DevicePicker, {
			device: '',
			summaries: [],
			onValueChange: vi.fn()
		});

		await page.getByRole('button', { name: 'Device: Legacy Global' }).click();
		await expect.element(page.getByRole('option', { name: 'WIFI_TEST' })).toBeVisible();
		expect(fetchMock.mock.calls[0]?.[0]).toBe('/api/devices');
	});

	it('keeps the trigger as a button while showing an invalid state', async () => {
		render(DevicePicker, {
			device: '',
			summaries: [{ device_name: '', functions: 0, parameters: 0, criteria: 0, examples: 0 }],
			invalid: true,
			describedBy: 'device-error',
			onValueChange: vi.fn()
		});

		const trigger = page.getByRole('button', { name: 'Device: Legacy Global' });
		await expect.element(trigger).toHaveAttribute('aria-invalid', 'true');
		await expect.element(trigger).toHaveAttribute('aria-describedby', 'device-error');
	});

	it('selects an existing device from the list', async () => {
		const onValueChange = vi.fn();
		render(DevicePicker, {
			device: '',
			summaries: [
				{ device_name: '', functions: 0, parameters: 0, criteria: 0, examples: 0 },
				{ device_name: 'WIFI_TEST', functions: 0, parameters: 0, criteria: 0, examples: 0 }
			],
			onValueChange
		});

		await page.getByRole('button', { name: 'Device: Legacy Global' }).click();
		await page.getByRole('option', { name: 'WIFI_TEST' }).click();
		expect(onValueChange).toHaveBeenCalledWith('WIFI_TEST');
	});

	it('creates a new device from an unmatched search term', async () => {
		const onValueChange = vi.fn();
		const onCreateDevice = vi.fn().mockResolvedValue(undefined);
		render(DevicePicker, {
			device: '',
			summaries: [
				{ device_name: 'WIFI_TEST', functions: 0, parameters: 0, criteria: 0, examples: 0 }
			],
			onValueChange,
			onCreateDevice
		});

		await page.getByRole('button', { name: 'Device: Legacy Global' }).click();
		await page.getByRole('combobox', { name: 'Search devices' }).fill('NEW_DEVICE');
		await page.getByRole('button', { name: 'Create device “NEW_DEVICE”' }).click();
		await page.getByRole('button', { name: 'Create', exact: true }).click();
		expect(onCreateDevice).toHaveBeenCalledWith('NEW_DEVICE', undefined);
		expect(onValueChange).toHaveBeenCalledWith('NEW_DEVICE');
	});

	it('offers no create row without an onCreateDevice handler', async () => {
		render(DevicePicker, {
			device: '',
			summaries: [
				{ device_name: 'WIFI_TEST', functions: 0, parameters: 0, criteria: 0, examples: 0 }
			],
			onValueChange: vi.fn()
		});

		await page.getByRole('button', { name: 'Device: Legacy Global' }).click();
		await page.getByRole('combobox', { name: 'Search devices' }).fill('NEW_DEVICE');
		await expect
			.element(page.getByRole('button', { name: /Create device/ }))
			.not.toBeInTheDocument();
		await expect.element(page.getByText('No devices match your search.')).toBeVisible();
	});
});
