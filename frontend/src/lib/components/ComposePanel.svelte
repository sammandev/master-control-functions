<script lang="ts">
	import { untrack } from 'svelte';
	import { toast } from 'svelte-sonner';
	import { ApiError, formatApiError } from '#lib/client.ts';
	import { copyText } from '#lib/clipboard.ts';
	import {
		getComposeFields,
		composeScript,
		type ComposeFields,
		type ComposeField
	} from '#lib/compose.ts';
	import { createFunctionExample } from '#lib/function-examples.ts';
	import {
		createSequence,
		getSequence,
		listSequences,
		updateSequenceSteps,
		type SequenceListItem,
		type SequenceStepInput
	} from '#lib/sequences.ts';
	import Input from '#lib/components/ui/input.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import { ClipboardCopy, Save, ListPlus } from '@lucide/svelte';

	let { fnId }: { fnId: number } = $props();
	let meta = $state<ComposeFields | null>(null),
		loading = $state(true),
		error = $state('');
	let parameters = $state<Record<string, string>>({}),
		criteria = $state<Record<string, string>>({}),
		timeoutMs = $state('10000'),
		flow = $state('NEXT'),
		onFail = $state('FAIL');
	let script = $state(''),
		fieldErrors = $state<Record<string, string>>({}),
		composeError = $state(''),
		meaning = $state(''),
		saving = $state(false),
		composing = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let composeToken = 0;
	const parameterSnapshot = $derived(JSON.stringify(parameters));
	const criterionSnapshot = $derived(JSON.stringify(criteria));
	const quotedScript = $derived(script ? `"${script}"` : '');
	const previewErrors = $derived(
		Object.entries(fieldErrors).map(([key, message]) => ({
			key,
			label: previewFieldLabel(key),
			message
		}))
	);
	// Imported multiline defaults document alternative values for a single-line
	// input; the first line is the composer default.
	function initialValue(field: ComposeField): string {
		return field.default_value
			.trim()
			.split(/\r\n|\r|\n/, 1)[0]
			.trim();
	}
	function previewFieldLabel(key: string): string {
		if (key.startsWith('criteria.')) return `Criteria · ${key.slice('criteria.'.length)}`;
		return (
			({ timeout_ms: 'Timeout (ms)', flow: 'Flow', on_fail: 'On fail' } as Record<string, string>)[
				key
			] ?? key
		);
	}
	async function load() {
		loading = true;
		error = '';
		composeToken++;
		clearTimeout(timer);
		script = '';
		fieldErrors = {};
		composeError = '';
		meaning = '';
		composing = false;
		try {
			meta = await getComposeFields(fnId);
			parameters = Object.fromEntries(meta.parameters.map((f) => [f.name, initialValue(f)]));
			criteria = Object.fromEntries(meta.criteria.map((f) => [f.name, initialValue(f)]));
			seqDevice = meta.function.interface;
			void loadSequences();
		} catch (e) {
			error = formatApiError(e);
		} finally {
			loading = false;
		}
	}
	$effect(() => {
		const id = fnId;
		untrack(() => {
			void id;
			void load();
		});
	});
	function compose() {
		if (!meta) return;
		composing = true;
		const token = ++composeToken;
		composeScript(fnId, { parameters, criteria, timeout_ms: timeoutMs, flow, on_fail: onFail })
			.then((r) => {
				if (token !== composeToken) return;
				script = r.script;
				fieldErrors = {};
				composeError = '';
			})
			.catch((e) => {
				if (token !== composeToken) return;
				script = '';
				fieldErrors = e instanceof ApiError ? e.fields : {};
				composeError = Object.keys(fieldErrors).length ? '' : formatApiError(e);
			})
			.finally(() => {
				if (token === composeToken) composing = false;
			});
	}
	$effect(() => {
		if (!meta) return;
		void parameterSnapshot;
		void criterionSnapshot;
		void timeoutMs;
		void flow;
		void onFail;
		composeToken++;
		script = '';
		fieldErrors = {};
		composeError = '';
		composing = true;
		clearTimeout(timer);
		timer = setTimeout(compose, 160);
		return () => clearTimeout(timer);
	});
	function message(name: string, criterion = false) {
		return fieldErrors[(criterion ? 'criteria.' : '') + name];
	}
	async function copy() {
		if (!quotedScript) return;
		await copyText(quotedScript);
		toast.success('Script copied');
	}

	// Add-to-sequence keeps the composed values, not the rendered script: sequence
	// emission revalidates them later, so even a currently invalid draft can be stored.
	let sequences = $state<SequenceListItem[]>([]),
		seqPick = $state('new'),
		seqNewName = $state(''),
		seqNewDesc = $state(''),
		seqDevice = $state(''),
		seqNote = $state(''),
		seqSaving = $state(false);
	const sequenceOptions = $derived([
		{ value: 'new', label: 'New sequence' },
		...sequences.map((sequence) => ({ value: String(sequence.id), label: sequence.name }))
	]);
	async function loadSequences() {
		try {
			const pageSize = 100;
			const first = await listSequences({ page: 1, page_size: pageSize });
			const items = [...first.items];
			for (let page = 2; page <= Math.ceil(first.total / first.page_size); page++) {
				items.push(...(await listSequences({ page, page_size: pageSize })).items);
			}
			sequences = items;
		} catch {
			sequences = [];
		}
	}
	async function stepFromForm(): Promise<SequenceStepInput> {
		const values = {
			parameters: { ...parameters },
			criteria: { ...criteria },
			timeout_ms: timeoutMs,
			flow,
			on_fail: onFail,
			device_name: seqDevice,
			note: seqNote
		};
		const current = await getComposeFields(fnId);
		return {
			function_source: current.function.source,
			function_interface: current.function.interface,
			function_name: current.function.name,
			...values
		};
	}
	async function addToSequence() {
		if (seqSaving) return;
		const destination = seqPick;
		const newName = seqNewName.trim();
		const newDescription = seqNewDesc;
		if (destination === 'new' && !newName) {
			toast.error('Name the new sequence first.');
			return;
		}
		seqSaving = true;
		try {
			const step = await stepFromForm();
			if (destination === 'new') {
				const created = await createSequence({
					name: newName,
					description: newDescription,
					steps: [step]
				});
				toast.success(`Created sequence '${created.name}' with this step.`);
				seqNewName = '';
				seqNewDesc = '';
			} else {
				const id = Number(destination);
				const current = await getSequence(id);
				await updateSequenceSteps(id, [...current.steps, step]);
				toast.success('Added as a new sequence step.');
			}
			await loadSequences();
		} catch (e) {
			toast.error(formatApiError(e));
		} finally {
			seqSaving = false;
		}
	}

	async function saveExample() {
		if (!script || composing) return;
		saving = true;
		try {
			await createFunctionExample(fnId, { script, meaning: meaning.trim() });
			toast.success('Saved as a Function example');
			meaning = '';
		} catch (e) {
			toast.error(formatApiError(e));
		} finally {
			saving = false;
		}
	}
