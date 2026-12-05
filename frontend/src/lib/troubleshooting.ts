// Typed client and AI-context formatter for the Troubleshooting Guides & AI Knowledge Base.
// Guides are grouped by their device, function name, and category.
import { ApiError, request } from './client';
import type { TroubleshootingCategory as RegistryCategory } from './troubleshooting-registry';

export { ApiError };

// Guide payloads retain stable string keys. Registry item models are exported by
// troubleshooting-registry.ts; these aliases keep existing form imports compatible.
export type TroubleshootingCategory = string;

export interface TroubleshootingScopeTags {
	device_names: string[];
	function_names: string[];
	category_keys: string[];
}

export interface TroubleshootingStep {
	id: number;
	position: number;
	title: string;
	instruction: string;
	script_snippet: string;
	verification: string;
}

export interface TroubleshootingGuideDetail {
	id: number;
	title: string;
	description: string;
	category: TroubleshootingCategory;
	project_keys: string[];
	device_name: string;
	function_name: string;
	scope_tags?: TroubleshootingScopeTags;
	/** Source of the referenced function resolved from the catalog;
	 * empty when the function is unknown. */
	function_source?: string;
	symptom: string;
	root_cause: string;
	final_solution: string;
	test_log_normal: string;
	test_log_debug: string;
	notes: string;
	steps: TroubleshootingStep[];
	created_at: string;
	updated_at: string;
	feedback?: { helpful_count: number; not_helpful_count: number };
}

export interface TroubleshootingGuideListItem {
	id: number;
	title: string;
	description: string;
	category: TroubleshootingCategory;
	project_keys: string[];
	device_name: string;
	function_name: string;
	scope_tags?: TroubleshootingScopeTags;
	symptom: string;
	root_cause: string;
	final_solution: string;
	test_log_normal: string;
	test_log_debug: string;
	notes: string;
	step_count: number;
	related_count: number;
	created_at: string;
	updated_at: string;
}

export interface TroubleshootingListResult {
	items: TroubleshootingGuideListItem[];
	total: number;
	page: number;
	page_size: number;
}

export interface TroubleshootingGroupKey {
	device_name: string;
	function_name: string;
	category: string;
}

export interface TroubleshootingGroup extends TroubleshootingGroupKey {
	project_keys: string[];
	guide_count: number;
}

export function troubleshootingGroupKey(group: TroubleshootingGroupKey): string {
	return JSON.stringify([group.device_name, group.function_name, group.category]);
}

export interface TroubleshootingStepInput {
	title: string;
	instruction: string;
	script_snippet: string;
	verification: string;
}

export interface TroubleshootingGuideInput {
	title: string;
	description: string;
	category: TroubleshootingCategory;
	project_keys: string[];
	device_name: string;
	function_name: string;
	scope_tags?: TroubleshootingScopeTags;
	symptom: string;
	root_cause: string;
	final_solution: string;
	test_log_normal: string;
	test_log_debug: string;
	notes: string;
	steps: TroubleshootingStepInput[];
}

export type TroubleshootingDraftStep = TroubleshootingStepInput & { client_id: string };

export function validateTroubleshootingDraftSteps(
	steps: TroubleshootingDraftStep[]
): Record<string, string> {
	const errors: Record<string, string> = {};
	steps.forEach((step, index) => {
		if (!step.title.trim()) {
			errors[`steps.${index}.title`] = `Step ${index + 1}: step title is required`;
		}
		if (!step.instruction.trim()) {
			errors[`steps.${index}.instruction`] = `Step ${index + 1}: instruction is required`;
		}
	});
	return errors;
}

export function moveDraftStep(
	steps: TroubleshootingDraftStep[],
	index: number,
	delta: -1 | 1
): TroubleshootingDraftStep[] {
	const target = index + delta;
	if (target < 0 || target >= steps.length) return steps;
	const next = [...steps];
	const [step] = next.splice(index, 1);
	next.splice(target, 0, step);
	return next;
}

