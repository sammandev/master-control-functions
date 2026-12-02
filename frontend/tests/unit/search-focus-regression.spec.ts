import { expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';

it('keeps search result context beside snippets and restores input focus after palette actions', async () => {
	const source = await readFile('src/lib/components/CommandSearch.svelte', 'utf8');
	expect(source).toContain('result-context');
	expect(source).toContain('onclick={() => chooseRecent(recent)}');
	expect(source).toMatch(/function toggleType[\s\S]*?focusInput\(\)/);
});
