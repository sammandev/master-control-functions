import { page } from 'vitest/browser';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import McpBulkAuditDialog from '../../src/lib/components/McpBulkAuditDialog.svelte';

const preview = {
	eligible_function_count: 1,
	skipped_function_count: 1,
	candidate_key_count: 2,
	results: [
		{
			function_id: 1,
			function: 'DLLWIFI_TEST / TX_ONE',
			status: 'eligible',
			reason: '',
			grammar_encoding: 'named',
			grammar_scope: 'line',
			key_count: 2,
			keys: [
				{ kind: 'parameter', name: 'P_ONE' },
				{ kind: 'criterion', name: 'C_ONE' }
			]
		},
		{
			function_id: 2,
			function: 'SSH / OPEN',
			status: 'skipped',
			reason: 'named_grammar_required',
			grammar_encoding: 'raw',
			grammar_scope: 'line',
			key_count: 0,
			keys: []
		}
	]
};
let posts: Array<{ url: string; body: string }>;
let completed: number;

beforeEach(() => {
	posts = [];
	completed = 0;
	vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
		const url = String(input);
		if (init?.method === 'POST') {
			posts.push({ url, body: String(init.body) });
			if (url.endsWith('/preview')) return Response.json(preview);
			return Response.json({
				audited_function_count: 1,
				skipped_function_count: 1,
				applied_key_count: 2,
				results: preview.results
			});
		}
		throw new Error(`Unexpected request ${init?.method ?? 'GET'} ${url}`);
	});
});
afterEach(() => vi.restoreAllMocks());

it('previews exact server keys and commits only after auditor confirmation', async () => {
	render(McpBulkAuditDialog, {
		open: true,
		selection: [
			{ function_id: 1, label: 'TX_ONE' },
			{ function_id: 2, label: 'OPEN' }
		],
		auditor: '',
		oncomplete: () => completed++
	});
	await expect.element(page.getByText('parameter / P_ONE')).toBeVisible();
	await expect.element(page.getByText('criterion / C_ONE')).toBeVisible();
	await expect.element(page.getByText('named_grammar_required')).toBeVisible();
	await expect
		.element(page.getByRole('button', { name: 'Audit 2 keys across 1 Function' }))
		.toBeDisabled();
	await page.getByRole('textbox', { name: 'Audited by' }).fill('Hall Man');
	const commit = page.getByRole('button', { name: 'Audit 2 keys across 1 Function' });
	await expect.element(commit).toBeEnabled();
	await commit.click();
	expect(posts[0]).toEqual({
		url: '/api/mcp-readiness/script-keys/preview',
		body: JSON.stringify({ function_ids: [1, 2], scope: 'line' })
	});
	expect(posts[1].url).toBe('/api/mcp-readiness/script-keys/bulk');
	expect(JSON.parse(posts[1].body)).toEqual({
		function_ids: [1, 2],
		scope: 'line',
		audited_by: 'Hall Man',
		note: '',
		reviewed_keys: [
			{ function_id: 1, kind: 'parameter', name: 'P_ONE' },
			{ function_id: 1, kind: 'criterion', name: 'C_ONE' }
		]
	});
	expect(completed).toBe(1);
});
