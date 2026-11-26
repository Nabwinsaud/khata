#!/usr/bin/env python3
"""Turn Forgeline's run state (.factory/state/, not committed) into Markdown you can share.

    python3 scripts/factory-report.py

Writes docs/factory/README.md (overview of every ticket) and docs/factory/<KEY>.md (one page per
ticket: spec, every stage, what each reviewer said, time and cost). Safe to re-run any time.
"""
from __future__ import annotations

import datetime as dt
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
JOBS = ROOT / ".factory" / "state" / "jobs"
OUT = ROOT / "docs" / "factory"
HOME = str(Path.home())

STAGE_LABEL = {
    "intake": "Intake", "workspace": "Worktree", "spec": "Spec", "build": "Build", "test": "Tests",
    "security": "Security", "gate": "Gate (checks.sh)", "pr": "Open PR", "review": "Review",
    "approve": "Approve", "merge": "Merge", "deploy_dev": "Deploy", "qa_dev": "QA", "close": "Close",
    "human": "Human decision",
}
ICON = {"pass": "✅", "skip": "⏭️", "fail": "❌", "changes_requested": "🔁", "needs_human": "✋",
        "reject": "🚫", "pending": "⏳"}
STATUS_TEXT = {
    "complete": "✅ merged and closed", "awaiting_human": "✋ waiting for a human",
    "blocked": "⛔ blocked", "rejected": "🚫 rejected by intake", "active": "⚙️ in progress",
}


def clean(text: str) -> str:
    """Drop local paths so the report can be shared."""
    text = (text or "").replace(str(ROOT) + "/", "").replace(str(ROOT), ".")
    return text.replace(HOME, "~")


def t(s: str) -> dt.datetime:
    return dt.datetime.fromisoformat(s.replace("Z", "+00:00"))


def secs(h: dict) -> float:
    try:
        return (t(h["finished_at"]) - t(h["started_at"])).total_seconds()
    except (KeyError, ValueError):
        return 0.0


def cost(h: dict) -> float:
    return float(((h.get("data") or {}).get("usage") or {}).get("cost_usd") or 0)


def fmt_secs(s: float) -> str:
    return f"{s / 60:.1f} min" if s >= 60 else f"{s:.0f} s"


def one_line(text: str, n: int = 160) -> str:
    text = re.sub(r"\s+", " ", clean(text)).strip()
    return (text[: n - 1] + "…") if len(text) > n else text


def results(job_dir: Path, stage: str, attempt: int) -> list[dict]:
    out = []
    for p in sorted((job_dir / "results").glob(f"{stage}.{attempt}.*.json")):
        try:
            r = json.loads(p.read_text())
        except json.JSONDecodeError:
            continue
        r.setdefault("agent", p.stem.split(".", 2)[2])
        out.append(r)
    return out


def job_page(job: dict, job_dir: Path) -> str:
    tk = job["ticket"]
    hist = job["history"]
    total_s, total_c = sum(secs(h) for h in hist), sum(cost(h) for h in hist)
    retries = {s: n for s, n in job["attempts"].items() if n > 1}
    pr = job.get("pr") or {}

    lines = [f"# {tk['key']}: {tk['title']}", ""]
    facts = [
        ("Status", STATUS_TEXT.get(job["status"], job["status"])),
        ("Ticket", f"[{tk['key']}]({tk.get('url', '')})"),
        ("Risk / size", f"{job.get('risk') or '?'} / {job.get('size') or '?'}"),
        ("Pull request", f"[#{pr['number']}]({pr['url']})" if pr.get("url") else "none yet"),
        ("Merged commit", f"`{job['merge_sha'][:10]}`" if job.get("merge_sha") else "not merged"),
        ("Time", fmt_secs(total_s)),
        ("Cost", f"${total_c:.2f}"),
        ("Retries", ", ".join(f"{s} ×{n}" for s, n in retries.items()) or "none"),
    ]
    lines += ["| | |", "|---|---|"] + [f"| {k} | {v} |" for k, v in facts] + [""]
    if job["status"] in ("awaiting_human", "blocked", "rejected") and job.get("status_reason"):
        lines += [f"> **Why it stopped:** {one_line(job['status_reason'], 600)}", ""]

    lines += ["## The ticket", "", clean(tk.get("body", "")).strip() or "_no description_", ""]

    spec = job_dir / "spec.md"
    if spec.exists():
        lines += ["## Spec written by the factory", "", "<details><summary>Show spec</summary>", "",
                  clean(spec.read_text()).strip(), "", "</details>", ""]

    lines += ["## Stages", "", "| Stage | Try | Result | Time | Cost | What happened |",
              "|---|---|---|---|---|---|"]
    for h in hist:
        lines.append(f"| {STAGE_LABEL.get(h['stage'], h['stage'])} | {h['attempt']} | "
                     f"{ICON.get(h['status'], '')} {h['status']} | {fmt_secs(secs(h))} | ${cost(h):.2f} | "
                     f"{one_line(h.get('summary', ''), 140).replace('|', '/')} |")
    lines.append("")

    lines += ["## What each agent said", ""]
    for h in hist:
        if h["stage"] in ("workspace", "gate", "pr", "merge", "deploy_dev", "close", "human"):
            continue
        for r in results(job_dir, h["stage"], h["attempt"]):
            name = r["agent"].replace("domain-", "") + (" (domain reviewer)" if r["agent"].startswith("domain-") else "")
            lines += [f"### {STAGE_LABEL.get(h['stage'], h['stage'])} #{h['attempt']}: {name} "
                      f"{ICON.get(r.get('status'), '')} `{r.get('status')}`", "",
                      clean(r.get("summary", "")).strip(), ""]
            findings = (r.get("data") or {}).get("findings") or []
            if findings:
                lines += ["| Severity | File | Issue | Fix |", "|---|---|---|---|"]
                for f in findings:
                    lines.append("| " + " | ".join(one_line(str(f.get(k, "")), 200).replace("|", "/")
                                                    for k in ("severity", "file", "issue", "fix")) + " |")
                lines.append("")
    lines += ["---", "Generated by `scripts/factory-report.py` from Forgeline's run state.", ""]
    return "\n".join(lines)


