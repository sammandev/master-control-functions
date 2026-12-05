<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { onDestroy, onMount, tick, untrack } from 'svelte';
	import { SvelteURL } from 'svelte/reactivity';
	import { page as appPage } from '$app/state';
	import { toast } from 'svelte-sonner';
	import {
		ArrowLeft,
		BookOpen,
		ChevronRight,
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
	import ContentOutline from '#lib/components/docs/ContentOutline.svelte';
	import PageHeader from '#lib/components/docs/PageHeader.svelte';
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
	import SidebarResizeHandle from '#lib/components/ui/sidebar-resize-handle.svelte';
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
	let loadingRelated = $state(false);
	const listRequestGuard = createLatestRequestGuard();
	const groupRequestGuard = createLatestRequestGuard();
	const detailRequestGuard = createLatestRequestGuard();
	let contentElement = $state<HTMLElement>();
	let librarySection = $state<HTMLElement>();
	let splitWidth = $state(0);
	let desiredGuides = $state<number>();
	let desiredOutline = $state<number>();
	const guidesMin = 240;
	const outlineMin = 160;
	const outlineVisible = $derived(splitWidth > 1180);
	const sidebarBudget = $derived(splitWidth ? splitWidth - 440 - (outlineVisible ? 16 : 8) : 740);
	const outlineWidth = $derived(
		Math.max(outlineMin, Math.min(360, desiredOutline ?? 220, sidebarBudget - guidesMin))
	);
	const guidesMax = $derived(
		Math.max(guidesMin, Math.min(460, sidebarBudget - (outlineVisible ? outlineWidth : 0)))
	);
	const guidesWidth = $derived(
		Math.min(
			guidesMax,
			Math.max(guidesMin, desiredGuides ?? (splitWidth > 0 && !outlineVisible ? 255 : 290))
		)
	);
	const outlineMax = $derived(Math.max(outlineMin, Math.min(360, sidebarBudget - guidesWidth)));

	let manageOpen = $state(false);
	let dialogOpen = $state(false);
	let dialogMode = $state<TroubleshootingDialogMode>('create');
	let dialogTarget = $state<TroubleshootingGuideDetail | null>(null);
	let testLogOpen = $state(false);

	let deleteTarget = $state<TroubleshootingGuideDetail | null>(null);
	let deleteBusy = $state(false);

	const currentUrl = $derived(appPage.shallow?.url ?? appPage.url);
	const readerId = $derived.by(() => {
		const value = Number(currentUrl.searchParams.get('guide'));
		return Number.isSafeInteger(value) && value > 0 ? value : null;
	});
	const readerGroupKey = $derived(selectedDetail ? troubleshootingGroupKey(selectedDetail) : '');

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
			closeGroup();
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
		const metadataLoaded = await loadMetadataResults();
		if (!metadataLoaded.every(Boolean)) return;
		if (category !== '_all' && !categories.some((item) => item.key === category)) {
			category = '_all';
			page = 1;
		}
		await refreshList();
	}

	async function handleRegistryChanged() {
		await retryMetadata();
	}

	function closeGroup() {
		groupRequestGuard.begin();
		selectedGroup = null;
		groupGuides = [];
		loadingGroup = false;
		groupError = '';
	}

	async function refreshList() {
		const request = listRequestGuard.begin();
		const requestedPage = page;
		const requestedPageSize = pageSize;
		loadingList = true;
		listError = '';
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
				await refreshList();
				return;
			}
			items = res.items;
			total = res.total;
		} catch (err) {
			if (listRequestGuard.isCurrent(request)) {
				listError = err instanceof Error ? err.message : String(err);
			}
		} finally {
			if (listRequestGuard.isCurrent(request)) loadingList = false;
		}
	}

	function selectGroup(group: TroubleshootingGroup) {
		const request = groupRequestGuard.begin();
		selectedGroup = group;
		groupGuides = [];
		loadingGroup = true;
		groupError = '';
		void listTroubleshootingGroupGuides(group)
			.then((result) => {
				if (!groupRequestGuard.isCurrent(request)) return;
				groupGuides = result.items;
			})
			.catch((err) => {
				if (groupRequestGuard.isCurrent(request)) {
					groupError = err instanceof Error ? err.message : String(err);
				}
			})
			.finally(() => {
				if (groupRequestGuard.isCurrent(request)) loadingGroup = false;
			});
	}

	function selectGuide(id: number) {
		const url = new SvelteURL(currentUrl.href);
		if (url.searchParams.get('guide') === String(id)) return;
		url.searchParams.set('guide', String(id));
		url.hash = '';
		void goto(resolve(`/troubleshooting?${url.searchParams}`), { shallow: true });
	}

	async function loadReader(id: number) {
		const request = detailRequestGuard.begin();
		selectedDetail = null;
		relatedGuides = [];
		detailError = '';
		loadingDetail = true;
		loadingRelated = true;
		void listRelatedTroubleshootingGuides(id)
			.then((result) => {
				if (detailRequestGuard.isCurrent(request)) relatedGuides = result.items;
			})
			.catch(() => {
				if (detailRequestGuard.isCurrent(request)) relatedGuides = [];
			})
			.finally(() => {
				if (detailRequestGuard.isCurrent(request)) loadingRelated = false;
			});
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

	$effect(() => {
		const id = readerId;
		if (id === null) {
			detailRequestGuard.begin();
			selectedDetail = null;
			relatedGuides = [];
			loadingDetail = false;
			loadingRelated = false;
			detailError = '';
			return;
		}
		untrack(() => void loadReader(id));
	});
	$effect(() => {
		if (selectedDetail?.id !== readerId || !contentElement) return;
		contentElement.scrollTo({ top: 0, behavior: 'instant' });
		if (window.matchMedia('(max-width: 900px)').matches) {
			contentElement.scrollIntoView({ block: 'start', behavior: 'instant' });
		}
	});

	async function backToGuides(replace = false) {
		const url = new SvelteURL(currentUrl.href);
		url.searchParams.delete('guide');
		url.hash = '';
		await goto(resolve(`/troubleshooting?${url.searchParams}`), { shallow: true, replace });
		await tick();
		librarySection?.focus();
	}

	function openReaderGroup(group: TroubleshootingGroup) {
		selectGroup(group);
		void backToGuides();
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
		closeGroup();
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
			closeGroup();
			await backToGuides(true);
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

	onMount(() => {
		void loadDeviceOptions();
		void loadMetadata();
		void refreshList();
	});
</script>

{#snippet guideActions()}
	<Button size="sm" class="new-guide-button" onclick={openCreate}>
		<Plus size={14} /><span>New Guide</span>
	</Button>
	<Button
		variant="secondary"
		size="sm"
		class="test-log-button"
		onclick={() => (testLogOpen = true)}
	>
		<FileText size={14} /><span>New from test log</span>
	</Button>
	<Button variant="ghost" size="sm" aria-label="Manage Labels" onclick={() => (manageOpen = true)}>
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
{/snippet}

{#snippet filterControls()}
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
				closeGroup();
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
				closeGroup();
				void refreshList();
			}}
		/>
	</label>
{/snippet}

{#snippet metadataBanner()}
	{#if categoryError || projectError}
		<div class="metadata-error banner-error" role="alert">
			<span>
				{[
					categoryError && `Categories: ${categoryError}`,
					projectError && `Stations: ${projectError}`
				]
					.filter(Boolean)
					.join(' · ')}
			</span>
			<Button variant="outline" size="sm" onclick={retryMetadata}>
				<RefreshCw size={14} />Retry metadata
			</Button>
		</div>
	{/if}
{/snippet}

{#snippet listState()}
	{#if loadingList}
		<p class="banner-empty" role="status">Loading troubleshooting guides…</p>
	{:else if listError}
		<div class="banner-error" role="alert">
			<span>{listError}</span>
			<Button variant="outline" size="sm" onclick={() => refreshList()}>
				<RefreshCw size={14} /><span>Retry</span>
			</Button>
		</div>
	{:else if items.length === 0}
		<div class="banner-empty" role="status">
			<p>No troubleshooting guides match the current filters.</p>
			<div class="mt-2 flex justify-center gap-2">
				{#if hasActiveFilters}
					<Button variant="secondary" size="sm" onclick={clearFilters}>Reset filters</Button>
				{/if}
				<Button size="sm" onclick={openCreate}><Plus size={14} /><span>Create Guide</span></Button>
			</div>
		</div>
	{/if}
{/snippet}

{#if readerId === null}
	<section aria-label="Troubleshooting guide library" tabindex="-1" bind:this={librarySection}>
		<PageHeader
			title="Troubleshooting"
			description="Find a guide by symptom, title, or function name."
			actions={guideActions}
		/>
		<div class="guide-library">
			<div class="library-toolbar">
				<label class="sidebar-filter" for="troubleshooting-library-search">
					<span>Search</span>
					<span class="guide-search">
						<Search size={15} aria-hidden="true" />
						<Input
							id="troubleshooting-library-search"
							type="search"
							placeholder="Search symptoms, titles, or functions"
							aria-label="Search troubleshooting guides"
							value={search}
							oninput={(e) => handleSearchInput(e.currentTarget.value)}
						/>
					</span>
				</label>
				{@render filterControls()}
				{#if hasActiveFilters}
					<Button variant="ghost" size="sm" class="library-reset" onclick={clearFilters}>
						Clear filters
					</Button>
				{/if}
			</div>
			{@render metadataBanner()}
			{#if selectedGroup}
				<div class="group-results-head">
					<div>
						<Button variant="ghost" size="sm" onclick={closeGroup}>
							<ArrowLeft size={14} /> Back to groups
						</Button>
						<h2>Guide results</h2>
					</div>
					<span class="library-card-meta">
						{selectedGroup.function_name || 'Unassigned function'} · {selectedGroup.device_name ||
							'Global'} ·
						{categoryLabel(selectedGroup.category, categories)}
					</span>
				</div>
				{#if loadingGroup}
					<p class="banner-empty" role="status">Loading guide results…</p>
				{:else if groupError}
					<div class="banner-error" role="alert">
						<span>{groupError}</span>
						<Button variant="outline" size="sm" onclick={() => selectGroup(selectedGroup!)}>
							Retry
						</Button>
					</div>
				{:else if groupGuides.length === 0}
					<div class="banner-empty" role="status"><p>No guides in this group.</p></div>
				{:else}
					<div class="group-results-list">
						{#each groupGuides as item (item.id)}
							<button type="button" class="group-guide-button" onclick={() => selectGuide(item.id)}>
								<span class="group-guide-title">{item.title}</span>
								{#if item.description}<span class="group-guide-description">
										{item.description}
									</span>{/if}
								<span class="group-guide-steps">
									{item.step_count}
									{item.step_count === 1 ? 'step' : 'steps'}
								</span>
							</button>
						{/each}
					</div>
				{/if}
			{:else if loadingList || listError || items.length === 0}
				{@render listState()}
			{:else}
				<div class="library-results-label">
					<strong>Guide groups</strong><span>{total} {total === 1 ? 'group' : 'groups'}</span>
				</div>
				<div class="library-grid" aria-label="Guide groups">
					{#each items as row (troubleshootingGroupKey(row))}
						<button type="button" class="library-card" onclick={() => selectGroup(row)}>
							<span class="library-card-name">{row.function_name || 'Unassigned function'}</span>
							<span class="library-card-meta">
								<BookOpen size={13} aria-hidden="true" />{row.device_name || 'Global'}
							</span>
							<span class="library-card-meta">{categoryLabel(row.category, categories)}</span>
							<span class="library-card-count">
								{row.guide_count}
								{row.guide_count === 1 ? 'guide' : 'guides'}
								<ChevronRight size={13} aria-hidden="true" />
							</span>
						</button>
					{/each}
				</div>
				<Pagination
					variant="split"
					pageSizeLabel="Guide groups rows per page"
					bind:page
					{total}
					bind:pageSize
					onPageChange={(nextPage) => {
						page = nextPage;
						closeGroup();
						void refreshList();
					}}
					onPageSizeChange={(nextSize) => {
						pageSize = nextSize;
						page = 1;
						closeGroup();
						void refreshList();
					}}
				/>
			{/if}
		</div>
	</section>
{:else}
	<div
		class="troubleshooting-docs-shell"
		class:no-outline={!selectedDetail || selectedDetail.id !== readerId}
		bind:clientWidth={splitWidth}
		style:--guides-width={`${guidesWidth}px`}
		style:--outline-width={`${outlineWidth}px`}
	>
		<aside
			id="troubleshooting-guides-sidebar"
			aria-label="Troubleshooting guides"
			class="docs-sidebar"
		>
			<div class="sidebar-inner">
				<div class="sidebar-heading">
					<div>
						<p class="sidebar-kicker">Troubleshooting</p>
						<h2>Guide catalog</h2>
					</div>
					{#if !loadingList && !listError}<span>{total}</span>{/if}
				</div>
				<div class="sidebar-actions" aria-label="Troubleshooting actions">
					{@render guideActions()}
				</div>
				<div class="sidebar-search-row">
					<div class="guide-search">
						<Search size={15} />
						<Input
							type="search"
							placeholder="Search symptoms, titles, or functions"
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
							{@render filterControls()}
							{#if hasActiveFilters}
								<Button variant="ghost" size="sm" class="clear-filters" onclick={clearFilters}>
									Clear filters
								</Button>
							{/if}
						</div>
					{/if}
				</div>
				{@render metadataBanner()}
				<div class="guide-nav-list">
					{#if loadingList || listError || items.length === 0}
						{@render listState()}
					{:else}
						<p class="sidebar-section-label">Guide groups</p>
						<nav aria-label="Troubleshooting guide groups">
							{#each items as row (troubleshootingGroupKey(row))}
								<button
									type="button"
									class={[
										'guide-nav-item focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none',
										{ chosen: readerGroupKey === troubleshootingGroupKey(row) }
									]}
									aria-pressed={readerGroupKey === troubleshootingGroupKey(row)}
									onclick={() => openReaderGroup(row)}
								>
									<span class="sr-only">Select group </span>
									<span class="guide-nav-main">
										<span class="guide-nav-title">
											{row.function_name || 'Unassigned function'}
										</span>
										{#if row.guide_count > 0}
											<span class="guide-nav-count">
												<span aria-hidden="true">{row.guide_count}</span>
												<span class="sr-only">{row.guide_count === 1 ? 'guide' : 'guides'}</span>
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
								closeGroup();
								void refreshList();
							}}
							onPageSizeChange={(nextSize) => {
								pageSize = nextSize;
								page = 1;
								closeGroup();
								void refreshList();
							}}
						/>
					{/if}
				</div>
			</div>
		</aside>
		<SidebarResizeHandle
			class="hidden min-[901px]:block"
			controls="troubleshooting-guides-sidebar"
			label="Resize Troubleshooting guides sidebar"
			side="left"
			width={guidesWidth}
			min={guidesMin}
			max={guidesMax}
			onResize={(width) => (desiredGuides = width)}
		/>
		<div
			class="docs-content detail-pane guide-document"
			role="region"
			aria-label="Guide reader"
			tabindex="-1"
			bind:this={contentElement}
		>
			<Button variant="ghost" size="sm" class="reader-back" onclick={() => void backToGuides()}>
				<ArrowLeft size={14} /> Back to guides
			</Button>
			<div id="top"></div>
			{#if loadingDetail}
				<p class="banner-empty" role="status">Loading step-by-step guide…</p>
			{:else if detailError}
				<div class="banner-error" role="alert">
					<span>{detailError}</span>
					<Button variant="outline" size="sm" onclick={() => readerId && loadReader(readerId)}>
						<RefreshCw size={14} /><span>Retry</span>
					</Button>
				</div>
			{:else if selectedDetail?.id === readerId}
				<TroubleshootingDetail
					guide={selectedDetail}
					{relatedGuides}
					{loadingRelated}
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
				<p class="banner-empty" role="status">Loading step-by-step guide…</p>
			{/if}
		</div>
		{#if selectedDetail?.id === readerId}
			<SidebarResizeHandle
				class="hidden min-[1181px]:block"
				controls="troubleshooting-guide-outline"
				label="Resize Guide outline sidebar"
				side="right"
				width={outlineWidth}
				min={outlineMin}
				max={outlineMax}
				onResize={(width) => (desiredOutline = width)}
			/>
			<aside id="troubleshooting-guide-outline" aria-label="Guide outline" class="docs-outline">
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
			</aside>
		{/if}
	</div>
{/if}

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
			await refreshList();
			if (selectedGroup) selectGroup(selectedGroup);
			if (readerId === saved.id) await loadReader(saved.id);
			else selectGuide(saved.id);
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
		grid-template-columns: var(--guides-width, 290px) 8px minmax(0, 1fr) 8px var(
				--outline-width,
				220px
			);
		min-height: 620px;
		height: calc(100dvh - var(--app-chrome-height, 102px));
		background: var(--background);
	}
	.docs-sidebar {
		min-width: 0;
		min-height: 0;
		overflow-y: auto;
		overscroll-behavior-y: contain;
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
		grid-template-columns: repeat(6, minmax(0, 1fr));
		gap: 7px 2px;
		padding-bottom: 11px;
		border-bottom: 1px solid var(--border);
	}
	.sidebar-actions :global(.new-guide-button),
	.sidebar-actions :global(.test-log-button) {
		grid-column: 1 / -1;
	}
	.sidebar-actions :global(button:not(.new-guide-button):not(.test-log-button)) {
		grid-column: span 2;
		height: 24px;
		padding-inline: 4px;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.sidebar-actions :global(button) {
		justify-content: center;
	}
	:global(.new-guide-button),
	:global(.test-log-button) {
		height: 30px;
		font-size: 13px;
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
	:global(.sidebar-pagination [role='combobox']) {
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
	.docs-outline {
		min-width: 0;
		overflow-y: auto;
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
	.guide-library {
		display: grid;
		gap: 16px;
		min-width: 0;
	}
	.library-toolbar {
		--library-control-height: 36px;
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 10px;
		align-items: end;
		min-width: 0;
	}
	.library-toolbar .guide-search {
		display: block;
	}
	.library-toolbar .guide-search :global(input),
	.library-toolbar .sidebar-filter :global(button) {
		height: var(--library-control-height);
		background: var(--card);
		font-size: 14px;
	}
	.library-toolbar .guide-search :global(svg) {
		top: 50%;
		translate: 0 -50%;
		pointer-events: none;
	}
	.library-toolbar > .sidebar-filter {
		min-width: 0;
	}
	:global(.library-reset) {
		grid-column: 1 / -1;
		justify-self: start;
	}
	.library-results-label {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 10px;
		margin-top: 4px;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.library-results-label strong {
		color: var(--foreground);
		font-size: 14px;
	}
	.library-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr));
		gap: 12px;
	}
	.library-card {
		display: grid;
		align-content: start;
		gap: 5px;
		min-width: 0;
		min-height: 112px;
		padding: 14px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
		color: var(--foreground);
		text-align: left;
		cursor: pointer;
	}
	.library-card:hover {
		border-color: color-mix(in oklab, var(--primary), var(--border) 55%);
		background: color-mix(in oklab, var(--primary) 4%, var(--card));
	}
	.library-card:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	.library-card-name {
		font-size: 14px;
		font-weight: 680;
		line-height: 1.35;
		overflow-wrap: anywhere;
	}
	.library-card-meta {
		display: flex;
		align-items: center;
		gap: 5px;
		color: var(--muted-foreground);
		font-size: 12px;
		line-height: 1.35;
		overflow-wrap: anywhere;
	}
	.library-card-count {
		display: flex;
		align-items: center;
		gap: 3px;
		margin-top: 5px;
		color: var(--primary);
		font-size: 12px;
		font-weight: 650;
	}
	.group-results-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 10px;
		padding-bottom: 4px;
	}
	.group-results-head h2 {
		margin: 0;
		font-size: 18px;
	}
	.group-results-list {
		display: grid;
		gap: 8px;
	}
	.group-guide-button {
		display: grid;
		gap: 4px;
		width: 100%;
		padding: 12px 14px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
		text-align: left;
		cursor: pointer;
	}
	.group-guide-button:hover {
		background: var(--accent);
	}
	.group-guide-button:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	.group-guide-title {
		color: var(--foreground);
		font-size: 14px;
		font-weight: 650;
	}
	.group-guide-description,
	.group-guide-steps {
		color: var(--muted-foreground);
		font-size: 12px;
	}
	:global(.reader-back) {
		margin-bottom: 12px;
	}
	.troubleshooting-docs-shell.no-outline {
		grid-template-columns: var(--guides-width, 290px) 8px minmax(0, 1fr);
	}
	@media (max-width: 700px) {
		.library-toolbar {
			grid-template-columns: minmax(0, 1fr);
		}
	}

	@media (max-width: 1180px) {
		.troubleshooting-docs-shell {
			grid-template-columns: var(--guides-width, 255px) 8px minmax(0, 1fr);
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
			scroll-margin-top: var(--app-chrome-height, 102px);
		}
	}
</style>
