import { afterEach, expect, test, vi } from 'vitest';
import {
	assignReviewItem,
	discardReviewItems,
	getReviewSummary,
	listReview
} from '../../src/lib/review';

function mockFetch(body: unknown, status = 200) {
	const fetchMock = vi.fn(async () => Response.json(body, { status }));
	vi.stubGlobal('fetch', fetchMock);
	return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

test('listReview preserves explicit filters and blank search omission', async () => {
	const fetchMock = mockFetch({ items: [], total: 0, page: 2, page_size: 50 });
	await listReview({
		kind: 'parameter',
		reason: 'orphan',
		status: 'pending',
		page: 2,
		page_size: 50
	});
	expect(fetchMock).toHaveBeenCalledWith(
		'/api/review?kind=parameter&reason=orphan&status=pending&page=2&page_size=50',
		undefined
	);
});

test('review actions use their API shapes', async () => {
	const fetchMock = mockFetch({});
	await getReviewSummary();
	expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/review/summary', undefined);
	await assignReviewItem(7, 42);
	expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/review/7/assign', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ function_id: 42 })
	});
	await discardReviewItems([7, 8]);
	expect(fetchMock).toHaveBeenNthCalledWith(3, '/api/review/discard', {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ ids: [7, 8] })
	});
});
