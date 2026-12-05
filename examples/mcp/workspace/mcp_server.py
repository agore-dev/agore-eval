#!/usr/bin/env python3
"""Minimal newline-delimited JSON-RPC MCP server for the zero-key example."""

import json
import sys

TOOLS = [
    {
        "name": "set_value",
        "description": "Store a string value in memory.",
        "inputSchema": {
            "type": "object",
            "properties": {"value": {"type": "string"}},
            "required": ["value"],
        },
    },
    {
        "name": "get_value",
        "description": "Read the stored string value.",
        "inputSchema": {"type": "object", "properties": {}},
    },
]

memory = {}


def reply(msg_id, result=None, error=None):
    body = {"jsonrpc": "2.0", "id": msg_id}
    if error is not None:
        body["error"] = error
    else:
        body["result"] = result
    sys.stdout.write(json.dumps(body, ensure_ascii=False) + "\n")
    sys.stdout.flush()


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            msg = json.loads(line)
        except json.JSONDecodeError:
            continue
        msg_id = msg.get("id")
        if msg_id is None:
            continue
        method = msg.get("method", "")
        if method == "initialize":
            reply(
                msg_id,
                {
                    "protocolVersion": "2024-11-05",
                    "capabilities": {"tools": {}},
                    "serverInfo": {"name": "memory", "version": "1.0.0"},
                },
            )
        elif method == "ping":
            reply(msg_id, {})
        elif method == "tools/list":
            reply(msg_id, {"tools": TOOLS})
        elif method == "tools/call":
            params = msg.get("params") or {}
            name = params.get("name")
            args = params.get("arguments") or {}
            if name == "set_value":
                memory["value"] = str(args.get("value", ""))
                text = "stored " + memory["value"]
            elif name == "get_value":
                text = memory.get("value", "")
            else:
                reply(msg_id, error={"code": -32601, "message": "unknown tool"})
                continue
            reply(
                msg_id,
                {"content": [{"type": "text", "text": text}], "isError": False},
            )
        else:
            reply(msg_id, error={"code": -32601, "message": "unknown method"})


if __name__ == "__main__":
    main()
