"""Locksmith: Castrarium's Cloudflare solver sidecar.

Speaks the FlareSolverr ``/v1`` protocol, so the Go client (and any FlareSolverr user) can call it, and
answers which tier solved it. Started by ``docker compose --profile solver up``.
"""

import asyncio
import time

from fastapi import FastAPI, HTTPException
from fastapi.responses import Response
from pydantic import BaseModel

from app import solve as solver
from app import interactive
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
    # "challenge" when every tier ran and the site still shows its browser check, so a client can say so
    # instead of "the solver is not available".
    code: str = ""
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
        return V1Response(status="error", code="challenge", message=str(exc), startTimestamp=start,
                          endTimestamp=_now())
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


# ---- interactive sessions: a person solves the challenge in a real browser (see interactive.py) ----


@app.on_event("startup")
async def _start_sweeper() -> None:
    app.state.sweeper = asyncio.create_task(interactive.sweep_forever())


class StartRequest(BaseModel):
    url: str
    proxy: dict | None = None


class InputRequest(BaseModel):
    events: list[dict]


async def _session(sid: str) -> interactive.Session:
    try:
        return await interactive.get(sid)
    except interactive.NotFound:
        raise HTTPException(status_code=404, detail="That session is over (it expired, or it was finished).") from None


@app.post("/interactive")
async def interactive_start(req: StartRequest) -> dict:
    if not req.url.startswith(("http://", "https://")):
        raise HTTPException(status_code=400, detail="The address must start with http:// or https://.")
    try:
        s = await interactive.start(req.url, req.proxy)
    except interactive.AtCapacity as exc:
        raise HTTPException(status_code=429, detail=str(exc)) from None
    except Exception as exc:  # noqa: BLE001
        raise HTTPException(status_code=502, detail=friendly_message(exc, req.url)) from None
    return {"id": s.id, "width": interactive.VIEWPORT["width"], "height": interactive.VIEWPORT["height"],
            "maxSeconds": int(interactive.HARD_CAP_S), "idleSeconds": int(interactive.IDLE_S)}


@app.get("/interactive/{sid}/frame")
async def interactive_frame(sid: str) -> Response:
    s = await _session(sid)
    return Response(content=await s.frame(), media_type="image/jpeg", headers={"Cache-Control": "no-store"})


@app.post("/interactive/{sid}/input")
async def interactive_input(sid: str, req: InputRequest) -> dict:
    s = await _session(sid)
    await s.input(req.events)
    return {"ok": True}


@app.post("/interactive/{sid}/finish")
async def interactive_finish(sid: str) -> dict:
    await _session(sid)
    return await interactive.finish(sid)


@app.delete("/interactive/{sid}")
async def interactive_cancel(sid: str) -> dict:
    await interactive.cancel(sid)
    return {"ok": True}
