import { expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';

it('uses duplicate-safe breadcrumb keys', async () => {
	const source = await readFile('src/lib/components/docs/Breadcrumbs.svelte', 'utf8');
	expect(source).toContain('{#each items as item, index (index)}');
});
