<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	onMount(() => void goto('/review', { replaceState: true }));
</script>
<p class="text-muted-foreground">Redirecting…</p>
