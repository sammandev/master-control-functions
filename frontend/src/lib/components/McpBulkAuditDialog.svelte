<script lang="ts">
	import { formatApiError } from '#lib/client.ts';
	import {
		bulkAuditScriptKeys,
		previewBulkScriptKeys,
		type BulkKeyPreviewResponse,
		type GrammarScope
	} from '#lib/mcp.ts';
	import Button from '#lib/components/ui/button.svelte';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import { toast } from 'svelte-sonner';

	type Selection = { function_id: number; label: string };
	let {
		open = $bindable(false),
		selection,
		auditor = $bindable(''),
		oncomplete = () => {}
	}: {
		open: boolean;
		selection: Selection[];
		auditor?: string;
		oncomplete?: () => void;
	} = $props();

	let scope = $state<GrammarScope>('line');
	let note = $state('');
	let preview = $state<BulkKeyPreviewResponse | null>(null);
	let loading = $state(false);
	let committing = $state(false);
	let error = $state('');
	let requestToken = 0;
	const ids = $derived(selection.map((item) => item.function_id));
	const eligibleCount = $derived(preview?.eligible_function_count ?? 0);
	const keyCount = $derived(preview?.candidate_key_count ?? 0);
	const bundleWarning = $derived(
		scope === 'line' &&
			(preview?.results ?? []).some(
				(row) => row.status === 'eligible' && row.grammar_scope === 'bundle'
			)
	);
	const commitLabel = $derived(
		`Audit ${keyCount} key${keyCount === 1 ? '' : 's'} across ${eligibleCount} Function${eligibleCount === 1 ? '' : 's'}`
	);

	async function loadPreview() {
		const token = ++requestToken;
		loading = true;
		error = '';
		preview = null;
		try {
			const result = await previewBulkScriptKeys({ function_ids: ids, scope });
			if (token === requestToken) preview = result;
		} catch (e) {
			if (token === requestToken) error = formatApiError(e);
		} finally {
			if (token === requestToken) loading = false;
		}
	}

	$effect(() => {
		const isOpen = open;
		const currentScope = scope;
		const currentIds = ids.join(',');
		if (!isOpen) return;
		void currentIds;
		void loadPreviewFor(currentScope);
	});
	async function loadPreviewFor(currentScope: GrammarScope) {
		if (currentScope !== scope) return;
		await loadPreview();
	}

	async function commit() {
		if (!auditor.trim() || keyCount === 0 || committing) return;
		committing = true;
		error = '';
		try {
			const result = await bulkAuditScriptKeys({
				function_ids: ids,
				scope,
				audited_by: auditor.trim(),
				note: note.trim(),
				reviewed_keys: (preview?.results ?? []).flatMap((row) =>
					row.keys.map((key) => ({ function_id: row.function_id, kind: key.kind, name: key.name }))
				)
			});
			toast.success(
				`Audited ${result.applied_key_count} keys across ${result.audited_function_count} Functions; ${result.skipped_function_count} skipped`
			);
			oncomplete();
		} catch (e) {
			error = formatApiError(e);
		} finally {
			committing = false;
		}
	}
</script>

<Dialog
	{open}
	onOpenChange={(next) => (open = next)}
	title="Audit selected script keys"
	description="Preview the exact server-computed keys before making a human audit claim."
	class="max-w-[780px]"
>
	<div class="bulk-form">
		<div class="grid gap-4 md:grid-cols-3">
			<label class="field">
				<span>Scope</span>
				<select bind:value={scope} aria-label="Bulk audit scope">
					<option value="line">line</option>
					<option value="bundle">bundle</option>
				</select>
			</label>
			<label class="field">
				<span>Audited by</span>
				<Input
					bind:value={auditor}
					aria-label="Audited by"
					placeholder="Who verified these keys?"
				/>
			</label>
			<label class="field">
				<span>Note</span>
				<Input bind:value={note} aria-label="Audit note" placeholder="Optional audit note" />
			</label>
		</div>
		<p class="integrity">
			Auditing is a human claim that these dictionary names are correct script keys. Review every
			eligible row before confirming.
		</p>
		{#if bundleWarning}
			<p class="warning" role="note">
				Line key audits do not by themselves make bundle-scoped grammar line-composable; audit the
				grammar scope separately when appropriate.
			</p>
		{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		{#if loading}
			<p class="muted">Computing preview…</p>
		{:else if preview}
			<div class="totals" aria-live="polite">
				<span>{preview.eligible_function_count} eligible</span>
				<span>{preview.skipped_function_count} skipped</span>
				<span>{preview.candidate_key_count} candidate keys</span>
			</div>
			<div class="preview-list">
				{#each preview.results as row (row.function_id)}
					<section class:skipped={row.status === 'skipped'}>
						<header>
							<strong>{row.function || `Function ${row.function_id}`}</strong>
							<span>{row.status}</span>{#if row.reason}<span class="reason">{row.reason}</span>{/if}
						</header>
						{#if row.keys.length}
							<div class="key-groups">
								{#each ['parameter', 'criterion'] as kind (kind)}
									{@const keys = row.keys.filter((key) => key.kind === kind)}
									{#if keys.length}
										<div>
											<h4>{kind}s</h4>
											<ul>
												{#each keys as key (`${kind}/${key.name}`)}
													<li><code>{kind} / {key.name}</code></li>
												{/each}
											</ul>
										</div>
									{/if}
								{/each}
							</div>
						{/if}
					</section>
				{/each}
			</div>
		{/if}
		<div class="dialog-actions">
			<Button variant="outline" onclick={() => (open = false)}>Cancel</Button>
			<Button
				disabled={!auditor.trim() || keyCount === 0 || loading || committing}
				onclick={commit}
			>
				{committing ? 'Auditing…' : commitLabel}
			</Button>
		</div>
	</div>
</Dialog>

<style>
	.bulk-form {
		display: grid;
		gap: 14px;
		min-width: 0;
	}
	.field {
		display: grid;
		gap: 5px;
		font-size: 0.82rem;
		font-weight: 600;
	}
	select {
		height: 2rem;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--card);
		padding: 0 0.55rem;
	}
	.integrity,
	.warning,
	.error,
	.muted {
		margin: 0;
		font-size: 0.82rem;
	}
	.integrity {
		border-left: 3px solid var(--primary);
		padding-left: 0.7rem;
		color: var(--muted-foreground);
	}
	.warning {
		border-left: 3px solid var(--warning, #b7791f);
		padding-left: 0.7rem;
	}
	.error {
		color: var(--destructive);
	}
	.muted {
		color: var(--muted-foreground);
	}
	.totals {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.totals span {
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 2px 8px;
		font-size: 0.75rem;
		font-weight: 600;
	}
	.preview-list {
		display: grid;
		max-height: 360px;
		overflow: auto;
		gap: 8px;
	}
	section {
		border: 1px solid var(--border);
		border-radius: 6px;
		padding: 10px;
	}
	section.skipped {
		opacity: 0.72;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 8px;
		font-size: 0.83rem;
	}
	.key-groups {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
		gap: 8px;
		margin-top: 8px;
	}
	h4 {
		margin: 0 0 4px;
		font-size: 0.72rem;
		text-transform: uppercase;
		color: var(--muted-foreground);
	}
	ul {
		display: grid;
		gap: 3px;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	code {
		font-size: 0.76rem;
	}
</style>
