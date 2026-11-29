<script lang="ts">
	import { copyText } from '#lib/clipboard.ts';
	import Select from '#lib/components/ui/select.svelte';
	import { onMount } from 'svelte';
	import { SvelteURLSearchParams } from 'svelte/reactivity';
	import { page } from '$app/state';
	import { afterNavigate, beforeNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import {
		CircuitBoard,
		Blocks,
		Layers,
		CircleHelp,
		SearchX,
		Search,
		ChevronRight,
		RefreshCw,
		Copy,
		Check,
		Plus,
		Pencil,
		Trash2
	} from '@lucide/svelte';
	import {
		GLOBAL_DEVICE_SEGMENT,
		devicePath,
		deviceTypeLabel,
		listDevices,
		listDeviceFunctions,
		listDeviceDefinitions,
		type DeviceSummary,
		type DeviceFunctionRow,
		type DeviceDefinitionRow
	} from '#lib/devices.ts';
	import { listTroubleshootingDevices } from '#lib/troubleshooting.ts';
	import {
		deleteExample,
		listExampleMatches,
		listExamples,
		type ExampleRow
	} from '#lib/examples.ts';
	import type { DefinitionKind, DefinitionRow } from '#lib/definitions.ts';
	import Breadcrumb from '#lib/components/ui/breadcrumb.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import DevicePicker from '#lib/components/DevicePicker.svelte';
	import DeviceFunctionDetail from '#lib/components/DeviceFunctionDetail.svelte';
	import DeviceDefinitionDetail from '#lib/components/DeviceDefinitionDetail.svelte';
	import DefinitionDialog from '#lib/components/DefinitionDialog.svelte';
	import FunctionDialog from '#lib/components/FunctionDialog.svelte';
	import ExampleDialog from '#lib/components/ExampleDialog.svelte';
	import AlertDialog from '#lib/components/ui/alert-dialog.svelte';
	import * as Tabs from '#lib/components/ui/tabs/index.ts';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import SortHead from '#lib/components/SortHead.svelte';
	import { nextSort, sortRows, type SortDir, type SortValue } from '#lib/table-sort.ts';
	import {
		Table,
		TableHeader,
		TableBody,
		TableRow,
		TableHead,
		TableCell
	} from '#lib/components/ui/table/index.ts';
	import { toast } from 'svelte-sonner';

	// Device detail (read-only): the functions linked in the device and the
	// definitions scoped to it, with the global definitions its links
	// resolve to shown as a muted second group (exact-scope-then-global,
	// ADR-0009). Examples reuse the examples list API's device filter.
	let device = $derived(page.params.name === GLOBAL_DEVICE_SEGMENT ? '' : (page.params.name ?? ''));
	let isGlobal = $derived(device === '');
	let deviceRevision = 0;
	let summaries = $state<DeviceSummary[]>([]);
	let summaryError = $state('');
	let guideDevices = $state<string[]>([]);
	let guideCatalogError = $state('');
	type CatalogState = 'loading' | 'ready' | 'error';
	let deviceCatalogState = $state<CatalogState>('loading');
	let guideCatalogState = $state<CatalogState>('loading');
	const summary = $derived(summaries.find((item) => item.device_name === device));
	const checkingDevice = $derived(
		!isGlobal &&
			(deviceCatalogState === 'loading' ||
				(deviceCatalogState === 'ready' &&
					summary === undefined &&
					guideCatalogState === 'loading'))
	);
	const unknownDevice = $derived(
		!isGlobal &&
			deviceCatalogState === 'ready' &&
			guideCatalogState === 'ready' &&
			summary === undefined &&
			!guideDevices.includes(device)
	);
	const unverifiedDevice = $derived(
		!isGlobal &&
			deviceCatalogState === 'ready' &&
			summary === undefined &&
			guideCatalogState === 'error'
	);
	onMount(() => {
		void listDevices()
			.then((result) => {
				summaries = result.items;
				deviceCatalogState = 'ready';
			})
			.catch((error) => {
				summaryError = error instanceof Error ? error.message : String(error);
				deviceCatalogState = 'error';
			});
		void listTroubleshootingDevices()
			.then((result) => {
				guideDevices = result.items;
				guideCatalogState = 'ready';
			})
			.catch((error) => {
				guideCatalogError = error instanceof Error ? error.message : String(error);
				guideCatalogState = 'error';
			});
	});

	// The active tab lives in the URL (?tab=) and is fully derived from it,
	// so the URL is the single source of truth: deep links, back/forward,
	// and tab clicks all change the URL and the tab follows. User clicks
	// go through setTab, which records a history entry; missing or unknown
	// values fall back to Functions.
	const DEVICE_TABS = ['functions', 'parameters', 'criteria', 'examples'] as const;
	type DeviceTab = (typeof DEVICE_TABS)[number];

	function parseTab(raw: string | null): DeviceTab {
		return (DEVICE_TABS as readonly string[]).includes(raw ?? '')
			? (raw as DeviceTab)
			: 'functions';
	}

	let tab = $derived(parseTab(page.url.searchParams.get('tab')));

	function setTab(next: string, functionId?: number) {
		const query = new SvelteURLSearchParams(page.url.searchParams.toString());
		if (next !== tab) query.delete('definition');
		query.set('tab', next);
		if (functionId !== undefined) query.set('function', String(functionId));
		void goto(resolve(`/devices/[name]?${query.toString()}`, { name: devicePath(device) }), {
			reset: false
		});
	}

	// ---- functions tab -----------------------------------------------------
	let fnItems = $state<DeviceFunctionRow[]>([]);
	let fnTotal = $state(0);
	let fnScopeTotal = $state(0);
	let fnPage = $state(1);
	let fnPageSize = $state(20);
	let fnLoaded = $state(false);
	let fnLoading = $state(false);
	let fnError = $state('');
	let fnRevision = 0;
	let newFunctionOpen = $state(false);
	let fnSearch = $state('');
	// fnQuery trails the input by 250 ms so typing doesn't fire a request
	// per keystroke; fnTerm drives both the request and the match test.
	let fnQuery = $state('');
	let fnSelected = $state<DeviceFunctionRow | null>(null);
	let fnRequestedId = $state(0);
	let fnSearchTimer: ReturnType<typeof setTimeout> | undefined;
	const fnTerm = $derived(fnQuery.trim().toLowerCase());

	// ---- parameters / criteria tabs ----------------------------------------
	let paramScoped = $state<DeviceDefinitionRow[]>([]);
	let paramGlobal = $state<DeviceDefinitionRow[]>([]);
	let paramTotal = $state(0);
	let paramGlobalTotal = $state(0);
	let paramPage = $state(1);
	let paramPageSize = $state(20);
	let paramLoaded = $state(false);
	let paramLoading = $state(false);
	let paramError = $state('');
	let paramRevision = 0;

	let critScoped = $state<DeviceDefinitionRow[]>([]);
	let critGlobal = $state<DeviceDefinitionRow[]>([]);
	let critTotal = $state(0);
	let critGlobalTotal = $state(0);
	let critPage = $state(1);
	let critPageSize = $state(20);
	let critLoaded = $state(false);
	let critLoading = $state(false);
	let critError = $state('');
	let critRevision = 0;

	// ---- examples tab -------------------------------------------------------
	let exampleItems = $state<ExampleRow[]>([]);
	let exampleTotal = $state(0);
	let examplePage = $state(1);
	let examplePageSize = $state(20);
	let exampleLoaded = $state(false);
	let exampleLoading = $state(false);
	let exampleError = $state('');
	let exampleRevision = 0;
	let copiedExample = $state<number | null>(null);
	let deviceCopyStatus = $state('');
	let exampleDialogOpen = $state(false);
	let exampleEditRow = $state<ExampleRow | null>(null);
	let exampleConfirmRow = $state<ExampleRow | null>(null);
	let deletingExample = $state(false);

	// ---- sorting (ticket 09) ------------------------------------------------
	// The Functions tab sorts server-side (`updated` maps to updated_at);
	// definition tables and Examples still sort the loaded rows through
	// sortRows. The Scoped and Resolved-from-Global tables of a definition
	// tab share sort state. '' keeps the API's default order.
	const FN_SORT_API: Record<string, string> = {
		name: 'name',
		source: 'source',
		interface: 'interface',
		category: 'category',
		updated: 'updated_at'
	};

	const DEF_SORT_KEYS: Record<string, (row: DeviceDefinitionRow) => SortValue> = {
		name: (r) => r.name,
		type: (r) => r.type,
		cardinality: (r) => r.cardinality,
		allowed_values: (r) => r.allowed_values || '',
		default_value: (r) => r.default_value || '',
		value_pattern: (r) => r.value_pattern || ''
	};

	const EX_SORT_KEYS: Record<string, (row: ExampleRow) => SortValue> = {
		function: (r) => `${r.function_source}/${r.function_name}`,
		script: (r) => r.script,
		meaning: (r) => r.meaning || ''
	};

	let fnSortKey = $state('name');
	let fnSortDir = $state<SortDir>('asc');
	let paramSortKey = $state('');
	let paramSortDir = $state<SortDir>('asc');
	let critSortKey = $state('');
	let critSortDir = $state<SortDir>('asc');
	let exSortKey = $state('');
	let exSortDir = $state<SortDir>('asc');
	const exSorting = $derived(exSortKey !== '');

	function applyParamSort(col: string) {
		({ key: paramSortKey, dir: paramSortDir } = nextSort(paramSortKey, paramSortDir, col));
	}

	function applyCritSort(col: string) {
		({ key: critSortKey, dir: critSortDir } = nextSort(critSortKey, critSortDir, col));
	}

	function applyExSort(col: string) {
		const { key, dir } = nextSort(exSortKey, exSortDir, col);
		if ((key !== '') !== exSorting) exampleItems = [];
		exSortKey = key;
		exSortDir = dir;
		examplePage = 1;
	}

	// fnItems holds the current server page; fnSelected is the row the
	// server returned for the ?function bookmark when it belongs to the
	// filtered match set (it may sit outside the visible page).
	const selectedFunction = $derived.by(() => {
		const id = page.url.searchParams.get('function');
		if (fnTerm) return fnItems.find((fn) => fn.id === Number(id)) ?? fnSelected ?? fnItems[0];
		return id === null
			? fnItems[0]
			: (fnItems.find((fn) => fn.id === Number(id)) ?? fnSelected ?? undefined);
	});
	let paramSearch = $state('');
	let critSearch = $state('');
	let exSearch = $state('');
	const paramTerm = $derived(paramSearch.trim());
	const critTerm = $derived(critSearch.trim());
	const exTerm = $derived(exSearch.trim());

	function setExampleSearch(value: string) {
		if (value.trim() !== exTerm) examplePage = 1;
		exSearch = value;
	}

	function setDefinitionSearch(next: 'parameters' | 'criteria', value: string) {
		const term = value.trim();
		const previousTerm = next === 'parameters' ? paramTerm : critTerm;
		if (term !== previousTerm) cancelBookmarkRestore();
		const selected = next === 'parameters' ? selectedParameter : selectedCriterion;
		if (
			!term &&
			previousTerm &&
			selected &&
			page.url.searchParams.get('definition') === String(selected.id)
		) {
			void inspectDefinition(next, selected.id);
			return;
		}
		if (next === 'parameters') {
			if (term !== previousTerm) paramPage = 1;
			paramSearch = value;
		} else {
			if (term !== previousTerm) critPage = 1;
			critSearch = value;
		}
	}
	function viewDefinitions(rows: DeviceDefinitionRow[], key: string, dir: SortDir) {
		return key === '' ? rows : sortRows(rows, DEF_SORT_KEYS[key]!, dir);
	}
	const paramScopedView = $derived(viewDefinitions(paramScoped, paramSortKey, paramSortDir));
	const paramGlobalView = $derived(viewDefinitions(paramGlobal, paramSortKey, paramSortDir));
	const critScopedView = $derived(viewDefinitions(critScoped, critSortKey, critSortDir));
	const critGlobalView = $derived(viewDefinitions(critGlobal, critSortKey, critSortDir));

	function selectedDefinition(
		scoped: DeviceDefinitionRow[],
		global: DeviceDefinitionRow[],
		term: string
	) {
		const id = page.url.searchParams.get('definition');
		return (
			scoped.find((row) => row.id === Number(id)) ??
			global.find((row) => row.id === Number(id)) ??
			(id === null || term ? (scoped[0] ?? global[0]) : undefined)
		);
	}
	const selectedParameter = $derived(selectedDefinition(paramScoped, paramGlobal, paramTerm));
	const selectedCriterion = $derived(selectedDefinition(critScoped, critGlobal, critTerm));

	const sortedExamples = $derived(
		exSorting ? sortRows(exampleItems, EX_SORT_KEYS[exSortKey]!, exSortDir) : exampleItems
	);
	const exampleView = $derived(
		exSorting
			? sortedExamples.slice((examplePage - 1) * examplePageSize, examplePage * examplePageSize)
			: exampleItems
	);

	// ---- definition shortcuts (ticket 05) -----------------------------------
	// The Parameters and Criteria tabs can open the shared dictionary form
	// with the device prefilled and locked, so a definition is born scoped
	// to the device in context without leaving the page.
	let defDialogOpen = $state(false);
	let defTab = $state<'parameters' | 'criteria'>('parameters');

	const DEF_KIND: Record<'parameters' | 'criteria', DefinitionKind> = {
		parameters: 'parameter-definitions',
		criteria: 'criteria-definitions'
	};

	function openDefDialog(next: 'parameters' | 'criteria') {
		defTab = next;
		defDialogOpen = true;
	}

	function selectDefinition(next: 'parameters' | 'criteria', id?: number, replaceState = false) {
		const query = new SvelteURLSearchParams(page.url.searchParams.toString());
		query.set('tab', next);
		if (id === undefined) query.delete('definition');
		else query.set('definition', String(id));
		return goto(resolve(`/devices/[name]?${query.toString()}`, { name: devicePath(device) }), {
			reset: false,
			replace: replaceState
		});
	}
	function selectDefinitionFromRow(event: MouseEvent, next: 'parameters' | 'criteria', id: number) {
		if (event.target instanceof Element && event.target.closest('button, a')) return;
		void selectDefinition(next, id);
	}

	let pendingBookmark: number | null = null;
	let bookmarkRevision = 0;

	function cancelBookmarkRestore() {
		pendingBookmark = null;
		bookmarkRevision++;
	}

	beforeNavigate(cancelBookmarkRestore);
	afterNavigate(({ type, from, to }) => {
		if (type === 'goto' && from?.route.id === to?.route.id) return;
		if (tab !== 'parameters' && tab !== 'criteria') return;
		const id = Number(page.url.searchParams.get('definition'));
		if (!Number.isSafeInteger(id) || id <= 0) return;
		pendingBookmark = id;
		restoreBookmarkIfReady();
	});

	function restoreBookmarkIfReady() {
		const id = pendingBookmark;
		const next = tab;
		if (id === null || (next !== 'parameters' && next !== 'criteria')) return;
		if (!(next === 'parameters' ? paramLoaded : critLoaded)) return;
		pendingBookmark = null;
		if (next === 'parameters' ? paramTerm : critTerm) return;
		void inspectDefinition(next, id, { restoreBookmark: true });
	}

	async function inspectDefinition(
		next: 'parameters' | 'criteria',
		id: number,
		{ refresh = false, restoreBookmark = false } = {}
	) {
		const scope = device;
		const revision = deviceRevision;
		const restoreRevision = bookmarkRevision;
		const filtered = next === 'parameters' ? paramTerm : critTerm;
		if (!restoreBookmark) {
			cancelBookmarkRestore();
			if (next === 'parameters') paramSearch = '';
			else critSearch = '';
			if (tab !== next || page.url.searchParams.get('definition') !== String(id)) {
				await selectDefinition(next, id);
			}
		}
		const loaded =
			next === 'parameters' ? [...paramScoped, ...paramGlobal] : [...critScoped, ...critGlobal];
		if (!refresh && !filtered && loaded.some((row) => row.id === id)) return;
		const size = next === 'parameters' ? paramPageSize : critPageSize;
		const current = () =>
			revision === deviceRevision &&
			(!restoreBookmark || restoreRevision === bookmarkRevision) &&
			scope === device &&
			tab === next &&
			Number(page.url.searchParams.get('definition')) === id &&
			!(next === 'parameters' ? paramTerm : critTerm);
		try {
			for (let requested = 1; ; requested++) {
				const result = await listDeviceDefinitions(next, scope, requested, size);
				if (!current()) return;
				if ([...result.items, ...result.global_items].some((row) => row.id === id)) {
					if (next === 'parameters') {
						paramPage = requested;
						paramLoaded = false;
					} else {
						critPage = requested;
						critLoaded = false;
					}
					return;
				}
				if (!result.items.length || requested * size >= result.total) {
					if (restoreBookmark) return;
					if (refresh) {
						await clearDefinitionSelection(next);
						return;
					}
					throw new Error('This definition is no longer available for this device.');
				}
			}
		} catch (error) {
			if (!current() || restoreBookmark) return;
			const message = error instanceof Error ? error.message : String(error);
			if (next === 'parameters') paramError = message;
			else critError = message;
		}
	}
	async function clearDefinitionSelection(next: 'parameters' | 'criteria') {
		await selectDefinition(next, undefined, true);
		if (next === 'parameters') await loadParameters();
		else await loadCriteria();
	}
	async function refreshDefinitions(next: 'parameters' | 'criteria', row: DefinitionRow | null) {
		const scope = device;
		if (row) {
			await inspectDefinition(next, row.id, { refresh: true });
		} else {
			await clearDefinitionSelection(next);
		}
		if (scope !== device) return;
		try {
			summaries = (await listDevices()).items;
			summaryError = '';
		} catch (error) {
			summaryError = error instanceof Error ? error.message : String(error);
		}
	}
	// Tabs load lazily on first activation and cache afterwards. Switching
	// device clears the per-tab caches and pagination so the active tab
	// reloads for the new device.
	$effect(() => {
		void device;
		deviceRevision++;
		copiedExample = null;
		deviceCopyStatus = '';
		clearTimeout(fnSearchTimer);
		fnItems = [];
		fnTotal = 0;
		fnScopeTotal = 0;
		fnSearch = '';
		fnQuery = '';
		fnSelected = null;
		fnRequestedId = 0;
		fnError = '';
		paramScoped = [];
		paramGlobal = [];
		paramTotal = 0;
		paramGlobalTotal = 0;
		paramError = '';
		critScoped = [];
		critGlobal = [];
		critTotal = 0;
		critGlobalTotal = 0;
		critError = '';
		exampleItems = [];
		exampleTotal = 0;
		exampleError = '';
		fnLoaded = false;
		paramLoaded = false;
		critLoaded = false;
		exampleLoaded = false;
		fnPage = 1;
		paramPage = 1;
		critPage = 1;
		examplePage = 1;
	});
	// List controls invalidate the lazy tab caches.
	$effect(() => {
		void paramPage;
		void paramPageSize;
		void paramTerm;
		paramLoaded = false;
	});
	$effect(() => {
		void critPage;
		void critPageSize;
		void critTerm;
		critLoaded = false;
	});
	$effect(() => {
		if (!exSorting) {
			void examplePage;
			void examplePageSize;
		}
		void exTerm;
		exampleLoaded = false;
	});
	// List controls invalidate the lazy functions cache; the ?function
	// bookmark does too when it points outside the loaded page.
	$effect(() => {
		void fnPage;
		void fnPageSize;
		void fnTerm;
		void fnSortKey;
		void fnSortDir;
		fnLoaded = false;
	});
	$effect(() => {
		const id = Number(page.url.searchParams.get('function'));
		if (id > 0 && id !== fnRequestedId && fnLoaded && !fnItems.some((fn) => fn.id === id))
			fnLoaded = false;
	});
	$effect(() => {
		if (tab === 'functions' && !fnLoaded) loadFunctions();
	});
	$effect(() => {
		if (tab === 'parameters' && !paramLoaded) loadParameters();
	});
	$effect(() => {
		if (tab === 'criteria' && !critLoaded) loadCriteria();
	});
	$effect(() => {
		if (tab === 'examples' && !exampleLoaded) loadExamples();
	});

	async function loadFunctions() {
		const scope = device;
		const revision = deviceRevision;
		const attempt = ++fnRevision;
		const current = () => revision === deviceRevision && attempt === fnRevision;
		fnLoading = true;
		fnError = '';
		const bookmark = Number(page.url.searchParams.get('function'));
		try {
			const result = await listDeviceFunctions(scope, {
				search_all: fnTerm || undefined,
				sort: FN_SORT_API[fnSortKey] ?? 'name',
				order: fnSortDir,
				page: fnPage,
				page_size: fnPageSize,
				selected_id: Number.isSafeInteger(bookmark) && bookmark > 0 ? bookmark : undefined
			});
			if (!current()) return;
			fnItems = result.items;
			fnTotal = result.total;
			if (!fnTerm) fnScopeTotal = result.total;
			fnSelected = result.selected ?? null;
			// Record the raw bookmark, not just the integer selected_id sent:
			// a fractional value still satisfies the reload guard's `id > 0`,
			// so recording 0 would refetch forever.
			fnRequestedId = bookmark > 0 ? bookmark : 0;
			fnLoaded = true;
		} catch (e) {
			if (!current()) return;
			fnItems = [];
			fnTotal = 0;
			fnScopeTotal = 0;
			fnSelected = null;
			fnRequestedId = 0;
			fnError = e instanceof Error ? e.message : String(e);
		} finally {
			if (current()) fnLoading = false;
		}
	}

	function setFunctionSearch(value: string) {
		clearTimeout(fnSearchTimer);
		fnSearchTimer = setTimeout(() => {
			fnPage = 1;
			fnQuery = value;
		}, 250);
	}

	async function refreshFunctions(deletedId?: number) {
		const scope = device;
		exampleRevision++;
		exampleItems = [];
		exampleLoaded = false;
		if (deletedId !== undefined) {
			if (Number(page.url.searchParams.get('function')) === deletedId) {
				const query = new SvelteURLSearchParams(page.url.searchParams.toString());
				query.delete('function');
				await goto(resolve(`/devices/[name]?${query.toString()}`, { name: devicePath(scope) }), {
					reset: false,
					replace: true
				});
			}
		}
		if (deletedId !== undefined) fnScopeTotal = Math.max(0, fnScopeTotal - 1);
		await loadFunctions();
		if (scope !== device) return;
		fnPage = Math.min(fnPage, Math.max(1, Math.ceil(fnTotal / fnPageSize)));
		try {
			summaries = (await listDevices()).items;
		} catch (error) {
			summaryError = error instanceof Error ? error.message : String(error);
		}
	}

	async function loadParameters() {
		const scope = device;
		const revision = deviceRevision;
		const attempt = ++paramRevision;
		const requestedPage = paramPage;
		const requestedSize = paramPageSize;
		const search = paramTerm;
		const current = () =>
			revision === deviceRevision &&
			attempt === paramRevision &&
			requestedPage === paramPage &&
			requestedSize === paramPageSize &&
			search === paramTerm;
		paramLoading = true;
		paramError = '';
		try {
			const res = await listDeviceDefinitions(
				'parameters',
				scope,
				requestedPage,
				requestedSize,
				search
			);
			if (!current()) return;
			const last = Math.max(1, Math.ceil(res.total / requestedSize));
			if (requestedPage > last) {
				paramPage = last;
				return;
			}
			paramScoped = res.items;
			paramGlobal = res.global_items;
			paramTotal = res.total;
			paramGlobalTotal = res.global_total;
			paramLoaded = true;
			restoreBookmarkIfReady();
		} catch (e) {
			if (!current()) return;
			paramScoped = [];
			paramGlobal = [];
			paramTotal = 0;
			paramGlobalTotal = 0;
			paramError = e instanceof Error ? e.message : String(e);
		} finally {
			if (current()) paramLoading = false;
		}
	}

	async function loadCriteria() {
		const scope = device;
		const revision = deviceRevision;
		const attempt = ++critRevision;
		const requestedPage = critPage;
		const requestedSize = critPageSize;
		const search = critTerm;
		const current = () =>
			revision === deviceRevision &&
			attempt === critRevision &&
			requestedPage === critPage &&
			requestedSize === critPageSize &&
			search === critTerm;
		critLoading = true;
		critError = '';
		try {
			const res = await listDeviceDefinitions(
				'criteria',
				scope,
				requestedPage,
				requestedSize,
				search
			);
			if (!current()) return;
			const last = Math.max(1, Math.ceil(res.total / requestedSize));
			if (requestedPage > last) {
				critPage = last;
				return;
			}
			critScoped = res.items;
			critGlobal = res.global_items;
			critTotal = res.total;
			critGlobalTotal = res.global_total;
			critLoaded = true;
			restoreBookmarkIfReady();
		} catch (e) {
			if (!current()) return;
			critScoped = [];
			critGlobal = [];
			critTotal = 0;
			critGlobalTotal = 0;
			critError = e instanceof Error ? e.message : String(e);
		} finally {
			if (current()) critLoading = false;
		}
	}

	async function loadExamples() {
		const scope = device;
		const revision = deviceRevision;
		const attempt = ++exampleRevision;
		const sorted = exSorting;
		const requestedPage = sorted ? undefined : examplePage;
		const requestedSize = sorted ? undefined : examplePageSize;
		const search = exTerm;
		const current = () =>
			revision === deviceRevision &&
			attempt === exampleRevision &&
			search === exTerm &&
			sorted === exSorting &&
			(sorted || (requestedPage === examplePage && requestedSize === examplePageSize));
		exampleLoading = true;
		exampleError = '';
		try {
			const res = sorted
				? await listExampleMatches({ device: scope, search }, current)
				: await listExamples({
						device: scope,
						page: requestedPage,
						page_size: requestedSize,
						search
					});
			if (!current()) return;
			const last = Math.max(1, Math.ceil(res.total / examplePageSize));
			if (examplePage > last) {
				examplePage = last;
				if (!sorted) return;
			}
			exampleItems = res.items;
			exampleTotal = res.total;
			exampleLoaded = true;
		} catch (e) {
			if (!current()) return;
			exampleItems = [];
			exampleTotal = 0;
			exampleError = e instanceof Error ? e.message : String(e);
		} finally {
			if (current()) exampleLoading = false;
		}
	}

	async function copyDeviceExample(example: ExampleRow) {
		const success = await copyText(example.script);
		copiedExample = success ? example.id : null;
		deviceCopyStatus = success ? 'Script copied.' : 'Copy failed. The script text is selectable.';
	}

	function openCreateExample() {
		exampleEditRow = null;
		exampleDialogOpen = true;
	}

	function openEditExample(example: ExampleRow) {
		exampleEditRow = example;
		exampleDialogOpen = true;
	}

	async function refreshExamples() {
		await loadExamples();
		try {
			summaries = (await listDevices()).items;
			summaryError = '';
		} catch (error) {
			summaryError = error instanceof Error ? error.message : String(error);
		}
	}

	async function deleteDeviceExample() {
		if (!exampleConfirmRow || deletingExample) return;
		deletingExample = true;
		try {
			await deleteExample(exampleConfirmRow.id);
			exampleConfirmRow = null;
			toast.success('Example deleted');
			await refreshExamples();
		} catch (error) {
			exampleError = error instanceof Error ? error.message : String(error);
		} finally {
			deletingExample = false;
		}
	}

	function label(deviceName: string): string {
		return deviceName === '' ? '(Global)' : deviceName;
	}
</script>

<svelte:head>
	<title
		>{unknownDevice ? 'Device not found' : device || 'Global'} | Devices | MasterControl Functions Database</title
	>
</svelte:head>

{#snippet defToolbar(
	next: 'parameters' | 'criteria',
	total: number,
	globalTotal: number,
	term: string,
	setTerm: (value: string) => void
)}
	{@const noun = next === 'parameters' ? 'parameter' : 'criteria'}
	<div class="section-toolbar">
		<div class="section-title">
			<h2>{next === 'parameters' ? 'Parameter definitions' : 'Criteria definitions'}</h2>
			<p>
				{total}
				{noun} definition{total === 1 ? '' : 's'} scoped to {label(device)}, plus {globalTotal} resolved
				from Global.
			</p>
		</div>
		<div class="section-actions">
			<div class="section-search">
				<Search size={16} /><Input
					value={term}
					oninput={(event) => setTerm(event.currentTarget.value)}
					aria-label={`Search ${noun} definitions`}
					placeholder="Search name, type or value"
				/>
			</div>
			<Button onclick={() => openDefDialog(next)}>
				<Plus data-icon="inline-start" /> Add {noun} definition
			</Button>
		</div>
	</div>
{/snippet}

