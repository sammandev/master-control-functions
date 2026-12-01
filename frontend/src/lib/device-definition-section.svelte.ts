import { SvelteURLSearchParams } from 'svelte/reactivity';
import { page } from '$app/state';
import { goto } from '$app/navigation';
import { resolve } from '$app/paths';
import { devicePath, listDeviceDefinitions, type DeviceDefinitionRow } from '#lib/devices.ts';
import type { DefinitionRow } from '#lib/definitions.ts';
import { nextSort, sortRows, type SortDir, type SortValue } from '#lib/table-sort.ts';

// One device definition section (Parameters or Criteria): the scoped rows,
// the resolved-from-Global rows (exact-scope-then-global, ADR-0009),
// search, sort, paging, selection in the URL (?definition=) and bookmark
// deep links restoring the page holding the definition (ticket 05). The
// Parameters and Criteria tabs each hold one instance; the tab loads
// lazily on first activation and caches afterwards, and switching device
// clears the cached rows and pagination like every other tab. The Scoped
// and Resolved-from-Global tables share sort state; '' keeps the API's
// default order.
const SORT_KEYS: Record<string, (row: DeviceDefinitionRow) => SortValue> = {
	name: (r) => r.name,
	type: (r) => r.type,
	cardinality: (r) => r.cardinality,
	allowed_values: (r) => r.allowed_values || '',
	default_value: (r) => r.default_value || '',
	value_pattern: (r) => r.value_pattern || ''
};

export class DeviceDefinitionSection {
	readonly kind: 'parameters' | 'criteria';
	scoped = $state<DeviceDefinitionRow[]>([]);
	global = $state<DeviceDefinitionRow[]>([]);
	total = $state(0);
	globalTotal = $state(0);
	currentPage = $state(1);
	pageSize = $state(20);
	loaded = $state(false);
	loading = $state(false);
	error = $state('');
	sortKey = $state('');
	sortDir = $state<SortDir>('asc');
	search = $state('');
	readonly term = $derived(this.search.trim());
	readonly scopedView = $derived(
		this.sortKey === ''
			? this.scoped
			: sortRows(this.scoped, SORT_KEYS[this.sortKey]!, this.sortDir)
	);
	readonly globalView = $derived(
		this.sortKey === ''
			? this.global
			: sortRows(this.global, SORT_KEYS[this.sortKey]!, this.sortDir)
	);
	readonly selected = $derived.by(() => {
		const id = page.url.searchParams.get('definition');
		return (
			this.scoped.find((row) => row.id === Number(id)) ??
			this.global.find((row) => row.id === Number(id)) ??
			(id === null || this.term ? (this.scoped[0] ?? this.global[0]) : undefined)
		);
	});

	private revision = 0;
	private deviceRevision = 0;
	private pendingBookmark: number | null = null;
	private bookmarkRevision = 0;
	private readonly getDevice: () => string;
	private readonly getActive: () => boolean;
	private readonly refreshSummaries: () => Promise<void>;

	constructor(
		kind: 'parameters' | 'criteria',
		{
			getDevice,
			getActive,
			refreshSummaries
		}: {
			getDevice: () => string;
			getActive: () => boolean;
			refreshSummaries: () => Promise<void>;
		}
	) {
		this.kind = kind;
		this.getDevice = getDevice;
		this.getActive = getActive;
		this.refreshSummaries = refreshSummaries;
		// Switching device clears the cached rows and pagination so the
		// active tab reloads for the new device.
		$effect(() => {
			void this.getDevice();
			this.deviceRevision++;
			this.scoped = [];
			this.global = [];
			this.total = 0;
			this.globalTotal = 0;
			this.error = '';
			this.loaded = false;
			this.currentPage = 1;
		});
		// List controls invalidate the lazy cache.
		$effect(() => {
			void this.currentPage;
			void this.pageSize;
			void this.term;
			this.loaded = false;
		});
		$effect(() => {
			if (this.getActive() && !this.loaded) void this.load();
		});
	}

	applySort(col: string) {
		const next = nextSort(this.sortKey, this.sortDir, col);
		this.sortKey = next.key;
		this.sortDir = next.dir;
	}

	selectDefinition(id?: number, replaceState = false) {
		const query = new SvelteURLSearchParams(page.url.searchParams.toString());
		query.set('tab', this.kind);
		if (id === undefined) query.delete('definition');
		else query.set('definition', String(id));
		return goto(
			resolve(`/devices/[name]?${query.toString()}`, { name: devicePath(this.getDevice()) }),
			{
				reset: false,
				replace: replaceState
			}
		);
	}

