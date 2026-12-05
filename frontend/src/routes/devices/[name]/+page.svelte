<script lang="ts">
	import { untrack } from 'svelte';
	import { SvelteURLSearchParams } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import {
		deviceTypeLabel,
		getDevice,
		listDeviceFunctions,
		listDevices,
		type DeviceFunctionsResult,
		type RegisteredDevice
	} from '#lib/devices.ts';
	import type { FunctionRow } from '#lib/api.ts';
	import { formatApiError } from '#lib/client.ts';
	import FunctionWorkspace from '#lib/components/FunctionWorkspace.svelte';
	import DeviceOverview from '#lib/components/DeviceOverview.svelte';
	import FunctionDialog from '#lib/components/FunctionDialog.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import SidebarResizeHandle from '#lib/components/ui/sidebar-resize-handle.svelte';
	import { Plus, Search } from '@lucide/svelte';

	const deviceName = $derived(
		(page.params.name ?? '') === '_global' ? '' : (page.params.name ?? '')
	);
	let result = $state<DeviceFunctionsResult | null>(null);
	let deviceInfo = $state<RegisteredDevice | null>(null);
	let deviceType = $state('');
	let sortBy = $state<'default' | 'updated'>('default');
	let loadToken = 0;
	let loading = $state(true),
		error = $state(''),
		search = $state(''),
		createOpen = $state(false),
		currentPage = $state(1),
		pageSize = $state(50);
	const deviceLabel = $derived(deviceName || 'Global');
	// Breadcrumb carries the device type ("CMD_CONSOLE (BUILT-IN)") while the
	// overview h1 stays the bare name; Global has no type suffix.
	const deviceCrumbLabel = $derived(
		deviceName && deviceType ? `${deviceLabel} (${deviceType})` : deviceLabel
	);
	const selectedId = $derived(Number(page.url.searchParams.get('function') || 0));
	const selected = $derived(
		result?.items.find((row) => row.id === selectedId) ?? result?.selected ?? null
	);
	let splitWidth = $state(0);
	let desiredSidebar = $state<number>();
	const sidebarMin = 240;
	const sidebarMax = $derived(
		Math.max(sidebarMin, Math.min(600, splitWidth ? splitWidth - 408 : 600))
	);
	const sidebarWidth = $derived(Math.min(sidebarMax, Math.max(sidebarMin, desiredSidebar ?? 330)));
	const breadcrumbs = $derived(
		selected
			? [
					{ label: 'Home', href: resolve('/') },
					{ label: deviceCrumbLabel, href: page.url.pathname },
					{ label: selected.name }
				]
			: [{ label: 'Home', href: resolve('/') }, { label: deviceCrumbLabel }]
	);
	async function load() {
		loading = true;
		error = '';
		const token = ++loadToken;
		try {
			// The registry read is best-effort: unregistered (derived) devices
			// answer 404 and simply render without a description.
			const [next, info, devices] = await Promise.all([
				listDeviceFunctions(deviceName, {
					search: search.trim(),
					page: currentPage,
					page_size: pageSize,
					selected_id: selectedId || undefined,
					...(sortBy === 'updated' ? { sort: 'updated_at', order: 'desc' as const } : {})
				}),
				deviceName ? getDevice(deviceName).catch(() => null) : Promise.resolve(null),
				listDevices().catch(() => null)
			]);
			if (token !== loadToken) return;
			result = next;
			deviceInfo = info;
			const summary = devices?.items.find((row) => row.device_name === deviceName);
			deviceType = summary ? deviceTypeLabel(summary) : '';
		} catch (e) {
			if (token === loadToken) error = formatApiError(e);
		} finally {
			if (token === loadToken) loading = false;
		}
	}
	$effect(() => {
		const name = deviceName;
		const term = search.trim();
		const p = currentPage;
		const size = pageSize;
		const sort = sortBy;
		untrack(() => {
			void name;
			void term;
			void p;
			void size;
			void sort;
			void load();
		});
	});
	async function select(id: number) {
		const qs = new SvelteURLSearchParams(page.url.search);
		qs.set('function', String(id));
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- preserves arbitrary existing query parameters on this dynamic route
		await goto(`${page.url.pathname}?${qs}`, { replace: true });
	}
	async function afterCreate(row: FunctionRow | null) {
		createOpen = false;
		if (row?.id) await select(row.id);
		await load();
	}
	async function afterDelete() {
		const qs = new SvelteURLSearchParams(page.url.search);
		qs.delete('function');
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- preserves arbitrary existing query parameters on this dynamic route
		await goto(`${page.url.pathname}?${qs}`, { replace: true });
		await load();
	}
</script>

