<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { deleteDevice } from '#lib/devices.ts';
	import { formatApiError } from '#lib/client.ts';
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Label from '#lib/components/ui/label.svelte';
	import Button from '#lib/components/ui/button.svelte';

	// Shared delete confirmation for a Device: the destructive scope is large
	// (owned Functions, fields and examples), so the operator types the exact
	// confirmation before the button enables. Used by the device directory
	// and the device overview header.
	let {
		deviceName,
		open = $bindable(false),
		onDeleted
	}: {
		deviceName: string;
		open?: boolean;
		onDeleted?: () => void;
	} = $props();

	let confirmation = $state('');
	let deleteError = $state('');
	let deleting = $state(false);
	const expectedConfirmation = $derived(`DELETE ${deviceName}`);

	$effect(() => {
		if (open) {
			confirmation = '';
			deleteError = '';
		}
	});

	async function confirmRemove() {
		if (deleting || confirmation !== expectedConfirmation) return;
		deleting = true;
		deleteError = '';
		try {
			await deleteDevice(deviceName, confirmation);
			toast.success('Device deleted');
			open = false;
			onDeleted?.();
		} catch (e) {
			deleteError = formatApiError(e);
		} finally {
			deleting = false;
		}
	}
</script>

<Dialog
	{open}
	onOpenChange={(next) => {
		if (!deleting) open = next;
	}}
	title={`Delete ${deviceName}?`}
	description="Permanently deletes this Device, its Functions, their owned Parameters, Criteria and Examples, and grammar/key audits. Data belonging to other Devices is preserved. A device used by Sequence steps or Troubleshooting guides cannot be deleted. This cannot be undone."
>
	{#if deleteError}<div class="banner-error" role="alert">{deleteError}</div>{/if}
	<form
		onsubmit={(event) => {
			event.preventDefault();
			void confirmRemove();
		}}
	>
		<div class="field">
			<Label for="delete-device-confirmation">Type {expectedConfirmation} to confirm</Label>
			<Input
				id="delete-device-confirmation"
				bind:value={confirmation}
				disabled={deleting}
				autocomplete="off"
				spellcheck={false}
			/>
		</div>
		<div class="mt-4 flex justify-end gap-2">
			<Button variant="outline" disabled={deleting} onclick={() => (open = false)}>
				Cancel
			</Button>
			<Button
				type="submit"
				variant="destructive"
				disabled={deleting || confirmation !== expectedConfirmation}
			>
				{deleting ? 'Deleting...' : 'Delete'}
			</Button>
		</div>
	</form>
</Dialog>
