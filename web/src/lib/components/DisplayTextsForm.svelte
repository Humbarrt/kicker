<script lang="ts">
	// The side displays (spec 12 §3): their look (saved at once), and their texts per
	// language – an own text for any message, empty = the standard translation. Admins only.
	import { api, type DisplayLook, type DisplayParams, type DisplayTexts } from '#lib/api/client.ts';
	import { loadCore, type Screen } from '#lib/display/core.ts';
	import { i18n, t, tErr, type Key } from '#lib/i18n.svelte.ts';
	import DisplayLookForm from '#lib/components/DisplayLookForm.svelte';

	let data = $state<DisplayTexts | null>(null);
	let look = $state<DisplayLook | null>(null);
	let lang = $state('');
	let error = $state('');
	let saved = $state(false);
	let busy = $state(false);

	$effect(() => {
		api.displayLook().then((l) => (look = l)).catch((e) => (error = tErr(e)));
		api.displayTexts()
			.then((d) => {
				data = d;
				lang = d.languages.includes(i18n.lang) ? i18n.lang : d.languages[0];
				for (const l of d.languages) d.overrides[l] ??= {};
			})
			.catch((e) => (error = tErr(e)));
	});

	async function saveLook() {
		if (!look) return;
		error = '';
		try {
			look = await api.saveDisplayLook($state.snapshot(look));
		} catch (err) {
			error = tErr(err);
		}
	}

	const tooLong = (v: string | undefined) => !!data && (v ?? '').trim().length > data.max_length;

	// Which connected side displays would shorten a text: measured by the display core with each
	// display's size and look (spec 12 §3.2).
	let checks = $state.raw<{ label: string; screen: Screen }[]>([]);
	$effect(() => {
		void (look && $state.snapshot(look)); // again when the look changes
		let made: { label: string; screen: Screen }[] = [];
		let stopped = false;
		(async () => {
			const [core, mods] = await Promise.all([loadCore(), api.modules()]);
			const seen = new Set<string>();
			for (const m of mods)
				for (const c of m.caps ?? []) {
					const p = c.params as DisplayParams | undefined;
					if (!c.capability.startsWith('display@') || !c.role || !p?.w || !p.h) continue;
					const own = await api.displayOwnLook(m.uid, c.instance);
					const key = `${p.w}x${p.h}:${p.px}:${JSON.stringify(own.look)}`;
					if (stopped || seen.has(key)) continue;
					seen.add(key);
					const screen = core.screen(p.w, p.h, p.px === 'mono');
					screen.config({ look: own.look });
					made.push({ label: `${p.w}×${p.h}`, screen });
				}
			if (stopped) made.forEach((x) => x.screen.free());
			else checks = made;
		})().catch(() => {}); // no core or no modules: no check
		return () => {
			stopped = true;
			made.forEach((x) => x.screen.free());
			made = [];
		};
	});
	function shortenedOn(k: string): string {
		if (!data) return '';
		const v = (data.overrides[lang]?.[k] || data.defaults[lang]?.[k] || '').trim();
		return [...new Set(checks.filter((c) => !c.screen.textFits(v)).map((c) => c.label))].join(', ');
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (!data) return;
		busy = true;
		error = '';
		saved = false;
		try {
			const d = await api.saveDisplayTexts($state.snapshot(data.overrides));
			for (const l of d.languages) d.overrides[l] ??= {};
			data = d;
			saved = true;
			setTimeout(() => (saved = false), 2500);
		} catch (err) {
			error = tErr(err);
		} finally {
			busy = false;
		}
	}
</script>

{#if data}
	<form class="card space-y-4" onsubmit={save} data-testid="display-texts">
		<h2 class="h2">{t('dtexts.title')}</h2>
		{#if look}
			<div>
				<h3 class="font-medium">{t('dlook.title')}</h3>
				<p class="muted mb-3">{t('dlook.hint')}</p>
				<DisplayLookForm bind:look onchange={saveLook} />
			</div>
		{/if}
		<div class="flex flex-wrap items-end justify-between gap-3 border-t border-stone-100 pt-4">
			<div>
				<h3 class="font-medium">{t('dtexts.texts')}</h3>
				<p class="muted">{t('dtexts.hint')}</p>
			</div>
			<label class="flex items-center gap-2"><span class="label mb-0">{t('dtexts.language')}</span>
				<select class="input w-auto" bind:value={lang} data-testid="dtexts-lang">
					{#each data.languages as l (l)}<option value={l}>{t(('lang.' + l) as Key)}</option>{/each}
				</select></label>
		</div>
		<div class="grid gap-3 sm:grid-cols-2">
			{#each data.keys as k (k)}
				<label class="block">
					<span class="label">{t(('dtexts.when.' + k) as Key)}</span>
					<input class="input" bind:value={data.overrides[lang][k]} placeholder={data.defaults[lang][k]}
						maxlength={data.max_length + 10} aria-invalid={tooLong(data.overrides[lang][k])} data-testid="dtext-{k}" />
					{#if tooLong(data.overrides[lang][k])}<span class="mt-1 block text-sm text-red-700">{t('dtexts.too_long', { n: data.max_length })}</span>
					{:else if shortenedOn(k)}<span class="mt-1 block text-sm text-amber-700" data-testid="dtext-{k}-short">{t('dtexts.shortened', { size: shortenedOn(k) })}</span>{/if}
				</label>
			{/each}
		</div>
		{#if error}<p class="error">{error}</p>{/if}
		<div class="flex items-center justify-end gap-3">
			{#if saved}<span class="muted" role="status">{t('dtexts.saved')}</span>{/if}
			<button class="btn btn-primary" disabled={busy || data.keys.some((k) => tooLong(data?.overrides[lang][k]))}>{t('app.save')}</button>
		</div>
	</form>
{:else if error}
	<p class="error">{error}</p>
{/if}
