<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { formatApiError } from '#lib/client.ts';
	import {
		listReadinessSummary,
		statusLabel,
		type McpReadinessSummaryItem,
		type ReadinessStatus
	} from '#lib/mcp.ts';
	import PageHeader from '#lib/components/docs/PageHeader.svelte';
	import McpReadinessPanel from '#lib/components/McpReadinessPanel.svelte';
	import McpBulkAuditDialog from '#lib/components/McpBulkAuditDialog.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Checkbox from '#lib/components/ui/checkbox.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import SidebarResizeHandle from '#lib/components/ui/sidebar-resize-handle.svelte';
	import { RefreshCw } from '@lucide/svelte';

	const statusOrder: ReadinessStatus[] = ['ready', 'bundle_ready', 'not_ready'];

	let items = $state<McpReadinessSummaryItem[]>([]);
	let counts = $state<Record<ReadinessStatus, number>>({ ready: 0, bundle_ready: 0, not_ready: 0 });
	let loading = $state(true);
	let error = $state('');
	let search = $state('');
	let statusFilter = $state<'' | ReadinessStatus>('');
	let grammarFilter = $state<'' | 'none' | 'raw' | 'named'>('');
	let gapFilter = $state<'' | 'line' | 'bundle'>('');
	let sortKey = $state<'function' | 'device' | 'grammar' | 'issues' | 'keys'>('function');
	let sortDir = $state<'asc' | 'desc'>('asc');
	let pageNumber = $state(1);
	const pageSize = 25;
	let detailId = $state<number | null>(null);
	let checkedIds = $state<number[]>([]);
	let auditor = $state('');
	let dialogOpen = $state(false);
	let splitWidth = $state(0);
	let desiredSidebar = $state<number>();
	const sidebarMin = 390;
	const sidebarMax = $derived(
		Math.max(sidebarMin, Math.min(760, splitWidth ? splitWidth - 574 : 760))
	);
	const sidebarWidth = $derived(
		Math.min(
			sidebarMax,
			Math.max(sidebarMin, desiredSidebar ?? Math.max(390, Math.round((splitWidth - 14) / 2.45)))
		)
	);

	function deviceName(item: McpReadinessSummaryItem) {
		return item.source === 'DLL' ? `DLL${item.interface}` : item.interface;
	}
	function grammarState(item: McpReadinessSummaryItem) {
		return item.grammar_encoding || 'none';
	}
	const filtered = $derived(
		items.filter((item) => {
			const q = search.trim().toLowerCase();
			const haystack =
				`${item.name} ${item.interface} ${item.source} ${deviceName(item)}`.toLowerCase();
			if (q && !haystack.includes(q)) return false;
			if (statusFilter && item.status !== statusFilter) return false;
			if (grammarFilter && grammarState(item) !== grammarFilter) return false;
			if (gapFilter === 'line' && item.unaudited_line_key_count === 0) return false;
			if (gapFilter === 'bundle' && item.unaudited_bundle_key_count === 0) return false;
			return true;
		})
	);
	const sorted = $derived(
		[...filtered].sort((a, b) => {
			const values: Record<typeof sortKey, [string | number, string | number]> = {
				function: [a.name, b.name],
				device: [deviceName(a), deviceName(b)],
				grammar: [grammarState(a), grammarState(b)],
				issues: [
					a.line_issue_count + a.bundle_issue_count,
					b.line_issue_count + b.bundle_issue_count
				],
				keys: [a.unaudited_line_key_count, b.unaudited_line_key_count]
			};
			const [av, bv] = values[sortKey];
			const result =
				typeof av === 'number' && typeof bv === 'number'
					? av - bv
					: String(av).localeCompare(String(bv));
			return sortDir === 'asc' ? result : -result;
		})
	);
	const totalPages = $derived(Math.max(1, Math.ceil(sorted.length / pageSize)));
	const currentPage = $derived(Math.min(pageNumber, totalPages));
	const pageItems = $derived(sorted.slice((currentPage - 1) * pageSize, currentPage * pageSize));
	const selectedRows = $derived(items.filter((item) => checkedIds.includes(item.function_id)));

	async function load() {
		loading = true;
		error = '';
		try {
			const result = await listReadinessSummary();
			items = result.items;
			counts = result.counts;
		} catch (e) {
			error = formatApiError(e);
		} finally {
			loading = false;
		}
	}
	onMount(() => void load());
	function toggleChecked(id: number, checked: boolean) {
		checkedIds = checked ? [...new Set([...checkedIds, id])] : checkedIds.filter((x) => x !== id);
	}
	async function completeBulkAudit() {
		dialogOpen = false;
		checkedIds = [];
		const currentDetail = detailId;
		detailId = null;
		await load();
		await tick();
		detailId = currentDetail;
	}
