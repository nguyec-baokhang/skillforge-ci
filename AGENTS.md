# AGENTS.md

Guidance for AI agents working in this repository.

## Layout

- `skills/<skill>/SKILL.md` — skill entry point; `references/` and `agents/` hold supporting docs.
- `skills/<skill>/evals/evals.json` — eval prompts and expectations (skill-creator schema).
- `skills/<skill>/evals/files/` — fixture files referenced by the `files` array in `evals.json`. Commit them alongside `evals.json`.
- `skills/<skill>-workspace/` — generated eval runs, benchmarks, and viewers. Gitignored; never commit.

## Running evals after changing a skill

Run the evals only when you are running on a **low-cost/lightweight eval runner model** (such as `gpt-6-luna` or `gemini-3.5-flash-lite`). Evals spawn many subagents per run, and a lightweight runner keeps credit cost low.

- **Running on a lightweight eval runner model:** after editing any file under `skills/<skill>/`, run that skill's evals with the skill-creator workflow (`~/.agents/skills/skill-creator/SKILL.md`, "Running and evaluating test cases"). Run only the evals that "Choosing which evals to run" selects for the changed skill or skills.
  - Pin every spawned subagent, including runs, graders, and analyzers, to that same lightweight eval runner model.
  - Write results to `skills/<skill>-workspace/iteration-<N+1>/`.
  - Run with the skill only, and compare against the previous iteration's results instead of re-running the old skill version.
  - Grade, aggregate the benchmark, and generate the viewer with `--previous-workspace` pointing at the prior iteration.
- **Any other model:** do not run evals and do not spawn eval subagents. Tell the user that evals were skipped because you are not running on a designated lightweight eval runner model, and name the skills that need an eval run.

## Editing evals

- Keep prompts realistic. Do not spell out the conventions the skill teaches; otherwise the eval passes with or without the skill.
- Keep each expectation atomic, and cite the rule from `SKILL.md` or `references/` that it checks.
- Every path in an eval's `files` array is relative to the skill root and must exist under `evals/files/`.
- After any change to `evals.json`, validate that the JSON parses and that the fixture paths exist.

## Choosing which evals to run

- Run only the evals affected by the change. Each expectation cites the rule it checks, so search `evals.json` for the changed file or `SKILL.md` section name.
- If no expectation cites the changed text, such as the frontmatter or the opening instructions, do not run any evals; tell the user the change is not covered by an eval.
- Run with the skill only. Add a no-skill baseline only for a new eval, to confirm it measures something the skill adds. An eval that scores the same with and without the skill is a regression check; label it as one.
- Added or reworded an eval: run that eval. Changed only `expected_output` or fixed a typo: no run needed.

## Reading eval results

- Aim for every expectation to pass with the skill, but treat a failure as a question to answer, not a number to fix.
- Run each eval once. If an expectation fails with the skill, rerun that eval one more time. If it passes on the rerun, treat the first miss as noise: note it and move on.
- For an expectation that fails on both runs, decide which case it is and record the reason in the iteration notes:
  - Skill gap: the skill doesn't teach the rule, or contradicts it. Fix `SKILL.md` or `references/`.
  - Eval defect: the prompt doesn't ask for it, the expectation checks wording instead of outcome, or it demands more than the skill teaches. Fix the eval.
- Never loosen an expectation only to make it pass.
