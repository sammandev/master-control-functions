<script lang="ts">
	import type { Snippet } from 'svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { ChevronDown } from '@lucide/svelte';

	let {
		title,
		count,
		description,
		actions,
		children,
		expanded = $bindable(true),
		flush = false
	}: {
		title: string;
		count: number;
		description: string;
		actions: Snippet;
		children: Snippet;
		expanded?: boolean;
		flush?: boolean;
	} = $props();
	const id = $props.id();
</script>

<section class="reference-section" aria-labelledby={`${id}-title`}>
	<header class="section-header">
		<div class="section-title">
			<div class="title-line">
				<h2 id={`${id}-title`}>{title}</h2>
				<Badge variant="outline">{count}</Badge>
			</div>
			<p>{description}</p>
		</div>
		<div class="section-actions">
			<div class="section-add">{@render actions()}</div>
			<Button
				class="section-toggle hover:bg-transparent"
				variant="ghost"
				size="sm"
				aria-label={`${expanded ? 'Collapse' : 'Expand'} ${title}`}
				aria-expanded={expanded}
				aria-controls={`${id}-body`}
				onclick={() => (expanded = !expanded)}
			>
				<span>{expanded ? 'Collapse' : 'Expand'}</span>
				<ChevronDown size={15} aria-hidden="true" class={expanded ? undefined : 'rotated'} />
			</Button>
		</div>
	</header>
	<div id={`${id}-body`} hidden={!expanded} class="section-body" class:flush>
		{@render children()}
	</div>
</section>

<style>
	.reference-section {
		min-width: 0;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--card);
	}
	.section-header {
		position: relative;
		display: flex;
		align-items: start;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 10px 14px;
		padding: 13px 14px;
	}
	.section-title {
		min-width: 0;
	}
	.title-line {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px;
	}
	h2 {
		margin: 0;
		font-size: 18px;
		letter-spacing: -0.02em;
	}
	.section-title p {
		margin: 3px 0 0;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.section-header :global(.section-toggle)::after {
		position: absolute;
		content: '';
		inset: 0;
		z-index: 1;
		cursor: pointer;
	}
	.section-add {
		position: relative;
		z-index: 2;
	}
	.section-actions {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		justify-content: flex-end;
		gap: 6px;
		margin-left: auto;
	}
	.section-body {
		padding: 0 14px 14px;
	}
	.section-body.flush {
		padding: 0;
		border-top: 1px solid var(--border);
	}
	.reference-section :global(svg.rotated) {
		transform: rotate(-90deg);
	}
	.reference-section :global(svg) {
		transition: transform 140ms ease;
	}
	@media (max-width: 560px) {
		.section-header {
			display: grid;
		}
		.section-actions {
			justify-content: start;
			margin-left: 0;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.reference-section :global(svg) {
			transition: none;
		}
	}
</style>
