import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';

const layout = readFileSync(new URL('../../src/routes/+layout.svelte', import.meta.url), 'utf8');
const theme = readFileSync(new URL('../../src/app.css', import.meta.url), 'utf8');

test('places primary navigation below the header in the approved order', () => {
	expect(layout).toContain('class="app-header"');
	expect(layout).toContain('class="primary-nav"');
	expect(layout.indexOf('class="primary-nav"')).toBeLessThan(layout.indexOf('class="shell-body"'));
	const labels = ['Home', 'Troubleshooting', 'Sequence', 'Data Review', 'Import'];
	const positions = labels.map((label) => layout.indexOf(`label: '${label}'`));
	for (const position of positions) expect(position).toBeGreaterThan(-1);
	expect(positions).toEqual([...positions].sort((a, b) => a - b));
	expect(layout).not.toContain("label: 'Catalog'");
	expect(layout).not.toContain("label: 'Operations'");
});

test('keeps mobile navigation accessible without a desktop sidebar tree', () => {
	expect(layout).not.toContain('<footer');
	expect(layout).toContain('aria-controls="primary-sidebar"');
	expect(layout).toContain('aria-expanded');
	expect(layout).toContain('aria-label="Toggle navigation"');
	expect(layout).toContain('visibility: hidden;');
	expect(layout).toContain('visibility: visible;');
	expect(layout).not.toContain('sidebar-note');
});

test('uses the same breakpoint when closing mobile navigation', () => {
	expect(layout).toContain("matchMedia('(max-width: 900px)')");
	expect(layout).toContain('@media (max-width: 900px)');
});

test('uses a neutral documentation accent in light and dark themes', () => {
	const light = theme.slice(theme.indexOf(':root {'), theme.indexOf('\n.dark {'));
	const dark = theme.slice(theme.indexOf('\n.dark {'), theme.indexOf('\n@theme inline'));
	expect(light).toContain('--device-accent: #09090b;');
	expect(light).toContain('--device-soft: #eeeeee;');
	expect(dark).toContain('--device-accent: #fafafa;');
	expect(dark).toContain('--device-soft: #252525;');
});

test('uses self-hosted variable Inter as the application font', () => {
	expect(theme).toContain("@import '@fontsource-variable/inter/wght.css';");
	expect(theme).toContain("@import '@fontsource-variable/inter/wght-italic.css';");
	const body = theme.slice(theme.indexOf('body {'), theme.indexOf('main {'));
	expect(theme).toContain('--font-sans:');
	expect(theme).toContain("'Inter Variable'");
	expect(body).toContain('font-family: var(--font-sans);');
	expect(theme).toContain('system-ui');
	expect(body).not.toContain("'Segoe UI'");
});
