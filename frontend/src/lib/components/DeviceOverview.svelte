<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { toast } from 'svelte-sonner';
	import {
		deviceHref,
		renameDevice,
		type DeviceFunctionsResult,
		type DeviceSource,
		type RegisteredDevice
	} from '#lib/devices.ts';
	import { formatApiError } from '#lib/client.ts';
	import Breadcrumbs from '#lib/components/docs/Breadcrumbs.svelte';
	import type { BreadcrumbItem } from '#lib/docs-navigation.ts';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.ts';
	import DeviceDeleteDialog from '#lib/components/DeviceDeleteDialog.svelte';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Label from '#lib/components/ui/label.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import { ArrowUpDown, Blocks, ChevronRight, CircuitBoard, Pencil, Plus, Search, Trash2 } from '@lucide/svelte';

	// Device home: full-width onboarding surface shown while no Function is
	// selected. The card grid reuses the page's server-side search/pagination;
	// clicking a card deep-links into the master-detail workspace.
	let {
		deviceName,
		deviceLabel,
		deviceType = '',
		breadcrumbs = [],
		registered,
		result,
		loading,
		error,
		search = $bindable(''),
		currentPage = $bindable(1),
		pageSize = $bindable(50),
		sortBy = $bindable('default'),
		onSelect,
		onChanged,
		onCreate
	}: {
		deviceName: string;
		deviceLabel: string;
		deviceType?: string;
		breadcrumbs?: BreadcrumbItem[];
		registered: RegisteredDevice | null;
		result: DeviceFunctionsResult | null;
		loading: boolean;
		error: string;
		search?: string;
		currentPage?: number;
		pageSize?: number;
		sortBy?: 'default' | 'updated';
		onSelect: (id: number) => void;
		onChanged: () => void;
		onCreate?: () => void;
	} = $props();

	const isGlobal = $derived(deviceName === '');
	const totalFunctions = $derived(result?.total ?? 0);
	const sortLabel = $derived(sortBy === 'updated' ? 'Latest Update' : 'Default');

	function updatedLabel(updatedAt: string): string {
		const updated = new Date(updatedAt);
		if (Number.isNaN(updated.getTime())) return updatedAt;
		const days = Math.floor((Date.now() - updated.getTime()) / 86400000);
		if (days <= 0) return 'updated today';
		if (days === 1) return 'updated yesterday';
		if (days < 14) return `updated ${days} days ago`;
		return `updated ${updated.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })}`;
	}

	// ---- edit dialog -----------------------------------------------------------
	let editOpen = $state(false);
	let editName = $state('');
	let editDescription = $state('');
	let editSource = $state<DeviceSource | ''>('');
	let editInitialSource = $state<DeviceSource | ''>('');
	let editError = $state('');
	let saving = $state(false);
	const normalizedEditName = $derived(editName.trim().toUpperCase());
	// Type prefill prefers the registered type, then the directory-derived
	// type when it is a single unambiguous source.
	const editTypeOptions: { value: DeviceSource | ''; label: string; disabled?: boolean }[] = [
		{ value: '', label: 'Unassigned', disabled: true },
		{ value: 'BUILT-IN', label: 'BUILT-IN' },
		{ value: 'DLL', label: 'DLL' }
	];

	function openEdit() {
		editName = deviceName;
		editDescription = registered?.description ?? '';
		const derived =
			registered?.source ?? (deviceType === 'BUILT-IN' || deviceType === 'DLL' ? deviceType : 'BUILT-IN');
		editSource = derived;
		editInitialSource = derived;
		editError = '';
		editOpen = true;
	}

	async function submitEdit() {
		if (saving) return;
		saving = true;
		editError = '';
		try {
			const text = editDescription.trim();
			// Unregistered devices only gain a registry row when the operator
			// actually writes a description; a blank untouched field must not
			// register the device as a side effect.
			const description = registered || text ? text : undefined;
			if (!editSource) {
				editError = 'Type is required';
				saving = false;
				return;
			}
			const source = editSource !== editInitialSource && editSource ? editSource : undefined;
			await renameDevice(deviceName, editName, description, source);
			toast.success('Device saved');
			editOpen = false;
			if (normalizedEditName && normalizedEditName !== deviceName) {
				// eslint-disable-next-line svelte/no-navigation-without-resolve -- deviceHref already percent-encodes the dynamic registry name
				await goto(deviceHref(normalizedEditName));
			}
			onChanged();
		} catch (cause) {
			editError = formatApiError(cause);
		} finally {
			saving = false;
		}
	}

	// ---- delete ----------------------------------------------------------------
	let deleteOpen = $state(false);

	async function afterDelete() {
		await goto(resolve('/'));
	}
</script>

