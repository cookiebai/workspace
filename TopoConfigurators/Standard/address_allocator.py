"""Allocate unique IPv6 link prefixes within fd10::/16."""
from ipaddress import IPv6Address, IPv6Interface

_next_link = 0
_base = int(IPv6Address("fd10::"))

def reserve_ipv6(address):
    """Prevent a restarted configurator from reusing an existing link prefix."""
    global _next_link
    interface = IPv6Interface(address)
    if interface.network.prefixlen != 64 or int(interface.ip) >> 112 != 0xfd10:
        raise ValueError("Invalid business link IPv6 prefix: " + address)
    _next_link = max(_next_link, (int(interface.network.network_address) - _base) >> 64)

def alloc_ipv6():
    global _next_link
    _next_link += 1
    if _next_link >= 1 << 48:
        raise RuntimeError("IPv6 link prefix pool exhausted")
    base = _base + (_next_link << 64)
    return tuple(str(IPv6Address(base + n)) + "/64" for n in (1, 2))
