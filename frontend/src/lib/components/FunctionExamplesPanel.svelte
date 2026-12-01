<script lang="ts">
	import { untrack } from 'svelte';
	import { page as appPage } from '$app/state';
	import { toast } from 'svelte-sonner';
	import { formatApiError } from '#lib/client.ts';
	import {
		createFunctionExample,
		deleteFunctionExample,
		listFunctionExamples,
		updateFunctionExample,
		type FunctionExample
	} from '#lib/function-examples.ts';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import { Plus, Pencil, Trash2, CircleAlert } from '@lucide/svelte';

	let { fnId }: { fnId: number } = $props();
	let examples = $state<FunctionExample[]>([]),
		total = $state(0),
		loading = $state(true),
		error = $state(''),
		page = $state(1),
		pageSize = $state(20),
		open = $state(false),
		editing = $state<FunctionExample | null>(null),
		script = $state(''),
		meaning = $state(''),
		saving = $state(false);
	async function load() {
		loading = true;
		error = '';
		try {
			const r = await listFunctionExamples(fnId, { page, page_size: pageSize });
			examples = r.items;
			total = r.total;
		} catch (e) {
			error = formatApiError(e);
		} finally {
			loading = false;
		}
	}
	$effect(() => {
		const id = fnId;
		const p = page;
		const size = pageSize;
		untrack(() => {
			void id;
			void p;
			void size;
			void load();
		});
	});
	const highlighted = $derived(appPage.url.searchParams.get('example') ?? '');
	$effect(() => {
		if (!highlighted || loading) return;
		const row = examples.find((example) => String(example.id) === highlighted);
		if (!row) return;
		document.getElementById(`example-${row.id}`)?.scrollIntoView({ block: 'center' });
	});
	function edit(row: FunctionExample | null) {
		editing = row;
		script = row?.script ?? '';
		meaning = row?.meaning ?? '';
		open = true;
	}
	async function submit() {
		saving = true;
		try {
			if (editing) await updateFunctionExample(fnId, editing.id, { script, meaning });
			else await createFunctionExample(fnId, { script, meaning });
			toast.success('Example saved');
			open = false;
			await load();
		} catch (e) {
			toast.error(formatApiError(e));
		} finally {
			saving = false;
		}
	}
	async function remove(row: FunctionExample) {
		if (!confirm('Delete this example?')) return;
		try {
			await deleteFunctionExample(fnId, row.id);
			toast.success('Example deleted');
			await load();
		} catch (e) {
			toast.error(formatApiError(e));
		}
	}
</script>

<section class="examples-section">
	<div class="head">
		<div>
			<h2>Examples</h2>
			<p>{total} executable usage records</p>
		</div>
		<Button size="sm" onclick={() => edit(null)}><Plus size={14} /> Add example</Button>
	</div>
	{#if loading}<p class="muted">Loading…</p>{:else if error}<p class="error">
			{error}
		</p>{:else if examples.length === 0}<div class="empty">
			<strong>No examples yet.</strong><span>Capture a validated script and what it means.</span>
		</div>{:else}<div class="list">
			{#each examples as row (row.id)}<article
					id={`example-${row.id}`}
					class="example-row"
					class:highlighted={String(row.id) === highlighted}
				>
					<div class="script-block">
						<code>{row.script}</code>{#if row.script_issues?.length}<span class="issue">
								<CircleAlert size={13} />
								{row.script_issues.length} script issue{row.script_issues.length === 1 ? '' : 's'}
							</span>{/if}
					</div>
					<p>{row.meaning || 'No meaning recorded'}</p>
					<div class="actions">
						<Button variant="ghost" size="icon" aria-label="Edit example" onclick={() => edit(row)}>
							<Pencil size={15} />
						</Button><Button
							variant="ghost"
							size="icon"
							aria-label="Delete example"
							onclick={() => void remove(row)}
						>
							<Trash2 size={15} />
						</Button>
					</div>
				</article>{/each}
		</div>{/if}
	{#if total > pageSize}<Pagination bind:page {total} bind:pageSize />{/if}
</section>
<Dialog
	{open}
	onOpenChange={(next) => {
		if (!next) open = false;
	}}
	title={editing ? 'Edit example' : 'Add example'}
>
	<form
		class="example-form"
		onsubmit={(event) => {
			event.preventDefault();
			void submit();
		}}
	>
		<label>
			Script<Input bind:value={script} required placeholder="DEV|IF|FUNC|p|c|t|flow|onfail" />
		</label><label>
			Meaning<Textarea
				bind:value={meaning}
				placeholder="Describe the behavior this script verifies"
			/>
		</label>
		<div class="actions">
			<Button variant="outline" onclick={() => (open = false)}>Cancel</Button><Button
				type="submit"
				disabled={saving}
			>
				{saving ? 'Saving…' : 'Save'}
			</Button>
		</div>
	</form>
</Dialog>

<style>
	.examples-section {
		display: grid;
		gap: 14px;
	}
	.head {
		display: flex;
		justify-content: space-between;
		align-items: center;
	}
	h2 {
		margin: 0;
		font-size: 18px;
	}
	.head p,
	.example-row p {
		margin: 3px 0 0;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.muted {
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
	.list {
		display: grid;
		gap: 8px;
	}
	.example-row.highlighted {
		border-color: color-mix(in oklab, var(--primary), var(--border) 35%);
		box-shadow: 0 0 0 2px color-mix(in oklab, var(--primary), transparent 82%);
	}
	.example-row {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 7px 12px;
		padding: 12px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--card);
	}
	.script-block {
		grid-column: 1;
		min-width: 0;
		display: flex;
		align-items: center;
		gap: 9px;
	}
	.script-block code {
		overflow: auto;
		white-space: nowrap;
		color: var(--primary);
		font-size: 12px;
	}
	.issue {
		display: flex;
		align-items: center;
		gap: 4px;
		color: var(--warn);
		font-size: 11px;
		white-space: nowrap;
	}
	.example-row p {
		grid-column: 1;
	}
	.actions {
		grid-row: 1/3;
		grid-column: 2;
		display: flex;
		align-items: center;
	}
	.example-form {
		display: grid;
		gap: 14px;
	}
	.example-form label {
		display: grid;
		gap: 6px;
		color: var(--muted-foreground);
		font-size: 12px;
		font-weight: 650;
	}
	.example-form .actions {
		display: flex;
		justify-content: end;
		gap: 8px;
	}
</style>
