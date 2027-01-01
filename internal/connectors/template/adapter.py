#!/usr/bin/env python3
"""Speaks for a service that has a form of its own.

Agenity starts this program for each call and waits for its end (CGI, RFC 3875). The call is in variables and on standard
input, the answer goes to standard output. It keeps nothing between two calls, and it can be written in any language.
"""
import email
import io
import json
import math
import os
import struct
import sys
import wave


def speak(text, voice):
    """Gives the sound (WAV) of a text. Here it is a tone. Yours asks the service, for example:

    ask = urllib.request.Request("https://api.example.com/say", json.dumps({"say": text}).encode(),
                                 {"Authorization": "Bearer " + os.environ["AGENITY_ACCOUNT"]})
    return urllib.request.urlopen(ask).read()
    """
    tone, rate, sound = 220 if voice == "low" else 440, 16000, io.BytesIO()
    with wave.open(sound, "wb") as w:
        w.setparams((1, 2, rate, 0, "NONE", ""))
        w.writeframes(b"".join(struct.pack("<h", int(9000 * math.sin(2 * math.pi * tone * i / rate))) for i in range(rate // 2)))
    return sound.getvalue()


def listen(sound):
    """Gives the words in a sound. Here it is always the same one."""
    return "Hello." if sound else ""


def answer(body, kind="application/json", status=200):
    sys.stdout.buffer.write(f"Status: {status}\r\nContent-Type: {kind}\r\n\r\n".encode() + body)


def main():
    path, body = os.environ["PATH_INFO"], sys.stdin.buffer.read()
    if path == "/audio/speech":
        wish = json.loads(body)
        answer(speak(wish["input"], wish.get("voice")), "audio/wav")
    elif path == "/audio/transcriptions":  # a form with the sound in the field "file"
        form = email.message_from_bytes(b"Content-Type: " + os.environ["CONTENT_TYPE"].encode() + b"\r\n\r\n" + body)
        sound = [p.get_payload(decode=True) for p in form.walk() if p.get_param("name", header="Content-Disposition") == "file"]
        answer(json.dumps({"text": listen(sound[0] if sound else b"")}).encode())
    else:
        answer(json.dumps({"error": {"message": "there is nothing at " + path}}).encode(), status=404)


main()
