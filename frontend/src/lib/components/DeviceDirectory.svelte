<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import {
		CircuitBoard,
		Blocks,
		Layers,
		CircleHelp,
		Plus,
		Search,
		Trash2,
		Pencil,
		RefreshCw,
		ChevronRight,
		Globe,
		Funnel
	} from '@lucide/svelte';
	import {
		listDevices,
		createDevice,
		getDevice,
		renameDevice,
		devicePath,
		deviceTypeLabel,
		type DeviceSummary,
		type DeviceSource
	} from '#lib/devices.ts';
	import { formatApiError } from '#lib/client.ts';
	import { toast } from 'svelte-sonner';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import DeviceDeleteDialog from '#lib/components/DeviceDeleteDialog.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Label from '#lib/components/ui/label.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';

	let items = $state<DeviceSummary[]>([]);
	let loading = $state(true);
	let loadError = $state('');
	let search = $state('');

	onMount(() => {
		void load();
	});

	async function load() {
		loading = true;
		loadError = '';
		try {
			const res = await listDevices();
			items = res.items;
		} catch (e) {
			items = [];
			loadError = e instanceof Error ? e.message : String(e);
		} finally {
			loading = false;
		}
	}

	// Count cells deep-link to the matching tab on the device page (?tab=);
	// the device name opens the default (Functions) tab.
	const COUNT_COLUMNS: {
		key: 'functions' | 'parameters' | 'criteria' | 'examples';
		tab: string;
		singular: string;
		plural: string;
	}[] = [
		{ key: 'functions', tab: 'functions', singular: 'function', plural: 'functions' },
		{ key: 'parameters', tab: 'parameters', singular: 'parameter', plural: 'parameters' },
		{ key: 'criteria', tab: 'criteria', singular: 'criterion', plural: 'criteria' },
		{ key: 'examples', tab: 'examples', singular: 'example', plural: 'examples' }
	];

	function countLabel(col: (typeof COUNT_COLUMNS)[number], count: number) {
		return count === 1 ? col.singular : col.plural;
	}

	let typeFilter = $state<'_all' | DeviceSource>('_all');
	const typeFilterOptions: { value: '_all' | DeviceSource; label: string }[] = [
		{ value: '_all', label: 'All types' },
		{ value: 'DLL', label: 'DLL' },
		{ value: 'BUILT-IN', label: 'BUILT-IN' }
	];
	const typeFilterLabel = $derived(
		typeFilterOptions.find((option) => option.value === typeFilter)?.label ?? 'All types'
	);

	function matchesTypeFilter(row: DeviceSummary): boolean {
		if (typeFilter === '_all') return true;
		if (row.source) return row.source === typeFilter;
		return (row.sources ?? []).includes(typeFilter);
	}

	const deviceItems = $derived(items.filter((row) => row.device_name !== ''));
	const global = $derived(items.find((row) => row.device_name === ''));
	const view = $derived(
		deviceItems
			.filter((row) => row.device_name.toLowerCase().includes(search.trim().toLowerCase()))
			.filter(matchesTypeFilter)
			.sort((a, b) => a.device_name.localeCompare(b.device_name))
	);

	// ---- create dialog -------------------------------------------------------
	// A Device can be registered before it has any content (ADR-0010); the
	// API uppercase-normalizes the name (ADR-0002), so the dialog previews
	// the normalized form before submit.
	let createOpen = $state(false);
	let createName = $state('');
	let createSource = $state<DeviceSource>('BUILT-IN');
	let createDescription = $state('');
	const sourceOptions: { value: DeviceSource; label: string }[] = [
		{ value: 'BUILT-IN', label: 'BUILT-IN' },
		{ value: 'DLL', label: 'DLL' }
	];
	// The edit dialog shows Unassigned for devices without a type but keeps
	// it disabled: clearing a type is not supported, only assigning one.
	const editSourceOptions: { value: DeviceSource | ''; label: string; disabled?: boolean }[] = [
		{ value: '', label: 'Unassigned', disabled: true },
		...sourceOptions
	];
	let createError = $state('');
	let creating = $state(false);
	let editOpen = $state(false);
	let editOriginal = $state('');
	let editName = $state('');
	let editSource = $state<DeviceSource | ''>('');
	let editInitialSource = $state<DeviceSource | ''>('');
	let editDescription = $state('');
	let editInitialDescription = $state('');
	let editError = $state('');
	let renaming = $state(false);
	const normalizedEditName = $derived(editName.trim().toUpperCase());
	const editDirty = $derived(
		normalizedEditName !== editOriginal ||
			editSource !== editInitialSource ||
			editDescription !== editInitialDescription
	);

	function openEdit(name: string) {
		editOriginal = name;
		editName = name;
		editError = '';
		editOpen = true;
		// Type prefill comes from the directory row (registered or derived);
		// the description lives only on the registry row, fetched best-effort.
		const row = items.find((item) => item.device_name === name);
		const prefill = row?.source ?? row?.sources?.[0] ?? 'BUILT-IN';
		editSource = prefill;
		editInitialSource = prefill;
		editDescription = '';
		editInitialDescription = '';
		void getDevice(name).then((registered) => {
			if (!editOpen || editOriginal !== name) return;
			if (registered?.source) {
				editSource = registered.source;
				editInitialSource = registered.source;
			} else if (!editSource) {
				editSource = 'BUILT-IN';
			}
			editDescription = registered?.description ?? '';
			editInitialDescription = registered?.description ?? '';
		});
	}
	async function submitRename() {
		if (renaming) return;
		renaming = true;
		editError = '';
		try {
			// Omitted keys leave the stored values untouched; a type or
			// description the operator actually edited is always written.
			if (!editSource) {
				editError = 'Type is required';
				renaming = false;
				return;
			}
			const source = editSource !== editInitialSource && editSource ? editSource : undefined;
			const description =
				editDescription !== editInitialDescription ? editDescription.trim() : undefined;
			await renameDevice(editOriginal, editName, description, source);
			toast.success('Device saved');
			editOpen = false;
			await load();
		} catch (cause) {
			editError = formatApiError(cause);
		} finally {
			renaming = false;
		}
	}

	// ---- delete confirm -------------------------------------------------------
	let confirmName = $state('');
	let confirmOpen = $state(false);

	function openDelete(name: string) {
		confirmName = name;
		confirmOpen = true;
	}

	function openCreate() {
		createName = '';
		createSource = 'BUILT-IN';
		createDescription = '';
		createError = '';
		createOpen = true;
	}

	const normalizedName = $derived(createName.trim().toUpperCase());

	async function submitCreate() {
		creating = true;
		createError = '';
		try {
			await createDevice(createName, createSource, createDescription.trim() || undefined);
			toast.success('Device created');
			createOpen = false;
			await load();
		} catch (e) {
			createError = formatApiError(e);
		} finally {
			creating = false;
		}
	}

