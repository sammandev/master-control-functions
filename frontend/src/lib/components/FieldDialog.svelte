<script lang="ts">
	import Dialog from '#lib/components/ui/dialog.svelte';
	import Input from '#lib/components/ui/input.svelte';
	import Textarea from '#lib/components/ui/textarea.svelte';
	import Select from '#lib/components/ui/select.svelte';
	import Button from '#lib/components/ui/button.svelte';
	import { ApiError } from '#lib/client.ts';
	import type { FunctionField, FunctionFieldInput } from '#lib/function-fields.ts';

	let {
		open,
		kindLabel,
		field = null,
		fields,
		onClose,
		onSubmit
	}: {
		open: boolean;
		kindLabel: string;
		field?: FunctionField | null;
		fields: readonly FunctionField[];
		onClose: () => void;
		onSubmit: (body: FunctionFieldInput) => Promise<void>;
	} = $props();

	let form = $state({
		name: '',
		position: '',
		required: '',
		description: '',
		type: 'string',
		unit: '',
		default_value: '',
		allowed_values: '',
		cardinality: 'SINGLE',
		value_pattern: ''
	});
	let errors = $state<Record<string, string>>({});
	let saving = $state(false);
	const requiredOptions = [
		{ value: 'required', label: 'Required' },
		{ value: 'optional', label: 'Optional' }
	];
	const typeOptions = ['string', 'int', 'double', 'list[int]'].map((v) => ({
		value: v,
		label: v
	}));
	const cardinalityOptions = ['SINGLE', 'MULTIPLE'].map((v) => ({ value: v, label: v }));

	$effect(() => {
		if (!open) return;
		form = {
			name: field?.name ?? '',
			position: field?.position == null ? '' : String(field.position),
			required: field ? (field.required ? 'required' : 'optional') : '',
			description: field?.description ?? '',
			type: field?.type || 'string',
			unit: field?.unit ?? '',
			default_value: field?.default_value ?? '',
			allowed_values: field?.allowed_values ?? '',
			cardinality: field?.cardinality || 'SINGLE',
			value_pattern: field?.value_pattern ?? ''
		};
		errors = {};
	});

	async function submit() {
		const positionText = String(form.position ?? '').trim();
		const position = positionText ? Number(positionText) : null;
		const name = form.name.trim();
		const description = form.description.trim();
		const validation: Record<string, string> = {};
		if (!name) validation.name = 'Enter a name.';
		if (!description) validation.description = 'Enter a description.';
		if (form.required !== 'required' && form.required !== 'optional') {
			validation.required = 'Choose Required or Optional.';
		}
		if (
			position !== null &&
			fields.some((other) => other.id !== field?.id && other.position === position)
		) {
			validation.position = `Position ${position} is already in use.`;
		}
		errors = validation;
		if (Object.keys(validation).length) return;
		saving = true;
		try {
			await onSubmit({
				name,
				position,
				required: form.required === 'required',
				description,
				type: form.type,
				unit: form.unit.trim(),
				default_value: form.default_value.trim() || null,
				allowed_values: form.allowed_values.trim(),
				cardinality: form.cardinality.trim(),
				value_pattern: form.value_pattern.trim()
			});
			onClose();
		} catch (error) {
			if (error instanceof ApiError) errors = error.fields;
			else errors.form = error instanceof Error ? error.message : String(error);
		} finally {
			saving = false;
		}
	}
</script>

<Dialog
	{open}
	onOpenChange={(next) => {
		if (!next) onClose();
	}}
	title={`${field ? 'Edit' : 'Add'} ${kindLabel}`}
	class="max-w-[780px]"
>
	<form
		class="crud-form"
		onsubmit={(event) => {
			event.preventDefault();
			void submit();
		}}
	>
		<div class="field">
			<label for="field-name">
				Name <span class="required-mark" aria-hidden="true">*</span>
			</label><Input
				id="field-name"
				bind:value={form.name}
				required
				aria-invalid={!!errors.name}
				aria-describedby={errors.name ? 'field-name-error' : undefined}
			/>{#if errors.name}<small id="field-name-error" role="alert">{errors.name}</small>{/if}
		</div>
		<div class="field">
			<label for="field-position">Position</label><Input
				id="field-position"
				bind:value={form.position}
				type="number"
				placeholder="Optional order"
				aria-invalid={!!errors.position}
				aria-describedby={errors.position ? 'field-position-error' : undefined}
			/>{#if errors.position}<small id="field-position-error" role="alert">
					{errors.position}
				</small>{/if}
		</div>
		<div class="field">
			<label for="field-type">Type</label><Select
				id="field-type"
				bind:value={form.type}
				options={typeOptions}
				searchable={false}
			/>{#if errors.type}<small>{errors.type}</small>{/if}
		</div>
		<div class="field">
			<label for="field-unit">Unit</label><Input
				id="field-unit"
				bind:value={form.unit}
			/>{#if errors.unit}<small>{errors.unit}</small>{/if}
		</div>
		<div class="field">
			<label for="field-required">
				Required <span class="required-mark" aria-hidden="true">*</span>
			</label>
			<Select
				id="field-required"
				bind:value={form.required}
				options={requiredOptions}
				searchable={false}
				required
				placeholder="Choose Required or Optional"
				invalid={!!errors.required}
				describedBy={errors.required ? 'field-required-error' : undefined}
			/>
			{#if errors.required}<small id="field-required-error" role="alert">
					{errors.required}
				</small>{/if}
		</div>
		<div class="field">
			<label for="field-default">Default value</label><Input
				id="field-default"
				bind:value={form.default_value}
			/>{#if errors.default_value}<small>{errors.default_value}</small>{/if}
		</div>
		<div class="field field-wide">
			<label for="field-description">
				Description <span class="required-mark" aria-hidden="true">*</span>
			</label>
			<Textarea
				id="field-description"
				bind:value={form.description}
				required
				aria-invalid={!!errors.description}
				aria-describedby={errors.description ? 'field-description-error' : undefined}
			/>{#if errors.description}<small id="field-description-error" role="alert">
					{errors.description}
				</small>{/if}
		</div>
		<div class="field">
			<label for="field-allowed">Allowed values</label><Input
				id="field-allowed"
				bind:value={form.allowed_values}
				placeholder="CSV or range"
			/>{#if errors.allowed_values}<small>{errors.allowed_values}</small>{/if}
		</div>
		<div class="field">
			<label for="field-cardinality">Cardinality</label><Select
				id="field-cardinality"
				bind:value={form.cardinality}
				options={cardinalityOptions}
				searchable={false}
			/>{#if errors.cardinality}<small>{errors.cardinality}</small>{/if}
		</div>
		<div class="field field-wide">
			<label for="field-pattern">Value pattern</label><Input
				id="field-pattern"
				bind:value={form.value_pattern}
			/>{#if errors.value_pattern}<small>{errors.value_pattern}</small>{/if}
		</div>
		{#if errors.form}<p class="form-error field-wide">{errors.form}</p>{/if}
		<div class="dialog-actions">
			<Button variant="outline" onclick={onClose}>Cancel</Button><Button
				type="submit"
				disabled={saving}
			>
				{saving ? 'Saving…' : 'Save'}
			</Button>
		</div>
	</form>
</Dialog>

<style>
	label {
		color: var(--muted-foreground);
		font-size: 12px;
		font-weight: 650;
	}
	.required-mark {
		color: var(--destructive);
	}
	small,
	.form-error {
		color: var(--destructive);
		font-size: 11px;
		margin: 0;
	}
	.dialog-actions {
		display: flex;
		justify-content: end;
		gap: 8px;
	}
</style>
