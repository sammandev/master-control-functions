<script lang="ts">
	import { copyText } from '#lib/clipboard.ts';
	import { resolve } from '$app/paths';
	import DevicePicker from '#lib/components/DevicePicker.svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import {
		getSequence,
		updateSequenceSteps,
		updateSequenceMeta,
		deleteSequence,
		emitSequence,
		type SequenceDetail,
		type SequenceStepInput,
		type EmitResult
	} from '#lib/sequences.ts';
	import { parseAssignments } from '#lib/sequence-assignments.ts';
	import { ApiError, formatApiError } from '#lib/client.ts';
	import { createLatestRequestGuard } from '#lib/request-guard.ts';
	import { toast } from 'svelte-sonner';
	import Breadcrumb from '#lib/components/ui/breadcrumb.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import AlertDialog from '#lib/components/ui/alert-dialog.svelte';
	import { ArrowDown, ArrowUp, ChevronRight, Pencil, RefreshCw, SearchX, Trash2 } from '@lucide/svelte';

	// Step writes replace the ordered step list; metadata is saved separately.
	// Reorder stays button-driven and gives no toast; durable saves and deletes toast.
	let routeId = $derived(page.params.id ?? '');
	let seqId = $derived(Number(routeId));
	let invalidId = $derived(!/^\+?\d+$/.test(routeId) || !Number.isSafeInteger(seqId) || seqId <= 0);

	let seq = $state<SequenceDetail | null>(null);
	let loading = $state(true);
	let actionError = $state('');
	let notFound = $state(false);
	let announcement = $state('');

	// ---- emission ----------------------------------------------------------
	let emit = $state<EmitResult | null>(null);
	let emitLoading = $state(false);
	let emitFailed = $state(false);
	const emitGuard = createLatestRequestGuard();

	// ---- header edit -------------------------------------------------------
	let editMeta = $state(false);
	let nameDraft = $state('');
	let descDraft = $state('');

	// ---- delete confirmation -----------------------------------------------
	let confirmDelete = $state(false);

	// ---- step edit ---------------------------------------------------------
	let editingIndex = $state<number | null>(null);
	let editFnSource = $state('');
	let editFnInterface = $state('');
	let editFnName = $state('');
	let editParams = $state('');
	let editCriteria = $state('');
	let editTimeout = $state('');
	let editFlow = $state('');
	let editOnFail = $state('');
	let editDevice = $state('');
	let editNote = $state('');
	let stepError = $state('');
	let stepWritePending = $state(false);
	$effect(() => {
		if (invalidId) announcement = 'Invalid Sequence id';
		else if (notFound) announcement = `Sequence ${routeId} not found`;
		else announcement = '';
	});

	$effect(() => {
		if (!invalidId) load(seqId);
	});

	async function load(id: number) {
		loading = true;
		actionError = '';
		notFound = false;
		try {
			seq = await getSequence(id);
			await refreshEmit();
		} catch (e) {
			seq = null;
			notFound = e instanceof ApiError && e.status === 404;
			actionError = notFound ? '' : e instanceof Error ? e.message : String(e);
		} finally {
			loading = false;
		}
	}

	async function refreshEmit() {
		if (!seq) return;
		const request = emitGuard.begin();
		emitLoading = true;
		try {
			const result = await emitSequence(seq.id);
			if (!emitGuard.isCurrent(request)) return;
			emit = result;
			emitFailed = false;
		} catch (e) {
			if (!emitGuard.isCurrent(request)) return;
			emit = null;
			emitFailed = true;
			actionError = e instanceof Error ? e.message : String(e);
		} finally {
			if (emitGuard.isCurrent(request)) emitLoading = false;
		}
	}

	// Returns the failure message ('' on success) so each form shows its own error.
	// draftIndex maps the open step edit to its new index (null closes it); it runs
	// before seq changes so the form never renders under another step.
	async function save(
		update: Promise<SequenceDetail>,
		{
			reconcileDraft = false,
			draftIndex
		}: { reconcileDraft?: boolean; draftIndex?: (index: number) => number | null } = {}
	): Promise<string> {
		try {
			const updated = await update;
			actionError = '';
			if (draftIndex && editingIndex !== null) {
				const index = draftIndex(editingIndex);
				if (index === null) cancelStep();
				else editingIndex = index;
			} else if (reconcileDraft && editingIndex !== null) {
				const stepId = seq?.steps[editingIndex]?.id;
				const index = updated.steps.findIndex((step) => step.id === stepId);
				if (index === -1) {
					cancelStep();
					actionError = 'Steps changed. Reopen the step to continue editing.';
				} else {
					editingIndex = index;
				}
			}
			seq = updated;
			await refreshEmit();
			return '';
		} catch (e) {
			return formatApiError(e);
		}
	}

	// Step writes replace step IDs, so only one may be in flight at a time.
	function writeSteps(id: number, steps: SequenceStepInput[]): Promise<SequenceDetail> {
		stepWritePending = true;
		return updateSequenceSteps(id, steps).finally(() => (stepWritePending = false));
	}

	async function saveMeta() {
		if (!seq || !nameDraft.trim()) return;
		const error = await save(
			updateSequenceMeta(seq.id, { name: nameDraft.trim(), description: descDraft }),
			{ reconcileDraft: true }
		);
		if (error) {
			actionError = error;
			return;
		}
		editMeta = false;
		toast.success('Sequence updated');
	}

	function startEdit(i: number) {
		if (!seq) return;
		const s = seq.steps[i];
		editingIndex = i;
		stepError = '';
		editFnSource = s.function_source;
		editFnInterface = s.function_interface;
		editFnName = s.function_name;
		editParams = Object.entries(s.parameters)
			.map(([k, v]) => `${k}=${v}`)
			.join('\n');
		editCriteria = Object.entries(s.criteria)
			.map(([k, v]) => `${k}=${v}`)
			.join('\n');
		editTimeout = s.timeout_ms;
		editFlow = s.flow;
		editOnFail = s.on_fail;
		editDevice = s.device_name;
		editNote = s.note;
	}

	async function saveStep() {
		if (!seq || editingIndex === null || stepWritePending) return;
		const parameters = parseAssignments(editParams);
		if ('error' in parameters) {
			stepError = parameters.error;
			return;
		}
		const criteria = parseAssignments(editCriteria);
		if ('error' in criteria) {
			stepError = criteria.error;
			return;
		}
		const steps = seq.steps.map((step) => ({ ...step }));
		const target = steps[editingIndex];
		if (!target) return;
		target.function_source = editFnSource.trim();
		target.function_interface = editFnInterface.trim();
		target.function_name = editFnName.trim();
		target.parameters = parameters.values;
		target.criteria = criteria.values;
		target.timeout_ms = editTimeout;
		target.flow = editFlow;
		target.on_fail = editOnFail;
		target.device_name = editDevice;
		target.note = editNote;
		const error = await save(writeSteps(seq.id, steps));
		if (error) {
			stepError = error;
			return;
		}
		editingIndex = null;
		stepError = '';
		toast.success('Step saved');
	}

	function cancelStep() {
		editingIndex = null;
		stepError = '';
	}

	async function move(i: number, dir: -1 | 1) {
		if (!seq || stepWritePending) return;
		const j = i + dir;
		if (j < 0 || j >= seq.steps.length) return;
		const steps = [...seq.steps];
		const [step] = steps.splice(i, 1);
		steps.splice(j, 0, step);
		const error = await save(writeSteps(seq.id, steps), {
			draftIndex: (index) => (index === i ? j : index === j ? i : index)
		});
		if (error) actionError = error;
	}

	async function removeStep(i: number) {
		if (!seq || seq.steps.length <= 1 || stepWritePending) return;
		const steps = seq.steps.filter((_, index) => index !== i);
		const error = await save(writeSteps(seq.id, steps), {
			draftIndex: (index) => (index === i ? null : index > i ? index - 1 : index)
		});
		if (error) {
			actionError = error;
			return;
		}
		toast.success('Step removed');
	}

	async function removeSequence() {
		if (!seq) return;
		try {
			await deleteSequence(seq.id);
			toast.success('Sequence deleted');
			await goto(resolve('sequences'));
		} catch (e) {
			actionError = e instanceof Error ? e.message : String(e);
		}
	}

	async function copyAll() {
		if (emitLoading || !emit?.text) return;
		await copyText(emit.text);
	}
