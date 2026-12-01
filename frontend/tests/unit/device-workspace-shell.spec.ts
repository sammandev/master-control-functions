import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';

const page = readFileSync(
	new URL('../../src/routes/devices/[name]/+page.svelte', import.meta.url),
	'utf8'
);

test('device workspace consumes the full canvas beneath the slim top bar', () => {
	expect(page).toContain('.content-canvas:has(.device-shell)');
	expect(page).toContain('height: calc(100dvh - 60px);');
});
