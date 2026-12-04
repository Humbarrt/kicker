<script lang="ts">
	// Simulator panel (kicker serve --sim): virtual goal sensors, coin acceptors and side displays.
	import { api, type Coin, type SimDisplay, type SimDisplayCommand, type SimView } from '#lib/api/client.ts';
	import { loadCore, now, type Screen } from '#lib/display/core.ts';
	import DisplayCanvas from '#lib/components/DisplayCanvas.svelte';
	import { live } from '#lib/live.svelte.ts';
	import { session } from '#lib/session.svelte.ts';
	import { players } from '#lib/players.svelte.ts';
	import { t, tErr, tPlayer, tSide, type Key } from '#lib/i18n.svelte.ts';

	let sim = $state<SimView>({ modules: [], acceptors: [], displays: [] });
	let coins = $state<Coin[]>([]);
	let pick = $state<Record<string, string>>({});
	let error = $state('');

	async function load() {
		try {
			[sim, coins] = await Promise.all([api.sim(), api.simCoins()]);
		} catch (e) {
			error = tErr(e);
		}
	}
	$effect(() => {
		load();
	});
	// The simulated displays, drawn by the display core: each gets what the server sent it so far
	// (/api/sim), then every message as it comes (SSE sim_display) – like a real screen.
	let screens = $state.raw<Record<string, Screen>>({});
	$effect(() => {
		let stopped = false;
		let ready = false;
		const queue: SimDisplayCommand[] = [];
		const own: Record<string, Screen> = {};
		const feed = (c: SimDisplayCommand) => {
			const s = own[c.uid];
			if (!s) return;
			const d = c.d as { name?: string; pick?: number } | undefined;
			if (c.c === 'cfg') s.config(c.d);
			else if (c.c === 'state') s.state(c.d);
			else if (c.c === 'anim' && d?.name) (d.pick ? s.animPick(d.name, d.pick) : s.anim(d.name));
			else if (c.c === 'sleep' || c.c === 'wake') s.asleep(c.c === 'sleep');
		};
		const unsub = live.onSimDisplay((c) => (ready ? feed(c) : queue.push(c)));
		(async () => {
			try {
				const [core, v] = await Promise.all([loadCore(), api.sim()]);
				if (stopped) return;
				for (const d of v.displays) own[d.uid] = start(core.screen(d.params.w, d.params.h, d.params.px === 'mono'), d);
				ready = true;
				queue.splice(0).forEach(feed);
				screens = own;
			} catch (e) {
				error = tErr(e);
			}
		})();
		return () => {
			stopped = true;
			unsub();
			screens = {};
			for (const s of Object.values(own)) s.free();
		};
	});
	function start(s: Screen, d: SimDisplay): Screen {
		s.config(d.config);
		if (d.state) s.state(d.state);
		if (d.asleep) s.asleep(true, now() - 60000); // asleep already, no animation
		return s;
	}

	// the text line under each display (and for the tests)
	$effect(() => {
		if (live.table?.rev === undefined) return;
		api.sim().then((v) => (sim.displays = v.displays)).catch(() => {});
	});
	// coins assigned elsewhere show up in the picker
	$effect(() => {
		live.table?.coins;
		api.simCoins().then((c) => (coins = c)).catch(() => {});
	});

	function goalLabel(i: SimView['modules'][number]['instances'][number]) {
		const target = i.role ? t(('sim.role.' + i.role) as Key) : t('sim.instance', { i: i.instance });
		return t('sim.goal', { target });
	}
	function coinLabel(c: Coin) {
		const p = players.get(c.player_id);
		return t('sim.coin_of', { name: p ? tPlayer(p) : '#' + c.player_id }) + (c.label ? ` (${c.label})` : '') + (c.active ? '' : ' – ' + t('coins.inactive'));
	}
	function randomUid() {
		const b = crypto.getRandomValues(new Uint8Array(7));
		b[0] = 0x04; // NXP, like real NTAG coins
		return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('').toUpperCase();
	}

	async function run(fn: () => Promise<void>) {
		error = '';
		try {
			await fn();
		} catch (e) {
			error = tErr(e);
		}
	}
	const inside = (role: string) => (live.table?.coins as Record<string, { uid: string }[]> | undefined)?.[role] ?? [];
