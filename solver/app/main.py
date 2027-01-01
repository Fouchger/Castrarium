"""Locksmith: Castrarium's Cloudflare solver sidecar.

Speaks the FlareSolverr ``/v1`` protocol, so the Go client (and any FlareSolverr user) can call it, and
answers which tier solved it. Started by ``docker compose --profile solver up``.
"""

import time

from fastapi import FastAPI
from pydantic import BaseModel

from app import solve as solver
from app.errors import friendly_message

app = FastAPI(title="Locksmith")


class V1Request(BaseModel):
    cmd: str = "request.get"
    # request.post: the form, already URL-encoded (FlareSolverr calls it postData).
    postData: str = ""
    url: str
    maxTimeout: int = 60000
    # Playwright's {server, username, password} proxy shape.
    proxy: dict | None = None
    # SHA-1 fingerprints of certificates to accept even if they do not validate otherwise.
    certificates: list[str] = []
    # Extra request headers for the navigation.
    headers: dict[str, str] = {}


class Solution(BaseModel):
    url: str
    status: int
    response: str
    cookies: list[dict]
    userAgent: str
    tier: str = ""


class V1Response(BaseModel):
    status: str
    message: str = ""
    solution: Solution | None = None
    startTimestamp: int
    endTimestamp: int


def _now() -> int:
    return int(time.time() * 1000)


@app.get("/health")
async def health() -> dict:
    return {"status": "ok"}


@app.post("/v1", response_model=V1Response)
async def v1(req: V1Request) -> V1Response:
    start = _now()
    if req.cmd not in ("request.get", "request.post"):
        return V1Response(status="error", message=f"Unsupported command {req.cmd!r}; only request.get and request.post.",
                          startTimestamp=start, endTimestamp=_now())
    params = solver.Params(url=req.url, method="POST" if req.cmd == "request.post" else "GET", post_data=req.postData,
                           timeout_s=max(req.maxTimeout, 1000) / 1000, proxy=req.proxy,
                           certificates=req.certificates, headers=req.headers)
    try:
        r = await solver.solve(params)
    except solver.SolveFailed as exc:
        return V1Response(status="error", message=str(exc), startTimestamp=start, endTimestamp=_now())
    except Exception as exc:  # noqa: BLE001 - reported as a solver failure, not a 500
        return V1Response(status="error", message=friendly_message(exc, req.url), startTimestamp=start,
                          endTimestamp=_now())
    return V1Response(
        status="ok",
        solution=Solution(url=r.get("url") or req.url, status=r["status"], response=r["html"], cookies=r["cookies"],
                          userAgent=r["user_agent"], tier=r["tier"]),
        startTimestamp=start,
        endTimestamp=_now(),
    )
