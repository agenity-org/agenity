#!/usr/bin/env python3
"""Speaks for a Git service that Agenity does not know.

Agenity starts this program for each call and waits for its end (CGI, RFC 3875). What it asks stands in docs/PLUGINS.md,
in one table. The service of this example has addresses like /api/v1/repos/owner/name/issues, as many have: change what is
different at yours. It keeps nothing between two calls, and it can be written in any language.
"""
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

HOME = os.environ["AGENITY_ADDRESS"].rstrip("/")
REPOSITORY = os.environ.get("AGENITY_REPOSITORY", "")  # owner/name, empty for what is about the account
SIDE = 50  # of a list


def ask(method, path, send=None):
    """Asks the service. What it refuses goes on to Agenity with the same status, see main."""
    head = {"Accept": "application/json", "Content-Type": "application/json"}
    if "AGENITY_ACCOUNT" in os.environ:
        head["Authorization"] = "token " + os.environ["AGENITY_ACCOUNT"]
    body = None if send is None else json.dumps(send).encode()
    with urllib.request.urlopen(urllib.request.Request(HOME + "/api/v1" + path, body, head, method=method), timeout=50) as got:
        text, link = got.read(), got.headers.get("Link") or ""
    return json.loads(text) if text else None, 'rel="next"' in link


def service(method, path, send=None):
    return ask(method, path, send)[0]


def page(path, of="1"):
    """A page of a list, and whether there is one more. How long a page is, the service decides."""
    some, more = ask("GET", f"{path}limit={SIDE}&page={of}")
    return some or [], more


def here(method, path="", send=None):
    return service(method, "/repos/" + REPOSITORY + path, send)


def every(path):
    found, of, more = [], 1, True
    while more:
        some, more = page("/repos/" + REPOSITORY + path, of)
        found, of = found + some, of + 1
    return found


def asked(name, otherwise=""):
    """A word of the address that Agenity has called."""
    return dict(urllib.parse.parse_qsl(os.environ.get("QUERY_STRING", ""))).get(name, otherwise)


def sent():
    return json.loads(SENT or b"{}")


def since():
    return "&since=" + urllib.parse.quote(asked("since")) if asked("since") else ""


# The account and its repositories.


def account():
    me = service("GET", "/user")
    return {"login": me["login"], "name": me.get("full_name"), "email": me.get("email")}


def repository(r):
    return {"path": r["full_name"], "branch": r["default_branch"], "private": r["private"], "updated": r.get("updated_at"),
            "writes": r.get("permissions", {}).get("push", False), "tickets": r.get("has_issues", True)}


def repositories():
    some, more = page("/user/repos?", asked("page", "1"))
    return {"repositories": [repository(r) for r in some], "more": more}


def create():
    return repository(service("POST", "/user/repos", {**sent(), "auto_init": True, "default_branch": "main"}))


# Tickets.


def ticket(i):
    epic = i.get("milestone")
    if i.get("pull_request"):  # both have their numbers together there
        return {"number": i["number"], "pull": True}
    return {"number": i["number"], "title": i["title"], "text": i.get("body") or "", "closed": i["state"] == "closed",
            "labels": [{"name": l["name"], "color": l.get("color", "")} for l in i.get("labels") or []],
            "author": i["user"]["login"], "assignees": [u["login"] for u in i.get("assignees") or []],
            "url": f"{HOME}/{REPOSITORY}/issues/{i['number']}", "comments": i.get("comments", 0),
            "created": i["created_at"], "updated": i["updated_at"], "ended": i.get("closed_at"),
            "epic": epic and epic_of(epic)}


def tickets():
    some, more = page(f"/repos/{REPOSITORY}/issues?type=issues&state={asked('state', 'open')}{since()}&", asked("page", "1"))
    return {"tickets": [ticket(i) for i in some], "more": more}


def write_ticket():
    return ticket(here("POST", "/issues", {"title": sent()["title"], "body": sent()["text"]}))


