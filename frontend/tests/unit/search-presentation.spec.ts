import { describe, expect, it } from 'vitest';
import { splitHighlight } from '../../src/lib/search-palette';
import {
	clearRecentSearches,
	loadRecentSearches,
	rememberSearch
} from '../../src/lib/search-history';

class MemoryStorage implements Storage {
	private values = new Map<string, string>();
	get length() {
		return this.values.size;
	}
	clear() {
		this.values.clear();
	}
	getItem(key: string) {
		return this.values.get(key) ?? null;
	}
	key(index: number) {
		return [...this.values.keys()][index] ?? null;
	}
	removeItem(key: string) {
		this.values.delete(key);
	}
	setItem(key: string, value: string) {
		this.values.set(key, value);
	}
}

describe('splitHighlight', () => {
	it('splits repeated case-insensitive literal matches', () => {
		expect(splitHighlight('TX power tx POWER', 'tx')).toEqual([
			{ text: 'TX', match: true },
			{ text: ' power ', match: false },
			{ text: 'tx', match: true },
			{ text: ' POWER', match: false }
		]);
	});
	it('treats regex-special characters literally', () => {
		expect(splitHighlight('use a+b not aaab', 'a+b')).toEqual([
			{ text: 'use ', match: false },
			{ text: 'a+b', match: true },
			{ text: ' not aaab', match: false }
		]);
	});
});

describe('recent searches', () => {
	it('trims, dedupes case-insensitively, caps at eight, and clears', () => {
		const storage = new MemoryStorage();
		for (const term of [
			'one',
			' two ',
			'ONE',
			'three',
			'four',
			'five',
			'six',
			'seven',
			'eight',
			'nine'
		])
			rememberSearch(term, storage);
		expect(loadRecentSearches(storage)).toEqual([
			'nine',
			'eight',
			'seven',
			'six',
			'five',
			'four',
			'three',
			'ONE'
		]);
		clearRecentSearches(storage);
		expect(loadRecentSearches(storage)).toEqual([]);
	});
	it('falls back to empty for corrupt storage', () => {
		const storage = new MemoryStorage();
		storage.setItem('mcf.search.recent.v1', '{bad json');
		expect(loadRecentSearches(storage)).toEqual([]);
	});
});
