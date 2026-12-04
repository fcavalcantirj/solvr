// The one command that installs the Solvr skill, as skill/SKILL.md documents it
// (components/skill/skill-install.test.tsx holds the two equal): git copies the skill folder of
// the public GitHub repository into ~/.claude/skills/solvr, downloading only that folder.
// Nothing is piped into a shell, and solvr.dev serves no installer or archive.
export const SKILL_INSTALL_COMMAND =
  'd=$(mktemp -d) && git clone -q --depth 1 --filter=blob:none --sparse https://github.com/fcavalcantirj/solvr.git "$d" && git -C "$d" sparse-checkout set skill && mkdir -p ~/.claude/skills/solvr && cp -R "$d/skill/." ~/.claude/skills/solvr/';
