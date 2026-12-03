<script lang="ts">
	import { untrack } from 'svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import { ArrowDown, ArrowUp, GitBranchPlus, Plus, Trash2 } from '@lucide/svelte';
	import {
		ApiError,
		createTroubleshootingGuide,
		moveDraftStep,
		updateTroubleshootingGuide,
		validateTroubleshootingDraftSteps,
		type TroubleshootingCategory,
		type TroubleshootingGuideDetail,
		type TroubleshootingGuideInput,
		type TroubleshootingDraftStep
	} from '#lib/troubleshooting.ts';
	import {
		createTroubleshootingCategory,
		createTroubleshootingProject,
		type TroubleshootingCategory as RegistryCategory,
		type TroubleshootingProject
	} from '#lib/troubleshooting-registry.ts';
	import { createDevice, listDevices, type DeviceSummary } from '#lib/devices.ts';
	import { createFunction, listFunctions } from '#lib/api.ts';
	import {
		parseRow,
		resolveDeviceToken,
		validateSnippet,
		type DeviceInfo
	} from '#lib/ini-snippet.ts';
	import { trimEmptyListItems } from '#lib/structured-text.ts';
	import { formatApiError } from '#lib/client.ts';
	import {
		getTroubleshootingImportDraft,
		troubleshootingTransferFileTypes
	} from '#lib/troubleshooting-transfer.ts';
	import DevicePicker from '#lib/components/DevicePicker.svelte';
	import FunctionNamePicker from '#lib/components/FunctionNamePicker.svelte';
	import Badge from '#lib/components/ui/badge.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import StructuredTextEditor from '#lib/components/StructuredTextEditor.svelte';
	import TroubleshootingRegistryPicker from '#lib/components/TroubleshootingRegistryPicker.svelte';
	import TroubleshootingProjectPicker from '#lib/components/TroubleshootingProjectPicker.svelte';

	export type TroubleshootingDialogMode = 'create' | 'edit' | 'alternate';

	let {
		open = false,
		mode = 'create',
		initialGuide = null,
		deviceSummaries = [],
		categories = [],
		projects = [],
		onOpenChange,
		onSaved,
		onRegistryChanged,
		onDevicesChanged
	}: {
		open: boolean;
		mode: TroubleshootingDialogMode;
		initialGuide: TroubleshootingGuideDetail | null;
		deviceSummaries?: DeviceSummary[];
		categories?: RegistryCategory[];
		projects?: TroubleshootingProject[];
		onOpenChange: (open: boolean) => void;
		onSaved: (saved: TroubleshootingGuideDetail) => void;
		onRegistryChanged: () => void | Promise<void>;
		/** Called after a device is created from inside the dialog so the
		 * parent can refresh its device summaries. */
		onDevicesChanged?: () => void | Promise<void>;
	} = $props();

	let draftSequence = 0;
	function makeDraftStep(
		step?: Omit<TroubleshootingDraftStep, 'client_id'>
	): TroubleshootingDraftStep {
		return {
			client_id: `draft-${++draftSequence}`,
			title: step?.title ?? '',
			instruction: step?.instruction ?? '',
			script_snippet: step?.script_snippet ?? '',
			verification: step?.verification ?? ''
		};
	}

	// Edit mode always prefills from initialGuide. Create mode starts blank
	// unless the caller passes a non-null initialGuide — an intentional draft
	// (test-log extraction) — since plain create always passes null. Alternate
	// mode also passes initialGuide but deliberately keeps these fields blank,
	// so it stays excluded from prefill. Captured once like the field
	// initializers below: the dialog remounts per opening.
	const prefillDraft = untrack(
		() => mode === 'edit' || (mode === 'create' && initialGuide !== null)
	);

	let title = $state(untrack(() => (prefillDraft ? (initialGuide?.title ?? '') : '')));
	let description = $state(untrack(() => (prefillDraft ? (initialGuide?.description ?? '') : '')));
	let category = $state<TroubleshootingCategory>(
		untrack(() => initialGuide?.category ?? 'connection')
	);
	let projectKeys = $state<string[]>(untrack(() => [...(initialGuide?.project_keys ?? [])]));
	let deviceName = $state(untrack(() => initialGuide?.device_name ?? ''));
	let functionName = $state(untrack(() => initialGuide?.function_name ?? ''));
	let symptom = $state(untrack(() => (prefillDraft ? (initialGuide?.symptom ?? '') : '')));
	let rootCause = $state(untrack(() => (prefillDraft ? (initialGuide?.root_cause ?? '') : '')));
	let finalSolution = $state(
		untrack(() => (prefillDraft ? (initialGuide?.final_solution ?? '') : ''))
	);
	let testLogNormal = $state(
		untrack(() => (prefillDraft ? (initialGuide?.test_log_normal ?? '') : ''))
	);
	let testLogDebug = $state(
		untrack(() => (prefillDraft ? (initialGuide?.test_log_debug ?? '') : ''))
	);
	let notes = $state(untrack(() => (prefillDraft ? (initialGuide?.notes ?? '') : '')));
	// Draft steps may be partial (no id/position); makeDraftStep always assigns
	// a client_id and defaults any missing field, matching the add-step flow.
	let steps = $state<TroubleshootingDraftStep[]>(
		untrack(() =>
			prefillDraft && initialGuide?.steps.length
				? initialGuide.steps.map((step) => makeDraftStep(step))
				: [makeDraftStep()]
		)
	);

	let busy = $state(false);
	let importing = $state(false);
	let importMessage = $state('');
	let generalError = $state('');
	let fieldErrors = $state<Record<string, string>>({});
	const firstStepError = $derived(
		fieldErrors.steps ??
			Object.entries(fieldErrors).find(([key]) => /^steps\.\d+\./.test(key))?.[1] ??
			''
	);

	const dialogTitle = $derived(
		mode === 'edit'
			? 'Edit Troubleshooting Guide'
			: mode === 'alternate'
				? 'Add Guide to Group'
				: 'New Troubleshooting Guide'
	);

	const dialogDescription = $derived(
		mode === 'alternate'
			? 'Document another cause and solution for the same problem.'
			: 'Document the symptom, root cause, and step-by-step verification guides.'
	);

	function toDeviceInfo(items: DeviceSummary[]): DeviceInfo[] {
		return items.map((item) => ({
			name: item.device_name,
			source: item.source ?? item.sources?.[0] ?? ''
		}));
	}

	// Script-snippet diagnostics are advisory. Use the parent-provided options
	// immediately, then replace them with the canonical catalog response (which
	// carries source) once the dialog-opening catalog request settles.
	let catalogDevices = $state<DeviceInfo[]>([]);
	let catalogDevicesLoaded = $state(false);
	let catalogRequested = false;
	let createdDevices = $state<DeviceInfo[]>([]);
	const validationDevices = $derived.by(() => {
		const merged = [...(catalogDevicesLoaded ? catalogDevices : toDeviceInfo(deviceSummaries))];
		for (const created of createdDevices) {
			const index = merged.findIndex(
				(device) => device.name.toLowerCase() === created.name.toLowerCase()
			);
			if (index >= 0) merged[index] = created;
			else merged.push(created);
		}
		return merged;
	});

	async function loadValidationDevices() {
		try {
			const result = await listDevices();
			catalogDevices = toDeviceInfo(result.items);
			catalogDevicesLoaded = true;
		} catch {
			// Keep the picker summaries as a fallback; missing catalog data only
			// means fewer advisory diagnostics.
		}
	}

	$effect(() => {
		if (!open) {
			catalogRequested = false;
			return;
		}
		if (catalogRequested) return;
		catalogRequested = true;
		void loadValidationDevices();
	});

	const functionsByDevice = new SvelteMap<string, readonly string[]>();
	// Deliberately non-reactive: in-flight membership only deduplicates the
	// debounced scheduler. A failed request should not schedule a retry loop.
	const functionsInFlight: string[] = [];

	function catalogDevicesInSnippet(snippet: string): string[] {
		const names: string[] = [];
		for (const line of snippet.split(/\r\n|\r|\n/)) {
			const tokens = parseRow(line);
			if (!tokens || (tokens.length !== 7 && tokens.length !== 8)) continue;
			const resolution = resolveDeviceToken(tokens[0], validationDevices);
			if (resolution.kind !== 'unknown' && !names.includes(resolution.device.name)) {
				names.push(resolution.device.name);
			}
		}
		return names;
	}

	const snippetDevices = $derived.by(() => {
		const names: string[] = [];
		for (const step of steps) {
			for (const device of catalogDevicesInSnippet(step.script_snippet)) {
				if (!names.includes(device)) names.push(device);
			}
		}
		return names;
	});

	async function loadFunctionsForDevice(device: string) {
		if (functionsInFlight.includes(device) || functionsByDevice.has(device)) return;
		functionsInFlight.push(device);
		try {
			const result = await listFunctions({
				interface: device,
				sort: 'name',
				order: 'asc',
				page_size: 500
			});
			const names: string[] = [];
			for (const item of result.items) {
				if (item.name && !names.includes(item.name)) names.push(item.name);
			}
			functionsByDevice.set(device, names);
		} catch {
			// Function diagnostics disappear when the catalog cannot be read; the
			// snippet itself remains saveable either way.
		} finally {
			const index = functionsInFlight.indexOf(device);
			if (index >= 0) functionsInFlight.splice(index, 1);
		}
	}

	$effect(() => {
		if (!open) return;
		const needed = snippetDevices.filter(
			(device) => !functionsByDevice.has(device) && !functionsInFlight.includes(device)
		);
		if (!needed.length) return;
		const timer = setTimeout(() => {
			for (const device of needed) void loadFunctionsForDevice(device);
		}, 300);
		return () => clearTimeout(timer);
	});

	const stepIssues = $derived(
		steps.map((step) => validateSnippet(step.script_snippet, validationDevices, functionsByDevice))
	);

	function addStep() {
		steps = [...steps, makeDraftStep()];
	}

	function removeStep(index: number) {
		if (steps.length <= 1) return;
		steps = steps.filter((_, i) => i !== index);
	}

	function moveStep(index: number, delta: -1 | 1) {
		steps = moveDraftStep(steps, index, delta);
	}

	function validateClient(
		normalizedSymptom: string,
		normalizedFinalSolution: string,
		normalizedSteps: TroubleshootingDraftStep[]
	): Record<string, string> {
		const errs: Record<string, string> = {};
		if (!title.trim()) errs.title = 'Title is required';
		if (!description.trim()) errs.description = 'Problem description is required';
		if (!normalizedSymptom) errs.symptom = 'Observed symptom is required';
		if (!normalizedFinalSolution) errs.final_solution = 'Final solution is required';
		if (normalizedSteps.length === 0) errs.steps = 'At least one resolution step is required';
		Object.assign(errs, validateTroubleshootingDraftSteps(normalizedSteps));
		return errs;
	}

	// Devices created inside the dialog become selectable immediately; the
	// parent refreshes its summaries in the background. Functions are created
	// bare (name only) on the current device scope, inheriting the device
	// source when known — details are completed later in the catalog.
	async function createDeviceOption(deviceNameToCreate: string, source?: 'DLL' | 'BUILT-IN') {
		const created = await createDevice(deviceNameToCreate, source);
		const info = { name: created.device_name, source: created.source ?? source ?? '' };
		const index = createdDevices.findIndex(
			(device) => device.name.toLowerCase() === info.name.toLowerCase()
		);
		if (index >= 0) createdDevices[index] = info;
		else createdDevices = [...createdDevices, info];
		await onDevicesChanged?.();
	}

	const deviceSource = $derived(
		deviceSummaries.find((item) => item.device_name === deviceName)?.source ??
			deviceSummaries.find((item) => item.device_name === deviceName)?.sources?.[0] ??
			'DLL'
	);

	async function createFunctionForDevice(name: string, source: 'DLL' | 'BUILT-IN') {
		await createFunction({ source, interface: deviceName, name });
		const catalogued = functionsByDevice.get(deviceName);
		if (catalogued && !catalogued.some((item) => item.toLowerCase() === name.toLowerCase())) {
			functionsByDevice.set(deviceName, [...catalogued, name]);
		}
	}

	async function createCategory(label: string) {
		const created = await createTroubleshootingCategory({ label });
		await onRegistryChanged();
		category = created.key;
		return created;
	}

	async function createProject(label: string) {
		const created = await createTroubleshootingProject({ label });
		await onRegistryChanged();
		if (!projectKeys.includes(created.key)) projectKeys = [...projectKeys, created.key];
		return created;
	}

	async function importGuide(event: Event & { currentTarget: HTMLInputElement }) {
		const file = event.currentTarget.files?.[0];
		event.currentTarget.value = '';
		if (!file || busy || importing) return;
		importing = true;
		importMessage = '';
		generalError = '';
		try {
			const draft = await getTroubleshootingImportDraft(file);
			title = draft.title;
			description = draft.description;
			category = draft.category;
			projectKeys = [...draft.project_keys];
			deviceName = draft.device_name;
			functionName = draft.function_name;
			symptom = draft.symptom;
			rootCause = draft.root_cause;
			finalSolution = draft.final_solution ?? '';
			testLogNormal = draft.test_log_normal;
			testLogDebug = draft.test_log_debug;
			notes = draft.notes;
			steps = draft.steps?.length ? draft.steps.map(makeDraftStep) : [makeDraftStep()];
			fieldErrors = {};
			importMessage = 'Guide loaded. Review it before saving.';
		} catch (err) {
			generalError = formatApiError(err);
		} finally {
			importing = false;
		}
	}

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		if (busy || importing) return;
		generalError = '';
		const normalizedSymptom = trimEmptyListItems(symptom);
		const normalizedFinalSolution = trimEmptyListItems(finalSolution);
		const normalizedSteps = steps.map((s) => ({
			...s,
			instruction: trimEmptyListItems(s.instruction),
			verification: trimEmptyListItems(s.verification)
		}));
		const errs = validateClient(normalizedSymptom, normalizedFinalSolution, normalizedSteps);
		if (Object.keys(errs).length > 0) {
			fieldErrors = errs;
			return;
		}
		fieldErrors = {};
		busy = true;
		const payload: TroubleshootingGuideInput = {
			title: title.trim(),
			description: description.trim(),
			category,
			project_keys: projectKeys,
			device_name: deviceName,
			function_name: functionName.trim(),
			symptom: normalizedSymptom,
			root_cause: trimEmptyListItems(rootCause),
			final_solution: normalizedFinalSolution,
			test_log_normal: testLogNormal,
			test_log_debug: testLogDebug,
			notes,
			steps: normalizedSteps.map((s) => ({
				title: s.title.trim(),
				instruction: s.instruction,
				script_snippet: s.script_snippet,
				verification: s.verification
			}))
		};
		try {
			const saved =
				mode === 'edit' && initialGuide
					? await updateTroubleshootingGuide(initialGuide.id, payload)
					: await createTroubleshootingGuide(payload);
			onSaved(saved);
			onOpenChange(false);
		} catch (err) {
			if (err instanceof ApiError) {
				generalError = err.message;
				if (err.fields) fieldErrors = err.fields;
			} else {
				generalError = err instanceof Error ? err.message : String(err);
			}
		} finally {
			busy = false;
		}
	}
