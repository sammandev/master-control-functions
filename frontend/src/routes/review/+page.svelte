<script lang="ts">
	import { untrack } from 'svelte';
	import { page as appPage } from '$app/state';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import { formatApiError } from '#lib/client.ts';
	import {
		listReview,
		assignReviewItem,
		discardReviewItems,
		type ReviewItem,
		type ReviewListResult,
		type ReviewKind,
		type ReviewReason
	} from '#lib/review.ts';
	import {
		listDevices,
		listDeviceFunctions,
		deviceTypeLabel,
		type DeviceSummary,
		type DeviceFunctionRow
	} from '#lib/devices.ts';
	import { updateFunction, type FunctionRow } from '#lib/api.ts';
	import PageHeader from '#lib/components/docs/PageHeader.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import SidebarResizeHandle from '#lib/components/ui/sidebar-resize-handle.svelte';
	import { Inbox, MoveRight, RefreshCw, Trash2 } from '@lucide/svelte';

	let data = $state<ReviewListResult | null>(null),
		devices = $state<DeviceSummary[]>([]),
		loading = $state(true),
		error = $state('');
	let kind = $state<ReviewKind | ''>(''),
		reason = $state<ReviewReason | ''>(''),
		search = $state(''),
		page = $state(1),
		pageSize = $state(50),
		checked = $state<number[]>([]),
		assigning = $state<number | null>(null);
	let loadToken = 0,
		searchTimer: ReturnType<typeof setTimeout> | undefined;
	let destinations = $state<DeviceFunctionRow[]>([]),
		destinationDevice = $state(''),
		destinationFunction = $state(0),
		movingGlobal = $state<number | null>(null),
		globalDevice = $state('');
	const counts = $derived(data?.counts ?? { pending: 0, global_functions: 0 });
	let splitWidth = $state(0);
	let desiredSidebar = $state<number>();
	const sidebarMin = 260;
	const sidebarMax = $derived(
		Math.max(sidebarMin, Math.min(560, splitWidth ? splitWidth - 516 : 560))
	);
	const sidebarWidth = $derived(Math.min(sidebarMax, Math.max(sidebarMin, desiredSidebar ?? 330)));
	const highlightedItem = $derived(appPage.url.searchParams.get('item') ?? '');
	$effect(() => {
		if (!highlightedItem || loading) return;
		document.getElementById(`review-item-${highlightedItem}`)?.scrollIntoView({ block: 'center' });
	});
	async function load() {
		const token = ++loadToken;
		loading = true;
		error = '';
		try {
			const [r, d] = await Promise.all([
				listReview({
					kind: kind || undefined,
					reason: reason || undefined,
					search: search.trim() || undefined,
					page,
					page_size: pageSize
				}),
				listDevices()
			]);
			if (token !== loadToken) return;
			data = r;
			devices = d.items;
			checked = [];
		} catch (e) {
			if (token === loadToken) error = formatApiError(e);
		} finally {
			if (token === loadToken) loading = false;
		}
	}
	$effect(() => {
		const k = kind;
		const r = reason;
		const q = search.trim();
		const p = page;
		const size = pageSize;
		untrack(() => {
			void k;
			void r;
			void q;
			void p;
			void size;
			clearTimeout(searchTimer);
			searchTimer = setTimeout(() => void load(), q ? 180 : 0);
		});
	});
	function payloadLines(row: ReviewItem) {
		return Object.entries(row.payload)
			.filter(([, v]) => v !== null && v !== '')
			.map(([k, v]) => `${k}: ${String(v)}`)
			.slice(0, 6);
	}
	function toggle(id: number) {
		checked = checked.includes(id) ? checked.filter((x) => x !== id) : [...checked, id];
	}
	async function discard() {
		if (
			!checked.length ||
			!confirm(
				`Discard ${checked.length} review item${checked.length === 1 ? '' : 's'}? This only affects legacy migration candidates.`
			)
		)
			return;
		try {
			const r = await discardReviewItems(checked);
			toast.success(`${r.discarded} item${r.discarded === 1 ? '' : 's'} discarded`);
			await load();
		} catch (e) {
			toast.error(formatApiError(e));
		}
	}
	async function openAssign(row: ReviewItem) {
		assigning = row.id;
		destinationDevice = row.device_name || row.function_interface || '';
		destinationFunction = 0;
		try {
			destinations = (await listDeviceFunctions(destinationDevice, { page_size: 200 })).items;
		} catch (e) {
			toast.error(formatApiError(e));
			destinations = [];
		}
	}
	async function reloadDestination() {
		destinationFunction = 0;
		try {
			destinations = (await listDeviceFunctions(destinationDevice, { page_size: 200 })).items;
		} catch (e) {
			toast.error(formatApiError(e));
			destinations = [];
		}
	}
	async function assign(row: ReviewItem) {
		if (!destinationFunction) {
			toast.error('Choose the owning Function first.');
			return;
		}
		try {
			await assignReviewItem(row.id, destinationFunction);
			toast.success(`Assigned ${row.name}`);
			assigning = null;
			await load();
		} catch (e) {
			toast.error(formatApiError(e));
		}
	}
	async function moveGlobal(fn: FunctionRow) {
		if (!globalDevice) {
			toast.error('Choose a Device first.');
			return;
		}
		try {
			await updateFunction(fn.id, {
				source: fn.source,
				interface: globalDevice,
				name: fn.name,
				description: fn.description ?? '',
				convention: fn.convention,
				category: fn.category ?? '',
				execution_role: fn.execution_role ?? '',
				execution_phase: fn.execution_phase ?? ''
			});
			toast.success(`${fn.name} moved to ${globalDevice}`);
			movingGlobal = null;
			await load();
		} catch (e) {
			toast.error(formatApiError(e));
		}
	}
	const reasonLabel = (v: string) => v.replaceAll('_', ' ');
	const kindOptions = [
		{ value: '', label: 'All kinds' },
		{ value: 'parameter', label: 'Parameters' },
		{ value: 'criterion', label: 'Criteria' },
		{ value: 'example', label: 'Examples' }
	];
	const reasonOptions = [
		{ value: '', label: 'All reasons' },
		...(
			[
				'orphan',
				'cross_device',
				'ambiguous',
				'duplicate',
				'unlinked_definition',
				'missing_function'
			] as const
		).map((value) => ({ value, label: reasonLabel(value) }))
	];