</script>

{#if loading}<p class="muted">Loading composer…</p>{:else if error}<p class="error">
		{error}
	</p>{:else if meta}
	<section class="composer">
		<div class="composer-intro">
			<div>
				<h2>Compose</h2>
				<p>Values emit in position order as the seven-segment execution script.</p>
			</div>
			<Badge variant="outline">{meta.function.source}{meta.function.interface}</Badge>
		</div>
		<div class="form-grid">
			<div class="field-column">
				<h3>Parameters</h3>
				{#each meta.parameters as field (field.name)}<label class="compose-field">
						<span>
							<b>{field.name}</b>{#if field.required}<em>required</em>{/if}<small>
								{field.type}{field.unit ? ` · ${field.unit}` : ''}{field.allowed_values
									? ` · ${field.allowed_values}`
									: ''}
							</small>
						</span><Input
							bind:value={parameters[field.name]}
							placeholder={initialValue(field) || field.type}
						/>{#if message(field.name)}<small class="err">{message(field.name)}</small>{/if}
					</label>{:else}<p class="none">No parameters defined.</p>{/each}
			</div>
			<div class="field-column">
				<h3>Criteria</h3>
				{#each meta.criteria as field (field.name)}<label class="compose-field">
						<span>
							<b>{field.name}</b>{#if field.required}<em>required</em>{/if}<small>
								{field.type}{field.unit ? ` · ${field.unit}` : ''}{field.allowed_values
									? ` · ${field.allowed_values}`
									: ''}
							</small>
						</span><Input
							bind:value={criteria[field.name]}
							placeholder={initialValue(field) || field.type}
						/>{#if message(field.name, true)}<small class="err">
								{message(field.name, true)}
							</small>{/if}
					</label>{:else}<p class="none">No criteria defined.</p>{/each}
			</div>
		</div>
		<div class="fixed-grid">
			<label>
				Timeout (ms)<Input
					bind:value={timeoutMs}
					inputmode="numeric"
				/>{#if fieldErrors.timeout_ms}<small class="err">{fieldErrors.timeout_ms}</small>{/if}
			</label><label>
				Flow<Input bind:value={flow} />{#if fieldErrors.flow}<small class="err">
						{fieldErrors.flow}
					</small>{/if}
			</label><label>
				On fail<Input bind:value={onFail} />{#if fieldErrors.on_fail}<small class="err">
						{fieldErrors.on_fail}
					</small>{/if}
			</label>
		</div>
		<div class="output-panel" role="region" aria-label="Script preview">
			<div class="output-heading">
				<strong>Script</strong>{#if quotedScript}<Button variant="outline" size="sm" onclick={copy}>
						<ClipboardCopy size={14} /> Copy
					</Button>{/if}
			</div>
			{#if script}<code>{quotedScript}</code>{:else if composeError}<p
					class="preview-error"
					role="alert"
				>
					{composeError}
				</p>{:else if previewErrors.length}<div class="preview-error" role="alert">
					<p>Fix these fields to generate a script:</p>
					<ul>
						{#each previewErrors as issue (issue.key)}<li>
								<strong>{issue.label}:</strong>
								{issue.message}
							</li>{/each}
					</ul>
				</div>{:else}<p class="preview-status">Generating script preview...</p>{/if}
		</div>
		<section class="sequence-box">
			<div class="sequence-head">
				<h3>Add to sequence</h3>
				<span>Store these values as an ordered execution step.</span>
			</div>
			<div class="sequence-grid">
				<label>
					Sequence<Select
						bind:value={seqPick}
						options={sequenceOptions}
						ariaLabel="Choose sequence"
						disabled={seqSaving}
					/>
				</label>
				{#if seqPick === 'new'}<label>
						New sequence name<Input
							bind:value={seqNewName}
							placeholder="Sequence name"
							disabled={seqSaving}
						/>
					</label><label>
						Description<Input bind:value={seqNewDesc} placeholder="Optional" disabled={seqSaving} />
					</label>{/if}
				<label>
					Device<Input bind:value={seqDevice} placeholder="Execution device" disabled={seqSaving} />
				</label><label>
					Step note<Input bind:value={seqNote} placeholder="Optional note" disabled={seqSaving} />
				</label>
			</div>
			<div class="sequence-actions">
				<Button variant="outline" disabled={seqSaving} onclick={addToSequence}>
					<ListPlus size={14} />
					{seqSaving ? 'Adding…' : seqPick === 'new' ? 'Create sequence' : 'Append step'}
				</Button>
			</div>
		</section>
		<div class="save-example">
			<label>
				Meaning for saved example<Textarea
					bind:value={meaning}
					placeholder="What does this execution verify?"
				/>
			</label><Button disabled={!script || saving || composing} onclick={saveExample}>
				<Save size={14} />
				{saving ? 'Saving…' : 'Save as example'}
			</Button>
		</div>
	</section>
{/if}

<style>
	.composer {
		display: grid;
		gap: 16px;
	}
	.composer-intro {
		display: flex;
		justify-content: space-between;
		gap: 12px;
		align-items: start;
	}
	h2 {
		margin: 0;
		font-size: 18px;
	}
	.composer-intro p {
		margin: 3px 0 0;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.form-grid {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 14px;
	}
	.field-column {
		display: grid;
		align-content: start;
		gap: 8px;
		padding: 12px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--card);
	}
	h3 {
		margin: 0 0 3px;
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 800;
		letter-spacing: 0.1em;
		text-transform: uppercase;
	}
	.compose-field {
		display: grid;
		gap: 5px;
	}
	.compose-field > span {
		display: flex;
		align-items: baseline;
		gap: 6px;
		flex-wrap: wrap;
	}
	.compose-field b {
		font-size: 12px;
	}
	.compose-field em {
		padding: 1px 4px;
		border-radius: 99px;
		background: color-mix(in oklab, var(--primary), transparent 88%);
		color: var(--primary);
		font-size: 9px;
		font-style: normal;
		font-weight: 800;
		text-transform: uppercase;
	}
	.compose-field small,
	.none {
		color: var(--muted-foreground);
		font-size: 10px;
	}
	.fixed-grid {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 10px;
	}
	.fixed-grid label,
	.save-example label {
		display: grid;
		gap: 5px;
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 700;
	}
	.err {
		color: var(--destructive);
		font-size: 10px;
	}
	.output-panel {
		display: grid;
		gap: 9px;
		padding: 14px;
		border: 1px solid color-mix(in oklab, var(--primary), var(--border) 55%);
		border-radius: 12px;
		background: linear-gradient(
			135deg,
			color-mix(in oklab, var(--primary), transparent 94%),
			var(--card)
		);
	}
	.output-heading {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		color: var(--muted-foreground);
		font-size: 15px;
	}
	.output-panel strong {
		color: var(--foreground);
	}
	.preview-error {
		margin: 0;
		color: var(--destructive);
		font-size: 14px;
		line-height: 1.5;
	}
	.preview-error p {
		margin: 0;
	}
	.preview-error ul {
		display: grid;
		gap: 3px;
		margin: 5px 0 0;
		padding-left: 18px;
	}
	.preview-status {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 14px;
		line-height: 1.5;
	}
	code {
		overflow: auto;
		white-space: nowrap;
		color: var(--primary);
		font-size: 15px;
		line-height: 1.55;
	}
	.sequence-box {
		display: grid;
		gap: 10px;
		padding: 13px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--card);
	}
	.sequence-head {
		display: flex;
		justify-content: space-between;
		gap: 10px;
		align-items: baseline;
	}
	.sequence-head span {
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.sequence-grid {
		display: grid;
		grid-template-columns: repeat(3, minmax(0, 1fr));
		gap: 10px;
	}
	.sequence-grid label {
		display: grid;
		gap: 5px;
		color: var(--muted-foreground);
		font-size: 11px;
		font-weight: 700;
	}
	.sequence-actions {
		display: flex;
		justify-content: end;
	}
	.save-example {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 10px;
		align-items: end;
	}
	.muted {
		color: var(--muted-foreground);
	}
	.error {
		color: var(--destructive);
	}
	@media (max-width: 800px) {
		.form-grid,
		.fixed-grid,
		.sequence-box {
			display: grid;
			gap: 10px;
			padding: 13px;
			border: 1px solid var(--border);
			border-radius: 12px;
			background: var(--card);
		}
		.sequence-head {
			display: flex;
			justify-content: space-between;
			gap: 10px;
			align-items: baseline;
		}
		.sequence-head span {
			color: var(--muted-foreground);
			font-size: 11px;
		}
		.sequence-grid {
			display: grid;
			grid-template-columns: repeat(3, minmax(0, 1fr));
			gap: 10px;
		}
		.sequence-grid label {
			display: grid;
			gap: 5px;
			color: var(--muted-foreground);
			font-size: 11px;
			font-weight: 700;
		}
		.sequence-actions {
			display: flex;
			justify-content: end;
		}
		.save-example {
			grid-template-columns: 1fr;
		}
	}
</style>
