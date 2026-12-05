<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { formatApiError } from '#lib/client.ts';
	import {
		createFunctionField,
		deleteFunctionField,
		listFunctionFields,
		updateFunctionField,
		type FieldKind,
		type FunctionField,
		type FunctionFieldInput
	} from '#lib/function-fields.ts';
	import FieldDialog from '#lib/components/FieldDialog.svelte';
	import FunctionReferenceSection from '#lib/components/FunctionReferenceSection.svelte';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import {
		Table,
		TableBody,
		TableCell,
		TableHead,
		TableHeader,
		TableRow
	} from '#lib/components/ui/table/index.ts';
	import { Plus, Pencil, Trash2, ArrowUpDown, ArrowUp, ArrowDown } from '@lucide/svelte';

	let {
		fnId,
		kind,
		highlighted = ''
	}: { fnId: number; kind: FieldKind; highlighted?: string } = $props();
	let fields = $state<FunctionField[]>([]);
	let error = $state('');
	let loading = $state(true);
	let dialogOpen = $state(false);
	let editing = $state<FunctionField | null>(null);
	let expanded = $state(true);
	let viewing = $state<FunctionField | null>(null);
	let viewTrigger: HTMLButtonElement | null = null;
	type SortKey = 'position' | 'name' | 'type' | 'description' | 'required';
	type SortDirection = 'ascending' | 'descending';
	const collator = new Intl.Collator('en', { sensitivity: 'base', numeric: true });
	let sort = $state<{ key: SortKey; direction: SortDirection } | null>(null);
	let pageSize = $state(10);
	let pageChoice = $state<{ target: string; number: number }>();

	const title = $derived(kind === 'parameters' ? 'Parameters' : 'Criteria');
	const kindLabel = $derived(kind === 'parameters' ? 'Parameter' : 'Criteria');
	const sectionDescription = $derived(
		kind === 'parameters'
			? 'Inputs owned by this Function.'
			: 'Acceptance criteria owned by this Function.'
	);
	const sortedFields = $derived([...fields].sort(compareFields));
	const lastPage = $derived(Math.max(1, Math.ceil(sortedFields.length / pageSize)));
	const highlightIndex = $derived(highlighted ? sortedFields.findIndex(matchesHighlight) : -1);
	const linkPage = $derived(highlightIndex < 0 ? 1 : Math.floor(highlightIndex / pageSize) + 1);
	const page = $derived(
		Math.min(lastPage, pageChoice?.target === highlighted ? pageChoice.number : linkPage)
	);
	const visibleFields = $derived(sortedFields.slice((page - 1) * pageSize, page * pageSize));

	async function load() {
		loading = true;
		error = '';
		try {
			const loadedFields = (await listFunctionFields(fnId, kind)).items;
			fields = loadedFields;
			if (pageChoice?.target === highlighted) {
				const refreshedLastPage = Math.max(1, Math.ceil(loadedFields.length / pageSize));
				if (pageChoice.number > refreshedLastPage) {
					pageChoice = { target: highlighted, number: refreshedLastPage };
				}
			}
		} catch (e) {
			error = formatApiError(e);
		} finally {
			loading = false;
		}
	}
	$effect(() => {
		const id = fnId;
		const k = kind;
		untrack(() => {
			void id;
			void k;
			void load();
		});
	});
	function openCreate() {
		editing = null;
		expanded = true;
		dialogOpen = true;
	}
	function openEdit(field: FunctionField) {
		editing = field;
		expanded = true;
		dialogOpen = true;
	}
	async function submit(body: FunctionFieldInput) {
		if (editing) await updateFunctionField(fnId, kind, editing.id, body);
		else await createFunctionField(fnId, kind, body);
		toast.success(`${kindLabel} saved`);
		await load();
	}
	async function remove(field: FunctionField) {
		if (!confirm(`Delete ${field.name}?`)) return;
		try {
			await deleteFunctionField(fnId, kind, field.id);
			toast.success('Deleted');
			await load();
		} catch (e) {
			toast.error(formatApiError(e));
		}
	}
	function setPage(number: number) {
		pageChoice = { target: highlighted, number };
	}
	function setSort(key: SortKey) {
		sort =
			sort?.key !== key
				? { key, direction: 'ascending' }
				: sort.direction === 'ascending'
					? { key, direction: 'descending' }
					: null;
		setPage(1);
	}
	function compareFields(a: FunctionField, b: FunctionField): number {
		const { key, direction }: { key: SortKey; direction: SortDirection } = sort ?? {
			key: 'position',
			direction: 'ascending'
		};
		let order: number;
		switch (key) {
			case 'position':
				if (a.position == null && b.position != null) return 1;
				if (b.position == null && a.position != null) return -1;
				order = (a.position ?? 0) - (b.position ?? 0);
				break;
			case 'required':
				order = Number(a.required) - Number(b.required);
				break;
			default:
				order = collator.compare(a[key], b[key]);
		}
		return (
			(direction === 'ascending' ? order : -order) ||
			collator.compare(a.name, b.name) ||
			a.id - b.id
		);
	}
	function matchesHighlight(field: FunctionField): boolean {
		return highlighted !== '' && (String(field.id) === highlighted || field.name === highlighted);
	}
	function rowClass(field: FunctionField): string {
		return ['field-row', matchesHighlight(field) ? 'highlighted' : ''].filter(Boolean).join(' ');
	}
	function view(field: FunctionField, trigger: HTMLButtonElement | null) {
		viewTrigger = trigger;
		viewing = field;
	}
	function rowClick(event: MouseEvent, field: FunctionField) {
		if (event.target instanceof Element && event.target.closest('button, .actions-column')) return;
		const row = event.currentTarget;
		view(
			field,
			row instanceof HTMLTableRowElement
				? row.querySelector<HTMLButtonElement>('[data-field-view]')
				: null
		);
	}
	function fallback(value: string | number | null | undefined): string | number {
		return value ?? '—';
	}
	function textFallback(value: string | null | undefined): string {
		return value || '—';
	}
	$effect(() => {
		if (!highlighted || loading || !expanded) return;
		const row = visibleFields.find(matchesHighlight);
		if (!row) return;
		document.getElementById(`${kind}-${row.id}`)?.scrollIntoView({ block: 'center' });
	});
