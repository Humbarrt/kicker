<script lang="ts">
	// A side display's own look on its module card (spec 12 §3.1); without one it has the look of
	// all displays (Settings → Table).
	import Check from '@lucide/svelte/icons/check';
	import { api, type DisplayLook } from '#lib/api/client.ts';
	import { t, tErr } from '#lib/i18n.svelte.ts';
	import DisplayLookForm from '#lib/components/DisplayLookForm.svelte';

	let { uid, instance }: { uid: string; instance: string } = $props();

	let look = $state<DisplayLook | null>(null);
	let own = $state(false);
	let error = $state('');
	let saved = $state(false);

	$effect(() => {
		api.displayOwnLook(uid, instance)
			.then((v) => ((look = v.look), (own = v.own)))
			.catch((e) => (error = tErr(e)));
	});

	async function run(f: () => Promise<{ look: DisplayLook; own: boolean }>) {
		error = '';
		saved = false;
		try {
			const v = await f();
			look = v.look;
			own = v.own;
			saved = true;
		} catch (err) {
			error = tErr(err);
		}
	}
	const save = () => look && run(() => api.saveDisplayOwnLook(uid, instance, $state.snapshot(look!)));
	const toggle = (on: boolean) => (on ? save() : run(() => api.removeDisplayOwnLook(uid, instance)));
</script>

<div class="mt-2 space-y-3 rounded-xl bg-stone-50 p-3" data-testid="own-look">
	<label class="flex items-center gap-2">
		<input type="checkbox" checked={own} onchange={(e) => toggle(e.currentTarget.checked)} data-testid="own-look-toggle" />
		<span>{t('dlook.own')}</span>
		{#if saved}<Check class="size-4 text-emerald-700" aria-hidden="true" />{/if}
	</label>
	{#if !own}<p class="muted">{t('dlook.own_hint')}</p>{/if}
	{#if own && look}<DisplayLookForm bind:look onchange={save} testid="own-look" />{/if}
	{#if error}<p class="error">{error}</p>{/if}
</div>
