<script lang="ts">
	import { copyText } from '#lib/clipboard.ts';

	let { language = '', text }: { language?: string; text: string } = $props();
</script>

<figure class="markdown-code-block">
	<figcaption>
		<span>{language || 'text'}</span>
		<button type="button" aria-label="Copy code" onclick={() => copyText(text)}>Copy</button>
	</figcaption>
	<pre><code>{text}</code></pre>
</figure>

<style>
	.markdown-code-block {
		margin: 0.8rem 0;
		overflow: hidden;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: color-mix(in oklab, var(--muted), transparent 35%);
	}

	figcaption {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 0.35rem 0.55rem;
		border-bottom: 1px solid var(--border);
		color: var(--muted-foreground);
		font-size: 0.72rem;
	}

	button {
		padding: 0.1rem 0.35rem;
		border: 0;
		border-radius: 0.25rem;
		background: transparent;
		color: var(--primary);
		font: inherit;
		font-weight: 600;
		cursor: pointer;
	}

	button:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: 2px;
	}

	pre {
		margin: 0;
		padding: 0.7rem;
		overflow: auto;
		font-family: var(--font-mono);
		font-size: 0.8rem;
		line-height: 1.55;
		white-space: pre-wrap;
	}
</style>
