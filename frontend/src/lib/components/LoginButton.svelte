<script lang="ts">
	import { onDestroy } from 'svelte';
	import { authURL } from '#lib/api';
	import type { User } from '#lib/types';

	let { user, canLogin, code, recheckLogin, onerror }: {
		user: User | null;
		canLogin: boolean;
		code?: string;
		recheckLogin: () => Promise<boolean>;
		onerror: (message: string) => void;
	} = $props();

	const logout = $derived(!!user && !user.guest);
	const label = $derived(logout ? 'Abmelden' : 'Anmelden');
	let pending = $state(false);
	let active = true;
	onDestroy(() => { active = false; });

	async function navigate() {
		if (pending || (!logout && !canLogin)) return;
		const account = logout;
		const id = user?.id;
		pending = true;
		try {
			const url = await authURL(account ? 'logout' : 'login', code);
			if (!active || id !== user?.id) return;
			// Check membership last. Logout only closes the page, never the seat.
			if (!account && (!canLogin || !(await recheckLogin()))) return;
			if (active && id === user?.id && (account || canLogin)) window.location.assign(url);
		} catch {
			if (active) onerror(`${label} fehlgeschlagen. Bitte erneut versuchen.`);
		} finally {
			pending = false;
		}
	}
</script>

{#if user}
	<span class="badge">{user.guest ? 'Gast' : `Angemeldet als ${user.name}`}</span>
{/if}
{#if logout || canLogin}
	<button
		class="plain"
		type="button"
		aria-label={label}
		title={label}
		onclick={navigate}
		disabled={pending}
	>
		<span class={{ logout }} aria-hidden="true"></span>
	</button>
{/if}

<style>
	.badge {
		min-width: 0;
		overflow-wrap: anywhere;
		white-space: normal;
	}

	button.plain {
		padding: .4rem;
	}

	button span {
		display: block;
		width: 24px;
		height: 24px;
		background-color: currentColor;
		mask: url('@material-design-icons/svg/filled/login.svg') center / contain no-repeat;
	}

	button span.logout {
		mask-image: url('@material-design-icons/svg/filled/logout.svg');
	}
</style>
