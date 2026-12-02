import { page } from 'vitest/browser';
import { expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import MarkdownRenderer from '../../src/lib/components/markdown/MarkdownRenderer.svelte';

it('renders formatted text, safe links, tables, callouts, and copyable code', async () => {
	render(MarkdownRenderer, {
		text: 'Use **bold** `code` [safe](https://example.com/docs).\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n> [!WARNING]\n> Check power first\n\n```sh\necho ok\n```'
	});
	await expect.element(page.getByText('bold')).toBeVisible();
	await expect.element(page.getByText('code')).toBeVisible();
	const link = page.getByRole('link', { name: 'safe' });
	await expect.element(link).toHaveAttribute('href', 'https://example.com/docs');
	await expect.element(link).toHaveAttribute('target', '_blank');
	await expect.element(link).toHaveAttribute('rel', 'noreferrer noopener');
	await expect.element(page.getByRole('table')).toBeVisible();
	await expect.element(page.getByText('WARNING')).toBeVisible();
	await expect.element(page.getByText('echo ok')).toBeVisible();
	await expect.element(page.getByRole('button', { name: 'Copy code' })).toBeVisible();
});

it('never renders raw HTML or unsafe link hrefs', async () => {
	render(MarkdownRenderer, {
		text: '<script>alert(1)</script>\n\n[bad](javascript:alert(1))'
	});
	expect(document.querySelector('.markdown-document script')).toBeNull();
	await expect.element(page.getByText('<script>alert(1)</script>')).toBeVisible();
	expect(document.querySelector('.markdown-document a[href^="javascript:"]')).toBeNull();
	await expect.element(page.getByText('bad')).toBeVisible();
	expect(page.getByText('bad').element().closest('a')).toBeNull();
});

it('renders nested list content in source order', async () => {
	render(MarkdownRenderer, {
		text: '- Parent step\n  - Child substep\n  trailing parent note'
	});
	const item = page.getByRole('listitem').filter({ hasText: 'Parent step' }).element();
	const text = item.textContent ?? '';
	expect(text.indexOf('Parent step')).toBeLessThan(text.indexOf('Child substep'));
	expect(text.indexOf('Child substep')).toBeLessThan(text.indexOf('trailing parent note'));
});
