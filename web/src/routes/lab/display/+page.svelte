<script lang="ts">
	// The display lab (spec 12 §3.5): every phase and animation of the side displays with sample
	// data, at several screen sizes side by side, in every language – drawn by the display core, so
	// it is what the screens show. Admins, with --sim or in a dev build.
	import Pause from '@lucide/svelte/icons/pause';
	import Play from '@lucide/svelte/icons/play';
	import StepBack from '@lucide/svelte/icons/step-back';
	import StepForward from '@lucide/svelte/icons/step-forward';
	import { api, type DisplayLook, type DisplayState, type DisplayTexts } from '#lib/api/client.ts';
	import { loadCore, type Core, type Screen } from '#lib/display/core.ts';
	import { session } from '#lib/session.svelte.ts';
	import { i18n, t, tErr, type Key } from '#lib/i18n.svelte.ts';
	import DisplayCanvas from '#lib/components/DisplayCanvas.svelte';
	import DisplayLookForm from '#lib/components/DisplayLookForm.svelte';

	const presets = [
		{ id: '128x32m', w: 128, h: 32, mono: true },
		{ id: '128x64m', w: 128, h: 64, mono: true },
		{ id: '160x80', w: 160, h: 80, mono: false },
		{ id: '240x135', w: 240, h: 135, mono: false },
		{ id: '320x170', w: 320, h: 170, mono: false },
		{ id: '320x240', w: 320, h: 240, mono: false },
		{ id: '480x320', w: 480, h: 320, mono: false }
	];
	const phases: DisplayState['ph'][] = ['idle', 'pregame', 'playing', 'paused', 'finished'];
	const speeds = [1, 0.5, 0.25, 0.1];
	const FRAME = 33;
	// the RP2350 is very roughly this much slower than a desktop browser (until it is measured on
	// the board, spec 12 §6)
	const RP2350 = 40;

	let core = $state.raw<Core | null>(null);
	let error = $state('');
	let texts = $state<DisplayTexts | null>(null);
	let look = $state<DisplayLook | null>(null);
	const allowed = $derived(session.admin && (session.info?.sim || import.meta.env.DEV));

	// what is shown
	let sizes = $state<string[]>(['128x32m', '128x64m']);
	let custom = $state({ on: false, w: 200, h: 100, mono: false });
	let lang = $state(i18n.lang === 'de' ? 'de' : 'en');
	let side = $state({ name: 'Blue', col: '#2563eb', opp: 'Red', oppCol: '#e11d48' });
	let ph = $state<DisplayState['ph']>('playing');
	let score = $state([3, 2]);
	let names = $state(['Anna', 'Ben']);
	let playerCount = $state(2);
	let clock = $state({ on: true, s: 185, run: true });
	let msg = $state('');

	// the lab's clock: runs at a speed, can stop and step frame by frame
	let speed = $state(1);
	let paused = $state(false);
	let base = 0; // lab time at `realAt`
	let realAt = performance.now();
	const labNow = () => (base + (paused ? 0 : (performance.now() - realAt) * speed)) >>> 0;
	function setClock(p: boolean, s = speed) {
		base = labNow();
		realAt = performance.now();
		paused = p;
		speed = s;
	}
	function step(n: number) {
		if (!paused) setClock(true);
		base = Math.max(0, base + n * FRAME);
	}

	// the frame time, measured in this browser over the last second
	let worst = $state(0);
	let worstSeen = 0;
	const measured = (ms: number) => {
		if (ms > worstSeen) worstSeen = ms;
	};
	$effect(() => {
		const id = setInterval(() => {
			worst = worstSeen;
			worstSeen = 0;
		}, 1000);
		return () => clearInterval(id);
	});

	$effect(() => {
		if (!allowed) return;
		Promise.all([loadCore(), api.displayTexts(), api.displayLook()])
			.then(([c, tx, l]) => {
				core = c;
				texts = tx;
				look = l;
			})
			.catch((e) => (error = tErr(e)));
	});

	const shown = $derived([
		...presets.filter((p) => sizes.includes(p.id)),
		...(custom.on && custom.w >= 16 && custom.h >= 16 && custom.w <= 800 && custom.h <= 600
			? [{ id: 'custom', w: custom.w, h: custom.h, mono: custom.mono }]
			: [])
	]);

	// one screen per size; made again when the sizes change
	let screens = $state.raw<{ id: string; screen: Screen; mono: boolean }[]>([]);
	$effect(() => {
		const c = core;
		if (!c) return;
		const made = shown.map((p) => ({ id: p.id, screen: c.screen(p.w, p.h, p.mono), mono: p.mono }));
		screens = made;
		return () => made.forEach((s) => s.screen.free());
	});

	const config = $derived({
		team: { name: side.name, col: side.col },
		opp: { name: side.opp, col: side.oppCol },
		lang,
		txt: texts ? { ...texts.defaults[lang], ...(texts.overrides[lang] ?? {}) } : {},
		look: look ? $state.snapshot(look) : undefined
	});
	const view = $derived<DisplayState>({
		ph,
		s: [score[0], score[1]],
		pl: names.slice(0, playerCount).map((n, i) => ({ n, col: i ? '#0ea5e9' : '#f59e0b', img: null })),
		...(clock.on ? { clk: { left_ms: clock.s * 1000, run: clock.run } } : {}),
		...(msg ? { msg } : {})
	});
	// every screen gets the config and the state whenever they change
	$effect(() => {
		const cfg = config;
		const st = $state.snapshot(view);
		for (const s of screens) {
			s.screen.config(cfg);
			s.screen.state(st, labNow());
		}
	});

	const anims = $derived(core ? core.animations() : []);
	let variant = $state(-1);
	let last = $state('');
	function play(name: string) {
		const at = labNow();
		for (const s of screens) s.screen.anim(name, at, variant < 0 ? -1 : Math.min(variant, (anims.find((a) => a.name === name)?.variants ?? 1) - 1));
		last = name;
	}
	function sleep(on: boolean) {
		const at = labNow();
		for (const s of screens) s.screen.asleep(on, at);
	}
	let disconnected = $state(false);
	$effect(() => {
		const off = disconnected;
		for (const s of screens) s.screen.connected(!off, labNow());
	});
	function savedLook() {} // the lab doesn't save: the look here is only for trying
