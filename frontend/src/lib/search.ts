import { request } from './client';

export interface SearchHit {
	type: string;
	id: number | string;
	title: string;
	subtitle: string;
	device: string;
	function_id: number | null;
	href: string;
	snippet?: string;
	matched_field?: string;
	rank?: number;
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
	options: { limit?: number; signal?: AbortSignal; types?: string[] } = {}
): Promise<SearchResponse> {
	const query = q.trim();
	if (!query) return { query: '', groups: [] };
	const qs = new URLSearchParams({ q: query });
	if (options.limit) qs.set('limit', String(options.limit));
	if (options.types?.length) qs.set('types', options.types.join(','));
	return request<SearchResponse>(`/api/search?${qs}`, { signal: options.signal });
}
