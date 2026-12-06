<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { toast } from 'svelte-sonner';
	import type { DeviceFunctionRow } from '#lib/devices.ts';
	import type { FunctionRow } from '#lib/api.ts';
	import Breadcrumbs from '#lib/components/docs/Breadcrumbs.svelte';
	import type { BreadcrumbItem } from '#lib/docs-navigation.ts';
	import FunctionDialog from '#lib/components/FunctionDialog.svelte';
	import FunctionFieldsPanel from '#lib/components/FunctionFieldsPanel.svelte';
	import FunctionExamplesPanel from '#lib/components/FunctionExamplesPanel.svelte';
	import ComposePanel from '#lib/components/ComposePanel.svelte';
	import McpReadinessPanel from '#lib/components/McpReadinessPanel.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import * as Tabs from '#lib/components/ui/tabs/index.ts';
	import { Pencil, Trash2, CopyPlus, ShieldCheck, BookOpenText } from '@lucide/svelte';

	let {
		fn,
		breadcrumbs = [],
		onDeleted,
		onChanged
	}: {
		fn: DeviceFunctionRow | null;
		breadcrumbs?: BreadcrumbItem[];
		onDeleted?: () => void;
		onChanged?: () => void;
	} = $props();
	const tabs = [
		{ id: 'reference', label: 'Reference', icon: BookOpenText },
		{ id: 'compose', label: 'Compose', icon: CopyPlus },
		{ id: 'readiness', label: 'MCP readiness', icon: ShieldCheck }
	] as const;
	const requestedTab = $derived(page.url.searchParams.get('tab'));
	const active = $derived(
		requestedTab === 'compose' || requestedTab === 'readiness' ? requestedTab : 'reference'
	);
	const field = $derived(page.url.searchParams.get('field') ?? '');
	const example = $derived(page.url.searchParams.get('example') ?? '');
	let dialog = $state<'edit' | 'delete' | null>(null);

	function choose(tab: string) {
		if (tab === active) return;
		const url = new URL(page.url.href);
		url.searchParams.set('tab', tab);
		url.searchParams.delete('field');
		url.searchParams.delete('example');
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- preserves arbitrary existing query parameters on this dynamic route
		void goto(url, { replace: true, reset: false });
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
				{#if breadcrumbs.length}<div class="workspace-breadcrumbs">
						<Breadcrumbs items={breadcrumbs} />
					</div>{/if}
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
		<Tabs.Root value={active} onValueChange={choose} class="workspace-tabs">
			<Tabs.List aria-label="Function workspace sections" class="workspace-tab-list">
				{#each tabs as tab (tab.id)}
					<Tabs.Trigger value={tab.id} class="workspace-tab-trigger">
						<tab.icon size={15} aria-hidden="true" />
						{tab.label}
					</Tabs.Trigger>
				{/each}
			</Tabs.List>
			<Tabs.Content value="reference" class="tab-panel">
				{#if active === 'reference'}
					{#key fn.id}
						<div class="reference-sections">
							<FunctionFieldsPanel
								fnId={fn.id}
								kind="parameters"
								highlighted={requestedTab === 'criteria' || requestedTab === 'examples'
									? ''
									: field}
							/>
							<FunctionFieldsPanel
								fnId={fn.id}
								kind="criteria"
								highlighted={requestedTab === 'criteria' ? field : ''}
							/>
							<FunctionExamplesPanel
								fnId={fn.id}
								convention={fn.convention}
								highlighted={example}
							/>
						</div>
					{/key}
				{/if}
			</Tabs.Content>
			<Tabs.Content value="compose" class="tab-panel">
				{#if active === 'compose'}{#key fn.id}<ComposePanel fnId={fn.id} />{/key}{/if}
			</Tabs.Content>
			<Tabs.Content value="readiness" class="tab-panel">
				{#if active === 'readiness'}<McpReadinessPanel fnId={fn.id} auditor="" />{/if}
			</Tabs.Content>
		</Tabs.Root>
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
	.workspace-breadcrumbs {
		margin-bottom: 4px;
	}
	h1 {
		margin: 0 0 6px;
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
	.function-workspace :global(.workspace-tabs) {
		min-width: 0;
	}
	.function-workspace :global(.workspace-tab-list) {
		display: flex;
		max-width: 100%;
		gap: 2px;
		padding: 3px;
		border: 1px solid var(--border);
		border-radius: 10px;
		background: var(--card);
		overflow: auto;
	}
	.function-workspace :global(.workspace-tab-trigger) {
		display: flex;
		flex-shrink: 0;
		align-items: center;
		gap: 6px;
		padding: 7px 11px;
		border: 0;
		border-radius: 8px;
		background: transparent;
		color: var(--muted-foreground);
		font-size: 12px;
		font-weight: 650;
		cursor: pointer;
		white-space: nowrap;
	}
	.function-workspace :global(.workspace-tab-trigger[data-state='active']) {
		background: color-mix(in oklab, var(--primary), transparent 90%);
		color: var(--primary);
	}
	.function-workspace :global(.workspace-tab-trigger:focus-visible) {
		outline: 2px solid var(--ring);
		outline-offset: -2px;
	}
	.function-workspace :global(.tab-panel) {
		min-width: 0;
		padding-top: 16px;
	}
	.reference-sections {
		display: grid;
		gap: 18px;
		min-width: 0;
	}
	@media (max-width: 900px) {
		.workspace-head {
			display: grid;
		}
		.head-actions {
			justify-content: start;
		}
		.function-workspace :global(.workspace-tab-trigger) {
			gap: 4px;
			padding-inline: 8px;
			font-size: 12px;
		}
	}
</style>
