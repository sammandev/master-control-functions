<script lang="ts">
	import { parseMarkdownDocument, type MarkdownBlock } from '#lib/markdown.ts';
	import MarkdownInline from './MarkdownInline.svelte';
	import MarkdownRendererSelf from './MarkdownRenderer.svelte';
	import MarkdownCodeBlock from './MarkdownCodeBlock.svelte';
	import MarkdownCallout from './MarkdownCallout.svelte';

	let {
		text = '',
		blocks,
		class: className = '',
		nested = false
	}: { text?: string; blocks?: MarkdownBlock[]; class?: string; nested?: boolean } = $props();
	const parsedBlocks = $derived(blocks ?? parseMarkdownDocument(text));
</script>

<div class={nested ? 'markdown-nested' : `markdown-document ${className}`}>
	{#each parsedBlocks as block, index (index)}
		{#if block.kind === 'paragraph'}
			<p><MarkdownInline tokens={block.children} /></p>
		{:else if block.kind === 'heading'}
			{#if block.level === 1}
				<h1><MarkdownInline tokens={block.children} /></h1>
			{:else if block.level === 2}
				<h2><MarkdownInline tokens={block.children} /></h2>
			{:else if block.level === 3}
				<h3><MarkdownInline tokens={block.children} /></h3>
			{:else}
				<h4><MarkdownInline tokens={block.children} /></h4>
			{/if}
		{:else if block.kind === 'list'}
			{#if block.ordered}
				<ol>
					{#each block.items as item, itemIndex (itemIndex)}
						<li>
							{#if block.segments?.[itemIndex]}
								{#each block.segments[itemIndex] as segment, segmentIndex (segmentIndex)}
									{#if segment.kind === 'inline'}<MarkdownInline
											tokens={segment.children}
										/>{:else}<MarkdownRendererSelf blocks={segment.children} nested />{/if}
								{/each}
							{:else}
								<MarkdownInline tokens={item} />
							{/if}
						</li>
					{/each}
				</ol>
			{:else}
				<ul>
					{#each block.items as item, itemIndex (itemIndex)}
						<li>
							{#if block.segments?.[itemIndex]}
								{#each block.segments[itemIndex] as segment, segmentIndex (segmentIndex)}
									{#if segment.kind === 'inline'}<MarkdownInline
											tokens={segment.children}
										/>{:else}<MarkdownRendererSelf blocks={segment.children} nested />{/if}
								{/each}
							{:else}
								<MarkdownInline tokens={item} />
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		{:else if block.kind === 'code'}
			<MarkdownCodeBlock language={block.language} text={block.text} />
		{:else if block.kind === 'quote'}
			<blockquote><MarkdownRendererSelf blocks={block.children} nested /></blockquote>
		{:else if block.kind === 'callout'}
			<MarkdownCallout variant={block.variant} children={block.children} />
		{:else if block.kind === 'table'}
			<div class="markdown-table" role="presentation">
				<table>
					<thead>
						<tr>
							{#each block.header as cell, cellIndex (cellIndex)}
								<th><MarkdownInline tokens={cell} /></th>
							{/each}
						</tr>
					</thead>
					<tbody>
						{#each block.rows as row, rowIndex (rowIndex)}
							<tr>
								{#each row as cell, cellIndex (cellIndex)}
									<td><MarkdownInline tokens={cell} /></td>
								{/each}
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else if block.kind === 'rule'}
			<hr />
		{/if}
	{/each}
</div>

<style>
	.markdown-document {
		font-size: 0.92rem;
		line-height: 1.65;
	}

	.markdown-document :global(p),
	.markdown-nested :global(p) {
		margin: 0.45rem 0;
	}

	.markdown-document :global(h1),
	.markdown-document :global(h2),
	.markdown-document :global(h3),
	.markdown-document :global(h4) {
		margin: 1rem 0 0.35rem;
		line-height: 1.3;
		letter-spacing: -0.015em;
	}

	.markdown-document :global(h1) {
		font-size: 1.45rem;
	}

	.markdown-document :global(h2) {
		font-size: 1.22rem;
	}

	.markdown-document :global(h3) {
		font-size: 1.05rem;
	}

	.markdown-document :global(ul),
	.markdown-document :global(ol),
	.markdown-nested :global(ul),
	.markdown-nested :global(ol) {
		padding-left: 1.25rem;
		margin: 0.45rem 0;
	}

	.markdown-document :global(code):not(pre code),
	.markdown-nested :global(code):not(pre code) {
		padding: 0.08rem 0.24rem;
		border: 1px solid var(--border);
		border-radius: 0.25rem;
		background: var(--muted);
		font-family: var(--font-mono);
		font-size: 0.84em;
	}

	.markdown-document :global(a) {
		color: var(--primary);
		text-decoration-thickness: 1px;
		text-underline-offset: 2px;
	}

	.markdown-document :global(a:focus-visible) {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
		border-radius: 0.2rem;
	}

	.markdown-document :global(blockquote) {
		margin: 0.7rem 0;
		padding: 0.25rem 0 0.25rem 0.8rem;
		border-left: 3px solid var(--border);
		color: var(--muted-foreground);
	}

	.markdown-table {
		margin: 0.8rem 0;
		overflow-x: auto;
		border: 1px solid var(--border);
		border-radius: var(--radius);
	}

	.markdown-table table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.84rem;
	}

	.markdown-table th,
	.markdown-table td {
		padding: 0.45rem 0.55rem;
		border-bottom: 1px solid var(--border);
		text-align: left;
	}

	.markdown-table th {
		background: var(--muted);
		font-weight: 650;
	}

	.markdown-document :global(hr) {
		margin: 1rem 0;
		border: 0;
		border-top: 1px solid var(--border);
	}
</style>