export const TROUBLESHOOTING_CATEGORIES: {
	value: TroubleshootingCategory;
	label: string;
	description: string;
}[] = [
	{
		value: 'connection',
		label: 'DUT Connection & Setup',
		description: 'SSH, Telnet, UART, ADB, socket, or instrument initialization problems'
	},
	{
		value: 'execution',
		label: 'Script & Flow Execution',
		description: '*V:Section-Key# resolution, 7/8-field grammar, macros, loops, and jump targets'
	},
	{
		value: 'measurement',
		label: 'Measurement & Criteria',
		description: 'RF TX/RX verification, ANT= bitmasks, tolerance windows, and path loss'
	},
	{
		value: 'production',
		label: 'Production Run & Handoff',
		description: 'FINAL FLOW cleanup, shopfloor handoff, fixture locks, and station repeatability'
	}
];

function humanizeRegistryKey(key: string): string {
	if (!key) return '';
	return key
		.split(/[-_\s]+/)
		.filter(Boolean)
		.map((part) => `${part.charAt(0).toUpperCase()}${part.slice(1)}`)
		.join(' ');
}

export function categoryLabel(category: string, categories: RegistryCategory[] = []): string {
	const metadata = categories.find((item) => item.key === category);
	return (
		metadata?.label ??
		TROUBLESHOOTING_CATEGORIES.find((item) => item.value === category)?.label ??
		humanizeRegistryKey(category)
	);
}

export interface TroubleshootingFilters {
	search?: string;
	category?: string;
	device?: string;
}

export interface ListTroubleshootingQuery extends TroubleshootingFilters {
	page?: number;
	page_size?: number;
}

export function troubleshootingFilterParams(q: TroubleshootingFilters): URLSearchParams {
	const params = new URLSearchParams();
	if (q.search) params.set('search', q.search);
	if (q.category && q.category !== '_all') params.set('category', q.category);
	if (q.device !== undefined && q.device !== '_all') params.set('device', q.device);
	return params;
}

export async function listTroubleshootingGuides(
	q: ListTroubleshootingQuery = {}
): Promise<TroubleshootingListResult> {
	const params = troubleshootingFilterParams(q);
	if (q.page) params.set('page', String(q.page));
	if (q.page_size) params.set('page_size', String(q.page_size));
	const qs = params.toString();
	return request<TroubleshootingListResult>(`/api/troubleshooting${qs ? `?${qs}` : ''}`);
}

export async function listTroubleshootingDevices(): Promise<{ items: string[] }> {
	return request<{ items: string[] }>('/api/troubleshooting/devices');
}

export async function listTroubleshootingGroups(q: ListTroubleshootingQuery = {}): Promise<{
	items: TroubleshootingGroup[];
	total: number;
	page: number;
	page_size: number;
}> {
	const params = troubleshootingFilterParams(q);
	if (q.page) params.set('page', String(q.page));
	if (q.page_size) params.set('page_size', String(q.page_size));
	const query = params.toString();
	return request(`/api/troubleshooting/groups${query ? `?${query}` : ''}`);
}

export async function listTroubleshootingGroupGuides(group: TroubleshootingGroupKey): Promise<{
	items: TroubleshootingGuideListItem[];
}> {
	const params = new URLSearchParams({
		device: group.device_name,
		function_name: group.function_name,
		category: group.category
	});
	return request(`/api/troubleshooting/groups/guides?${params}`);
}

export async function getTroubleshootingGuide(id: number): Promise<TroubleshootingGuideDetail> {
	return request<TroubleshootingGuideDetail>(`/api/troubleshooting/${id}`);
}

export async function fetchTroubleshootingGuideMarkdown(id: number): Promise<string> {
	const res = await fetch(`/api/troubleshooting/${id}/markdown`);
	if (res.ok) return res.text();
	let message = `request failed (${res.status})`;
	try {
		const body = (await res.json()) as { error?: string };
		if (body.error) message = body.error;
	} catch {
		// keep the generic message for non-JSON errors
	}
	throw new ApiError(res.status, message);
}

export async function listRelatedTroubleshootingGuides(
	id: number
): Promise<TroubleshootingRegistryListResult> {
	return request<TroubleshootingRegistryListResult>(`/api/troubleshooting/${id}/related`);
}

type TroubleshootingRegistryListResult = {
	items: TroubleshootingGuideListItem[];
	total: number;
};

export async function createTroubleshootingGuide(
	body: TroubleshootingGuideInput
): Promise<TroubleshootingGuideDetail> {
	return request<TroubleshootingGuideDetail>('/api/troubleshooting', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});
}

