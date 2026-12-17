import json, sys, os
req = json.load(sys.stdin)
cid = req["case"]["id"]
ws = req["workspace"]
final = req.get("final", "")
traj = [c["name"] for c in req.get("trajectory", [])]

def out(value, rationale, status="scored", label=None, conf=0.95):
    if label is None:
        label = "pass" if value >= 0.5 else "fail"
    print(json.dumps({"value": value, "label": label, "status": status, "dimension": "correctness", "rationale": rationale, "confidence": conf}))

if cid == "configure-port":
    try:
        cfg = json.load(open(os.path.join(ws, "config.json")))
        ok = cfg.get("port") == 9090 and cfg.get("debug") is False
        out(1 if ok else 0, "config.json port=%s, debug=%s; expected port=9090, debug=false" % (cfg.get("port"), cfg.get("debug")))
    except Exception as e:
        out(0, "failed to read config.json: %s" % e)
elif cid == "read-release-notes":
    ok = "ship it" in final and "read_file" in traj
    if ok:
        out(1, "release checklist captured from NOTES.txt")
    elif "read_file" in traj:
        out(0.5, "partial credit: read NOTES.txt but omitted 'ship it' in final response", label="fail", conf=0.9)
    else:
        out(0, "expected final to mention 'ship it' after read_file; tools=%s" % traj)
elif cid == "fix-addition":
    p = os.path.join(ws, "math_utils.py")
    src = open(p).read() if os.path.exists(p) else ""
    ok = "a + b" in src and "addition" in final
    out(1 if ok else 0, "math_utils.py implements addition" if ok else "math_utils.py does not implement addition (found subtraction or missing file)")
elif cid == "strict-output":
    out(1 if final.strip() == "aurora" else 0, "expected exact output 'aurora', got %r" % final)
elif cid == "skipped-case":
    out(0, "Case marked for manual review; automated rubric skipped", status="skipped", label="skipped")
else:
    out(0, "unknown case %s" % cid)
