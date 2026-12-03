<script lang="ts">
	import type { BreadcrumbItem } from '#lib/docs-navigation.ts';

	let { items = [] }: { items?: BreadcrumbItem[] } = $props();
</script>

{#if items.length}
	<nav aria-label="Breadcrumb" class="docs-breadcrumbs">
		<ol>
			{#each items as item, index (index)}
				<li>
					{#if item.href && index < items.length - 1}
						<!-- eslint-disable-next-line svelte/no-navigation-without-resolve -- breadcrumbs may be app-relative or externally supplied -->
						<a href={item.href}>{item.label}</a>
					{:else}
						<span aria-current={index === items.length - 1 ? 'page' : undefined}>{item.label}</span>
					{/if}
				</li>
			{/each}
		</ol>
	</nav>
{/if}

<style>
	.docs-breadcrumbs ol {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.35rem;
		padding: 0;
		margin: 0;
		font-size: 0.75rem;
		color: var(--muted-foreground);
		list-style: none;
	}

	.docs-breadcrumbs li:not(:last-child)::after {
		padding-left: 0.35rem;
		color: var(--muted-foreground);
		content: '›';
	}

	.docs-breadcrumbs a {
		color: inherit;
		text-decoration: none;
	}

	.docs-breadcrumbs a:hover {
		color: var(--primary);
	}

	.docs-breadcrumbs a:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
		border-radius: 0.25rem;
	}
</style>
