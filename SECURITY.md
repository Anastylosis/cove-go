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

If you find a security issue, please open a GitHub issue or email the
maintainer directly. There is no bug bounty program.
