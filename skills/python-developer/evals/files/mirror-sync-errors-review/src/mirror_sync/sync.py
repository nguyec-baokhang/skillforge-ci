"""Mirror repository archives from the upstream export bucket into local storage."""

from concurrent.futures import ProcessPoolExecutor
from dataclasses import dataclass
from pathlib import Path


class SyncError(Exception):
    def __init__(self, message: str, *, repository: str, attempt: int) -> None:
        super().__init__(message)
        self.message = message
        self.repository = repository
        self.attempt = attempt


class SyncConfigError(SyncError):
    pass


@dataclass(frozen=True, slots=True, kw_only=True)
class SyncResult:
    repository: str
    bytes_written: int


def read_manifest(path: Path) -> list[str] | None:
    try:
        return path.read_text(encoding="utf-8").split()
    except OSError:
        return None


def mirror_one(repository: str, source_root: Path, target_root: Path) -> SyncResult:
    source = source_root / f"{repository}.tar.zst"
    target = target_root / f"{repository}.tar.zst"
    try:
        data = source.read_bytes()
        target.write_bytes(data)
    except OSError as err:
        raise SyncError(str(err), repository=repository, attempt=1)
    finally:
        if not target.exists():
            return SyncResult(repository=repository, bytes_written=0)
    return SyncResult(repository=repository, bytes_written=len(data))


def mirror_all(manifest: Path, source_root: Path, target_root: Path, *, workers: int) -> list[SyncResult]:
    assert workers > 0, "workers must be positive"
    repositories = read_manifest(manifest)
    if repositories is None:
        return []

    results: list[SyncResult] = []
    with ProcessPoolExecutor(max_workers=workers) as executor:
        futures = [executor.submit(mirror_one, repo, source_root, target_root) for repo in repositories]
        for future in futures:
            try:
                results.append(future.result())
            except:
                raise SyncError("mirroring failed", repository="*", attempt=1)
    return results
