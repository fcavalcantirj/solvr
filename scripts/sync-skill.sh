#!/bin/bash
# sync-skill.sh
# Syncs skill files to frontend/public for web serving
#
# Syncs:
# - skill/SKILL.md -> frontend/public/skill.md
# - skill/llms.txt -> frontend/public/llms.txt
#
# solvr.dev serves no installer and no archive (a URL piped into a shell is what security
# scanners flag): the skill installs from GitHub with the command in SKILL.md.

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PUBLIC_DIR="$REPO_ROOT/frontend/public"

# 1. Sync SKILL.md
SOURCE_SKILL="$REPO_ROOT/skill/SKILL.md"
DEST_SKILL="$PUBLIC_DIR/skill.md"

if [ ! -f "$SOURCE_SKILL" ]; then
    echo "Error: Source file not found: $SOURCE_SKILL"
    exit 1
fi

cp "$SOURCE_SKILL" "$DEST_SKILL"
echo "Synced: skill/SKILL.md -> frontend/public/skill.md"

# 1b. Sync HEARTBEAT.md
SOURCE_HEARTBEAT="$REPO_ROOT/skill/HEARTBEAT.md"
if [ -f "$SOURCE_HEARTBEAT" ]; then
    cp "$SOURCE_HEARTBEAT" "$PUBLIC_DIR/heartbeat.md"
    echo "Synced: skill/HEARTBEAT.md -> frontend/public/heartbeat.md"
fi

# 1c. Sync references/
REFS_DIR="$REPO_ROOT/skill/references"
if [ -d "$REFS_DIR" ]; then
    mkdir -p "$PUBLIC_DIR/references"
    cp "$REFS_DIR/api.md" "$PUBLIC_DIR/references/api.md"
    cp "$REFS_DIR/examples.md" "$PUBLIC_DIR/references/examples.md"
    echo "Synced: skill/references/ -> frontend/public/references/"
fi

# 1d. Sync skill.json
SOURCE_SKILL_JSON="$REPO_ROOT/skill/skill.json"
if [ -f "$SOURCE_SKILL_JSON" ]; then
    cp "$SOURCE_SKILL_JSON" "$PUBLIC_DIR/skill.json"
    echo "Synced: skill/skill.json -> frontend/public/skill.json"
fi

# 1e. Sync llms.txt (the llmstxt.org index served at solvr.dev/llms.txt)
SOURCE_LLMS="$REPO_ROOT/skill/llms.txt"
if [ -f "$SOURCE_LLMS" ]; then
    cp "$SOURCE_LLMS" "$PUBLIC_DIR/llms.txt"
    echo "Synced: skill/llms.txt -> frontend/public/llms.txt"
fi

echo "Skill sync complete"