<div class="device-page">
	{#if selectedId}
	<div
		class="device-shell"
		bind:clientWidth={splitWidth}
		style:--sidebar-width={`${sidebarWidth}px`}
	>
		<aside id="device-functions-sidebar" class="function-rail">
			<header>
				<div>
					<p>Device Functions</p>
					<h2 class:rail-title-long={deviceLabel.length > 12} class:rail-title-xlong={deviceLabel.length > 20}>{deviceLabel}</h2>
				</div>
				<Button size="sm" onclick={() => (createOpen = true)}><Plus size={14} /> Function</Button>
			</header>
			<label class="searchbox">
				<Search size={14} class="search-icon" /><Input
					bind:value={search}
					class="search-input"
					oninput={() => (currentPage = 1)}
					placeholder="Filter functions"
					aria-label="Filter functions"
				/>
			</label>
			{#if loading}<p class="muted">Loading…</p>{:else if error}<p class="error">{error}</p>{:else}
				<div class="function-list">
					{#each result?.items ?? [] as row (row.id)}
						<button class:selected={row.id === selectedId} onclick={() => void select(row.id)}>
							<span class="fn-name">{row.name}</span>
							{#if row.description}<small>{row.description}</small>{/if}
						</button>
					{:else}<div class="empty-list">No Functions match.</div>{/each}
				</div>
			{/if}
			{#if (result?.total ?? 0) > pageSize}<Pagination
					variant="rail"
					bind:page={currentPage}
					total={result?.total ?? 0}
					bind:pageSize
					pageSizeOptions={[25, 50, 100]}
				/>{/if}
		</aside>
		<SidebarResizeHandle
			class="hidden min-[921px]:block"
			controls="device-functions-sidebar"
			label="Resize Device Functions sidebar"
			side="left"
			width={sidebarWidth}
			min={sidebarMin}
			max={sidebarMax}
			onResize={(width) => (desiredSidebar = width)}
		/>
		<main>
			<FunctionWorkspace
				fn={selected}
				{breadcrumbs}
				onDeleted={afterDelete}
				onChanged={() => void load()}
			/>
		</main>
	</div>
	{:else}
		<DeviceOverview
			{deviceName}
			{deviceLabel}
			{deviceType}
			{breadcrumbs}
			registered={deviceInfo}
			{result}
			{loading}
			{error}
			bind:search
			bind:currentPage
			bind:pageSize
			bind:sortBy
			onSelect={(id: number) => void select(id)}
			onChanged={() => void load()}
			onCreate={() => (createOpen = true)}
		/>
	{/if}
</div>
{#if createOpen}<FunctionDialog
		mode="create"
		defaults={{ interface: deviceName }}
		onClose={() => (createOpen = false)}
		onSaved={afterCreate}
	/>{/if}

<style>
	:global(.content-canvas:has(.device-page)) {
		padding: 0;
	}
	.device-page {
		display: flex;
		min-height: 0;
		height: calc(100dvh - var(--app-chrome-height, 102px));
		flex-direction: column;
		overflow: hidden;
		/* Overview state internalizes the canvas padding so the fixed-height
		   math stays exact: the shell (detail) state is edge-to-edge. */
		padding: 28px 34px 0;
	}
	.device-page:has(.device-shell) {
		padding: 0;
	}
	@media (max-width: 1180px) {
		.device-page {
			padding-inline: 24px;
		}
		.device-page:has(.device-shell) {
			padding-inline: 0;
		}
	}
	.device-shell {
		display: grid;
		flex: 1;
		min-height: 0;
		grid-template-columns: var(--sidebar-width, 330px) 8px minmax(0, 1fr);
		overflow: hidden;
		background: var(--background);
	}
	.function-rail {
		display: flex;
		min-height: 0;
		flex-direction: column;
		background: color-mix(in oklab, var(--card), var(--background) 35%);
	}
	.function-rail header {
		display: flex;
		align-items: start;
		justify-content: space-between;
		gap: 8px;
		padding: 18px 16px 12px;
	}
	.function-rail header > div {
		min-width: 0;
	}
	.function-rail header p {
		margin: 0 0 3px;
		color: var(--primary);
		font-size: 10px;
		font-weight: 800;
		letter-spacing: 0.12em;
		text-transform: uppercase;
		white-space: nowrap;
	}
	.function-rail h2 {
		margin: 0;
		font-size: 22px;
		letter-spacing: -0.03em;
		overflow-wrap: anywhere;
	}
	.function-rail h2.rail-title-long {
		font-size: 17px;
	}
	.function-rail h2.rail-title-xlong {
		font-size: 14px;
	}
	.searchbox {
		position: relative;
		display: block;
		margin: 0 14px 10px;
		color: var(--muted-foreground);
	}
	.searchbox :global(.search-icon) {
		position: absolute;
		top: 50%;
		left: 9px;
		transform: translateY(-50%);
		pointer-events: none;
	}
	.searchbox :global(.search-input) {
		padding-left: 28px;
	}
	.function-list {
		min-height: 0;
		overflow: auto;
		padding: 0 8px 12px;
	}
	.function-list button {
		display: grid;
		width: 100%;
		gap: 5px;
		margin-bottom: 5px;
		padding: 11px 12px;
		border: 1px solid transparent;
		border-radius: 11px;
		background: transparent;
		color: var(--foreground);
		text-align: left;
		cursor: pointer;
	}
	.function-list button:hover {
		background: var(--accent);
	}
	.function-list button.selected {
		border-color: color-mix(in oklab, var(--primary), transparent 48%);
		background: color-mix(in oklab, var(--primary), transparent 92%);
	}
	.fn-name {
		font-size: 13px;
		font-weight: 760;
		overflow-wrap: anywhere;
	}
	.function-list small {
		display: -webkit-box;
		overflow: hidden;
		color: var(--muted-foreground);
		font-size: 11px;
		line-clamp: 2;
		-webkit-line-clamp: 2;
		-webkit-box-orient: vertical;
	}
	.empty-list {
		padding: 18px;
		color: var(--muted-foreground);
		font-size: 12px;
		text-align: center;
	}
	.muted {
		color: var(--muted-foreground);
	}
	.error {
		color: var(--destructive);
	}
	main {
		min-width: 0;
		overflow: auto;
		padding: 0 22px 28px;
	}
	@media (max-width: 920px) {
		.device-page {
			height: auto;
			min-height: calc(100dvh - var(--app-chrome-height, 58px));
			overflow: visible;
		}
		.device-shell {
			display: block;
			height: auto;
			min-height: 0;
			overflow: visible;
		}
		.function-rail {
			max-height: 420px;
			border-right: 0;
			border-bottom: 1px solid var(--border);
		}
		main {
			overflow: visible;
			padding: 0 14px 28px;
		}
	}
</style>
