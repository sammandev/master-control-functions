// Typed client for the device catalog. Device names and Function
// interfaces share one catalog (blank = Global); the reserved
// path segment "_global" addresses the blank device. HTTP plumbing from the
// shared client.
import { ApiError, request } from './client';

export const GLOBAL_DEVICE_SEGMENT = '_global';

// URL segment for a device value: the blank device maps to the reserved
// segment; everything else is percent-encoded ("TEST PROGRAM" → TEST%20PROGRAM).
export function devicePath(deviceName: string): string {
	return deviceName === '' ? GLOBAL_DEVICE_SEGMENT : encodeURIComponent(deviceName);
}

// Link into the device browser: the route href for a device value.
export function deviceHref(deviceName: string): string {
	return `/devices/${devicePath(deviceName)}`;
}

// Shared styling for the app's accent links into (and inside) the device
// browser — deep links from the Devices directory and other catalog
// navigation. Accent
// text, underline until hover, and a visible focus ring. The count-cell
// variant drops font-medium so the number keeps the table's weight.
const focusRingClass =
	'outline-none focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring';
export const deviceLinkClass = `font-medium text-primary underline hover:no-underline ${focusRingClass}`;
export const deviceCountLinkClass = `text-primary underline hover:no-underline ${focusRingClass}`;
export const deviceBadgeLinkClass = `no-underline ${focusRingClass}`;

export type DeviceSource = 'BUILT-IN' | 'DLL';

export interface DeviceSummary {
	device_name: string;
	source?: DeviceSource | null;
	sources?: DeviceSource[];
	functions: number;
	parameters: number;
	criteria: number;
	examples: number;
}

export function deviceTypeLabel(device: Pick<DeviceSummary, 'source' | 'sources'>): string {
	return device.source ?? (device.sources?.length ? device.sources.join(' / ') : 'Unassigned');
}

export interface DeviceListResult {
	items: DeviceSummary[];
	total: number;
}

export async function listDevices(): Promise<DeviceListResult> {
	return request<DeviceListResult>('/api/devices');
}

// A registered Device is web-native (ADR-0005 precedent, ADR-0010): it
// carries registry metadata and is not exported.
export interface RegisteredDevice {
	device_name: string;
	source?: DeviceSource | null;
	description?: string | null;
	created_at: string;
	updated_at: string;
}

export async function createDevice(
	deviceName: string,
	source?: DeviceSource,
	description?: string
): Promise<RegisteredDevice> {
	return request<RegisteredDevice>('/api/devices', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ device_name: deviceName, source, description })
	});
}

// Names that cannot survive a URL path segment: "." and ".." collapse
// during dot-segment normalization, so writes for them go to the
// collection endpoints carrying device_name in the body instead.
const pathUnsafeDeviceNames = new Set(['.', '..']);

export async function deleteDevice(deviceName: string, confirmation: string): Promise<void> {
	const unsafe = pathUnsafeDeviceNames.has(deviceName);
	await request<void>(unsafe ? '/api/devices' : `/api/devices/${devicePath(deviceName)}`, {
		method: 'DELETE',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(unsafe ? { device_name: deviceName, confirmation } : { confirmation })
	});
}

export async function renameDevice(
	deviceName: string,
	newName: string,
	description?: string,
	source?: DeviceSource
): Promise<RegisteredDevice> {
	const unsafe = pathUnsafeDeviceNames.has(deviceName);
	const base = unsafe
		? { device_name: deviceName, new_name: newName }
		: { device_name: newName };
	// undefined keys drop out of JSON.stringify, so omitted fields leave the
	// stored values untouched (backend upserts only when present).
	let body: Record<string, unknown> = base;
	if (description !== undefined) body = { ...body, description };
	if (source !== undefined) body = { ...body, source };
	return request<RegisteredDevice>(
		unsafe ? '/api/devices' : `/api/devices/${devicePath(deviceName)}`,
		{
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body)
		}
	);
}

// Registry metadata for one device, or null when the device is only derived
// from content (unregistered devices answer 404 and carry no description).
export async function getDevice(deviceName: string): Promise<RegisteredDevice | null> {
	try {
		return await request<RegisteredDevice>(`/api/devices/${devicePath(deviceName)}`);
	} catch (e) {
		if (e instanceof ApiError && e.status === 404) return null;
		throw e;
	}
}

export interface DeviceFunctionRow {
	id: number;
	source: string;
	interface: string;
	name: string;
	description: string | null;
	convention: number | null;
	category: string | null;
	execution_role: string | null;
	execution_phase: string | null;
	updated_at: string;
}

export interface DeviceListPage<T> {
	items: T[];
	total: number;
	page: number;
	page_size: number;
}

// Query params for the device-scoped Function list: `search` matches
// name + description like the catalog; `search_all` also covers source,
// interface and category like the device tab's filter box did. `sort`
// accepts the server's named keys (name, source, interface, category,
// updated_at); `function_id` moves to the page holding the row and
// `selected_id` returns the row as `selected` when it belongs to the
// filtered match set.
export interface DeviceFunctionsParams {
	search?: string;
	search_all?: string;
	source?: string;
	interface?: string;
	category?: string;
	execution_role?: string;
	execution_phase?: string;
	sort?: string;
	order?: 'asc' | 'desc';
	page?: number;
	page_size?: number;
	function_id?: number;
	selected_id?: number;
}

export interface DeviceFunctionsResult extends DeviceListPage<DeviceFunctionRow> {
	selected?: DeviceFunctionRow;
}

export async function listDeviceFunctions(
	deviceName: string,
	params: DeviceFunctionsParams = {}
): Promise<DeviceFunctionsResult> {
	const query = new URLSearchParams();
	if (params.search) query.set('search', params.search);
	if (params.search_all) query.set('search_all', params.search_all);
	if (params.source) query.set('source', params.source);
	if (params.interface) query.set('interface', params.interface);
	if (params.category) query.set('category', params.category);
	if (params.execution_role) query.set('execution_role', params.execution_role);
	if (params.execution_phase) query.set('execution_phase', params.execution_phase);
	if (params.sort) query.set('sort', params.sort);
	if (params.order) query.set('order', params.order);
	if (params.page) query.set('page', String(params.page));
	if (params.page_size) query.set('page_size', String(params.page_size));
	if (params.function_id) query.set('function_id', String(params.function_id));
	if (params.selected_id) query.set('selected_id', String(params.selected_id));
	return request<DeviceFunctionsResult>(
		`/api/devices/${devicePath(deviceName)}/functions?${query}`
	);
}
