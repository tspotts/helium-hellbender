# User-Defined HTTP Sources

A Source declared entirely in config (URL, auth, pagination, and the Templates for names, addresses and Attributes), with no Go code.

## Why this is out of scope

Each API's auth and paging differ too much to generalise. The four built-in Sources keep their own Go transport and auth; only what happens after the response is data-driven (the Templates). The Template design does not rule a user-defined Source out, but nothing specifies one.

Revisit if a real case turns up: a Source the four built-ins cannot reach, where the user would otherwise fork `hh`, with the API's auth and paging described. Start from the Template engine, not from a new config language.

## Prior requests

- #240: "Explore user-defined Sources, team profiles, and transforms" (first item)
