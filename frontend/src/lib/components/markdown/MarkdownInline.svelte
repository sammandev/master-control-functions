<script lang="ts">
	import type { MarkdownInline } from '#lib/markdown.ts';
	import MarkdownInlineRenderer from './MarkdownInline.svelte';

	let { tokens = [] }: { tokens?: MarkdownInline[] } = $props();

	function external(href: string) {
		return href.startsWith('https://') || href.startsWith('http://');
	}
</script>

<!-- eslint-disable svelte/no-navigation-without-resolve -- safeMarkdownHref permits external and relative documentation links -->
{#each tokens as token, index (index)}
	{#if token.kind === 'text'}
		{token.text}
	{:else if token.kind === 'break'}
		<br />
	{:else if token.kind === 'strong'}
		<strong><MarkdownInlineRenderer tokens={token.children} /></strong>
	{:else if token.kind === 'em'}
		<em><MarkdownInlineRenderer tokens={token.children} /></em>
	{:else if token.kind === 'code'}
		<code>{token.text}</code>
	{:else if token.kind === 'link'}
		<a
			href={token.href}
			target={external(token.href) ? '_blank' : undefined}
			rel={external(token.href) ? 'noreferrer noopener' : undefined}
		>
			{token.text}
		</a>
	{/if}
{/each}

<!-- eslint-enable svelte/no-navigation-without-resolve -->
