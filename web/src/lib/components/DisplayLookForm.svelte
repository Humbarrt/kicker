<script lang="ts">
	// How a side display shows things (spec 12 §3.1): font, what the top and bottom lines show (by
	// preference: the first that has something to show), scores, alerts, names. Every change is
	// passed on at once; the caller saves it.
	import type { DisplayLook, DisplaySlot } from '#lib/api/client.ts';
	import { t, type Key } from '#lib/i18n.svelte.ts';

	let { look = $bindable(), onchange, testid = 'dlook' }: { look: DisplayLook; onchange: () => void; testid?: string } = $props();

	const slots: DisplaySlot[] = ['msg', 'clock', 'team', 'players', 'none'];
	const seps = [' & ', ' • ', ' - ', ' / ', ' + '];

	// A line's list as selects: one per entry, plus an empty one to add a fallback (unless the list
	// ends in "none" or has every slot). Choosing "" cuts the list there.
	function choices(list: DisplaySlot[], i: number): DisplaySlot[] {
		return slots.filter((s) => s === list[i] || !list.slice(0, i).includes(s));
	}
	function setSlot(line: 'top' | 'bottom', i: number, v: string) {
		const list = look[line].slice(0, i);
		if (v) list.push(v as DisplaySlot);
		look[line] = list.length ? list : ['none'];
		onchange();
	}
	const canAdd = (list: DisplaySlot[]) => list.length < slots.length && list[list.length - 1] !== 'none';

	function setSep(v: string) {
		look.sep = v;
		onchange();
	}
	const shown = (s: string) => s.replaceAll(' ', '·');
</script>

<div class="grid gap-4 sm:grid-cols-2" data-testid={testid}>
	{#each ['top', 'bottom'] as const as line (line)}
		<fieldset class="sm:col-span-2">
			<legend class="label">{t(`dlook.${line}`)}</legend>
			<div class="flex flex-wrap items-center gap-2">
				{#each look[line] as s, i (i)}
					{#if i > 0}<span class="muted">{t('dlook.else')}</span>{/if}
					<select class="input w-auto" value={s} onchange={(e) => setSlot(line, i, e.currentTarget.value)} data-testid="{testid}-{line}-{i}">
						{#if i > 0}<option value="">–</option>{/if}
						{#each choices(look[line], i) as c (c)}<option value={c}>{t(('dlook.slot.' + c) as Key)}</option>{/each}
					</select>
				{/each}
				{#if canAdd(look[line])}
					<span class="muted">{t('dlook.else')}</span>
					<select class="input w-auto" value="" onchange={(e) => setSlot(line, look[line].length, e.currentTarget.value)} data-testid="{testid}-{line}-add">
						<option value="">–</option>
						{#each choices(look[line], look[line].length) as c (c)}<option value={c}>{t(('dlook.slot.' + c) as Key)}</option>{/each}
					</select>
				{/if}
			</div>
			{#if line === 'bottom'}<span class="mt-1 block text-xs text-stone-500">{t('dlook.lines_hint')}</span>{/if}
		</fieldset>
	{/each}
	<label class="block"><span class="label">{t('dlook.score')}</span>
		<select class="input" bind:value={look.score} {onchange} data-testid="{testid}-score">
			<option value="both">{t('dlook.score.both')}</option>
			<option value="own">{t('dlook.score.own')}</option>
		</select></label>
	<label class="block"><span class="label">{t('dlook.font')}</span>
		<select class="input" bind:value={look.font} {onchange} data-testid="{testid}-font">
			<option value="pixel">{t('dlook.font.pixel')}</option>
			<option value="smooth">{t('dlook.font.smooth')}</option>
		</select></label>
	<label class="block"><span class="label">{t('dlook.alerts')}</span>
		<select class="input" bind:value={look.alerts} {onchange} data-testid="{testid}-alerts">
			<option value="bar">{t('dlook.alerts.bar')}</option>
			<option value="plain">{t('dlook.alerts.plain')}</option>
		</select></label>
	<label class="block"><span class="label">{t('dlook.names')}</span>
		<select class="input" bind:value={look.names} {onchange} data-testid="{testid}-names">
			<option value="together">{t('dlook.names.together')}</option>
			<option value="turns">{t('dlook.names.turns')}</option>
		</select></label>
	<label class="block"><span class="label">{t('dlook.abbrev')}</span>
		<select class="input" bind:value={look.abbrev} {onchange} data-testid="{testid}-abbrev">
			<option value="always">{t('dlook.abbrev.always')}</option>
			<option value="fit">{t('dlook.abbrev.fit')}</option>
			<option value="never">{t('dlook.abbrev.never')}</option>
		</select></label>
	<label class="block"><span class="label">{t('dlook.frame')}</span>
		<select class="input" bind:value={look.frame} {onchange} data-testid="{testid}-frame">
			<option value="ring">{t('dlook.frame.ring')}</option>
			<option value="strip">{t('dlook.frame.strip')}</option>
			<option value="none">{t('dlook.frame.none')}</option>
		</select>
		<span class="mt-1 block text-xs text-stone-500">{t('dlook.frame_hint')}</span></label>
	<div class="block">
		<label class="label" for="{testid}-sep">{t('dlook.sep')}</label>
		<div class="flex flex-wrap items-center gap-1">
			<input id="{testid}-sep" class="input w-20 font-mono" maxlength="5" bind:value={look.sep} {onchange} data-testid="{testid}-sep" />
			{#each seps as s (s)}
				<button type="button" class="btn btn-sm font-mono" class:btn-primary={look.sep === s} onclick={() => setSep(s)}
					title={shown(s)}>{s.trim()}</button>
			{/each}
		</div>
		<span class="mt-1 block text-xs text-stone-500">{t('dlook.sep_hint')}</span>
	</div>
	<label class="block"><span class="label">{t('dlook.turn_s')}</span>
		<input class="input w-24" type="number" min="1" max="10" bind:value={look.turn_s} {onchange} data-testid="{testid}-turn" />
		<span class="mt-1 block text-xs text-stone-500">{t('dlook.turn_hint')}</span></label>
</div>
