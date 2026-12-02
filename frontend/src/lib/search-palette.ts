import type { SearchGroup, SearchHit } from './search';

export function flattenGroups(groups: SearchGroup[]): SearchHit[] {
	return groups.flatMap((group) => group.items);
}

export function nextIndex(current: number, delta: -1 | 1, length: number): number {
	if (length <= 0) return -1;
	if (current < 0) return delta === 1 ? 0 : length - 1;
	return (current + delta + length) % length;
}

export function splitHighlight(text: string, term: string): { text: string; match: boolean }[] {
	const needle = term.trim().toLowerCase();
	if (!needle) return [{ text, match: false }];
	const parts: { text: string; match: boolean }[] = [];
	const lower = text.toLowerCase();
	let position = 0;
	for (;;) {
		const index = lower.indexOf(needle, position);
		if (index < 0) break;
		if (index > position) parts.push({ text: text.slice(position, index), match: false });
		parts.push({ text: text.slice(index, index + needle.length), match: true });
		position = index + needle.length;
	}
	if (position < text.length) parts.push({ text: text.slice(position), match: false });
	return parts.length ? parts : [{ text, match: false }];
}
