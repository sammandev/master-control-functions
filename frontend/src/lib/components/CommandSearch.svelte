<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { searchCatalog, type SearchResponse, type SearchHit } from '#lib/search.ts';
	import { Search, CornerDownLeft } from '@lucide/svelte';

	let term = $state(''),
		result = $state<SearchResponse | null>(null),
		open = $state(false),
		loading = $state(false),
		activeIndex = $state(-1),
		inputEl = $state<HTMLInputElement | null>(null);
	let controller: AbortController | undefined,
		timer: ReturnType<typeof setTimeout> | undefined,
		requestToken = 0;
	const flat = $derived((result?.groups ?? []).flatMap((group) => group.items));
	function schedule(value: string) {
		clearTimeout(timer);
		controller?.abort();
		activeIndex = -1;
		if (!value.trim()) {
			result = null;
			loading = false;
			return;
		}
		loading = true;
		const token = ++requestToken;
		timer = setTimeout(async () => {
			controller = new AbortController();
			try {
				result = await searchCatalog(value, { limit: 5, signal: controller.signal });
			} catch (e) {
				if ((e as Error).name !== 'AbortError') result = { query: value, groups: [] };
			} finally {
				if (token === requestToken) loading = false;
			}
		}, 180);
	}
	$effect(() => {
		const value = term;
		untrack(() => schedule(value));
	});
	onMount(() => {
		const key = (event: KeyboardEvent) => {
			if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
				event.preventDefault();
				inputEl?.focus();
				open = true;
			}
		};
		window.addEventListener('keydown', key);
		return () => window.removeEventListener('keydown', key);
	});
	function keydown(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			open = false;
			inputEl?.blur();
		} else if (event.key === 'ArrowDown') {
			event.preventDefault();
			activeIndex = Math.min(activeIndex + 1, flat.length - 1);
		} else if (event.key === 'ArrowUp') {
			event.preventDefault();
			activeIndex = Math.max(activeIndex - 1, 0);
		} else if (event.key === 'Enter' && flat[activeIndex]) {
			event.preventDefault();
			void visit(flat[activeIndex]);
		}
	}
	async function visit(hit: SearchHit) {
		open = false;
		term = '';
		result = null; // eslint-disable-next-line svelte/no-navigation-without-resolve -- backend search hits carry exact deep links
		await goto(hit.href);
	}
</script>

<div
	class="command-search"
	role="combobox"
	aria-expanded={open}
	aria-haspopup="listbox"
	aria-controls="catalog-search-results"
>
	<Search size={15} />
	<input
		role="combobox"
		aria-expanded={open}
		aria-controls="catalog-search-results"
		aria-autocomplete="list"
		bind:this={inputEl}
		bind:value={term}
		placeholder="Search catalog…"
		aria-label="Search catalog"
		onfocus={() => (open = true)}
		oninput={() => (open = true)}
		onkeydown={keydown}
		onblur={() => setTimeout(() => (open = false), 120)}
	/>
	<kbd>Ctrl K</kbd>
	{#if open && (term.trim() || loading)}
		<div id="catalog-search-results" class="results" role="listbox">
			{#if loading}<p class="state">Searching…</p>{:else if !flat.length}<p class="state">
					No matches
				</p>{:else}
				{#each result?.groups ?? [] as group (group.type)}
					<div class="group"><span>{group.label}</span><em>{group.total}</em></div>
					{#each group.items as hit (group.type + hit.id)}
						{@const index = flat.indexOf(hit)}
						<button
							class:active={index === activeIndex}
							role="option"
							aria-selected={index === activeIndex}
							onclick={() => void visit(hit)}
						>
							<strong>{hit.title}</strong><small>{hit.subtitle || hit.device}</small><CornerDownLeft
								size={13}
							/>
						</button>
					{/each}
				{/each}
			{/if}
		</div>
	{/if}
</div>

<style>
	.command-search {
		position: relative;
		display: flex;
		align-items: center;
		gap: 7px;
		width: min(360px, 32vw);
		height: 34px;
		padding: 0 8px;
		border: 1px solid var(--border);
		border-radius: 8px;
		background: var(--background);
		color: var(--muted-foreground);
	}
	input {
		min-width: 0;
		flex: 1;
		border: 0;
		outline: 0;
		background: transparent;
		color: var(--foreground);
		font-size: 13px;
	}
	kbd {
		padding: 2px 5px;
		border: 1px solid var(--border);
		border-radius: 4px;
		font-size: 10px;
		color: var(--muted-foreground);
	}
	.results {
		position: absolute;
		top: calc(100% + 7px);
		left: 0;
		right: 0;
		max-height: 430px;
		overflow: auto;
		padding: 5px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--popover);
		box-shadow: 0 18px 48px rgb(0 0 0/0.18);
		z-index: 60;
	}
	.state {
		margin: 12px;
		color: var(--muted-foreground);
		font-size: 12px;
	}
	.group {
		display: flex;
		justify-content: space-between;
		padding: 8px 8px 4px;
		color: var(--muted-foreground);
		font-size: 10px;
		font-weight: 800;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.group em {
		font-style: normal;
	}
	.results button {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 2px 10px;
		width: 100%;
		padding: 8px;
		border: 0;
		border-radius: 8px;
		background: transparent;
		color: var(--foreground);
		text-align: left;
		cursor: pointer;
	}
	.results button:hover,
	.results button.active {
		background: var(--accent);
	}
	.results strong {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		font-size: 12px;
	}
	.results small {
		grid-column: 1;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		color: var(--muted-foreground);
		font-size: 11px;
	}
	@media (max-width: 900px) {
		.command-search {
			width: 180px;
		}
		kbd {
			display: none;
		}
	}
</style>
