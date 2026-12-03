<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { searchCatalog, type SearchResponse, type SearchHit } from '#lib/search.ts';
	import { flattenGroups, nextIndex, splitHighlight } from '#lib/search-palette.ts';
	import { clearRecentSearches, loadRecentSearches, rememberSearch } from '#lib/search-history.ts';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import { Search, CornerDownLeft } from '@lucide/svelte';

	let term = $state(''),
		result = $state<SearchResponse | null>(null),
		open = $state(false),
		loading = $state(false),
		activeIndex = $state(-1),
		selectedTypes = $state<string[]>([]),
		recents = $state<string[]>([]),
		inputEl = $state<HTMLInputElement | null>(null);
	let controller: AbortController | undefined,
		timer: ReturnType<typeof setTimeout> | undefined,
		requestToken = 0;
	const flat = $derived(flattenGroups(result?.groups ?? []));
	const contextTypes = new Set(['parameter', 'criterion', 'example']);
	const typeFilter = $derived(selectedTypes.join(','));
	const searchTypes = [
		'device',
		'function',
		'parameter',
		'criterion',
		'example',
		'sequence',
		'troubleshooting',
		'review'
	];
	function focusInput() {
		void tick().then(() => inputEl?.focus());
	}
	function toggleType(type: string) {
		selectedTypes = selectedTypes.includes(type)
			? selectedTypes.filter((item) => item !== type)
			: [...selectedTypes, type];
		focusInput();
	}
	function chooseRecent(value: string) {
		term = value;
		focusInput();
	}
	function schedule(value: string, types: string) {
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
				result = await searchCatalog(value, {
					limit: 5,
					signal: controller.signal,
					types: types ? types.split(',') : []
				});
			} catch (e) {
				if ((e as Error).name !== 'AbortError') result = { query: value, groups: [] };
			} finally {
				if (token === requestToken) loading = false;
			}
		}, 200);
	}
	$effect(() => {
		const value = term;
		const types = typeFilter;
		untrack(() => schedule(value, types));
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
			recents = loadRecentSearches();
			focusInput();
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
		rememberSearch(term);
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
	<div class="type-chips" aria-label="Search type filters">
		{#each searchTypes as type (type)}
			<button
				type="button"
				class="search-type-chip"
				class:active={selectedTypes.includes(type)}
				aria-pressed={selectedTypes.includes(type)}
				onclick={() => toggleType(type)}
			>
				{type}
			</button>
		{/each}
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
							{#if contextTypes.has(hit.type) && hit.snippet}
								<span class="result-context">{hit.subtitle}</span>
							{/if}
							<strong>
								{#each splitHighlight(hit.title, term) as part, index (index)}
									{#if part.match}<mark>{part.text}</mark>{:else}{part.text}{/if}
								{/each}
							</strong>
							<small>
								{#each splitHighlight(hit.snippet || hit.subtitle || hit.device, term) as part, index (index)}
									{#if part.match}<mark>{part.text}</mark>{:else}{part.text}{/if}
								{/each}
							</small><CornerDownLeft size={13} />
						</button>
					{/each}
				{/each}
			{/if}
		</div>
	{:else}<div class="state empty-state">
			<p>Type to search the catalog. Enter opens the selected result.</p>
			{#if recents.length}
				<div class="recent-searches" aria-label="Recent searches">
					{#each recents as recent (recent)}
						<button type="button" onclick={() => chooseRecent(recent)}>{recent}</button>
					{/each}
					<button
						type="button"
						class="clear-recents"
						onclick={() => {
							clearRecentSearches();
							recents = [];
							focusInput();
						}}
					>
						Clear recents
					</button>
				</div>
			{/if}
		</div>{/if}
	<div class="palette-footer" aria-label="Keyboard shortcuts">
		<span>↑↓ Navigate</span><span>Enter Open</span><span>Esc Close</span>
	</div>
</Dialog>

<style>
	.search-trigger {
		display: flex;
		align-items: center;
		gap: 7px;
		width: 100%;
		max-width: 560px;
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
	.palette-input:focus-within {
		border-color: var(--ring);
		box-shadow: 0 0 0 1px var(--ring);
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
	.palette-input input:focus {
		box-shadow: none;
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
	.result-context {
		display: block;
		margin-bottom: 1px;
		overflow: hidden;
		color: var(--primary);
		font-size: 10px;
		font-weight: 650;
		text-overflow: ellipsis;
		white-space: nowrap;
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
	.type-chips {
		display: flex;
		flex-wrap: wrap;
		gap: 5px;
		margin-top: 8px;
	}
	.search-type-chip {
		padding: 3px 7px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--background);
		color: var(--muted-foreground);
		cursor: pointer;
		font-size: 10px;
	}
	.search-type-chip.active {
		border-color: var(--primary);
		background: var(--primary);
		color: var(--primary-foreground);
	}
	.results mark {
		border-radius: 2px;
		background: color-mix(in srgb, var(--primary) 24%, transparent);
		color: inherit;
		padding: 0 1px;
	}
	.empty-state {
		padding: 12px;
	}
	.empty-state p {
		margin: 0 0 8px;
	}
	.recent-searches {
		display: flex;
		flex-wrap: wrap;
		gap: 5px;
	}
	.recent-searches button {
		padding: 4px 8px;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--background);
		color: var(--foreground);
		cursor: pointer;
		font-size: 11px;
	}
	.recent-searches .clear-recents {
		color: var(--muted-foreground);
	}
	.palette-footer {
		display: flex;
		justify-content: flex-end;
		gap: 14px;
		margin-top: 8px;
		padding-top: 8px;
		border-top: 1px solid var(--border);
		color: var(--muted-foreground);
		font-size: 10px;
	}
	@media (max-width: 900px) {
		kbd {
			display: none;
		}
	}
</style>
