import { describe, expect, it, vi } from 'vitest';
import { fetchAllPages } from '../../src/lib/paging';

type Page = { items: number[]; total: number };

const pager = (pages: Page[]) =>
	vi.fn(async (page: number) => pages[page - 1] ?? { items: [], total: pages[0].total });

describe('fetchAllPages', () => {
	it('pages until the items cover the reported total', async () => {
		const fetchPage = pager([
			{ items: [1, 2], total: 5 },
			{ items: [3, 4], total: 5 },
			{ items: [5], total: 5 }
		]);
		const result = await fetchAllPages(fetchPage, { changedMessage: 'changed' });
		expect(fetchPage).toHaveBeenCalledTimes(3);
		expect(result?.items).toEqual([1, 2, 3, 4, 5]);
		expect(result?.first.total).toBe(5);
	});

	it('stops after the first page when the total is already covered', async () => {
		const fetchPage = pager([{ items: [1, 2], total: 2 }]);
		const result = await fetchAllPages(fetchPage, { changedMessage: 'changed' });
		expect(fetchPage).toHaveBeenCalledTimes(1);
		expect(result?.items).toEqual([1, 2]);
	});

	it('returns null on a stale load without requesting the next page', async () => {
		const fetchPage = pager([
			{ items: [1, 2], total: 4 },
			{ items: [3, 4], total: 4 }
		]);
		const result = await fetchAllPages(fetchPage, {
			stale: () => true,
			changedMessage: 'changed'
		});
		expect(result).toBeNull();
		expect(fetchPage).toHaveBeenCalledTimes(1);
	});

	it('throws the retry message when a follow-up page comes back empty', async () => {
		const fetchPage = pager([
			{ items: [1, 2], total: 4 },
			{ items: [], total: 4 }
		]);
		await expect(
			fetchAllPages(fetchPage, { changedMessage: 'The list changed. Please retry.' })
		).rejects.toThrow('The list changed. Please retry.');
	});
});
