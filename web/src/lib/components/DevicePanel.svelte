<script lang="ts" module>
	import type { CapabilitySchema as Schema } from '#lib/api/client.ts';
	// schemas are the same for every instance of a capability: fetched once per page load
	const cache = new Map<string, Promise<Schema>>();
</script>

<script lang="ts">
	// The device panel of a third-party capability instance (spec 11 §5): what its repository says
	// about it, a settings form and command buttons generated from its schema, and its last
	// events. Third-party capabilities aren't used in games; this is how they are driven.
	import Check from '@lucide/svelte/icons/check';
	import Send from '@lucide/svelte/icons/send';
	import { api, ApiError, type CapView, type CapabilitySchema, type JSONSchema } from '#lib/api/client.ts';
	import { i18n, t, tErr } from '#lib/i18n.svelte.ts';
	import { ago } from '#lib/format.ts';

	let { uid, cap, adopted, online, onsaved }: { uid: string; cap: CapView; adopted: boolean; online: boolean; onsaved: () => void } = $props();

	let schema = $state<CapabilitySchema | null>(null);
	let loadError = $state('');
	$effect(() => {
		const key = cap.capability;
		if (!cache.has(key)) cache.set(key, api.capabilitySchema(key));
		cache.get(key)!.then((s) => (schema = s)).catch((e) => (loadError = tErr(e)));
	});

	const defs = $derived(schema?.schema.$defs ?? {});
	const config = $derived(defs.config?.properties ? defs.config : null);
	const commands = $derived(
		Object.keys(defs)
			.filter((k) => k.startsWith('command.'))
			.sort()
			.map((k) => ({ name: k.slice('command.'.length), schema: defs[k].properties ? defs[k] : null }))
	);

	// --- the forms ---------------------------------------------------------------------------
	type Kind = 'enum' | 'boolean' | 'integer' | 'number' | 'string' | 'json';
	function kind(p: JSONSchema): Kind {
		if (p.enum) return 'enum';
		const types = ([] as string[]).concat(p.type ?? []).filter((x) => x !== 'null');
		if (types.length === 1 && ['boolean', 'integer', 'number', 'string'].includes(types[0])) return types[0] as Kind;
		return 'json';
	}
	const show = (v: unknown) => (v === undefined || v === null ? '' : typeof v === 'string' ? v : JSON.stringify(v));

	/** Form values as strings (booleans as booleans), from a stored object. */
	function initial(s: JSONSchema, from: Record<string, unknown> | undefined): Record<string, string | boolean> {
		const out: Record<string, string | boolean> = {};
		for (const [name, p] of Object.entries(s.properties ?? {})) {
			const v = from?.[name];
			out[name] = kind(p) === 'boolean' ? v === true : kind(p) === 'enum' && v !== undefined ? JSON.stringify(v) : show(v);
		}
		return out;
	}

	/** The object to send: empty fields are left out; the server checks the rest. */
	function collect(s: JSONSchema, values: Record<string, string | boolean>): Record<string, unknown> {
		const out: Record<string, unknown> = {};
		for (const [name, p] of Object.entries(s.properties ?? {})) {
			const v = values[name];
			if (typeof v === 'boolean') {
				out[name] = v;
				continue;
			}
			if (v === '' || v === undefined) continue;
			switch (kind(p)) {
				case 'integer':
				case 'number':
					out[name] = Number(v);
					break;
				case 'enum':
					out[name] = JSON.parse(v);
					break;
				case 'json':
					try {
						out[name] = JSON.parse(v);
					} catch {
						out[name] = v; // the server says what is wrong
					}
					break;
				default:
					out[name] = v;
			}
		}
		return out;
	}

	const message = (e: unknown) => (e instanceof ApiError && ['invalid_config', 'invalid_command', 'module_error'].includes(e.code) ? e.message : tErr(e));

	let cfgValues = $state<Record<string, string | boolean>>({});
	let cfgError = $state('');
	let cfgSaved = $state(false);
	$effect(() => {
		if (config) cfgValues = initial(config, cap.config);
	});

	async function saveConfig(e: SubmitEvent) {
		e.preventDefault();
		if (!config) return;
		cfgError = '';
		cfgSaved = false;
		try {
			await api.setConfig(uid, cap.instance, collect(config, cfgValues));
			cfgSaved = true;
			onsaved();
		} catch (err) {
			cfgError = message(err);
		}
	}

	let cmdValues = $state<Record<string, Record<string, string | boolean>>>({});
	let cmdResult = $state<Record<string, { ok: boolean; text: string }>>({});
	$effect(() => {
		for (const c of commands) if (c.schema && !cmdValues[c.name]) cmdValues[c.name] = initial(c.schema, undefined);
	});

	async function send(name: string, s: JSONSchema | null) {
		delete cmdResult[name];
		try {
			await api.instanceCommand(uid, cap.instance, name, s ? collect(s, cmdValues[name]) : null);
			cmdResult[name] = { ok: true, text: t('device.sent') };
		} catch (err) {
			cmdResult[name] = { ok: false, text: message(err) };
		}
	}

	let now = $state(Date.now());
	$effect(() => {
		void cap.recent;
		now = Date.now();
	});