<section class="device-overview">
	<header class="overview-head">
		<div class="identity">
			{#if breadcrumbs.length}<div class="overview-breadcrumbs"><Breadcrumbs items={breadcrumbs} /></div>{/if}
			<h1>{deviceLabel}</h1>
			{#if registered?.description}
				<p class="device-description">{registered.description}</p>
			{:else if !isGlobal}
				<p class="device-description empty">No device description recorded.</p>
			{/if}
			<p class="device-stats">
				{totalFunctions} function{totalFunctions === 1 ? '' : 's'}
				{#if registered?.source} · {registered.source}{/if}
			</p>
		</div>
		<div class="head-actions">
			{#if onCreate}<Button size="sm" onclick={onCreate}><Plus size={14} /> New Function</Button>{/if}
			{#if !isGlobal}
				<Button variant="outline" size="sm" onclick={openEdit}>
					<Pencil size={14} /> Edit
				</Button>
				<Button variant="outline" size="sm" onclick={() => (deleteOpen = true)}>
					<Trash2 size={14} /> Delete
				</Button>
			{/if}
		</div>
	</header>

	<div class="overview-tools">
		<label class="overview-search">
			<Search size={14} class="search-icon" />
			<Input
				bind:value={search}
				class="search-input"
				oninput={() => (currentPage = 1)}
				placeholder="Filter functions"
				aria-label="Filter functions"
			/>
		</label>
		<DropdownMenu.Root>
			<DropdownMenu.Trigger>
				{#snippet child({ props })}<Button
						{...props}
						variant={sortBy === 'default' ? 'outline' : 'default'}
						class="h-8 w-8 px-0"
						aria-label={`Sort functions: ${sortLabel}`}
						title={`Sort: ${sortLabel}`}
					>
						<ArrowUpDown size={14} />
					</Button>{/snippet}
			</DropdownMenu.Trigger>
			<DropdownMenu.Content align="end" class="w-44">
				<DropdownMenu.RadioGroup
					value={sortBy}
					onValueChange={(next) => {
						if (next === 'default' || next === 'updated') sortBy = next;
					}}
				>
					<DropdownMenu.RadioItem value="default" closeOnSelect>Default</DropdownMenu.RadioItem>
					<DropdownMenu.RadioItem value="updated" closeOnSelect>Latest Update</DropdownMenu.RadioItem>
				</DropdownMenu.RadioGroup>
			</DropdownMenu.Content>
		</DropdownMenu.Root>
	</div>

	{#if loading}
		<p class="muted">Loading…</p>
	{:else if error}
		<p class="error">{error}</p>
	{:else}
		<div class="overview-grid">
			{#each result?.items ?? [] as row (row.id)}
				<button class="overview-card" onclick={() => onSelect(row.id)}>
					<span class="card-header">
						<span class="fn-icon" role="img" aria-label={`${row.source} type`} title={row.source}>
							{#if row.source === 'BUILT-IN'}<CircuitBoard size={18} />
							{:else}<Blocks size={18} />{/if}
						</span>
						<Badge variant="outline">{row.source}</Badge>
					</span>
					<span class="card-name-row">
						<span class="card-name">{row.name}</span>
						<ChevronRight size={16} />
					</span>
					{#if row.description}<span class="card-desc">{row.description}</span>{/if}
					<span class="card-footer">
						<span class="overview-card-updated" title={row.updated_at}>
							{updatedLabel(row.updated_at)}
						</span>
						{#if row.category}<span class="card-category">{row.category}</span>{/if}
					</span>
				</button>
			{:else}
				<div class="empty-list">No Functions match.</div>
			{/each}
		</div>
		{#if totalFunctions > pageSize}
			<Pagination
				variant="rail"
				bind:page={currentPage}
				total={totalFunctions}
				bind:pageSize
				pageSizeOptions={[25, 50, 100]}
			/>
		{/if}
	{/if}
</section>

<Dialog
	open={editOpen}
	onOpenChange={(next) => {
		if (!saving) editOpen = next;
	}}
	title={`Edit ${deviceName}`}
>
	{#if editError}<div class="banner-error" role="alert">{editError}</div>{/if}
	<form
		onsubmit={(event) => {
			event.preventDefault();
			void submitEdit();
		}}
	>
		<div class="field">
			<Label for="overview-edit-name">Device name<span class="req-star">*</span></Label>
			<Input id="overview-edit-name" bind:value={editName} disabled={saving} />
			{#if normalizedEditName}<span class="muted">Will be saved as {normalizedEditName}</span>{/if}
		</div>
		<div class="field mt-4">
			<Label for="overview-edit-source">Type<span class="req-star">*</span></Label>
			<Select
				id="overview-edit-source"
				ariaLabel="Type"
				bind:value={editSource}
				options={editTypeOptions}
				disabled={saving}
			/>
		</div>
		<div class="field mt-4">
			<Label for="overview-edit-description">Description (Optional)</Label>
			<Textarea
				id="overview-edit-description"
				bind:value={editDescription}
				disabled={saving}
				rows={3}
				placeholder="What this device is and when its Functions are used"
			/>
		</div>
		<div class="mt-4 flex justify-end gap-2">
			<Button variant="outline" disabled={saving} onclick={() => (editOpen = false)}>
				Cancel
			</Button>
			<Button type="submit" disabled={saving || !normalizedEditName}>
				{saving ? 'Saving...' : 'Save'}
			</Button>
		</div>
	</form>
</Dialog>

<DeviceDeleteDialog bind:open={deleteOpen} {deviceName} onDeleted={() => void afterDelete()} />

<style>
	.device-overview {
		min-width: 0;
		padding: 18px 22px 28px;
		overflow: auto;
	}
	.overview-head {
		display: flex;
		justify-content: space-between;
		gap: 16px;
		margin-bottom: 16px;
	}
	.identity {
		min-width: 0;
	}
	h1 {
		margin: 0 0 6px;
		font-size: 30px;
		letter-spacing: -0.04em;
		overflow-wrap: anywhere;
	}
	.device-description {
		max-width: 720px;
		margin: 0 0 6px;
		color: var(--muted-foreground);
		font-size: 13px;
		line-height: 1.55;
	}
	.device-description.empty {
		font-style: italic;
		opacity: 0.75;
	}
	.device-stats {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 11px;
		text-transform: uppercase;
		letter-spacing: 0.08em;
	}
	.head-actions {
		display: flex;
		gap: 7px;
		align-items: start;
	}
	.overview-breadcrumbs {
		margin-bottom: 4px;
	}
	.overview-tools {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-bottom: 16px;
	}
	.overview-search {
		position: relative;
		display: block;
		flex: 1;
		color: var(--muted-foreground);
	}
	.overview-search :global(.search-icon) {
		position: absolute;
		top: 50%;
		left: 9px;
		transform: translateY(-50%);
		pointer-events: none;
	}
	.overview-search :global(.search-input) {
		padding-left: 28px;
	}
	.overview-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
		gap: 12px;
	}
	.overview-card {
		display: flex;
		flex-direction: column;
		gap: 6px;
		min-height: 118px;
		padding: 16px;
		border: 1px solid var(--border);
		border-radius: 14px;
		background: var(--card);
		color: var(--foreground);
		text-align: left;
		cursor: pointer;
		box-shadow: 0 1px 2px color-mix(in srgb, var(--foreground) 3%, transparent);
		transition:
			border-color 150ms ease,
			box-shadow 150ms ease,
			transform 150ms ease;
	}
	.overview-card:hover,
	.overview-card:focus-visible {
		border-color: color-mix(in oklab, var(--device-accent), transparent 54%);
		box-shadow: 0 10px 28px color-mix(in srgb, var(--device-accent) 10%, transparent);
		transform: translateY(-1px);
	}
	.card-header {
		display: flex;
		align-items: center;
		gap: 10px;
		margin-bottom: 8px;
	}
	.fn-icon {
		display: grid;
		place-items: center;
		width: 32px;
		height: 32px;
		border: 1px solid color-mix(in oklab, var(--device-accent), transparent 78%);
		border-radius: 9px;
		background: var(--device-soft);
		color: var(--device-accent);
	}
	.card-name-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	.card-name-row :global(svg) {
		flex-shrink: 0;
		color: var(--muted-foreground);
		transition:
			transform 150ms ease,
			color 150ms ease;
	}
	.overview-card:hover .card-name-row :global(svg) {
		transform: translateX(2px);
		color: var(--foreground);
	}
	.card-name {
		font-size: 14px;
		font-weight: 650;
		line-height: 1.4;
		overflow-wrap: anywhere;
	}
	.card-desc {
		display: -webkit-box;
		overflow: hidden;
		color: var(--muted-foreground);
		font-size: 12px;
		line-height: 1.5;
		line-clamp: 2;
		-webkit-line-clamp: 2;
		-webkit-box-orient: vertical;
	}
	.card-footer {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		margin-top: auto;
		padding-top: 10px;
		border-top: 1px solid var(--border);
	}
	.overview-card-updated {
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.card-category {
		color: var(--muted-foreground);
		font-size: 11px;
		text-transform: capitalize;
	}
	.empty-list {
		grid-column: 1 / -1;
		padding: 28px;
		border: 1px dashed var(--border);
		border-radius: 12px;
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
	@media (max-width: 920px) {
		.device-overview {
			padding: 14px;
		}
		.overview-head {
			display: grid;
		}
		.head-actions {
			justify-content: start;
		}
	}
</style>
