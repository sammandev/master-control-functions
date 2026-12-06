<script lang="ts">
	import Badge from '#lib/components/ui/badge.svelte';

	import { exampleFieldUsage } from '#lib/example-field-usage.ts';

	let { script, convention }: { script: string; convention: number | null } = $props();

	const usage = $derived(exampleFieldUsage(script, convention));
	const empty = $derived(
		!usage.parameters.names.length &&
			!usage.parameters.raw &&
			!usage.criteria.names.length &&
			!usage.criteria.raw
	);
</script>

<div class="example-usage" role="group" aria-label="Fields used in script">
	{#if empty}
		<span class="usage-state">No parameters or criteria in this script.</span>
	{:else}
		{#if usage.parameters.names.length}
			<div class="usage-group">
				<span class="usage-label">Parameters</span>
				{#each usage.parameters.names as field (field)}<Badge
						variant="outline"
						class="max-w-full [overflow-wrap:anywhere] whitespace-normal"
					>
						{field}
					</Badge>{/each}
			</div>
		{:else if usage.parameters.raw}
			<div class="usage-group">
				<span class="usage-label">Raw parameters</span>
				<Badge variant="outline" class="max-w-full [overflow-wrap:anywhere] whitespace-normal">
					<code>{usage.parameters.raw}</code>
				</Badge>
			</div>
		{/if}
		{#if usage.criteria.names.length}
			<div class="usage-group">
				<span class="usage-label">Criteria</span>
				{#each usage.criteria.names as field (field)}<Badge
						variant="outline"
						class="max-w-full [overflow-wrap:anywhere] whitespace-normal"
					>
						{field}
					</Badge>{/each}
			</div>
		{:else if usage.criteria.raw}
			<div class="usage-group">
				<span class="usage-label">Raw criteria</span>
				<Badge variant="outline" class="max-w-full [overflow-wrap:anywhere] whitespace-normal">
					<code>{usage.criteria.raw}</code>
				</Badge>
			</div>
		{/if}
	{/if}
</div>

<style>
	.example-usage {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 6px 12px;
		min-width: 0;
		font-family: var(--default-font-family);
		white-space: normal;
	}
	.usage-group {
		display: inline-flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 4px;
		min-width: 0;
	}
	.usage-label,
	.usage-state {
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 600;
	}
	code {
		font-family: var(--mono);
		font-size: 10px;
		overflow-wrap: anywhere;
		white-space: normal;
	}
</style>
