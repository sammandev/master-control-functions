// Client for the MCP catalog contract (ADR-0012): audited script grammar,
// script-key audits and readiness for script-audit-mcp.
import { request } from './client';

export type ReadinessStatus = 'ready' | 'bundle_ready' | 'not_ready';
export type GrammarScope = 'line' | 'bundle';

export interface ScriptIssue {
	field: string;
	code: string;
	message: string;
}

export interface Grammar {
	encoding: 'raw' | 'named';
	scope: GrammarScope;
	audited_by: string;
	audited_at: string;
	note: string;
}

export interface ScriptKey {
	kind: 'parameter' | 'criterion';
	name: string;
	scope: GrammarScope;
	audited_by: string;
	audited_at: string;
	note: string;
}

export interface ReadinessField {
	name: string;
	device_name: string;
	required: boolean;
	has_definition: boolean;
	script_key_scope: '' | GrammarScope;
}

export interface Readiness {
	function_id: number;
	device: string;
	status: ReadinessStatus;
	grammar: Grammar | null;
	line: { ready: boolean; issues: ScriptIssue[] };
	bundle: { ready: boolean; issues: ScriptIssue[] };
	parameters: ReadinessField[];
	criteria: ReadinessField[];
	warnings: ScriptIssue[];
}

export interface McpReadinessSummaryItem {
	function_id: number;
	source: string;
	interface: string;
	name: string;
	status: ReadinessStatus;
	grammar_encoding: '' | 'raw' | 'named';
	grammar_scope: '' | GrammarScope;
	line_issue_count: number;
	bundle_issue_count: number;
	warning_count: number;
	parameter_count: number;
	criteria_count: number;
	unaudited_line_key_count: number;
	unaudited_bundle_key_count: number;
}

export interface McpReadinessSummary {
	items: McpReadinessSummaryItem[];
	counts: Record<ReadinessStatus, number>;
	total: number;
}

export interface BulkKeyRef {
	kind: ScriptKey['kind'];
	name: string;
}

export interface BulkKeyResult {
	function_id: number;
	function: string;
	status: 'eligible' | 'audited' | 'skipped';
	reason: string;
	grammar_encoding: '' | 'raw' | 'named';
	grammar_scope: '' | GrammarScope;
	key_count: number;
	keys: BulkKeyRef[];
}

export interface BulkKeyPreviewResponse {
	eligible_function_count: number;
	skipped_function_count: number;
	candidate_key_count: number;
	results: BulkKeyResult[];
}

export interface BulkKeyCommitResponse {
	audited_function_count: number;
	skipped_function_count: number;
	applied_key_count: number;
	results: BulkKeyResult[];
}

const json = { 'Content-Type': 'application/json' };

export function listReadinessSummary(): Promise<McpReadinessSummary> {
	return request('/api/mcp-readiness');
}

export function previewBulkScriptKeys(input: {
	function_ids: number[];
	scope: GrammarScope;
}): Promise<BulkKeyPreviewResponse> {
	return request('/api/mcp-readiness/script-keys/preview', {
		method: 'POST',
		headers: json,
		body: JSON.stringify(input)
	});
}

export function bulkAuditScriptKeys(input: {
	function_ids: number[];
	scope: GrammarScope;
	audited_by: string;
	note?: string;
	reviewed_keys: Array<{ function_id: number; kind: ScriptKey['kind']; name: string }>;
}): Promise<BulkKeyCommitResponse> {
	return request('/api/mcp-readiness/script-keys/bulk', {
		method: 'POST',
		headers: json,
		body: JSON.stringify(input)
	});
}

export function getReadiness(fnId: number, device = ''): Promise<Readiness> {
	const qs = device ? `?device=${encodeURIComponent(device)}` : '';
	return request<Readiness>(`/api/functions/${fnId}/mcp-readiness${qs}`);
}

export function getGrammar(
	fnId: number
): Promise<{ grammar: Grammar | null; script_keys: ScriptKey[] }> {
	return request(`/api/functions/${fnId}/grammar`);
}

export function saveGrammar(
	fnId: number,
	input: Pick<Grammar, 'encoding' | 'scope' | 'audited_by' | 'note'>
): Promise<Grammar> {
	return request(`/api/functions/${fnId}/grammar`, {
		method: 'PUT',
		headers: json,
		body: JSON.stringify(input)
	});
}

export async function deleteGrammar(fnId: number): Promise<void> {
	await request<void>(`/api/functions/${fnId}/grammar`, { method: 'DELETE' });
}

export function saveScriptKey(
	fnId: number,
	input: Pick<ScriptKey, 'kind' | 'name' | 'scope' | 'audited_by' | 'note'>
): Promise<ScriptKey> {
	return request(`/api/functions/${fnId}/script-keys`, {
		method: 'PUT',
		headers: json,
		body: JSON.stringify(input)
	});
}

export async function deleteScriptKey(
	fnId: number,
	kind: ScriptKey['kind'],
	name: string
): Promise<void> {
	await request<void>(`/api/functions/${fnId}/script-keys/${kind}/${encodeURIComponent(name)}`, {
		method: 'DELETE'
	});
}

export const statusLabel: Record<ReadinessStatus, string> = {
	ready: 'Ready for MCP',
	bundle_ready: 'Bundle only',
	not_ready: 'Not ready'
};
