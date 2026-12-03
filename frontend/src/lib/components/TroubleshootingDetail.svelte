<script lang="ts">
	import { untrack } from 'svelte';
	import {
		AlertTriangle,
		CheckCircle2,
		ChevronDown,
		Copy,
		Download,
		FileCode2,
		GitBranchPlus,
		Layers,
		Pencil,
		Trash2
	} from '@lucide/svelte';
	import { toast } from 'svelte-sonner';
	import { copyText } from '#lib/clipboard.ts';
	import {
		categoryLabel,
		fetchTroubleshootingGuideMarkdown,
		formatTroubleshootingAiContext,
		type TroubleshootingGuideDetail,
		type TroubleshootingGuideListItem
	} from '#lib/troubleshooting.ts';
	import type { TroubleshootingCategory } from '#lib/troubleshooting-registry.ts';
	import GuideFeedback from '#lib/components/docs/GuideFeedback.svelte';
	import MarkdownRenderer from '#lib/components/markdown/MarkdownRenderer.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';

	let {
		guide,
		relatedGuides = [],
		loadingRelated = false,
		categories = [],
		onSelectGuide,
		onAddAlternate,
		onEdit,
		onExport,
		onDelete
	}: {
		guide: TroubleshootingGuideDetail;
		relatedGuides?: TroubleshootingGuideListItem[];
		loadingRelated?: boolean;
		categories?: TroubleshootingCategory[];
		onSelectGuide: (id: number) => void;
		onAddAlternate: (guide: TroubleshootingGuideDetail) => void;
		onEdit: (guide: TroubleshootingGuideDetail) => void;
		onExport: (guide: TroubleshootingGuideDetail) => void;
		onDelete: (guide: TroubleshootingGuideDetail) => void;
	} = $props();

	let logTab = $state<'normal' | 'debug'>(
		untrack(() => (!guide.test_log_normal && guide.test_log_debug ? 'debug' : 'normal'))
	);
	const activeLog = $derived(logTab === 'normal' ? guide.test_log_normal : guide.test_log_debug);
	const documentScopeLabel = $derived(
		`${guide.device_name || 'Global'} / ${guide.function_name || categoryLabel(guide.category, categories)}`
	);
	const updatedLabel = $derived.by(() => {
		const updated = new Date(guide.updated_at);
		if (Number.isNaN(updated.getTime())) return guide.updated_at;
		const days = Math.floor((Date.now() - updated.getTime()) / 86400000);
		if (days <= 0) return 'today';
		if (days === 1) return 'yesterday';
		if (days < 14) return `${days} days ago`;
		return updated.toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	});

	async function copyAiContext() {
		const text = formatTroubleshootingAiContext(guide, relatedGuides);
		await copyText(text);
	}

	async function copyMarkdown() {
		try {
			await copyText(await fetchTroubleshootingGuideMarkdown(guide.id));
		} catch (error) {
			toast.error(error instanceof Error ? error.message : String(error));
		}
	}

	function viewMarkdown() {
		window.open(`/api/troubleshooting/${guide.id}/markdown`, '_blank', 'noopener');
	}
</script>