</script>

<svelte:head><title>Devices | MasterControl Functions Database</title></svelte:head>

<div class="directory-tools">
	<div class="device-search">
		<Search size={16} /><Input
			class="h-10"
			bind:value={search}
			aria-label="Search devices"
			placeholder="Search devices"
		/>
	</div>
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}<Button
					{...props}
					variant={typeFilter === '_all' ? 'outline' : 'default'}
					class="h-10 w-10 px-0"
					aria-label={`Filter device type: ${typeFilterLabel}`}
					title={`Filter device type: ${typeFilterLabel}`}
				>
					<Funnel size={16} />
				</Button>{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-44">
			<DropdownMenu.RadioGroup
				value={typeFilter}
				onValueChange={(next) => {
					if (next === '_all' || next === 'DLL' || next === 'BUILT-IN') typeFilter = next;
				}}
			>
				{#each typeFilterOptions as option (option.value)}<DropdownMenu.RadioItem
						value={option.value}
						closeOnSelect
					>
						{option.label}
					</DropdownMenu.RadioItem>{/each}
			</DropdownMenu.RadioGroup>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
	<Button class="h-10" onclick={openCreate}><Plus size={16} /> Add device</Button>
</div>

{#if loadError}
	<div class="banner-error" role="alert">
		{loadError}<Button variant="outline" size="sm" onclick={load}>
			<RefreshCw size={16} /> Retry
		</Button>
	</div>
{/if}

{#if loading}<p role="status" class="banner-empty">Loading devices...</p>
{:else if !loadError}
	<div class="list-heading">
		<span>All devices</span><span>{view.length} {view.length === 1 ? 'device' : 'devices'}</span>
	</div>
	<div class="device-grid">
		{#each view as row (row.device_name)}
			<article class="device-tile" aria-label={row.device_name}>
				<div class="tile-header">
					<span
						class="device-icon"
						role="img"
						aria-label={`${deviceTypeLabel(row)} type`}
						title={deviceTypeLabel(row)}
					>
						{#if row.source === 'BUILT-IN'}<CircuitBoard size={20} />
						{:else if row.source === 'DLL'}<Blocks size={20} />
						{:else if (row.sources?.length ?? 0) > 1}<Layers size={20} />
						{:else if row.sources?.[0] === 'BUILT-IN'}<CircuitBoard size={20} />
						{:else if row.sources?.[0] === 'DLL'}<Blocks size={20} />
						{:else}<CircleHelp size={20} />{/if}
					</span>
					<Badge variant="outline">{deviceTypeLabel(row)}</Badge>
					<div class="tile-actions">
						<Button
							size="icon"
							variant="ghost"
							aria-label={`Edit ${row.device_name}`}
							title={`Edit ${row.device_name}`}
							disabled={renaming}
							onclick={() => openEdit(row.device_name)}
						>
							<Pencil size={16} />
						</Button>
						<Button
							size="icon"
							variant="ghost"
							aria-label={`Delete ${row.device_name}`}
							title={`Delete ${row.device_name}`}
							onclick={() => openDelete(row.device_name)}
						>
							<Trash2 size={16} />
						</Button>
					</div>
				</div>
				<a
					class="device-open"
					href={resolve('/devices/[name]', { name: devicePath(row.device_name) })}
					aria-label={row.device_name}
				>
					<div class="tile-name">
						<h2>{row.device_name}</h2>
						<ChevronRight size={18} />
					</div>
				</a>
				<div class="tile-counts">
					{#each COUNT_COLUMNS as col (col.key)}<a
							href={resolve('/devices/[name]', { name: devicePath(row.device_name) })}
							aria-label={`${row[col.key]} ${countLabel(col, row[col.key])}`}
						>
							<strong>{row[col.key]}</strong><span>{countLabel(col, row[col.key])}</span>
						</a>{/each}
				</div>
			</article>
		{:else}<p class="banner-empty" role="status">
				{search ? 'No devices match your search.' : 'No devices in the dataset yet.'}
			</p>{/each}
	</div>
	{#if global}
		<div class="list-heading">
			<span>Legacy Global scope</span><span>Move these Functions to named Devices</span>
		</div>
		<div class="device-grid">
			<section class="device-tile global-tile" aria-label="Legacy Global Functions">
				<div class="tile-header">
					<span class="device-icon" role="img" aria-label="Global type" title="Global">
						<Globe size={20} />
					</span>
					<Badge variant="outline">GLOBAL</Badge>
				</div>
				<a class="device-open" href={resolve('/devices/[name]', { name: '_global' })}>
					<div class="tile-name">
						<h2>Legacy Global Functions</h2>
						<ChevronRight size={18} />
					</div>
				</a>
				<div class="tile-counts">
					{#each COUNT_COLUMNS as col (col.key)}<a
							href={resolve('/devices/[name]', { name: '_global' })}
							aria-label={`${global[col.key]} ${countLabel(col, global[col.key])}`}
						>
							<strong>{global[col.key]}</strong><span>{countLabel(col, global[col.key])}</span>
						</a>{/each}
				</div>
			</section>
		</div>
	{/if}
{/if}

<Dialog open={createOpen} onOpenChange={(o) => (createOpen = o)} title="Create device">
	{#if createError}
		<div class="banner-error" role="alert">{createError}</div>
	{/if}
	<form
		onsubmit={(e) => {
			e.preventDefault();
			submitCreate();
		}}
	>
		<div class="field">
			<Label for="device-name">Device name<span class="req-star">*</span></Label>
			<Input id="device-name" bind:value={createName} placeholder="e.g. WIFI_TEST" />
			{#if normalizedName}
				<span class="muted">Will be created as {normalizedName}</span>
			{/if}
		</div>
		<div class="field mt-4">
			<Label for="device-source">Type<span class="req-star">*</span></Label>
			<Select
				id="device-source"
				ariaLabel="Type"
				bind:value={createSource}
				options={sourceOptions}
				disabled={creating}
				required
			/>
		</div>
		<div class="field mt-4">
			<Label for="device-description">Description (Optional)</Label>
			<Textarea
				id="device-description"
				bind:value={createDescription}
				disabled={creating}
				rows={3}
				placeholder="What this device is and when its Functions are used"
			/>
		</div>
		<div class="mt-4 flex justify-end gap-2">
			<Button variant="outline" onclick={() => (createOpen = false)}>Cancel</Button>
			<Button type="submit" disabled={creating || !normalizedName}>
				{creating ? 'Creating…' : 'Create'}
			</Button>
		</div>
	</form>
</Dialog>

<Dialog
	open={editOpen}
	onOpenChange={(next) => {
		if (!renaming) editOpen = next;
	}}
	title={`Edit ${editOriginal}`}
>
	{#if editError}<div class="banner-error" role="alert">{editError}</div>{/if}
	<form
		onsubmit={(event) => {
			event.preventDefault();
			void submitRename();
		}}
	>
		<div class="field">
			<Label for="edit-device-name">Device name<span class="req-star">*</span></Label>
			<Input id="edit-device-name" bind:value={editName} disabled={renaming} />
			{#if normalizedEditName}<span class="muted">Will be saved as {normalizedEditName}</span>{/if}
		</div>
		<div class="field mt-4">
			<Label for="edit-device-source">Type<span class="req-star">*</span></Label>
			<Select
				id="edit-device-source"
				ariaLabel="Type"
				bind:value={editSource}
				options={editSourceOptions}
				disabled={renaming}
			/>
		</div>
		<div class="field mt-4">
			<Label for="edit-device-description">Description (Optional)</Label>
			<Textarea
				id="edit-device-description"
				bind:value={editDescription}
				disabled={renaming}
				rows={3}
				placeholder="What this device is and when its Functions are used"
			/>
		</div>
		<div class="mt-4 flex justify-end gap-2">
			<Button variant="outline" disabled={renaming} onclick={() => (editOpen = false)}>
				Cancel
			</Button>
			<Button type="submit" disabled={renaming || !normalizedEditName || !editDirty}>
				{renaming ? 'Saving...' : 'Save'}
			</Button>
		</div>
	</form>
</Dialog>

<DeviceDeleteDialog bind:open={confirmOpen} deviceName={confirmName} onDeleted={() => void load()} />

<style>
	.directory-tools,
	.tile-header,
	.tile-name,
	.tile-actions {
		display: flex;
		align-items: center;
		gap: 16px;
	}
	.directory-tools {
		position: sticky;
		top: calc(var(--app-chrome-height, 102px) + 8px);
		z-index: 20;
		flex-wrap: wrap;
		padding-bottom: 24px;
		background: var(--background);
	}
	.device-search {
		position: relative;
		flex: 1;
		min-width: 180px;
	}
	.device-search :global(svg) {
		position: absolute;
		left: 12px;
		top: 12px;
		color: var(--muted-foreground);
	}
	.device-search :global(input) {
		padding-left: 36px;
	}
	.list-heading {
		display: flex;
		justify-content: space-between;
		margin: 28px 0 12px;
		color: var(--muted-foreground);
		font-size: 10px;
		font-weight: 760;
		letter-spacing: 0.1em;
		text-transform: uppercase;
	}
	.device-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(238px, 1fr));
		gap: 14px;
	}
	.device-tile {
		display: flex;
		flex-direction: column;
		container-type: inline-size;
		padding: 16px;
		border: 1px solid var(--border);
		border-radius: 14px;
		background: var(--card);
		min-width: 0;
		box-shadow: 0 1px 2px color-mix(in srgb, var(--foreground) 3%, transparent);
		transition:
			border-color 150ms ease,
			box-shadow 150ms ease,
			transform 150ms ease;
	}
	.device-tile:hover,
	.device-tile:focus-within {
		border-color: color-mix(in oklab, var(--device-accent), transparent 54%);
		box-shadow: 0 10px 28px color-mix(in srgb, var(--device-accent) 10%, transparent);
		transform: translateY(-1px);
	}
	.device-open {
		display: block;
		color: var(--foreground);
		margin: 20px 0 18px;
		text-decoration: none;
	}
	.tile-header {
		gap: 10px;
	}
	.device-icon {
		display: grid;
		place-items: center;
		width: 38px;
		height: 38px;
		border: 1px solid color-mix(in oklab, var(--device-accent), transparent 78%);
		border-radius: 10px;
		background: var(--device-soft);
		color: var(--device-accent);
	}
	.tile-actions {
		gap: 4px;
		margin-left: auto;
	}
	.tile-actions :global(button) {
		width: 44px;
		height: 44px;
	}
	.tile-name {
		justify-content: space-between;
		gap: 8px;
	}
	.tile-name :global(svg) {
		flex-shrink: 0;
		color: var(--muted-foreground);
		transition: transform 150ms ease;
	}
	.device-open:hover .tile-name :global(svg) {
		transform: translateX(2px);
		color: var(--foreground);
	}
	h2 {
		font-size: 16px;
		font-weight: 650;
		line-height: 1.4;
		overflow-wrap: anywhere;
	}
	.tile-counts {
		display: grid;
		grid-template-columns: repeat(2, 1fr);
		gap: 7px;
		margin-top: auto;
		padding-top: 14px;
		border-top: 1px solid var(--border);
	}
	@container (min-width: 252px) {
		.tile-counts {
			grid-template-columns: repeat(4, 1fr);
		}
	}
	.tile-counts a {
		display: flex;
		gap: 4px;
		flex-direction: column;
		font-size: 11px;
		min-height: 44px;
		overflow-wrap: break-word;
		text-decoration: none;
		border-radius: 4px;
		padding: 4px;
		transition: background-color 150ms ease;
	}
	.tile-counts a:hover {
		background: var(--muted);
	}
	.tile-counts strong {
		font-size: 17px;
		font-weight: 600;
		font-variant-numeric: tabular-nums;
	}
	.tile-counts span {
		color: var(--muted-foreground);
		text-transform: capitalize;
		overflow-wrap: normal;
	}
	a:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 4px;
	}
	@media (max-width: 680px) {
		.device-grid {
			grid-template-columns: minmax(0, 1fr);
		}
	}
</style>
