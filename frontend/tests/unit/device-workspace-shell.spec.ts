import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';

const page = readFileSync(
	new URL('../../src/routes/devices/[name]/+page.svelte', import.meta.url),
	'utf8'
);

test('device workspace consumes the full canvas beneath the documentation header', () => {
	expect(page).toContain('.content-canvas:has(.device-shell)');
	expect(page).toContain('height: calc(100dvh - var(--app-chrome-height, 102px));');
});

test('device workspace uses Home-first breadcrumbs without narrowing the two-pane workspace', () => {
	expect(page).toContain('PageHeader');
	expect(page).toContain('page-breadcrumbs');
	expect(page.indexOf("label: 'Home'")).toBeLessThan(page.indexOf('label: deviceLabel'));
	expect(page).toContain('grid-template-columns: 330px minmax(0, 1fr);');
	expect(page).toContain('<aside class="function-rail">');
	expect(page).toContain('<FunctionWorkspace');
});

test('selected functions extend the breadcrumb pattern while deep links stay query-based', () => {
	expect(page).toContain('selected.name');
	expect(page).toContain("qs.set('function', String(id))");
	expect(page).not.toContain('/functions/');
});
