<script lang="ts">
	import { Combobox, Popover } from 'bits-ui';
	import { Check, ChevronDown, Plus, Search, X } from '@lucide/svelte';
	import { listFunctions } from '#lib/api.ts';
	import Select from '#lib/components/ui/select.svelte';

	// Function-name combobox scoped to a device/interface: options come from
	// the catalog, and an unmatched search term can be created as a bare
	// function on the device through onCreateFunction. The value is plain
	// free text — guides may reference names the catalog does not know.
	let {
		device,
		value = $bindable(''),
		id,
		invalid = false,
		describedBy,
		defaultSource = 'DLL',
		onCreateFunction
	}: {
		device: string;
		value?: string;
		id?: string;
		invalid?: boolean;
		describedBy?: string;
		/** Preselected source for the create form — usually the owning
		 * device's type. */
		defaultSource?: 'DLL' | 'BUILT-IN';
		/** Creates the named function on the current device scope; throw to
		 * surface the error inline. */
		onCreateFunction: (name: string, source: 'DLL' | 'BUILT-IN') => Promise<void>;
	} = $props();

	// bits-ui treats an empty item value as "no selection", so the clearing
	// option uses a sentinel mapped back to '' on selection.
	const NONE = '__none__';

	let open = $state(false);
	let term = $state('');
	let input = $state<HTMLInputElement | null>(null);
	let names = $state<string[]>([]);
	let loading = $state(false);
	let error = $state('');
	let creating = $state(false);
	let createError = $state('');
	let createOpen = $state(false);
	let createSource = $state<'DLL' | 'BUILT-IN'>('DLL');
	let loadedFor = $state<string | null>(null);
	// Names created through this picker, merged in case a reload has not
	// happened yet.
	let createdNames = $state<string[]>([]);

	const scopeLabel = $derived(device || 'Global');
	const allNames = $derived(
		[...new Set([...names, ...createdNames])].sort((a, b) => a.localeCompare(b))
	);
	const normalizedTerm = $derived(term.trim().toLocaleLowerCase());
	const filtered = $derived(
		normalizedTerm
			? allNames.filter((name) => name.toLocaleLowerCase().includes(normalizedTerm))
			: allNames
	);
	const hasExactMatch = $derived(
		allNames.some((name) => name.toLocaleLowerCase() === normalizedTerm)
	);
	const canCreate = $derived(normalizedTerm.length > 0 && !hasExactMatch);
	const selectedLabel = $derived(value || 'Select function');

	async function loadOptions() {
		if (loading) return;
		loading = true;
		error = '';
		try {
			const res = await listFunctions({
				interface: device || undefined,
				sort: 'name',
				order: 'asc',
				page_size: 500
			});
			names = [...new Set(res.items.map((item) => item.name).filter(Boolean))];
			loadedFor = device;
		} catch (cause) {
			error = cause instanceof Error ? cause.message : String(cause);
		} finally {
			loading = false;
		}
	}

	async function createFunctionOption() {
		const name = term.trim();
		if (!canCreate || creating || !name) return;
		creating = true;
		createError = '';
		try {
			await onCreateFunction(name, createSource);
			if (!createdNames.includes(name)) createdNames = [...createdNames, name];
			value = name;
			term = '';
			open = false;
		} catch (cause) {
			createError = cause instanceof Error ? cause.message : String(cause);
		} finally {
			creating = false;
		}
	}
</script>

<Popover.Root
	bind:open
	onOpenChange={(next) => {
		term = '';
		createError = '';
		createOpen = false;
		if (next && loadedFor !== device) void loadOptions();
	}}
