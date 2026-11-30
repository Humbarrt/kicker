<script lang="ts">
	// One field of a form generated from a JSON schema (see schemaform.ts).
	import type { JSONSchema } from '#lib/api/client.ts';
	import { kind, show, type FormValues } from '#lib/schemaform.ts';

	let { name, schema: p, values = $bindable(), required = false }: { name: string; schema: JSONSchema; values: FormValues; required?: boolean } = $props();
	const k = $derived(kind(p));
</script>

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
