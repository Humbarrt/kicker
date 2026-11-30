<script lang="ts">
	// The wiring editor of a generic module (spec 11 §6): which component is on which pins, with
	// its options and instance name. The module checks and stores it, then restarts; its instances
	// then appear for adoption with their roles as usual. The kicker remembers the last wiring it
	// saw on the module, so a module that lost it gets it back with one click.
	import Plus from '@lucide/svelte/icons/plus';
	import Trash from '@lucide/svelte/icons/trash';
	import History from '@lucide/svelte/icons/rotate-ccw-clock';
	import { api, ApiError, type ComponentDef, type ModuleInfo, type PinKind, type WiringEntry, type WiringView } from '#lib/api/client.ts';
	import { i18n, t, tErr } from '#lib/i18n.svelte.ts';
	import { dateTime } from '#lib/format.ts';
	import { collect, initial, type FormValues } from '#lib/schemaform.ts';
	import SchemaField from '#lib/components/SchemaField.svelte';

	let { module: m, onclose }: { module: ModuleInfo; onclose: () => void } = $props();

	type Row = { key: number; type: string; i: string; pins: Record<string, number | ''>; o: FormValues };

	let dialog: HTMLDialogElement | undefined = $state();
	let view = $state<WiringView | null>(null);
	let rows = $state<Row[]>([]);
	let loadError = $state('');
	let saveError = $state('');
	let busy = $state(false);
	let nextKey = 0;

	const comps = $derived(view?.components ?? []);
	const board = $derived(view?.board ?? null);
	const comp = (type: string): ComponentDef | undefined => comps.find((c) => c.type === type);

	function toRow(e: WiringEntry): Row {
		const c = comp(e.type);
		return { key: nextKey++, type: e.type, i: e.i, pins: { ...e.pins }, o: c?.options ? initial(c.options, e.o) : {} };
	}

	$effect(() => {
		dialog?.showModal();
		api.moduleWiring(m.uid)
			.then((v) => {
				view = v;
				rows = (v.wiring?.c ?? []).map(toRow);
			})
			.catch((e) => (loadError = tErr(e)));
	});

	// --- pins ------------------------------------------------------------------------------
	const usable = (kind: PinKind) => (board?.pins ?? []).filter((p) => p.kinds.includes(kind));
	/** Which instance uses a GPIO (other than row r's pin `pin`). */
	function usedBy(gpio: number, r: Row, pin: string): string | null {
		for (const other of rows) {
			for (const [name, g] of Object.entries(other.pins)) {
				if (g === gpio && !(other === r && name === pin)) return other.i || '?';
			}
		}
		return null;
	}
	function freePin(kind: PinKind): number | '' {
		return usable(kind).find((p) => !rows.some((r) => Object.values(r.pins).includes(p.gpio)))?.gpio ?? '';
	}

	function add() {
		const c = comps[0];
		if (!c) return;
		let n = 1;
		const base = c.type.split('_')[0];
		while (rows.some((r) => r.i === base + n)) n++;
		const row: Row = { key: nextKey++, type: c.type, i: base + n, pins: {}, o: c.options ? initial(c.options, undefined) : {} };
		rows.push(row);
		for (const p of c.pins) row.pins[p.name] = freePin(p.kind);
	}

	function changeType(r: Row, type: string) {
		const c = comp(type);
		r.type = type;
		r.pins = {};
		for (const p of c?.pins ?? []) r.pins[p.name] = freePin(p.kind);
		r.o = c?.options ? initial(c.options, undefined) : {};
	}

	// --- checks (the server and the module check again) -----------------------------------
	const NAME = /^[a-z][a-z0-9_]{0,15}$/;
	const problems = $derived.by(() => {
		const out: string[] = [];
		const seen = new Set<string>();
		for (const r of rows) {
			if (!NAME.test(r.i)) out.push(t('wiring.bad_name', { name: r.i || '…' }));
			else if (seen.has(r.i)) out.push(t('wiring.twice', { name: r.i }));
			seen.add(r.i);
			for (const [pin, g] of Object.entries(r.pins)) if (g === '') out.push(t('wiring.no_pin', { name: r.i, pin }));
		}
		return out;
	});

	function entries(): WiringEntry[] {
		return rows.map((r) => {
			const c = comp(r.type);
			const e: WiringEntry = { type: r.type, i: r.i, pins: Object.fromEntries(Object.entries(r.pins).map(([k, v]) => [k, Number(v)])) };
			const o = c?.options ? collect(c.options, r.o) : {};
			if (Object.keys(o).length) e.o = o;
			return e;
		});
	}

	const message = (e: unknown) => (e instanceof ApiError && e.code !== 'offline' && e.code !== 'not_wireable' ? e.message : tErr(e));

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		saveError = '';
		try {
			await api.setWiring(m.uid, entries());
			close();
		} catch (err) {
			saveError = message(err);
		} finally {
			busy = false;
		}
	}

	async function restore() {
		busy = true;
		saveError = '';
		try {
			await api.restoreWiring(m.uid);
			close();
		} catch (err) {
			saveError = message(err);
		} finally {
			busy = false;
		}
	}

	// the remembered wiring, when it differs from what the module has
	const sameWiring = (a: WiringEntry[], b: WiringEntry[]) => JSON.stringify(norm(a)) === JSON.stringify(norm(b));
	const norm = (list: WiringEntry[]) =>
		list.map((e) => ({ t: e.type, i: e.i, p: Object.entries(e.pins).sort(), o: Object.entries(e.o ?? {}).sort() }));
	const offerRestore = $derived(view?.remembered && view.remembered.c.length > 0 && !sameWiring(view.remembered.c, view.wiring?.c ?? []));
	const pinLabel = (gpio: number) => board?.pins.find((p) => p.gpio === gpio)?.label ?? `GPIO ${gpio}`;

	function close() {
		dialog?.close(); // fires onclose
	}