def change_ticket(number):
    to, wish = {}, sent()
    for ours, theirs in {"title": "title", "text": "body", "assignee": "assignee", "epic": "milestone"}.items():
        if ours in wish:
            to[theirs] = wish[ours]
    if "closed" in wish:
        to["state"] = "closed" if wish["closed"] else "open"
    if wish.get("assignee") and wish["assignee"].lower() not in [u["login"].lower() for u in here("GET", "/assignees") or []]:
        return {"message": "There is nobody of that name."}, 422
    if "gives" in wish or "takes" in wish:
        there = {l["name"].lower(): l["id"] for l in every("/labels?")}
        for label in wish.get("gives", []):
            its = there.get(label["name"].lower()) or here("POST", "/labels", {"name": label["name"], "color": "#" + label["color"]})["id"]
            here("POST", f"/issues/{number}/labels", {"labels": [its]})
        for name in wish.get("takes", []):  # last, so that a refusal above leaves the ticket where it was
            if name.lower() in there:
                here("DELETE", f"/issues/{number}/labels/{there[name.lower()]}")
    return ticket(here("PATCH", f"/issues/{number}", to) if to else here("GET", f"/issues/{number}"))


def comments(number):
    return {"comments": [{"id": c["id"], "author": c["user"]["login"], "created": c["created_at"], "text": c["body"]}
                         for c in here("GET", f"/issues/{number}/comments") or []]}


def comment(number):  # a pull request is a ticket there too
    return {"id": here("POST", f"/issues/{number}/comments", {"body": sent()["text"]})["id"]}


def epic_of(m):
    return {"number": m["id"], "name": m["title"], "text": m.get("description") or "", "closed": m.get("state") == "closed",
            "url": f"{HOME}/{REPOSITORY}/milestone/{m['id']}"}


def epics():
    return {"epics": [epic_of(m) for m in every("/milestones?state=all&")]}


def write_epic(number=""):
    wish, to = sent(), {}
    for ours, theirs in {"name": "title", "text": "description"}.items():
        if ours in wish:
            to[theirs] = wish[ours]
    if "closed" in wish:
        to["state"] = "closed" if wish["closed"] else "open"
    return epic_of(here("PATCH", "/milestones/" + number, to) if number else here("POST", "/milestones", to))


# Pull requests.


def pull(p):
    at = p["head"].get("repo") or {}
    return {"number": p["number"], "title": p["title"], "text": p.get("body") or "", "url": f"{HOME}/{REPOSITORY}/pulls/{p['number']}",
            "branch": p["head"]["ref"], "into": p["base"]["ref"], "commit": p["head"]["sha"], "author": p["user"]["login"],
            "open": p["state"] == "open", "merged": p.get("merged_at"), "created": p.get("created_at"), "updated": p.get("updated_at"),
            "fork": at.get("full_name", "").lower() != REPOSITORY.lower(), "clash": p["state"] == "open" and p.get("mergeable") is False,
            "files": p.get("changed_files"), "added": p.get("additions"), "removed": p.get("deletions")}


def pulls():
    some, more = page(f"/repos/{REPOSITORY}/pulls?state={asked('state', 'open')}&sort=recentupdate&", asked("page", "1"))
    new = [p for p in map(pull, some) if not asked("since") or (p["updated"] or "") >= asked("since")]  # the newest come first
    return {"pulls": [p for p in new if asked("branch", p["branch"]) == p["branch"]], "more": more and len(new) == len(some)}


def offer():
    wish = sent()
    owner = wish.get("from", REPOSITORY).split("/")[0]
    try:
        return pull(here("POST", "/pulls", {"title": wish["title"], "body": wish["text"], "head": owner + ":" + wish["branch"], "base": wish["into"]}))
    except urllib.error.HTTPError as no:
        if no.code != 409:
            raise
    return next(pull(p) for p in every("/pulls?state=open&") if p["head"]["ref"] == wish["branch"] and p["head"]["repo"]["full_name"].split("/")[0] == owner)


def merge(number):
    here("POST", f"/pulls/{number}/merge", {"Do": "merge", "head_commit_id": sent()["commit"]})


def fork():
    try:
        return {"path": here("POST", "/forks", {})["full_name"]}
    except urllib.error.HTTPError as no:
        if no.code != 409:
            raise
    return {"path": account()["login"] + "/" + REPOSITORY.split("/")[-1]}


