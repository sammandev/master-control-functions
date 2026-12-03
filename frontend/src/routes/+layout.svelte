<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteMap } from 'svelte/reactivity';
	import {
		CircuitBoard,
		FileUp,
		Inbox,
		ListOrdered,
		Menu,
		Moon,
		Sun,
		Wrench,
		X
	} from '@lucide/svelte';
	import './layout.css';
	import type { Path } from '$app/types';
	import { dev } from '$app/env';
	import { afterNavigate } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/state';
	import { locales, localizeHref } from '#lib/paraglide/runtime.js';
	import appIcon from '#lib/assets/mac_10.ico?url';
	import Button from '#lib/components/ui/button.svelte';
	import CommandSearch from '#lib/components/CommandSearch.svelte';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import '../app.css';

	let { children } = $props();

	let dark = $state(false);
	let manualTheme = false;
	let navOpen = $state(false);

	afterNavigate(() => {
		navOpen = false;
	});

	onMount(() => {
		const navMq = matchMedia('(max-width: 900px)');
		const closeDesktopNavigation = () => {
			if (!navMq.matches) navOpen = false;
		};
		closeDesktopNavigation();
		navMq.addEventListener('change', closeDesktopNavigation);
		return () => navMq.removeEventListener('change', closeDesktopNavigation);
	});

	onMount(() => {
		dark = document.documentElement.classList.contains('dark');
		try {
			manualTheme = localStorage.getItem('theme') !== null;
		} catch {
			manualTheme = false;
		}
		const mq = matchMedia('(prefers-color-scheme: dark)');
		const onSystemChange = (e: MediaQueryListEvent) => {
			if (!manualTheme) {
				dark = e.matches;
				document.documentElement.classList.toggle('dark', e.matches);
			}
		};
		mq.addEventListener('change', onSystemChange);
		return () => mq.removeEventListener('change', onSystemChange);
	});

	onMount(() => {
		const timers = new SvelteMap<HTMLElement, ReturnType<typeof setTimeout>>();
		const onScroll = (event: Event) => {
			const target = event.target === document ? document.scrollingElement : event.target;
			if (!(target instanceof HTMLElement)) return;
			const timer = timers.get(target);
			if (timer !== undefined) clearTimeout(timer);
			else target.dataset.scrollActive = 'true';
			timers.set(
				target,
				setTimeout(() => {
					target.removeAttribute('data-scroll-active');
					timers.delete(target);
				}, 600)
			);
		};
		document.addEventListener('scroll', onScroll, { capture: true, passive: true });
		return () => {
			document.removeEventListener('scroll', onScroll, true);
			for (const [target, timer] of timers) {
				clearTimeout(timer);
				target.removeAttribute('data-scroll-active');
			}
		};
	});

	function toggleTheme() {
		dark = !dark;
		manualTheme = true;
		document.documentElement.classList.toggle('dark', dark);
		try {
			localStorage.setItem('theme', dark ? 'dark' : 'light');
		} catch {
			return;
		}
	}

	const navItems = [
		{ href: '/', label: 'Home', icon: CircuitBoard },
		{ href: '/troubleshooting', label: 'Troubleshooting', icon: Wrench },
		{ href: '/sequences', label: 'Sequence', icon: ListOrdered },
		{ href: '/review', label: 'Data Review', icon: Inbox },
		{ href: '/import', label: 'Import', icon: FileUp }
	] as const;

	function isActive(href: string): boolean {
		const pathname = page.url.pathname;
		if (href === '/') return pathname === '/' || pathname.startsWith('/devices/');
		return pathname === href || pathname.startsWith(href + '/');
	}
	function isOptionalRoute(routeId: string | null, optionalRoute: string): boolean {
		return routeId === optionalRoute;
	}
	let functionsPrototype = $derived(
		dev && isOptionalRoute(page.route.id, '/demo/functions-prototype')
	);
	let prototypePage = $derived(
		functionsPrototype || (dev && isOptionalRoute(page.route.id, '/demo/device-prototype'))
	);

	function closeNavigation(restoreFocus = false) {
		navOpen = false;
		if (restoreFocus) document.getElementById('navigation-toggle')?.focus();
	}
	function windowKeydown(event: KeyboardEvent) {
		if (event.key === 'Escape' && navOpen) closeNavigation(true);
	}
</script>

<svelte:head>
	<link rel="icon" type="image/x-icon" href={appIcon} />
	<title>Web Program Functions Database</title>
</svelte:head>

<svelte:window onkeydown={windowKeydown} />

<a href="#main-content" class="skip-link">Skip to main content</a>

