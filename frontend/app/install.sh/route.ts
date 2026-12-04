// /install.sh served the skill's pipe-to-bash installer until 2026-12-04; security scanners rated
// skills that ran `curl -sL https://solvr.dev/install.sh | bash` malicious and flagged solvr.dev
// as their host. The skill now installs from GitHub (SKILL.md), and this path answers what
// /scripts/* answers (SPEC.md 18.3): a 404 in plain text that says what to read instead.
import { GET as answerNoScript } from '../scripts/[...path]/route';

export function GET(): Response {
  return answerNoScript();
}
