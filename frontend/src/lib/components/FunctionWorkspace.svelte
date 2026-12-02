<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { SvelteURLSearchParams } from 'svelte/reactivity';
	import type { Component } from 'svelte';
	import type { DeviceFunctionRow } from '#lib/devices.ts';
	import type { FunctionRow } from '#lib/api.ts';
	import FunctionDialog from '#lib/components/FunctionDialog.svelte';
	import FunctionFieldsPanel from '#lib/components/FunctionFieldsPanel.svelte';
	import FunctionExamplesPanel from '#lib/components/FunctionExamplesPanel.svelte';
	import ComposePanel from '#lib/components/ComposePanel.svelte';
	import McpReadinessPanel from '#lib/components/McpReadinessPanel.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import {
		Pencil,
		Trash2,
		CopyPlus,
		ShieldCheck,
		Settings2,
		ListChecks,
		BookOpenText
	} from '@lucide/svelte';

	let {
		fn,
		deviceName,
		onDeleted,
		onChanged
	}: {
		fn: DeviceFunctionRow | null;
		deviceName: string;
		onDeleted?: () => void;
		onChanged?: () => void;
	} = $props();
	type Tab = 'parameters' | 'criteria' | 'examples' | 'compose' | 'readiness';
	const tabs: { id: Tab; label: string; icon: Component }[] = [
		{ id: 'parameters', label: 'Parameters', icon: Settings2 },
		{ id: 'criteria', label: 'Criteria', icon: ListChecks },
		{ id: 'examples', label: 'Examples', icon: BookOpenText },
		{ id: 'compose', label: 'Compose', icon: CopyPlus },
		{ id: 'readiness', label: 'MCP readiness', icon: ShieldCheck }
	];
	let dialog = $state<'edit' | 'delete' | null>(null);
	const active = $derived((page.url.searchParams.get('tab') as Tab | null) ?? 'parameters');
	function choose(tab: Tab) {
		const qs = new SvelteURLSearchParams(page.url.search);
		qs.set('tab', tab);
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- preserves arbitrary existing query parameters on this dynamic route
		void goto(`${page.url.pathname}?${qs}`, { replace: true });
	}
	async function saved(row: FunctionRow | null) {
		if (row === null) {
			toast.success('Function deleted');
			onDeleted?.();
		} else {
			toast.success('Function saved');
			onChanged?.();
		}
	}
</script>

{#if !fn}
	<section class="workspace-empty">
		<h2>Select a Function</h2>
		<p>
			The workspace opens here with its owned parameters, criteria, examples, composer and MCP
			readiness.
		</p>
	</section>
{:else}
	<section class="function-workspace">
		<header class="workspace-head">
			<div class="identity">
				<div class="crumbs">
					<span>{deviceName || 'Global'}</span><span>/</span><strong>{fn.name}</strong>
				</div>
				<h1>{fn.name}</h1>
				<p>{fn.description || 'No Function description recorded.'}</p>
				<div class="tags">
					<Badge>{fn.source}</Badge>{#if fn.category}<Badge variant="outline">
							{fn.category}
						</Badge>{/if}{#if fn.execution_phase}<Badge variant="outline">
							{fn.execution_phase}
						</Badge>{/if}{#if fn.execution_role}<Badge variant="outline">
							{fn.execution_role}
						</Badge>{/if}
				</div>
			</div>
			<div class="head-actions">
				<Button variant="outline" size="sm" onclick={() => (dialog = 'edit')}>
					<Pencil size={14} /> Edit
				</Button><Button variant="outline" size="sm" onclick={() => (dialog = 'delete')}>
					<Trash2 size={14} /> Delete
				</Button>
			</div>
		</header>
		<nav class="tabs" aria-label="Function workspace sections">
			{#each tabs as tab (tab.id)}<button
					class:active={active === tab.id}
					onclick={() => choose(tab.id)}
				>
					<tab.icon size={15} />{tab.label}
				</button>{/each}
		</nav>
		<div class="tab-panel">
			{#if active === 'parameters'}<FunctionFieldsPanel fnId={fn.id} kind="parameters" />
			{:else if active === 'criteria'}<FunctionFieldsPanel fnId={fn.id} kind="criteria" />
			{:else if active === 'examples'}<FunctionExamplesPanel fnId={fn.id} />
			{:else if active === 'compose'}{#key fn.id}<ComposePanel fnId={fn.id} />{/key}
			{:else}<McpReadinessPanel fnId={fn.id} auditor="" />{/if}
		</div>
		{#if dialog}<FunctionDialog
				mode={dialog}
				{fn}
				onClose={() => (dialog = null)}
				onSaved={saved}
			/>{/if}
	</section>
{/if}

<style>
	.workspace-empty {
		display: grid;
		place-items: center;
		align-content: center;
		min-height: 420px;
		padding: 24px;
		border: 1px dashed var(--border);
		border-radius: 16px;
		text-align: center;
		color: var(--muted-foreground);
	}
	.workspace-empty h2 {
		margin: 0;
		color: var(--foreground);
		font-size: 24px;
	}
	.workspace-empty p {
		max-width: 430px;
	}
	.function-workspace {
		min-width: 0;
	}
	.workspace-head {
		display: flex;
		justify-content: space-between;
		gap: 16px;
		padding: 18px 0 14px;
	}
	.identity {
		min-width: 0;
	}
	.crumbs {
		display: flex;
		gap: 7px;
		color: var(--muted-foreground);
		font-size: 11px;
		text-transform: uppercase;
		letter-spacing: 0.08em;
	}
	.crumbs strong {
		color: var(--primary);
	}
	h1 {
		margin: 4px 0 6px;
		font-size: 30px;
		letter-spacing: -0.04em;
		overflow-wrap: anywhere;
	}
	.identity > p {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 13px;
	}
	.tags {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		margin-top: 12px;
	}
	.head-actions {
		display: flex;
		gap: 7px;
		align-items: start;
	}
	.tabs {
		display: flex;
		gap: 2px;
		padding: 3px;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--card);
		overflow: auto;
	}
	.tabs button {
		display: flex;
		align-items: center;
		gap: 6px;
		padding: 7px 11px;
		border: 0;
		border-radius: 8px;
		color: var(--muted-foreground);
		background: transparent;
		font-size: 12px;
		font-weight: 650;
		cursor: pointer;
		white-space: nowrap;
	}
	.tabs button.active {
		color: var(--primary);
		background: color-mix(in oklab, var(--primary), transparent 90%);
	}
	.tab-panel {
		padding-top: 16px;
	}
	@media (max-width: 900px) {
		.workspace-head {
			display: grid;
		}
		.head-actions {
			justify-content: start;
		}
	}
</style>
