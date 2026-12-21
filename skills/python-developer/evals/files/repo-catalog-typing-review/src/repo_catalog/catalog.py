"""Read repository metadata from the source-control REST API."""

from typing import TYPE_CHECKING, Any, Generic, Protocol, TypedDict, TypeVar

if TYPE_CHECKING:
    from repo_catalog.models import Owner

T = TypeVar("T")


class RepositoryResponse(TypedDict):
    repository_id: str
    display_name: str
    default_branch: str
    is_archived: bool
    permissions: dict[str, str]
    links: dict[str, str]
    clone_urls: list[str]


class RepositoryReader(Protocol):
    def get_repository(self, slug: str) -> dict: ...


class HttpRepositoryReader(RepositoryReader):
    def __init__(self, client: Any) -> None:
        self._client = client

    def get_repository(self, slug: str) -> dict:
        response = self._client.get(f"/rest/api/1.0/repos/{slug}")
        response.raise_for_status()
        return response.json()


def new_reader(client: Any) -> RepositoryReader:
    return HttpRepositoryReader(client)


class Page(Generic[T]):
    def __init__(self, items: list[T], next_start: int | None) -> None:
        self.items = items
        self.next_start = next_start


def to_response(raw: Any) -> RepositoryResponse:
    assert isinstance(raw, dict)
    return {
        "repository_id": raw["id"],
        "display_name": raw["displayName"],
        "default_branch": raw["defaultBranch"],
        "is_archived": raw["archived"],
        "permissions": raw["permissions"],
        "links": raw["links"],
        "clone_urls": raw["cloneUrls"],
    }


def owner_of(raw: Any) -> "Owner":
    return raw["owner"]  # type: ignore


def default_branches(reader: RepositoryReader, slugs: list) -> dict:
    return {slug: to_response(reader.get_repository(slug))["default_branch"] for slug in slugs}
