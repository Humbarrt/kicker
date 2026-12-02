<script lang="ts">
	// The side displays (spec 12 §3): which scores they show (saved at once), and their texts per
	// language – an own text for any message, empty = the standard translation. Admins only.
	import { api, type DisplayLook, type DisplayTexts } from '#lib/api/client.ts';
	import { i18n, t, tErr, type Key } from '#lib/i18n.svelte.ts';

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
			<label class="block"><span class="label">{t('dlook.score')}</span>
				<select class="input w-auto" bind:value={look.score} onchange={saveLook} data-testid="dlook-score">
					<option value="both">{t('dlook.score.both')}</option>
					<option value="own">{t('dlook.score.own')}</option>
				</select></label>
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
					{#if tooLong(data.overrides[lang][k])}<span class="mt-1 block text-sm text-red-700">{t('dtexts.too_long', { n: data.max_length })}</span>{/if}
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
