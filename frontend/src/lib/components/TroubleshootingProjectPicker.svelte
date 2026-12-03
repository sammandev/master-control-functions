<script lang="ts">
	import { Popover } from 'bits-ui';
	import { Check, ChevronDown, Plus, Search } from '@lucide/svelte';
	import type { TroubleshootingProject } from '#lib/troubleshooting-registry.ts';

	let {
		items,
		values = $bindable([]),
		id,
		invalid = false,
		describedBy,
		onCreate
	}: {
		items: TroubleshootingProject[];
		values?: string[];
		id?: string;
		invalid?: boolean;
		describedBy?: string;
		onCreate: (label: string) => Promise<TroubleshootingProject>;
	} = $props();

	let open = $state(false);
	let term = $state('');
	let error = $state('');
	let creating = $state(false);
	let createdItems = $state<TroubleshootingProject[]>([]);

	const allItems = $derived.by(() => {
		const known = new Set(items.map((item) => item.key));
		return [...items, ...createdItems.filter((item) => !known.has(item.key))].toSorted(
			(left, right) => left.sort_order - right.sort_order
		);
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
			? values
					.map((key) => allItems.find((item) => item.key === key)?.label ?? key)
					.join(', ')
			: 'Select projects'
	);
	const hasExactMatch = $derived(
		allItems.some(
			(item) =>
				item.label.trim().toLocaleLowerCase() === normalizedTerm ||
				item.key.trim().toLocaleLowerCase() === normalizedTerm
		)
	);
	const canCreate = $derived(normalizedTerm.length > 0 && !hasExactMatch);

	function toggleValue(key: string) {
		values = values.includes(key) ? values.filter((value) => value !== key) : [...values, key];
	}

	async function createItem() {
		const label = term.trim();
		if (!canCreate || creating || !label) return;
		creating = true;
		error = '';
		try {
			const item = await onCreate(label);
			createdItems = [...createdItems, item];
			if (!values.includes(item.key)) values = [...values, item.key];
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
		}
	}}
>
	<Popover.Trigger
		{id}
		aria-haspopup="dialog"
		aria-expanded={open}
		aria-label={`Projects: ${selectedLabel}`}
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
			aria-label="Choose projects"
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
					aria-label="Search projects"
					placeholder="Search projects"
					autocomplete="off"
					class="border-border bg-background placeholder:text-muted-foreground focus-visible:outline-ring h-10 w-full rounded-[4px] border pr-3 pl-9 text-sm focus-visible:outline-2"
					value={term}
					oninput={(event) => {
						term = event.currentTarget.value;
						error = '';
					}}
				/>
			</div>

			<div role="listbox" aria-label="Projects" aria-multiselectable="true" class="max-h-64 overflow-y-auto overscroll-contain">
				{#each filteredItems as item (item.key)}
					<button
						type="button"
						role="option"
						aria-selected={values.includes(item.key)}
						class="hover:bg-accent relative flex min-h-10 w-full cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-2 text-left text-sm outline-none aria-selected:font-semibold"
						onclick={() => toggleValue(item.key)}
					>
						<span class="flex min-w-0 flex-col gap-0.5">
							<span class="truncate">{item.label}</span>
						</span>
						{#if values.includes(item.key)}<Check />{/if}
					</button>
				{/each}
			</div>

			{#if canCreate}
				<button
					type="button"
					disabled={creating}
					class="border-border hover:bg-accent focus-visible:outline-ring mt-2 flex min-h-10 w-full items-center gap-2 rounded-sm border px-2 py-2 text-left text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-1 disabled:cursor-wait disabled:opacity-60"
					onclick={createItem}
				>
					<Plus data-icon="inline-start" />
					{creating ? 'Creating…' : `Create “${term.trim()}”`}
				</button>
			{:else if filteredItems.length === 0}
				<p role="status" class="text-muted-foreground px-2 py-3 text-sm">No matching projects.</p>
			{/if}

			{#if error}
				<p role="alert" class="text-destructive px-2 pt-2 text-sm">{error}</p>
			{/if}
		</Popover.Content>
	</Popover.Portal>
</Popover.Root>
