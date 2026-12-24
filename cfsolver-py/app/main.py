"""FastAPI entrypoint for the cfsolver-py sidecar.

Exposes a FlareSolverr/Byparr-shaped ``/v1`` endpoint (same request/
response contract those tools use) so internal/cfsolver's Go HTTP client
-- or, if ever needed, any other FlareSolverr-compatible caller -- can
talk to it the same way. See issue #201 for why this is our own original
implementation rather than a port of Byparr itself.
"""

import time

from fastapi import FastAPI
from pydantic import BaseModel

from app.browser import solve

app = FastAPI(title="cfsolver-py")


class V1Request(BaseModel):
    cmd: str = "request.get"
    url: str
    maxTimeout: int = 60000


class Solution(BaseModel):
    url: str
    status: int
    response: str
    cookies: list[dict]
    userAgent: str


class V1Response(BaseModel):
    status: str
    message: str = ""
    solution: Solution | None = None
    startTimestamp: int
    endTimestamp: int


@app.get("/health")
async def health() -> dict:
    return {"status": "ok"}


@app.post("/v1", response_model=V1Response)
async def v1(req: V1Request) -> V1Response:
    start = int(time.time() * 1000)
    try:
        result = await solve(req.url, req.maxTimeout)
    except Exception as exc:  # noqa: BLE001 - reported back as a solver failure, not a 500
        return V1Response(
            status="error",
            message=str(exc),
            startTimestamp=start,
            endTimestamp=int(time.time() * 1000),
        )

    return V1Response(
        status="ok",
        solution=Solution(
            url=req.url,
            status=result["status"],
            response=result["html"],
            cookies=result["cookies"],
            userAgent=result["user_agent"],
        ),
        startTimestamp=start,
        endTimestamp=int(time.time() * 1000),
    )
