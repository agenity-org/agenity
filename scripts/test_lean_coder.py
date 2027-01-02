#!/usr/bin/env python3
"""Unit tests for lean-coder.py's config parsing — the gotchas that each once
blocked it (ws→http MCP URL, where its model is, nested model strings, no model
at all). The parsing runs at module import; main() is __main__-guarded, so
importing is side-effect-free beyond the parse.

Run: python3 scripts/test_lean_coder.py
"""
import importlib.util
import os
import sys

LEANCODER = os.path.join(os.path.dirname(__file__), "lean-coder.py")
_ENV_KEYS = [
    "LLM_MODEL", "LLM_BASE_URL", "LLM_API_KEY", "CHEPHERD_MCP_URL",
    "CHEPHERD_AGENT_MCP_URL", "CHEPHERD_TOKEN", "CHEPHERD_AGENT_NAME",
    "HILL_API_KEY", "LAKE_API_KEY",
]


def load(env, argv=()):
    """Fresh import of lean-coder.py with exactly the given env and arguments (parsing only)."""
    for k in _ENV_KEYS:
        os.environ.pop(k, None)
    os.environ.update(env)
    spec = importlib.util.spec_from_file_location("leancoder_under_test", LEANCODER)
    m = importlib.util.module_from_spec(spec)
    saved, sys.argv = sys.argv, ["lean-coder.py", *argv]
    try:
        spec.loader.exec_module(m)
    finally:
        sys.argv = saved
    return m


AT_LAKE = ["--base-url", "https://models.lake.example/v1/", "--key-env", "LAKE_API_KEY", "--model", "large/deep"]


def refused(name, call, want):
    try:
        got = call()
    except RuntimeError as e:
        got = str(e)
    check(name, want in got, True)


def check(name, got, want):
    if got != want:
        raise AssertionError("FAIL %s: got %r, want %r" % (name, got, want))
    print("  ok:", name)


def main():
    # Gotcha 1 — daemon injects ws://…/mcp/ws; HTTP client must convert to http://…/mcp
    m = load({"CHEPHERD_MCP_URL": "ws://127.0.0.1:9090/mcp/ws"})
    check("ws->http + /mcp/ws->/mcp", m.MCP_URL, "http://127.0.0.1:9090/mcp")

    # wss -> https
    m = load({"CHEPHERD_MCP_URL": "wss://host:9090/mcp/ws"})
    check("wss->https", m.MCP_URL, "https://host:9090/mcp")

    # CHEPHERD_AGENT_MCP_URL (already http) is preferred over the ws one
    m = load({"CHEPHERD_AGENT_MCP_URL": "http://x:9090/mcp",
              "CHEPHERD_MCP_URL": "ws://y/mcp/ws"})
    check("agent-mcp-url preferred", m.MCP_URL, "http://x:9090/mcp")

    # default MCP url when neither env is set
    m = load({})
    check("default mcp url", m.MCP_URL, "http://127.0.0.1:9090/mcp")

    # Agenity says where the model is and which variable has the key. A name with a "/" stays whole.
    m = load({"LAKE_API_KEY": "marker-lake", "HILL_API_KEY": "marker-hill"}, AT_LAKE)
    check("address", m.LLM_BASE, "https://models.lake.example/v1")
    check("nested model preserved", m.LLM_MODEL, "large/deep")
    check("the key of that variable and no other", m.LLM_KEY, "marker-lake")
    m = load({"HILL_API_KEY": "marker-hill"}, AT_LAKE)
    check("no key of another source", m.LLM_KEY, "")

    # The same from variables, for who starts it by hand.
    m = load({"LLM_BASE_URL": "https://models.lake.example/v1", "LLM_MODEL": "small", "LLM_API_KEY": "marker"})
    check("from variables", (m.LLM_BASE, m.LLM_MODEL, m.LLM_KEY), ("https://models.lake.example/v1", "small", "marker"))

    # Without a model it calls nobody, and says what is missing.
    m = load({})
    m._post = lambda *a, **k: check("nobody is called", True, False)
    refused("no model is said", lambda: m.ask_llm("x"), "no model was given")

    # KNOCK_RE — parse the daemon's knock marker into (taskID, from)
    m = load({})
    mt = m.KNOCK_RE.search(
        "[agenity-knock taskID=019ed169-1092-7170-9efc-ee681e7e9177 from=operator]")
    check("knock taskID", mt.group(1), "019ed169-1092-7170-9efc-ee681e7e9177")
    check("knock from", mt.group(2), "operator")
    check("old marker is still read",
          bool(m.KNOCK_RE.search("[chepherd-knock taskID=019ed169-1092 from=operator]")), True)

    # task_text — extract the sender's text from an A2A get_task envelope
    check("task_text from A2A envelope",
          m.task_text({"input": {"message": {"parts": [{"text": "what is 7x8?"}]}}}),
          "what is 7x8?")

    # ask_llm — <think> stripping, reasoning-field fallback, and bounded
    # HISTORY (the amnesia fix). Mock _post so no network is touched.
    m = load({}, AT_LAKE)
    m._post = lambda url, payload, headers, timeout=60: {
        "choices": [{"message": {"content": "<think>scratchpad</think>56"}}]}
    check("ask_llm strips <think>", m.ask_llm("7*8?"), "56")
    check("ask_llm appends turn to HISTORY (amnesia fix)", len(m.HISTORY), 2)

    m = load({}, AT_LAKE)
    m._post = lambda *a, **k: {
        "choices": [{"message": {"reasoning": "answer is 7", "content": ""}}]}
    check("ask_llm reasoning-field fallback", m.ask_llm("x"), "answer is 7")

    # amnesia fix is BOUNDED — HISTORY caps at HISTORY_MAX (2 entries/turn)
    m = load({}, AT_LAKE)
    m._post = lambda *a, **k: {"choices": [{"message": {"content": "ok"}}]}
    for i in range(20):
        m.ask_llm("q%d" % i)
    check("ask_llm HISTORY bounded (<=HISTORY_MAX)", len(m.HISTORY) <= m.HISTORY_MAX, True)

    print("ALL PASS")


if __name__ == "__main__":
    main()
