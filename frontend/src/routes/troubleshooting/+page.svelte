<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { page as appPage } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { ChevronRight, Download, Layers, Plus, RefreshCw, Search, Upload } from '@lucide/svelte';
	import { listDevices, type DeviceSummary } from '#lib/devices.ts';
	import { createLatestRequestGuard } from '#lib/request-guard.ts';
	import {
		categoryLabel,
		deleteTroubleshootingGuide,
		getTroubleshootingGuide,
		listRelatedTroubleshootingGuides,
		listTroubleshootingDevices,
		listTroubleshootingGroups,
		listTroubleshootingGroupGuides,
		troubleshootingGroupKey,
		type TroubleshootingGroup,
		type TroubleshootingGuideDetail,
		type TroubleshootingGuideListItem
	} from '#lib/troubleshooting.ts';
	import {
		listTroubleshootingCategories,
		listTroubleshootingProjects,
		type TroubleshootingCategory,
		type TroubleshootingProject
	} from '#lib/troubleshooting-registry.ts';
	import DevicePicker from '#lib/components/DevicePicker.svelte';
	import TroubleshootingDetail from '#lib/components/TroubleshootingDetail.svelte';
	import TroubleshootingDialog, {
		type TroubleshootingDialogMode
	} from '#lib/components/TroubleshootingDialog.svelte';
	import TroubleshootingRegistryDialog from '#lib/components/TroubleshootingRegistryDialog.svelte';
	import TroubleshootingBulkImportDialog from '#lib/components/TroubleshootingBulkImportDialog.svelte';
	import TroubleshootingExportDialog from '#lib/components/TroubleshootingExportDialog.svelte';
	import AlertDialog from '#lib/components/ui/alert-dialog.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import Select from '#lib/components/ui/select.svelte';

	let search = $state('');
	let debouncedSearch = $state('');
	let category = $state('_all');
	let device = $state('_all');
	let page = $state(1);
	let pageSize = $state(20);

	let items = $state<TroubleshootingGroup[]>([]);
	let total = $state(0);
	let loadingList = $state(true);
	let listError = $state('');
	let bulkImportOpen = $state(false);
	let exportSelection = $state<{ guide?: Pick<TroubleshootingGuideDetail, 'id' | 'title'> }>();

	let selectedId = $state<number | null>(null);
	let selectedGroup = $state<TroubleshootingGroup | null>(null);
	let groupGuides = $state<TroubleshootingGuideListItem[]>([]);
	let loadingGroup = $state(false);
	let groupError = $state('');
	let selectedDetail = $state<TroubleshootingGuideDetail | null>(null);
	let loadingDetail = $state(false);
	let detailError = $state('');

	let deviceSummaries = $state<DeviceSummary[]>([]);
	let categories = $state<TroubleshootingCategory[]>([]);
	let projects = $state<TroubleshootingProject[]>([]);
	let categoryError = $state('');
	let projectError = $state('');
	let relatedGuides = $state<TroubleshootingGuideListItem[]>([]);
	let loadingRelated = $state(false);
	let relatedError = $state('');
	const listRequestGuard = createLatestRequestGuard();
	const groupRequestGuard = createLatestRequestGuard();
	const detailRequestGuard = createLatestRequestGuard();

	let manageOpen = $state(false);
	let dialogOpen = $state(false);
	let dialogMode = $state<TroubleshootingDialogMode>('create');
	let dialogTarget = $state<TroubleshootingGuideDetail | null>(null);

	let deleteTarget = $state<TroubleshootingGuideDetail | null>(null);
	let deleteBusy = $state(false);

	let searchTimer: ReturnType<typeof setTimeout> | undefined;
	function handleSearchInput(value: string) {
		search = value;
		clearTimeout(searchTimer);
		searchTimer = setTimeout(() => {
			debouncedSearch = value.trim();
			page = 1;
			void refreshList();
		}, 220);
	}

	onDestroy(() => {
		clearTimeout(searchTimer);
		listRequestGuard.begin();
		groupRequestGuard.begin();
		detailRequestGuard.begin();
	});

	async function loadDeviceOptions() {
		const [catalog, guides] = await Promise.allSettled([
			listDevices(),
			listTroubleshootingDevices()
		]);
		// DevicePicker also self-loads if summaries are empty
		if (catalog.status === 'rejected') return;
		const known = new Set(catalog.value.items.map((item) => item.device_name));
		const guideOnly =
			guides.status === 'fulfilled' ? guides.value.items.filter((name) => !known.has(name)) : [];
		if (!guideOnly.length) {
			deviceSummaries = catalog.value.items;
			return;
		}
		deviceSummaries = [
			...catalog.value.items,
			...guideOnly.map((device_name) => ({
				device_name,
				functions: 0,
				parameters: 0,
				criteria: 0,
				examples: 0
			}))
		].sort((a, b) => a.device_name.localeCompare(b.device_name));
	}

	async function loadCategories(): Promise<boolean> {
		categoryError = '';
		try {
			categories = (await listTroubleshootingCategories()).items;
			return true;
		} catch (err) {
			categoryError = err instanceof Error ? err.message : String(err);
			return false;
		}
	}

	async function loadProjects(): Promise<boolean> {
		projectError = '';
		try {
			projects = (await listTroubleshootingProjects()).items;
			return true;
		} catch (err) {
			projectError = err instanceof Error ? err.message : String(err);
			return false;
		}
	}

	async function loadMetadataResults() {
		return Promise.all([loadCategories(), loadProjects()]);
	}

	async function loadMetadata(): Promise<void> {
		await loadMetadataResults();
	}

	async function retryMetadata() {
		const stableSelectedId = selectedId;
		const metadataLoaded = await loadMetadataResults();
		if (!metadataLoaded.every(Boolean)) return;
		if (category !== '_all' && !categories.some((item) => item.key === category)) {
			category = '_all';
			page = 1;
		}
		await refreshList(stableSelectedId ?? undefined);
	}

	async function handleRegistryChanged() {
		await retryMetadata();
	}

	async function refreshList(preferId?: number) {
		const request = listRequestGuard.begin();
		const requestedPage = page;
		const requestedPageSize = pageSize;
		detailRequestGuard.begin();
		groupRequestGuard.begin();
		loadingList = true;
		loadingGroup = false;
		loadingDetail = false;
		loadingRelated = false;
		listError = '';
		groupError = '';
		try {
			const res = await listTroubleshootingGroups({
				search: debouncedSearch || undefined,
				category: category !== '_all' ? category : undefined,
				device: device !== '_all' ? device : undefined,
				page: requestedPage,
				page_size: requestedPageSize
			});
			if (!listRequestGuard.isCurrent(request)) return;
			const lastPage = Math.ceil(res.total / requestedPageSize);
			if (lastPage > 0 && requestedPage > lastPage) {
				page = lastPage;
				await refreshList(preferId);
				return;
			}
			items = res.items;
			total = res.total;

			const target =
				res.items.find(
					(item) =>
						selectedGroup &&
						troubleshootingGroupKey(item) === troubleshootingGroupKey(selectedGroup)
				) ?? res.items[0];
			if (target) {
				void selectGroup(target, preferId ?? selectedId ?? undefined);
			} else {
				selectedId = null;
				selectedGroup = null;
				groupGuides = [];
				selectedDetail = null;
				relatedGuides = [];
			}
		} catch (err) {
			if (listRequestGuard.isCurrent(request)) {
				listError = err instanceof Error ? err.message : String(err);
			}
		} finally {
			if (listRequestGuard.isCurrent(request)) loadingList = false;
		}
	}

	async function selectGroup(group: TroubleshootingGroup, preferId?: number) {
		const request = groupRequestGuard.begin();
		detailRequestGuard.begin();
		selectedGroup = group;
		selectedId = null;
		selectedDetail = null;
		groupGuides = [];
		relatedGuides = [];
		loadingDetail = false;
		loadingRelated = false;
		detailError = '';
		relatedError = '';
		groupError = '';
		loadingGroup = true;
		try {
			const result = await listTroubleshootingGroupGuides(group);
			if (!groupRequestGuard.isCurrent(request)) return;
			groupGuides = result.items;
			const target = result.items.find((item) => item.id === preferId) ?? result.items[0];
			if (target) void selectGuide(target.id);
		} catch (err) {
			if (groupRequestGuard.isCurrent(request))
				groupError = err instanceof Error ? err.message : String(err);
		} finally {
			if (groupRequestGuard.isCurrent(request)) loadingGroup = false;
		}
	}

	async function selectGuide(id: number) {
		const request = detailRequestGuard.begin();
		selectedId = id;
		selectedDetail = null;
		loadingDetail = true;
		loadingRelated = false;
		detailError = '';
		try {
			const detail = await getTroubleshootingGuide(id);
			if (!detailRequestGuard.isCurrent(request)) return;
			selectedDetail = detail;
			void loadRelatedGuides(id, request);
		} catch (err) {
			if (detailRequestGuard.isCurrent(request)) {
				detailError = err instanceof Error ? err.message : String(err);
			}
		} finally {
			if (detailRequestGuard.isCurrent(request)) loadingDetail = false;
		}
	}

	async function loadRelatedGuides(id: number, request: number) {
		relatedGuides = [];
		relatedError = '';
		loadingRelated = true;
		try {
			const related = await listRelatedTroubleshootingGuides(id);
			if (detailRequestGuard.isCurrent(request)) relatedGuides = related.items;
		} catch (err) {
			if (detailRequestGuard.isCurrent(request)) {
				relatedError = err instanceof Error ? err.message : String(err);
			}
		} finally {
			if (detailRequestGuard.isCurrent(request)) loadingRelated = false;
		}
	}

	function clearFilters() {
		clearTimeout(searchTimer);
		search = '';
		debouncedSearch = '';
		category = '_all';
		device = '_all';
		page = 1;
		void refreshList();
	}

	function openCreate() {
		dialogMode = 'create';
		dialogTarget = null;
		dialogOpen = true;
	}

	function openEdit(guide: TroubleshootingGuideDetail) {
		dialogMode = 'edit';
		dialogTarget = guide;
		dialogOpen = true;
	}

	function openAddAlternate(guide: TroubleshootingGuideDetail) {
		dialogMode = 'alternate';
		dialogTarget = guide;
		dialogOpen = true;
	}

	async function confirmDelete() {
		if (!deleteTarget) return;
		deleteBusy = true;
		try {
			await deleteTroubleshootingGuide(deleteTarget.id);
			toast.success(`Deleted guide "${deleteTarget.title}"`);
			deleteTarget = null;
			selectedId = null;
			await refreshList();
		} catch (err) {
			toast.error(err instanceof Error ? err.message : String(err));
		} finally {
			deleteBusy = false;
		}
	}

	const hasActiveFilters = $derived(
		Boolean(debouncedSearch || category !== '_all' || device !== '_all')
	);

	async function openDeepLinkedGuide(id: number) {
		try {
			const detail = await getTroubleshootingGuide(id);
			search = detail.title;
			debouncedSearch = detail.title;
			category = detail.category || '_all';
			device = detail.device_name || '_all';
			page = 1;
			await refreshList(id);
		} catch (err) {
			toast.error(err instanceof Error ? err.message : String(err));
			await refreshList();
		}
	}

	onMount(() => {
		void loadDeviceOptions();
		void loadMetadata();
		const deepLinkedGuide = Number(appPage.url.searchParams.get('guide') || 0);
		if (deepLinkedGuide) void openDeepLinkedGuide(deepLinkedGuide);
		else void refreshList();
	});
