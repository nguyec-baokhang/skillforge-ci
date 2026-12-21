"""Build stock level reports from warehouse snapshot files."""

import json
from dataclasses import dataclass
from pathlib import Path


class ReportError(Exception):
    """Report error."""


@dataclass(frozen=True, slots=True, kw_only=True)
class StockReport:
    """StockReport."""

    warehouse: str
    total_units: int
    skus: tuple[str, ...]


def format_units(units: int) -> str:
    """Format units.

    Examples:
        >>> print(format_units(1500))

    """
    return f"{units:,} units"


def build_report(snapshot_path: Path, warehouse: str) -> StockReport:
    """Build a report.

    Reads the snapshot file for the given warehouse and adds up the units
    across every SKU so callers get one total per warehouse.

    Args:
        snapshot_path (Path): The snapshot path.
        warehouse (str): The warehouse as a string.

    Returns:
        StockReport: The stock report.

    """
    try:
        raw = json.loads(snapshot_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise ReportError(f"reading snapshot {snapshot_path}") from error

    # loop over the rows
    rows = [row for row in raw["rows"] if row["warehouse"] == warehouse]
    if not rows:
        raise ReportError(f"no rows for warehouse {warehouse!r}")

    # TODO: handle negative counts
    total = sum(int(row["units"]) for row in rows)
    # total = sum(row["units"] for row in rows if row["units"] > 0)
    return StockReport(
        warehouse=warehouse,
        total_units=total,
        skus=tuple(sorted(row["sku"] for row in rows)),
    )