<div class="app-shell">
	<header
		class="app-header"
		inert={prototypePage}
		style:display={prototypePage ? 'none' : undefined}
	>
		<div class="topbar">
			<a href={resolve('/')} class="brand" aria-label="MasterControl Functions Database">
				<img src={appIcon} alt="" width="28" height="28" />
				<span class="brand-name">
					<strong>MasterControl</strong><small>Functions Database</small>
				</span>
			</a>
			<div class="topbar-search"><CommandSearch /></div>
			<div class="topbar-actions">
				<Button
					variant="outline"
					size="sm"
					class="theme-toggle"
					onclick={toggleTheme}
					aria-label="Toggle dark mode"
					aria-pressed={dark}
					title={dark ? 'Switch to light mode' : 'Switch to dark mode'}
				>
					{#if dark}<Moon size={16} />{:else}<Sun size={16} />{/if}
					<span class="theme-label">{dark ? 'Dark' : 'Light'}</span>
				</Button>
				<Button
					id="navigation-toggle"
					variant="outline"
					size="icon"
					class="nav-toggle"
					onclick={() => (navOpen = !navOpen)}
					aria-label="Toggle navigation"
					aria-controls="primary-sidebar"
					aria-expanded={navOpen}
					title="Toggle navigation"
				>
					{#if navOpen}<X size={18} />{:else}<Menu size={18} />{/if}
				</Button>
			</div>
		</div>
		<nav class="primary-nav" aria-label="Primary">
			{#each navItems as item (item.href)}
				{@const Icon = item.icon}
				<a href={resolve(item.href)} aria-current={isActive(item.href) ? 'page' : undefined}>
					<Icon size={15} />
					<span>{item.label}</span>
				</a>
			{/each}
		</nav>
	</header>

	<div class="shell-body">
		<aside
			id="primary-sidebar"
			class="side-nav"
			class:open={navOpen}
			inert={prototypePage}
			style:display={prototypePage ? 'none' : undefined}
			aria-label="Primary"
		>
			<nav aria-label="Mobile navigation">
				{#each navItems as item (item.href)}
					{@const Icon = item.icon}
					<a
						href={resolve(item.href)}
						aria-current={isActive(item.href) ? 'page' : undefined}
						onclick={() => closeNavigation()}
					>
						<Icon size={16} />
						<span>{item.label}</span>
					</a>
				{/each}
			</nav>
		</aside>
		{#if navOpen}<button
				type="button"
				class="nav-scrim"
				aria-label="Close navigation"
				onclick={() => closeNavigation()}
			></button>{/if}
		<main
			id="main-content"
			tabindex="-1"
			inert={navOpen}
			class="content-canvas"
			data-reference-theme={prototypePage ? undefined : ''}
			style:padding={functionsPrototype ? '0' : undefined}
		>
			{@render children()}
		</main>
	</div>
</div>

<!-- Theme tracks the dark-state below so toasts follow the manual override. -->
<Toaster theme={dark ? 'dark' : 'light'} />

<div style="display:none">
	{#each locales as locale (locale)}
		<a href={resolve(localizeHref(page.url.pathname, { locale }).slice(1) as Path)}>{locale}</a>
	{/each}
</div>

<style>
	.skip-link {
		position: fixed;
		top: 8px;
		left: 16px;
		transform: translateY(-200%);
		padding: 8px 16px;
		background: var(--background);
		border: 2px solid var(--ring);
		z-index: 200;
	}
	.skip-link:focus {
		transform: translateY(0);
	}
	:global(body) {
		min-height: 100dvh;
	}
	.app-shell {
		--primary: var(--device-accent);
		--accent: var(--device-soft);
		--ring: var(--device-accent);
		--app-chrome-height: 102px;
		min-height: 100dvh;
		background:
			linear-gradient(
				180deg,
				color-mix(in oklab, var(--device-soft), transparent 78%),
				transparent 230px
			),
			var(--background);
	}
	.app-header {
		position: sticky;
		top: 0;
		z-index: 50;
		background: color-mix(in oklab, var(--background), transparent 7%);
		backdrop-filter: blur(14px);
		box-shadow: 0 1px 0 var(--border);
	}
	.topbar {
		display: flex;
		align-items: center;
		gap: 20px;
		height: 60px;
		padding: 0 24px;
	}
	.brand {
		display: flex;
		align-items: center;
		flex: 0 0 auto;
		gap: 11px;
		min-width: 0;
		color: var(--foreground);
		text-decoration: none;
	}
	.brand img {
		object-fit: contain;
		flex-shrink: 0;
	}
	.brand-name strong,
	.brand-name small {
		display: block;
	}
	.brand-name strong {
		font-size: 14px;
		font-weight: 760;
		letter-spacing: -0.02em;
		line-height: 1.15;
	}
	.brand-name small {
		color: var(--muted-foreground);
		font-size: 10px;
		line-height: 1.2;
	}
	.topbar-search {
		width: min(560px, 44vw);
		margin-inline: auto;
	}
	.topbar-actions {
		display: flex;
		align-items: center;
		flex: 0 0 auto;
		gap: 8px;
	}
	.topbar :global(.theme-toggle) {
		min-width: 78px;
		min-height: 36px;
		gap: 7px;
	}
	.topbar :global(.nav-toggle) {
		display: none;
		width: 38px;
		height: 38px;
	}
	.primary-nav {
		display: flex;
		align-items: stretch;
		gap: 3px;
		height: 42px;
		padding: 0 24px;
		overflow-x: auto;
		border-top: 1px solid color-mix(in oklab, var(--border), transparent 38%);
		scrollbar-width: none;
	}
	.primary-nav::-webkit-scrollbar {
		display: none;
	}
	.primary-nav a {
		position: relative;
		display: flex;
		align-items: center;
		gap: 7px;
		padding: 0 12px;
		border-bottom: 2px solid transparent;
		color: var(--muted-foreground);
		font-size: 13px;
		font-weight: 620;
		text-decoration: none;
		white-space: nowrap;
	}
	.primary-nav a:hover {
		color: var(--foreground);
	}
	.primary-nav a[aria-current='page'] {
		border-bottom-color: var(--device-accent);
		color: var(--device-badge-foreground);
		font-weight: 730;
	}
	.shell-body {
		display: block;
		min-height: calc(100dvh - var(--app-chrome-height));
	}
	.side-nav {
		display: none;
	}
	.nav-scrim {
		display: none;
	}
	.content-canvas {
		min-width: 0;
		width: 100%;
		padding: 28px 34px 38px;
	}
	:global(.content-canvas[data-reference-theme] > h1),
	:global(.content-canvas[data-reference-theme] .directory-heading h1),
	:global(.content-canvas[data-reference-theme] .import-heading h1) {
		font-size: 30px;
		font-weight: 720;
		letter-spacing: -0.03em;
		line-height: 1.18;
	}
	@media (max-width: 1180px) {
		.topbar,
		.primary-nav {
			padding-inline: 18px;
		}
		.content-canvas {
			padding-inline: 24px;
		}
	}
	@media (max-width: 900px) {
		.app-shell {
			--app-chrome-height: 58px;
		}
		.topbar {
			gap: 10px;
			height: 58px;
			padding-inline: 12px;
		}
		.brand-name small {
			display: none;
		}
		.topbar-search {
			width: auto;
			min-width: 0;
			flex: 1;
		}
		.topbar :global(.nav-toggle) {
			display: inline-flex;
		}
		.primary-nav {
			display: none;
		}
		.shell-body {
			min-height: calc(100dvh - var(--app-chrome-height));
		}
		.side-nav {
			position: fixed;
			top: 58px;
			bottom: 0;
			left: 0;
			z-index: 45;
			display: flex;
			flex-direction: column;
			width: min(304px, calc(100vw - 56px));
			height: auto;
			overflow-y: auto;
			border-right: 1px solid var(--border);
			background: color-mix(in oklab, var(--background), var(--card) 34%);
			padding: 18px 12px;
			visibility: hidden;
			transform: translateX(-102%);
			transition:
				transform 160ms ease,
				visibility 0s linear 160ms;
			box-shadow: 20px 0 54px rgb(0 0 0/0.16);
		}
		.side-nav.open {
			visibility: visible;
			transform: translateX(0);
			transition: transform 160ms ease;
		}
		.side-nav nav {
			display: grid;
			gap: 2px;
		}
		.side-nav a {
			position: relative;
			display: flex;
			align-items: center;
			gap: 9px;
			padding: 9px 10px;
			border: 1px solid transparent;
			border-radius: 9px;
			color: var(--muted-foreground);
			font-size: 13px;
			font-weight: 560;
			text-decoration: none;
		}
		.side-nav a:hover {
			background: color-mix(in oklab, var(--device-soft), transparent 55%);
			color: var(--foreground);
		}
		.side-nav a[aria-current='page'] {
			border-color: color-mix(in oklab, var(--device-accent), transparent 76%);
			background: color-mix(in oklab, var(--device-soft), transparent 18%);
			color: var(--device-badge-foreground);
			font-weight: 720;
		}
		.nav-scrim {
			position: fixed;
			inset: 58px 0 0;
			z-index: 40;
			display: block;
			border: 0;
			background: rgb(0 0 0/0.24);
		}
		.content-canvas {
			padding: 24px 18px 32px;
		}
	}
	@media (max-width: 560px) {
		.brand img {
			width: 24px;
			height: 24px;
		}
		.brand-name strong {
			font-size: 12px;
			white-space: nowrap;
		}
		.topbar :global(.theme-toggle) {
			width: 38px;
			min-width: 38px;
			padding: 0;
		}
		.theme-label {
			display: none;
		}
		.content-canvas {
			padding-inline: 14px;
		}
		:global(.content-canvas[data-reference-theme] > h1),
		:global(.content-canvas[data-reference-theme] .directory-heading h1),
		:global(.content-canvas[data-reference-theme] .import-heading h1) {
			font-size: 24px;
		}
	}
</style>
