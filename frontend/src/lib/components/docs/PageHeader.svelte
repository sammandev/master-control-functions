<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { BreadcrumbItem, DocumentMetaItem } from '#lib/docs-navigation.ts';
	import Breadcrumbs from './Breadcrumbs.svelte';
	import DocumentMeta from './DocumentMeta.svelte';

	let {
		breadcrumbs = [],
		eyebrow,
		title,
		description,
		meta = [],
		actions
	}: {
		breadcrumbs?: BreadcrumbItem[];
		eyebrow?: string;
		title: string;
		description?: string;
		meta?: DocumentMetaItem[];
		actions?: Snippet;
	} = $props();
</script>

<header class="docs-page-header page-header">
	<div class="docs-page-heading">
		<div class="page-breadcrumbs"><Breadcrumbs items={breadcrumbs} /></div>
		{#if eyebrow}
			<p class="docs-eyebrow">{eyebrow}</p>
		{/if}
		<div class="docs-title-row">
			<div>
				<h1 class="page-title">{title}</h1>
				{#if description}
					<p class="docs-description page-description">{description}</p>
				{/if}
			</div>
			{#if actions}
				<div class="docs-actions page-actions">
					{@render actions()}
				</div>
			{/if}
		</div>
		<DocumentMeta items={meta} />
	</div>
</header>

<style>
	.docs-page-header {
		padding-bottom: 1rem;
		margin-bottom: 1rem;
		border-bottom: 1px solid var(--border);
	}

	.docs-page-heading {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
	}

	.docs-eyebrow {
		margin: 0;
		font-size: 0.72rem;
		font-weight: 600;
		color: var(--primary);
		text-transform: uppercase;
		letter-spacing: 0.08em;
	}

	.docs-title-row {
		display: flex;
		flex-wrap: wrap;
		gap: 0.75rem;
		align-items: flex-start;
		justify-content: space-between;
	}

	.docs-title-row h1 {
		margin: 0;
		font-size: clamp(1.35rem, 2vw, 1.75rem);
		font-weight: 700;
		line-height: 1.2;
		letter-spacing: -0.02em;
	}

	.docs-description {
		max-width: 64rem;
		margin: 0.35rem 0 0;
		font-size: 0.92rem;
		line-height: 1.55;
		color: var(--muted-foreground);
	}

	.docs-actions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
		justify-content: flex-end;
	}
</style>
