import { describe, expect, test } from 'vitest';
import { parseMarkdownDocument, safeMarkdownHref } from '../../src/lib/markdown';

describe('parseMarkdownDocument', () => {
	test('parses plain paragraphs and existing list forms', () => {
		expect(
			parseMarkdownDocument(
				'First line\ncontinued\n\n- Check cable\n- Retry\n\n1. Inspect\n2. Confirm'
			)
		).toEqual([
			{ kind: 'paragraph', children: [{ kind: 'text', text: 'First line\ncontinued' }] },
			{
				kind: 'list',
				ordered: false,
				items: [[{ kind: 'text', text: 'Check cable' }], [{ kind: 'text', text: 'Retry' }]]
			},
			{
				kind: 'list',
				ordered: true,
				items: [[{ kind: 'text', text: 'Inspect' }], [{ kind: 'text', text: 'Confirm' }]]
			}
		]);
	});

	test('parses inline emphasis, code, links, and fenced code', () => {
		expect(
			parseMarkdownDocument(
				'Use **bold** *em* `code` [guide](https://example.com/x).\n\n```sh\necho ok\n```'
			)
		).toEqual([
			{
				kind: 'paragraph',
				children: [
					{ kind: 'text', text: 'Use ' },
					{ kind: 'strong', children: [{ kind: 'text', text: 'bold' }] },
					{ kind: 'text', text: ' ' },
					{ kind: 'em', children: [{ kind: 'text', text: 'em' }] },
					{ kind: 'text', text: ' ' },
					{ kind: 'code', text: 'code' },
					{ kind: 'text', text: ' ' },
					{ kind: 'link', text: 'guide', href: 'https://example.com/x' },
					{ kind: 'text', text: '.' }
				]
			},
			{ kind: 'code', language: 'sh', text: 'echo ok' }
		]);
	});

	test('parses tables, warnings, and relative links', () => {
		expect(
			parseMarkdownDocument(
				'| A | B |\n| - | - |\n| 1 | 2 |\n\n> [!WARNING]\n> Check [local](/docs/guide)'
			)
		).toEqual([
			{
				kind: 'table',
				header: [[{ kind: 'text', text: 'A' }], [{ kind: 'text', text: 'B' }]],
				rows: [[[{ kind: 'text', text: '1' }], [{ kind: 'text', text: '2' }]]]
			},
			{
				kind: 'callout',
				variant: 'warning',
				children: [
					{
						kind: 'paragraph',
						children: [
							{ kind: 'text', text: 'Check ' },
							{ kind: 'link', text: 'local', href: '/docs/guide' }
						]
					}
				]
			}
		]);
	});

	test('preserves nested list substeps', () => {
		const [block] = parseMarkdownDocument('- Parent step\n  - Child substep\n  - Second substep');
		expect(block.kind).toBe('list');
		if (block.kind !== 'list') throw new Error('expected list');
		const rendered = JSON.stringify(block);
		expect(rendered).toContain('Parent step');
		expect(rendered).toContain('Child substep');
		expect(rendered).toContain('Second substep');
	});

	test('preserves text order around nested substeps', () => {
		const [block] = parseMarkdownDocument(
			'- Parent step\n  - Child substep\n  trailing parent note'
		);
		if (block.kind !== 'list') throw new Error('expected list');
		const segments = JSON.stringify(block.segments);
		expect(segments.indexOf('Parent step')).toBeLessThan(segments.indexOf('Child substep'));
		expect(segments.indexOf('Child substep')).toBeLessThan(
			segments.indexOf('trailing parent note')
		);
	});

	test('rejects unsafe links and keeps raw HTML inert', () => {
		expect(safeMarkdownHref('javascript:alert(1)')).toBeNull();
		expect(safeMarkdownHref('https://example.com')).toBe('https://example.com');
		expect(safeMarkdownHref('/relative/path')).toBe('/relative/path');
		expect(safeMarkdownHref('#section')).toBe('#section');
		expect(parseMarkdownDocument('<script>alert(1)</script>')).toEqual([
			{ kind: 'paragraph', children: [{ kind: 'text', text: '<script>alert(1)</script>' }] }
		]);
	});
});
