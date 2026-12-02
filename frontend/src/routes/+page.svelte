<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import DeviceDirectory from '#lib/components/DeviceDirectory.svelte';
	import PageHeader from '#lib/components/docs/PageHeader.svelte';
	import { getReviewSummary } from '#lib/review.ts';

	let review = $state({ pending: 0, global_functions: 0 });
	onMount(async () => {
		try {
			review = await getReviewSummary();
		} catch {
			review = { pending: 0, global_functions: 0 };
		}
	});
</script>

<svelte:head><title>Devices | MasterControl Functions Database</title></svelte:head>

<PageHeader
	title="Devices"
	eyebrow="Device catalog"
	description="Choose a Device to inspect owned Functions, fields, examples and MCP readiness."
/>

{#if review.pending + review.global_functions > 0}
	<a class="review-banner" href={resolve('/review')}>
		<strong>{review.pending + review.global_functions}</strong>
		<span>
			ownership review item{review.pending + review.global_functions === 1 ? '' : 's'} need attention
		</span>
	</a>
{/if}
<DeviceDirectory />

<style>
	.review-banner {
		display: flex;
		align-items: center;
		gap: 12px;
		margin: 0 0 18px;
		padding: 12px 16px;
		border: 1px solid color-mix(in oklab, var(--warn), transparent 52%);
		border-radius: 12px;
		background: color-mix(in oklab, var(--warn), transparent 91%);
		color: var(--foreground);
		text-decoration: none;
	}
	.review-banner strong {
		font-size: 24px;
		line-height: 1;
		color: var(--warn);
	}
	.review-banner span {
		font-size: 13px;
		font-weight: 650;
	}
</style>