</script>

<header class="docs-page-heading">
	<div class="docs-heading-copy">
		<p class="eyebrow">Operations reference</p>
		<div class="directory-title">
			<h1>Troubleshooting Guides</h1>
			<span>
				{#if loadingList}
					Loading guides…
				{:else if listError}
					Count unavailable
				{:else}
					{total} {total === 1 ? 'group' : 'groups'}
				{/if}
			</span>
		</div>
		<p class="text-muted-foreground mt-1 text-sm">
			Step-by-step resolution guides for troubleshooting.
		</p>
	</div>
	<div class="heading-actions">
		<Button variant="secondary" onclick={() => (manageOpen = true)}>Manage Labels</Button>
		<Button variant="outline" onclick={() => (bulkImportOpen = true)}>
			<Upload size={16} /> Import
		</Button>
		<Button variant="outline" aria-label="Export Guides" onclick={() => (exportSelection = {})}>
			<Download size={16} /> Export
		</Button>
		<Button onclick={openCreate}>
			<Plus size={16} />
			<span>New Guide</span>
		</Button>
	</div>
</header>

<div class="filters">
	<div class="filter-field">
		<span>Testing Stage / Category</span>
		<Select
			ariaLabel={`Filter by category: ${categories.find((item) => item.key === category)?.label ?? 'All Stages'}`}
			class="registry-filter"
			value={category}
			options={[
				{ value: '_all', label: 'All Stages' },
				...categories.map((item) => ({ value: item.key, label: item.label }))
			]}
			onchange={(value) => {
				category = value;
				page = 1;
				void refreshList();
			}}
		/>
	</div>

	<div class="filter-field">
		<span>Device / Interface</span>
		<DevicePicker
			id="troubleshooting-device-filter"
			label="Device / Interface"
			compact
			comfortable
			blankLabel="Global only (no Device assigned)"
			allowAll
			{device}
			summaries={deviceSummaries}
			fullWidth
			onValueChange={(value) => {
				device = value;
				page = 1;
				void refreshList();
			}}
		/>
	</div>

	{#if hasActiveFilters}
		<Button variant="secondary" class="clear-filters" onclick={clearFilters}>Clear filters</Button>
	{/if}
</div>

{#if categoryError || projectError}
	<div class="metadata-error banner-error" role="alert">
		<span>
			{[
				categoryError && `Categories: ${categoryError}`,
				projectError && `Projects: ${projectError}`
			]
				.filter(Boolean)
				.join(' · ')}
		</span>
		<Button variant="outline" size="sm" onclick={retryMetadata}>
			<RefreshCw size={14} />Retry metadata
		</Button>
	</div>
{/if}

<div class="troubleshooting-docs-shell">
	<aside aria-label="Guide catalog" class="guide-list">
		<div class="rail-controls">
			<div class="rail-heading">
				<h2>Troubleshooting Catalog</h2>
				{#if !loadingList && !listError}
					<span>{total} total</span>
				{/if}
			</div>
			<div class="catalog-controls">
				<div class="guide-search">
					<Search size={16} />
					<Input
						type="search"
						placeholder="Search symptom, function, or title…"
						aria-label="Search troubleshooting guides"
						value={search}
						oninput={(e) => handleSearchInput(e.currentTarget.value)}
					/>
				</div>
			</div>
		</div>

		{#if loadingList}
			<p class="banner-empty" role="status">Loading troubleshooting guides…</p>
		{:else if listError}
			<div class="banner-error" role="alert">
				<span>{listError}</span>
				<Button variant="outline" size="sm" onclick={() => refreshList()}>
					<RefreshCw size={14} />
					<span>Retry</span>
				</Button>
			</div>
		{:else if items.length === 0}
			<div class="banner-empty" role="status">
				<p>No troubleshooting guides match the current filters.</p>
				<div class="mt-2 flex justify-center gap-2">
					{#if hasActiveFilters}
						<Button variant="secondary" size="sm" onclick={clearFilters}>Reset filters</Button>
					{/if}
					<Button size="sm" onclick={openCreate}>
						<Plus size={14} />
						<span>Create Guide</span>
					</Button>
				</div>
			</div>
		{:else}
			{#each items as row (troubleshootingGroupKey(row))}
				<div class="catalog-row">
					<button
						type="button"
						class={[
							'focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none',
							{
								chosen:
									selectedGroup !== null &&
									troubleshootingGroupKey(selectedGroup) === troubleshootingGroupKey(row)
							}
						]}
						aria-pressed={selectedGroup !== null &&
							troubleshootingGroupKey(selectedGroup) === troubleshootingGroupKey(row)}
						onclick={() => selectGroup(row)}
					>
						<div class="flex flex-wrap items-center gap-1.5">
							<div class="guide-labels flex flex-wrap items-center gap-1.5">
								{#each row.project_keys as key (key)}
									<Badge variant="outline">
										{projects.find((project) => project.key === key)?.label ?? key}
									</Badge>
								{/each}
								<Badge variant="outline">{row.device_name || 'Global'}</Badge>
								{#if row.function_name}
									<Badge variant="outline">
										<code class="font-mono">{row.function_name}</code>
									</Badge>
								{/if}
							</div>
							{#if row.guide_count > 0}
								<span
									class="text-primary inline-flex items-center gap-1 text-[11px] font-semibold"
									title="{row.guide_count} guides in this group"
								>
									<Layers size={11} />
									{row.guide_count} guides
								</span>
							{/if}
						</div>
						<span class="sr-only">Select group </span>
						<strong>{row.function_name || 'Unassigned function'}</strong>
						<span class="meta-line">
							{categoryLabel(row.category, categories)}
						</span>
						<ChevronRight size={16} class="chevron-icon" />
					</button>
				</div>
			{/each}

			<Pagination
				variant="rail"
				pageSizeLabel={`${pageSize} / page, Page size`}
				{page}
				{total}
				{pageSize}
				onPageChange={(nextPage) => {
					page = nextPage;
					void refreshList();
				}}
				onPageSizeChange={(nextSize) => {
					pageSize = nextSize;
					page = 1;
					void refreshList();
				}}
			/>
		{/if}
	</aside>

	<div class="detail-pane guide-document">
		{#if loadingGroup}
			<p class="banner-empty" role="status">Loading group guides…</p>
		{:else if groupError}
			<div class="banner-error" role="alert">
				<span>{groupError}</span><Button
					variant="outline"
					size="sm"
					onclick={() => selectedGroup && selectGroup(selectedGroup)}
				>
					Retry
				</Button>
			</div>
		{:else if groupGuides.length > 0}
			<nav
				aria-label="Guides in selected group"
				class="flex max-h-56 flex-wrap gap-2 overflow-y-auto"
			>
				{#each groupGuides as guide (guide.id)}
					<Button
						variant={selectedId === guide.id ? 'default' : 'outline'}
						size="sm"
						class="max-w-full min-w-0"
						title={guide.title}
						onclick={() => selectGuide(guide.id)}
					>
						<span class="truncate">{guide.title}</span>
					</Button>
				{/each}
			</nav>
		{/if}
		{#if loadingDetail}
			<p class="banner-empty" role="status">Loading step-by-step guide…</p>
		{:else if detailError}
			<div class="banner-error" role="alert">
				<span>{detailError}</span>
				{#if selectedId !== null}
					<Button variant="outline" size="sm" onclick={() => selectGuide(selectedId!)}>
						<RefreshCw size={14} />
						<span>Retry</span>
					</Button>
				{/if}
			</div>
		{:else if selectedDetail}
			{#if relatedError}
				<div class="banner-error" role="alert">
					<span>{relatedError}</span>
					<Button
						variant="outline"
						size="sm"
						onclick={() => loadRelatedGuides(selectedDetail!.id, detailRequestGuard.begin())}
					>
						Retry related guides
					</Button>
				</div>
			{/if}
			<TroubleshootingDetail
				guide={selectedDetail}
				{relatedGuides}
				{loadingRelated}
				{categories}
				{projects}
				onSelectGuide={(id) => selectGuide(id)}
				onAddAlternate={openAddAlternate}
				onEdit={openEdit}
				onExport={({ id, title }) => (exportSelection = { guide: { id, title } })}
				onDelete={(guide) => {
					deleteTarget = guide;
				}}
			/>
		{:else}
			<p class="banner-empty" role="status">
				Select a troubleshooting guide from the catalog or create a new one.
			</p>
		{/if}
	</div>
</div>

{#if bulkImportOpen}
	<TroubleshootingBulkImportDialog
		onClose={() => (bulkImportOpen = false)}
		onImported={({ created, updated }) => {
			toast.success(`Import complete: ${created} created, ${updated} updated`);
			void refreshList();
			void loadDeviceOptions();
		}}
	/>
{/if}

{#if exportSelection}
	<TroubleshootingExportDialog
		initialGuide={exportSelection.guide}
		{projects}
		filters={{ search: search.trim(), category, device }}
		onClose={() => (exportSelection = undefined)}
	/>
{/if}

{#if dialogOpen}
	<TroubleshootingDialog
		open={dialogOpen}
		mode={dialogMode}
		initialGuide={dialogTarget}
		{deviceSummaries}
		{categories}
		{projects}
		onRegistryChanged={loadMetadata}
		onOpenChange={(o) => {
			dialogOpen = o;
		}}
		onSaved={async (saved) => {
			toast.success(
				dialogMode === 'edit'
					? `Updated guide "${saved.title}"`
					: dialogMode === 'alternate'
						? `Added alternate solution "${saved.title}"`
						: `Created guide "${saved.title}"`
			);
			selectedGroup = {
				device_name: saved.device_name,
				function_name: saved.function_name,
				category: saved.category,
				project_keys: saved.project_keys,
				guide_count: 1
			};
			await refreshList(saved.id);
		}}
	/>
{/if}

<TroubleshootingRegistryDialog
	open={manageOpen}
	{categories}
	{projects}
	onOpenChange={(value) => {
		manageOpen = value;
	}}
	onChanged={handleRegistryChanged}
/>

<AlertDialog
	open={deleteTarget !== null}
	onOpenChange={(o) => {
		if (!o && !deleteBusy) deleteTarget = null;
	}}
	title="Delete Troubleshooting Guide?"
	description={deleteTarget
		? `Delete "${deleteTarget.title}" and all ${deleteTarget.steps.length} resolution steps? Other guides in this group will remain intact.`
		: ''}
	confirmLabel={deleteBusy ? 'Deleting…' : 'Delete Guide'}
	onConfirm={confirmDelete}
/>

<style>
	.docs-page-heading,
	.directory-title,
	.heading-actions {
		display: flex;
		align-items: center;
		gap: 16px;
	}
	.docs-page-heading {
		justify-content: space-between;
		flex-wrap: wrap;
		margin: 8px 0 18px;
		padding-bottom: 18px;
		border-bottom: 1px solid var(--border);
	}
	.docs-heading-copy {
		min-width: min(100%, 430px);
	}
	.directory-title {
		gap: 8px;
		align-items: baseline;
	}
	.eyebrow {
		margin: 0 0 7px;
		color: var(--device-badge-foreground);
		font-size: 12px;
		font-weight: 720;
		letter-spacing: 0.02em;
	}
	h1 {
		font-size: 30px;
		font-weight: 680;
		letter-spacing: -0.025em;
		line-height: 1.2;
	}
	.heading-actions {
		flex-wrap: wrap;
		gap: 8px;
	}
	.directory-title span {
		color: var(--muted-foreground);
		font-size: 12px;
		background: var(--muted);
		border-radius: 4px;
		padding: 4px 8px;
	}
	.filters {
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: 10px;
		margin-bottom: 20px;
	}
	.filter-field {
		display: grid;
		gap: 5px;
		flex: 1 1 180px;
		min-width: 0;
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 600;
	}
	.filters :global(.clear-filters) {
		flex: 0 0 auto;
	}
	.filters :global(.registry-filter) {
		height: 40px;
	}
	.metadata-error {
		padding: 10px 16px;
		margin: -8px 0 16px;
		display: flex;
		align-items: center;
		justify-content: center;
		flex-wrap: wrap;
	}
	.guide-search {
		position: relative;
		min-width: 0;
	}
	.guide-search :global(svg) {
		position: absolute;
		left: 12px;
		top: 9px;
		color: var(--muted-foreground);
	}
	.guide-search :global(input) {
		padding-left: 36px;
	}
	.catalog-controls {
		display: grid;
		gap: 10px;
		padding: 12px 16px;
		border-bottom: 1px solid var(--border);
	}
	.troubleshooting-docs-shell {
		display: grid;
		grid-template-columns: minmax(240px, 300px) minmax(0, 1fr);
		border-top: 1px solid var(--border);
		min-height: 620px;
		height: max(620px, calc(100dvh - 240px));
		grid-template-rows: minmax(0, 1fr);
	}
	.guide-list {
		min-width: 0;
		min-height: 0;
		display: flex;
		flex-direction: column;
		overflow-y: auto;
		overscroll-behavior-y: contain;
		scrollbar-gutter: stable;
		border-right: 1px solid var(--border);
	}
	.rail-controls {
		flex-shrink: 0;
		position: sticky;
		top: 0;
		z-index: 2;
		background: var(--background);
	}
	.rail-heading {
		display: flex;
		justify-content: space-between;
		align-items: center;
		padding: 18px 16px 6px;
	}
	.rail-heading h2 {
		font-size: 14px;
		font-weight: 650;
	}
	.rail-heading span {
		font-size: 12px;
		color: var(--muted-foreground);
	}
	.catalog-row {
		position: relative;
		flex-shrink: 0;
	}
	.catalog-row > button {
		flex-shrink: 0;
		display: grid;
		position: relative;
		gap: 6px;
		width: 100%;
		min-width: 0;
		text-align: left;
		padding: 12px 26px 12px 16px;
		border-left: 3px solid transparent;
		border-top: 1px solid var(--border);
		cursor: pointer;
	}
	.guide-list strong {
		font-size: 13px;
		font-weight: 600;
		line-height: 1.4;
		color: var(--foreground);
		overflow-wrap: anywhere;
	}
	.guide-list .meta-line {
		font-size: 11px;
		color: var(--muted-foreground);
	}
	.catalog-row > button :global(.chevron-icon) {
		position: absolute;
		top: 50%;
		right: 6px;
		transform: translateY(-50%);
		color: var(--muted-foreground);
	}
	.catalog-row button:hover,
	.catalog-row button.chosen {
		background: var(--device-soft);
	}
	.catalog-row button.chosen {
		border-left-color: var(--device-accent);
	}
	.detail-pane {
		min-width: 0;
		min-height: 0;
		overflow-y: auto;
		padding: 24px 28px;
		background: var(--background);
	}
	.banner-empty,
	.banner-error {
		padding: 28px 16px;
		text-align: center;
		font-size: 13px;
		color: var(--muted-foreground);
	}
	.banner-error {
		display: grid;
		justify-items: center;
		gap: 10px;
		color: var(--destructive);
	}
	@media (max-width: 850px) {
		.troubleshooting-docs-shell {
			grid-template-columns: minmax(0, 1fr);
			grid-template-rows: auto auto;
			height: auto;
		}
		.guide-list {
			position: static;
			border-right: 0;
			border-bottom: 1px solid var(--border);
			max-height: 360px;
			overflow-y: auto;
		}
		.detail-pane {
			overflow-y: visible;
		}
	}
</style>