	cancelBookmarkRestore() {
		this.pendingBookmark = null;
		this.bookmarkRevision++;
	}

	captureBookmark() {
		if (!this.getActive()) return;
		const id = Number(page.url.searchParams.get('definition'));
		if (!Number.isSafeInteger(id) || id <= 0) return;
		this.pendingBookmark = id;
		this.restoreBookmarkIfReady();
	}

	private restoreBookmarkIfReady() {
		const id = this.pendingBookmark;
		if (id === null) return;
		if (!this.getActive()) return;
		if (!this.loaded) return;
		this.pendingBookmark = null;
		if (this.term) return;
		void this.inspect(id, { restoreBookmark: true });
	}

	async inspect(id: number, { refresh = false, restoreBookmark = false } = {}): Promise<void> {
		const scope = this.getDevice();
		const revision = this.deviceRevision;
		const restoreRevision = this.bookmarkRevision;
		const filtered = this.term;
		if (!restoreBookmark) {
			this.cancelBookmarkRestore();
			this.search = '';
			if (!this.getActive() || page.url.searchParams.get('definition') !== String(id)) {
				await this.selectDefinition(id);
			}
		}
		const loadedRows = [...this.scoped, ...this.global];
		if (!refresh && !filtered && loadedRows.some((row) => row.id === id)) return;
		const size = this.pageSize;
		const current = () =>
			revision === this.deviceRevision &&
			(!restoreBookmark || restoreRevision === this.bookmarkRevision) &&
			scope === this.getDevice() &&
			this.getActive() &&
			Number(page.url.searchParams.get('definition')) === id &&
			!this.term;
		try {
			for (let requested = 1; ; requested++) {
				const result = await listDeviceDefinitions(this.kind, scope, requested, size);
				if (!current()) return;
				if ([...result.items, ...result.global_items].some((row) => row.id === id)) {
					this.currentPage = requested;
					this.loaded = false;
					return;
				}
				if (!result.items.length || requested * size >= result.total) {
					if (restoreBookmark) return;
					if (refresh) {
						await this.clearSelection();
						return;
					}
					throw new Error('This definition is no longer available for this device.');
				}
			}
		} catch (e) {
			if (!current() || restoreBookmark) return;
			this.error = e instanceof Error ? e.message : String(e);
		}
	}

	private async clearSelection() {
		await this.selectDefinition(undefined, true);
		await this.load();
	}

	async refreshDefinitions(row: DefinitionRow | null) {
		const scope = this.getDevice();
		if (row) {
			await this.inspect(row.id, { refresh: true });
		} else {
			await this.clearSelection();
		}
		if (scope !== this.getDevice()) return;
		await this.refreshSummaries();
	}

	setSearch(value: string) {
		const term = value.trim();
		const previousTerm = this.term;
		if (term !== previousTerm) this.cancelBookmarkRestore();
		const selected = this.selected;
		if (
			!term &&
			previousTerm &&
			selected &&
			page.url.searchParams.get('definition') === String(selected.id)
		) {
			void this.inspect(selected.id);
			return;
		}
		if (term !== previousTerm) this.currentPage = 1;
		this.search = value;
	}

	async load() {
		const scope = this.getDevice();
		const revision = this.deviceRevision;
		const attempt = ++this.revision;
		const requestedPage = this.currentPage;
		const requestedSize = this.pageSize;
		const search = this.term;
		const current = () =>
			revision === this.deviceRevision &&
			attempt === this.revision &&
			requestedPage === this.currentPage &&
			requestedSize === this.pageSize &&
			search === this.term;
		this.loading = true;
		this.error = '';
		try {
			const res = await listDeviceDefinitions(
				this.kind,
				scope,
				requestedPage,
				requestedSize,
				search
			);
			if (!current()) return;
			const last = Math.max(1, Math.ceil(res.total / requestedSize));
			if (requestedPage > last) {
				this.currentPage = last;
				return;
			}
			this.scoped = res.items;
			this.global = res.global_items;
			this.total = res.total;
			this.globalTotal = res.global_total;
			this.loaded = true;
			this.restoreBookmarkIfReady();
		} catch (e) {
			if (!current()) return;
			this.scoped = [];
			this.global = [];
			this.total = 0;
			this.globalTotal = 0;
			this.error = e instanceof Error ? e.message : String(e);
		} finally {
			if (current()) this.loading = false;
		}
	}
}
