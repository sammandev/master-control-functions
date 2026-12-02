<script lang="ts">
	import type { OutlineItem } from '#lib/docs-navigation.ts';

	let {
		items = [],
		activeId,
		title = 'On this page'
	}: { items?: OutlineItem[]; activeId?: string; title?: string } = $props();
</script>

<nav class="docs-outline" aria-label="Page outline">
	<h2>{title}</h2>
	{#if items.length}
		<ol>
			{#each items as item (item.id)}
				<li class:level-3={item.level === 3}>
					<a href={`#${item.id}`} aria-current={activeId === item.id ? 'location' : undefined}>
						{item.label}
					</a>
				</li>
			{/each}
		</ol>
	{/if}
	<a class="back-to-top" href="#top">Back to top</a>
</nav>

<style>
	.docs-outline {
		display: flex;
		flex-direction: column;
		gap: 0.45rem;
		font-size: 0.75rem;
	}

	.docs-outline h2 {
		margin: 0;
		font-size: 0.72rem;
		font-weight: 600;
		color: var(--foreground);
	}

	.docs-outline ol {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
		padding: 0;
		margin: 0;
		list-style: none;
	}

	.docs-outline li.level-3 a {
		padding-left: 1.35rem;
	}

	.docs-outline a {
		display: block;
		padding: 0.18rem 0 0.18rem 0.6rem;
		color: var(--muted-foreground);
		text-decoration: none;
		border-left: 2px solid var(--border);
	}

	.docs-outline a:hover,
	.docs-outline a[aria-current='location'] {
		color: var(--primary);
		border-left-color: var(--primary);
	}

	.docs-outline a:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
		border-radius: 0.25rem;
	}

	.back-to-top {
		margin-top: 0.35rem;
		font-weight: 500;
	}
</style>
