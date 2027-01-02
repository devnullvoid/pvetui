#!/usr/bin/env python3
"""Minimal pvetui external plugin implemented with only the Python standard library."""

import json
import sys


def read_message(stream):
    line = stream.readline()
    if not line:
        raise EOFError("host closed plugin stream")
    return json.loads(line)


def send_message(stream, message):
    stream.write(json.dumps(message, separators=(",", ":")) + "\n")
    stream.flush()


def host_request(input_stream, output_stream, request_id, operation, **fields):
    message = {"type": "host_request", "id": request_id, "operation": operation}
    message.update(fields)
    send_message(output_stream, message)
    reply = read_message(input_stream)
    if reply.get("type") != "host_response" or reply.get("id") != request_id:
        raise RuntimeError(f"unexpected host response for {request_id}")
    if reply.get("error"):
        raise RuntimeError(reply["error"])
    return reply.get("result")


def run(input_stream=sys.stdin, output_stream=sys.stdout):
    request = read_message(input_stream)
    if request.get("protocol_version") != 1 or request.get("action") != "greet":
        raise RuntimeError("unsupported python-greetings request")
    input_data = request.get("input") or {}
    name = (input_data.get("values") or {}).get("name", "")
    if not name:
        name = host_request(input_stream, output_stream, "name", "ui.prompt", field="name")

    send_message(output_stream, {"type": "progress", "message": f"Greeting {name}"})
    count = len(input_data.get("guests") or [])
    cached = host_request(input_stream, output_stream, "cache-get", "cache.get", key="last-greeting")
    previous = cached.get("value") if cached.get("found") else None
    host_request(input_stream, output_stream, "cache-set", "cache.set",
                 key="last-greeting", value=name, ttl_ms=0)
    host_request(input_stream, output_stream, "log", "log.write",
                 level="debug", message=f"python-greetings ran for {name}")

    table = {
        "title": f"Python Greetings • {input_data.get('node', 'node')}",
        "columns": ["Name", "Guests", "Previous"],
        "rows": [[name, str(count), str(previous or "")]],
    }
    send_message(output_stream, {"type": "result", "result": table})


if __name__ == "__main__":
    try:
        run()
    except Exception as exc:  # noqa: BLE001 - report protocol failures to the host.
        send_message(sys.stdout, {"type": "error", "message": str(exc)})
        sys.exit(1)
