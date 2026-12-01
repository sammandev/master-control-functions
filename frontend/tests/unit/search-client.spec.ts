import { afterEach, expect, test, vi } from 'vitest';
import { searchCatalog } from '../../src/lib/search';

function mockFetch(body: unknown) {
	const fetchMock = vi.fn(async () => Response.json(body));
	vi.stubGlobal('fetch', fetchMock);
	return fetchMock;
}

afterEach(() => vi.unstubAllGlobals());

test('searchCatalog builds the search URL and passes the abort signal', async () => {
	const fetchMock = mockFetch({ query: 'freq', groups: [] });
	const controller = new AbortController();
	await searchCatalog('freq hz', { limit: 12, signal: controller.signal });
	expect(fetchMock).toHaveBeenCalledWith('/api/search?q=freq+hz&limit=12', {
		signal: controller.signal
	});
});

test('searchCatalog short-circuits an empty query without fetch', async () => {
	const fetchMock = mockFetch({ query: '', groups: [] });
	await expect(searchCatalog('   ')).resolves.toEqual({ query: '', groups: [] });
	expect(fetchMock).not.toHaveBeenCalled();
});
