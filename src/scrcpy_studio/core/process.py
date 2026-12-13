from __future__ import annotations

import shutil
import subprocess
from dataclasses import dataclass


class ToolError(RuntimeError):
    pass


@dataclass(frozen=True)
class Completed:
    args: list[str]
    returncode: int
    stdout: str
    stderr: str


def find_executable(name: str) -> str | None:
    return shutil.which(name)


def require_executable(name: str) -> str:
    path = find_executable(name)
    if path is None:
        raise ToolError(f"{name} not found in PATH")
    return path


def run(args: list[str], timeout: float = 15.0) -> Completed:
    try:
        proc = subprocess.run(
            args,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        raise ToolError(f"executable not found: {args[0]}") from exc
    except subprocess.TimeoutExpired as exc:
        raise ToolError(f"timeout after {timeout}s: {' '.join(args)}") from exc
    return Completed(args=args, returncode=proc.returncode, stdout=proc.stdout, stderr=proc.stderr)
