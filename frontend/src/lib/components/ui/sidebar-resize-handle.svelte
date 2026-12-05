<script lang="ts">
	let {
		label,
		controls,
		side,
		width,
		min,
		max,
		onResize,
		class: className
	}: {
		label: string;
		controls: string;
		side: 'left' | 'right';
		width: number;
		min: number;
		max: number;
		onResize: (width: number) => void;
		class?: string;
	} = $props();
	let drag: { id: number; x: number; width: number } | null = null;
	let dragging = $state(false);
	function resize(value: number) {
		onResize(Math.min(max, Math.max(min, Math.round(value))));
	}
	function pointerDown(event: PointerEvent & { currentTarget: HTMLDivElement }) {
		if (!event.isPrimary || event.button !== 0) return;
		event.preventDefault();
		event.currentTarget.focus({ preventScroll: true });
		event.currentTarget.setPointerCapture(event.pointerId);
		drag = { id: event.pointerId, x: event.clientX, width };
		dragging = true;
	}
	function pointerMove(event: PointerEvent) {
		if (drag?.id !== event.pointerId) return;
		resize(drag.width + (event.clientX - drag.x) * (side === 'left' ? 1 : -1));
	}
	function endDrag(event: PointerEvent) {
		if (drag?.id !== event.pointerId) return;
		drag = null;
		dragging = false;
	}
	function keydown(event: KeyboardEvent) {
		const step = side === 'left' ? 16 : -16;
		switch (event.key) {
			case 'ArrowLeft':
				resize(width - step);
				break;
			case 'ArrowRight':
				resize(width + step);
				break;
			case 'Home':
				resize(min);
				break;
			case 'End':
				resize(max);
				break;
			default:
				return;
		}
		event.preventDefault();
	}
</script>

<!-- Adjustable separators are window splitters and must be keyboard-focusable. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
	class={['sidebar-resize-handle', className]}
	role="separator"
	tabindex="0"
	aria-label={label}
	aria-controls={controls}
	aria-orientation="vertical"
	aria-valuemin={min}
	aria-valuemax={max}
	aria-valuenow={width}
	aria-valuetext={`${width} pixels`}
	data-dragging={dragging || undefined}
	onpointerdown={pointerDown}
	onpointermove={pointerMove}
	onpointerup={endDrag}
	onpointercancel={endDrag}
	onlostpointercapture={endDrag}
	onkeydown={keydown}
></div>

<style>
	.sidebar-resize-handle {
		position: relative;
		align-self: stretch;
		min-height: 0;
		cursor: col-resize;
		touch-action: none;
		user-select: none;
	}
	.sidebar-resize-handle::before,
	.sidebar-resize-handle::after {
		position: absolute;
		content: '';
		pointer-events: none;
	}
	.sidebar-resize-handle::before {
		top: 0;
		bottom: 0;
		left: 50%;
		width: 1px;
		transform: translateX(-0.5px);
		background: var(--border);
	}
	.sidebar-resize-handle::after {
		top: 50%;
		left: 50%;
		width: 5px;
		height: 20px;
		transform: translate(-50%, -50%);
		border: 1px solid var(--border);
		border-radius: 999px;
		background:
			radial-gradient(circle at 50% 35%, var(--muted-foreground) 0 0.65px, transparent 0.75px),
			radial-gradient(circle at 50% 50%, var(--muted-foreground) 0 0.65px, transparent 0.75px),
			radial-gradient(circle at 50% 65%, var(--muted-foreground) 0 0.65px, transparent 0.75px),
			var(--card);
	}
	.sidebar-resize-handle:hover::before,
	.sidebar-resize-handle[data-dragging]::before,
	.sidebar-resize-handle:focus-visible::before {
		background: var(--ring);
	}
	.sidebar-resize-handle:hover::after,
	.sidebar-resize-handle[data-dragging]::after,
	.sidebar-resize-handle:focus-visible::after {
		border-color: var(--ring);
		box-shadow: 0 0 0 2px color-mix(in oklab, var(--ring), transparent 78%);
	}
	.sidebar-resize-handle:focus-visible {
		outline: 2px solid var(--ring);
		outline-offset: -2px;
	}
</style>
