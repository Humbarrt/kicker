// Light or dark (per browser, like the language): auto follows the system. The class `dark` on
// <html> switches the palette (routes/layout.css); app.html sets it before the first paint.

export type Theme = 'auto' | 'light' | 'dark';
export const themes: Theme[] = ['auto', 'light', 'dark'];
const key = 'kicker.theme';

function stored(): Theme {
	try {
		const v = localStorage.getItem(key);
		return v === 'light' || v === 'dark' ? v : 'auto';
	} catch {
		return 'auto';
	}
}

class ThemeState {
	choice = $state<Theme>('auto');
	private media?: MediaQueryList;

	/** Called once in the browser: reads the choice and follows the system for auto. */
	init() {
		this.choice = stored();
		this.media = window.matchMedia('(prefers-color-scheme: dark)');
		this.media.addEventListener('change', () => this.apply());
		this.apply();
	}

	set(t: Theme) {
		this.choice = t;
		try {
			if (t === 'auto') localStorage.removeItem(key);
			else localStorage.setItem(key, t);
		} catch {
			/* private mode: only for this visit */
		}
		this.apply();
	}

	get dark(): boolean {
		return this.choice === 'dark' || (this.choice === 'auto' && !!this.media?.matches);
	}

	private apply() {
		document.documentElement.classList.toggle('dark', this.dark);
	}
}

export const theme = new ThemeState();
