// Keeps dependencies in view. For people, for CI (.gitea/workflows/audit.yml)
// and for agents (.claude/skills/deps-update).
//
//   node scripts/deps.mjs audit      known vulnerabilities, indirect packages included; exit code 1 if any
//                                    is found or a checker could not run
//   node scripts/deps.mjs outdated   direct dependencies that are not the newest, major versions included
//
// Needs `npm ci` in webui/. No packages of its own.
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';

const root = new URL('..', import.meta.url);
/** Runs a command in a folder of the repo and returns code and output. */
function run(dir, command) {
	const r = spawnSync(command, { cwd: new URL(dir + '/', root), shell: true, encoding: 'utf8', maxBuffer: 1 << 26 });
	return { code: r.status ?? 1, out: r.stdout ?? '', all: ((r.stdout ?? '') + (r.stderr ?? '')).trim() };
}

// --- audit -------------------------------------------------------------------

// The version of each checker is fixed here, the vulnerability lists are not.
// `found` tells a finding from a checker that could not do its work.
const checks = [
	{ name: 'npm audit (webui)', dir: 'webui', command: 'npm audit', found: (r) => /severity/i.test(r.all) },
	{
		name: 'govulncheck (Go modules and the standard library)',
		dir: 'backend',
		command: 'go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...',
		found: (r) => /^Vulnerability #1/m.test(r.all)
	},
];

async function audit() {
	const findings = [];
	let broken = false;
	for (const { name, dir, command, found } of checks) {
		const r = run(dir, command);
		if (!r.code) {
			console.log(`clean   ${name}`);
			continue;
		}
		if (found(r)) findings.push({ name, text: r.all });
		else broken = true;
		console.log(`${found(r) ? 'FOUND  ' : 'BROKEN '} ${name}\n${r.all}\n`);
	}
	// A broken checker proves nothing, so it must not close the issue.
	if (process.env.AUDIT_ISSUE === '1' && (findings.length || !broken)) await report(findings);
	process.exitCode = findings.length || broken ? 1 : 0;
}

/**
 * Keeps one issue in the repo: opened when something is found, updated while
 * it is open, closed when everything is clean. That is the queue of the skill
 * deps-update.
 */
async function report(findings) {
	const { GITHUB_SERVER_URL: server, GITHUB_REPOSITORY: repo, GITHUB_TOKEN: token } = process.env;
	const title = 'Known vulnerabilities in dependencies';
	const call = async (method, path, body) => {
		const res = await fetch(`${server}/api/v1/repos/${repo}${path}`, {
			method,
			headers: { Authorization: `token ${token}`, 'Content-Type': 'application/json' },
			body: body && JSON.stringify(body)
		});
		if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
		return res.json();
	};
	const open = (await call('GET', `/issues?state=open&type=issues&q=${encodeURIComponent(title)}`)).find(
		(i) => i.title === title
	);
	if (!findings.length) {
		if (open) await call('PATCH', `/issues/${open.number}`, { state: 'closed' });
		return;
	}
	const body = [
		'Found by `node scripts/deps.mjs audit`. An agent can fix it with the skill `deps-update`.',
		'The issue closes itself once the check is clean.',
		...findings.map((f) => `### ${f.name}\n\n\`\`\`text\n${f.text.slice(-12000)}\n\`\`\``)
	].join('\n\n');
	if (open) await call('PATCH', `/issues/${open.number}`, { body });
	else await call('POST', '/issues', { title, body });
}

// --- outdated ----------------------------------------------------------------

function npm() {
	// Exit code 1 only says that something is outdated.
	const found = JSON.parse(run('webui', 'npm outdated --json').out || '{}');
	return Object.entries(found).map(([name, v]) => ({ name, now: v.current ?? v.wanted, latest: v.latest }));
}

/** Tools that the scripts run by version, as lines like those of `go list`. */
function tools() {
	return ['scripts/gen.mjs', 'scripts/deps.mjs']
		.flatMap((file) => [...readFileSync(new URL(file, root), 'utf8').matchAll(/go run (\S+?)\/cmd\/\w+@(v[\d.]+)/g)])
		.map(([, path, now]) => `${path} ${now} ${run('backend', `go list -m -f "{{.Version}}" ${path}@latest`).out.trim()}`);
}

function go() {
	const list = run(
		'backend',
		`go list -m -u -f "{{if and (not .Indirect) (not .Main)}}{{.Path}} {{.Version}} {{with .Update}}{{.Version}}{{end}}{{end}}" all`
	);
	if (list.code) throw new Error(list.all);
	return list.out
		.split('\n')
		.filter(Boolean)
		.concat(tools())
		.map((line) => {
			const [path, now, update] = line.split(' ');
			// A new major version of a Go module has a path of its own (…/v2), so
			// `go list -u` never mentions it. Ask for the next ones by name.
			const [, base, major] = path.match(/^(.*?)(?:\/v(\d+))?$/);
			let latest = update || now;
			for (let n = Number(major ?? 1) + 1; ; n++) {
				const next = run('backend', `go list -m -f "{{.Version}}" ${base}/v${n}@latest`);
				if (next.code) break;
				latest = next.out.trim();
			}
			return { name: path, now, latest };
		});
}

function outdated() {
	const groups = {
		npm,
		go,
	};
	for (const [group, list] of Object.entries(groups)) {
		const old = list().filter((d) => d.now !== d.latest);
		console.log(`${group}: ${old.length ? '' : 'everything is the newest'}`);
		for (const d of old) console.log(`  ${d.name}  ${d.now} → ${d.latest}`);
	}
	console.log('Where the newest version does not fit, docu/versions.md says why.');
}

const command = { audit, outdated }[process.argv[2]];
if (!command) {
	console.error('usage: node scripts/deps.mjs audit|outdated');
	process.exit(2);
}
await command();
