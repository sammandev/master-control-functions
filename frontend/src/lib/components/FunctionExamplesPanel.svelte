<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { formatApiError } from '#lib/client.ts';
	import { copyText } from '#lib/clipboard.ts';
	import {
		createFunctionExample,
		deleteFunctionExample,
		listFunctionExamples,
		updateFunctionExample,
		type FunctionExample
	} from '#lib/function-examples.ts';
	import ExampleFieldUsage from '#lib/components/ExampleFieldUsage.svelte';
	import FunctionReferenceSection from '#lib/components/FunctionReferenceSection.svelte';
	import AlertDialog from '#lib/components/ui/alert-dialog.svelte';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Pagination from '#lib/components/ui/pagination.svelte';
	import { Plus, Copy, Pencil, Trash2, CircleAlert } from '@lucide/svelte';

	let {
		fnId,
		convention,
		highlighted = ''
	}: { fnId: number; convention: number | null; highlighted?: string } = $props();
	let examples = $state<FunctionExample[]>([]),
		total = $state(0),
		loading = $state(true),
		error = $state(''),
		page = $state(1),
		pageSize = $state(20),
		open = $state(false),
		editing = $state<FunctionExample | null>(null),
		deleting = $state<FunctionExample | null>(null),
		script = $state(''),
		meaning = $state(''),
		saving = $state(false),
		expanded = $state(true);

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
	$effect(() => {
		if (!highlighted || loading || !expanded) return;
		const row = examples.find((example) => String(example.id) === highlighted);
		if (!row) return;
		document.getElementById(`example-${row.id}`)?.scrollIntoView({ block: 'center' });
	});
	function edit(row: FunctionExample | null) {
		editing = row;
		script = row?.script ?? '';
		meaning = row?.meaning ?? '';
		expanded = true;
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
		try {
			await deleteFunctionExample(fnId, row.id);
			toast.success('Example deleted');
			if (examples.length === 1 && page > 1) page -= 1;
			else await load();
		} catch (e) {
			toast.error(formatApiError(e));
		}
	}
</script>

{#snippet addAction()}
	<Button size="sm" onclick={() => edit(null)}><Plus size={14} /> Add example</Button>
{/snippet}

<FunctionReferenceSection
	title="Examples"
	count={total}
	description="Scripts that demonstrate this Function."
	actions={addAction}
	bind:expanded
>
	{#if loading}<p class="muted">Loading…</p>{:else if error}<p class="error">
			{error}
		</p>{:else if examples.length === 0}
		<div class="empty">
			<strong>No examples yet.</strong><span>Capture a validated script and what it means.</span>
		</div>
	{:else}
		<div class="list">
			{#each examples as row (row.id)}
				<article
					id={`example-${row.id}`}
					class="example-row"
					class:highlighted={String(row.id) === highlighted}
				>
					<div class="example-top">
						<span class="eyebrow">Script</span>
						{#if row.script_issues?.length}<span class="issue">
								<CircleAlert size={13} aria-hidden="true" />
								{row.script_issues.length} script issue{row.script_issues.length === 1 ? '' : 's'}
							</span>{/if}
						<div class="card-actions">
							<Button
								variant="ghost"
								size="icon"
								aria-label="Copy example"
								title="Copy example"
								onclick={() => void copyText(row.script)}
							>
								<Copy size={15} aria-hidden="true" />
							</Button>
							<Button
								variant="ghost"
								size="icon"
								aria-label="Edit example"
								title="Edit example"
								onclick={() => edit(row)}
							>
								<Pencil size={15} aria-hidden="true" />
							</Button>
							<Button
								variant="ghost"
								size="icon"
								aria-label="Delete example"
								title="Delete example"
								onclick={() => (deleting = row)}
							>
								<Trash2 size={15} aria-hidden="true" />
							</Button>
						</div>
					</div>
					<ExampleFieldUsage script={row.script} {convention} />
					<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
					<pre role="region" tabindex="0" aria-label="Example script"><code>{row.script}</code
						></pre>
					<p class="meaning">{row.meaning || 'No description recorded.'}</p>
				</article>
			{/each}
		</div>
	{/if}
	{#if total > pageSize}<Pagination
			bind:page
			{total}
			bind:pageSize
			variant="split"
			pageSizeLabel="Examples rows per page"
		/>{/if}
</FunctionReferenceSection>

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
			Script<Input
				bind:value={script}
				required
				placeholder="DEVICE|FUNCTION|parameters|criteria|timeout|pass|fail"
			/>
		</label><label>
			Meaning<Textarea
				bind:value={meaning}
				placeholder="Describe the behavior this script verifies"
			/>
		</label>
		<div class="form-actions">
			<Button variant="outline" onclick={() => (open = false)}>Cancel</Button><Button
				type="submit"
				disabled={saving}
			>
				{saving ? 'Saving…' : 'Save'}
			</Button>
		</div>
	</form>
</Dialog>

<AlertDialog
	open={deleting !== null}
	onOpenChange={(next) => {
		if (!next) deleting = null;
	}}
	title="Delete example"
	confirmLabel="Delete example"
	description="This removes the example from this Function."
	onConfirm={() => {
		if (deleting) void remove(deleting);
	}}
/>

<style>
	.muted {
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
	.list {
		display: grid;
		gap: 10px;
		min-width: 0;
	}
	.example-row {
		display: grid;
		gap: 9px;
		min-width: 0;
		padding: 12px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: color-mix(in oklab, var(--card), var(--background) 22%);
	}
	.example-row.highlighted {
		border-color: color-mix(in oklab, var(--primary), var(--border) 35%);
		box-shadow: 0 0 0 2px color-mix(in oklab, var(--primary), transparent 82%);
	}
	.example-top {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 6px 10px;
		min-width: 0;
	}
	.eyebrow {
		color: var(--muted-foreground);
		font-size: 10px;
		font-weight: 800;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.issue {
		display: flex;
		align-items: center;
		gap: 4px;
		color: var(--warn);
		font-size: 11px;
		white-space: nowrap;
	}
	.card-actions {
		display: flex;
		align-items: center;
		gap: 2px;
		margin-left: auto;
	}
	pre {
		min-width: 0;
		max-width: 100%;
		margin: 0;
		padding: 10px 12px;
		overflow-x: auto;
		border: 1px solid color-mix(in oklab, var(--border), transparent 35%);
		border-radius: 8px;
		background: color-mix(in oklab, var(--secondary), transparent 24%);
		color: var(--foreground);
		font-family: var(--mono);
		font-size: 12px;
		line-height: 1.55;
		white-space: pre;
	}
	pre:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}
	code {
		font-family: inherit;
	}
	.meaning {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 12px;
		overflow-wrap: anywhere;
		white-space: pre-wrap;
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
	.form-actions {
		display: flex;
		justify-content: end;
		gap: 8px;
	}
	@media (max-width: 520px) {
		.card-actions {
			margin-left: 0;
		}
	}
</style>
