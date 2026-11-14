"""Timed script that sends random South Park messages to the Go API."""

import json
import os
import random
import time
import urllib.error
import urllib.request

API_URL = os.getenv("API_URL", "http://localhost:8080")
INTERVAL = float(os.getenv("SEND_INTERVAL_SECONDS", "3"))

QUOTES = [
    ("Cartman", "Respect my authoritah!"),
    ("Cartman", "Screw you guys, I'm going home."),
    ("Cartman", "Whatever, whatever, I do what I want!"),
    ("Kenny", "Mmmph mmph mmmph!"),
    ("Stan", "Oh my God, they killed Kenny!"),
    ("Kyle", "You bastards!"),
    ("Kyle", "You know, I learned something today..."),
    ("Butters", "Oh, hamburgers."),
    ("Butters", "Well, I'll be a monkey's uncle."),
    ("Randy", "I thought this was America!"),
    ("Mr. Garrison", "There are no stupid questions, only stupid people."),
    ("Mr. Mackey", "Drugs are bad, m'kay?"),
    ("Chef", "Hello there, children!"),
    ("Towelie", "Don't forget to bring a towel!"),
]


def request(path: str, data: dict | None = None) -> tuple[int, str]:
    """GET `path`, or POST `data` as JSON when given. Returns (status, body)."""
    body = json.dumps(data).encode() if data is not None else None
    req = urllib.request.Request(
        API_URL + path,
        data=body,
        method="POST" if data is not None else "GET",
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            return resp.status, resp.read().decode()
    except urllib.error.HTTPError as exc:
        return exc.code, exc.read().decode()


def wait_for_api() -> None:
    while True:
        try:
            status, _ = request("/health")
            if status == 200:
                print(f"API is up at {API_URL}")
                return
        except (urllib.error.URLError, OSError):
            pass
        print("Waiting for the API...")
        time.sleep(2)


def main() -> None:
    wait_for_api()
    while True:
        author, body = random.choice(QUOTES)
        try:
            status, _ = request("/messages",{"author": author, "body": body})
            print(f"Sent {author}: \"{body}\" -> HTTP {status}")
        except (urllib.error.URLError, OSError) as exc:
            print(f"Could not reach API: {exc}")
        time.sleep(INTERVAL)


if __name__ == "__main__":
    main()
