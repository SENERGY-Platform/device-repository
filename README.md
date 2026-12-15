<a href="https://github.com/SENERGY-Platform/device-repository/actions/workflows/tests.yml" rel="nofollow">
    <img src="https://github.com/SENERGY-Platform/device-repository/actions/workflows/tests.yml/badge.svg?branch=master" alt="Tests" />
</a>

# device-repository

The platform's registry for devices and their meaning: devices, device types,
hubs, graphs, things and their attributes. A thing is a consumer without
measurements of its own; a device can be linked to it for a period of time.
It owns this data — every other service reads it from here rather than keeping
its own copy.

A **device type** is what carries the semantics of a measuring point:
`function_ids`, `aspect_ids` and a `characteristic_id` per content variable give
a value its meaning and its unit. A **device** is an instance of such a type.

Changes are published to kafka, so consumers can follow the registry without
polling. Permissions live in permissions-v2, which publishes onto the same
topics.

## MongoDB configuration

| Env var | Default | Notes |
|---|---|---|
| `MONGO_URL` | `mongodb://localhost:27017` | Full connection string including scheme, passed to the driver unchanged; must not contain credentials. |
| `MONGO_USER` | empty | No authentication when empty. |
| `MONGO_PASSWORD` | empty | Required when `MONGO_USER` is set; masked in the startup output and whenever the config is formatted or marshalled. |
| `MONGO_AUTH_SOURCE` | `admin` | Database the user is defined in. |
| `MONGO_DATABASE` | `device_repository` | Must not be empty. The collections keep their `MONGO_*_COLLECTION` settings. |

In `config.json` these are `mongo_url`, `mongo_user`, `mongo_password`, `mongo_auth_source` and `mongo_database`.

When `MONGO_USER` is set, the credentials are built from `MONGO_USER`, `MONGO_PASSWORD` and `MONGO_AUTH_SOURCE` alone and replace any user, password, `authSource` or `authMechanism` in `MONGO_URL`. Every other applied environment variable is printed at startup with its value, `MONGO_URL` included.

Startup fails unless an authenticated `listCollections` on `MONGO_DATABASE` succeeds within 10 seconds; the index setup and the startup migrations run only after that. The service user needs `readWrite` on `MONGO_DATABASE`.

`TestStartAuthenticates` in `lib/database/mongo` runs only without `-short` and when `MONGO_AUTH_TEST_URL`, `MONGO_AUTH_TEST_USER` and `MONGO_AUTH_TEST_PASSWORD` are set. User and password are root credentials of a throwaway server with access control; the test creates and removes its own users and databases:

    docker run -d --rm --name device-repository-auth-test -p 127.0.0.1:27018:27017 -e MONGO_INITDB_ROOT_USERNAME=root -e MONGO_INITDB_ROOT_PASSWORD=rootpw mongo:8.0
    MONGO_AUTH_TEST_URL=mongodb://127.0.0.1:27018 MONGO_AUTH_TEST_USER=root MONGO_AUTH_TEST_PASSWORD=rootpw go test -run TestStartAuthenticates ./lib/database/mongo/
    docker stop device-repository-auth-test

## OpenAPI
uses https://github.com/swaggo/swag

### generating
```
go generate ./...
```

