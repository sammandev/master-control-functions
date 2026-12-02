const storageKey = 'mcf.search.recent.v1';

function defaultStorage(storage?: Storage): Storage | undefined {
	return storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage);
}

export function loadRecentSearches(storage?: Storage): string[] {
	const target = defaultStorage(storage);
	if (!target) return [];
	try {
		const parsed: unknown = JSON.parse(target.getItem(storageKey) ?? '[]');
		return Array.isArray(parsed)
			? parsed.filter((item): item is string => typeof item === 'string')
			: [];
	} catch {
		return [];
	}
}

export function rememberSearch(term: string, storage?: Storage): string[] {
	const value = term.trim();
	const target = defaultStorage(storage);
	if (!value || !target) return loadRecentSearches(target);
	const existing = loadRecentSearches(target);
	const recent = [
		value,
		...existing.filter((item) => item.toLowerCase() !== value.toLowerCase())
	].slice(0, 8);
	try {
		target.setItem(storageKey, JSON.stringify(recent));
	} catch {
		// Storage may be unavailable or full; search history is optional.
	}
	return recent;
}

export function clearRecentSearches(storage?: Storage): void {
	defaultStorage(storage)?.removeItem(storageKey);
}
