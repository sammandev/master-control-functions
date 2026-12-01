import { request } from './client';
import type { FunctionRow } from './api';

export type ReviewKind = 'parameter' | 'criterion' | 'example';
export type ReviewReason =
	| 'orphan'
	| 'cross_device'
	| 'ambiguous'
	| 'duplicate'
	| 'unlinked_definition'
	| 'missing_function';
export type ReviewStatus = 'pending' | 'assigned' | 'discarded';

export interface ReviewItem {
	id: number;
	kind: ReviewKind;
	reason: ReviewReason;
	status: ReviewStatus;
	function_source: string;
	function_interface: string;
	function_name: string;
	device_name: string;
	name: string;
	payload: Record<string, unknown>;
	resolved_function_id: number | null;
	created_at: string;
}

export interface ReviewListResult {
	items: ReviewItem[];
	total: number;
	page: number;
	page_size: number;
	global_functions: FunctionRow[];
	counts: { pending: number; global_functions: number };
}

export interface ReviewListParams {
	kind?: ReviewKind;
	reason?: ReviewReason;
	status?: ReviewStatus;
	search?: string;
	page?: number;
	page_size?: number;
}

export async function listReview(params: ReviewListParams = {}): Promise<ReviewListResult> {
	const qs = new URLSearchParams();
	for (const key of ['kind', 'reason', 'status', 'search'] as const) {
		const value = params[key];
		if (value) qs.set(key, value);
	}
	if (params.page) qs.set('page', String(params.page));
	if (params.page_size) qs.set('page_size', String(params.page_size));
	const suffix = qs.size ? `?${qs}` : '';
	return request<ReviewListResult>(`/api/review${suffix}`);
}

export async function getReviewSummary(): Promise<{ pending: number; global_functions: number }> {
	return request('/api/review/summary');
}

export async function assignReviewItem(id: number, functionId: number): Promise<ReviewItem> {
	return request<ReviewItem>(`/api/review/${id}/assign`, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ function_id: functionId })
	});
}

export async function discardReviewItems(ids: number[]): Promise<{ discarded: number }> {
	return request<{ discarded: number }>('/api/review/discard', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ ids })
	});
}