### swagger ui
if the config variable UseSwaggerEndpoints is set to true, a swagger ui is accessible on /swagger/index.html (http://localhost:8080/swagger/index.html)

## Further documentation

`docs/` holds hand-written knowledge next to the generated specs — behaviour
that the API reference cannot express, all of it verified against a running
instance:

- [display_name is derived, not settable](docs/display-name-is-derived.md) —
  and how `update-only-same-origin-attributes` decides what survives a write
- [Attribute filters on a listing are ANDed](docs/attribute-filters-on-listings.md) —
  reads like an OR, is not, and what that does to a consumer looking for its own
  resources
- [Rights and content commands share one kafka topic](docs/rights-and-content-share-one-kafka-topic.md) —
  two producers, one ordering guarantee, and two traps when adding a topic
- [Writing graphs](docs/writing-graphs.md) — a new graph's id can only come
  from the server (a self-invented id fails as 403, not 404), and edge weights
  are validated: 0 is refused, outgoing weights sum to 0 or 100; the rules for
  thing nodes
- [Graph validity](docs/graph-validity.md) — every node, edge and attribute has a
  validity, `GET` answers the graph at one instant, `PUT` takes the edited graph
  at an instant as a change or a correction, and a write never drops a version
  that is not valid at that instant; moving and ending a node are single calls
- [Things and device links](docs/things-and-device-links.md) — why links have
  their own endpoints, how periods are cut, and why a graph may hold a thing
  together with a device linked to it, and what readers must not count twice; a
  link is swapped (ended and restarted) in one write
- [asyncapi.json is only half generated](docs/asyncapi-is-half-generated.md) —
  the generator lives in its own module, emits an older spec version, and the
  committed file is a hand-made conversion
- [Not every device-type read passes the controller](docs/not-every-device-type-read-passes-the-controller.md) —
  two paths read or write device-types straight from the database, and one of
  them rewrites stored device-group criteria while doing so
- [A selectables criteria list is ANDed, and an empty one matches everything](docs/selectables-criteria-are-anded.md) —
  how a criteria list, several aspects inside one criterion and an unset field
  each narrow the answer, and the four ways that produces an empty result with
  no error
- [A concept owns a Get and a Set function](docs/a-concept-owns-a-function-pair.md) —
  created with the concept and renamed with it while the name is still the one
  the convention gave, why deleting a concept stopped working, and what the
  one-shot migration does with the functions it finds
- [The aspect filters need the startup migrations](docs/the-aspect-filters-need-the-startup-migrations.md) —
  two of the three convert a stored shape the code now depends on; an unmigrated
  database answers empty rather than failing
- [An aspect hierarchy has one aspect-class, assigned by its root](docs/one-aspect-class-per-hierarchy.md) —
  who may assign it, what inherits it, why the aspect-nodes are the queryable
  index, and the one rule that is not rechecked afterwards
- [A device-group may hold modified device ids](docs/a-device-group-holds-modified-device-ids.md) —
  a group member may carry a `$service_group_selection` modifier, what that means
  for every database lookup, and why permissions-v2 needs no help with it
- [The mirror only sees what bumps a last-update timestamp](docs/the-mirror-only-sees-what-bumps-a-last-update-timestamp.md) —
  which change starts a pull of a collection, which does not, and when a pull
  removes an entry the source no longer lists

Working in this repository:

- [Not every controller method checks permissions](docs/an-internal-controller-method-skips-permissions.md) —
  a method without a token reads straight from the database, so exposing one
  through an endpoint means adding the check
- [A request context carries the trace, not the cancellation](docs/a-request-context-carries-the-trace-not-the-cancellation.md) —
  why a client that hangs up does not abort a write, how sync handlers and
  background paths get their context, and the signatures that were rejected
- [The client cache is keyed by request and user](docs/the-client-cache-is-keyed-by-request-and-user.md) —
  what `WithCache` caches and for how long, why a new read method has to use
  `doCached`, and what an unvalidated token in the key gives away

- [Writing a startup migration](docs/writing-a-startup-migration.md) — whether it
  converts or creates decides the marker, the publishing and the startup cost,
  and why a mirror runs none of them
- [The test double and mongo disagree on `Limit: 0`](docs/testdb-and-mongo-disagree-on-limit-zero.md) —
  unbounded in one, the empty list in the other, so an internal caller that
  leaves it unset works against the database and silently does nothing in the
  mocked tests

- [Which tests break when a response gains a field](docs/tests-that-compare-whole-payloads.md) —
  the five packages that compare whole payloads, and the three shapes their
  expected values come in
- [Regenerating the REST docs rewrites a file you did not change](docs/regenerating-the-rest-docs.md) —
  `generated_permissions.go` comes back reordered and has to be reverted before
  committing
- [Running the container tests](docs/running-the-container-tests.md) — how the
  test environment signals readiness instead of sleeping, why packages can run in
  parallel, and how to run the suite on a rootless-Docker WSL machine