</script>

{#snippet sortHeader(key: SortKey, label: string, className = '')}
	<TableHead
		scope="col"
		class={className}
		aria-sort={key === sort?.key ? sort.direction : undefined}
	>
		<button type="button" class="sort-trigger" onclick={() => setSort(key)}>
			{label}
			{#if key !== sort?.key}<ArrowUpDown size={13} aria-hidden="true" />
			{:else if sort.direction === 'ascending'}<ArrowUp size={13} aria-hidden="true" />
			{:else}<ArrowDown size={13} aria-hidden="true" />{/if}
		</button>
	</TableHead>
{/snippet}

{#snippet addAction()}
	<Button size="sm" onclick={openCreate}>
		<Plus size={14} /> Add {kind === 'parameters' ? 'parameter' : 'criteria'}
	</Button>
{/snippet}

<FunctionReferenceSection
	{title}
	count={fields.length}
	description={sectionDescription}
	actions={addAction}
	bind:expanded
	flush
>
	{#if loading}<p class="state">Loading…</p>{:else if error}<p class="error">
			{error}
		</p>{:else if fields.length === 0}
		<div class="empty">
			<strong>No {title.toLowerCase()} yet.</strong><span>
				Add the first field owned by this Function.
			</span>
		</div>
	{:else}
		<div class="table-scroll">
			<Table aria-label={title} class="function-fields-table">
				<TableHeader>
					<TableRow>
						{@render sortHeader('position', 'Position', 'position-column')}
						{@render sortHeader('name', 'Name', 'name-column')}
						{@render sortHeader('type', 'Type', 'type-column')}
						{@render sortHeader('required', 'Status', 'status-column')}
						{@render sortHeader('description', 'Description', 'description-column')}
						<TableHead class="actions-column text-right">Actions</TableHead>
					</TableRow>
				</TableHeader>
				<TableBody>
					{#each visibleFields as field (field.id)}
						<TableRow
							id={`${kind}-${field.id}`}
							class={rowClass(field)}
							onclick={(event) => rowClick(event, field)}
						>
							<TableCell class="position-column text-muted-foreground">
								{fallback(field.position)}
							</TableCell>
							<TableCell class="name-column">
								<button
									type="button"
									class="field-name"
									data-field-view
									aria-haspopup="dialog"
									onclick={(event) => view(field, event.currentTarget)}
								>
									<span>{field.name}</span>
								</button>
							</TableCell>
							<TableCell class="type-column">
								<span class="type-summary">{textFallback(field.type)}</span>
								{#if field.unit}<span class="unit">{field.unit}</span>{/if}
							</TableCell>
							<TableCell class="status-column">
								<Badge variant={field.required ? 'default' : 'outline'}>
									{field.required ? 'Required' : 'Optional'}
								</Badge>
							</TableCell>
							<TableCell class="description-column">
								<div class="description">{field.description || 'No description'}</div>
							</TableCell>
							<TableCell class="actions-column text-right">
								<div class="row-actions">
									<Button
										variant="ghost"
										size="icon"
										class="hover:bg-primary/10 hover:text-primary focus-visible:text-primary"
										aria-label={`Edit ${field.name}`}
										title={`Edit ${field.name}`}
										onclick={() => openEdit(field)}
									>
										<Pencil size={15} />
									</Button><Button
										variant="ghost"
										size="icon"
										class="hover:bg-destructive/10 hover:text-destructive focus-visible:text-destructive"
										aria-label={`Delete ${field.name}`}
										title={`Delete ${field.name}`}
										onclick={() => void remove(field)}
									>
										<Trash2 size={15} />
									</Button>
								</div>
							</TableCell>
						</TableRow>
					{/each}
				</TableBody>
			</Table>
		</div>
		<div class="table-footer">
			<Pagination
				class="mt-0"
				variant="split"
				bind:page={() => page, setPage}
				total={fields.length}
				bind:pageSize
				pageSizeOptions={[5, 10, 20, 50]}
				pageSizeLabel={`${title} rows per page`}
			/>
		</div>
	{/if}
</FunctionReferenceSection>

{#if dialogOpen}<FieldDialog
		open={dialogOpen}
		kindLabel={kind === 'parameters' ? 'parameter' : 'criteria'}
		field={editing}
		{fields}
		onClose={() => (dialogOpen = false)}
		onSubmit={submit}
	/>{/if}

<Dialog
	open={viewing !== null}
	onOpenChange={(next) => {
		if (!next) viewing = null;
	}}
	title={kind === 'parameters' ? 'Parameter details' : 'Criteria details'}
	onCloseAutoFocus={(event) => {
		if (!viewTrigger?.isConnected) return;
		event.preventDefault();
		viewTrigger.focus();
	}}
>
	{#if viewing}
		<div class="view-heading">
			<div class="view-name">
				<strong>{viewing.name}</strong><Badge variant={viewing.required ? 'default' : 'outline'}>
					{viewing.required ? 'Required' : 'Optional'}
				</Badge>
			</div>
			<h3>Description</h3>
			<p>{viewing.description || 'No description recorded.'}</p>
		</div>
		<section class="view-group">
			<h3>Definition</h3>
			<dl class="definition-grid">
				<div>
					<dt>Position</dt>
					<dd>{viewing.position ?? 'Not set'}</dd>
				</div>
				<div>
					<dt>Type</dt>
					<dd>{viewing.type.trim() || 'Not set'}</dd>
				</div>
				<div>
					<dt>Unit</dt>
					<dd>{viewing.unit.trim() || 'Not set'}</dd>
				</div>
				<div>
					<dt>Cardinality</dt>
					<dd>{viewing.cardinality.trim() || 'Not set'}</dd>
				</div>
			</dl>
		</section>
		<section class="view-group">
			<h3>Values & constraints</h3>
			<dl class="constraint-list">
				<div>
					<dt>Default value</dt>
					<dd>
						{#if viewing.default_value !== null && viewing.default_value !== ''}<code>
								{viewing.default_value}
							</code>{:else}<span>Not set</span>{/if}
					</dd>
				</div>
				<div>
					<dt>Allowed values</dt>
					<dd>
						{#if viewing.allowed_values.trim()}<code>{viewing.allowed_values}</code>{:else}<span>
								None listed
							</span>{/if}
					</dd>
				</div>
				<div>
					<dt>Value pattern</dt>
					<dd>
						{#if viewing.value_pattern.trim()}<code>{viewing.value_pattern}</code>{:else}<span>
								Not set
							</span>{/if}
					</dd>
				</div>
			</dl>
		</section>
		{#if viewing.source_file}<p class="field-source">
				<span>Source file</span> <code>{viewing.source_file}</code>
			</p>{/if}
	{/if}
</Dialog>

<style>
	.state {
		margin: 0;
		color: var(--muted-foreground);
	}
	.error {
		margin: 0;
		color: var(--destructive);
	}
	.empty {
		display: grid;
		justify-items: center;
		gap: 6px;
		padding: 34px;
		border: 1px dashed var(--border);
		border-radius: 12px;
		color: var(--muted-foreground);
	}
	.empty strong {
		color: var(--foreground);
	}
	.table-scroll {
		min-width: 0;
		overflow-x: auto;
		container-type: inline-size;
	}
	.table-scroll :global(table) {
		width: 100%;
		table-layout: fixed;
		border: 0;
	}
	.table-scroll :global(.position-column) {
		width: 5.25rem;
	}
	.table-scroll :global(.name-column) {
		width: 23%;
	}
	.table-scroll :global(.type-column) {
		width: 14%;
	}
	.table-scroll :global(.status-column) {
		width: 6.5rem;
	}
	.table-scroll :global(.actions-column) {
		width: 5.75rem;
	}
	.table-scroll :global(.name-column),
	.table-scroll :global(.type-column),
	.table-scroll :global(.description-column) {
		overflow-wrap: anywhere;
	}
	.table-scroll :global(.sort-trigger) {
		display: inline-flex;
		width: 100%;
		align-items: center;
		gap: 4px;
		padding: 0;
		border: 0;
		background: transparent;
		color: inherit;
		font: inherit;
		letter-spacing: inherit;
		text-align: left;
		text-transform: inherit;
		cursor: pointer;
	}
	.table-scroll :global(.sort-trigger:focus-visible) {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	.table-scroll :global(.sort-trigger svg) {
		flex-shrink: 0;
		color: var(--muted-foreground);
	}
	.table-scroll :global(th[aria-sort] .sort-trigger),
	.table-scroll :global(th[aria-sort] .sort-trigger svg) {
		color: var(--foreground);
	}
	.table-scroll :global(.field-row td:not(.actions-column)) {
		cursor: pointer;
	}
	.table-scroll :global(.field-row:not(.highlighted):hover) {
		background: transparent;
	}
	.table-scroll :global(.field-row:has(td:not(.actions-column):hover) td:not(.actions-column)) {
		background: var(--accent);
	}
	.table-footer {
		padding: 10px 12px 12px;
	}
	:global(.function-fields-table tr.highlighted) {
		background: color-mix(in oklab, var(--primary), transparent 91%);
		box-shadow: inset 0 0 0 2px color-mix(in oklab, var(--primary), transparent 65%);
	}
	.field-name {
		display: inline-flex;
		align-items: center;
		gap: 2px;
		min-width: 0;
		max-width: 100%;
		padding: 0;
		border: 0;
		border-radius: 3px;
		background: transparent;
		color: var(--foreground);
		font-family: var(--mono);
		font-size: 12px;
		font-weight: 700;
		cursor: pointer;
		text-decoration: underline;
		text-decoration-color: color-mix(in oklab, var(--foreground), transparent 70%);
		text-underline-offset: 3px;
	}
	.field-name:hover {
		color: var(--primary);
		text-decoration-color: currentcolor;
	}
	.field-name:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	.field-name span {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.type-summary {
		font-family: var(--mono);
		font-size: 11px;
	}
	.unit {
		margin-left: 5px;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.description {
		min-width: 0;
		color: var(--muted-foreground);
		font-size: 12px;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
	}
	.row-actions {
		display: inline-flex;
		gap: 2px;
	}
	.view-heading {
		min-width: 0;
		margin-bottom: 14px;
		padding: 14px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--muted);
	}
	.view-name {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px;
		min-width: 0;
	}
	.view-heading h3,
	.view-group h3 {
		margin: 10px 0 5px;
		font-size: 11px;
		text-transform: uppercase;
		color: var(--muted-foreground);
	}
	.view-group {
		margin-top: 16px;
	}
	.view-group h3 {
		margin: 0 0 8px;
		color: var(--foreground);
		font-size: 13px;
		font-weight: 650;
	}
	.definition-grid {
		display: grid;
		grid-template-columns: repeat(4, minmax(0, 1fr));
		gap: 1px;
		margin: 0;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--border);
	}
	.definition-grid div {
		min-width: 0;
		padding: 9px 10px;
		background: var(--card);
	}
	.definition-grid dt,
	.constraint-list dt {
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 600;
	}
	.definition-grid dd {
		margin: 3px 0 0;
		font-size: 13px;
		overflow-wrap: anywhere;
	}
	.constraint-list {
		margin: 0;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: 8px;
	}
	.constraint-list > div {
		display: grid;
		grid-template-columns: 8rem minmax(0, 1fr);
		align-items: baseline;
		gap: 10px;
		padding: 8px 10px;
	}
	.constraint-list > div + div {
		border-top: 1px solid var(--border);
	}
	.constraint-list dd {
		margin: 0;
		font-size: 13px;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
	}
	.constraint-list code,
	.field-source code {
		font-family: var(--mono);
		font-size: 0.95em;
		color: var(--foreground);
	}
	.constraint-list span {
		color: var(--muted-foreground);
	}
	.field-source {
		margin: 8px 0 0;
		color: var(--muted-foreground);
		font-size: 11px;
		overflow-wrap: anywhere;
	}
	.view-heading strong {
		display: block;
		font-family: var(--mono);
		font-size: 15px;
		overflow-wrap: anywhere;
	}
	.view-heading p {
		margin: 6px 0 0;
		color: var(--muted-foreground);
		font-size: 13px;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
	}
	@container (max-width: 630px) {
		.table-scroll :global(.position-column),
		.table-scroll :global(.type-column) {
			display: none;
		}
		.table-scroll :global(th),
		.table-scroll :global(td) {
			padding-inline: 8px;
		}
		.table-scroll :global(.name-column) {
			width: auto;
		}
		.table-scroll :global(.status-column) {
			width: 82px;
		}
		.table-scroll :global(.actions-column) {
			width: 80px;
			padding-inline: 5px;
		}
	}
	@container (max-width: 380px) {
		.table-scroll :global(.description-column) {
			display: none;
		}
	}
	@media (max-width: 560px) {
		.definition-grid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
		}
		.constraint-list > div {
			grid-template-columns: 1fr;
			gap: 3px;
		}
	}
</style>
