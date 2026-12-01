import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';

const layout = readFileSync(new URL('../../src/routes/+layout.svelte', import.meta.url), 'utf8');

test('uses a documentation-style shell with grouped side navigation', () => {
	expect(layout).toContain('class="app-shell"');
	expect(layout).toContain('class="side-nav"');
	expect(layout).toContain('Catalog');
	expect(layout).toContain('Operations');
	expect(layout).toContain('CommandSearch');
});

test('removes the footer and exposes mobile sidebar controls', () => {
	expect(layout).not.toContain('<footer');
	expect(layout).toContain('aria-controls="primary-sidebar"');
	expect(layout).toContain('aria-expanded');
	expect(layout).toContain('aria-label="Toggle navigation"');
	expect(layout).toContain('visibility: hidden;');
	expect(layout).toContain('visibility: visible;');
});

test('uses the same breakpoint when closing mobile navigation', () => {
	expect(layout).toContain("matchMedia('(max-width: 900px)')");
	expect(layout).toContain('@media (max-width: 900px)');
});