</script>

{#snippet field(name: string, p: JSONSchema, values: Record<string, string | boolean>, required: boolean)}
	{@const k = kind(p)}
	{#if k === 'boolean'}
		<label class="flex items-center gap-2 self-end pb-2 text-sm">
			<input type="checkbox" class="size-4" bind:checked={values[name] as boolean} data-field={name} />
			<span>{p.title ?? name}</span>
		</label>
	{:else}
		<label class="block">
			<span class="label">{p.title ?? name}{required ? ' *' : ''}</span>
			{#if k === 'enum'}
				<select class="input" bind:value={values[name]} data-field={name}>
					{#if !required}<option value="">—</option>{/if}
					{#each p.enum ?? [] as v (JSON.stringify(v))}<option value={JSON.stringify(v)}>{show(v)}</option>{/each}
				</select>
			{:else if k === 'integer' || k === 'number'}
				<input class="input" type="number" step={k === 'integer' ? 1 : 'any'} min={p.minimum} max={p.maximum} bind:value={values[name]} data-field={name} />
			{:else}
				<input class="input {k === 'json' ? 'font-mono' : ''}" bind:value={values[name]} placeholder={k === 'json' ? 'JSON' : ''} data-field={name} />
			{/if}
			{#if p.description}<span class="mt-1 block text-xs text-stone-500">{p.description}</span>{/if}
		</label>
	{/if}
{/snippet}

<div class="mt-3 space-y-4 rounded-xl bg-stone-50 p-4" data-testid="device-panel">
	{#if loadError}
		<p class="error">{loadError}</p>
	{:else if schema}
		<p class="font-mono text-xs text-stone-500">{cap.instance} · {cap.capability}</p>
		<p class="text-sm">
			{#if schema.schema.description}{schema.schema.description}{' '}{/if}<span class="muted">{t('device.from', { repo: schema.repo_name })}</span>
		</p>
		{#if !adopted}<p class="notice">{t('device.adopt_first')}</p>{/if}

		{#if config}
			<form class="space-y-3" onsubmit={saveConfig} data-testid="device-config">
				<h4 class="text-xs font-semibold tracking-wide text-stone-500 uppercase">{t('device.settings')}</h4>
				<div class="grid gap-3 sm:grid-cols-3">
					{#each Object.entries(config.properties ?? {}) as [name, p] (name)}{@render field(name, p, cfgValues, config.required?.includes(name) ?? false)}{/each}
				</div>
				<div class="flex items-center gap-2">
					<button class="btn btn-sm" disabled={!adopted} data-testid="device-config-save">{t('modules.apply')}</button>
					{#if cfgSaved}<Check class="size-4 text-emerald-700" aria-hidden="true" />{/if}
					{#if cfgError}<p class="error" data-testid="device-config-error">{cfgError}</p>{/if}
				</div>
			</form>
		{/if}

		{#if commands.length}
			<div class="space-y-2">
				<h4 class="text-xs font-semibold tracking-wide text-stone-500 uppercase">{t('device.commands')}</h4>
				{#each commands as c (c.name)}
					<div class="flex flex-wrap items-end gap-3 rounded-lg border border-stone-200 bg-white p-3" data-testid="device-command" data-command={c.name}>
						{#if c.schema && cmdValues[c.name]}
							{#each Object.entries(c.schema.properties ?? {}) as [name, p] (name)}
								<div class="min-w-40 flex-1">{@render field(name, p, cmdValues[c.name], c.schema.required?.includes(name) ?? false)}</div>
							{/each}
						{/if}
						<button class="btn btn-sm" disabled={!adopted || !online} onclick={() => send(c.name, c.schema)} data-testid="device-send">
							<Send class="size-4" aria-hidden="true" />{c.name}
						</button>
						{#if cmdResult[c.name]}
							<span class="w-full text-sm {cmdResult[c.name].ok ? 'text-emerald-700' : 'error'}" data-testid="device-result">{cmdResult[c.name].text}</span>
						{/if}
					</div>
				{/each}
			</div>
		{/if}

		<div class="space-y-1">
			<h4 class="text-xs font-semibold tracking-wide text-stone-500 uppercase">{t('device.events')}</h4>
			{#if cap.recent?.length}
				<ul class="divide-y divide-stone-200 text-sm" data-testid="device-events">
					{#each cap.recent as e, i (i + e.at)}
						<li class="flex flex-wrap items-baseline gap-x-3 py-1">
							<span class="font-medium">{e.name}</span>
							{#if e.data !== undefined && e.data !== null}<code class="font-mono text-xs break-all">{JSON.stringify(e.data)}</code>{/if}
							<span class="muted ml-auto text-xs">{ago(Date.parse(e.at), now, i18n.lang)}</span>
						</li>
					{/each}
				</ul>
			{:else}
				<p class="muted text-sm">{t('device.no_events')}</p>
			{/if}
		</div>
	{/if}
</div>
