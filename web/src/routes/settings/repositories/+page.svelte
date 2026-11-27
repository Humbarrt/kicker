<script lang="ts">
	// Settings → Repositories (admins, spec 11 §4): kicker's own repository and the ones added by
	// admins – GitHub repositories or addresses with signed releases. Adding reads the repository
	// first and shows who it comes from, its key and its modules, with a warning; a changed key
	// blocks the repository until an admin accepts it.
	import { api, type Repo, type RepoPreview } from '#lib/api/client.ts';
	import { live } from '#lib/live.svelte.ts';
	import { i18n, t, tErr } from '#lib/i18n.svelte.ts';
	import { ago, dateTime } from '#lib/format.ts';
	import RefreshCw from '@lucide/svelte/icons/refresh-cw';
	import EllipsisVertical from '@lucide/svelte/icons/ellipsis-vertical';
	import Plus from '@lucide/svelte/icons/plus';
	import Package from '@lucide/svelte/icons/package';
	import Globe from '@lucide/svelte/icons/globe';
	import KeyRound from '@lucide/svelte/icons/key-round';
	import TriangleAlert from '@lucide/svelte/icons/triangle-exclamation-point';
	import ExternalLink from '@lucide/svelte/icons/external-link';

	let repos = $state<Repo[] | null>(null);
	let error = $state('');
	let now = $state(Date.now());
	let menu = $state<string | null>(null);
	let refreshing = $state<string | null>(null);

	$effect(() => {
		void live.repositoriesRev;
		api.repositories()
			.then((r) => ((repos = r), (now = Date.now())))
			.catch((e) => (error = tErr(e)));
	});

	function replace(r: Repo) {
		if (repos) repos = repos.map((x) => (x.id === r.id ? r : x));
	}

	async function refresh(r: Repo) {
		refreshing = r.id;
		error = '';
		try {
			replace(await api.refreshRepository(r.id));
			now = Date.now();
		} catch (e) {
			error = tErr(e);
		} finally {
			refreshing = null;
		}
	}

	async function remove(r: Repo) {
		menu = null;
		if (!confirm(t('repo.confirm_remove', { name: r.name }))) return;
		error = '';
		try {
			await api.removeRepository(r.id);
			repos = repos?.filter((x) => x.id !== r.id) ?? null;
		} catch (e) {
			error = tErr(e);
		}
	}

	/** Where the repository can be looked at in a browser. */
	function sourceUrl(kind: string, source: string): string {
		return kind === 'github' ? `https://github.com/${source}` : source;
	}

	// --- adding --------------------------------------------------------------------------------
	let addDialog: HTMLDialogElement | undefined = $state();
	let source = $state('');
	let preview = $state<RepoPreview | null>(null);
	let busy = $state(false);
	let addError = $state('');

	function openAdd() {
		source = '';
		preview = null;
		addError = '';
		addDialog?.showModal();
	}

	async function check(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		addError = '';
		try {
			preview = await api.previewRepository(source.trim());
		} catch (err) {
			addError = tErr(err);
		} finally {
			busy = false;
		}
	}

	async function add() {
		if (!preview) return;
		busy = true;
		addError = '';
		try {
			const r = await api.addRepository(source.trim(), preview.fingerprint);
			repos = [...(repos ?? []).filter((x) => x.id !== r.id), r];
			addDialog?.close();
		} catch (err) {
			addError = tErr(err);
		} finally {
			busy = false;
		}
	}

	// --- a changed key ---------------------------------------------------------------------------
	let keyDialog: HTMLDialogElement | undefined = $state();
	let keyRepo = $state<Repo | null>(null);
	let keyError = $state('');

	function askKey(r: Repo) {
		keyRepo = r;
		keyError = '';
		keyDialog?.showModal();
	}

	async function acceptKey() {
		if (!keyRepo) return;
		busy = true;
		keyError = '';
		try {
			replace(await api.acceptRepositoryKey(keyRepo.id));
			keyDialog?.close();
		} catch (err) {
			keyError = tErr(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:window onclick={(e) => menu && !(e.target as HTMLElement).closest('[data-menu]') && (menu = null)} />

{#snippet moduleList(modules: { mf: string; name: string; description?: string; docs?: string }[])}
	{#if modules.length}
		<ul class="divide-y divide-stone-100 text-sm">
			{#each modules as m (m.mf)}
				<li class="flex flex-wrap items-baseline gap-x-2 py-1.5" data-testid="repo-module">
					<span class="font-medium">{m.name}</span>
					<span class="muted font-mono text-xs">{m.mf}</span>
					{#if m.docs}<a class="ml-auto inline-flex items-center gap-1 text-xs underline underline-offset-2" href={m.docs} target="_blank" rel="noopener noreferrer"
							>{t('repo.docs')}<ExternalLink class="size-3" aria-hidden="true" /></a>{/if}
					{#if m.description}<p class="muted w-full text-xs">{m.description}</p>{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="muted text-sm">{t('repo.no_modules')}</p>
	{/if}
{/snippet}

{#snippet conflicts(list: { what: string; owner: string }[])}
	{#if list.length}
		<div class="notice space-y-1" data-testid="repo-conflicts">
			<p>{t('repo.conflicts')}</p>
			<ul class="list-disc pl-5 text-xs">
				{#each list as c (c.what)}<li><span class="font-mono">{c.what}</span> – {c.owner}</li>{/each}
			</ul>
		</div>
	{/if}
{/snippet}

<div class="space-y-6">
	<section class="card flex flex-wrap items-center gap-4">
		<div class="min-w-64 flex-1">
			<h2 class="h2">{t('repo.title')}</h2>
			<p class="muted text-sm">{t('repo.intro')}</p>
		</div>
		<button class="btn btn-primary" onclick={openAdd} data-testid="repo-add"><Plus class="size-4" aria-hidden="true" />{t('repo.add')}</button>
	</section>

	{#if error}<p class="error">{error}</p>{/if}

	{#if repos}
		{#each repos as r (r.id)}
			<section class="card space-y-3" data-testid="repo" data-repo={r.builtin ? 'builtin' : r.source}>
				<div class="flex items-start gap-3">
					<div class="mt-0.5 grid size-9 shrink-0 place-items-center rounded-xl bg-stone-100 text-stone-600">
						{#if r.kind === 'github'}<Package class="size-5" aria-hidden="true" />{:else}<Globe class="size-5" aria-hidden="true" />{/if}
					</div>
					<div class="min-w-0 flex-1">
						<h3 class="flex flex-wrap items-center gap-2 font-semibold">
							<span data-testid="repo-name">{r.name}</span>
							{#if r.builtin}<span class="chip bg-stone-100 text-stone-600">{t('repo.builtin')}</span>{/if}
							{#if r.version}<span class="chip bg-emerald-50 text-emerald-800" data-testid="repo-version">{r.version}</span>{/if}
						</h3>
						<p class="muted text-sm">
							{r.author}{#if r.source}{' · '}<a class="underline underline-offset-2" href={sourceUrl(r.kind, r.source)} target="_blank" rel="noopener noreferrer">{r.source}</a>{/if}
						</p>
						{#if r.description}<p class="mt-1 text-sm">{r.description}</p>{/if}
					</div>
					<button class="grid size-8 shrink-0 place-items-center rounded-full text-stone-600 hover:bg-stone-100 disabled:opacity-50" title={t('repo.refresh')} aria-label={t('repo.refresh')}
						disabled={refreshing === r.id} onclick={() => refresh(r)} data-testid="repo-refresh">
						<RefreshCw class="size-4 {refreshing === r.id ? 'animate-spin' : ''}" aria-hidden="true" />
					</button>
					{#if !r.builtin}
						<div class="relative" data-menu>
							<button class="grid size-8 place-items-center rounded-full text-stone-600 hover:bg-stone-100" aria-label={t('repo.actions')}
								onclick={() => (menu = menu === r.id ? null : r.id)} data-testid="repo-menu"><EllipsisVertical class="size-5" aria-hidden="true" /></button>
							{#if menu === r.id}
								<div class="absolute right-0 z-10 mt-1 w-48 rounded-xl border border-stone-200 bg-white py-1 text-left text-sm shadow-lg">
									{#if r.homepage}
										<a class="block px-4 py-2 hover:bg-stone-50" href={r.homepage} target="_blank" rel="noopener noreferrer" onclick={() => (menu = null)}>{t('repo.homepage')}</a>
									{/if}
									<button class="block w-full px-4 py-2 text-left text-red-700 hover:bg-stone-50" onclick={() => remove(r)} data-testid="repo-remove">{t('repo.remove')}</button>
								</div>
							{/if}
						</div>
					{/if}
				</div>

				{#if r.key_changed}
					<div class="flex flex-wrap items-center gap-3 rounded-xl border border-red-200 bg-red-50 p-3 text-sm text-red-900" data-testid="repo-key-changed">
						<KeyRound class="size-5 shrink-0" aria-hidden="true" />
						<p class="min-w-0 flex-1">{t('repo.key_changed')}</p>
						<button class="btn" onclick={() => askKey(r)} data-testid="repo-key-review">{t('repo.key_review')}</button>
					</div>
				{/if}
				{#if r.error}<p class="error" data-testid="repo-error">{r.error}</p>{/if}
				{#if r.state}<p class="muted text-sm" data-testid="repo-state">{t(`repo.state.${r.state}`)}</p>{/if}
				{#if r.needs_server}<p class="notice" data-testid="repo-needs">{t('repo.needs_server', { version: r.needs_for ?? '', server: r.needs_server })}</p>{/if}
				{@render conflicts(r.conflicts)}

				{#if !r.state || r.modules.length}{@render moduleList(r.modules)}{/if}

				{#if r.date || r.fingerprint || r.last_refresh || r.added_by}
					<p class="muted flex flex-wrap gap-x-3 gap-y-1 border-t border-stone-100 pt-3 text-xs">
						{#if r.date}<span>{t('repo.released', { when: dateTime(r.date, i18n.lang) })}</span>{/if}
						{#if r.fingerprint}<span>{t('repo.key')} <span class="font-mono" data-testid="repo-fingerprint">{r.fingerprint}</span></span>{/if}
						{#if r.last_refresh}<span>{t('repo.last_refresh', { when: ago(Date.parse(r.last_refresh), now, i18n.lang) })}</span>{/if}
						{#if r.added_by && r.added_at}<span>{t('repo.added_by', { name: r.added_by, when: dateTime(r.added_at, i18n.lang) })}</span>{/if}
					</p>
				{/if}
			</section>
		{/each}
	{/if}
</div>

<!-- Adding a repository: read it, show it with the warning, then add -->
<dialog bind:this={addDialog} class="m-auto w-[min(36rem,calc(100vw-2rem))] rounded-2xl bg-white p-0 text-left shadow-xl backdrop:bg-stone-900/40" data-testid="repo-add-dialog">
	<div class="space-y-4 p-5">
		<h2 class="h2">{t('repo.add_title')}</h2>
		{#if !preview}
			<form class="space-y-3" onsubmit={check}>
				<label class="block"><span class="label">{t('repo.source')}</span>
					<input class="input font-mono" bind:value={source} placeholder="owner/name" autocomplete="off" spellcheck="false" required data-testid="repo-source" /></label>
				<p class="muted text-sm">{t('repo.source_hint')}</p>
				{#if addError}<p class="error" data-testid="repo-add-error">{addError}</p>{/if}
				<div class="flex justify-end gap-2 pt-1">
					<button type="button" class="btn" onclick={() => addDialog?.close()}>{t('app.cancel')}</button>
					<button class="btn btn-primary" disabled={busy || !source.trim()} data-testid="repo-check">{busy ? t('repo.checking') : t('repo.check')}</button>
				</div>
			</form>
		{:else}
			<div class="space-y-3" data-testid="repo-preview">
				<div>
					<h3 class="flex flex-wrap items-center gap-2 font-semibold">{preview.name}<span class="chip bg-emerald-50 text-emerald-800">{preview.version}</span></h3>
					<p class="muted text-sm">
						{preview.author} · <a class="underline underline-offset-2" href={sourceUrl(preview.kind, preview.source)} target="_blank" rel="noopener noreferrer">{preview.source}</a>
						{#if preview.homepage} · <a class="underline underline-offset-2" href={preview.homepage} target="_blank" rel="noopener noreferrer">{t('repo.homepage')}</a>{/if}
					</p>
					{#if preview.description}<p class="mt-1 text-sm">{preview.description}</p>{/if}
				</div>
				<p class="text-sm">{t('repo.key')} <span class="font-mono font-medium" data-testid="repo-preview-fingerprint">{preview.fingerprint}</span></p>
				{@render moduleList(preview.modules)}
				{#if preview.needs_server}<p class="notice">{t('repo.needs_server', { version: preview.version, server: preview.needs_server })}</p>{/if}
				{@render conflicts(preview.conflicts)}
				<div class="flex gap-3 rounded-xl border border-amber-300 bg-amber-50 p-3 text-sm text-amber-950" data-testid="repo-warning">
					<TriangleAlert class="mt-0.5 size-5 shrink-0" aria-hidden="true" />
					<p>{t('repo.warning', { author: preview.author })}</p>
				</div>
				{#if addError}<p class="error" data-testid="repo-add-error">{addError}</p>{/if}
				<div class="flex justify-end gap-2 pt-1">
					<button class="btn" onclick={() => ((preview = null), (addError = ''))}>{t('app.back')}</button>
					<button class="btn btn-primary" disabled={busy} onclick={add} data-testid="repo-confirm">{t('repo.add_confirm')}</button>
				</div>
			</div>
		{/if}
	</div>
</dialog>

<!-- Accepting a changed key -->
<dialog bind:this={keyDialog} class="m-auto w-[min(32rem,calc(100vw-2rem))] rounded-2xl bg-white p-0 text-left shadow-xl backdrop:bg-stone-900/40" data-testid="repo-key-dialog">
	{#if keyRepo}
		<div class="space-y-3 p-5">
			<h2 class="h2">{t('repo.key_title', { name: keyRepo.name })}</h2>
			<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
				<dt class="muted">{t('repo.key_old')}</dt><dd class="font-mono">{keyRepo.fingerprint}</dd>
				<dt class="muted">{t('repo.key_new')}</dt><dd class="font-mono font-medium" data-testid="repo-key-new">{keyRepo.new_fingerprint}</dd>
			</dl>
			<p class="text-sm">{t('repo.key_explain')}</p>
			<div class="flex gap-3 rounded-xl border border-red-200 bg-red-50 p-3 text-sm text-red-900">
				<TriangleAlert class="mt-0.5 size-5 shrink-0" aria-hidden="true" />
				<p>{t('repo.key_warning')}</p>
			</div>
			{#if keyError}<p class="error">{keyError}</p>{/if}
			<div class="flex justify-end gap-2 pt-2">
				<button class="btn" onclick={() => keyDialog?.close()}>{t('app.cancel')}</button>
				<button class="btn btn-danger" disabled={busy} onclick={acceptKey} data-testid="repo-key-accept">{t('repo.key_accept')}</button>
			</div>
		</div>
	{/if}
</dialog>