</script>

<dialog bind:this={dialog} onclose={onclose} class="m-auto w-[min(44rem,calc(100vw-2rem))] rounded-2xl bg-white p-0 text-left shadow-xl backdrop:bg-stone-900/40" data-testid="wiring-dialog">
	<form class="space-y-4 p-5" onsubmit={save}>
		<div>
			<h2 class="h2">{t('wiring.title', { name: m.name })}</h2>
			<p class="muted text-sm">{board ? t('wiring.board', { board: board.name }) : ''} {t('wiring.intro')}</p>
		</div>

		{#if loadError}
			<p class="error">{loadError}</p>
		{:else if view}
			{#if view.error}<p class="error" data-testid="wiring-error">{view.error}</p>{/if}
			{#if !board}<p class="notice">{t('wiring.no_board', { hw: m.hardware })}</p>{/if}

			{#if offerRestore}
				<div class="flex flex-wrap items-center gap-3 rounded-xl border border-sky-200 bg-sky-50 p-3 text-sm text-sky-950" data-testid="wiring-remembered">
					<History class="size-5 shrink-0" aria-hidden="true" />
					<div class="min-w-0 flex-1">
						<p class="font-medium">{t('wiring.remembered', { when: dateTime(view.remembered!.at, i18n.lang) })}</p>
						<p class="font-mono text-xs">
							{view.remembered!.c.map((e) => `${e.i}: ${comp(e.type)?.name ?? e.type} ${Object.entries(e.pins).map(([k, g]) => `${k}=${pinLabel(g)}`).join(' ')}`).join(' · ')}
						</p>
					</div>
					<button type="button" class="btn" disabled={busy || !m.online} onclick={restore} data-testid="wiring-restore">{t('wiring.restore')}</button>
				</div>
			{/if}

			{#if rows.length === 0}
				<p class="muted text-sm" data-testid="wiring-empty">{t('wiring.empty')}</p>
			{/if}
			{#each rows as r, idx (r.key)}
				{@const c = comp(r.type)}
				<fieldset class="space-y-3 rounded-xl border border-stone-200 p-3" data-testid="wiring-row" data-instance={r.i}>
					<div class="flex flex-wrap items-end gap-3">
						<label class="min-w-40 flex-1">
							<span class="label">{t('wiring.component')}</span>
							<select class="input" value={r.type} onchange={(e) => changeType(r, e.currentTarget.value)} data-testid="wiring-type">
								{#each comps as option (option.type)}<option value={option.type}>{option.name}</option>{/each}
							</select>
						</label>
						<label class="min-w-32 flex-1">
							<span class="label">{t('wiring.instance')}</span>
							<input class="input font-mono" bind:value={r.i} autocomplete="off" spellcheck="false" data-testid="wiring-instance" />
						</label>
						<button type="button" class="grid size-9 place-items-center rounded-full text-stone-600 hover:bg-stone-100" title={t('wiring.remove')} aria-label={t('wiring.remove')}
							onclick={() => rows.splice(idx, 1)} data-testid="wiring-remove"><Trash class="size-4" aria-hidden="true" /></button>
					</div>
					<div class="grid gap-3 sm:grid-cols-3">
						{#each c?.pins ?? [] as pin (pin.name)}
							<label class="block">
								<span class="label">{t('wiring.pin', { pin: pin.name, kind: t(`wiring.kind.${pin.kind}`) })}</span>
								<select class="input" bind:value={r.pins[pin.name]} data-testid="wiring-pin" data-pin={pin.name}>
									<option value="">—</option>
									{#each usable(pin.kind) as bp (bp.gpio)}
										{@const by = usedBy(bp.gpio, r, pin.name)}
										<option value={bp.gpio} disabled={by !== null}>{bp.label}{by ? ` (${t('wiring.used_by', { name: by })})` : ''}</option>
									{/each}
								</select>
							</label>
						{/each}
						{#each Object.entries(c?.options?.properties ?? {}) as [name, p] (name)}
							<SchemaField {name} schema={p} bind:values={r.o} />
						{/each}
					</div>
				</fieldset>
			{/each}

			<button type="button" class="btn" disabled={!board || comps.length === 0} onclick={add} data-testid="wiring-add"><Plus class="size-4" aria-hidden="true" />{t('wiring.add')}</button>

			{#if problems.length}
				<ul class="list-disc pl-5 text-sm text-amber-800" data-testid="wiring-problems">
					{#each problems as p (p)}<li>{p}</li>{/each}
				</ul>
			{/if}
			{#if saveError}<p class="error" data-testid="wiring-save-error">{saveError}</p>{/if}
		{/if}

		<div class="flex flex-wrap items-center justify-end gap-2 border-t border-stone-100 pt-4">
			{#if !m.online}<span class="muted mr-auto text-sm">{t('wiring.offline')}</span>{/if}
			<button type="button" class="btn" onclick={close}>{t('app.cancel')}</button>
			<button class="btn btn-primary" disabled={busy || !view || problems.length > 0 || !m.online} data-testid="wiring-save">{t('wiring.save')}</button>
		</div>
	</form>
</dialog>
