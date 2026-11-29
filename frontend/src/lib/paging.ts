// Fetch-all-pages helper for list endpoints that cap page_size at 100:
// page through the endpoint until the reported total is covered, so
// callers that need the whole list do not each re-implement the loop.

export interface ListPage<T> {
	items: T[];
	total: number;
}

// Pages `fetchPage` from 1 until `items` covers the first page's `total`,
// requesting `pageSize` rows per call. `stale` is checked before each
// follow-up request and a truthy return aborts the load with `null` so the
// caller can discard an outdated result. An empty page before the total is
// reached means the list changed underneath; that throws `changedMessage`.
export async function fetchAllPages<P extends { items: unknown[]; total: number }>(
	fetchPage: (page: number, pageSize: number) => Promise<P>,
	{
		stale = () => false,
		pageSize = 100,
		changedMessage
	}: { stale?: () => boolean; pageSize?: number; changedMessage: string }
): Promise<{ first: P; items: P['items'] } | null> {
	const first = await fetchPage(1, pageSize);
	const items = [...first.items] as P['items'];
	for (let next = 2; items.length < first.total; next++) {
		if (stale()) return null;
		const more = await fetchPage(next, pageSize);
		if (!more.items.length) throw new Error(changedMessage);
		items.push(...more.items);
	}
	return { first, items };
}
