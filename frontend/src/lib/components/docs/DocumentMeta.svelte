<script lang="ts">
	import type { DocumentMetaItem } from '#lib/docs-navigation.ts';

	let { items = [] }: { items?: DocumentMetaItem[] } = $props();
</script>

{#if items.length}
	<dl class="docs-meta" aria-label="Document metadata">
		{#each items as item (item.label)}
			<div class:ok={item.tone === 'ok'} class:warn={item.tone === 'warn'}>
				<dt>{item.label}</dt>
				<dd>{item.value}</dd>
			</div>
		{/each}
	</dl>
{/if}

<style>
	.docs-meta {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem 0.8rem;
		margin: 0;
		font-size: 0.75rem;
	}

	.docs-meta div {
		display: flex;
		gap: 0.25rem;
		align-items: center;
	}

	.docs-meta dt {
		color: var(--muted-foreground);
	}

	.docs-meta dd {
		margin: 0;
		font-weight: 500;
	}

	.docs-meta .ok dd {
		color: var(--ok);
	}

	.docs-meta .warn dd {
		color: var(--warn);
	}
</style>
