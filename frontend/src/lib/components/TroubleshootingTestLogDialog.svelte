<script lang="ts">
	import { parseTestLog, type LogFailure } from '#lib/test-log-parse.ts';
	import Button from '#lib/components/ui/button.svelte';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';

	// Client-side extraction of failures from a production debug log
	// (Debug_DUT_*.txt). Either input suffices: a picked file is read with
	// FileReader when extracting, otherwise the pasted text is parsed.
	// Picking a failure hands it to the parent, which closes this dialog and
	// opens the guide editor prefilled from the failure.
	let {
		onClose,
		onPick
	}: {
		onClose: () => void;
		onPick: (failure: LogFailure) => void;
	} = $props();

	let file = $state<File>();
	let pasted = $state('');
	let failures = $state<LogFailure[]>();
	let extracting = $state(false);
	let error = $state('');

	function readFileText(target: File): Promise<string> {
		return new Promise((resolve, reject) => {
			const reader = new FileReader();
			reader.onload = () => resolve(String(reader.result ?? ''));
			reader.onerror = () => reject(reader.error ?? new Error('Could not read the log file.'));
			reader.readAsText(target);
		});
	}

	async function extract() {
		if (extracting) return;
		extracting = true;
		error = '';
		failures = undefined;
		try {
			let text = '';
			if (file) {
				text = await readFileText(file);
			} else if (pasted.trim()) {
				text = pasted;
			} else {
				error = 'Choose a log file or paste log text first.';
				return;
			}
			failures = parseTestLog(text).failures;
		} catch (err) {
			error = err instanceof Error ? err.message : String(err);
		} finally {
			extracting = false;
		}
	}

	function messagePreview(message: string): string {
		return message.length > 80 ? `${message.slice(0, 80)}…` : message;
	}
</script>

<Dialog
	open
	title="New Guide from Test Log"
	description="Extract the failures recorded in a production debug log and pick one to prefill a new guide."
	onOpenChange={(open) => {
		if (!open && !extracting) onClose();
	}}
>
	<div class="grid gap-4">
		<section class="border-border grid gap-3 rounded-md border p-3" aria-label="Test log source">
			<div class="grid gap-1.5">
				<label for="test-log-file" class="text-sm font-semibold">Log file</label>
				<input
					id="test-log-file"
					type="file"
					accept=".txt,.log"
					disabled={extracting}
					class="file:bg-muted file:text-foreground block max-w-full text-xs file:mr-2 file:rounded file:border-0 file:px-2 file:py-1"
					onchange={(event) => {
						file = event.currentTarget.files?.[0];
					}}
				/>
			</div>
			<div class="grid gap-1.5">
				<label for="test-log-paste" class="text-sm font-semibold">Or paste log text</label>
				<Textarea
					id="test-log-paste"
					rows={5}
					class="font-mono text-xs"
					bind:value={pasted}
					disabled={extracting}
					placeholder="Paste the contents of a Debug_DUT log here…"
				/>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<Button variant="secondary" size="sm" disabled={extracting} onclick={extract}>
					{extracting ? 'Extracting…' : 'Extract failures'}
				</Button>
				<span class="text-muted-foreground text-xs"> If both are provided, the file is used. </span>
			</div>
		</section>

		{#if error}
			<p class="text-destructive text-sm" role="alert">{error}</p>
		{/if}

		{#if failures}
			{#if failures.length === 0}
				<p class="text-muted-foreground text-sm" role="status">No failures found in this log.</p>
			{:else}
				<section class="grid gap-1.5" aria-label="Extracted failures">
					<p class="text-muted-foreground text-xs" role="status">
						{failures.length}
						{failures.length === 1 ? 'failure' : 'failures'} found — pick one to start a guide.
					</p>
					<ul
						class="border-border divide-border max-h-56 divide-y overflow-y-auto rounded-md border"
					>
						{#each failures as failure, index (`${failure.section}|${failure.label}|${index}`)}
							<li>
								<button
									type="button"
									class="hover:bg-muted/40 grid w-full min-w-0 cursor-pointer gap-0.5 px-3 py-2 text-left"
									onclick={() => onPick(failure)}
								>
									<span class="text-sm font-medium break-words">
										{failure.section} · {failure.functionName} · {failure.errcode || 'no errcode'}
									</span>
									<span class="text-muted-foreground text-xs break-words">
										{messagePreview(failure.message)}
									</span>
								</button>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
		{/if}

		<div class="dialog-actions">
			<Button variant="outline" disabled={extracting} onclick={onClose}>Cancel</Button>
		</div>
	</div>
</Dialog>
