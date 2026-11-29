<script lang="ts">
	import { Plus, RefreshCw, Search } from '@lucide/svelte';
	import type { DefinitionKind } from '#lib/definitions.ts';
	import type { DeviceDefinitionSection } from '#lib/device-definition-section.svelte.ts';
	import Badge from '#lib/components/ui/badge.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import DeviceDefinitionDetail from '#lib/components/DeviceDefinitionDetail.svelte';
	import DefinitionDialog from '#lib/components/DefinitionDialog.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import SortHead from '#lib/components/SortHead.svelte';
	import {
		Table,
		TableHeader,
		TableBody,
		TableRow,
		TableCell
	} from '#lib/components/ui/table/index.ts';

	// The Parameters or Criteria tab of a device page: the Scoped table and
	// the muted Resolved-from-Global table sharing one sort, with search,
	// paging, the detail pane and the shared dictionary dialog prefilled and
	// locked to the device in context (ticket 05). All state lives in the
	// DeviceDefinitionSection instance so it survives the tab unmounting.
	let { section, device }: { section: DeviceDefinitionSection; device: string } = $props();

	const noun = $derived(section.kind === 'parameters' ? 'parameter' : 'criteria');
	const title = $derived(
		section.kind === 'parameters' ? 'Parameter definitions' : 'Criteria definitions'
	);
	const definitionKind: DefinitionKind = $derived(
		section.kind === 'parameters' ? 'parameter-definitions' : 'criteria-definitions'
	);

	let dialogOpen = $state(false);

	function selectDefinitionFromRow(event: MouseEvent, id: number) {
		if (event.target instanceof Element && event.target.closest('button, a')) return;
		void section.selectDefinition(id);
	}

	function label(deviceName: string): string {
		return deviceName === '' ? '(Global)' : deviceName;
	}
</script>

