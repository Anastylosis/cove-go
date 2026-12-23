# Security Policy

## What the client looks after

cove-go holds a Cove token or login in memory and sends it only to the server
it was given:

- it goes in a header, never in an address the client returns, and is scrubbed
  from error text and from the image addresses Cove puts it in;
- a redirect to another host or port, or from https to http, is refused;
- an id or name cannot change which of Cove's calls is made (`..` is refused).

What Cove answers is data from its library, often scraped: treat titles, URLs
and paths as untrusted. Installing an extension runs its code on the server
with all of Cove's rights.

## Supported versions

The latest minor release gets fixes. After a new major release, the one before
gets security fixes for six months.

## Reporting a vulnerability

Report it privately with
[**Report a vulnerability**](https://github.com/Anastylosis/cove-go/security/advisories/new)
under the repository's Security tab; only the maintainers see it. Please do not open a
public issue for anything exploitable. There is no bug bounty program.
