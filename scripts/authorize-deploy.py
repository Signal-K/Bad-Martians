"""Fail-closed decision for release workflow; accepts only environment inputs."""
import json
import os
import re
import sys


def authorize(env):
    event = env.get("EVENT_NAME")
    sha = env.get("SOURCE_SHA", "")
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        raise ValueError("Source must be a full 40-character commit SHA")
    if env.get("REF_TYPE") != "branch":
        raise ValueError("Only branch refs may be built or released")
    if event == "push":
        if env.get("PUSH_DELETED") != "false" or env.get("PUSH_AFTER") != sha:
            raise ValueError("Ref deletion or non-exact push refused")
        return "none"
    if event != "workflow_dispatch" or env.get("INPUT_SHA") != sha:
        raise ValueError("Manual release requires the selected ref's exact SHA")
    target = env.get("INPUT_TARGET")
    if target == "preview":
        return target
    if target != "production":
        raise ValueError("Unknown release target")
    if not env.get("DEFAULT_BRANCH") or env.get("REF_NAME") != env["DEFAULT_BRANCH"]:
        raise ValueError("Production is restricted to the default branch")
    if env.get("AUTHORIZED_SHA") != sha:
        raise ValueError("Production SHA has not been separately authorized")
    if not env.get("EXPECTED_LIVE_BUILD", "").strip():
        raise ValueError("Current live build identity must be explicitly supplied")
    return target


if __name__ == "__main__":
    try:
        target = authorize(os.environ)
        if len(sys.argv) == 2:
            with open(sys.argv[1], "a", encoding="utf8") as out:
                out.write(f"target={target}\n")
        print(json.dumps({"target": target, "sha": os.environ["SOURCE_SHA"]}))
    except ValueError as exc:
        sys.exit(str(exc))
