<script lang="ts">
	import { resolve } from '$app/paths';
	import { listSequences, type SequenceListItem } from '#lib/sequences.ts';
	import { ListOrdered, RefreshCw } from '@lucide/svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import SortHead from '#lib/components/SortHead.svelte';
	import { createLatestRequestGuard } from '#lib/request-guard.ts';
	import PageHeader from '#lib/components/docs/PageHeader.svelte';
	import { nextSort, type SortDir } from '#lib/table-sort.ts';
	import {
		Table,
		TableHeader,
		TableBody,
		TableRow,
		TableCell
	} from '#lib/components/ui/table/index.ts';

	// Creation happens from the composer's "Add to sequence" action: a sequence
	// needs at least one step, and the composer is the step source.
	let items = $state<SequenceListItem[]>([]);
	let total = $state(0);
	let loading = $state(true);
	let loadError = $state('');
	let search = $state('');
	let searchDebounced = $state('');
	const hasSearchFilter = $derived(searchDebounced !== '');
	let page = $state(1);
	let pageSize = $state(20);
	// '' keeps the API's default (name) order until a header is clicked.
	let sortKey = $state('');
	let sortDir = $state<SortDir>('asc');
	let searchTimer: ReturnType<typeof setTimeout> | undefined;
	const listRequestGuard = createLatestRequestGuard();

	// Reload whenever any list parameter changes; the search term enters
	// through its debounced snapshot so typing does not fire a request
	// per keystroke.
	$effect(() => {
		void searchDebounced;
		void sortKey;
		void sortDir;
		void page;
		void pageSize;
		load();
	});

	async function load() {
		const request = listRequestGuard.begin();
		loading = true;
		loadError = '';
		try {
			const res = await listSequences({
				search: searchDebounced,
				sort: sortKey || undefined,
				order: sortKey ? sortDir : undefined,
				page,
				page_size: pageSize
			});
			if (!listRequestGuard.isCurrent(request)) return;
			items = res.items;
			total = res.total;
		} catch (e) {
			if (!listRequestGuard.isCurrent(request)) return;
			items = [];
			total = 0;
			loadError = e instanceof Error ? e.message : String(e);
		} finally {
			if (listRequestGuard.isCurrent(request)) loading = false;
		}
	}

	function scheduleSearch() {
		clearTimeout(searchTimer);
		searchTimer = setTimeout(() => {
			searchDebounced = search.trim();
			page = 1;
		}, 300);
	}

	// ---- sorting (ticket 09) ------------------------------------------------
	// The API sorts the whole filtered list before paging, so a new sort
	// starts again from the first page.
	function applySort(col: string) {
		({ key: sortKey, dir: sortDir } = nextSort(sortKey, sortDir, col));
		page = 1;
	}
</script>

<PageHeader
	title="Sequences"
	eyebrow="Script composition"
	description="Named, ordered multi-function scripts built from the functions composer. Sequences live only in this app; create one via a function's Compose script action."
/>

<div class="toolbar" role="region" aria-label="Sequence filters">
	<Input
		class="search-input"
		type="search"
		placeholder="Search name or description…"
		aria-label="Search sequences"
		bind:value={search}
		oninput={scheduleSearch}
	/>
	<span class="muted count">
		{loading
			? 'Loading…'
			: loadError
				? 'Count unavailable'
				: `${total} sequence${total === 1 ? '' : 's'}`}
	</span>
</div>

{#if loadError}
	<div class="banner-error" role="alert">
		{loadError}<Button variant="outline" onclick={() => load()}>
			<RefreshCw size={16} /> Retry sequences
		</Button>
	</div>
{/if}

{#if !loading && !loadError && total === 0}
	<div class="empty-state" aria-live="polite">
		<div class="empty-symbol"><ListOrdered size={26} /></div>
		{#if hasSearchFilter}
			<h2>No sequences match the search</h2>
			<p>Try a different name or description term.</p>
		{:else}
			<h2>No sequences yet</h2>
			<p>
				Sequences are ordered multi-function scripts. Create one from a function's Compose
				script action, then manage it here.
			</p>
		{/if}
	</div>
{:else}
	<div class="sequence-table">
		<Table class="border-0">
			<TableHeader>
				<TableRow>
					<SortHead
						label="Name"
						col="name"
						active={sortKey}
						dir={sortDir}
						onclick={() => applySort('name')}
					/>
					<SortHead
						label="Description"
						col="description"
						active={sortKey}
						dir={sortDir}
						onclick={() => applySort('description')}
					/>
					<SortHead
						label="Steps"
						col="steps"
						active={sortKey}
						dir={sortDir}
						onclick={() => applySort('steps')}
					/>
					<SortHead
						label="Updated"
						col="updated_at"
						active={sortKey}
						dir={sortDir}
						onclick={() => applySort('updated_at')}
					/>
				</TableRow>
			</TableHeader>
			<TableBody>
				{#each items as s (s.id)}
					<TableRow>
						<TableCell>
							<a
								class="text-primary hover:underline"
								href={resolve('/sequences/[id]', { id: String(s.id) })}
							>
								{s.name}
							</a>
						</TableCell>
						<TableCell>{s.description || 'Not set'}</TableCell>
						<TableCell>{s.step_count}</TableCell>
						<TableCell class="text-muted-foreground text-xs"
							>{s.updated_at.slice(0, 10)}</TableCell
						>
					</TableRow>
				{:else}
					<TableRow>
						<TableCell colspan={4} class="banner-empty text-center" aria-live="polite">
							{#if loading}
								Loading…
							{:else if loadError}
								Sequences could not be loaded.
							{/if}
						</TableCell>
					</TableRow>
				{/each}
			</TableBody>
		</Table>

		{#if total > 0}
			<Pagination class="mt-0 border-t px-4 pt-2 pb-3" bind:page {total} bind:pageSize />
		{/if}
	</div>
{/if}

<style>
	.toolbar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px 16px;
		margin-bottom: 16px;
	}
	.toolbar :global(.search-input) {
		flex: 1 1 220px;
		min-width: 0;
	}
	.count {
		margin-left: auto;
		white-space: nowrap;
	}
	.empty-state {
		display: flex;
		flex-direction: column;
		align-items: center;
		padding: 56px 24px;
		border: 1px dashed var(--border);
		border-radius: var(--radius);
		text-align: center;
	}
	.empty-symbol {
		display: grid;
		place-items: center;
		width: 52px;
		height: 52px;
		margin-bottom: 14px;
		border-radius: var(--radius);
		background: var(--muted);
		color: var(--muted-foreground);
	}
	.empty-state h2 {
		margin: 0 0 6px;
		font-size: 15px;
		font-weight: 600;
	}
	.empty-state p {
		max-width: 46ch;
		margin: 0;
		color: var(--muted-foreground);
		font-size: 13px;
		line-height: 1.6;
	}
	.sequence-table {
		min-width: 0;
		overflow-x: auto;
		border: 1px solid var(--border);
		border-radius: var(--radius);
	}
</style>
