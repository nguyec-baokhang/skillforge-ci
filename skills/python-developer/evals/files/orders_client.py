"""Blocking client for the internal Orders API."""

from urllib.parse import quote

import httpx

from orders.models import Order


class OrdersClient:
    def __init__(
        self,
        base_url: str,
        token: str,
        *,
        timeout: httpx.Timeout | None = None,
        transport: httpx.BaseTransport | None = None,
    ) -> None:
        self._client = httpx.Client(
            base_url=base_url,
            headers={"Authorization": f"Bearer {token}", "Accept": "application/json"},
            timeout=timeout or httpx.Timeout(connect=3.0, read=15.0, write=10.0, pool=2.0),
            transport=transport,
        )

    def close(self) -> None:
        self._client.close()

    def __enter__(self) -> "OrdersClient":
        return self

    def __exit__(self, *exc_info: object) -> None:
        self.close()

    def get_order(self, order_id: str) -> Order:
        response = self._client.get(f"/v1/orders/{quote(order_id, safe='')}")
        response.raise_for_status()
        return Order.model_validate(response.json())
