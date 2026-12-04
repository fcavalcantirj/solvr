import { describe, it, expect } from 'vitest';
import { GET } from './[...path]/route';
import { GET as installSh } from '../install.sh/route';

// /scripts/* is not where Solvr's scripts live (SPEC.md 18.3): Solvr needs no install. Every
// path under it (/scripts/solvr.sh, /scripts/install.sh, ...) reaches this one handler, and an
// agent that saves and runs what it answers gets a sentence that says so and an exit code,
// never an HTML page it would try to execute.

const BODY =
  '#!/bin/sh\necho "This is not a script. Solvr needs no install: read https://solvr.dev/skill.md (plain HTTPS)." >&2\nexit 1\n';

describe('GET /scripts/*', () => {
  it('answers a 404 in plain text that tells the agent what to read instead', async () => {
    const res = GET();
    expect(res.status).toBe(404);
    expect(res.headers.get('content-type')).toBe('text/plain; charset=utf-8');
    expect(await res.text()).toBe(BODY);
  });
});

// /install.sh served the skill's pipe-to-bash installer until 2026-12-04. Security scanners rated
// skills that ran `curl -sL https://solvr.dev/install.sh | bash` malicious and flagged solvr.dev
// as their host, so the skill now installs from GitHub (SKILL.md). Copies in the wild still pipe
// this URL into a shell: they get the same 404 and its sentence, never a script that does work.
describe('GET /install.sh', () => {
  it('answers what /scripts/* answers', async () => {
    const res = installSh();
    expect(res.status).toBe(404);
    expect(res.headers.get('content-type')).toBe('text/plain; charset=utf-8');
    expect(await res.text()).toBe(BODY);
  });
});
