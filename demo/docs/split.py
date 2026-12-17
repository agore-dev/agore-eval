#!/usr/bin/env python3
"""Split a workflow VHS tape into one tape per command, optionally rendering each.

The master tape records a full workflow end to end. `# @segment <name>`
marker comments delimit the per-command parts; everything before the first
marker is the preamble: recording settings plus exactly one Hide/Show block
of workspace setup. For segment N the emitted tape hides the setup followed
by segments 1..N-1 (re-run off-camera), so every clip starts at a clean
prompt with the workspace in the correct state.

Segments may override recording geometry with `# @height <px>` / `# @width <px>`
directive lines inside the segment body, so each clip's window fits its actual
content instead of inheriting the master's (typically taller) frame.

Usage (from the repository root, so `$PWD/bin` resolves in the tapes):

    python3 demo/docs/split.py demo/docs/workflow.tape \
        --out docs/public/docs/terminal/workflow --render
"""

import argparse
import re
import shutil
import subprocess
import sys
from pathlib import Path

SEGMENT_RE = re.compile(r"^#\s*@segment\s+([a-z0-9-]+)\s*$")
GEOMETRY_RE = re.compile(r"^#\s*@(height|width)\s+(\d+)\s*$")


def parse_tape(lines):
    """Split master tape lines into (settings, setup, segments)."""
    markers = [
        (i, m.group(1)) for i, line in enumerate(lines) if (m := SEGMENT_RE.match(line))
    ]
    if not markers:
        sys.exit("split.py: no `# @segment <name>` markers found")
    header = lines[: markers[0][0]]

    def find(keyword):
        hits = [i for i, line in enumerate(header) if line.strip() == keyword]
        if len(hits) != 1:
            sys.exit(f"split.py: preamble must contain exactly one `{keyword}` line")
        return hits[0]

    hide_at, show_at = find("Hide"), find("Show")
    if hide_at > show_at:
        sys.exit("split.py: `Hide` must precede `Show` in the preamble")

    settings = [
        line
        for line in header[:hide_at] + header[show_at + 1 :]
        if not line.startswith("Output ")
    ]
    setup = header[hide_at + 1 : show_at]

    segments = []
    for pos, (start, name) in enumerate(markers):
        end = markers[pos + 1][0] if pos + 1 < len(markers) else len(lines)
        body = []
        geometry = {}
        for line in lines[start + 1 : end]:
            if m := GEOMETRY_RE.match(line):
                geometry[m.group(1)] = int(m.group(2))
                continue
            body.append(line)
        if not any(line.strip() and not line.startswith("#") for line in body):
            sys.exit(f"split.py: segment `{name}` has no commands")
        segments.append((name, body, geometry))
    return settings, setup, segments


def emit(out_prefix, gen_dir, settings, setup, segments, mp4=False):
    gen_dir.mkdir(parents=True, exist_ok=True)
    written = []
    for i, (name, body, geometry) in enumerate(segments):
        prior = [line for _, prior_body, _ in segments[:i] for line in prior_body]
        # vhs honours only the first `Set <key>` line, so a segment override
        # replaces the preamble value instead of appending a duplicate.
        segment_settings = []
        for line in settings:
            m = re.match(r"^Set (Height|Width) \d+$", line)
            if m and geometry.get(m.group(1).lower()) is not None:
                line = f"Set {m.group(1)} {geometry[m.group(1).lower()]}"
            segment_settings.append(line)
        outputs = [f'Output "{out_prefix}-{name}.gif"'] + (
            [f'Output "{out_prefix}-{name}.mp4"'] if mp4 else []
        )
        tape = [
            *segment_settings,
            *outputs,
            "",
            "Hide",
            *setup,
            *prior,
            'Type "clear"',
            "Enter",
            "Show",
            "",
            *body,
        ]
        path = gen_dir / f"{Path(out_prefix).name}-{name}.tape"
        path.write_text("\n".join(tape).strip() + "\n", encoding="utf-8")
        written.append(path)
    return written


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("tape", type=Path, help="master workflow tape")
    ap.add_argument(
        "--out",
        required=True,
        help="output prefix for rendered files, e.g. docs/public/demos/workflow",
    )
    ap.add_argument(
        "--gen-dir",
        type=Path,
        default=None,
        help="where to write generated tapes (default: <tape dir>/.generated)",
    )
    ap.add_argument("--render", action="store_true", help="run vhs on each segment")
    ap.add_argument(
        "--mp4",
        action="store_true",
        help="also emit MP4 twins (only for demos embedded as landing-page <video>)",
    )
    args = ap.parse_args()

    lines = args.tape.read_text(encoding="utf-8").splitlines()
    settings, setup, segments = parse_tape(lines)
    gen_dir = args.gen_dir or args.tape.parent / ".generated"
    written = emit(args.out, gen_dir, settings, setup, segments, mp4=args.mp4)
    names = ", ".join(name for name, _, _ in segments)
    print(f"split.py: {args.tape} -> {len(written)} segment tapes ({names}) in {gen_dir}")

    if args.render:
        if shutil.which("vhs") is None:
            sys.exit("split.py: vhs not found on PATH")
        for tape in written:
            print(f"split.py: rendering {tape.name}")
            subprocess.run(["vhs", str(tape)], check=True)


if __name__ == "__main__":
    main()
