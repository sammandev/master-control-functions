import { expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';

it('gives Back to top a target inside the scrolling guide document', async () => {
	const source = await readFile('src/routes/troubleshooting/+page.svelte', 'utf8');
	expect(source).toMatch(
		/<div class="docs-content detail-pane guide-document">\s*<div id="top"><\/div>/
	);
});
