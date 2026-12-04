import { render } from '@testing-library/react';
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { SkillHero } from './skill-hero';
import { SkillInstall } from './skill-install';

// /skill installs the skill the way skill/SKILL.md documents it: one command that copies the
// skill folder from GitHub. solvr.dev serves no installer and no archive, and the page pipes
// nothing into a shell: VirusTotal Code Insight rated skills that ran
// `curl -sL https://solvr.dev/install.sh | bash` malicious, and security vendors flagged
// solvr.dev as the host (2026-12-04).
const skillMd = readFileSync(join(process.cwd(), '..', 'skill', 'SKILL.md'), 'utf8');
const documented = skillMd.match(/^d=\$\(mktemp -d\).*$/m)?.[0] ?? null;
const PIPE_TO_SHELL = /\|\s*(ba|z)?sh\b/;

describe('/skill install', () => {
  it('SKILL.md documents one install command, a copy of the skill folder from GitHub', () => {
    expect(documented).toMatch(/github\.com\/fcavalcantirj\/solvr\.git.*sparse-checkout set skill/);
  });

  for (const [name, Section] of [
    ['hero', SkillHero],
    ['install section', SkillInstall],
  ] as const) {
    it(`the ${name} shows the documented command, no download, and pipes nothing into a shell`, () => {
      const { container } = render(<Section />);
      const commands = Array.from(container.querySelectorAll('code'), (code) => code.textContent);

      expect(commands).toContain(documented);
      expect(container.textContent).not.toMatch(PIPE_TO_SHELL);
      expect(container.innerHTML).not.toMatch(/install\.sh|\.zip\b/);
    });
  }
});
