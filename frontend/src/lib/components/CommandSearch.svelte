<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { searchCatalog, type SearchResponse, type SearchHit } from '#lib/search.ts';
	import { flattenGroups, nextIndex } from '#lib/search-navigation.ts';
	import Dialog from '#lib/components/ui/dialog.svelte';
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
	const flat = $derived(flattenGroups(result?.groups ?? []));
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
		}, 200);
	}
	$effect(() => {
		const value = term;
		untrack(() => schedule(value));
	});
	onMount(() => {
		const key = (event: KeyboardEvent) => {
			if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
				event.preventDefault();
				setOpen(!open);
			}
		};
		window.addEventListener('keydown', key);
		return () => window.removeEventListener('keydown', key);
	});
	function setOpen(next: boolean) {
		open = next;
		if (next) {
			void tick().then(() => inputEl?.focus());
		} else {
			controller?.abort();
			loading = false;
			activeIndex = -1;
		}
	}
	function keydown(event: KeyboardEvent) {
		if (event.key === 'Escape') {
			open = false;
			inputEl?.blur();
		} else if (event.key === 'ArrowDown') {
			event.preventDefault();
			activeIndex = nextIndex(activeIndex, 1, flat.length);
		} else if (event.key === 'ArrowUp') {
			event.preventDefault();
			activeIndex = nextIndex(activeIndex, -1, flat.length);
		} else if (event.key === 'Enter' && flat[activeIndex]) {
			event.preventDefault();
			void visit(flat[activeIndex]);
		}
	}
	async function visit(hit: SearchHit) {
		setOpen(false);
		term = '';
		result = null;
		// eslint-disable-next-line svelte/no-navigation-without-resolve -- backend search hits carry exact deep links
		await goto(hit.href);
	}
</script>

<button
	class="search-trigger"
	type="button"
	aria-keyshortcuts="Meta+K Control+K"
	onclick={() => setOpen(true)}
>
	<Search size={15} /><span>Search catalog…</span><kbd>Ctrl K</kbd>
</button>
<Dialog {open} onOpenChange={setOpen} title="Search catalog" class="max-w-[720px]">
	<div class="palette-input">
		<Search size={16} />
		<input
			role="combobox"
			aria-expanded={open}
			aria-controls="catalog-search-results"
			aria-autocomplete="list"
			aria-haspopup="listbox"
			bind:this={inputEl}
			bind:value={term}
			placeholder="Search devices, Functions, sequences and guides…"
			aria-label="Search catalog"
			onkeydown={keydown}
		/>
	</div>
	{#if term.trim() || loading}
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
	{:else}<p class="state empty-state">
			Type to search the catalog. Enter opens the selected result.
		</p>{/if}
</Dialog>

<style>
	.search-trigger {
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
		cursor: pointer;
		font-size: 13px;
	}
	.search-trigger span {
		flex: 1;
		overflow: hidden;
		text-align: left;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.palette-input {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 0 10px;
		height: 40px;
		border: 1px solid var(--border);
		border-radius: 9px;
		color: var(--muted-foreground);
	}
	.palette-input input {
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
		margin-top: 8px;
		max-height: min(430px, 55dvh);
		overflow: auto;
		padding: 5px;
		border: 1px solid var(--border);
		border-radius: 12px;
		background: var(--popover);
		box-shadow: 0 18px 48px rgb(0 0 0/0.18);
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
		.search-trigger {
			width: 180px;
		}
		kbd {
			display: none;
		}
	}
</style>
