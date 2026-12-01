import { readFileSync } from 'node:fs';
import { describe, expect, test } from 'vitest';

const page = readFileSync(
	new URL('../../src/routes/troubleshooting/+page.svelte', import.meta.url),
	'utf8'
);
const detail = readFileSync(
	new URL('../../src/lib/components/TroubleshootingDetail.svelte', import.meta.url),
	'utf8'
);

describe('Troubleshooting documentation layout', () => {
	test('uses a Mintlify-style page heading and contextual documentation shell', () => {
		expect(page).toContain('<header class="docs-page-heading">');
		expect(page).toContain('class="eyebrow"');
		expect(page).toContain('Troubleshooting Guides');
		expect(page).toContain('class="troubleshooting-docs-shell"');
		expect(page).not.toContain('class="troubleshooting-workspace"');
		expect(page).not.toContain('class="directory-heading"');
	});

	test('keeps guide navigation contextual to the Troubleshooting page', () => {
		expect(page).toContain('aria-label="Guide catalog"');
		expect(page).toContain('aria-label="Guides in selected group"');
		expect(page).toContain('class="detail-pane guide-document"');
		expect(page).toContain('grid-template-columns: minmax(240px, 300px) minmax(0, 1fr);');
		expect(page).toContain('background: var(--background);\n\t}\n\t.rail-heading');
	});

	test('renders the selected guide as a document with separated metadata and actions', () => {
		expect(detail).toContain('<article class="detail-stack documentation-page">');
		expect(detail).toContain('class="detail-head documentation-hero"');
		expect(detail).toContain('class="document-title-row"');
		expect(detail).toContain('class="document-metadata badge-row"');
		expect(detail).toContain('class="document-actions action-row"');
		expect(detail).toContain('class="documentation-body"');
	});
});
