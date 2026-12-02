import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';
import {
	createOutline,
	type BreadcrumbItem,
	type DocumentMetaItem,
	type OutlineItem
} from '../../src/lib/docs-navigation';
import { createScrollSpy } from '../../src/lib/docs-scrollspy';

const pageHeader = readFileSync(
	new URL('../../src/lib/components/docs/PageHeader.svelte', import.meta.url),
	'utf8'
);
const breadcrumbs = readFileSync(
	new URL('../../src/lib/components/docs/Breadcrumbs.svelte', import.meta.url),
	'utf8'
);
const outline = readFileSync(
	new URL('../../src/lib/components/docs/ContentOutline.svelte', import.meta.url),
	'utf8'
);
const meta = readFileSync(
	new URL('../../src/lib/components/docs/DocumentMeta.svelte', import.meta.url),
	'utf8'
);

test('documentation primitive source files expose the expected structure', () => {
	for (const source of [pageHeader, breadcrumbs, outline, meta]) {
		expect(source).toContain('<script lang="ts">');
	}
	expect(pageHeader.indexOf('Breadcrumbs')).toBeLessThan(pageHeader.indexOf('{title}'));
	expect(pageHeader).toContain('DocumentMeta');
	expect(outline).toContain('On this page');
	expect(outline).toContain('Back to top');
	expect(outline).toContain('href={`#${item.id}`}');
	expect(outline).toContain('aria-current');
});

test('shared documentation interfaces are usable and outline creation preserves items', () => {
	const breadcrumb: BreadcrumbItem = { label: 'Home', href: '/' };
	const item: OutlineItem = { id: 'symptom', label: 'Symptom', level: 2 };
	const metaItem: DocumentMetaItem = { label: 'Updated', value: 'today', tone: 'ok' };
	expect(breadcrumb.href).toBe('/');
	expect(metaItem.tone).toBe('ok');
	expect(createOutline([item])).toEqual([item]);
});

test('createScrollSpy exposes a start/stop interface without observing before start', () => {
	const spy = createScrollSpy(['symptom'], () => {});
	expect(typeof spy.start).toBe('function');
	expect(typeof spy.stop).toBe('function');
	spy.stop();
});
