#!/usr/bin/env python3
"""MathArena Apex grader for agore-eval.grader/v1.

Reads one JSON request on stdin and writes one JSON score on stdout. It reuses
MathArena's own answer extraction and sympy equivalence check; it does not run
MathArena's evaluation orchestration.
"""

import json
import sys
import warnings
from pathlib import Path

warnings.filterwarnings("ignore", category=SyntaxWarning)

sys.path.insert(0, str(Path(__file__).resolve().parent / "vendor"))

from matharena.parser import check_answers, extract_answer, parse_answer


def main() -> int:
    try:
        request = json.load(sys.stdin)
    except Exception as exc:  # noqa: BLE001
        print(f"invalid grader request: {exc}", file=sys.stderr)
        return 1

    final = request.get("final", "")
    expected = request.get("case", {}).get("expected", {}) or {}
    gold = expected.get("answer", "")
    if not gold:
        json.dump(
            {
                "value": 0,
                "label": "fail",
                "status": "error",
                "rationale": "case.expected.answer is missing",
            },
            sys.stdout,
        )
        return 0

    try:
        model_answer, _ = extract_answer(final, strict_parsing=False, parse=True)
        gold_answer, _ = parse_answer(gold)
        correct = bool(check_answers(model_answer, gold_answer))
    except Exception as exc:  # noqa: BLE001
        json.dump(
            {
                "value": 0,
                "label": "fail",
                "status": "scored",
                "rationale": f"parse error: {exc}",
            },
            sys.stdout,
        )
        return 0

    json.dump(
        {
            "value": int(correct),
            "label": "pass" if correct else "fail",
            "status": "scored",
            "dimension": "correctness",
            "rationale": f"model={model_answer!r} gold={gold_answer!r}",
        },
        sys.stdout,
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
