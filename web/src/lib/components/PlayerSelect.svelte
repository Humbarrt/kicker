<script lang="ts">
	// One player as a form field: shows the chosen player and opens the player picker (where a new
	// player can be created too). Keep it outside <form> elements: the picker's player editor
	// brings a form of its own.
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import { players } from '#lib/players.svelte.ts';
	import { t, tPlayer } from '#lib/i18n.svelte.ts';
	import PlayerAvatar from '#lib/components/PlayerAvatar.svelte';
	import PlayerPicker from '#lib/components/PlayerPicker.svelte';

	let {
		value = null,
		title = t('pick.choose'),
		label = '',
		compact = false,
		testid = undefined,
		onchange
	}: {
		value: number | null;
		/** The picker's title. */
		title?: string;
		/** aria-label of the button (the field's label, when it has no visible one). */
		label?: string;
		/** Smaller, for table rows. */
		compact?: boolean;
		testid?: string;
		onchange: (id: number) => unknown;
	} = $props();

	let open = $state(false);
	const p = $derived(value == null ? undefined : players.get(value));
</script>

<button type="button" class="input flex items-center gap-2 text-left {compact ? 'w-auto py-1' : ''}" onclick={() => (open = true)}
	aria-label={label ? `${label}: ${p ? tPlayer(p) : t('pick.choose')}` : undefined} aria-haspopup="dialog" data-testid={testid}>
	{#if p}<PlayerAvatar player={p} size={compact ? 20 : 24} />{/if}
	<span class="min-w-0 flex-1 truncate {p ? '' : 'text-stone-400'}">{p ? tPlayer(p) : t('pick.choose')}</span>
	<ChevronDown class="size-4 shrink-0 text-stone-500" aria-hidden="true" />
</button>
<PlayerPicker bind:open max={1} {title} onpick={async (ids) => void (await onchange(ids[0]))} />