</script>

<div class="sequence-announcer sr-only" aria-live="assertive" aria-atomic="true">
	{announcement}
</div>

{#if invalidId || notFound}
	<section class="sequence-missing" aria-labelledby="missing-sequence-title">
		<div class="missing-symbol"><SearchX size={30} /></div>
		<p class="missing-kicker">Sequence not found</p>
		<h1 id="missing-sequence-title">
			{#if invalidId}Invalid Sequence id{:else}No Sequence with id <span>{routeId}</span>{/if}
		</h1>
		<p class="missing-copy">
			{#if invalidId}
				“{routeId}” is not a positive numeric Sequence id. Check the address or choose an existing
				Sequence.
			{:else}
				This Sequence does not exist. It may have been deleted, or the address may be wrong.
			{/if}
		</p>
		<a class="missing-action" href={resolve('sequences')}>
			Browse sequences <ChevronRight size={16} />
		</a>
	</section>
{:else if loading}
	<p class="muted">Loading…</p>
{:else if !seq}
	<div class="banner-error" role="alert">
		{actionError || 'Unknown error.'}<Button variant="outline" onclick={() => load(seqId)}>
			<RefreshCw size={16} /> Retry sequence
		</Button>
	</div>
	<a href={resolve('sequences')}>Back to sequences</a>
{:else}
	<div class="crumbs">
		<Breadcrumb
			items={[{ label: 'Sequences', href: resolve('sequences') }, { label: seq.name }]}
			class="mt-1 mb-3"
		/>
	</div>

	<header class="sequence-head">
		{#if editMeta}
			<form
				class="rename-form"
				onsubmit={(e) => {
					e.preventDefault();
					saveMeta();
				}}
			>
				<Input aria-label="Sequence name" class="min-w-48 flex-1" bind:value={nameDraft} required />

				<Textarea
					aria-label="Description"
					rows={3}
					class="min-w-48 flex-1"
					bind:value={descDraft}
					placeholder="Description"
				/>
				<Button type="submit" disabled={!nameDraft.trim()}>Save</Button>
				<Button variant="outline" onclick={() => (editMeta = false)}>Cancel</Button>
			</form>
		{:else}
			<div class="title-block">
				<p class="kicker">Sequence</p>
				<h1>{seq.name}</h1>
				{#if seq.description}<p class="muted">{seq.description}</p>{/if}
			</div>
			<div class="actions">
				<Button
					variant="outline"
					onclick={() => {
						nameDraft = seq?.name ?? '';
						descDraft = seq?.description ?? '';
						editMeta = true;
					}}
				>
					Rename
				</Button>
				<Button variant="destructive" onclick={() => (confirmDelete = true)}>
					Delete sequence
				</Button>
			</div>
		{/if}
	</header>

	<dl class="sequence-meta">
		<div>
			<dt>Steps</dt>
			<dd>{seq.steps.length}</dd>
		</div>

		<div>
			<dt>Created</dt>
			<dd>{seq.created_at.slice(0, 10)}</dd>
		</div>
		<div>
			<dt>Updated</dt>
			<dd>{seq.updated_at.slice(0, 10)}</dd>
		</div>
	</dl>

	{#if actionError}<div class="banner-error" role="alert">{actionError}</div>{/if}

	<section class="emitted" aria-labelledby="emitted-heading">
		<div class="section-heading">
			<h2 id="emitted-heading">Emitted text</h2>
			{#if emit?.text}
				<Button type="button" variant="outline" size="sm" disabled={emitLoading} onclick={copyAll}>
					Copy all
				</Button>
			{/if}
		</div>
		{#if emitLoading}
			<p class="muted">Validating steps…</p>
		{:else if emit?.text}
			<pre class="emitted-preview"><code>{emit.text}</code></pre>
			{#if emit.steps.some((s) => !s.resolved || Object.keys(s.errors).length > 0)}
				<p class="muted">
					Flagged steps were left out of the emitted text: fix or re-link them below.
				</p>
			{/if}
		{:else if emitFailed}
			<p class="muted">Emitted text could not be loaded.</p>
		{:else}
			<p class="muted">No step emits cleanly: fix the flagged steps below.</p>
		{/if}
	</section>

	<section class="steps-section" aria-labelledby="steps-heading">
		<div class="section-heading">
			<h2 id="steps-heading">Ordered steps</h2>
		</div>
		<ol class="steps">
			{#each seq.steps as step, i (step.id)}
				{@const stepEmit = emit?.steps.find((r) => r.step_id === step.id)}
				{@const stepErrors =
					stepEmit && Object.keys(stepEmit.errors).length > 0 ? stepEmit.errors : null}
				{@const flagged = !step.function_exists || stepErrors !== null}
				<li class="step-item" class:flagged>
					<div class="rail" aria-hidden="true"><span class="dot">{step.position}</span></div>
					<div class="step">
						<div class="step-head">
							<div class="step-title">
								<strong>{step.function_name}</strong>
								<span class="step-origin">
									{step.function_source} · {step.function_interface || 'Global'}
								</span>
								{#if !step.function_exists}
									<Badge variant="warn" title="The referenced function is missing">orphan</Badge>
								{/if}
							</div>
							<div class="step-actions">
								<Button
									type="button"
									size="icon"
									variant="ghost"
									aria-label="Move step up"
									title="Move up"
									disabled={i === 0 || stepWritePending}
									onclick={() => move(i, -1)}
								>
									<ArrowUp size={15} />
								</Button>
								<Button
									type="button"
									size="icon"
									variant="ghost"
									aria-label="Move step down"
									title="Move down"
									disabled={i === seq.steps.length - 1 || stepWritePending}
									onclick={() => move(i, 1)}
								>
									<ArrowDown size={15} />
								</Button>
								<Button
									type="button"
									size="icon"
									variant="ghost"
									aria-label="Edit step"
									title="Edit step"
									onclick={() => startEdit(i)}
								>
									<Pencil size={15} />
								</Button>
								<Button
									type="button"
									size="icon"
									variant="ghost"
									class="step-remove"
									aria-label="Remove step"
									title="Remove step"
									disabled={seq.steps.length <= 1 || stepWritePending}
									onclick={() => removeStep(i)}
								>
									<Trash2 size={15} />
								</Button>
							</div>
						</div>

					{#if editingIndex === i}
						<form
							class="step-form"
							onsubmit={(e) => {
								e.preventDefault();
								saveStep();
							}}
						>
							{#if stepError}<p class="banner-error" role="alert">{stepError}</p>{/if}
							<div class="grid gap-2 sm:grid-cols-3">
								<Input
									aria-label="Function source"
									bind:value={editFnSource}
									placeholder="source"
									required
								/>
								<DevicePicker
									device={editFnInterface}
									label="Function Device / Interface"
									blankLabel="Global (no Device / Interface)"
									fullWidth
									onValueChange={(value) => (editFnInterface = value)}
								/>
								<Input
									aria-label="Function name"
									bind:value={editFnName}
									placeholder="function name"
									required
								/>
							</div>
							<div class="grid gap-2 sm:grid-cols-2">
								<label class="field-label">
									<span>Parameters (one name=value per line)</span>
									<Textarea rows={3} bind:value={editParams} />
								</label>
								<label class="field-label">
									<span>Criteria (one name=value per line)</span>
									<Textarea rows={3} bind:value={editCriteria} />
								</label>
							</div>
							<div class="grid gap-2 sm:grid-cols-3">
								<label class="field-label">
									<span>Timeout-ms</span><Input bind:value={editTimeout} />
								</label>

								<label class="field-label"><span>Flow</span><Input bind:value={editFlow} /></label>

								<label class="field-label">
									<span>On-fail</span>
									<Input bind:value={editOnFail} />
								</label>
							</div>
							<div class="grid gap-2 sm:grid-cols-2">
								<DevicePicker
									device={editDevice}
									label="Device / Interface"
									blankLabel="Global (no Device / Interface)"
									fullWidth
									onValueChange={(value) => (editDevice = value)}
								/>
								<label class="field-label">
									<span>Note</span><Textarea rows={3} bind:value={editNote} />
								</label>
							</div>
							<div class="step-form-actions">
								<Button type="submit" disabled={stepWritePending}>Save step</Button>
								<Button type="button" variant="outline" onclick={cancelStep}>Cancel</Button>
							</div>
						</form>
					{:else}
						{@const paramEntries = Object.entries(step.parameters)}
						{@const criteriaEntries = Object.entries(step.criteria)}
						{#if paramEntries.length > 0}
							<div class="kv-row">
								<span class="kv-label">params</span>
								<div class="chip-row">
									{#each paramEntries as [k, v] (k)}
										<span class="chip">{k}={v}</span>
									{/each}
								</div>
							</div>
						{/if}
						{#if criteriaEntries.length > 0}
							<div class="kv-row">
								<span class="kv-label">criteria</span>
								<div class="chip-row">
									{#each criteriaEntries as [k, v] (k)}
										<span class="chip chip-criteria">{k}={v}</span>
									{/each}
								</div>
							</div>
						{/if}
						{#if step.timeout_ms || step.flow || step.on_fail || step.device_name || step.note}
							<dl class="step-fields">
								{#if step.timeout_ms}
									<div>
										<dt>Timeout-ms</dt>
										<dd>{step.timeout_ms}</dd>
									</div>
								{/if}
								{#if step.flow}
									<div>
										<dt>Flow</dt>
										<dd>{step.flow}</dd>
									</div>
								{/if}
								{#if step.on_fail}
									<div>
										<dt>On-fail</dt>
										<dd>{step.on_fail}</dd>
									</div>
								{/if}
								{#if step.device_name}
									<div>
										<dt>Device</dt>
										<dd>{step.device_name}</dd>
									</div>
								{/if}
								{#if step.note}
									<div class="step-note">
										<dt>Note</dt>
										<dd>{step.note}</dd>
									</div>
								{/if}
							</dl>
						{/if}
						{#if !step.function_exists}
							<div class="step-errors" role="alert">
								<p>The referenced function is missing.</p>
							</div>
						{:else if stepErrors}
							<div class="step-errors" role="alert">
								{#each Object.entries(stepErrors) as [k, msg] (k)}
									<p><strong>{k}</strong> — {msg}</p>
								{/each}
							</div>
						{/if}
					{/if}
					</div>
				</li>
			{/each}
		</ol>
	</section>
{/if}

<AlertDialog
	open={confirmDelete}
	onOpenChange={(o) => (confirmDelete = o)}
	title="Delete sequence"
	description={`Delete sequence ${seq?.name ?? ''}? This cannot be undone.`}
	confirmLabel="Delete"
	onConfirm={removeSequence}
/>

<style>
	.sequence-missing {
		display: flex;
		flex-direction: column;
		align-items: center;
		max-width: 680px;
		margin: 72px auto 96px;
		padding: 48px 56px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
		box-shadow: 0 18px 44px color-mix(in srgb, var(--foreground) 5%, transparent);
		text-align: center;
	}
	.missing-symbol {
		display: grid;
		place-items: center;
		width: 64px;
		height: 64px;
		margin-bottom: 20px;
		border: 1px solid color-mix(in srgb, var(--device-accent) 18%, var(--border));
		border-radius: 8px;
		background: var(--device-soft);
		color: var(--device-accent);
	}
	.missing-kicker {
		margin-bottom: 8px;
		color: var(--device-accent);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.sequence-missing h1 {
		max-width: 100%;
		font-size: 24px;
		font-weight: 650;
		letter-spacing: -0.01em;
		overflow-wrap: anywhere;
	}
	.sequence-missing h1 span {
		font-family: var(--mono);
		font-size: 0.92em;
	}
	.missing-copy {
		max-width: 52ch;
		margin-top: 12px;
		color: var(--muted-foreground);
		font-size: 14px;
		line-height: 1.55;
	}
	.missing-action {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 5px;
		min-height: 32px;
		margin-top: 24px;
		padding: 0 12px;
		border: 1px solid var(--primary);
		border-radius: 4px;
		background: var(--primary);
		color: var(--primary-foreground);
		font-size: 14px;
		font-weight: 500;
		text-decoration: none;
		transition: background-color 120ms ease;
	}
	.missing-action:hover {
		background: color-mix(in srgb, var(--primary) 90%, transparent);
	}
	.missing-action:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.crumbs :global(span:last-child) {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.step-note {
		grid-column: 1 / -1;
	}
	.sequence-head {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		justify-content: space-between;
		gap: 12px 16px;
		margin: 8px 0 16px;
	}
	.title-block {
		flex: 1 1 320px;
		min-width: 0;
	}
	.kicker,
	dt {
		color: var(--muted-foreground);
		font-size: 12px;
	}
	h1 {
		margin: 4px 0 8px;
		font: 600 22px/1.4 var(--mono);
		overflow-wrap: anywhere;
	}
	.actions,
	.step-form-actions,
	.chip-row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.rename-form {
		display: flex;
		flex: 1 1 360px;
		flex-wrap: wrap;
		gap: 8px;
		max-width: 640px;
		min-width: 0;
	}
	.sequence-meta,
	.step-fields {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
		gap: 12px 20px;
		margin: 0;
	}
	.sequence-meta dd,
	.step-fields dd {
		margin: 0;
		font-size: 13px;
		overflow-wrap: anywhere;
	}
	.emitted,
	.steps-section {
		min-width: 0;
		margin-top: 20px;
	}
	.section-heading {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		margin-bottom: 8px;
	}
	.section-heading h2 {
		margin: 0;
		font-size: 14px;
		font-weight: 600;
	}
	.emitted-preview {
		max-height: 320px;
		margin: 0;
		overflow: auto;
		padding: 12px;
		border-radius: 4px;
		background: var(--muted);
		white-space: pre-wrap;
		overflow-wrap: anywhere;
		font-family: var(--mono);
		font-size: 12px;
		line-height: 1.8;
	}
	.steps {
		display: flex;
		flex-direction: column;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.step-item {
		display: grid;
		grid-template-columns: 30px minmax(0, 1fr);
		gap: 12px;
		padding-bottom: 14px;
	}
	.step-item:last-child {
		padding-bottom: 0;
	}
	.rail {
		position: relative;
		display: flex;
		justify-content: center;
	}
	.step-item:not(:last-child) .rail::after {
		content: '';
		position: absolute;
		top: 28px;
		bottom: -14px;
		width: 1px;
		background: var(--border);
	}
	.dot {
		position: relative;
		z-index: 1;
		display: grid;
		place-items: center;
		width: 26px;
		height: 26px;
		border: 1px solid var(--border);
		border-radius: 50%;
		background: var(--card);
		color: var(--muted-foreground);
		font: 600 12px/1 var(--mono);
	}
	.step-item.flagged .dot {
		border-color: var(--warn);
		color: var(--warn);
	}
	.step {
		min-width: 0;
		padding: 12px 14px;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--card);
	}
	.step-item.flagged .step {
		border-color: color-mix(in oklab, var(--warn) 55%, var(--border));
	}
	.step-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 6px 12px;
	}
	.step-title {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: 4px 10px;
		min-width: 0;
	}
	.step-title strong {
		font: 600 13px/1.5 var(--mono);
		overflow-wrap: anywhere;
	}
	.step-origin {
		color: var(--muted-foreground);
		font: 11px/1.5 var(--mono);
		letter-spacing: 0.02em;
		overflow-wrap: anywhere;
	}
	.step-actions {
		display: flex;
		align-items: center;
		gap: 2px;
	}
	.step-actions :global(.step-remove:hover) {
		color: var(--destructive);
	}
	.kv-row {
		display: flex;
		align-items: baseline;
		gap: 10px;
		margin-top: 10px;
	}
	.kv-label {
		flex: 0 0 52px;
		color: var(--muted-foreground);
		font-size: 11px;
		letter-spacing: 0.04em;
		text-transform: uppercase;
	}
	.chip {
		max-width: 100%;
		padding: 2px 6px;
		border-radius: 4px;
		background: var(--secondary);
		font: 12px/1.6 var(--mono);
		overflow-wrap: anywhere;
	}
	.chip-criteria {
		background: var(--crit-soft);
	}
	.step-fields {
		margin-top: 12px;
	}
	.step-errors {
		margin-top: 10px;
		padding: 8px 10px;
		border-left: 2px solid var(--destructive);
		border-radius: 0 4px 4px 0;
		background: color-mix(in oklab, var(--destructive) 7%, transparent);
		color: var(--destructive);
		font-size: 12px;
		line-height: 1.6;
	}
	.step-errors p {
		margin: 0;
		overflow-wrap: anywhere;
	}
	.step-errors p + p {
		margin-top: 2px;
	}
	.step-form {
		display: flex;
		flex-direction: column;
		gap: 8px;
		min-width: 0;
		margin-top: 12px;
	}
	.field-label {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
		font-size: 13px;
	}
	@media (max-width: 600px) {
		.sequence-missing {
			margin: 40px auto 64px;
			padding: 36px 24px;
		}
		.sequence-missing h1 {
			font-size: 21px;
		}
		.rename-form {
			flex-basis: 100%;
		}
	}
</style>
