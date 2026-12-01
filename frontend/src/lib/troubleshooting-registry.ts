import { request } from './client';

export interface TroubleshootingCategory {
	key: string;
	label: string;
	sort_order: number;
	built_in: boolean;
	guide_count: number;
}

export interface TroubleshootingCategoryInput {
	label: string;
	sort_order?: number;
}

export interface TroubleshootingRegistryListResult<T> {
	items: T[];
	total: number;
}

const categoriesUrl = '/api/troubleshooting/categories';
const projectsUrl = '/api/troubleshooting/projects';
const jsonHeaders = { 'Content-Type': 'application/json' };

export function listTroubleshootingCategories(): Promise<
	TroubleshootingRegistryListResult<TroubleshootingCategory>
> {
	return request<TroubleshootingRegistryListResult<TroubleshootingCategory>>(categoriesUrl);
}

export function createTroubleshootingCategory(
	body: TroubleshootingCategoryInput
): Promise<TroubleshootingCategory> {
	return request<TroubleshootingCategory>(categoriesUrl, {
		method: 'POST',
		headers: jsonHeaders,
		body: JSON.stringify(body)
	});
}

export function updateTroubleshootingCategory(
	key: string,
	body: TroubleshootingCategoryInput
): Promise<TroubleshootingCategory> {
	return request<TroubleshootingCategory>(`${categoriesUrl}/${encodeURIComponent(key)}`, {
		method: 'PUT',
		headers: jsonHeaders,
		body: JSON.stringify(body)
	});
}

export function reorderTroubleshootingCategory(
	key: string,
	withKey: string
): Promise<{ items: TroubleshootingCategory[] }> {
	return request<{ items: TroubleshootingCategory[] }>(`${categoriesUrl}/reorder`, {
		method: 'POST',
		headers: jsonHeaders,
		body: JSON.stringify({ key, with_key: withKey })
	});
}

export async function deleteTroubleshootingCategory(
	key: string,
	reassignTo: string
): Promise<void> {
	await request<null>(
		`${categoriesUrl}/${encodeURIComponent(key)}?reassign_to=${encodeURIComponent(reassignTo)}`,
		{ method: 'DELETE' }
	);
}

export type TroubleshootingProject = TroubleshootingCategory;
export type TroubleshootingProjectInput = TroubleshootingCategoryInput;

export function listTroubleshootingProjects(): Promise<
	TroubleshootingRegistryListResult<TroubleshootingProject>
> {
	return request<TroubleshootingRegistryListResult<TroubleshootingProject>>(projectsUrl);
}

export function createTroubleshootingProject(
	body: TroubleshootingProjectInput
): Promise<TroubleshootingProject> {
	return request<TroubleshootingProject>(projectsUrl, {
		method: 'POST',
		headers: jsonHeaders,
		body: JSON.stringify(body)
	});
}

export function updateTroubleshootingProject(
	key: string,
	body: TroubleshootingProjectInput
): Promise<TroubleshootingProject> {
	return request<TroubleshootingProject>(`${projectsUrl}/${encodeURIComponent(key)}`, {
		method: 'PUT',
		headers: jsonHeaders,
		body: JSON.stringify(body)
	});
}

export function reorderTroubleshootingProject(
	key: string,
	withKey: string
): Promise<{ items: TroubleshootingProject[] }> {
	return request<{ items: TroubleshootingProject[] }>(`${projectsUrl}/reorder`, {
		method: 'POST',
		headers: jsonHeaders,
		body: JSON.stringify({ key, with_key: withKey })
	});
}

export async function deleteTroubleshootingProject(key: string): Promise<void> {
	await request<null>(`${projectsUrl}/${encodeURIComponent(key)}`, { method: 'DELETE' });
}