<article class="detail-stack documentation-page">
	<header class="detail-head documentation-hero">
		<div class="document-title-row">
			<div class="document-heading-copy">
				<p class="document-scope" aria-label="Guide scope">{documentScopeLabel}</p>
				<h2>{guide.title}</h2>
			</div>
		</div>

		{#if guide.description}
			<div class="guide-description"><MarkdownRenderer text={guide.description} /></div>
		{/if}

		<p class="freshness-metadata" title={guide.updated_at}>
			<span>Last updated</span>
			{updatedLabel}
		</p>

		<div class="document-actions action-row">
			<div class="copy-page-split">
				<Button
					variant="secondary"
					size="sm"
					disabled={loadingRelated}
					title="Copy structured diagnostic context for AI assistants"
					onclick={copyAiContext}
					class="copy-page-main"
				>
					<Copy size={14} />
					<span>Copy page</span>
				</Button>
				<DropdownMenu.Root>
					<DropdownMenu.Trigger
						aria-label="Copy page options"
						title="Copy page options"
						class="copy-page-menu-trigger"
					>
						<ChevronDown size={14} />
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="start" class="w-44">
						<DropdownMenu.Item onclick={copyAiContext}>Copy page</DropdownMenu.Item>
						<DropdownMenu.Item onclick={copyMarkdown}>Copy Markdown</DropdownMenu.Item>
						<DropdownMenu.Item onclick={viewMarkdown}>View as Markdown</DropdownMenu.Item>
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			</div>
			<Button variant="secondary" size="sm" onclick={() => onExport(guide)}>
				<Download size={14} />
				<span>Export</span>
			</Button>
			<Button
				variant="secondary"
				size="sm"
				title="Document another solution in this group"
				onclick={() => onAddAlternate(guide)}
			>
				<GitBranchPlus size={14} />
				<span>Add Alternate Solution</span>
			</Button>
			<Button variant="secondary" size="sm" onclick={() => onEdit(guide)}>
				<Pencil size={14} />
				<span>Edit</span>
			</Button>
			<Button variant="destructive" size="sm" onclick={() => onDelete(guide)}>
				<Trash2 size={14} />
				<span>Delete</span>
			</Button>
		</div>
	</header>

	<div class="documentation-body">
		<div class="documentation-sections">
			<section id="guide-symptom" class="doc-section">
				<div class="doc-section-heading">
					<AlertTriangle size={15} class="text-warn shrink-0" />
					<h3 class="text-muted-foreground text-xs font-semibold tracking-wider uppercase">
						Observed Symptom / Log Signature
					</h3>
				</div>
				<MarkdownRenderer text={guide.symptom} class="mt-2" />
			</section>

			<section id="guide-root-cause" class="doc-section">
				<div class="doc-section-heading">
					<FileCode2 size={15} class="text-primary shrink-0" />
					<h3 class="text-muted-foreground text-xs font-semibold tracking-wider uppercase">
						Possible Causes / Hypothesis
					</h3>
				</div>
				<MarkdownRenderer text={guide.root_cause || 'No root cause recorded yet.'} class="mt-2" />
			</section>

			<section id="guide-final-solution" class="doc-section">
				<div class="doc-section-heading">
					<CheckCircle2 size={15} class="text-primary shrink-0" />
					<h3 class="text-muted-foreground text-xs font-semibold tracking-wider uppercase">
						Final Solution
					</h3>
				</div>
				{#if guide.final_solution}
					<MarkdownRenderer text={guide.final_solution} class="mt-2" />
				{:else}
					<p class="text-muted-foreground mt-2 text-sm">Not specified.</p>
				{/if}
			</section>
		</div>

		{#if guide.test_log_normal || guide.test_log_debug}
			<section id="guide-test-log" aria-label="Test Log Indication" class="doc-section">
				<div class="log-reference-card">
					<div class="log-reference-toolbar">
						<div class="log-reference-controls">
							<h3>Test Log Indication</h3>
							<div class="log-segmented-control" role="radiogroup" aria-label="Test log">
								<label class:active={logTab === 'normal'}>
									<input
										class="sr-only"
										type="radio"
										name="test-log-{guide.id}"
										value="normal"
										disabled={!guide.test_log_normal}
										bind:group={logTab}
									/>
									<span>Normal Log</span>
								</label>
								<label class:active={logTab === 'debug'}>
									<input
										class="sr-only"
										type="radio"
										name="test-log-{guide.id}"
										value="debug"
										disabled={!guide.test_log_debug}
										bind:group={logTab}
									/>
									<span>Debug Log</span>
								</label>
							</div>
						</div>
						<Button
							variant="ghost"
							size="sm"
							class="h-6 px-2 text-xs"
							disabled={!activeLog}
							onclick={() => copyText(activeLog)}
						>
							<Copy size={12} />
							<span>Copy</span>
						</Button>
					</div>
					<pre
						class="log-output text-foreground m-0 overflow-x-auto p-2.5 font-mono text-xs leading-relaxed whitespace-pre">{activeLog}</pre>
				</div>
			</section>
		{/if}
		{#if guide.notes}
			<section id="guide-notes" class="doc-section">
				<h3>Notes</h3>
				<MarkdownRenderer text={guide.notes} />
			</section>
		{/if}

		<section id="guide-resolution" class="doc-section resolution-section" aria-labelledby="resolution-heading">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<h3 id="resolution-heading" class="text-foreground text-sm font-semibold">
					Step-by-Step Resolution Guide
				</h3>
				<span class="text-muted-foreground text-xs">
					{guide.steps.length}
					{guide.steps.length === 1 ? 'step' : 'steps'}
				</span>
			</div>

			<ol role="list" class="mt-3.5 grid list-none gap-3 p-0">
				{#each guide.steps as step (step.position)}
					<li class="step-card">
						<div class="flex flex-wrap items-center gap-2">
							<span
								class="bg-primary/10 text-primary inline-flex items-center rounded px-1.5 py-0.5 font-mono text-xs font-semibold"
							>
								Step {step.position}
							</span>
							<h4 class="text-foreground text-sm font-semibold">
								{step.title}
							</h4>
						</div>

						<MarkdownRenderer text={step.instruction} class="mt-1.5" />

						{#if step.script_snippet}
							<div class="border-border bg-card mt-2.5 overflow-hidden rounded border">
								<div
									class="border-border bg-muted/40 flex items-center justify-between border-b px-2.5 py-1"
								>
									<span class="text-muted-foreground font-mono text-[11px]">
										Script / INI Reference
									</span>
									<Button
										variant="ghost"
										size="sm"
										class="h-6 px-2 text-xs"
										onclick={() => copyText(step.script_snippet)}
									>
										<Copy size={12} />
										<span>Copy</span>
									</Button>
								</div>
								<pre
									class="text-foreground m-0 overflow-x-auto p-2.5 font-mono text-xs leading-relaxed">{step.script_snippet}</pre>
							</div>
						{/if}

						{#if step.verification}
							<div
								class="border-border bg-accent/30 text-foreground mt-2.5 flex items-start gap-2 rounded border px-2.5 py-1.5 text-xs"
							>
								<CheckCircle2 size={14} class="text-primary mt-0.5 shrink-0" />
								<div class="min-w-0">
									<p class="font-semibold">Expected Verification:</p>
									<MarkdownRenderer
										text={step.verification}
										class="text-muted-foreground mt-0.5 gap-1 text-xs"
									/>
								</div>
							</div>
						{/if}
					</li>
				{/each}
			</ol>
		</section>

		{#key guide.id}<GuideFeedback {guide} />{/key}
		{#if loadingRelated}
			<section
				id="guide-alternatives"
				aria-label="Alternative Solutions"
				class="doc-section alternative-section"
			>
				<p class="text-muted-foreground text-xs" role="status">Loading alternative solutions…</p>
			</section>
		{:else if relatedGuides.length > 0}
			<section
				id="guide-alternatives"
				aria-label="Alternative Solutions"
				class="doc-section alternative-section"
			>
				<div class="flex flex-col gap-1">
					<div class="flex items-center gap-2">
						<Layers size={15} class="text-primary shrink-0" />
						<h3
							class="alternative-solutions-title text-foreground text-xs font-semibold tracking-wide uppercase"
						>
							Alternative Solutions ({relatedGuides.length})
						</h3>
					</div>
					<p class="text-muted-foreground text-xs">
						Choose another solution in this group if needed.
					</p>
				</div>
				<div class="alternative-list">
					{#each relatedGuides as sibling (sibling.id)}
						<button
							type="button"
							class="alternative-button alternative-card"
							onclick={() => onSelectGuide(sibling.id)}
						>
							<div class="flex w-full items-center justify-between gap-2">
								<span class="text-foreground line-clamp-1 text-xs font-semibold">
									{sibling.title}
								</span>
							</div>
							<p class="alternative-card-summary text-muted-foreground text-xs">
								{sibling.description || sibling.symptom}
							</p>
							<div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px]">
								{#if sibling.function_name}
									<span class="text-muted-foreground font-mono">{sibling.function_name}</span>
								{/if}
								<span class="text-muted-foreground">
									{sibling.function_name ? '· ' : ''}{sibling.step_count}
									{sibling.step_count === 1 ? 'step' : 'steps'}
								</span>
							</div>
						</button>
					{/each}
				</div>
			</section>
		{/if}
	</div>
</article>

<style>
	.freshness-metadata {
		margin: 8px 0 0;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	.detail-stack {
		display: grid;
		gap: 18px;
		align-content: start;
		max-width: 760px;
	}
	.documentation-hero {
		padding: 4px 0 20px;
		border-bottom: 1px solid var(--border);
	}
	.document-title-row {
		display: block;
	}
	.document-heading-copy {
		min-width: 0;
	}
	.documentation-hero h2 {
		margin: 0;
		color: var(--foreground);
		font-size: clamp(24px, 3vw, 32px);
		font-weight: 680;
		letter-spacing: -0.025em;
		line-height: 1.18;
		overflow-wrap: anywhere;
	}
	.document-scope {
		margin: 0 0 7px;
		color: var(--device-badge-foreground);
		font-family: var(--font-mono, monospace);
		font-size: 11px;
		font-weight: 700;
		letter-spacing: 0.025em;
		text-transform: uppercase;
	}
	.guide-description {
		max-width: 68ch;
		margin: 10px 0 0;
		color: var(--muted-foreground);
		font-size: 14px;
		line-height: 1.6;
	}
	.document-actions {
		margin-top: 12px;
		justify-content: flex-start;
	}
	.copy-page-split {
		display: inline-flex;
		min-width: 0;
	}
	.copy-page-split :global(.copy-page-main) {
		border-top-right-radius: 0;
		border-bottom-right-radius: 0;
	}
	:global(.copy-page-menu-trigger) {
		display: inline-flex;
		height: 28px;
		align-items: center;
		justify-content: center;
		padding: 0 7px;
		border: 1px solid var(--border);
		border-left: 0;
		border-radius: 0 4px 4px 0;
		background: var(--popover);
		color: var(--foreground);
		cursor: pointer;
	}
	:global(.copy-page-menu-trigger:hover) {
		background: var(--accent);
	}
	.documentation-body {
		display: grid;
		gap: 16px;
		align-content: start;
	}
	.action-row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
	}
	.documentation-sections {
		display: grid;
		gap: 24px;
	}
	.doc-section {
		min-width: 0;
		scroll-margin-top: 24px;
	}
	.doc-section + .doc-section {
		padding-top: 22px;
		border-top: 1px solid var(--border);
	}
	.resolution-section {
		padding-top: 22px;
		border-top: 1px solid var(--border);
	}
	.doc-section-heading {
		display: flex;
		align-items: center;
		gap: 8px;
		margin-bottom: 8px;
	}
	.doc-section .doc-section-heading h3 {
		margin: 0;
	}
	.doc-section h3 {
		margin: 0 0 8px;
		color: var(--foreground);
		font-size: 15px;
		font-weight: 680;
		letter-spacing: -0.01em;
	}
	.doc-section :global(p) {
		line-height: 1.65;
	}
	.log-reference-card {
		min-width: 0;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
	}
	.log-reference-toolbar {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		padding: 6px 8px 6px 10px;
		border-bottom: 1px solid var(--border);
		background: color-mix(in srgb, var(--muted) 42%, transparent);
	}
	.log-reference-controls {
		display: flex;
		min-width: 0;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px 12px;
	}
	.log-reference-toolbar h3 {
		margin: 0;
		color: var(--muted-foreground);
		font-family: var(--font-mono, monospace);
		font-size: 11px;
		font-weight: 650;
		letter-spacing: 0;
	}
	.log-segmented-control {
		display: inline-flex;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--background);
	}
	.log-segmented-control label {
		display: inline-flex;
		align-items: center;
		padding: 3px 8px;
		color: var(--muted-foreground);
		cursor: pointer;
		font-size: 11px;
		font-weight: 600;
		line-height: 1.2;
		transition:
			background 120ms ease,
			color 120ms ease;
	}
	.log-segmented-control label + label {
		border-left: 1px solid var(--border);
	}
	.log-segmented-control label.active {
		background: var(--primary);
		color: var(--primary-foreground);
	}
	.log-segmented-control label:has(input:disabled) {
		cursor: not-allowed;
		opacity: 0.48;
	}
	.log-segmented-control label:has(input:focus-visible) {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.log-output {
		min-width: 0;
		margin: 0;
		overflow-x: auto;
		padding: 10px;
		color: var(--foreground);
		font-family: var(--font-mono, monospace);
		font-size: 12px;
		line-height: 1.55;
		white-space: pre;
	}
	.step-card {
		min-width: 0;
		padding: 18px 0 4px;
		border-top: 1px solid var(--border);
	}
	.alternative-section {
		padding-top: 4px;
		border-top: 0;
	}
	.alternative-list {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
		gap: 10px;
		margin-top: 12px;
	}
	.alternative-button {
		display: grid;
		gap: 6px;
		width: 100%;
		min-width: 0;
		padding: 12px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--card);
		text-align: left;
		cursor: pointer;
		transition:
			border-color 140ms ease,
			background 140ms ease,
			transform 140ms ease;
	}
	.alternative-button:hover {
		border-color: var(--device-accent);
		background: var(--device-soft);
		transform: translateY(-1px);
	}
	.alternative-button:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.alternative-card-summary {
		display: -webkit-box;
		margin: 0;
		overflow: hidden;
		line-height: 1.45;
		-webkit-box-orient: vertical;
		line-clamp: 2;
		-webkit-line-clamp: 2;
	}
	@media (max-width: 760px) {
		.document-title-row {
			display: grid;
		}
		.document-actions {
			justify-content: flex-start;
		}
	}
</style>
