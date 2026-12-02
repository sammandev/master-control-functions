import { page } from 'vitest/browser';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import McpReadinessCenter from '../../src/lib/components/McpReadinessCenter.svelte';

const summary = {
	items: [
		{
			function_id: 1,
			source: 'DLL',
			interface: 'WIFI_TEST',
			name: 'TX_ONE',
			status: 'not_ready',
			grammar_encoding: 'named',
			grammar_scope: 'line',
			line_issue_count: 2,
			bundle_issue_count: 1,
			warning_count: 0,
			parameter_count: 3,
			criteria_count: 1,
			unaudited_line_key_count: 2,
			unaudited_bundle_key_count: 1
		},
		{
			function_id: 2,
			source: 'BUILT-IN',
			interface: 'SSH',
			name: 'OPEN',
			status: 'ready',
			grammar_encoding: 'raw',
			grammar_scope: 'line',
			line_issue_count: 0,
			bundle_issue_count: 0,
			warning_count: 0,
			parameter_count: 1,
			criteria_count: 0,
			unaudited_line_key_count: 0,
			unaudited_bundle_key_count: 0
		}
	],
	counts: { ready: 1, bundle_ready: 0, not_ready: 1 },
	total: 2
};
const readiness = {
	function_id: 1,
	device: 'WIFI_TEST',
	status: 'not_ready',
	grammar: null,
	line: { ready: false, issues: [] },
	bundle: { ready: false, issues: [] },
	parameters: [],
	criteria: [],
	warnings: []
};

beforeEach(() => {
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		if (url === '/api/mcp-readiness' && !init?.method) return Response.json(summary);
		if (url === '/api/functions/1/mcp-readiness') return Response.json(readiness);
		throw new Error(`Unexpected request ${init?.method ?? 'GET'} ${url}`);
	});
});
afterEach(() => vi.restoreAllMocks());

it('filters the readiness queue and keeps audit selection independent', async () => {
	render(McpReadinessCenter);
	await expect.element(page.getByRole('heading', { name: 'MCP readiness' })).toBeVisible();
	await expect.element(page.getByRole('button', { name: /TX_ONE/ })).toBeVisible();
	await page.getByRole('textbox', { name: 'Search readiness queue' }).fill('SSH');
	await expect.element(page.getByRole('button', { name: /OPEN/ })).toBeVisible();
	await expect.element(page.getByRole('button', { name: /TX_ONE/ })).not.toBeInTheDocument();
	await page.getByRole('textbox', { name: 'Search readiness queue' }).fill('TX_ONE');
	await page.getByRole('checkbox', { name: 'Select TX_ONE for bulk key audit' }).click();
	await expect.element(page.getByRole('button', { name: 'Audit selected keys…' })).toBeEnabled();
	await expect.element(page.getByText('Select a Function to inspect readiness.')).toBeVisible();
	await page.getByRole('button', { name: /TX_ONE/ }).click();
	await expect
		.element(page.getByText('Enter who audited this before saving.'))
		.not.toBeInTheDocument();
});
