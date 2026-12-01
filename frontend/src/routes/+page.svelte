<script lang="ts">
	import { onMount } from 'svelte';
	import { listDevices, deviceHref, deviceTypeLabel, type DeviceSummary } from '#lib/devices.ts';
	import { getReviewSummary } from '#lib/review.ts';
	import { formatApiError } from '#lib/client.ts';
	import Badge from '#lib/components/ui/badge.svelte';

	let devices = $state<DeviceSummary[]>([]);
	let review = $state({ pending: 0, global_functions: 0 });
	let error = $state('');
	let loading = $state(true);

	onMount(async () => {
		try {
			const [d, r] = await Promise.all([listDevices(), getReviewSummary()]);
			devices = d.items;
			review = r;
		} catch (e) {
			error = formatApiError(e);
		} finally {
			loading = false;
		}
	});
</script>

<main class="home-shell">
	<section class="hero-panel">
		<div>
			<p class="eyebrow">MasterControl catalog</p>
			<h1>Devices</h1>
			<p class="lede">Choose an execution context, then work directly with its Functions, fields, examples, compose output and MCP readiness.</p>
		</div>
		{#if review.pending + review.global_functions > 0}
			<a class="review-callout" href="/review">
				<strong>{review.pending + review.global_functions}</strong>
				<span>catalog items need review</span>
			</a>
		{/if}
	</section>

	{#if loading}<p class="muted">Loading devices…</p>{:else if error}<p class="error">{error}</p>{:else}
		<section class="device-grid" aria-label="Device catalog">
			{#each devices as device (device.device_name || '_global')}
				<a class="device-card" href={deviceHref(device.device_name)}>
					<div class="card-top">
						<h2>{device.device_name || 'Global'}</h2>
						<Badge variant="outline">{deviceTypeLabel(device)}</Badge>
					</div>
					<div class="metric-row"><span>Functions</span><strong>{device.functions}</strong></div>
					<div class="mini-metrics">
						<span>{device.parameters} parameters</span><span>{device.criteria} criteria</span><span>{device.examples} examples</span>
					</div>
				</a>
			{/each}
		</section>
	{/if}
</main>

<style>
	.home-shell { width:min(1440px,100%); margin:0 auto; padding:28px 24px 44px; }
	.hero-panel { display:flex; justify-content:space-between; gap:24px; align-items:end; margin-bottom:24px; padding:28px; border:1px solid color-mix(in oklab,var(--border),transparent 20%); border-radius:18px; background:linear-gradient(135deg,color-mix(in oklab,var(--card),var(--primary) 4%),var(--card)); box-shadow:0 20px 60px color-mix(in oklab,var(--foreground),transparent 94%); }
	.eyebrow { margin:0 0 8px; color:var(--primary); font-size:12px; font-weight:800; letter-spacing:.16em; text-transform:uppercase; }
	h1 { margin:0; font-size:clamp(32px,4vw,52px); line-height:.95; letter-spacing:-.045em; }
	.lede { max-width:680px; margin:12px 0 0; color:var(--muted-foreground); font-size:15px; }
	.review-callout { display:grid; min-width:190px; padding:16px 18px; border:1px solid color-mix(in oklab,var(--warn),transparent 55%); border-radius:14px; color:var(--foreground); text-decoration:none; background:color-mix(in oklab,var(--warn),transparent 90%); }
	.review-callout strong { font-size:28px; line-height:1; }
	.review-callout span { color:var(--muted-foreground); font-size:12px; }
	.device-grid { display:grid; grid-template-columns:repeat(auto-fill,minmax(255px,1fr)); gap:14px; }
	.device-card { position:relative; overflow:hidden; display:grid; gap:18px; min-height:158px; padding:18px; border:1px solid var(--border); border-radius:16px; color:var(--foreground); text-decoration:none; background:var(--card); transition:transform .16s ease,border-color .16s ease,box-shadow .16s ease; }
	.device-card::after { content:''; position:absolute; inset:auto -30% -55% 35%; height:110px; transform:rotate(-8deg); background:color-mix(in oklab,var(--primary),transparent 91%); }
	.device-card:hover { transform:translateY(-2px); border-color:color-mix(in oklab,var(--primary),var(--border) 55%); box-shadow:0 14px 34px color-mix(in oklab,var(--foreground),transparent 91%); }
	.card-top { display:flex; align-items:start; justify-content:space-between; gap:12px; }
	h2 { margin:0; font-size:22px; letter-spacing:-.025em; overflow-wrap:anywhere; }
	.metric-row { display:flex; align-items:end; justify-content:space-between; color:var(--muted-foreground); font-size:12px; }
	.metric-row strong { color:var(--foreground); font-size:34px; line-height:.9; }
	.mini-metrics { display:flex; flex-wrap:wrap; gap:6px; color:var(--muted-foreground); font-size:11px; }
	.mini-metrics span { padding:3px 7px; border-radius:999px; background:var(--accent); }
	.muted { color:var(--muted-foreground); }.error { color:var(--destructive); }
	@media (max-width:720px){.hero-panel{display:grid;padding:22px}.home-shell{padding:18px 14px 32px}}
</style>
