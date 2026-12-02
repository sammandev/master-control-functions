import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';

const pages = {
	home: readFileSync(new URL('../../src/routes/+page.svelte', import.meta.url), 'utf8'),
	review: readFileSync(new URL('../../src/routes/review/+page.svelte', import.meta.url), 'utf8'),
	sequences: readFileSync(
		new URL('../../src/routes/sequences/+page.svelte', import.meta.url),
		'utf8'
	),
	import: readFileSync(new URL('../../src/routes/import/+page.svelte', import.meta.url), 'utf8')
};
const header = readFileSync(
	new URL('../../src/lib/components/docs/PageHeader.svelte', import.meta.url),
	'utf8'
);

test('collection and workflow pages use the shared documentation PageHeader', () => {
	for (const [name, source] of Object.entries(pages)) {
		expect(source, name).toContain("from '#lib/components/docs/PageHeader.svelte'");
		expect(source, name).toContain('<PageHeader');
		expect(source, name).toMatch(/description=|description\}/);
		expect(source, name).not.toContain('documentation-right-rail');
	}
});

test('PageHeader exposes stable selectors for orientation and actions', () => {
	for (const selector of [
		'page-header',
		'page-breadcrumbs',
		'page-title',
		'page-description',
		'page-actions'
	]) {
		expect(header).toContain(selector);
	}
});
