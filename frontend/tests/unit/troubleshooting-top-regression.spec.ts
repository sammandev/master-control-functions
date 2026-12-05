import { expect, it } from 'vitest';
import { readFile } from 'node:fs/promises';

it('gives Back to top a target inside the scrolling guide document', async () => {
	const source = await readFile('src/routes/troubleshooting/+page.svelte', 'utf8');
	expect(source).toMatch(
		/<div\s+class="docs-content detail-pane guide-document"[^>]*>\s*<Button[\s\S]*?Back to guides\s*<\/Button>\s*<div id="top"><\/div>/
	);
});
