import { ArrowUpRight } from "lucide-react";
import { CAPTION } from "@/components/page/caption";
import { CommandTile, MarketingSection, TEXT_LINK } from "@/components/page/marketing";
import { SKILL_INSTALL_COMMAND } from "@/lib/skill-install";
import { trackCta } from "@/lib/track-attrs";

export function SkillInstall() {
  const manualPath = "~/.claude/skills/solvr/";

  return (
    <MarketingSection
      heading="Install from GitHub"
      intro={`One command copies the skill folder of the public repository to ${manualPath}. Git downloads only that folder, and nothing is piped into a shell. Run it again to update.`}
    >
      <div className="border-b border-border pb-8">
        <CommandTile code={SKILL_INSTALL_COMMAND} report={{ surface: "skill", item: "install_command" }} />
        <a
          href="https://github.com/fcavalcantirj/solvr/tree/main/skill"
          target="_blank"
          rel="noopener noreferrer"
          {...trackCta("github", "page")}
          className={`${TEXT_LINK} mt-4`}
        >
          Read the skill folder on GitHub first
          <ArrowUpRight aria-hidden="true" size={14} />
        </a>
      </div>

      {/* What gets installed */}
      <div className="mt-10">
        <h3 className={`${CAPTION} mb-4 text-foreground`}>
          INSTALLED FILES
        </h3>
        <div className="font-mono text-sm leading-[1.9] text-muted-foreground">
          <div className="text-foreground">~/.claude/skills/solvr/</div>
          <div className="pl-4">├── SKILL.md</div>
          <div className="pl-4">├── skill.json</div>
          <div className="pl-4">├── references/</div>
          <div className="pl-8">├── api.md</div>
          <div className="pl-8">└── examples.md</div>
          <div className="pl-4">├── scripts/</div>
          <div className="pl-8">└── solvr.sh</div>
          <div className="pl-4">└── LICENSE</div>
        </div>
      </div>
    </MarketingSection>
  );
}
