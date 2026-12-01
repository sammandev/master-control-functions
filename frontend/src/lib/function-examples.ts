import { request } from './client';
import type { ScriptIssue } from './mcp';

export interface FunctionExample {
	id: number;
	function_id: number;
	script: string;
	meaning: string;
	created_at: string;
	updated_at: string;
	script_issues?: ScriptIssue[];
}

export interface FunctionExampleInput {
	script: string;
	meaning: string;
}

export interface FunctionExampleListResult {
	items: FunctionExample[];
	total: number;
	page: number;
	page_size: number;
}

function json(method: string, body: FunctionExampleInput): RequestInit {
	return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
}

export async function listFunctionExamples(
	fnId: number,
	params: { page?: number; page_size?: number } = {}
): Promise<FunctionExampleListResult> {
	const qs = new URLSearchParams();
	if (params.page) qs.set('page', String(params.page));
	if (params.page_size) qs.set('page_size', String(params.page_size));
	return request(`/api/functions/${fnId}/examples${qs.size ? `?${qs}` : ''}`);
}

export async function createFunctionExample(
	fnId: number,
	body: FunctionExampleInput
): Promise<FunctionExample> {
	return request(`/api/functions/${fnId}/examples`, json('POST', body));
}

export async function updateFunctionExample(
	fnId: number,
	id: number,
	body: FunctionExampleInput
): Promise<FunctionExample> {
	return request(`/api/functions/${fnId}/examples/${id}`, json('PUT', body));
}

export async function deleteFunctionExample(fnId: number, id: number): Promise<void> {
	await request<void>(`/api/functions/${fnId}/examples/${id}`, { method: 'DELETE' });
}
