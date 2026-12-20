<script lang="ts">
	// The instruments, always at the bottom, each with what it does right now.
	import { page } from '$app/state';
	import { DeviceState } from '#lib/gen/messwerk/v1/device_pb.js';
	import { LogicDoing } from '#lib/gen/messwerk/v1/logic_pb.js';
	import { bytes, duration } from '#lib/units.js';
	import { bench } from './bench.svelte.js';

	const g = $derived(bench.glance);
	const ready = (state: DeviceState | undefined) => state === DeviceState.READY;
	const away = 'away';

	const scope = $derived(!g ? '' : !ready(g.scope?.state) ? away : g.scope!.running ? 'running' : 'stopped');
	const logic = $derived.by(() => {
		if (!g) return '';
		if (!ready(g.logic?.state)) return g.logic?.captured ? 'captured' : away;
		if (g.logic!.doing === LogicDoing.WAITING) return 'waiting';
		if (g.logic!.doing === LogicDoing.TAKING) return 'recording';
		return g.logic!.captured ? 'captured' : 'ready';
	});
	const meter = $derived(!g ? '' : !ready(g.meter?.state) ? away : g.meter!.text ? `${g.meter!.text} ${g.meter!.unit}` : 'ready');
	const recorded = (since: Parameters<typeof bench.since>[0]) => `rec ${duration(bench.since(since))}`;

	$effect(() => {
		if (!g?.meter?.recordingSince && !g?.video?.recordingSince) return;
		bench.now = Date.now();
		const t = setInterval(() => (bench.now = Date.now()), 1000);
		return () => clearInterval(t);
	});

	const items = $derived([
		{ href: '/', name: 'Scope', value: scope, hot: false },
		{ href: '/logic', name: 'Logic', value: logic, hot: logic === 'recording' || logic === 'waiting' },
		{ href: '/meter', name: 'Meter', value: meter, hot: !!g?.meter?.recordingSince },
		{
			href: '/video',
			name: 'Video',
			value: !g ? '' : g.video?.recordingSince ? recorded(g.video.recordingSince) : g.video?.devices ? 'ready' : away,
			hot: !!g?.video?.recordingSince
		},
		{ href: '/recordings', name: 'Saved', value: g?.free ? `${bytes(Number(g.free))} free` : '', hot: false }
	]);
	const here = (href: string) => (href === '/' ? page.url.pathname === '/' : page.url.pathname.startsWith(href));
</script>

<nav aria-label="Instruments" class="grid shrink-0 grid-cols-5 gap-px border-t border-edge bg-edge pb-[env(safe-area-inset-bottom)]">
	{#each items as i (i.href)}
		{@const current = here(i.href)}
		<a
			href={i.href}
			aria-current={current ? 'page' : undefined}
			class="flex h-15 min-w-0 flex-col items-center justify-center gap-1 px-1 outline-none focus-visible:ring-2 focus-visible:ring-inset lg:h-14 lg:flex-row lg:justify-start lg:gap-3 lg:px-4 flat:h-9 flat:flex-row flat:gap-2 {current
				? 'bg-primary text-primary-foreground'
				: 'bg-strip hover:bg-card'}"
		>
			<span class="text-[0.9375rem]/5 font-semibold lg:text-base">{i.name}</span>
			<span
				class="max-w-full truncate text-xs/4 lg:text-sm {current ? '' : i.hot ? 'text-stop' : 'text-muted-foreground'} {i.hot
					? 'font-semibold'
					: ''}">{i.value || '–'}</span
			>
		</a>
	{/each}
</nav>
