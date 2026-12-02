<script lang="ts">
	import type { HTMLTextareaAttributes } from 'svelte/elements';
	import { getListEdit } from '#lib/structured-text.ts';
	import MarkdownRenderer from '#lib/components/markdown/MarkdownRenderer.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';

	let {
		value = $bindable(''),
		onkeydown,
		enablePreview = false,
		...rest
	}: Omit<HTMLTextareaAttributes, 'value'> & { value?: string; enablePreview?: boolean } = $props();
	let mode = $state<'write' | 'preview'>('write');

	const handleKeydown: NonNullable<HTMLTextareaAttributes['onkeydown']> = (event) => {
		onkeydown?.(event);
		const textarea = event.currentTarget;
		if (
			event.defaultPrevented ||
			event.isComposing ||
			event.altKey ||
			event.ctrlKey ||
			event.metaKey ||
			event.shiftKey ||
			(event.key !== 'Enter' && event.key !== 'Backspace') ||
			textarea.readOnly ||
			textarea.selectionStart !== textarea.selectionEnd
		)
			return;

		const edit = getListEdit(textarea.value, textarea.selectionStart, event.key);
		if (!edit) return;
		event.preventDefault();
		textarea.setSelectionRange(edit.start, edit.end);
		const command = edit.text ? 'insertText' : 'delete';
		if (!textarea.ownerDocument.execCommand(command, false, edit.text)) {
			textarea.setRangeText(edit.text, edit.start, edit.end, 'end');
		}
		value = textarea.value;
	};
</script>

<div class="structured-text-editor">
	{#if enablePreview}
		<div class="editor-mode-tabs" role="tablist" aria-label="Text editing mode">
			<button
				type="button"
				role="tab"
				aria-label="Write"
				aria-selected={mode === 'write'}
				class:active={mode === 'write'}
				onclick={() => (mode = 'write')}
			>
				Write
			</button>
			<button
				type="button"
				role="tab"
				aria-label="Preview"
				aria-selected={mode === 'preview'}
				class:active={mode === 'preview'}
				onclick={() => (mode = 'preview')}
			>
				Preview
			</button>
		</div>
	{/if}
	{#if !enablePreview || mode === 'write'}
		<Textarea {...rest} bind:value onkeydown={handleKeydown} />
	{:else}
		<div class="editor-preview" aria-label="Markdown preview">
			{#if value.trim()}
				<MarkdownRenderer text={value} />
			{:else}
				<p class="preview-empty">Nothing to preview.</p>
			{/if}
		</div>
	{/if}
</div>

<style>
	.structured-text-editor {
		display: grid;
		gap: 0.35rem;
	}

	.editor-mode-tabs {
		display: inline-flex;
		width: fit-content;
		padding: 0.15rem;
		border: 1px solid var(--border);
		border-radius: 0.45rem;
		background: var(--muted);
	}

	.editor-mode-tabs button {
		padding: 0.2rem 0.55rem;
		border: 0;
		border-radius: 0.32rem;
		background: transparent;
		color: var(--muted-foreground);
		font-size: 0.72rem;
		font-weight: 600;
		cursor: pointer;
	}

	.editor-mode-tabs button.active {
		background: var(--card);
		color: var(--foreground);
		box-shadow: 0 0 0 1px var(--border);
	}

	.editor-mode-tabs button:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}

	.editor-preview {
		min-height: 5.5rem;
		padding: 0.55rem 0.7rem;
		border: 1px solid var(--input);
		border-radius: var(--radius);
		background: var(--background);
		font-size: 0.86rem;
	}

	.preview-empty {
		margin: 0;
		color: var(--muted-foreground);
		font-size: 0.8rem;
	}
</style>
