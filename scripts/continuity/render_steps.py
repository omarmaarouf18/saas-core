#!/usr/bin/env python3
"""Render GitHub Actions `run:` steps into plain bash (CONTINUITY).

deploy-direct.sh deploys without GitHub, but it must do exactly what the
normal pipeline does. Instead of keeping a second copy of the deploy logic,
this script reads the workflow files and prints a bash script with their
`run:` blocks, so the two paths cannot drift apart.

    render_steps.py deploy <deploy.yml>
    render_steps.py sync <build-and-publish.yml> <full commit sha>

It understands only the constructs those files use today. Anything else (a
new action, a new `if:`, a new ${{ }} expression, a step-level env/shell) is
an error, never a silent skip: extend this file together with the workflow.
scripts/test_continuity.sh renders the real files on every CI run.
"""
import re
import shlex
import sys

try:
    import yaml
except ImportError:
    sys.exit("render_steps.py: PyYAML is missing (Fedora: sudo dnf install python3-pyyaml)")

EXPRESSION = re.compile(r"\$\{\{\s*(.*?)\s*\}\}")
KNOWN_STEP_KEYS = {"name", "id", "run", "if"}
CONDITIONS = {
    None: "ok",
    "always()": "always",
    "failure()": "failed",
    "failure() && (steps.deploy.outcome == 'failure' || steps.health-check.outcome == 'failure')": "failed-deploy",
}
# The checkout is replaced by the commit deploy-remote.sh makes.
CHECKOUT = "actions/checkout@v4"
# Images are shipped over SSH before the steps run; pulling would need GHCR.
PULL = "docker compose pull"


def fail(message):
    sys.exit(f"render_steps.py: {message}")


def steps_of(path, job):
    with open(path, encoding="utf-8") as handle:
        workflow = yaml.safe_load(handle)
    try:
        return workflow["jobs"][job]["steps"]
    except (KeyError, TypeError):
        fail(f"{path}: job '{job}' with steps not found")


def substitute(text, values, where):
    def replace(match):
        if match.group(1) not in values:
            fail(f"{where}: unsupported expression {match.group(0)}")
        return values[match.group(1)]

    return EXPRESSION.sub(replace, text)


def check_keys(step, where):
    unknown = set(step) - KNOWN_STEP_KEYS
    if unknown:
        fail(f"{where}: unsupported step keys {sorted(unknown)}")


def render_deploy(path):
    out, checkouts, pulls = [], 0, 0
    for step in steps_of(path, "deploy"):
        where = f"{path}: step '{step.get('name', '?')}'"
        if step.get("uses") == CHECKOUT:
            checkouts += 1
            continue
        check_keys(step, where)
        if step.get("if") not in CONDITIONS:
            fail(f"{where}: unsupported condition: {step['if']}")
        run = step["run"]
        commands = [
            line.strip()
            for line in run.splitlines()
            if line.strip() and not line.strip().startswith(("#", "echo "))
        ]
        if commands == [PULL]:
            pulls += 1
            continue
        if PULL in run:
            fail(f"{where}: '{PULL}' is mixed with other commands")
        # Inside a run block GitHub pastes the output's text; the runner below
        # exports the same text as a variable.
        run = substitute(
            run,
            {"steps.health-check.outputs.FAILED_SERVICES": "${HEALTH_CHECK_FAILED_SERVICES:-}"},
            where,
        )
        out.append(
            "run_step "
            + " ".join(
                shlex.quote(value)
                for value in (step["name"], step.get("id", ""), CONDITIONS[step.get("if")], run)
            )
        )
    if checkouts != 1 or pulls != 1:
        fail(f"{path}: expected one checkout and one pull step, found {checkouts} and {pulls}")
    print("\n".join(out))


def render_sync(path, sha):
    if not re.fullmatch(r"[0-9a-f]{40}", sha):
        fail("sync needs a full 40-character commit sha")
    wanted = [
        step
        for step in steps_of(path, "update-deployment-repo")
        if "docker-compose.prod.yml" in step.get("run", "")
    ]
    if len(wanted) != 1:
        fail(f"{path}: expected one step that syncs docker-compose.prod.yml, found {len(wanted)}")
    where = f"{path}: step '{wanted[0]['name']}'"
    check_keys(wanted[0], where)
    print(substitute(wanted[0]["run"], {"github.sha": sha}, where))


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "deploy":
        render_deploy(sys.argv[2])
    elif len(sys.argv) == 4 and sys.argv[1] == "sync":
        render_sync(sys.argv[2], sys.argv[3])
    else:
        sys.exit(__doc__)
