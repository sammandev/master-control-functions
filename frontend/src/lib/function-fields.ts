import { request } from './client';

export type FieldKind = 'parameters' | 'criteria';

export interface FunctionField {
	id: number;
	function_id: number;
	name: string;
	position: number | null;
	required: boolean;
	description: string;
	type: string;
	unit: string;
	default_value: string | null;
	allowed_values: string;
	cardinality: string;
	value_pattern: string;
	source_file: string;
	created_at: string;
	updated_at: string;
}

export interface FunctionFieldInput {
	name: string;
	position?: number | null;
	required?: boolean;
	description?: string;
	type?: string;
	unit?: string;
	default_value?: string | null;
	allowed_values?: string;
	cardinality?: string;
	value_pattern?: string;
	source_file?: string;
}

function url(fnId: number, kind: FieldKind, id?: number): string {
	return `/api/functions/${fnId}/${kind}${id ? `/${id}` : ''}`;
}

export async function listFunctionFields(
	fnId: number,
	kind: FieldKind
): Promise<{ items: FunctionField[] }> {
	return request(url(fnId, kind));
}

export async function createFunctionField(
	fnId: number,
	kind: FieldKind,
	body: FunctionFieldInput
): Promise<FunctionField> {
	return request(url(fnId, kind), json('POST', body));
}

export async function updateFunctionField(
	fnId: number,
	kind: FieldKind,
	id: number,
	body: FunctionFieldInput
): Promise<FunctionField> {
	return request(url(fnId, kind, id), json('PUT', body));
}

export async function deleteFunctionField(
	fnId: number,
	kind: FieldKind,
	id: number
): Promise<void> {
	await request<void>(url(fnId, kind, id), { method: 'DELETE' });
}

function json(method: string, body: unknown): RequestInit {
	return { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
}
