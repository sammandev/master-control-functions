import { describe, expect, it } from 'vitest';
import { flattenGroups, nextIndex } from '../../src/lib/search-palette';
import type { SearchHit } from '../../src/lib/search';

const hit = (type: string, id: number | string): SearchHit => ({
	type,
	id,
	title: String(id),
	subtitle: '',
	device: '',
	function_id: typeof id === 'number' ? id : null,
	href: '/'
});

describe('search navigation helpers', () => {
	it('flattens hits in the API group order without sorting them alphabetically', () => {
		const groups = [
			{ type: 'sequence', label: 'Sequences', total: 2, items: [hit('sequence', 's1')] },
			{
				type: 'function',
				label: 'Functions',
				total: 2,
				items: [hit('function', 2), hit('function', 1)]
			},
			{ type: 'device', label: 'Devices', total: 1, items: [hit('device', 'WIFI_TEST')] }
		];
		expect(flattenGroups(groups).map((row) => row.id)).toEqual(['s1', 2, 1, 'WIFI_TEST']);
	});

	it('wraps keyboard movement at both ends and handles empty results', () => {
		expect(nextIndex(-1, 1, 3)).toBe(0);
		expect(nextIndex(2, 1, 3)).toBe(0);
		expect(nextIndex(0, -1, 3)).toBe(2);
		expect(nextIndex(-1, -1, 3)).toBe(2);
		expect(nextIndex(0, 1, 0)).toBe(-1);
	});

	it('exposes discovery UI structure in the command palette', async () => {
		const { readFile } = await import('node:fs/promises');
		const source = await readFile('src/lib/components/CommandSearch.svelte', 'utf8');
		for (const expected of [
			'search-type-chip',
			'hit.snippet',
			'splitHighlight',
			'<mark>',
			'↑↓ Navigate',
			'Enter Open',
			'Esc Close',
			'Clear recents',
			'device',
			'function',
			'parameter',
			'criterion',
			'example',
			'sequence',
			'troubleshooting',
			'review'
		]) {
			expect(source).toContain(expected);
		}
	});
});