<div class="definition-browser">
	<div class="definition-tables">
		{#if section.error}
			<div class="px-4">
				<div class="banner-error" role="alert">
					{section.error}<Button size="sm" variant="outline" onclick={() => section.load()}
						><RefreshCw size={16} /> Retry {section.kind}</Button
					>
				</div>
			</div>
		{/if}
		<div class="section-toolbar">
			<div class="section-title">
				<h2>{title}</h2>
				<p>
					{section.total}
					{noun} definition{section.total === 1 ? '' : 's'} scoped to {label(device)}, plus {section.globalTotal}
					resolved from Global.
				</p>
			</div>
			<div class="section-actions">
				<div class="section-search">
					<Search size={16} /><Input
						value={section.search}
						oninput={(event) => section.setSearch(event.currentTarget.value)}
						aria-label={`Search ${noun} definitions`}
						placeholder="Search name, type or value"
					/>
				</div>
				<Button onclick={() => (dialogOpen = true)}
					><Plus data-icon="inline-start" /> Add {noun} definition</Button
				>
			</div>
		</div>
		<h3 class="group-heading">
			Scoped <span class="group-count">{section.scopedView.length}</span>
		</h3>
		<Table class="border-0">
			<TableHeader>
				<TableRow>
					<SortHead
						label="Name"
						col="name"
						active={section.sortKey}
						dir={section.sortDir}
						onclick={() => section.applySort('name')}
					/>
					<SortHead
						label="Type"
						col="type"
						active={section.sortKey}
						dir={section.sortDir}
						onclick={() => section.applySort('type')}
					/>
					<SortHead
						label="Cardinality"
						col="cardinality"
						active={section.sortKey}
						dir={section.sortDir}
						onclick={() => section.applySort('cardinality')}
					/>
					<SortHead
						label="Allowed values"
						col="allowed_values"
						active={section.sortKey}
						dir={section.sortDir}
						onclick={() => section.applySort('allowed_values')}
					/>
					<SortHead
						label="Default"
						col="default_value"
						active={section.sortKey}
						dir={section.sortDir}
						onclick={() => section.applySort('default_value')}
					/>
					<SortHead
						label="Pattern"
						col="value_pattern"
						active={section.sortKey}
						dir={section.sortDir}
						onclick={() => section.applySort('value_pattern')}
					/>
				</TableRow>
			</TableHeader>
			<TableBody>
				{#each section.scopedView as d (d.id)}
					<TableRow
						class="cursor-pointer"
						data-selected={section.selected?.id === d.id}
						onclick={(event) => selectDefinitionFromRow(event, d.id)}
					>
						<TableCell class="font-medium"
							><button
								class="definition-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
								aria-label={`Inspect ${d.name} (${d.device_name || 'Global'})`}
								onclick={() => {
									void section.selectDefinition(d.id);
								}}>{d.name}</button
							></TableCell
						>
						<TableCell><Badge>{d.type}</Badge></TableCell>
						<TableCell>{d.cardinality}</TableCell>
						<TableCell class="font-mono text-xs">{d.allowed_values}</TableCell>
						<TableCell class="font-mono text-xs">{d.default_value}</TableCell>
						<TableCell class="font-mono text-xs">{d.value_pattern}</TableCell>
					</TableRow>
				{:else}
					<TableRow>
						<TableCell colspan={6} class="banner-empty text-center" aria-live="polite">
							{section.loading
								? 'Loading…'
								: section.term
									? 'No scoped definitions match your search.'
									: 'No definitions scoped to this device.'}
						</TableCell>
					</TableRow>
				{/each}
			</TableBody>
		</Table>
		{#if section.globalView.length > 0}
			<h3 class="group-heading global">
				Resolved from Global <span class="group-count">{section.globalView.length}</span>
			</h3>
			<Table class="text-muted-foreground border-0">
				<TableHeader>
					<TableRow>
						<SortHead
							label="Name"
							col="name"
							active={section.sortKey}
							dir={section.sortDir}
							onclick={() => section.applySort('name')}
						/>
						<SortHead
							label="Type"
							col="type"
							active={section.sortKey}
							dir={section.sortDir}
							onclick={() => section.applySort('type')}
						/>
						<SortHead
							label="Cardinality"
							col="cardinality"
							active={section.sortKey}
							dir={section.sortDir}
							onclick={() => section.applySort('cardinality')}
						/>
						<SortHead
							label="Allowed values"
							col="allowed_values"
							active={section.sortKey}
							dir={section.sortDir}
							onclick={() => section.applySort('allowed_values')}
						/>
						<SortHead
							label="Default"
							col="default_value"
							active={section.sortKey}
							dir={section.sortDir}
							onclick={() => section.applySort('default_value')}
						/>
						<SortHead
							label="Pattern"
							col="value_pattern"
							active={section.sortKey}
							dir={section.sortDir}
							onclick={() => section.applySort('value_pattern')}
						/>
					</TableRow>
				</TableHeader>
				<TableBody>
					{#each section.globalView as d (d.id)}
						<TableRow
							class="cursor-pointer"
							data-selected={section.selected?.id === d.id}
							onclick={(event) => selectDefinitionFromRow(event, d.id)}
						>
							<TableCell class="font-medium"
								><button
									class="definition-choice focus-visible:ring-ring focus-visible:ring-2 focus-visible:outline-none"
									aria-label={`Inspect ${d.name} (${d.device_name || 'Global'})`}
									onclick={() => {
										void section.selectDefinition(d.id);
									}}>{d.name}</button
								></TableCell
							>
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
			bind:page={section.currentPage}
			total={section.total}
			bind:pageSize={section.pageSize}
			onPageChange={() => section.cancelBookmarkRestore()}
			onPageSizeChange={() => section.cancelBookmarkRestore()}
		/>
	</div>
	<div class="definition-pane">
		{#if section.selected && !section.loading && !section.error}{#key `${device}/${section.kind}/${section.selected.id}`}<DeviceDefinitionDetail
					definition={section.selected}
					kind={definitionKind}
					{device}
					onChanged={(row) => section.refreshDefinitions(row)}
				/>{/key}
		{:else if !section.loading}<p class="banner-empty" role="status">
				Select a {noun} definition.
			</p>{/if}
	</div>
</div>

<DefinitionDialog
	bind:open={dialogOpen}
	kind={definitionKind}
	{title}
	prefillDevice={device}
	lockDevice
	onsaved={(row) => section.refreshDefinitions(row)}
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
	.section-title {
		min-width: 0;
		flex: 1 1 240px;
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
	.definition-tables > :global(table),
	.group-heading {
		flex-shrink: 0;
	}
	.definition-tables :global(tr[data-selected='true']) {
		background: var(--device-soft);
		box-shadow: inset 3px 0 var(--device-accent);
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
</style>
