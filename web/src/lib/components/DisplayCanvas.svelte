<script lang="ts">
	// One side display drawn by the display core (spec 12 §2): redrawn every frame while it's on
	// the page, at its own pixel size, scaled up with sharp pixels.
	import { now, type Screen } from '#lib/display/core.ts';

	let {
		screen,
		time = now,
		zoom = 3,
		label = '',
		testid = 'display-canvas',
		onframe
	}: {
		screen: Screen;
		time?: () => number;
		zoom?: number;
		label?: string;
		testid?: string;
		onframe?: (ms: number) => void; // how long drawing the frame took
	} = $props();

	let canvas = $state<HTMLCanvasElement>();

	$effect(() => {
		const c = canvas;
		const s = screen;
		if (!c) return;
		const ctx = c.getContext('2d');
		if (!ctx) return;
		const img = ctx.createImageData(s.w, s.h);
		let frame = 0;
		const draw = () => {
			const t0 = performance.now();
			s.render(img, time());
			onframe?.(performance.now() - t0);
			ctx.putImageData(img, 0, 0);
			frame = requestAnimationFrame(draw);
		};
		draw();
		return () => cancelAnimationFrame(frame);
	});
</script>

<!-- a dark bezel, so a lit edge (an alert bar) doesn't melt into a light page -->
<div class="inline-block max-w-full rounded-md bg-zinc-800 p-1.5 leading-none">
	<canvas
		bind:this={canvas}
		width={screen.w}
		height={screen.h}
		class="max-w-full bg-black [image-rendering:pixelated]"
		style:width="{screen.w * zoom}px"
		aria-label={label}
		data-testid={testid}
	></canvas>
</div>