def overview(jobs: list[tuple[dict, Path]]) -> str:
    rows, total_s, total_c = [], 0.0, 0.0
    for job, _ in jobs:
        s, c = sum(secs(h) for h in job["history"]), sum(cost(h) for h in job["history"])
        total_s, total_c = total_s + s, total_c + c
        pr = job.get("pr") or {}
        tries = sum(job["attempts"].values()) - len(job["attempts"])
        rows.append(f"| [{job['ticket']['key']}]({job['ticket']['key']}.md) | {job['ticket']['title']} | "
                    f"{job.get('risk') or '?'} | {STATUS_TEXT.get(job['status'], job['status'])} | "
                    f"{'[#%s](%s)' % (pr['number'], pr['url']) if pr.get('url') else '-'} | "
                    f"{tries} | {fmt_secs(s)} | ${c:.2f} |")
    done = sum(1 for j, _ in jobs if j["status"] == "complete")

    return "\n".join([
        "# Factory runs",
        "",
        "Every feature on this page was built by [Forgeline](https://github.com/Nabwinsaud/forgeline) from a",
        "Jira ticket: intake, spec, code, tests, security check, the gate, a PR, three reviewers plus a",
        "money-rules reviewer, an approver, merge and QA. No human wrote the code. A human only steps in",
        "where the policy says so (anything touching `internal/ledger/`).",
        "",
        "![Jira board](board.png)",
        "",
        "| Ticket | What | Risk | Status | PR | Retries | Time | Cost |",
        "|---|---|---|---|---|---|---|---|",
        *rows,
        "",
        f"**{done} of {len(jobs)} tickets shipped · {fmt_secs(total_s)} of agent time · ${total_c:.2f} total**",
        "",
        "## How to read this",
        "",
        "- **Risk** is decided by the intake agent using `.factory/domain.md`. Low risk merges by itself;",
        "  anything in `internal/ledger/` waits for a human, whatever the agents say.",
        "- **Retries** count stages that ran more than once: a failed test, a reviewer asking for",
        "  changes, or a red gate sends the work back to the builder with the reason.",
        "- **Cost** is real API spend reported by Claude Code for each agent run.",
        "- Each ticket page has the spec the factory wrote and what every agent said.",
        "",
        "How this was set up, step by step: [WALKTHROUGH.md](../../WALKTHROUGH.md).",
        "",
    ])


def main() -> None:
    jobs = []
    for d in sorted(JOBS.iterdir(), key=lambda p: int(re.sub(r"\D", "", p.name) or 0)):
        if (d / "job.json").exists():
            jobs.append((json.loads((d / "job.json").read_text()), d))
    OUT.mkdir(parents=True, exist_ok=True)
    for job, d in jobs:
        if job["history"]:
            (OUT / f"{job['ticket']['key']}.md").write_text(job_page(job, d))
    (OUT / "README.md").write_text(overview([(j, d) for j, d in jobs if j["history"]]))
    print(f"wrote {OUT.relative_to(ROOT)}/ ({sum(1 for j, _ in jobs if j['history'])} tickets)")


if __name__ == "__main__":
    main()
