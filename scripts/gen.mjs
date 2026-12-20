// Writes all generated code: `npm run gen` in webui/ (npm puts buf on the
// path). Check in what changes; CI compares.
import { spawnSync } from 'node:child_process';

const root = new URL('..', import.meta.url);

function run(command) {
	console.log(`> ${command}`);
	const r = spawnSync(command, { cwd: root, shell: true, stdio: 'inherit' });
	if (r.status !== 0) process.exit(r.status ?? 1);
}

// The contract: proto/ into TypeScript and the backend's language.
run('buf lint');
run('buf generate');
