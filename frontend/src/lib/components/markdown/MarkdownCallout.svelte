<script lang="ts">
	import type { MarkdownBlock } from '#lib/markdown.ts';
	import MarkdownRenderer from './MarkdownRenderer.svelte';

	let {
		variant,
		children = []
	}: {
		variant: 'note' | 'tip' | 'important' | 'warning' | 'caution';
		children?: MarkdownBlock[];
	} = $props();
	const label = $derived(variant.toUpperCase());
</script>

<aside class={`markdown-callout markdown-callout-${variant}`} aria-label={label}>
	<strong>{label}</strong>
	<MarkdownRenderer blocks={children} nested />
</aside>

<style>
	.markdown-callout {
		display: grid;
		gap: 0.3rem;
		margin: 0.8rem 0;
		padding: 0.65rem 0.8rem;
		border: 1px solid color-mix(in oklab, var(--primary), transparent 68%);
		border-left-width: 3px;
		border-radius: var(--radius);
		background: color-mix(in oklab, var(--accent), transparent 55%);
		font-size: 0.88rem;
	}

	.markdown-callout-warning,
	.markdown-callout-caution {
		border-color: color-mix(in oklab, var(--warn), transparent 55%);
		background: color-mix(in oklab, var(--warn), transparent 92%);
	}

	strong {
		font-size: 0.68rem;
		letter-spacing: 0.08em;
	}
</style>
