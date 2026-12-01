<script lang="ts">
	// Assign an (unknown) coin to a player – picked with the player picker, where a new player
	// can be created on the spot.
	import { api } from '#lib/api/client.ts';
	import { players } from '#lib/players.svelte.ts';
	import { t, tErr } from '#lib/i18n.svelte.ts';
	import PlayerSelect from '#lib/components/PlayerSelect.svelte';

	let { open = $bindable(false), uid }: { open: boolean; uid: string } = $props();

	let dialog: HTMLDialogElement | undefined = $state();
	let player = $state<number | null>(null);
	let label = $state('');
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		if (!dialog) return;
		if (open && !dialog.open) {
			player = null;
			label = error = '';
			players.reload();
			dialog.showModal();
		} else if (!open && dialog.open) dialog.close();
	});

	async function assign(e: SubmitEvent) {
		e.preventDefault();
		if (player == null) return;
		busy = true;
		error = '';
		try {
			await api.assignCoin(uid, player, label);
			open = false;
		} catch (err) {
			error = tErr(err);
		} finally {
			busy = false;
		}
	}
</script>

<dialog bind:this={dialog} onclose={() => (open = false)}
	class="m-auto w-[min(28rem,calc(100vw-2rem))] rounded-2xl bg-surface p-0 shadow-xl backdrop:bg-black/40">
	<div class="space-y-4 p-6">
		<h2 class="h2">{t('coins.assign_title', { uid })}</h2>
		<!-- outside the <form>: the picker brings a form of its own -->
		<div><span class="label">{t('coins.player')}</span>
			<PlayerSelect value={player} label={t('coins.player')} testid="assign-player" onchange={(id) => (player = id)} /></div>
		<form class="space-y-4" onsubmit={assign}>
			<label class="block"><span class="label">{t('coins.label')}</span>
				<input class="input" bind:value={label} maxlength="40" placeholder={t('coins.label_hint')} /></label>
			{#if error}<p class="error">{error}</p>{/if}
			<div class="flex justify-end gap-2">
				<button type="button" class="btn" onclick={() => (open = false)}>{t('app.cancel')}</button>
				<button class="btn btn-primary" disabled={busy || player == null} data-testid="assign-coin">{t('coins.assign')}</button>
			</div>
		</form>
	</div>
</dialog>
