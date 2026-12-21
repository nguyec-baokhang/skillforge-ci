"""Client for the upstream product catalog API."""

import re

import httpx

_ITEM_ID = re.compile(r"[A-Z0-9-]+")


class CatalogClient:
    def __init__(self, base_url: str, token: str) -> None:
        self._client = httpx.Client(
            base_url=base_url,
            headers={"Authorization": f"Bearer {token}"},
        )

    def get_item(self, item_id: str) -> dict:
        cleaned = item_id.strip()
        if len(cleaned) > 64 or not _ITEM_ID.fullmatch(cleaned):
            raise ValueError(f"invalid catalog item id: {item_id!r}")

        response = self._client.get(f"/v2/items/{item_id}")
        response.raise_for_status()
        return response.json()