</script>

<div class="readiness-page">
	<PageHeader
		breadcrumbs={[{ label: 'Review', href: '/review' }, { label: 'MCP readiness' }]}
		eyebrow="Catalog operations"
		title="MCP readiness"
		description="Prioritize grammar and script-key remediation across every Device-owned Function."
	>
		{#snippet actions()}
			<Button variant="outline" onclick={load} disabled={loading}>
				<RefreshCw size={14} /> Refresh
			</Button>
			<Button disabled={checkedIds.length === 0} onclick={() => (dialogOpen = true)}>
				Audit selected keys…
			</Button>
		{/snippet}
	</PageHeader>

	<div class="status-cards" aria-label="Readiness status filters">
		{#each statusOrder as status (status)}
			<button
				type="button"
				class:active={statusFilter === status}
				onclick={() => (statusFilter = statusFilter === status ? '' : status)}
			>
				<strong>{counts[status] ?? 0}</strong>
				<span>{statusLabel[status]}</span>
			</button>
		{/each}
	</div>

	<div class="filters">
		<Input
			bind:value={search}
			aria-label="Search readiness queue"
			placeholder="Search Function, Device, or source"
		/>
		<Select
			bind:value={grammarFilter}
			ariaLabel="Grammar filter"
			searchable={false}
			class="min-w-0"
			options={[
				{ value: '', label: 'All grammar states' },
				{ value: 'none', label: 'none' },
				{ value: 'raw', label: 'raw' },
				{ value: 'named', label: 'named' }
			]}
		/>
		<Select
			bind:value={gapFilter}
			ariaLabel="Key gap filter"
			searchable={false}
			class="min-w-0"
			options={[
				{ value: '', label: 'All key gaps' },
				{ value: 'line', label: 'missing line keys' },
				{ value: 'bundle', label: 'missing bundle keys' }
			]}
		/>
		<Select
			bind:value={sortKey}
			ariaLabel="Sort readiness queue"
			searchable={false}
			class="min-w-0"
			options={[
				{ value: 'function', label: 'Function' },
				{ value: 'device', label: 'Device' },
				{ value: 'grammar', label: 'grammar' },
				{ value: 'issues', label: 'issue counts' },
				{ value: 'keys', label: 'key counts' }
			]}
		/>
		<Button
			variant="outline"
			size="sm"
			onclick={() => (sortDir = sortDir === 'asc' ? 'desc' : 'asc')}
		>
			{sortDir === 'asc' ? 'Ascending' : 'Descending'}
		</Button>
	</div>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<div class="workspace" bind:clientWidth={splitWidth} style:--sidebar-width={`${sidebarWidth}px`}>
		<section class="queue" aria-label="MCP readiness queue">
			{#if loading}
				<p class="empty">Loading readiness catalog…</p>
			{:else if pageItems.length === 0}
				<p class="empty">No Functions match these readiness filters.</p>
			{:else}
				<table>
					<thead>
						<tr>
							<th></th><th>Function</th><th>Grammar</th><th>Status</th><th>Issues</th><th>
								Line keys
							</th><th>Bundle keys</th>
						</tr>
					</thead>
					<tbody>
						{#each pageItems as item (item.function_id)}
							<tr class:active={detailId === item.function_id}>
								<td>
									<Checkbox
										checked={checkedIds.includes(item.function_id)}
										onCheckedChange={(v) => toggleChecked(item.function_id, v === true)}
										aria-label={`Select ${item.name} for bulk key audit`}
									/>
								</td>
								<td>
									<button
										type="button"
										class="function-link"
										onclick={() => (detailId = item.function_id)}
									>
										<strong>{item.name}</strong>
										<span>{deviceName(item)} · {item.source}</span>
									</button>
								</td>
								<td>{grammarState(item)}{item.grammar_scope ? ` / ${item.grammar_scope}` : ''}</td>
								<td><span class={`status ${item.status}`}>{statusLabel[item.status]}</span></td>
								<td>{item.line_issue_count}/{item.bundle_issue_count}</td>
								<td>{item.unaudited_line_key_count}</td>
								<td>{item.unaudited_bundle_key_count}</td>
							</tr>
						{/each}
					</tbody>
				</table>
				<div class="pager">
					<span>{sorted.length} Functions · page {currentPage} of {totalPages}</span>
					<Button
						variant="outline"
						size="sm"
						disabled={currentPage <= 1}
						onclick={() => pageNumber--}
					>
						Previous
					</Button>
					<Button
						variant="outline"
						size="sm"
						disabled={currentPage >= totalPages}
						onclick={() => pageNumber++}
					>
						Next
					</Button>
				</div>
			{/if}
		</section>
		<SidebarResizeHandle
			class="hidden min-[1101px]:block"
			controls="mcp-readiness-detail-sidebar"
			label="Resize MCP readiness detail sidebar"
			side="right"
			width={sidebarWidth}
			min={sidebarMin}
			max={sidebarMax}
			onResize={(width) => (desiredSidebar = width)}
		/>
		<aside
			id="mcp-readiness-detail-sidebar"
			class="detail"
			aria-label="Selected Function readiness detail"
		>
			{#if detailId}
				{#key detailId}
					<McpReadinessPanel fnId={detailId} bind:auditor />
				{/key}
			{:else}
				<p class="empty">Select a Function to inspect readiness.</p>
			{/if}
		</aside>
	</div>
</div>

<McpBulkAuditDialog
	bind:open={dialogOpen}
	selection={selectedRows.map((item) => ({ function_id: item.function_id, label: item.name }))}
	bind:auditor
	oncomplete={completeBulkAudit}
/>

<style>
	.readiness-page {
		display: grid;
		gap: 12px;
		min-width: 0;
	}
	.status-cards {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 8px;
	}
	.status-cards button {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		border: 1px solid var(--border);
		border-radius: 7px;
		background: var(--card);
		padding: 10px 12px;
		text-align: left;
	}
	.status-cards button.active {
		border-color: var(--primary);
		box-shadow: inset 3px 0 0 var(--primary);
	}
	.status-cards strong {
		font-size: 1.2rem;
	}
	.status-cards span {
		color: var(--muted-foreground);
		font-size: 0.8rem;
	}
	.filters {
		display: grid;
		grid-template-columns: minmax(220px, 1fr) repeat(4, max-content);
		gap: 8px;
		align-items: center;
	}
	.workspace {
		display: grid;
		grid-template-columns: minmax(560px, 1fr) 14px var(--sidebar-width, 390px);
		row-gap: 14px;
		align-items: start;
		min-width: 0;
	}
	.queue,
	.detail {
		min-width: 0;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
	}
	.queue {
		overflow-x: auto;
	}
	table {
		width: 100%;
		border-collapse: collapse;
		font-size: 0.8rem;
	}
	th,
	td {
		border-bottom: 1px solid var(--border);
		padding: 7px 8px;
		text-align: left;
		vertical-align: middle;
	}
	th {
		color: var(--muted-foreground);
		font-size: 0.7rem;
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}
	tr.active {
		background: color-mix(in srgb, var(--primary) 7%, transparent);
	}
	.function-link {
		display: grid;
		gap: 2px;
		min-width: 150px;
		border: 0;
		background: transparent;
		padding: 0;
		color: inherit;
		text-align: left;
		cursor: pointer;
	}
	.function-link strong {
		color: var(--primary);
	}
	.function-link span {
		color: var(--muted-foreground);
		font-size: 0.72rem;
	}
	.status {
		white-space: nowrap;
		font-weight: 600;
	}
	.status.ready {
		color: var(--success, #15803d);
	}
	.status.bundle_ready {
		color: var(--warning, #a16207);
	}
	.status.not_ready {
		color: var(--destructive);
	}
	.pager {
		display: flex;
		align-items: center;
		justify-content: flex-end;
		gap: 8px;
		padding: 8px;
	}
	.pager span {
		margin-right: auto;
		color: var(--muted-foreground);
		font-size: 0.78rem;
	}
	.detail {
		max-height: calc(100dvh - 180px);
		overflow: auto;
		padding: 12px;
	}
	.empty {
		margin: 0;
		padding: 24px;
		color: var(--muted-foreground);
		text-align: center;
	}
	.error {
		color: var(--destructive);
	}
	@media (max-width: 1100px) {
		.workspace {
			grid-template-columns: minmax(0, 1fr);
		}
		.detail {
			max-height: none;
		}
	}
	@media (max-width: 700px) {
		.status-cards,
		.filters {
			grid-template-columns: minmax(0, 1fr);
		}
		.workspace {
			display: block;
		}
		.detail {
			margin-top: 12px;
		}
	}
</style>
