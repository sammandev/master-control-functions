<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { onDestroy, onMount } from 'svelte';
	import { page as appPage } from '$app/state';
	import { toast } from 'svelte-sonner';
	import {
		Download,
		FileText,
		Plus,
		RefreshCw,
		Search,
		SlidersHorizontal,
		Upload
	} from '@lucide/svelte';
	import { listDevices, type DeviceSummary } from '#lib/devices.ts';
	import { failureToGuideDraft } from '#lib/test-log-draft.ts';
	import type { LogFailure } from '#lib/test-log-parse.ts';
	import { createLatestRequestGuard } from '#lib/request-guard.ts';
	import {
		categoryLabel,
		deleteTroubleshootingGuide,
		getTroubleshootingGuide,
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
	import ContentOutline from '#lib/components/docs/ContentOutline.svelte';
	import { createScrollSpy } from '#lib/docs-scrollspy.ts';
	import type { OutlineItem } from '#lib/docs-navigation.ts';
	import TroubleshootingDetail from '#lib/components/TroubleshootingDetail.svelte';
	import TroubleshootingDialog, {
		type TroubleshootingDialogMode
	} from '#lib/components/TroubleshootingDialog.svelte';
	import TroubleshootingRegistryDialog from '#lib/components/TroubleshootingRegistryDialog.svelte';
	import TroubleshootingBulkImportDialog from '#lib/components/TroubleshootingBulkImportDialog.svelte';
	import TroubleshootingExportDialog from '#lib/components/TroubleshootingExportDialog.svelte';
	import TroubleshootingTestLogDialog from '#lib/components/TroubleshootingTestLogDialog.svelte';
	import AlertDialog from '#lib/components/ui/alert-dialog.svelte';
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
	let filtersOpen = $state(false);

	let items = $state<TroubleshootingGroup[]>([]);
	let total = $state(0);
	let loadingList = $state(true);
	let listError = $state('');
	let bulkImportOpen = $state(false);
	let exportSelection = $state<{ guide?: Pick<TroubleshootingGuideDetail, 'id' | 'title'> }>();

	let selectedId = $state<number | null>(null);
	let selectedGroup = $state<TroubleshootingGroup | null>(null);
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
	let groupGuides = $state<TroubleshootingGuideListItem[]>([]);
	let relatedGuides = $state<TroubleshootingGuideListItem[]>([]);
	const listRequestGuard = createLatestRequestGuard();
	const groupRequestGuard = createLatestRequestGuard();
	const detailRequestGuard = createLatestRequestGuard();

	let manageOpen = $state(false);
	let dialogOpen = $state(false);
	let dialogMode = $state<TroubleshootingDialogMode>('create');
	let dialogTarget = $state<TroubleshootingGuideDetail | null>(null);
	let testLogOpen = $state(false);

	let deleteTarget = $state<TroubleshootingGuideDetail | null>(null);
	let deleteBusy = $state(false);

	let activeOutlineId = $state('');
	const outlineItems = $derived<OutlineItem[]>(
		selectedDetail
			? [
					...(selectedDetail.test_log_normal || selectedDetail.test_log_debug
						? [{ id: 'guide-test-log', label: 'Test log indication' }]
						: []),
					{ id: 'guide-symptom', label: 'Observed symptom' },
					{ id: 'guide-root-cause', label: 'Possible cause' },
					{ id: 'guide-resolution', label: 'Troubleshooting action' },
					{ id: 'guide-final-solution', label: 'Final solution' },
					...(selectedDetail.notes ? [{ id: 'guide-notes', label: 'Notes' }] : []),
					...(relatedGuides.length > 0
						? [{ id: 'guide-alternatives', label: 'Alternative solutions' }]
						: [])
				]
			: []
	);
	$effect(() => {
		const ids = outlineItems.map((item) => item.id);
		activeOutlineId = ids[0] ?? '';
		if (!ids.length) return;
		const spy = createScrollSpy(ids, (id) => {
			activeOutlineId = id;
		});
		spy.start();
		return () => spy.stop();
	});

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
				selectedDetail = null;
				groupGuides = [];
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
		detailError = '';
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
		relatedGuides = groupGuides.filter((item) => item.id !== id);
		const url = new URL(appPage.url.href);
		url.searchParams.set('guide', String(id));
		if (url.href !== window.location.href) {
			void goto(resolve(`/troubleshooting?${url.searchParams}${url.hash}`), {
				replace: true,
				shallow: true
			});
		}
		selectedDetail = null;
		loadingDetail = true;
		detailError = '';
		try {
			const detail = await getTroubleshootingGuide(id);
			if (!detailRequestGuard.isCurrent(request)) return;
			selectedDetail = detail;
		} catch (err) {
			if (detailRequestGuard.isCurrent(request)) {
				detailError = err instanceof Error ? err.message : String(err);
			}
		} finally {
			if (detailRequestGuard.isCurrent(request)) loadingDetail = false;
		}
	}

	function toggleFilters() {
		filtersOpen = !filtersOpen;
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

	// The draft omits server-owned fields (id, timestamps); the dialog only
	// reads the prefilled values in create mode, so the partial object is
	// cast onto the detail type it declares.
	function openCreateFromFailure(failure: LogFailure) {
		testLogOpen = false;
		dialogMode = 'create';
		dialogTarget = failureToGuideDraft(failure) as TroubleshootingGuideDetail;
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

<div class="troubleshooting-docs-shell">
	<aside aria-label="Troubleshooting guides" class="docs-sidebar">
		<div class="sidebar-inner">
			<div class="sidebar-heading">
				<div>
					<p class="sidebar-kicker">Troubleshooting</p>
					<h2>Guide catalog</h2>
				</div>
				{#if !loadingList && !listError}
					<span>{total}</span>
				{/if}
			</div>

			<div class="sidebar-actions" aria-label="Troubleshooting actions">
				<Button size="sm" class="new-guide-button" onclick={openCreate}>
					<Plus size={14} />
					<span>New Guide</span>
				</Button>
				<Button
					variant="secondary"
					size="sm"
					class="test-log-button"
					onclick={() => (testLogOpen = true)}
				>
					<FileText size={14} />
					<span>New from test log</span>
				</Button>
				<div class="sidebar-action-row">
					<Button
						variant="ghost"
						size="sm"
						aria-label="Manage Labels"
						onclick={() => (manageOpen = true)}
					>
						Labels
					</Button>
					<Button variant="ghost" size="sm" onclick={() => (bulkImportOpen = true)}>
						<Upload size={13} /> Import
					</Button>
					<Button
						variant="ghost"
						size="sm"
						aria-label="Export Guides"
						onclick={() => (exportSelection = {})}
					>
						<Download size={13} /> Export
					</Button>
				</div>
			</div>

			<div class="sidebar-search-row">
				<div class="guide-search">
					<Search size={15} />
					<Input
						type="search"
						placeholder="Search guides"
						aria-label="Search troubleshooting guides"
						value={search}
						oninput={(e) => handleSearchInput(e.currentTarget.value)}
					/>
				</div>
				<Button
					variant={hasActiveFilters ? 'secondary' : 'outline'}
					size="sm"
					class="filter-toggle"
					aria-label="Guide filters"
					aria-expanded={filtersOpen}
					title="Guide filters"
					onclick={toggleFilters}
				>
					<SlidersHorizontal size={14} />
				</Button>
				{#if filtersOpen}
					<div class="sidebar-filter-panel">
						<label class="sidebar-filter">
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
						</label>
						<label class="sidebar-filter">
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
						</label>
						{#if hasActiveFilters}
							<Button variant="ghost" size="sm" class="clear-filters" onclick={clearFilters}>
								Clear filters
							</Button>
						{/if}
					</div>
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

			<div class="guide-nav-list">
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
					<p class="sidebar-section-label">Guide groups</p>
					<nav aria-label="Troubleshooting guide groups">
						{#each items as row (troubleshootingGroupKey(row))}
							<button
								type="button"
								class={[
									'guide-nav-item focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none',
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
								<span class="sr-only">Select group </span>
								<span class="guide-nav-main">
									<span class="guide-nav-title">{row.function_name || 'Unassigned function'}</span>
									{#if row.guide_count > 0}
										<span class="guide-nav-count">
											<span aria-hidden="true">{row.guide_count}</span>
											<span class="sr-only">
												{row.guide_count === 1 ? 'guide' : 'guides'}
											</span>
										</span>
									{/if}
								</span>
								<span class="guide-nav-meta">
									{row.device_name || 'Global'} · {categoryLabel(row.category, categories)}
								</span>
							</button>
						{/each}
					</nav>

					<Pagination
						class="sidebar-pagination"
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
			</div>
		</div>
	</aside>

	<div class="docs-content detail-pane guide-document">
		<div id="top"></div>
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
			<TroubleshootingDetail
				guide={selectedDetail}
				{relatedGuides}
				loadingRelated={false}
				{categories}
				onSelectGuide={(id) => selectGuide(id)}
				onAddAlternate={openAddAlternate}
				onEdit={openEdit}
				onExport={({ id, title }) => (exportSelection = { guide: { id, title } })}
				onDelete={(guide) => {
					deleteTarget = guide;
				}}
			/>
		{:else}
			<div class="empty-document">
				<p class="eyebrow">Troubleshooting</p>
				<h1>Select a guide</h1>
				<p>Choose a troubleshooting guide from the catalog or create a new one.</p>
			</div>
		{/if}
	</div>

	<aside aria-label="Guide outline" class="docs-outline">
		{#if selectedDetail}
			<div class="outline-inner">
				<ContentOutline items={outlineItems} activeId={activeOutlineId} />
				{#if relatedGuides.length > 0}
					<div class="outline-related" aria-label="Alternative solution shortcuts">
						<p>Alternative solutions</p>
						{#each relatedGuides.slice(0, 4) as sibling (sibling.id)}
							<button
								type="button"
								class="outline-related-button"
								title={sibling.title}
								onclick={() => selectGuide(sibling.id)}
							>
								<span class="outline-related-title">{sibling.title}</span>
								<span class="outline-related-meta">
									{sibling.step_count}
									{sibling.step_count === 1 ? 'step' : 'steps'}
								</span>
							</button>
						{/each}
						<a class="outline-related-more" href="#guide-alternatives">
							View all {relatedGuides.length}
						</a>
					</div>
				{/if}
			</div>
		{/if}
	</aside>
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

{#if testLogOpen}
	<TroubleshootingTestLogDialog
		onClose={() => (testLogOpen = false)}
		onPick={openCreateFromFailure}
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
		onDevicesChanged={loadDeviceOptions}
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
	:global(.content-canvas:has(.troubleshooting-docs-shell)) {
		padding: 0;
	}
	.troubleshooting-docs-shell {
		display: grid;
		grid-template-columns: 290px minmax(0, 1fr) 220px;
		min-height: 620px;
		height: calc(100dvh - var(--app-chrome-height, 102px));
		background: var(--background);
	}
	.docs-sidebar {
		min-width: 0;
		min-height: 0;
		overflow-y: auto;
		overscroll-behavior-y: contain;
		border-right: 1px solid var(--border);
		background: var(--background);
		scrollbar-gutter: stable;
	}
	.sidebar-inner {
		display: grid;
		align-content: start;
		gap: 12px;
		padding: 16px 14px 20px 18px;
	}
	.sidebar-heading {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		padding-bottom: 8px;
	}
	.sidebar-kicker {
		margin: 0 0 2px;
		color: var(--device-badge-foreground);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
	}
	.sidebar-heading h2 {
		margin: 0;
		font-size: 15px;
		font-weight: 680;
	}
	.sidebar-heading > span {
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.sidebar-actions {
		display: grid;
		gap: 7px;
		padding-bottom: 11px;
		border-bottom: 1px solid var(--border);
	}
	.sidebar-actions :global(button) {
		justify-content: center;
	}
	:global(.new-guide-button),
	:global(.test-log-button) {
		height: 30px;
		font-size: 13px;
	}
	.sidebar-action-row {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		align-items: center;
		gap: 2px;
	}
	.sidebar-action-row :global(button) {
		height: 24px;
		padding-inline: 4px;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.sidebar-search-row {
		position: relative;
		display: grid;
		grid-template-columns: minmax(0, 1fr) 30px;
		align-items: center;
		gap: 6px;
		padding-bottom: 9px;
		border-bottom: 1px solid var(--border);
	}
	.guide-search {
		position: relative;
		min-width: 0;
	}
	:global(.filter-toggle) {
		width: 30px;
		height: 30px;
		padding: 0;
	}
	.sidebar-filter-panel {
		position: absolute;
		z-index: 5;
		top: calc(100% + 5px);
		right: 0;
		left: 0;
		display: grid;
		gap: 8px;
		margin-top: -4px;
		padding: 9px;
		border: 1px solid var(--border);
		border-radius: 7px;
		background: var(--popover, var(--card));
		box-shadow: 0 8px 24px rgb(0 0 0 / 0.14);
	}
	.guide-search :global(svg) {
		position: absolute;
		left: 9px;
		top: 8px;
		color: var(--muted-foreground);
	}
	.guide-search :global(input) {
		height: 30px;
		padding-left: 29px;
		border-color: var(--border);
		background: transparent;
		font-size: 12px;
	}
	.sidebar-filter {
		display: grid;
		gap: 3px;
		color: var(--muted-foreground);
		font-size: 10px;
		font-weight: 650;
		letter-spacing: 0.05em;
		text-transform: uppercase;
	}
	.sidebar-filter :global(button) {
		height: 30px;
		border-color: var(--border);
		background: transparent;
		font-size: 12px;
	}
	:global(.clear-filters) {
		justify-self: start;
		height: 28px;
		padding-inline: 6px;
		font-size: 12px;
	}
	.metadata-error {
		display: grid;
		justify-items: start;
		gap: 8px;
		padding: 10px;
		border-radius: 8px;
		font-size: 12px;
	}
	.guide-nav-list {
		display: grid;
		min-width: 0;
		gap: 5px;
	}
	.sidebar-section-label {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.07em;
		text-transform: uppercase;
	}
	.guide-nav-list nav {
		display: grid;
		gap: 1px;
	}
	.guide-nav-item {
		box-sizing: border-box;
		display: grid;
		gap: 1px;
		min-width: 0;
		padding: 6px 7px 6px 9px;
		border: 0;
		border-radius: 5px;
		background: transparent;
		text-align: left;
		cursor: pointer;
	}
	.guide-nav-item:hover {
		background: var(--secondary);
	}
	.guide-nav-item.chosen {
		background: var(--device-soft);
		box-shadow: inset 2px 0 0 var(--device-accent);
	}
	.guide-nav-main {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 8px;
		min-width: 0;
	}
	.guide-nav-title {
		min-width: 0;
		color: var(--foreground);
		font-size: 13px;
		font-weight: 600;
		line-height: 1.3;
		overflow-wrap: anywhere;
	}
	.guide-nav-item.chosen .guide-nav-title {
		color: var(--device-badge-foreground);
	}
	.guide-nav-meta,
	.guide-nav-count {
		color: var(--muted-foreground);
		font-size: 11px;
		line-height: 1.3;
	}
	.guide-nav-count {
		flex: none;
		color: var(--muted-foreground);
		font-weight: 600;
	}
	.guide-nav-item.chosen .guide-nav-count {
		color: var(--device-badge-foreground);
	}
	.guide-nav-list :global(.sidebar-pagination) {
		min-width: 0;
		margin-top: 5px;
		padding: 6px 0 0;
		border-color: var(--border);
		background: transparent;
		overflow: hidden;
		font-size: 11px;
	}
	:global(.sidebar-pagination > span:first-child > span[aria-hidden='true']) {
		display: none;
	}
	:global(.sidebar-pagination button[aria-required='false']) {
		width: 82px;
		height: 26px;
		padding-inline: 6px;
		font-size: 11px;
	}
	:global(.sidebar-pagination > button) {
		width: 26px;
		height: 26px;
	}
	.docs-content {
		min-width: 0;
		min-height: 0;
		overflow-y: auto;
		padding: 30px 48px 84px;
		scroll-behavior: smooth;
	}
	.empty-document {
		max-width: 760px;
		padding-top: 36px;
		margin-inline: auto;
	}
	.empty-document .eyebrow {
		margin: 0 0 8px;
		color: var(--device-badge-foreground);
		font-size: 12px;
		font-weight: 700;
	}
	.empty-document h1 {
		margin: 0 0 10px;
		font-size: 34px;
		font-weight: 680;
		letter-spacing: -0.03em;
	}
	.empty-document p:not(.eyebrow) {
		margin: 0 0 18px;
		color: var(--muted-foreground);
	}
	.docs-outline {
		min-width: 0;
		overflow-y: auto;
		border-left: 1px solid var(--border);
		padding: 28px 18px;
	}
	.outline-inner {
		position: sticky;
		top: 0;
		display: grid;
		gap: 7px;
		align-content: start;
	}
	.outline-inner p {
		margin: 0 0 6px;
		color: var(--foreground);
		font-size: 12px;
		font-weight: 700;
	}
	.outline-inner a {
		color: var(--muted-foreground);
		font-size: 11px;
		line-height: 1.35;
		text-decoration: none;
	}
	.outline-inner a:hover {
		color: var(--device-badge-foreground);
	}
	.outline-related {
		display: grid;
		gap: 5px;
		margin-top: 14px;
		padding-top: 12px;
		border-top: 1px solid var(--border);
	}
	.outline-related > p {
		margin: 0 0 3px;
		color: var(--foreground);
		font-size: 11px;
		font-weight: 700;
	}
	.outline-related-button {
		display: grid;
		gap: 1px;
		width: 100%;
		min-width: 0;
		padding: 5px 0;
		border: 0;
		border-bottom: 1px solid var(--border);
		background: transparent;
		text-align: left;
		cursor: pointer;
	}
	.outline-related-button:hover .outline-related-title {
		color: var(--device-badge-foreground);
	}
	.outline-related-button:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.outline-related-title {
		overflow: hidden;
		color: var(--foreground);
		font-size: 11px;
		font-weight: 620;
		line-height: 1.3;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.outline-related-meta,
	.outline-related-more {
		color: var(--muted-foreground);
		font-size: 10px;
		line-height: 1.3;
	}
	.outline-related-more {
		margin-top: 3px;
	}
	.banner-empty,
	.banner-error {
		padding: 28px 12px;
		text-align: center;
		font-size: 12px;
		color: var(--muted-foreground);
	}
	.banner-error {
		display: grid;
		justify-items: center;
		gap: 10px;
		color: var(--destructive);
	}
	@media (max-width: 1180px) {
		.troubleshooting-docs-shell {
			grid-template-columns: 255px minmax(0, 1fr);
		}
		.docs-outline {
			display: none;
		}
		.docs-content {
			padding-inline: 34px;
		}
	}
	@media (max-width: 900px) {
		.troubleshooting-docs-shell {
			display: block;
			height: auto;
			min-height: calc(100dvh - var(--app-chrome-height, 58px));
		}
		.docs-sidebar {
			max-height: none;
			border-right: 0;
			border-bottom: 1px solid var(--border);
			overflow: visible;
		}
		.docs-content {
			overflow: visible;
			padding: 24px 18px 64px;
		}
	}
</style>
