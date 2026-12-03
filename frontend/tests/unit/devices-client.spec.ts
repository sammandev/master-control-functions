import { afterEach, expect, test, vi } from 'vitest';
import { deleteDevice, renameDevice } from '../../src/lib/devices';

function mockFetch(body: unknown = {}, status = 200) {
	const fetchMock = vi.fn(async () => Response.json(body, { status }));
	vi.stubGlobal('fetch', fetchMock);
	return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

test('dot-only device writes use collection routes with the stored name in the body', async () => {
	const fetchMock = mockFetch({ device_name: 'RECOVERED' });
	await renameDevice('..', 'recovered');
	expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/devices', {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ device_name: '..', new_name: 'recovered' })
	});

	await deleteDevice('.', 'DELETE .');
	expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/devices', {
		method: 'DELETE',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ device_name: '.', confirmation: 'DELETE .' })
	});
});

test('ordinary device writes keep path routes', async () => {
	const fetchMock = mockFetch({ device_name: 'RENAMED' });
	await renameDevice('TEST DEVICE', 'RENAMED');
	expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/devices/TEST%20DEVICE', {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ device_name: 'RENAMED' })
	});

	await deleteDevice('TEST DEVICE', 'DELETE TEST DEVICE');
	expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/devices/TEST%20DEVICE', {
		method: 'DELETE',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ confirmation: 'DELETE TEST DEVICE' })
	});
});
