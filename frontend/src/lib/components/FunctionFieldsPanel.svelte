<script lang="ts">
	import { untrack } from 'svelte';
	import { page } from '$app/state';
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
	import Button from '#lib/components/ui/button.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import { Plus, Pencil, Trash2 } from '@lucide/svelte';

	let { fnId, kind }: { fnId: number; kind: FieldKind } = $props();
	let fields = $state<FunctionField[]>([]);
	let error = $state('');
	let loading = $state(true);
	let dialogOpen = $state(false);
	let editing = $state<FunctionField | null>(null);

	async function load() {
		loading = true;
		error = '';
		try {
			fields = (await listFunctionFields(fnId, kind)).items;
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
		dialogOpen = true;
	}
	function openEdit(field: FunctionField) {
		editing = field;
		dialogOpen = true;
	}
	async function submit(body: FunctionFieldInput) {
		if (editing) await updateFunctionField(fnId, kind, editing.id, body);
		else await createFunctionField(fnId, kind, body);
		toast.success(`${kind === 'parameters' ? 'Parameter' : 'Criterion'} saved`);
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
	const title = $derived(kind === 'parameters' ? 'Parameters' : 'Criteria');
	const highlighted = $derived(page.url.searchParams.get('field') ?? '');
	$effect(() => {
		if (!highlighted || loading) return;
		const row = fields.find(
			(field) => String(field.id) === highlighted || field.name === highlighted
		);
		if (!row) return;
		document.getElementById(`${kind}-${row.id}`)?.scrollIntoView({ block: 'center' });
	});
</script>

<section class="panel-section">
	<div class="section-head">
		<div>
			<h2>{title}</h2>
			<p>{fields.length} Function-owned fields</p>
		</div>
		<Button size="sm" onclick={openCreate}>
			<Plus size={14} /> Add {kind === 'parameters' ? 'parameter' : 'criterion'}
		</Button>
	</div>
	{#if loading}<p class="state">Loading…</p>{:else if error}<p class="error">
			{error}
		</p>{:else if fields.length === 0}<div class="empty">
			<strong>No {title.toLowerCase()} yet.</strong><span>
				Add the first field owned by this Function.
			</span>
		</div>{:else}
		<div class="field-list">
			{#each fields as field (field.id)}
				<article
					id={`${kind}-${field.id}`}
					class="field-row"
					class:highlighted={String(field.id) === highlighted || field.name === highlighted}
				>
					<div class="field-order">{field.position ?? '—'}</div>
					<div class="field-main">
						<div class="name-line">
							<strong>{field.name}</strong>{#if field.required}<Badge>Required</Badge>{/if}<Badge
								variant="outline"
							>
								{field.type}
							</Badge>{#if field.unit}<span>{field.unit}</span>{/if}
						</div>
						<p>{field.description || 'No description'}</p>
						<div class="meta">
							<span>default {field.default_value ?? '—'}</span><span>
								allowed {field.allowed_values || '—'}
							</span><span>cardinality {field.cardinality || '—'}</span>
						</div>
					</div>
					<div class="row-actions">
						<Button
							variant="ghost"
							size="icon"
							aria-label={`Edit ${field.name}`}
							onclick={() => openEdit(field)}
						>
							<Pencil size={15} />
						</Button><Button
							variant="ghost"
							size="icon"
							aria-label={`Delete ${field.name}`}
							onclick={() => void remove(field)}
						>
							<Trash2 size={15} />
						</Button>
					</div>
				</article>
			{/each}
		</div>
	{/if}
	{#if dialogOpen}<FieldDialog
			open={dialogOpen}
			kindLabel={kind === 'parameters' ? 'parameter' : 'criterion'}
			field={editing}
			onClose={() => (dialogOpen = false)}
			onSubmit={submit}
		/>{/if}
</section>

<style>
	.panel-section {
		display: grid;
		gap: 14px;
	}
	.section-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 12px;
	}
	h2 {
		margin: 0;
		font-size: 18px;
		letter-spacing: -0.02em;
	}
	.section-head p,
	.field-main p {
		margin: 3px 0 0;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.state {
		color: var(--muted-foreground);
	}
	.error {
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
	.field-list {
		display: grid;
		border: 1px solid var(--border);
		border-radius: 12px;
		overflow: hidden;
		background: var(--card);
	}
	.field-row.highlighted {
		border-color: color-mix(in oklab, var(--primary), var(--border) 35%);
		box-shadow: 0 0 0 2px color-mix(in oklab, var(--primary), transparent 82%);
	}
	.field-row {
		display: grid;
		grid-template-columns: 42px minmax(0, 1fr) auto;
		gap: 10px;
		align-items: center;
		padding: 12px 14px;
		border-bottom: 1px solid var(--border);
	}
	.field-row:last-child {
		border-bottom: 0;
	}
	.field-row:hover {
		background: var(--accent);
	}
	.field-order {
		display: grid;
		place-items: center;
		width: 30px;
		height: 30px;
		border-radius: 8px;
		background: var(--accent);
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 700;
	}
	.field-main {
		min-width: 0;
	}
	.name-line {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 7px;
	}
	.name-line > span {
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.meta {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		margin-top: 7px;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.row-actions {
		display: flex;
		gap: 2px;
	}
</style>
