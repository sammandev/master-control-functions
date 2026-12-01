import { request } from './client';

export interface SearchHit {
	type: string;
	id: number | string;
	title: string;
	subtitle: string;
	device: string;
	function_id: number | null;
	href: string;
}

export interface SearchGroup {
	type: string;
	label: string;
	total: number;
	items: SearchHit[];
}

export interface SearchResponse {
	query: string;
	groups: SearchGroup[];
}

export async function searchCatalog(
	q: string,
	options: { limit?: number; signal?: AbortSignal } = {}
): Promise<SearchResponse> {
	const query = q.trim();
	if (!query) return { query: '', groups: [] };
	const qs = new URLSearchParams({ q: query });
	if (options.limit) qs.set('limit', String(options.limit));
	return request<SearchResponse>(`/api/search?${qs}`, { signal: options.signal });
}
