<script lang="ts">
	import { i18n, languages, t } from '#lib/i18n.svelte.ts';
	import { setLocalLanguage } from '#lib/session.svelte.ts';
</script>

<select class="input w-auto" aria-label={t('setup.language')} value={i18n.lang} onchange={(e) => setLocalLanguage(e.currentTarget.value)}>
	{#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
</select>
