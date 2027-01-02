#!/usr/bin/env python3
"""Speaks for a place of documents that does not know WebDAV.

Agenity starts this program for each call and waits for its end (CGI, RFC 3875). It asks three things: what lies in a
folder (PROPFIND), the text of a file (GET), and whether this account may still open a file (HEAD). It changes nothing.

The service of this example answers <address>/list?folder=/plans/ with {"entries": [{"name", "folder", "size",
"changed", "version"}]}, and <address>/file?path=/plans/a.md with the file. Change what is different at yours. It keeps
nothing between two calls, and it can be written in any language.
"""
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from email.utils import formatdate
from xml.sax.saxutils import escape

HOME = os.environ["AGENITY_ADDRESS"].rstrip("/")


class Stays(urllib.request.HTTPRedirectHandler):
    """Follows no way to another address. Many services send whoever may not open a file to their page for signing in, and
    that page answers 200: then it would be taken for the file, and the account would go there. So it is a no, see main.
    Where yours gives a file from another address, go there by hand, without the account."""

    def redirect_request(self, *_):
        return None


SERVICE = urllib.request.build_opener(Stays)


def ask(method, what, **words):
    """Asks the service with the account of the person who looks. What it refuses goes on to Agenity, see main."""
    at = f"{HOME}/{what}?{urllib.parse.urlencode(words)}"
    head = {"Authorization": "Bearer " + os.environ.get("AGENITY_ACCOUNT", "")}
    with SERVICE.open(urllib.request.Request(at, None, head, method=method), timeout=50) as got:
        return got.read()


def one(path, folder, size=0, changed=0, version=""):
    """One file or folder. Its address begins with SCRIPT_NAME. The tag changes with the text, so only what is new is read."""
    lies = escape(urllib.parse.quote(os.environ["SCRIPT_NAME"] + path))
    kind = "<d:collection/>" if folder else ""
    return (f"<d:response><d:href>{lies}</d:href><d:propstat><d:prop><d:resourcetype>{kind}</d:resourcetype>"
            f"<d:getcontentlength>{size}</d:getcontentlength><d:getlastmodified>{formatdate(changed, usegmt=True)}</d:getlastmodified>"
            f"<d:getetag>{escape(version)}</d:getetag></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>")


def lists(folder):
    """A folder: first itself, then what lies in it, and nothing of what lies deeper."""
    some = json.loads(ask("GET", "list", folder=folder))["entries"]
    inside = [one(folder + e["name"] + ("/" if e.get("folder") else ""), e.get("folder"), e.get("size", 0), e.get("changed", 0), e.get("version", "")) for e in some]
    return f'<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">{one(folder, True)}{"".join(inside)}</d:multistatus>'.encode()


def answer(status, body=b"", kind="text/plain", more=""):
    sys.stdout.buffer.write(f"Status: {status}\r\nContent-Type: {kind}\r\n{more}\r\n".encode() + body)


def main():
    method, path = os.environ["REQUEST_METHOD"], os.environ["PATH_INFO"] or "/"
    try:
        if method == "PROPFIND":
            answer(207, lists(path.rstrip("/") + "/"), "application/xml")
        elif method in ("GET", "HEAD"):
            answer(200, ask(method, "file", path=path), "application/octet-stream")
        else:
            answer(405)
    except urllib.error.HTTPError as no:  # 401, 403 and 404 say that this account cannot open it, 429 when to come again
        wait = no.headers.get("Retry-After")
        answer(401 if 300 <= no.code < 400 else no.code, more=f"Retry-After: {wait}\r\n" if wait else "")


main()