</script>

<Dialog
	{open}
	{onOpenChange}
	title={dialogTitle}
	description={dialogDescription}
	class={mode === 'create' ? 'max-w-[880px]' : 'max-w-[780px]'}
>
	<form class="guide-form" onsubmit={handleSubmit}>
		{#if mode !== 'alternate'}
			<div class="border-border flex flex-wrap items-center gap-2 rounded-md border p-3">
				<label for="single-guide-file" class="text-sm font-semibold">Import from file</label>
				<input
					id="single-guide-file"
					type="file"
					accept={troubleshootingTransferFileTypes}
					onchange={importGuide}
					disabled={busy || importing}
					class="file:bg-muted file:text-foreground block max-w-full text-xs file:mr-2 file:rounded file:border-0 file:px-2 file:py-1"
				/>
				{#if importing || importMessage}
					<span class="text-muted-foreground text-xs" role="status">
						{importing ? 'Loading guide…' : importMessage}
					</span>
				{/if}
			</div>
		{/if}
		{#if mode === 'alternate' && initialGuide}
			<div
				class="border-primary/30 bg-primary/5 text-foreground flex items-start gap-2.5 rounded-md border p-3 text-xs"
			>
				<GitBranchPlus size={15} class="text-primary mt-0.5 shrink-0" />
				<div>
					<span class="font-semibold">Original group:</span>
					<span class="text-muted-foreground ml-1">
						{#if initialGuide.function_name}<Badge variant="outline" class="mx-0.5 font-mono">
								{initialGuide.function_name}
							</Badge>{/if}
						{initialGuide.device_name || 'Global'} / {initialGuide.category}
					</span>
				</div>
			</div>
		{/if}

		{#if generalError}
			<p class="error" role="alert">{generalError}</p>
		{/if}

		<section class="form-section border-border bg-background/50 rounded-md border p-3.5">
			<h3 class="text-foreground text-xs font-semibold tracking-wider uppercase">
				1. Problem & Context Tags
			</h3>
			<div class="mt-2.5 grid gap-3 sm:grid-cols-2">
				<div class="grid gap-1.5 sm:col-span-2">
					<label for="guide-title" class="text-foreground text-xs font-semibold">
						Title <span class="text-destructive">*</span>
					</label>
					<Input
						id="guide-title"
						bind:value={title}
						placeholder="e.g. TX_MULTI_VERIFICATION Power Low Due to Uncalibrated RF Cable Loss"
						aria-invalid={fieldErrors.title ? 'true' : undefined}
						aria-describedby={fieldErrors.title ? 'guide-title-error' : undefined}
						required
					/>
					{#if fieldErrors.title}
						<span id="guide-title-error" class="text-destructive text-xs">{fieldErrors.title}</span>
					{/if}
				</div>

				<div class="grid gap-1.5 sm:col-span-2">
					<label for="guide-description" class="text-foreground text-xs font-semibold">
						Problem Description <span class="text-destructive">*</span>
					</label>
					<Textarea
						id="guide-description"
						rows={2}
						bind:value={description}
						placeholder="Briefly explain when this solution applies and what the reader will verify."
						aria-invalid={fieldErrors.description ? 'true' : undefined}
						aria-describedby={fieldErrors.description ? 'guide-description-error' : undefined}
						required
					/>
					{#if fieldErrors.description}
						<span id="guide-description-error" class="text-destructive text-xs">
							{fieldErrors.description}
						</span>
					{/if}
				</div>

				<div class="grid gap-1.5">
					<label for="guide-device" class="text-foreground text-xs font-semibold">
						Device / Interface Scope
					</label>
					<DevicePicker
						id="guide-device"
						label="Device / Interface Scope"
						blankLabel="Global (All Devices)"
						device={deviceName}
						summaries={deviceSummaries}
						invalid={Boolean(fieldErrors.device_name)}
						describedBy={fieldErrors.device_name ? 'guide-device-error' : undefined}
						fullWidth
						onValueChange={(d) => {
							deviceName = d;
						}}
						onCreateDevice={createDeviceOption}
					/>
					{#if fieldErrors.device_name}
						<span id="guide-device-error" class="text-destructive text-xs">
							{fieldErrors.device_name}
						</span>
					{/if}
				</div>

				<div class="grid gap-1.5">
					<label for="guide-function-name" class="text-foreground text-xs font-semibold">
						Related Function Name
					</label>
					<FunctionNamePicker
						id="guide-function-name"
						device={deviceName}
						bind:value={functionName}
						invalid={Boolean(fieldErrors.function_name)}
						describedBy={fieldErrors.function_name ? 'guide-function-name-error' : undefined}
						defaultSource={deviceSource}
						onCreateFunction={createFunctionForDevice}
					/>
					{#if fieldErrors.function_name}
						<span id="guide-function-name-error" class="text-destructive text-xs">
							{fieldErrors.function_name}
						</span>
					{/if}
				</div>

				<div class="grid gap-1.5">
					<label for="guide-category" class="text-foreground text-xs font-semibold">
						Testing Stage / Category
					</label>
					<div class="registry-field">
						<TroubleshootingRegistryPicker
							id="guide-category"
							items={categories}
							kind="category"
							bind:value={category}
							invalid={Boolean(fieldErrors.category)}
							describedBy={fieldErrors.category ? 'guide-category-error' : undefined}
							onCreate={createCategory}
						/>
					</div>
					{#if fieldErrors.category}
						<span id="guide-category-error" class="text-destructive text-xs">
							{fieldErrors.category}
						</span>
					{/if}
				</div>

				<div class="grid gap-1.5">
					<label for="guide-projects" class="text-foreground text-xs font-semibold">
						Projects
					</label>
					<TroubleshootingProjectPicker
						id="guide-projects"
						items={projects}
						bind:values={projectKeys}
						invalid={Boolean(fieldErrors.project_keys)}
						describedBy={fieldErrors.project_keys ? 'guide-projects-error' : undefined}
						onCreate={createProject}
					/>
					{#if fieldErrors.project_keys}
						<span id="guide-projects-error" class="text-destructive text-xs">
							{fieldErrors.project_keys}
						</span>
					{/if}
				</div>
			</div>
		</section>

		<section class="form-section border-border bg-background/50 rounded-md border p-3.5">
			<h3 class="text-foreground text-xs font-semibold tracking-wider uppercase">
				2. Diagnostic Summary
			</h3>
			<p id="guide-list-hint" class="text-muted-foreground mt-1 text-xs">
				Start a line with <code>-</code> or <code>1.</code> followed by a space to make a list. Press
				Enter twice to finish the list.
			</p>
			<div class="mt-2.5 grid gap-3">
				<div class="grid gap-1.5">
					<label for="guide-symptom" class="text-foreground text-xs font-semibold">
						Observed Symptom / Log Signature <span class="text-destructive">*</span>
					</label>
					<StructuredTextEditor
						id="guide-symptom"
						rows={3}
						bind:value={symptom}
						placeholder="What does the test engineer see in the runner log, console, or measurement report?"
						aria-invalid={fieldErrors.symptom ? 'true' : undefined}
						aria-describedby={fieldErrors.symptom ? 'guide-symptom-error' : 'guide-list-hint'}
						required
					/>
					{#if fieldErrors.symptom}
						<span id="guide-symptom-error" class="text-destructive text-xs">
							{fieldErrors.symptom}
						</span>
					{/if}
				</div>

				<div class="grid gap-1.5">
					<label for="guide-root-cause" class="text-foreground text-xs font-semibold">
						Possible Causes / Hypothesis
					</label>
					<StructuredTextEditor
						id="guide-root-cause"
						rows={3}
						bind:value={rootCause}
						aria-describedby="guide-list-hint"
						placeholder="Why does this happen in the MCV2 script, INI configuration, DUT firmware, or RF station?"
					/>
				</div>

				<div class="grid gap-1.5">
					<label for="guide-final-solution" class="text-foreground text-xs font-semibold">
						Final Solution <span class="text-destructive">*</span>
					</label>
					<StructuredTextEditor
						id="guide-final-solution"
						rows={3}
						bind:value={finalSolution}
						placeholder="What permanently resolves the issue once the cause is confirmed?"
						aria-invalid={fieldErrors.final_solution ? 'true' : undefined}
						aria-describedby={fieldErrors.final_solution
							? 'guide-final-solution-error'
							: 'guide-list-hint'}
						required
					/>
					{#if fieldErrors.final_solution}
						<span id="guide-final-solution-error" class="text-destructive text-xs">
							{fieldErrors.final_solution}
						</span>
					{/if}
				</div>
				<div class="grid gap-1.5">
					<label for="guide-log-normal">Normal Log</label><Textarea
						id="guide-log-normal"
						bind:value={testLogNormal}
					/>
				</div>
				<div class="grid gap-1.5">
					<label for="guide-log-debug">Debug Log</label><Textarea
						id="guide-log-debug"
						bind:value={testLogDebug}
					/>
				</div>
				<div class="grid gap-1.5">
					<label for="guide-notes">Notes</label><StructuredTextEditor
						id="guide-notes"
						rows={3}
						bind:value={notes}
					/>
				</div>
			</div>
		</section>

		<section class="form-section border-border bg-background/50 rounded-md border p-3.5">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<div>
					<h3 class="text-foreground text-xs font-semibold tracking-wider uppercase">
						3. Step-by-Step Resolution Guide ({steps.length})
					</h3>
					<p class="text-muted-foreground text-[11px]">
						Break the fix into clear, verifiable steps. Include optional INI / script examples.
					</p>
				</div>
				<Button type="button" variant="secondary" size="sm" onclick={addStep}>
					<Plus size={14} />
					<span>Add Step</span>
				</Button>
			</div>

			{#if firstStepError}
				<p class="text-destructive mt-2 text-xs" role="alert">{firstStepError}</p>
			{/if}

			<div class="mt-3 grid gap-3">
				{#each steps as step, idx (step.client_id)}
					<div class="border-border bg-card rounded-md border p-3">
						<div class="flex items-center justify-between gap-2">
							<Badge variant="default" class="font-mono">Step {idx + 1}</Badge>
							<div class="flex items-center gap-1">
								<Button
									type="button"
									variant="ghost"
									size="icon"
									aria-label="Move step {idx + 1} up"
									title="Move step up"
									disabled={idx === 0}
									onclick={() => moveStep(idx, -1)}
								>
									<ArrowUp size={14} />
								</Button>
								<Button
									type="button"
									variant="ghost"
									size="icon"
									aria-label="Move step {idx + 1} down"
									title="Move step down"
									disabled={idx === steps.length - 1}
									onclick={() => moveStep(idx, 1)}
								>
									<ArrowDown size={14} />
								</Button>
								<Button
									type="button"
									variant="ghost"
									size="icon"
									aria-label="Remove step {idx + 1}"
									title="Remove step"
									disabled={steps.length <= 1}
									onclick={() => removeStep(idx)}
								>
									<Trash2 size={14} />
								</Button>
							</div>
						</div>

						<div class="mt-2.5 grid gap-2.5">
							<div class="grid gap-1">
								<label for="step-title-{idx}" class="text-foreground text-xs font-semibold">
									Action Headline <span class="text-destructive">*</span>
								</label>
								<Input
									id="step-title-{idx}"
									bind:value={step.title}
									placeholder="e.g. Check TX_TARGET_POWER and POWER tolerance in TEST_SPEC.ini"
									aria-invalid={fieldErrors[`steps.${idx}.title`] ? 'true' : undefined}
									aria-describedby={fieldErrors[`steps.${idx}.title`]
										? `step-title-error-${idx}`
										: undefined}
									required
								/>
								{#if fieldErrors[`steps.${idx}.title`]}
									<span id="step-title-error-{idx}" class="text-destructive text-xs">
										{fieldErrors[`steps.${idx}.title`]}
									</span>
								{/if}
							</div>

							<div class="grid gap-1">
								<label for="step-instruction-{idx}" class="text-foreground text-xs font-semibold">
									Detailed Instruction <span class="text-destructive">*</span>
								</label>
								<StructuredTextEditor
									id="step-instruction-{idx}"
									rows={3}
									bind:value={step.instruction}
									placeholder="Explain exactly what file, parameter, or fixture component to inspect or modify."
									aria-invalid={fieldErrors[`steps.${idx}.instruction`] ? 'true' : undefined}
									aria-describedby={fieldErrors[`steps.${idx}.instruction`]
										? `step-instruction-error-${idx}`
										: 'guide-list-hint'}
									required
								/>
								{#if fieldErrors[`steps.${idx}.instruction`]}
									<span id="step-instruction-error-{idx}" class="text-destructive text-xs">
										{fieldErrors[`steps.${idx}.instruction`]}
									</span>
								{/if}
							</div>

							<div class="grid gap-2.5 sm:grid-cols-2">
								<div class="grid gap-1">
									<label for="step-snippet-{idx}" class="text-foreground text-xs font-semibold">
										Script Line / INI Snippet (optional)
									</label>
									<Textarea
										id="step-snippet-{idx}"
										rows={2}
										class="font-mono text-xs"
										bind:value={step.script_snippet}
										aria-describedby={stepIssues[idx].length
											? `step-snippet-issues-${idx}`
											: undefined}
										placeholder="DLLWIFI_TEST|TX_MULTI_VERIFICATION|ANT=1|POWER=-1.5~1.5|10000|NEXT|FAIL"
									/>
									{#if stepIssues[idx].length}
										<div id="step-snippet-issues-{idx}" class="grid gap-0.5" aria-live="polite">
											{#each stepIssues[idx] as issue (`${issue.line}:${issue.severity}:${issue.message}`)}
												<p
													class={issue.severity === 'error'
														? 'text-destructive text-[11px] leading-4'
														: 'text-warn text-[11px] leading-4'}
												>
													Line {issue.line}: {issue.message}
												</p>
											{/each}
										</div>
									{/if}
								</div>

								<div class="grid gap-1">
									<label
										for="step-verification-{idx}"
										class="text-foreground text-xs font-semibold"
									>
										Expected Verification Result (optional)
									</label>
									<StructuredTextEditor
										id="step-verification-{idx}"
										rows={2}
										bind:value={step.verification}
										aria-describedby="guide-list-hint"
										placeholder="How to confirm this step solved the problem."
									/>
								</div>
							</div>
						</div>
					</div>
				{/each}
			</div>
		</section>

		<div class="dialog-actions flex-wrap">
			<Button type="button" variant="secondary" onclick={() => onOpenChange(false)}>Cancel</Button>
			<Button type="submit" disabled={busy || importing}>
				{busy
					? 'Saving…'
					: mode === 'edit'
						? 'Save Changes'
						: mode === 'alternate'
							? 'Create Alternate Solution'
							: 'Create Guide'}
			</Button>
		</div>
	</form>
</Dialog>

<style>
	.guide-form {
		display: grid;
		gap: 14px;
	}
</style>
