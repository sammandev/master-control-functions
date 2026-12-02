import { readFileSync } from 'node:fs';
import { describe, expect, test } from 'vitest';

const page = readFileSync(
	new URL('../../src/routes/troubleshooting/+page.svelte', import.meta.url),
	'utf8'
);
const sharedOutline = readFileSync(
	new URL('../../src/lib/components/docs/ContentOutline.svelte', import.meta.url),
	'utf8'
);
const detail = readFileSync(
	new URL('../../src/lib/components/TroubleshootingDetail.svelte', import.meta.url),
	'utf8'
);
const dialog = readFileSync(
	new URL('../../src/lib/components/TroubleshootingDialog.svelte', import.meta.url),
	'utf8'
);

describe('Troubleshooting documentation layout', () => {
	test('uses the full three-column Mintlify documentation shell', () => {
		expect(page).toContain('class="troubleshooting-docs-shell"');
		expect(page).toContain('class="docs-sidebar"');
		expect(page).toContain('class="docs-content detail-pane guide-document"');
		expect(page).toContain('class="docs-outline"');
		expect(page).toContain('grid-template-columns: 250px minmax(0, 1fr) 220px;');
		expect(page).not.toContain('class="docs-page-heading"');
		expect(page).not.toContain('class="directory-heading"');
	});

	test('moves search, filters, and guide navigation into the documentation sidebar', () => {
		expect(page).toContain('aria-label="Troubleshooting guides"');
		expect(page.split('New Guide')).toHaveLength(2);
		expect(page).toContain('class="sidebar-search-row"');
		expect(page).toContain('aria-label="Guide filters"');
		expect(page).toContain('class="sidebar-filter-panel"');
		expect(page).not.toContain('class="docs-filter-controls"');
		expect(page).toContain('class="guide-nav-list"');
		expect(page).toContain('class="sidebar-section-label">Guide groups');
		expect(page).toContain('class="guide-nav-main"');
		expect(page).toContain('box-shadow: inset 2px 0 0 var(--device-accent);');
		expect(page).toContain('padding: 16px 14px 20px 18px;');
		expect(page).toContain('grid-template-columns: repeat(3, minmax(0, 1fr));');
		expect(page).toContain('box-sizing: border-box;');
		expect(page).toContain('width: 82px;');
		expect(page).toContain('min-width: 0;');
		expect(page).toContain("url.searchParams.set('guide', String(id))");
		expect(page).toContain('shallow: true');
		expect(page).toContain('url.href !== window.location.href');
		expect(page).toContain('background: var(--background);\n\t}\n\t.docs-sidebar');
		expect(page).not.toContain('class="variant-nav"');
	});

	test('adds a contextual right-hand outline for the selected guide', () => {
		expect(page).toContain('aria-label="Guide outline"');
		expect(sharedOutline).toContain('On this page');
		expect(page).toContain("id: 'guide-symptom'");
		expect(page).toContain("id: 'guide-root-cause'");
		expect(page).toContain("id: 'guide-resolution'");
		expect(page).toContain("id: 'guide-alternatives'");
		expect(sharedOutline).toContain('href={`#${item.id}`}');
		expect(page).toContain('class="outline-related"');
		expect(page).toContain('relatedGuides.slice(0, 4)');
		expect(page).toContain('View all');
		expect(detail).toContain('id="guide-symptom"');
		expect(detail).toContain('id="guide-root-cause"');
		expect(detail).toContain('id="guide-resolution"');
	});

	test('uses the shared scroll-aware content outline with accessible active state', () => {
		expect(page).toContain("from '#lib/components/docs/ContentOutline.svelte'");
		expect(page).toContain("from '#lib/docs-scrollspy.ts'");
		expect(page).toContain('<ContentOutline');
		expect(page).toContain('activeOutlineId');
		expect(page).toContain('createScrollSpy(');
		expect(page).toContain('outlineItems');
		expect(sharedOutline).toContain('Back to top');
		expect(sharedOutline).toContain('aria-current');
	});

	test('renders the selected guide as a readable documentation page', () => {
		expect(detail).toContain('<article class="detail-stack documentation-page">');
		expect(detail).toContain('class="detail-head documentation-hero"');
		expect(detail).toContain('class="document-title-row"');
		expect(detail).toContain('class="document-metadata badge-row"');
		expect(detail).toContain('class="document-actions action-row"');
		expect(detail.indexOf('class="document-metadata badge-row"')).toBeLessThan(
			detail.indexOf('class="document-actions action-row"')
		);
		expect(detail).toContain('class="documentation-body"');
		expect(detail).toContain('class="doc-section alternative-section"');
		expect(detail).toContain('class="alternative-button alternative-card"');
		expect(detail).toContain('id="guide-alternatives"');
		expect(detail.indexOf('id="guide-alternatives"')).toBeGreaterThan(
			detail.indexOf('id="guide-resolution"')
		);
		expect(detail).not.toContain('max-height: 280px;');
		expect(detail).not.toContain('border-primary/25 bg-primary/5 rounded-lg border p-3.5');
		expect(detail).toContain('max-width: 760px;');
		expect(detail).not.toContain('diagnostic-grid');
	});
	test('renders guide scope, description, and alternatives as documentation cards', () => {
		expect(detail).toContain('class="document-scope"');
		expect(detail).toContain('documentScopeLabel');
		expect(detail).toContain("{guide.device_name || 'Global'}");
		expect(detail).toContain('class="guide-description"');
		expect(detail.indexOf('class="guide-description"')).toBeLessThan(
			detail.indexOf('class="document-actions action-row"')
		);
		expect(detail).toContain('alternative-button alternative-card');
		expect(detail).toContain('grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));');
	});

	test('collects a description immediately after the guide title', () => {
		expect(dialog).toContain('id="guide-description"');
		expect(dialog).toContain('bind:value={description}');
		expect(dialog.indexOf('id="guide-description"')).toBeGreaterThan(
			dialog.indexOf('id="guide-title"')
		);
		expect(dialog.indexOf('id="guide-description"')).toBeLessThan(
			dialog.indexOf('id="guide-category"')
		);
		expect(dialog).toContain('description: description.trim()');
	});
});
