# Writing graphs

## Applies when

Creating or updating graphs through `PUT /graphs` / the Go client's `SetGraph`,
as a service that authors graph content. Both rules confirmed 2026-08-26
against a running repository (`device-repository:dev`, client v0.3.2) while
building a second graph author.

**Not this if**: a 403 on a graph id that **does exist** — that is a real
permission problem of the token, not this note's case.

## A new graph's id can only come from the server

`SetGraph` with a self-invented, not-yet-existing id is answered with **403**,
not 404: a PUT to an unknown graph id runs a permission check against a
resource that has no permissions yet, and for a non-admin token that check
fails. It looks exactly like a token or role problem and is neither — create
with an **empty id** (the repository assigns one and returns it) and store the
returned id for later upserts.

The same 403 shows up when a stored graph was deleted by hand: its permissions
went with it, so an upsert to the remembered id can never succeed again. A
writer that remembers ids has to decide what to do then; auto-recreating on
403 duplicates graphs whenever a 403 is transient.

## Valid() constrains edge weights, and the server enforces it

`SetGraph` validates and answers 400 on failure. Every edge needs
`0 < Weight <= 100`, and each node's **outgoing weights must sum to 0 or 100**.
A "neutral" weight of 0 is therefore rejected; for a tree, where every node
has exactly one parent edge, the only valid value is 100 — which is also the
semantically correct one (a node passes its whole flow to its one parent).

Duplicate node ids and duplicate device `resource_id`s are rejected as well,
so a writer whose sources can point two entities at one device has to
deduplicate before sending.

## Thing nodes

Since v3.10.0 a node can reference a thing (`resource_type: "thing"`). Two
rules apply, both answered with 400:

- **A thing may not be the end node**, the single node without an outgoing edge,
  just as a device may not. A thing as a leaf below a room or a meter is fine.
- **The thing must exist.** `SetGraph` loads every thing of the graph; device
  nodes, in contrast, are still not checked for existence.

A device that is or was linked to a thing may be in the same graph as that
thing, at the same time. The repository does not refuse this, for graphs with or
without validities. A reader of such a graph must not count the linked device's
consumption a second time on top of the thing: figures takes the measurement of
the device node for the linked periods, see
[things-and-device-links.md](things-and-device-links.md).

## Elements have a validity

Nodes, edges and their attributes may carry `valid_from` and `valid_until`, so a
graph has a history; `PUT /graphs/{id}` without `at` still means what it always
meant for a writer that sends the graph as it is now, and keeps the history it
does not know about. How that works, and what to send when a change should hold
from a date on, is in [graph-validity.md](graph-validity.md). A writer that
changes edge weights on a graph that has history sends `mode=change` with `at`;
a plain `PUT` is a correction and is refused (400, naming the instant) where the
new weights do not add up for an old version.

Deleting a thing removes its node from every graph, the same way deleting a
device does. Why the rules are cut this way is in
[things-and-device-links.md](things-and-device-links.md).
