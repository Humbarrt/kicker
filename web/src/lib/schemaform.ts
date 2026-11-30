// Forms generated from a JSON schema's properties (spec 11): device panel settings and commands,
// wiring options. Values are kept as strings (booleans as booleans) while editing; collect()
// turns them back into an object – empty fields are left out, the server checks the rest.
import type { JSONSchema } from '#lib/api/client.ts';

export type FormValues = Record<string, string | boolean>;
export type FieldKind = 'enum' | 'boolean' | 'integer' | 'number' | 'string' | 'json';

export function kind(p: JSONSchema): FieldKind {
	if (p.enum) return 'enum';
	const types = ([] as string[]).concat(p.type ?? []).filter((x) => x !== 'null');
	if (types.length === 1 && ['boolean', 'integer', 'number', 'string'].includes(types[0])) return types[0] as FieldKind;
	return 'json';
}

export const show = (v: unknown) => (v === undefined || v === null ? '' : typeof v === 'string' ? v : JSON.stringify(v));

/** Form values from a stored object. */
export function initial(s: JSONSchema, from: Record<string, unknown> | undefined): FormValues {
	const out: FormValues = {};
	for (const [name, p] of Object.entries(s.properties ?? {})) {
		const v = from?.[name];
		out[name] = kind(p) === 'boolean' ? v === true : kind(p) === 'enum' && v !== undefined ? JSON.stringify(v) : show(v);
	}
	return out;
}

/** The object to send. */
export function collect(s: JSONSchema, values: FormValues): Record<string, unknown> {
	const out: Record<string, unknown> = {};
	for (const [name, p] of Object.entries(s.properties ?? {})) {
		const v = values[name];
		if (typeof v === 'boolean') {
			out[name] = v;
			continue;
		}
		if (v === '' || v === undefined) continue;
		switch (kind(p)) {
			case 'integer':
			case 'number':
				out[name] = Number(v);
				break;
			case 'enum':
				out[name] = JSON.parse(v);
				break;
			case 'json':
				try {
					out[name] = JSON.parse(v);
				} catch {
					out[name] = v; // the server says what is wrong
				}
				break;
			default:
				out[name] = v;
		}
	}
	return out;
}
