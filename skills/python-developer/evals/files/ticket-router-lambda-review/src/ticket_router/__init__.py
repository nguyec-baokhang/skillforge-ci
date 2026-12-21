"""Route inbound support tickets to the owning team's queue from the ticket-router Lambda."""

import logging

from ticket_router._version import __version__

logging.getLogger(__name__).addHandler(logging.NullHandler())

__all__ = ["__version__"]