</script>

<main class="mx-auto max-w-6xl px-4 py-6">
	<h1 class="mb-1 text-2xl font-semibold">{t('lab.title')}</h1>
	<p class="muted mb-4">{t('lab.hint')}</p>
	{#if !allowed}
		<p class="card text-center">{t('lab.not_here')}</p>
	{:else}
		{#if error}<p class="error mb-3">{error}</p>{/if}
		<section class="card mb-4" data-testid="lab-screens">
			<div class="flex flex-wrap items-start gap-6">
				{#each screens as s (s.id + s.screen.w + 'x' + s.screen.h)}
					<figure class="space-y-1">
						<DisplayCanvas screen={s.screen} time={labNow} onframe={measured} zoom={s.screen.w <= 160 ? 3 : s.screen.w <= 320 ? 2 : 1} label="{s.screen.w}×{s.screen.h}" testid="lab-canvas" />
						<figcaption class="muted text-xs">{s.screen.w}×{s.screen.h}{s.mono ? ' mono' : ''}</figcaption>
					</figure>
				{/each}
			</div>
			<div class="mt-4 flex flex-wrap items-center gap-2 border-t border-stone-200 pt-3">
				<button class="btn btn-sm" onclick={() => setClock(!paused)} aria-label={paused ? t('lab.play') : t('lab.pause')} data-testid="lab-pause">
					{#if paused}<Play class="size-4" aria-hidden="true" />{:else}<Pause class="size-4" aria-hidden="true" />{/if}
				</button>
				<button class="btn btn-sm" onclick={() => step(-1)} aria-label={t('lab.back')}><StepBack class="size-4" aria-hidden="true" /></button>
				<button class="btn btn-sm" onclick={() => step(1)} aria-label={t('lab.forward')} data-testid="lab-step"><StepForward class="size-4" aria-hidden="true" /></button>
				<select class="input w-auto" value={speed} onchange={(e) => setClock(paused, Number(e.currentTarget.value))} aria-label={t('lab.speed')}>
					{#each speeds as sp (sp)}<option value={sp}>{sp === 1 ? t('lab.speed.normal') : `×${sp}`}</option>{/each}
				</select>
				<span class="muted ml-auto text-xs" data-testid="lab-frame-time">{t('lab.frame', { ms: worst.toFixed(2), rp: (worst * RP2350).toFixed(0) })}</span>
			</div>
		</section>

		<div class="grid gap-4 lg:grid-cols-2">
			<section class="card space-y-3">
				<h2 class="font-medium">{t('lab.animations')}</h2>
				<div class="flex flex-wrap gap-2">
					{#each anims as a (a.name)}
						<button class="btn btn-sm" class:btn-primary={last === a.name} onclick={() => play(a.name)} data-testid="lab-anim-{a.name}">
							{a.name}{#if a.variants > 1}<span class="muted ml-1">×{a.variants}</span>{/if}
						</button>
					{/each}
				</div>
				<label class="block"><span class="label">{t('lab.variant')}</span>
					<select class="input w-auto" bind:value={variant}>
						<option value={-1}>{t('lab.variant.random')}</option>
						{#each Array.from({ length: Math.max(1, ...anims.map((a) => a.variants)) }, (_, i) => i) as v (v)}<option value={v}>{v + 1}</option>{/each}
					</select></label>
				<div class="flex flex-wrap gap-2">
					<button class="btn btn-sm" onclick={() => sleep(true)}>{t('lab.sleep')}</button>
					<button class="btn btn-sm" onclick={() => sleep(false)}>{t('lab.wake')}</button>
					<label class="flex items-center gap-2 text-sm"><input type="checkbox" bind:checked={disconnected} /> {t('lab.no_server')}</label>
				</div>

				<h2 class="pt-2 font-medium">{t('lab.screens')}</h2>
				<div class="flex flex-wrap gap-x-4 gap-y-1">
					{#each presets as p (p.id)}
						<label class="flex items-center gap-1.5 text-sm"><input type="checkbox" value={p.id} bind:group={sizes} data-testid="lab-size-{p.id}" />{p.w}×{p.h}{p.mono ? ' mono' : ''}</label>
					{/each}
				</div>
				<div class="flex flex-wrap items-center gap-2 text-sm">
					<label class="flex items-center gap-1.5"><input type="checkbox" bind:checked={custom.on} /> {t('lab.custom')}</label>
					<input class="input w-20" type="number" min="16" max="800" bind:value={custom.w} aria-label={t('lab.width')} /> ×
					<input class="input w-20" type="number" min="16" max="600" bind:value={custom.h} aria-label={t('lab.height')} />
					<label class="flex items-center gap-1.5"><input type="checkbox" bind:checked={custom.mono} /> mono</label>
				</div>
			</section>

			<section class="card space-y-3">
				<h2 class="font-medium">{t('lab.state')}</h2>
				<div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
					<label class="block"><span class="label">{t('lab.language')}</span>
						<select class="input" bind:value={lang}>
							{#each texts?.languages ?? ['en', 'de'] as l (l)}<option value={l}>{t(('lang.' + l) as Key)}</option>{/each}
						</select></label>
					<label class="block"><span class="label">{t('lab.phase')}</span>
						<select class="input" bind:value={ph} data-testid="lab-phase">
							{#each phases as p (p)}<option value={p}>{p}</option>{/each}
						</select></label>
					<label class="block"><span class="label">{t('lab.message')}</span>
						<select class="input" bind:value={msg} data-testid="lab-msg">
							<option value="">–</option>
							{#each texts?.keys ?? [] as k (k)}<option value={k}>{k}</option>{/each}
						</select></label>
					<label class="block"><span class="label">{t('lab.score_own')}</span>
						<input class="input" type="number" min="0" max="99" bind:value={score[0]} data-testid="lab-score-own" /></label>
					<label class="block"><span class="label">{t('lab.score_opp')}</span>
						<input class="input" type="number" min="0" max="99" bind:value={score[1]} /></label>
					<label class="block"><span class="label">{t('lab.players')}</span>
						<select class="input" bind:value={playerCount}>
							{#each [0, 1, 2] as n (n)}<option value={n}>{n}</option>{/each}
						</select></label>
					{#each [0, 1] as i (i)}
						<label class="block"><span class="label">{t('lab.player', { n: i + 1 })}</span>
							<input class="input" bind:value={names[i]} disabled={playerCount <= i} /></label>
					{/each}
					<label class="block"><span class="label">{t('lab.clock')}</span>
						<input class="input" type="number" min="0" bind:value={clock.s} disabled={!clock.on} /></label>
				</div>
				<div class="flex flex-wrap gap-4 text-sm">
					<label class="flex items-center gap-1.5"><input type="checkbox" bind:checked={clock.on} /> {t('lab.clock_on')}</label>
					<label class="flex items-center gap-1.5"><input type="checkbox" bind:checked={clock.run} disabled={!clock.on} /> {t('lab.clock_run')}</label>
				</div>
				<div class="grid grid-cols-2 gap-3">
					<label class="block"><span class="label">{t('lab.side')}</span>
						<span class="flex gap-2"><input class="input" bind:value={side.name} /><input class="h-10 w-12 shrink-0 rounded" type="color" bind:value={side.col} aria-label={t('lab.color')} /></span></label>
					<label class="block"><span class="label">{t('lab.opponent')}</span>
						<span class="flex gap-2"><input class="input" bind:value={side.opp} /><input class="h-10 w-12 shrink-0 rounded" type="color" bind:value={side.oppCol} aria-label={t('lab.color')} /></span></label>
				</div>
			</section>

			{#if look}
				<section class="card lg:col-span-2">
					<h2 class="font-medium">{t('dlook.title')}</h2>
					<p class="muted mb-3">{t('lab.look_hint')}</p>
					<DisplayLookForm bind:look onchange={savedLook} testid="lab-look" />
				</section>
			{/if}
		</div>
	{/if}
</main>
