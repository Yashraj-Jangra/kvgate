"""Synchronous kvgate v1 client. Each method returns the response data."""
import json
from urllib.error import HTTPError
from urllib.parse import urlencode, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


class APIError(Exception):
    def __init__(self, status, code, message):
        super().__init__(message)
        self.status = status
        self.code = code


class _NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


class Client:
    def __init__(self, origin="http://127.0.0.1:8787", *, key=None, timeout=15):
        url = urlsplit(origin)
        if (url.username is not None or not url.hostname or url.path not in ("", "/")
                or url.query or url.fragment or url.scheme not in ("http", "https")
                or (key and url.scheme != "https" and url.hostname not in ("localhost", "127.0.0.1", "::1"))):
            raise ValueError("Use a trusted HTTP(S) origin and HTTPS for remote keys")
        self._base = origin.rstrip("/") + "/api/v1/"
        self._key = key
        self._timeout = timeout
        self._opener = build_opener(_NoRedirect())

    def _call(self, operation, body=None):
        data = json.dumps(body, allow_nan=False).encode() if body is not None else None
        req = Request(self._base + operation, data, {"Content-Type": "application/json"})
        if self._key:
            req.add_unredirected_header("Authorization", "Bearer " + self._key)
        try:
            with self._opener.open(req, timeout=self._timeout) as response:
                result = json.load(response)
        except HTTPError as exc:
            with exc:
                try:
                    problem = json.load(exc)["error"]
                    raise APIError(exc.code, problem["code"], problem["message"]) from exc
                except (ValueError, TypeError, KeyError) as bad:
                    raise APIError(exc.code, "http", "Unexpected HTTP response") from bad
        if result.get("api_version") != "v1":
            raise APIError(200, "version", "Unsupported API version")
        return result["data"]

    def health(self):
        return self._call("health")

    def models(self, *, offset=0, limit=20):
        return self._call("models?" + urlencode({"offset": offset, "limit": limit}))

    def hardware(self, *, offset=0, limit=20):
        return self._call("hardware?" + urlencode({"offset": offset, "limit": limit}))

    def check(self, plan):
        return self._call("check", {"plan": plan})

    def diff(self, base, head):
        return self._call("diff", {"base": base, "head": head})

    def optimize(self, plan, *, rank="headroom", allow_int8=False):
        return self._call("optimize", {"plan": plan, "rank": rank, "allow_int8": allow_int8})

    def simulate(self, plan, *, seed=42, requests=60, steps=96):
        return self._call("simulate", {"plan": plan, "seed": seed, "requests": requests, "steps": steps})