<div class="device-workspace">
	<Breadcrumb items={[{ label: 'Devices', href: resolve('devices') }, { label: label(device) }]} />

	{#if checkingDevice}
		<section class="device-missing" role="status" aria-live="polite">
			<div class="missing-symbol"><SearchX size={30} /></div>
			<p class="missing-kicker">Devices</p>
			<h1>Checking device…</h1>
		</section>
	{:else if unknownDevice}
		<section class="device-missing" aria-labelledby="missing-device-title">
			<div class="missing-symbol"><SearchX size={30} /></div>
			<p class="missing-kicker">Device not found</p>
			<h1 id="missing-device-title">No Device named <span>{device}</span></h1>
			<p class="missing-copy">
				This name is not registered, and no Function, definition, Example, or Troubleshooting guide
				uses it. Check the spelling or choose an existing Device.
			</p>
			<a class="missing-action" href={resolve('devices')}>
				Browse devices <ChevronRight size={16} />
			</a>
		</section>
	{:else}
		<header class="device-heading">
			<div class="device-identity">
				<div
					class="device-symbol"
					role="img"
					aria-label={`${summary ? deviceTypeLabel(summary) : 'Unassigned'} type`}
				>
					{#if summary?.source === 'BUILT-IN'}<CircuitBoard size={28} />
					{:else if summary?.source === 'DLL'}<Blocks size={28} />
					{:else if (summary?.sources?.length ?? 0) > 1}<Layers size={28} />
					{:else if summary?.sources?.[0] === 'BUILT-IN'}<CircuitBoard size={28} />
					{:else if summary?.sources?.[0] === 'DLL'}<Blocks size={28} />
					{:else}<CircleHelp size={28} />{/if}
				</div>
				<div>
					<span class="device-label">
						{isGlobal ? 'Global definitions' : summary ? deviceTypeLabel(summary) : 'Device'}
					</span>
					<DevicePicker
						heading
						{device}
						blankLabel="Global definitions"
						label="Device"
						summaries={summaries.length ? summaries : undefined}
						onValueChange={(nextDevice) => {
							void goto(resolve('/devices/[name]', { name: devicePath(nextDevice) }), {
								reset: false
							});
						}}
					/>
				</div>
			</div>
			{#if tab === 'functions'}
				<a class="all-device-link" href={resolve('functions')}>
					All-Device discovery <ChevronRight size={16} />
				</a>
			{/if}
		</header>
		{#if summaryError}<p class="banner-error" role="alert">
				Device switcher unavailable: {summaryError}
			</p>{/if}
		{#if unverifiedDevice}<p class="banner-error" role="alert">
				Could not verify whether {device} is used by a Troubleshooting guide, so this page may be incomplete.
				{guideCatalogError}
			</p>{/if}

		<Tabs.Root value={tab} onValueChange={setTab}>
			<Tabs.List class="device-sections" aria-label="Device sections">
				{#each DEVICE_TABS as section (section)}
					<Tabs.Trigger class="device-section" value={section}>
						<span>{section[0].toUpperCase() + section.slice(1)}</span>
						{#if summary}<span class="section-count" aria-hidden="true">
								{summary[section]}
							</span>{/if}
					</Tabs.Trigger>
				{/each}
			</Tabs.List>

			<Tabs.Content value="functions">
				{#if fnError}
					<div class="banner-error" role="alert">
						{fnError}<Button size="sm" variant="outline" onclick={loadFunctions}>
							<RefreshCw size={16} /> Retry functions
						</Button>
					</div>
				{/if}
				<div class="function-browser">
					<aside class="function-list" aria-label="Device functions">
						<div class="rail-controls">
							<div class="rail-heading">
								<div class="rail-title">
									<h2>Functions</h2>
									<span>{fnScopeTotal}</span>
								</div>
								<Button
									variant="outline"
									size="sm"
									aria-label="New function"
									title="New function"
									onclick={() => (newFunctionOpen = true)}
								>
									<Plus data-icon="inline-start" /> Add
								</Button>
							</div>
							<div class="function-search">
								<Search size={16} /><Input
									bind:value={fnSearch}
									aria-label="Search device functions"
									placeholder="Search functions"
									oninput={(event) => setFunctionSearch(event.currentTarget.value)}
								/>
							</div>
							<div class="function-sort">
								<Select
									ariaLabel="Sort functions"
									bind:value={fnSortKey}
									options={[
										{ value: 'name', label: 'Name' },
										{ value: 'source', label: 'Source' },
										{ value: 'interface', label: 'Device / Interface' },
										{ value: 'category', label: 'Category' },
										{ value: 'updated', label: 'Updated' }
									]}
								/>
								<Select
									ariaLabel="Function sort order"
									bind:value={fnSortDir}
									options={[
										{ value: 'asc', label: 'Ascending' },
										{ value: 'desc', label: 'Descending' }
									]}
								/>
							</div>
						</div>
						{#each fnItems as fn (fn.id)}<button
								class="function-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
								class:chosen={selectedFunction?.id === fn.id}
								aria-label={`Select ${fn.name}`}
								aria-pressed={selectedFunction?.id === fn.id}
								onclick={() => setTab('functions', fn.id)}
							>
								<strong>{fn.name}</strong><span>{fn.source} / {fn.interface}</span><small
									title={fn.description || fn.category || 'Uncategorized'}
								>
									{fn.description || fn.category || 'Uncategorized'}
								</small><ChevronRight size={16} />
							</button>{:else}<p class="banner-empty" role="status">
								{fnLoading
									? 'Loading functions...'
									: fnTerm
										? 'No matching functions.'
										: 'No linked functions.'}
							</p>{/each}
						{#if fnTotal > 10}<Pagination
								variant="rail"
								bind:page={fnPage}
								total={fnTotal}
								bind:pageSize={fnPageSize}
							/>{/if}
					</aside>
					<div class="detail-pane">
						{#if selectedFunction}{#key `${device}/${selectedFunction.id}`}<DeviceFunctionDetail
									fn={selectedFunction}
									{device}
									onChanged={refreshFunctions}
									onInspectDefinition={inspectDefinition}
								/>{/key}{:else if !fnLoading && !fnTerm && fnTotal > 0}<p
								class="banner-empty"
								role="status"
							>
								This function is not linked to this device. Select a function from the list.
							</p>{/if}
					</div>
				</div>
			</Tabs.Content>

			<Tabs.Content value="parameters">
				<div class="definition-browser">
					<div class="definition-tables">
						{#if paramError}
							<div class="px-4">
								<div class="banner-error" role="alert">
									{paramError}<Button size="sm" variant="outline" onclick={loadParameters}>
										<RefreshCw size={16} /> Retry parameters
									</Button>
								</div>
							</div>
						{/if}
						{@render defToolbar('parameters', paramTotal, paramGlobalTotal, paramSearch, (value) =>
							setDefinitionSearch('parameters', value)
						)}
						<h3 class="group-heading">
							Scoped <span class="group-count">{paramScopedView.length}</span>
						</h3>
						<Table class="border-0">
							<TableHeader>
								<TableRow>
									<SortHead
										label="Name"
										col="name"
										active={paramSortKey}
										dir={paramSortDir}
										onclick={() => applyParamSort('name')}
									/>
									<SortHead
										label="Type"
										col="type"
										active={paramSortKey}
										dir={paramSortDir}
										onclick={() => applyParamSort('type')}
									/>
									<SortHead
										label="Cardinality"
										col="cardinality"
										active={paramSortKey}
										dir={paramSortDir}
										onclick={() => applyParamSort('cardinality')}
									/>
									<SortHead
										label="Allowed values"
										col="allowed_values"
										active={paramSortKey}
										dir={paramSortDir}
										onclick={() => applyParamSort('allowed_values')}
									/>
									<SortHead
										label="Default"
										col="default_value"
										active={paramSortKey}
										dir={paramSortDir}
										onclick={() => applyParamSort('default_value')}
									/>
									<SortHead
										label="Pattern"
										col="value_pattern"
										active={paramSortKey}
										dir={paramSortDir}
										onclick={() => applyParamSort('value_pattern')}
									/>
								</TableRow>
							</TableHeader>
							<TableBody>
								{#each paramScopedView as d (d.id)}
									<TableRow
										class="cursor-pointer"
										data-selected={selectedParameter?.id === d.id}
										onclick={(event) => selectDefinitionFromRow(event, 'parameters', d.id)}
									>
										<TableCell class="font-medium">
											<button
												class="definition-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
												aria-label={`Inspect ${d.name} (${d.device_name || 'Global'})`}
												onclick={() => {
													void selectDefinition('parameters', d.id);
												}}
											>
												{d.name}
											</button>
										</TableCell>
										<TableCell><Badge>{d.type}</Badge></TableCell>
										<TableCell>{d.cardinality}</TableCell>
										<TableCell class="font-mono text-xs">{d.allowed_values}</TableCell>
										<TableCell class="font-mono text-xs">{d.default_value}</TableCell>
										<TableCell class="font-mono text-xs">{d.value_pattern}</TableCell>
									</TableRow>
								{:else}
									<TableRow>
										<TableCell colspan={6} class="banner-empty text-center" aria-live="polite">
											{paramLoading
												? 'Loading…'
												: paramTerm
													? 'No scoped definitions match your search.'
													: 'No definitions scoped to this device.'}
										</TableCell>
									</TableRow>
								{/each}
							</TableBody>
						</Table>
						{#if paramGlobalView.length > 0}
							<h3 class="group-heading global">
								Resolved from Global <span class="group-count">{paramGlobalView.length}</span>
							</h3>
							<Table class="text-muted-foreground border-0">
								<TableHeader>
									<TableRow>
										<SortHead
											label="Name"
											col="name"
											active={paramSortKey}
											dir={paramSortDir}
											onclick={() => applyParamSort('name')}
										/>
										<SortHead
											label="Type"
											col="type"
											active={paramSortKey}
											dir={paramSortDir}
											onclick={() => applyParamSort('type')}
										/>
										<SortHead
											label="Cardinality"
											col="cardinality"
											active={paramSortKey}
											dir={paramSortDir}
											onclick={() => applyParamSort('cardinality')}
										/>
										<SortHead
											label="Allowed values"
											col="allowed_values"
											active={paramSortKey}
											dir={paramSortDir}
											onclick={() => applyParamSort('allowed_values')}
										/>
										<SortHead
											label="Default"
											col="default_value"
											active={paramSortKey}
											dir={paramSortDir}
											onclick={() => applyParamSort('default_value')}
										/>
										<SortHead
											label="Pattern"
											col="value_pattern"
											active={paramSortKey}
											dir={paramSortDir}
											onclick={() => applyParamSort('value_pattern')}
										/>
									</TableRow>
								</TableHeader>
								<TableBody>
									{#each paramGlobalView as d (d.id)}
										<TableRow
											class="cursor-pointer"
											data-selected={selectedParameter?.id === d.id}
											onclick={(event) => selectDefinitionFromRow(event, 'parameters', d.id)}
										>
											<TableCell class="font-medium">
												<button
													class="definition-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
													aria-label={`Inspect ${d.name} (${d.device_name || 'Global'})`}
													onclick={() => {
														void selectDefinition('parameters', d.id);
													}}
												>
													{d.name}
												</button>
											</TableCell>
											<TableCell><Badge>{d.type}</Badge></TableCell>
											<TableCell>{d.cardinality}</TableCell>
											<TableCell class="font-mono text-xs">{d.allowed_values}</TableCell>
											<TableCell class="font-mono text-xs">{d.default_value}</TableCell>
											<TableCell class="font-mono text-xs">{d.value_pattern}</TableCell>
										</TableRow>
									{/each}
								</TableBody>
							</Table>
						{/if}
						<Pagination
							class="device-pagination"
							bind:page={paramPage}
							total={paramTotal}
							bind:pageSize={paramPageSize}
							onPageChange={cancelBookmarkRestore}
							onPageSizeChange={cancelBookmarkRestore}
						/>
					</div>
					<div class="definition-pane">
						{#if selectedParameter && !paramLoading && !paramError}{#key `${device}/parameters/${selectedParameter.id}`}<DeviceDefinitionDetail
									definition={selectedParameter}
									kind="parameter-definitions"
									{device}
									onChanged={(row) => refreshDefinitions('parameters', row)}
								/>{/key}
						{:else if !paramLoading}<p class="banner-empty" role="status">
								Select a parameter definition.
							</p>{/if}
					</div>
				</div>
			</Tabs.Content>

			<Tabs.Content value="criteria">
				<div class="definition-browser">
					<div class="definition-tables">
						{#if critError}
							<div class="px-4">
								<div class="banner-error" role="alert">
									{critError}<Button size="sm" variant="outline" onclick={loadCriteria}>
										<RefreshCw size={16} /> Retry criteria
									</Button>
								</div>
							</div>
						{/if}
						{@render defToolbar('criteria', critTotal, critGlobalTotal, critSearch, (value) =>
							setDefinitionSearch('criteria', value)
						)}
						<h3 class="group-heading">
							Scoped <span class="group-count">{critScopedView.length}</span>
						</h3>
						<Table class="border-0">
							<TableHeader>
								<TableRow>
									<SortHead
										label="Name"
										col="name"
										active={critSortKey}
										dir={critSortDir}
										onclick={() => applyCritSort('name')}
									/>
									<SortHead
										label="Type"
										col="type"
										active={critSortKey}
										dir={critSortDir}
										onclick={() => applyCritSort('type')}
									/>
									<SortHead
										label="Cardinality"
										col="cardinality"
										active={critSortKey}
										dir={critSortDir}
										onclick={() => applyCritSort('cardinality')}
									/>
									<SortHead
										label="Allowed values"
										col="allowed_values"
										active={critSortKey}
										dir={critSortDir}
										onclick={() => applyCritSort('allowed_values')}
									/>
									<SortHead
										label="Default"
										col="default_value"
										active={critSortKey}
										dir={critSortDir}
										onclick={() => applyCritSort('default_value')}
									/>
									<SortHead
										label="Pattern"
										col="value_pattern"
										active={critSortKey}
										dir={critSortDir}
										onclick={() => applyCritSort('value_pattern')}
									/>
								</TableRow>
							</TableHeader>
							<TableBody>
								{#each critScopedView as d (d.id)}
									<TableRow
										class="cursor-pointer"
										data-selected={selectedCriterion?.id === d.id}
										onclick={(event) => selectDefinitionFromRow(event, 'criteria', d.id)}
									>
										<TableCell class="font-medium">
											<button
												class="definition-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
												aria-label={`Inspect ${d.name} (${d.device_name || 'Global'})`}
												onclick={() => {
													void selectDefinition('criteria', d.id);
												}}
											>
												{d.name}
											</button>
										</TableCell>
										<TableCell><Badge>{d.type}</Badge></TableCell>
										<TableCell>{d.cardinality}</TableCell>
										<TableCell class="font-mono text-xs">{d.allowed_values}</TableCell>
										<TableCell class="font-mono text-xs">{d.default_value}</TableCell>
										<TableCell class="font-mono text-xs">{d.value_pattern}</TableCell>
									</TableRow>
								{:else}
									<TableRow>
										<TableCell colspan={6} class="banner-empty text-center" aria-live="polite">
											{critLoading
												? 'Loading…'
												: critTerm
													? 'No scoped definitions match your search.'
													: 'No definitions scoped to this device.'}
										</TableCell>
									</TableRow>
								{/each}
							</TableBody>
						</Table>
						{#if critGlobalView.length > 0}
							<h3 class="group-heading global">
								Resolved from Global <span class="group-count">{critGlobalView.length}</span>
							</h3>
							<Table class="text-muted-foreground border-0">
								<TableHeader>
									<TableRow>
										<SortHead
											label="Name"
											col="name"
											active={critSortKey}
											dir={critSortDir}
											onclick={() => applyCritSort('name')}
										/>
										<SortHead
											label="Type"
											col="type"
											active={critSortKey}
											dir={critSortDir}
											onclick={() => applyCritSort('type')}
										/>
										<SortHead
											label="Cardinality"
											col="cardinality"
											active={critSortKey}
											dir={critSortDir}
											onclick={() => applyCritSort('cardinality')}
										/>
										<SortHead
											label="Allowed values"
											col="allowed_values"
											active={critSortKey}
											dir={critSortDir}
											onclick={() => applyCritSort('allowed_values')}
										/>
										<SortHead
											label="Default"
											col="default_value"
											active={critSortKey}
											dir={critSortDir}
											onclick={() => applyCritSort('default_value')}
										/>
										<SortHead
											label="Pattern"
											col="value_pattern"
											active={critSortKey}
											dir={critSortDir}
											onclick={() => applyCritSort('value_pattern')}
										/>
									</TableRow>
								</TableHeader>
								<TableBody>
									{#each critGlobalView as d (d.id)}
										<TableRow
											class="cursor-pointer"
											data-selected={selectedCriterion?.id === d.id}
											onclick={(event) => selectDefinitionFromRow(event, 'criteria', d.id)}
										>
											<TableCell class="font-medium">
												<button
													class="definition-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
													aria-label={`Inspect ${d.name} (${d.device_name || 'Global'})`}
													onclick={() => {
														void selectDefinition('criteria', d.id);
													}}
												>
													{d.name}
												</button>
											</TableCell>
											<TableCell><Badge>{d.type}</Badge></TableCell>
											<TableCell>{d.cardinality}</TableCell>
											<TableCell class="font-mono text-xs">{d.allowed_values}</TableCell>
											<TableCell class="font-mono text-xs">{d.default_value}</TableCell>
											<TableCell class="font-mono text-xs">{d.value_pattern}</TableCell>
										</TableRow>
									{/each}
								</TableBody>
							</Table>
						{/if}
						<Pagination
							class="device-pagination"
							bind:page={critPage}
							total={critTotal}
							bind:pageSize={critPageSize}
							onPageChange={cancelBookmarkRestore}
							onPageSizeChange={cancelBookmarkRestore}
						/>
					</div>
					<div class="definition-pane">
						{#if selectedCriterion && !critLoading && !critError}{#key `${device}/criteria/${selectedCriterion.id}`}<DeviceDefinitionDetail
									definition={selectedCriterion}
									kind="criteria-definitions"
									{device}
									onChanged={(row) => refreshDefinitions('criteria', row)}
								/>{/key}
						{:else if !critLoading}<p class="banner-empty" role="status">
								Select a criteria definition.
							</p>{/if}
					</div>
				</div>
			</Tabs.Content>

			<Tabs.Content value="examples">
				<div class="examples-panel">
					{#if exampleError}
						<div class="px-4">
							<div class="banner-error" role="alert">
								{exampleError}<Button
									variant="outline"
									size="sm"
									disabled={exampleLoading}
									onclick={() => void loadExamples()}
								>
									<RefreshCw size={16} /> Retry examples
								</Button>
							</div>
						</div>
					{/if}
					<div class="section-toolbar">
						<div class="section-title">
							<h2>Device examples</h2>
							<p>{exampleTotal} example{exampleTotal === 1 ? '' : 's'} carrying this device.</p>
						</div>
						<div class="section-actions">
							<div class="section-search">
								<Search size={16} /><Input
									value={exSearch}
									oninput={(event) => setExampleSearch(event.currentTarget.value)}
									aria-label="Search device examples"
									placeholder="Search function, script or meaning"
								/>
							</div>
							<Button onclick={openCreateExample}>
								<Plus data-icon="inline-start" /> New example
							</Button>
						</div>
					</div>
					<div class="examples-table-scroll">
						<Table class="min-w-[560px] table-fixed border-0">
							<colgroup>
								<col style="width: 20%" />
								<col />
								<col />
								<col style="width: 96px" />
							</colgroup>
							<TableHeader>
								<TableRow>
									<SortHead
										label="Function"
										col="function"
										active={exSortKey}
										dir={exSortDir}
										onclick={() => applyExSort('function')}
									/>
									<SortHead
										label="Script"
										col="script"
										active={exSortKey}
										dir={exSortDir}
										onclick={() => applyExSort('script')}
									/>
									<SortHead
										label="Meaning"
										col="meaning"
										active={exSortKey}
										dir={exSortDir}
										onclick={() => applyExSort('meaning')}
									/>
									<TableHead class="text-right">Actions</TableHead>
								</TableRow>
							</TableHeader>
							<TableBody>
								{#each exampleView as ex (ex.id)}
									<TableRow>
										<TableCell class="whitespace-nowrap">
											<Badge>{ex.function_source}</Badge>
											{ex.function_name}
										</TableCell>
										<TableCell>
											<pre class="device-script"><code>{ex.script}</code></pre>
											<Button
												variant="ghost"
												size="icon"
												aria-label={`Copy device example ${ex.id}`}
												title="Copy script"
												onclick={() => copyDeviceExample(ex)}
											>
												{#if copiedExample === ex.id}
													<Check size={16} />
												{:else}
													<Copy size={16} />
												{/if}
											</Button>
										</TableCell>
										<TableCell class="text-sm">{ex.meaning}</TableCell>
										<TableCell class="text-right whitespace-nowrap">
											<Button
												size="icon"
												variant="ghost"
												aria-label={`Edit example ${ex.id}`}
												title="Edit example"
												onclick={() => openEditExample(ex)}
											>
												<Pencil size={16} />
											</Button>
											<Button
												size="icon"
												variant="ghost"
												aria-label={`Delete example ${ex.id}`}
												title="Delete example"
												disabled={deletingExample}
												onclick={() => (exampleConfirmRow = ex)}
											>
												<Trash2 size={16} />
											</Button>
										</TableCell>
									</TableRow>
								{:else}
									<TableRow>
										<TableCell colspan={4} class="banner-empty text-center" aria-live="polite">
											{exampleLoading
												? 'Loading…'
												: exTerm
													? 'No examples match your search.'
													: 'No examples carry this device.'}
										</TableCell>
									</TableRow>
								{/each}
							</TableBody>
						</Table>
					</div>
					<Pagination
						class="device-pagination"
						bind:page={examplePage}
						total={exampleTotal}
						bind:pageSize={examplePageSize}
					/>
				</div>
				<p role="status" class="text-muted-foreground text-sm">{deviceCopyStatus}</p>
			</Tabs.Content>
		</Tabs.Root>
	{/if}
</div>

<ExampleDialog
	bind:open={exampleDialogOpen}
	editRow={exampleEditRow}
	prefillDevice={device}
	lockDevice={exampleEditRow?.device_name === ''}
	onsaved={refreshExamples}
/>

<AlertDialog
	open={exampleConfirmRow !== null}
	onOpenChange={(open) => {
		if (!open) exampleConfirmRow = null;
	}}
	title="Delete example"
	description={exampleConfirmRow
		? `Delete this example of ${exampleConfirmRow.function_name}? This cannot be undone.`
		: ''}
	confirmLabel="Delete"
	onConfirm={deleteDeviceExample}
/>

{#if newFunctionOpen}<FunctionDialog
		mode="create"
		defaults={{ interface: device }}
		onClose={() => (newFunctionOpen = false)}
		onSaved={async (row) => {
			if (row) await goto(resolve('/functions/[id]', { id: String(row.id) }));
		}}
	/>{/if}

<DefinitionDialog
	bind:open={defDialogOpen}
	kind={DEF_KIND[defTab]}
	title={defTab === 'parameters' ? 'Parameter Definitions' : 'Criteria Definitions'}
	prefillDevice={device}
	lockDevice
	onsaved={(row) => refreshDefinitions(defTab, row)}
/>

<style>
	.definition-browser {
		display: grid;
		grid-template-columns: minmax(0, 3fr) minmax(280px, 2fr);
		grid-template-rows: minmax(0, 1fr);
		height: max(600px, calc(100dvh - 240px));
		margin-top: 20px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--card);
		overflow: clip;
	}
	.section-toolbar {
		flex-shrink: 0;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 12px 20px;
		padding: 16px;
		border-bottom: 1px solid var(--border);
		background: var(--card);
	}
	.examples-panel {
		display: flex;
		flex-direction: column;
		height: max(600px, calc(100dvh - 240px));
		margin-top: 20px;
		border: 1px solid var(--border);
		border-radius: 6px;
		background: var(--card);
		overflow: clip;
	}
	.section-title {
		min-width: 0;
		flex: 1 1 240px;
	}
	.examples-table-scroll {
		flex: 1;
		min-height: 0;
		max-width: 100%;
		overflow: auto;
		overscroll-behavior: contain;
	}
	.device-workspace :global(.device-pagination) {
		position: sticky;
		bottom: 0;
		z-index: 2;
		flex-shrink: 0;
		margin-top: auto;
		border-top: 1px solid var(--border);
		padding: 10px 16px;
		background: var(--card);
	}
	.definition-tables > :global(table),
	.group-heading {
		flex-shrink: 0;
	}
	.definition-tables :global(tr[data-selected='true']) {
		background: var(--device-soft);
		box-shadow: inset 3px 0 var(--device-accent);
	}
	.section-title h2 {
		font-size: 14px;
		font-weight: 650;
	}
	.section-title p {
		margin-top: 2px;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.section-actions {
		display: flex;
		flex-wrap: nowrap;
		align-items: center;
		gap: 8px;
		flex: 0 1 520px;
		max-width: 100%;
		margin-left: auto;
	}
	.section-actions :global(button) {
		flex-shrink: 0;
	}
	.section-search {
		position: relative;
		flex: 1 1 280px;
		min-width: 160px;
	}
	.section-search > :global(svg) {
		position: absolute;
		top: 8px;
		left: 10px;
		color: var(--muted-foreground);
		pointer-events: none;
	}
	.section-search :global(input) {
		padding-left: 32px;
	}
	.group-heading {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 14px 16px 6px;
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 650;
		letter-spacing: 0.04em;
		text-transform: uppercase;
	}
	.group-heading.global {
		margin-top: 8px;
		border-top: 1px solid var(--border);
	}
	.group-count {
		min-width: 20px;
		padding: 1px 6px;
		border: 1px solid var(--border);
		border-radius: 999px;
		font-size: 10px;
		text-align: center;
		letter-spacing: 0;
	}
	.definition-tables,
	.definition-pane {
		min-width: 0;
	}
	.definition-tables {
		display: flex;
		flex-direction: column;
		min-height: 0;
		overflow-y: auto;
		overscroll-behavior-y: contain;
		scrollbar-gutter: stable;
		overflow-x: auto;
	}
	.definition-pane {
		min-height: 0;
		overflow-y: auto;
		border-left: 1px solid var(--border);
	}
	.definition-choice {
		color: var(--primary);
		font-family: var(--mono);
		text-align: left;
		text-decoration: underline;
		cursor: pointer;
	}
	.definition-choice:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	@media (max-width: 1100px) {
		.definition-browser {
			grid-template-columns: minmax(0, 1fr);
			grid-template-rows: auto auto;
			height: auto;
		}
		.definition-tables {
			position: static;
			max-height: 360px;
		}
		.definition-pane {
			overflow: visible;
			border-left: 0;
			border-top: 1px solid var(--border);
		}
	}
	.all-device-link {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		color: var(--primary);
		font-size: 13px;
		text-decoration: none;
	}
	.all-device-link:hover {
		color: var(--foreground);
		text-decoration: underline;
		text-underline-offset: 3px;
	}
	.all-device-link :global(svg) {
		flex-shrink: 0;
	}
	.device-heading {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 24px;
		margin: 24px 0 28px;
	}
	.device-workspace {
		min-width: 0;
	}
	.device-missing {
		display: flex;
		flex-direction: column;
		align-items: center;
		max-width: 680px;
		margin: 72px auto 96px;
		padding: 48px 56px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
		box-shadow: 0 18px 44px color-mix(in srgb, var(--foreground) 5%, transparent);
		text-align: center;
	}
	.missing-symbol {
		display: grid;
		place-items: center;
		width: 64px;
		height: 64px;
		margin-bottom: 20px;
		border: 1px solid color-mix(in srgb, var(--device-accent) 18%, var(--border));
		border-radius: 8px;
		background: var(--device-soft);
		color: var(--device-accent);
	}
	.missing-kicker {
		margin-bottom: 8px;
		color: var(--device-accent);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.device-missing h1 {
		max-width: 100%;
		font-size: 24px;
		font-weight: 650;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.device-missing h1 span {
		font-family: var(--mono);
		font-size: 0.92em;
	}
	.missing-copy {
		max-width: 52ch;
		margin-top: 12px;
		color: var(--muted-foreground);
		font-size: 14px;
		line-height: 1.55;
	}
	.missing-action {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 5px;
		min-height: 32px;
		margin-top: 24px;
		padding: 0 12px;
		border: 1px solid var(--primary);
		border-radius: 4px;
		background: var(--primary);
		color: var(--primary-foreground);
		font-size: 14px;
		font-weight: 500;
		text-decoration: none;
		transition: background-color 120ms ease;
	}
	.missing-action:hover {
		background: color-mix(in srgb, var(--primary) 90%, transparent);
	}
	.missing-action:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.device-identity {
		display: flex;
		align-items: center;
		gap: 16px;
		min-width: 0;
	}
	.device-identity > :last-child {
		min-width: 0;
	}
	.device-symbol {
		display: grid;
		place-items: center;
		width: 60px;
		height: 60px;
		background: var(--device-soft);
		color: var(--device-accent);
		border-radius: 6px;
		flex-shrink: 0;
	}
	.device-label {
		display: block;
		font-size: 11px;
		font-weight: 600;
		color: var(--muted-foreground);
		margin-bottom: 6px;
	}
	:global(.device-workspace .device-sections) {
		width: 100%;
		justify-content: flex-start;
		gap: 24px;
		overflow-x: auto;
		padding: 0;
		border-bottom: 1px solid var(--border);
		border-radius: 0;
		background: transparent;
	}
	:global(.device-workspace .device-section) {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		padding: 12px 0;
		min-height: 44px;
		border-radius: 0;
		border-bottom: 2px solid transparent;
		background: transparent;
		box-shadow: none;
		font-size: 14px;
		color: var(--muted-foreground);
		flex-shrink: 0;
	}
	.section-count {
		min-width: 20px;
		padding: 2px 6px;
		border: 1px solid var(--border);
		border-radius: 999px;
		color: var(--muted-foreground);
		font-size: 11px;
		font-variant-numeric: tabular-nums;
		line-height: 1.2;
		text-align: center;
	}
	:global(.device-workspace .device-section[data-state='active']) {
		color: var(--device-accent);
		border-bottom-color: var(--device-accent);
	}
	.function-browser {
		display: grid;
		grid-template-columns: minmax(280px, 30%) minmax(0, 1fr);
		grid-template-rows: minmax(0, 1fr);
		height: max(600px, calc(100dvh - 240px));
		border-block: 1px solid var(--border);
		background: var(--card);
		min-height: 600px;
		margin-top: 24px;
	}
	.function-list {
		min-width: 0;
		min-height: 0;
		position: sticky;
		top: 84px;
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
		background: var(--card);
		border-bottom: 1px solid var(--border);
	}
	.function-list {
		display: flex;
		flex-direction: column;
	}
	.rail-heading {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 20px 16px 12px;
	}
	.rail-title {
		display: flex;
		align-items: baseline;
		gap: 8px;
		min-width: 0;
	}
	.rail-heading :global(button) {
		min-height: 36px;
		flex-shrink: 0;
	}
	.rail-heading h2 {
		font-size: 14px;
		font-weight: 650;
	}
	.rail-heading span {
		font-size: 12px;
		color: var(--muted-foreground);
	}
	.function-search {
		position: relative;
		margin: 0 12px 12px;
	}
	.function-search > :global(svg) {
		position: absolute;
		top: 11px;
		left: 12px;
		color: var(--muted-foreground);
	}
	.function-search :global(input) {
		padding-left: 36px;
	}
	.function-sort {
		display: flex;
		gap: 8px;
		margin: 0 12px 16px;
		font-size: 13px;
	}
	.function-sort :global(> button) {
		width: 50%;
		min-width: 0;
	}
	.function-choice {
		flex-shrink: 0;
		display: grid;
		position: relative;
		width: 100%;
		gap: 6px;
		text-align: left;
		padding: 18px 28px 18px 16px;
		border-top: 1px solid var(--border);
		border-left: 3px solid transparent;
	}
	.function-choice span,
	.function-choice small {
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.function-choice small {
		display: -webkit-box;
		line-clamp: 2;
		-webkit-line-clamp: 2;
		-webkit-box-orient: vertical;
		overflow: hidden;
	}
	.function-choice strong {
		font-family: var(--mono);
		font-size: 12px;
		line-height: 1.6;
		overflow-wrap: anywhere;
	}
	.function-choice :global(svg) {
		position: absolute;
		top: 40px;
		right: 4px;
	}
	.function-choice:hover,
	.function-choice.chosen {
		background: var(--device-soft);
	}
	.function-choice.chosen {
		border-left-color: var(--device-accent);
	}
	.function-choice:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: -2px;
	}
	.detail-pane {
		min-width: 0;
		min-height: 0;
		overflow-y: auto;
	}
	.device-script {
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		font-family: var(--mono);
		font-size: 12px;
		max-width: 64ch;
		min-width: 200px;
	}
	button:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	@media (max-width: 800px) {
		.function-browser {
			grid-template-columns: minmax(0, 1fr);
			grid-template-rows: auto auto;
			height: auto;
		}
		.function-list {
			position: static;
			border-right: 0;
			border-bottom: 1px solid var(--border);
			padding-right: 0;
			max-height: 380px;
			overflow-y: auto;
		}
		.detail-pane {
			overflow: visible;
		}
	}
	@media (max-width: 600px) {
		.device-missing {
			margin: 40px auto 64px;
			padding: 36px 24px;
		}
		.device-missing h1 {
			font-size: 21px;
		}
		.section-actions {
			flex-basis: 100%;
			width: 100%;
			flex-wrap: wrap;
		}
		.section-search {
			flex-basis: 100%;
			min-width: 0;
		}
		.device-heading {
			align-items: flex-start;
			gap: 16px;
			margin: 20px 0;
		}
		.device-symbol {
			width: 48px;
			height: 48px;
		}
		:global(.device-workspace .device-sections) {
			gap: 18px;
		}
		:global(.detail-pane .function-detail) {
			padding: 18px 14px;
		}
		.device-heading {
			align-items: center;
		}
	}
</style>
