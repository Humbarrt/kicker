import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

// A module repository for the tests (spec 11 §2): made with the real `kicker release` commands
// and served over http on 127.0.0.1 (allowed: local network).
// absolute: the commands run in the repository's temporary folder, so a relative KICKER_BIN
// (make e2e passes ../bin/kicker) would point nowhere
const bin = resolve(process.env.KICKER_BIN ?? '../bin/kicker');

export type ModuleDef = {
	dir: string; // folder name
	mf: string;
	name: string;
	description?: string;
	capabilities?: Record<string, unknown>; // key → schema
};

export class TestRepo {
	dir = mkdtempSync(join(tmpdir(), 'kicker-repo-'));
	source = '';
	private server?: Server;
	private name: string;
	private modules: ModuleDef[];

	constructor(name: string, modules: ModuleDef[]) {
		this.name = name;
		this.modules = modules;
		for (const d of ['keys', 'repo/latest']) mkdirSync(join(this.dir, d), { recursive: true });
	}

	async start() {
		this.server = createServer((req, res) => {
			try {
				res.end(readFileSync(join(this.dir, 'repo', decodeURIComponent(new URL(req.url!, 'http://x').pathname))));
			} catch {
				res.statusCode = 404;
				res.end();
			}
		});
		await new Promise<void>((r) => this.server!.listen(0, '127.0.0.1', r));
		const addr = this.server.address();
		this.source = `http://127.0.0.1:${typeof addr === 'object' && addr ? addr.port : 0}`;
	}

	stop() {
		this.server?.close();
	}

	private kicker(...args: string[]) {
		execFileSync(bin, args, { cwd: this.dir, stdio: 'pipe' });
	}

	/** Publishes a release signed with the key keyName (made on first use). */
	publish(version: string, keyName: string) {
		this.kicker('release', 'keygen', '--test', '--out', 'keys', '--name', keyName);
		const key = readFileSync(join(this.dir, 'keys', keyName + '.pub'), 'utf8').split('\n')[1].trim();
		writeFileSync(join(this.dir, 'repo', 'kicker-repository.json'),
			JSON.stringify({ format: 1, name: this.name, author: 'Acme Ltd', description: 'Modules for tables', public_key: key }));
		for (const m of this.modules) {
			const dir = join(this.dir, 'mods', m.dir);
			mkdirSync(join(dir, 'capabilities'), { recursive: true });
			mkdirSync(join(dir, '.pio', 'build', 'zero'), { recursive: true });
			writeFileSync(join(dir, '.pio', 'build', 'zero', 'firmware.uf2'), 'uf2');
			const caps = Object.keys(m.capabilities ?? {});
			for (const key of caps) writeFileSync(join(dir, 'capabilities', key.replace('/', '~') + '.schema.json'), JSON.stringify(m.capabilities![key]));
			writeFileSync(join(dir, 'platformio.ini'),
				`[kicker]\nmanifest = ${m.mf}\nversion = ${version}\nname = ${m.name}\n` +
					(m.description ? `description = ${m.description}\n` : '') +
					(caps.length ? `capabilities = ${caps.join(', ')}\n` : '') +
					`[env:zero]\nboard = waveshare_rp2040_zero\n`);
		}
		this.kicker('release', 'manifest', '--version', version, '--url', this.source + '/latest', '--out', 'repo/latest', '--firmware', 'mods');
		this.kicker('release', 'sign', '--key', join('keys', keyName + '.key'), '--dir', 'repo/latest');
	}
}