</script>

<section class="card border-dashed border-amber-300 bg-amber-50/50">
	<h2 class="h2">{t('sim.title')}</h2>
	<p class="muted mb-4">{t('sim.hint')}</p>
	<div class="flex flex-wrap gap-2">
		{#each sim.modules as m (m.uid)}
			{#each m.instances as i (i.instance)}
				{#each i.events as ev (ev)}
					<button class="btn" onclick={() => run(() => api.simEmit(m.uid, i.instance, ev))}>
						{ev === 'goal' ? goalLabel(i) : `${i.instance}: ${ev}`}
					</button>
				{/each}
			{/each}
		{/each}
	</div>

	{#if sim.acceptors.length}
		<div class="mt-5 grid gap-4 md:grid-cols-2">
			{#each [...sim.acceptors].sort((x, y) => (x.role === 'home' ? -1 : y.role === 'home' ? 1 : 0)) as a (a.uid)}
				{@const full = inside(a.role).length >= a.cap}
				<div class="rounded-xl border border-amber-200 bg-surface/70 p-3">
					<div class="mb-2 flex items-center justify-between text-sm font-medium">
						{t('sim.coins', { side: a.role ? tSide(a.role) : a.uid })}
						<span class="chip">{inside(a.role).length}/{a.cap}{full ? ' · ' + t('sim.full') : ''}</span>
					</div>
					<div class="flex flex-wrap gap-2">
						<select class="input min-w-0 flex-1 py-1" bind:value={pick[a.uid]}>
							<option value="">{t('sim.unknown_coin')}</option>
							{#each coins as c (c.uid)}<option value={c.uid}>{coinLabel(c)}</option>{/each}
						</select>
						<button class="btn" disabled={full} onclick={() => run(() => api.simInsert(a.uid, pick[a.uid] || randomUid()))}>{t('sim.insert')}</button>
						<button class="btn" onclick={() => run(() => api.simButton(a.uid))}>{t('sim.button')}</button>
					</div>
				</div>
			{/each}
		</div>
	{/if}
	{#if sim.displays.length}
		<div class="mt-5 grid gap-4 md:grid-cols-2">
			{#each [...sim.displays].sort((x, y) => (x.role === 'home' ? -1 : y.role === 'home' ? 1 : 0)) as d (d.uid)}
				{@const st = d.state}
				<div class="rounded-xl border border-amber-200 bg-surface/70 p-3 text-sm" data-testid="sim-display-{d.role}">
					<div class="mb-2 flex items-center justify-between font-medium">
						{t('sim.display', { side: d.role ? tSide(d.role) : d.uid })}
						<span class="flex items-center gap-2">
							<span class="chip">{d.params.w}×{d.params.h}{d.params.px === 'mono' ? ' mono' : ''}</span>
							{#if session.admin}<a class="text-xs underline" href="/lab/display">{t('sim.lab')}</a>{/if}
						</span>
					</div>
					{#if screens[d.uid]}
						<div class="mb-2 flex justify-center">
							<DisplayCanvas screen={screens[d.uid]} zoom={d.params.w <= 160 ? 3 : 1} label={t('sim.display', { side: d.role ? tSide(d.role) : d.uid })} testid="sim-display-canvas" />
						</div>
					{/if}
					{#if d.asleep}
						<p class="muted">{d.config.txt?.sleeping ?? 'zzz'}</p>
					{:else if st}
						<p class="muted"><span class="tabular-nums" data-testid="sim-display-score">{st.s[0]} : {st.s[1]}</span> · {st.ph}{st.pl.length ? ' · ' + st.pl.map((p) => p.n).join(', ') : ''}{st.clk ? ` · ${Math.ceil(st.clk.left_ms / 1000)} s${st.clk.run ? '' : ' ⏸'}` : ''}</p>
						{#if st.msg}<p class="muted" data-testid="sim-display-msg">{d.config.txt?.[st.msg] ?? st.msg}</p>{/if}
					{/if}
					{#if d.anim}<p class="muted mt-1">▶ {d.anim} ({d.anims})</p>{/if}
				</div>
			{/each}
		</div>
	{/if}
	{#if error}<p class="error mt-3">{error}</p>{/if}
</section>
