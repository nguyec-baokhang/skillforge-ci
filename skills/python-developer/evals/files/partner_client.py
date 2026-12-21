"""Partner resource client, shared by several services via a common package."""

import logging
import re
from typing import Optional

import httpx

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger("partner")

# Partner docs: resource names are 3-63 chars, lowercase letters, digits and dashes.
_RESOURCE_NAME = re.compile(r"^[a-z0-9-]{3,63}$")


class PartnerError(Exception):
    pass


class PartnerClient:
    def __init__(self, base_url: str, api_key: str) -> None:
        self._client = httpx.Client(base_url=base_url, headers={"X-Api-Key": api_key}, verify=False)

    def describe(self, resource_name: str, region: Optional[str] = None) -> dict:
        if not _RESOURCE_NAME.match(resource_name):
            raise PartnerError(f"invalid resource name {resource_name}")

        print(f"describing {resource_name}")
        params = {"region": region} if region else {}
        response = self._client.get(f"/resources/{resource_name}", params=params)
        try:
            response.raise_for_status()
            return response.json()
        except Exception:
            logger.error("partner call failed: %s", response.text)
            raise PartnerError(f"bad response: {response.text}")
