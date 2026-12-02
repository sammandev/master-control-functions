import { afterEach, expect, test, vi } from 'vitest';
import {
	bulkAuditScriptKeys,
	listReadinessSummary,
	previewBulkScriptKeys
} from '../../src/lib/mcp';

function mockFetch(body: unknown, status = 200) {
	const fetchMock = vi.fn(async () => Response.json(body, { status }));
	vi.stubGlobal('fetch', fetchMock);
	return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

test('MCP remediation clients use exact API shapes', async () => {
	const fetchMock = mockFetch({});
	await listReadinessSummary();
	expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/mcp-readiness', undefined);
	await previewBulkScriptKeys({ function_ids: [1, 2], scope: 'line' });
	expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/mcp-readiness/script-keys/preview', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ function_ids: [1, 2], scope: 'line' })
	});
	await bulkAuditScriptKeys({
		function_ids: [1, 2],
		scope: 'bundle',
		audited_by: 'Hall Man',
		note: 'reviewed',
		reviewed_keys: [{ function_id: 1, kind: 'parameter', name: 'P' }]
	});
	expect(fetchMock).toHaveBeenNthCalledWith(3, '/api/mcp-readiness/script-keys/bulk', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({
			function_ids: [1, 2],
			scope: 'bundle',
			audited_by: 'Hall Man',
			note: 'reviewed',
			reviewed_keys: [{ function_id: 1, kind: 'parameter', name: 'P' }]
		})
	});
});
