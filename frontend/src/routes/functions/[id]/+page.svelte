<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { getFunction } from '#lib/api.ts';
	import { deviceHref } from '#lib/devices.ts';

	onMount(async () => {
		try {
			const fn = await getFunction(Number(page.params.id));
			// eslint-disable-next-line svelte/no-navigation-without-resolve -- the device segment is loaded dynamically from the API
			await goto(`${deviceHref(fn.interface)}?function=${fn.id}`, { replace: true });
		} catch {
			await goto(resolve('/'), { replace: true });
		}
	});
</script>

<p class="text-muted-foreground">Redirecting…</p>
