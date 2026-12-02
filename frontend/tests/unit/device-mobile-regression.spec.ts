import { expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';

it('keeps the mobile Device workspace document-scrollable instead of clipping the function pane', async () => {
	const source = await readFile('src/routes/devices/[name]/+page.svelte', 'utf8');
	const media = source.slice(source.indexOf('@media (max-width: 920px)'));
	expect(media).toContain('height: auto');
	expect(media).toContain('overflow: visible');
});
