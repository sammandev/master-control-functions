<script lang="ts">
	import { Popover } from 'bits-ui';
	import { ChevronDown, Plus, Search } from '@lucide/svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import Select from '#lib/components/ui/select.svelte';

	type Source = 'DLL' | 'BUILT-IN';
	type Option = { key: string; label: string };

	let {
		items,
		values = $bindable([]),
		id,
		label,
		placeholder,
		invalid = false,
		describedBy,
		onCreate,
		onOpen,
		loading = false,
		createSource,
		selectValue
	}: {
		items: readonly Option[];
		values?: string[];
		id?: string;
		label: string;
		placeholder: string;
		invalid?: boolean;
		describedBy?: string;
		onCreate?: (label: string, source: Source) => Promise<Option>;
		onOpen?: () => void;
		loading?: boolean;
		createSource?: Source;
		selectValue?: (values: string[], key: string) => string[];
	} = $props();

	let open = $state(false);
	let term = $state('');
	let error = $state('');
	let creating = $state(false);
	let source = $state<Source>('DLL');
	let createdItems = $state<Option[]>([]);

	const allItems = $derived.by(() => {
		const known = new SvelteMap(items.map((item) => [item.key, item]));
		for (const item of createdItems) if (!known.has(item.key)) known.set(item.key, item);
		for (const key of values) if (!known.has(key)) known.set(key, { key, label: key });
		return [...known.values()];
	});
	const normalizedTerm = $derived(term.trim().toLocaleLowerCase());
	const filteredItems = $derived(
		allItems.filter((item) => {
			if (!normalizedTerm) return true;
			return [item.label, item.key]
				.filter(Boolean)
				.some((field) => field?.toLocaleLowerCase().includes(normalizedTerm));
		})
	);
	const selectedLabel = $derived(
		values.length
			? values.map((key) => allItems.find((item) => item.key === key)?.label ?? key).join(', ')
			: placeholder
	);
	const hasExactMatch = $derived(
		allItems.some(
			(item) =>
				item.label.trim().toLocaleLowerCase() === normalizedTerm ||
				item.key.trim().toLocaleLowerCase() === normalizedTerm
		)
	);
	const canCreate = $derived(!loading && normalizedTerm.length > 0 && !hasExactMatch);

	function toggleValue(key: string) {
		values = selectValue
			? selectValue(values, key)
			: values.includes(key)
				? values.filter((value) => value !== key)
				: [...values, key];
	}

	async function createItem() {
		const label = term.trim();
		if (!onCreate || !canCreate || creating || !label) return;
		creating = true;
		error = '';
		try {
			const item = await onCreate(label, source);
			createdItems = [...createdItems, item];
			if (!values.includes(item.key)) toggleValue(item.key);
			term = '';
			open = false;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : String(cause);
		} finally {
			creating = false;
		}
	}
</script>

<Popover.Root
	bind:open
	onOpenChange={(next) => {
		if (next) {
			term = '';
			error = '';
			source = createSource ?? 'DLL';
			onOpen?.();
		}
	}}
>
	<Popover.Trigger
		{id}
		aria-haspopup="dialog"
		aria-expanded={open}
		aria-label={`${label}: ${selectedLabel}`}
		aria-invalid={invalid || undefined}
		aria-describedby={describedBy}
		class="border-border bg-card text-foreground focus-visible:outline-ring flex h-10 w-full min-w-0 items-center justify-between gap-2 rounded-[4px] border px-3 py-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2"
	>
		<span class="min-w-0 truncate text-left">{selectedLabel}</span>
		<ChevronDown data-icon="inline-end" />
	</Popover.Trigger>
	<Popover.Portal>
		<Popover.Content
			role="dialog"
			aria-label={`Choose ${label}`}
			sideOffset={6}
			align="start"
			class="border-border bg-card text-foreground z-50 w-[360px] max-w-[calc(100vw-32px)] rounded-[4px] border p-2 shadow-md"
			onOpenAutoFocus={(event) => {
				event.preventDefault();
				(event.currentTarget as HTMLElement | null)
					?.querySelector<HTMLInputElement>('input')
					?.focus({ preventScroll: true });
			}}
		>
			<div class="border-border relative mb-2 border-b pb-2">
				<Search class="text-muted-foreground absolute top-2.5 left-2.5" />
				<input
					aria-label={`Search ${label.toLowerCase()}`}
					placeholder="Search options"
					autocomplete="off"
					class="border-border bg-background placeholder:text-muted-foreground focus-visible:outline-ring h-10 w-full rounded-[4px] border pr-3 pl-9 text-sm focus-visible:outline-2"
					value={term}
					oninput={(event) => {
						term = event.currentTarget.value;
						error = '';
					}}
				/>
			</div>

			<div role="group" aria-label={label} class="max-h-64 overflow-y-auto overscroll-contain">
				{#each filteredItems as item (item.key)}
					<label
						class="hover:bg-accent flex min-h-9 cursor-pointer items-center gap-2 rounded-sm px-2 py-1.5 text-sm"
					>
						<input
							type="checkbox"
							class="accent-primary size-4 shrink-0"
							checked={values.includes(item.key)}
							onchange={() => toggleValue(item.key)}
						/>
						<span class="min-w-0 break-words">{item.label}</span>
					</label>
				{/each}
			</div>

			{#if onCreate && canCreate}
				{#if createSource}
					<div class="mt-2 flex items-center gap-2 text-xs">
						Source
						<Select
							ariaLabel="Source"
							bind:value={source}
							inline
							searchable={false}
							class="h-7 flex-1 text-xs"
							options={[
								{ value: 'DLL', label: 'DLL' },
								{ value: 'BUILT-IN', label: 'BUILT-IN' }
							]}
						/>
					</div>
				{/if}
				<button
					type="button"
					disabled={creating}
					class="border-border hover:bg-accent focus-visible:outline-ring mt-2 flex min-h-10 w-full items-center gap-2 rounded-sm border px-2 py-2 text-left text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-1 disabled:cursor-wait disabled:opacity-60"
					onclick={createItem}
				>
					<Plus data-icon="inline-start" />
					{creating ? 'Creating…' : `Create “${term.trim()}”`}
				</button>
			{:else if loading || filteredItems.length === 0}
				<p role="status" class="text-muted-foreground px-2 py-3 text-sm">
					{loading ? 'Loading options...' : 'No matching options.'}
				</p>
			{/if}

			{#if error}
				<p role="alert" class="text-destructive px-2 pt-2 text-sm">{error}</p>
			{/if}
		</Popover.Content>
	</Popover.Portal>
</Popover.Root>