</script>

<div class="review-shell">
	<PageHeader
		title="Review queue"
		eyebrow="Ownership recovery"
		description="Legacy parameters, criteria, examples and Global Functions stay visible here until a person places or discards them."
	/>
	<div class="workflow-actions" aria-label="Review actions">
		<a class="button-link" href={resolve('/review/mcp-readiness')}>MCP readiness</a><Button
			variant="outline"
			onclick={load}
		>
			<RefreshCw size={14} /> Refresh
		</Button><Button variant="destructive" disabled={!checked.length} onclick={discard}>
			<Trash2 size={14} /> Discard selected ({checked.length})
		</Button>
	</div>
	<section class="summary-strip">
		<div><strong>{counts.pending}</strong><span>pending fields/examples</span></div>
		<div><strong>{counts.global_functions}</strong><span>legacy global Functions</span></div>
		<div><strong>{data?.total ?? 0}</strong><span>visible after filters</span></div>
	</section>
	<section class="filters" aria-label="Review filters">
		<Input
			bind:value={search}
			placeholder="Filter names, payloads, Functions…"
			oninput={() => (page = 1)}
		/>
		<Select
			bind:value={kind}
			onchange={() => (page = 1)}
			ariaLabel="Kind"
			searchable={false}
			options={kindOptions}
		/>
		<Select
			bind:value={reason}
			onchange={() => (page = 1)}
			ariaLabel="Reason"
			searchable={false}
			options={reasonOptions}
		/>
	</section>
	{#if loading}<p class="state">Loading review queue…</p>{:else if error}<p class="error">
			{error}
		</p>{:else}
		<div
			class="queue-grid"
			bind:clientWidth={splitWidth}
			style:--sidebar-width={`${sidebarWidth}px`}
		>
			<section class="items-panel">
				{#each data?.items ?? [] as row (row.id)}
					<article
						id={`review-item-${row.id}`}
						class="review-item"
						class:expanded={assigning === row.id}
						class:highlighted={String(row.id) === highlightedItem}
					>
						<div class="check">
							<Checkbox
								checked={checked.includes(row.id)}
								onCheckedChange={() => toggle(row.id)}
								aria-label={`Select ${row.name || row.function_name}`}
							/>
						</div>
						<div class="item-main">
							<div class="item-title">
								<strong>{row.name || row.function_name}</strong><Badge variant="warn">
									{row.kind}
								</Badge><Badge variant="outline">{reasonLabel(row.reason)}</Badge>
							</div>
							<p>
								{row.function_interface || row.device_name || 'Unplaced'} · {row.function_source} · {row.function_name}
							</p>
							<div class="payload">
								{#each payloadLines(row) as line (line)}<code>{line}</code>{/each}
							</div>
							{#if assigning === row.id}
								<div class="assign-box">
									<div>
										<span>Device</span><Select
											bind:value={destinationDevice}
											ariaLabel="Device"
											options={devices.map((d) => ({
												value: d.device_name,
												label: `${d.device_name || 'Global'} · ${deviceTypeLabel(d)}`
											}))}
											onchange={reloadDestination}
										/>
									</div>
									<div>
										<span>Owning Function</span><Select
											value={String(destinationFunction || '')}
											ariaLabel="Owning Function"
											options={destinations.map((f) => ({ value: String(f.id), label: f.name }))}
											onchange={(value) => (destinationFunction = Number(value))}
										/>
									</div>
									<Button size="sm" onclick={() => void assign(row)}>
										<MoveRight size={14} /> Assign
									</Button>
								</div>
							{/if}
						</div>
						<div class="item-actions">
							<Button variant="outline" size="sm" onclick={() => void openAssign(row)}>
								Place
							</Button>
						</div>
					</article>
				{:else}<div class="empty">
						<Inbox size={26} /><strong>No pending rows</strong><span>
							Function-owned catalog data is fully placed.
						</span>
					</div>{/each}
				{#if (data?.total ?? 0) > pageSize}<Pagination
						bind:page
						total={data?.total ?? 0}
						bind:pageSize
					/>{/if}
			</section>
			<SidebarResizeHandle
				class="hidden min-[1001px]:block"
				controls="legacy-global-functions-sidebar"
				label="Resize Legacy Global Functions sidebar"
				side="right"
				width={sidebarWidth}
				min={sidebarMin}
				max={sidebarMax}
				onResize={(width) => (desiredSidebar = width)}
			/>
			<aside
				id="legacy-global-functions-sidebar"
				class="global-panel"
				aria-label="Legacy Global Functions"
			>
				<h2>Legacy Global Functions</h2>
				<p>
					New Functions require a named Device. Move these legacy rows once their owner is known.
				</p>
				{#each data?.global_functions ?? [] as fn (fn.id)}
					<div class="global-row">
						<div>
							<strong>{fn.name}</strong><small>
								{fn.source}{#if fn.description}
									· {fn.description}{/if}
							</small>{#if movingGlobal === fn.id}<div class="movebox">
									<Select
										bind:value={globalDevice}
										ariaLabel="Destination device"
										placeholder="Choose device…"
										options={devices
											.filter((d) => d.device_name)
											.map((d) => ({ value: d.device_name, label: d.device_name }))}
									/><Button size="sm" onclick={() => void moveGlobal(fn)}>Move</Button>
								</div>{/if}
						</div>
						<Button
							variant="outline"
							size="sm"
							onclick={() => (movingGlobal = movingGlobal === fn.id ? null : fn.id)}
						>
							Move
						</Button>
					</div>
				{:else}<p class="none">No legacy Global Functions remain.</p>{/each}
			</aside>
		</div>
	{/if}
</div>

<style>
	.review-shell {
		display: grid;
		gap: 18px;
	}
	.workflow-actions {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
		justify-content: flex-end;
	}
	.summary-strip {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		border: 1px solid var(--border);
		border-radius: 14px;
		background: var(--card);
		overflow: hidden;
	}
	.summary-strip div {
		display: grid;
		gap: 2px;
		padding: 15px 18px;
		border-right: 1px solid var(--border);
	}
	.summary-strip div:last-child {
		border-right: 0;
	}
	.summary-strip strong {
		font-size: 27px;
		line-height: 1;
	}
	.summary-strip span {
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.filters {
		display: grid;
		grid-template-columns: minmax(220px, 1fr) 180px 190px;
		gap: 10px;
	}
	.queue-grid {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 16px var(--sidebar-width, 330px);
		row-gap: 16px;
		align-items: start;
	}
	.items-panel {
		display: grid;
		gap: 8px;
	}
	.review-item.highlighted {
		border-color: color-mix(in oklab, var(--primary), var(--border) 35%);
		box-shadow: 0 0 0 2px color-mix(in oklab, var(--primary), transparent 82%);
	}
	.review-item {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr) auto;
		gap: 10px;
		padding: 12px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--card);
	}
	.review-item.expanded {
		border-color: color-mix(in oklab, var(--primary), transparent 45%);
	}
	.check {
		padding-top: 3px;
	}
	.item-main {
		min-width: 0;
	}
	.item-title {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 7px;
	}
	.item-main > p {
		margin: 5px 0;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.payload {
		display: flex;
		flex-wrap: wrap;
		gap: 5px;
	}
	.payload code {
		max-width: 100%;
		overflow: hidden;
		text-overflow: ellipsis;
		padding: 2px 5px;
		border-radius: 4px;
		background: var(--accent);
		color: var(--muted-foreground);
		font-size: 10px;
		white-space: nowrap;
	}
	.assign-box {
		display: grid;
		grid-template-columns: 180px minmax(180px, 1fr) auto;
		gap: 8px;
		align-items: end;
		margin-top: 11px;
		padding: 11px;
		border-radius: 9px;
		background: var(--accent);
	}
	.assign-box div {
		display: grid;
		gap: 4px;
	}
	.assign-box span {
		font-size: 10px;
		font-weight: 800;
		color: var(--muted-foreground);
		text-transform: uppercase;
	}
	.item-actions {
		display: flex;
		align-items: start;
	}
	.empty {
		display: grid;
		place-items: center;
		gap: 7px;
		padding: 44px;
		border: 1px dashed var(--border);
		border-radius: 14px;
		color: var(--muted-foreground);
		text-align: center;
	}
	.empty strong {
		color: var(--foreground);
	}
	.global-panel {
		position: sticky;
		top: 82px;
		display: grid;
		gap: 10px;
		padding: 14px;
		border: 1px solid var(--border);
		border-radius: 14px;
		background: var(--card);
	}
	.global-panel h2 {
		margin: 0;
		font-size: 17px;
	}
	.global-panel > p {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.global-row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 8px;
		padding: 9px 0;
		border-top: 1px solid var(--border);
		align-items: start;
	}
	.global-row strong {
		display: block;
		font-size: 13px;
	}
	.global-row small {
		display: block;
		margin-top: 3px;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.movebox {
		display: flex;
		gap: 6px;
		margin-top: 8px;
	}
	.none {
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.state {
		color: var(--muted-foreground);
	}
	.error {
		color: var(--destructive);
	}
	@media (max-width: 1000px) {
		.queue-grid {
			grid-template-columns: 1fr;
		}
		.global-panel {
			position: static;
		}
	}
	@media (max-width: 700px) {
		.filters,
		.summary-strip,
		.assign-box {
			grid-template-columns: 1fr;
		}
		.summary-strip div {
			border-right: 0;
			border-bottom: 1px solid var(--border);
		}
	}

	.button-link {
		display: inline-flex;
		height: 2rem;
		align-items: center;
		border: 1px solid var(--border);
		border-radius: 4px;
		padding: 0 0.75rem;
		font-size: 0.875rem;
		font-weight: 500;
	}
</style>