# Branches and files.


def main_branch():
    return here("GET")["default_branch"]


def branch():
    here("POST", "/branches", {"new_branch_name": sent()["name"], "old_branch_name": main_branch()})


def commits():
    of = "&sha=" + urllib.parse.quote(asked("branch"), safe="") if asked("branch") else ""
    return {"commits": [{"message": c["commit"]["message"]} for c in here("GET", f"/commits?limit={SIDE}{of}") or []]}


def file():
    of = "?ref=" + urllib.parse.quote(asked("branch"), safe="") if asked("branch") else ""
    is_ = here("GET", "/contents/" + urllib.parse.quote(asked("path")) + of)
    return {"folder": True} if isinstance(is_, list) else {"content": is_["content"].replace("\n", "")}


def write_file():
    to = sent()
    say = {"message": to["message"], "content": to["content"]}
    if to["branch"]:
        say["branch"] = to["branch"]
    if to["id"]:
        say["sha"] = to["id"]
    here("PUT" if to["id"] else "POST", "/contents/" + urllib.parse.quote(to["path"]), say)


def remove_file():
    here("DELETE", "/contents/" + urllib.parse.quote(sent()["path"]), {"message": sent()["message"], "sha": sent()["id"]})


def files():
    newest = here("GET", "/branches/" + urllib.parse.quote(main_branch()))["commit"]["id"]
    tree = here("GET", f"/git/trees/{newest}?recursive=true&per_page=1000&page={asked('page', '1')}")
    return {"files": [{"path": f["path"], "id": f["sha"]} for f in tree["tree"] if f["type"] == "blob"], "more": bool(tree.get("truncated"))}


def status(commit):
    here("POST", "/statuses/" + commit, {"state": sent()["state"], "context": sent()["name"], "description": sent()["words"]})


CALLS = [
    ("GET", "/account", account),
    ("GET", "/repositories", repositories),
    ("POST", "/repositories", create),
    ("GET", "/", lambda: repository(here("GET"))),
    ("GET", "/tickets", tickets),
    ("POST", "/tickets", write_ticket),
    ("GET", r"/tickets/(\d+)", lambda number: ticket(here("GET", "/issues/" + number))),
    ("PATCH", r"/tickets/(\d+)", change_ticket),
    ("GET", r"/tickets/(\d+)/comments", comments),
    ("POST", r"/tickets/(\d+)/comments", comment),
    ("GET", "/epics", epics),
    ("POST", "/epics", write_epic),
    ("PATCH", r"/epics/(\d+)", write_epic),
    ("GET", "/pulls", pulls),
    ("POST", "/pulls", offer),
    ("GET", r"/pulls/(\d+)", lambda number: pull(here("GET", "/pulls/" + number))),
    ("POST", r"/pulls/(\d+)/merge", merge),
    ("POST", r"/pulls/(\d+)/comments", comment),
    ("POST", "/fork", fork),
    ("POST", "/branches", branch),
    ("GET", "/commits", commits),
    ("GET", "/file", file),
    ("PUT", "/file", write_file),
    ("DELETE", "/file", remove_file),
    ("GET", "/files", files),
    ("PUT", r"/statuses/([0-9a-f]+)", status),
]


def answer(what, status=200):
    sys.stdout.write(f"Status: {status}\r\nContent-Type: application/json\r\n\r\n" + json.dumps(what or {}))


def main():
    for method, path, does in CALLS:
        fits = re.fullmatch(path, os.environ["PATH_INFO"])
        if not fits or method != os.environ["REQUEST_METHOD"]:
            continue
        try:
            what = does(*fits.groups())
        except urllib.error.HTTPError as no:
            return answer({"message": no.read().decode(errors="replace")[:1000]}, no.code)
        except urllib.error.URLError as no:
            return answer({"message": str(no.reason)}, 504)
        return answer(*what) if isinstance(what, tuple) else answer(what)
    answer({"message": "This service does not have that."}, 501)


SENT = sys.stdin.buffer.read()
main()