>
	<Popover.Trigger
		{id}
		aria-haspopup="dialog"
		aria-expanded={open}
		aria-label={`Related Function Name: ${selectedLabel}`}
		aria-invalid={invalid || undefined}
		aria-describedby={describedBy}
		class="border-border bg-card text-foreground focus-visible:outline-ring flex h-10 w-full min-w-0 items-center justify-between gap-2 rounded-[4px] border px-3 py-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2"
	>
		<span class="min-w-0 truncate text-left font-mono" class:text-muted-foreground={!value}>
			{selectedLabel}
		</span>
		<ChevronDown size={16} class="shrink-0 opacity-50" />
	</Popover.Trigger>
	<Popover.Portal>
		<Popover.Content
			role="dialog"
			aria-label="Choose function"
			sideOffset={6}
			align="start"
			class="border-border bg-card text-foreground z-50 w-[360px] max-w-[calc(100vw-32px)] rounded-[4px] border p-2 shadow-md"
			onOpenAutoFocus={(event) => {
				event.preventDefault();
				input?.focus({ preventScroll: true });
			}}
		>
			<Combobox.Root
				type="single"
				value={value || NONE}
				inputValue={term}
				open={true}
				allowDeselect={false}
				onValueChange={(next) => {
					if (next === undefined) return;
					value = next === NONE ? '' : next;
					term = '';
					open = false;
				}}
			>
				<div class="border-border relative mb-2 border-b pb-2">
					<Search size={16} class="text-muted-foreground absolute top-2.5 left-2.5" />
					<Combobox.Input
						bind:ref={input}
						aria-label="Search functions"
						placeholder="Search functions"
						autocomplete="off"
						class="border-border bg-background placeholder:text-muted-foreground focus-visible:outline-ring h-9 w-full rounded-[4px] border pr-9 pl-9 text-sm focus-visible:outline-2"
						oninput={(event) => {
							term = event.currentTarget.value;
							createError = '';
						}}
					/>
					{#if term}
						<button
							type="button"
							aria-label="Clear function search"
							title="Clear function search"
							class="text-muted-foreground focus-visible:outline-ring absolute top-0.5 right-0.5 grid size-8 place-items-center rounded-sm focus-visible:outline-2"
							onclick={() => {
								term = '';
								input?.focus();
							}}
						>
							<X size={16} />
						</button>
					{/if}
				</div>
				{#if loading}
					<p role="status" class="text-muted-foreground px-2 py-3 text-sm">Loading functions…</p>
				{/if}
				{#if error}
					<div role="alert" class="text-destructive px-2 py-3 text-sm">
						{error}
						<button type="button" class="ml-2 underline" onclick={loadOptions}>Retry</button>
					</div>
				{/if}
				<Combobox.ContentStatic>
					<Combobox.Viewport class="max-h-64 overflow-y-auto overscroll-contain">
						<Combobox.Item
							value={NONE}
							label="None (no function)"
							class="data-[highlighted]:bg-accent text-muted-foreground relative flex min-h-9 cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-2 text-sm outline-none data-[selected]:font-semibold"
						>
							{#snippet children({ selected })}
								<span>None (no function)</span>
								{#if selected}<Check size={16} class="shrink-0" />{/if}
							{/snippet}
						</Combobox.Item>
						{#each filtered as name (name)}
							<Combobox.Item
								value={name}
								label={name}
								class="data-[highlighted]:bg-accent relative flex min-h-9 cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-2 text-sm outline-none data-[selected]:font-semibold"
							>
								{#snippet children({ selected })}
									<span class="min-w-0 font-mono break-all">{name}</span>
									{#if selected}<Check size={16} class="shrink-0" />{/if}
								{/snippet}
							</Combobox.Item>
						{:else}
							{#if !loading && !error && !canCreate}
								<p role="status" class="text-muted-foreground px-2 py-3 text-sm">
									No functions match your search.
								</p>
							{/if}
						{/each}
					</Combobox.Viewport>
				</Combobox.ContentStatic>
				{#if canCreate}
					{#if !createOpen}
						<button
							type="button"
							class="border-border hover:bg-accent focus-visible:outline-ring mt-2 flex min-h-9 w-full items-center gap-2 rounded-sm border px-2 py-2 text-left text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-1"
							onclick={() => {
								createSource = defaultSource;
								createOpen = true;
							}}
						>
							<Plus size={16} class="shrink-0" />
							<span class="min-w-0 truncate">
								Create function “{term.trim()}” on {scopeLabel}
							</span>
						</button>
					{:else}
						<div class="border-border mt-2 grid gap-2 rounded-sm border p-2">
							<p class="text-foreground truncate text-sm font-medium">
								Create function “{term.trim()}” on {scopeLabel}
							</p>
							<div class="text-muted-foreground flex items-center gap-2 text-xs">
								<span>Source</span>
								<Select
									ariaLabel="Source"
									bind:value={createSource}
									inline
									searchable={false}
									class="h-7 flex-1 text-xs"
									options={[
										{ value: 'DLL', label: 'DLL' },
										{ value: 'BUILT-IN', label: 'BUILT-IN' }
									]}
								/>
							</div>
							<div class="flex items-center justify-end gap-1.5">
								<button
									type="button"
									class="text-muted-foreground hover:bg-accent focus-visible:outline-ring h-7 rounded-sm px-2 text-xs focus-visible:outline-2"
									onclick={() => (createOpen = false)}
								>
									Cancel
								</button>
								<button
									type="button"
									disabled={creating}
									class="border-primary bg-primary text-primary-foreground focus-visible:outline-ring h-7 rounded-sm border px-2 text-xs font-medium focus-visible:outline-2 disabled:cursor-wait disabled:opacity-60"
									onclick={createFunctionOption}
								>
									{creating ? 'Creating…' : 'Create'}
								</button>
							</div>
						</div>
					{/if}
				{/if}
				{#if createError}
					<p role="alert" class="text-destructive px-2 pt-2 text-sm">{createError}</p>
				{/if}
			</Combobox.Root>
		</Popover.Content>
	</Popover.Portal>
</Popover.Root>