export async function updateTroubleshootingGuide(
	id: number,
	body: TroubleshootingGuideInput
): Promise<TroubleshootingGuideDetail> {
	return request<TroubleshootingGuideDetail>(`/api/troubleshooting/${id}`, {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});
}

export async function deleteTroubleshootingGuide(id: number): Promise<void> {
	await request<null>(`/api/troubleshooting/${id}`, { method: 'DELETE' });
}

export function findRelatedGuides(
	current: Pick<TroubleshootingGuideDetail, 'id' | 'device_name' | 'function_name' | 'category'>,
	allItems: TroubleshootingGuideListItem[]
): TroubleshootingGuideListItem[] {
	return allItems
		.filter(
			(item) =>
				item.id !== current.id &&
				item.device_name === current.device_name &&
				item.function_name === current.function_name &&
				item.category === current.category
		)
		.sort((a, b) => a.id - b.id);
}

/**
 * INI natural-key style reference "device|function" — DLL-sourced devices
 * carry the DLL prefix (DLLWIFI_TEST|TX_MULTI_VERIFICATION), built-in devices
 * stay bare (SSH|SENDSTR_AND_WAITSTR). Degrades to whichever side is present
 * when the other is blank.
 */
export function combinedDeviceFunction(
	guide: Pick<TroubleshootingGuideDetail, 'device_name' | 'function_name' | 'function_source'>
): string {
	const devicePart =
		(guide.function_source ?? '').toUpperCase() === 'DLL'
			? `DLL${guide.device_name}`
			: guide.device_name;
	if (devicePart && guide.function_name) return `${devicePart}|${guide.function_name}`;
	return devicePart || guide.function_name;
}

/**
 * Formats a troubleshooting guide and any sibling solutions for the same group
 * into a structured Markdown + JSON block ready to paste into an AI assistant or MCP prompt.
 */
export function formatTroubleshootingAiContext(
	guide: TroubleshootingGuideDetail,
	relatedGuides: TroubleshootingGuideListItem[] = []
): string {
	const lines: string[] = [
		`# MCV2 Troubleshooting Guide: ${guide.title}`,
		...(guide.description ? [guide.description, ''] : []),
		`- **Category**: ${categoryLabel(guide.category)} (\`${guide.category}\`)`,
		`- **Stations**: ${guide.project_keys.join(', ') || 'None'}`,
		`- **Device/Function**: ${combinedDeviceFunction(guide)}`,
		...(guide.scope_tags
			? [
					`- **Device / Interface Scope**: ${guide.scope_tags.device_names.map((name) => name || 'Global').join(', ')}`,
					`- **Related Function Names**: ${guide.scope_tags.function_names.join(', ')}`,
					`- **Testing Stages / Categories**: ${guide.scope_tags.category_keys.map((key) => categoryLabel(key)).join(', ')}`
				]
			: []),
		'',
		'## Observed Symptom',
		guide.symptom,
		'',
		'## Possible Causes / Hypothesis',
		guide.root_cause || 'Not specified.',
		'',
		'## Normal Test Log',
		guide.test_log_normal || 'Not specified.',
		'',
		'## Debug Test Log',
		guide.test_log_debug || 'Not specified.',
		'',
		'## Notes',
		guide.notes || 'Not specified.',
		'',
		'## Step-by-Step Resolution'
	];

	for (const step of guide.steps) {
		lines.push(`### Step ${step.position}: ${step.title}`);
		lines.push(step.instruction);
		if (step.script_snippet.trim()) {
			lines.push('```ini');
			lines.push(step.script_snippet.trim());
			lines.push('```');
		}
		if (step.verification.trim()) {
			lines.push(`- **Expected Verification**: ${step.verification.trim()}`);
		}
		lines.push('');
	}

	if (relatedGuides.length > 0) {
		lines.push(`## Alternative Solutions (${relatedGuides.length})`);
		lines.push('> If the steps above do not resolve the issue, inspect these alternative guides:');
		for (const sibling of relatedGuides) {
			lines.push(
				`- **[Guide #${sibling.id}] ${sibling.title}** (${sibling.function_name || 'Unassigned'}, Device: ${sibling.device_name || 'Global'}): Symptom: ${sibling.symptom} | Root Cause: ${sibling.root_cause}`
			);
		}
		lines.push('');
	}

	return lines.join('\n').trim();
}
