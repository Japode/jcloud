# Improvements

## Block A

## Block B — A second platform: jcloud checks a tree that is not the Japode one

### §JCT10 A second platform in the contract tests

The harness landed: platform_test.go reads JCLOUD_PLATFORM as a list, runs every
TestCommitted test once per tree through that tree's jcloud.yml, keeps the tests about
Japode's own scripts to a tree with no jcloud.yml, and ci/check.sh mounts each tree in
`JCLOUD_PLATFORM=../cloud:../../viglet/cloud` and skips an absent one.

What is left is jcloud's own CI. .github/workflows/ci.yml checks out no platform, so
there every contract test skips. Japode/cloud and openviglet/cloud are both private, so
checking them out needs a read-only token as a repository secret (a fine-grained PAT
with contents:read on the two, or a GitHub App installed on both orgs). With it, ci.yml
gains two `actions/checkout` steps into sibling paths and passes their list to
ci/check.sh. Which credential, and who owns it, is the user's decision.

Before Viglet Cloud's tree is useful there it needs its own adoption, filed in its own
roadmap: a jcloud.yml, manifests for turing, shio and dumont, its check script writing
.deploy-state/nginx-T.txt and .deploy-state/compose-config.json (platform_test.go names
them), and JCT18 and JCT20 shipped here. Until it carries a jcloud.yml it is read as the
Japode layout and fails the Japode-script tests, which is the right answer for a tree
that has not said what it is.

### §JCT19 One compose path: the model

Since JCT4, `agree --compose` reads the model `docker compose --profile '*' config
--no-interpolate --format json` prints, and without it falls back to agreeCompose and
agreeNeeds over services/<name>/docker-compose.yml as text (compose_model.go). The
Japode platform's scripts/check-jcloud.sh passes only `--adapted`, so its services still
go through the substring path, which passes on a commented-out line.

Measured on 2026-11-10: the model built from the top-level docker-compose.yml plus every
services/*/docker-compose.yml, joined with `-f` the way scripts/deploy.sh joins them,
agrees for all three Japode services and both their databases. So the change is in the
platform's script: build that model into .deploy-state/compose-config.json (the path
platform_test.go reads) and pass it with `--compose`. jcloud then reports an absent
model the way it reports absent routes ("not supplied, so unchecked"), and the textual
compose and needs checks are deleted, leaving one code path.

The same script edit passes `-e GITHUB_ACTIONS` to go_run's `docker run`. Since JCT17
jcloud prints annotations only when that variable is "true", and the container starts
without it, so the platform's CI loses them at the first pin bump past JCT17 unless it
is passed through.

The two repositories land in order: the platform script first, then the jcloud release
that drops the fallback, or the platform's CI turns red on a model it never built.

### §JCT54 How a key is spelled, apart from which keys are mine

Found adopting jcloud in Viglet Cloud (cloud C190). Viglet's compose sets a product's
own variable from `.env` under one platform prefix: `TURING_URL: ${VIGLET_TURING_URL}`,
`SHIO_URL: ${VIGLET_SHIO_URL}`. jcloud spells a key as `env_prefix` plus the variable,
so the only prefix that makes `TURING_URL` read `VIGLET_TURING_URL` is `VIGLET_`. The
orphan scan then reads every `VIGLET_*` key as that manifest's: the other products' URLs
and the platform's own `VIGLET_BACKUP_*`, `VIGLET_RESTIC_*` and `VIGLET_CLIENT_*`, about
fifteen refusals on each of the three manifests.

The spelling of a key and the keys a service owns are two facts in one field. Split
them: a `jcloud.yml` key `env_key:`, a template over `{prefix}` and `{var}` (the
variable's own name), absent `{prefix}{var}` as today. Viglet sets `VIGLET_{var}` and
keeps `env_prefix: VIGLET_TURING_`, so `TURING_URL` reads `VIGLET_TURING_URL`, and the
orphan scan, still scoped to `VIGLET_TURING_`, never sees another product's key. A
shared variable stays its bare name.

Tests: the default spells `PASTE_SITE_URL` as today; `VIGLET_{var}` with prefix
`VIGLET_TURING_` asks the compose model for `${VIGLET_TURING_URL}` and `.env.example`
for `VIGLET_TURING_URL=`; `VIGLET_SHIO_URL=` is not turing's orphan; a declared variable
whose templated key falls outside its own prefix is refused, since the scan could never
see it.

### §JCT55 A gate for the client copies alone

Found adopting jcloud in Viglet Cloud (cloud C190). Each client copy of a product
(`instances:`, JCT9) is reached through the platform's own gate, `auth_request
/_client_gate`, which admits only that client's members; the shared instance at
`turing.viglet.cloud` runs none, since every signed-in user may reach it. A manifest
states one `gate:` per route, and `agreeInstances` holds the copies to that same route,
so one of the two is always reported: without `gate:` every copy is "gated and the
manifest states no gate", and with it the shared route is "open to anyone".

Build it as `instances.gate:`, the URI each copy's route sends its subrequest to,
compared both ways for the copies exactly as JCT18 compares the route's own; the route's
`gate:` then speaks only for the hosts the manifest lists. Absent, a copy is held to the
route's gate as today, so a platform whose copies and main instance are gated alike
writes nothing new.

Tests: route ungated and `instances.gate: /_client_gate` agree with Viglet's
`docker/clients.nginx.conf`; a copy missing the gate is "open to anyone"; a copy gated
through a different URI is named with both; no `instances.gate:` keeps today's report.

### §JCT56 Top-level compose files the platform names

Found shipping JCT53: `JCLOUD_PLATFORM=../cloud:../../viglet/cloud bash ci/check.sh`
fails `TestAddonsAndTheEdgeAreDeclaredAndNotStrangers` on the Viglet checkout with `open
docker-compose.yml: no such file or directory`. Viglet Cloud keeps its compose files
under `docker/` (`docker/docker-compose.yml` plus `docker-compose.clients.yml`), and
`jcloud.yml` cannot say so: `survey.go`, `export.go`, `export_data.go`,
`export_certs.go`, `install.go`, `jobs.go` and `job_deploy.go` each join `root` with the
literal `docker-compose.yml`.

Build it as a `jcloud.yml` key, `compose:`, a list of the top-level compose files in the
order `docker compose -f` takes them. Absent, it is `[docker-compose.yml]`. Every reader
of the edge compose asks the profile for that list: survey's declared containers, export
and install's edge and volume names, and the `-f` arguments jobs and deploy pass. A
second file is read as an overlay (its services join, its keys win), not as a separate
platform.

Tests: the default still reads the root file; `compose: [docker/docker-compose.yml,
docker/docker-compose.clients.yml]` declares a service only the second file holds; a
listed file that does not exist is named in the error; the platform contract test passes
on both checkouts.

## Block C — The product page: jcloud on japode.com/jcloud/

## Block D — What jcloud prints: a report a reader can act on

## Block E — Watching the server: jcloud reads the running machine on its own

### §JCT23 The host, declared in jcloud.yml

`jcloud.yml`'s `host:` key shipped (host.go): timers that must be active, path modes and
owners, a firewall, read by `observe` and compared by `survey`. What is left is the
sentence that a manifest whose backup is declared implies its own timer, so the common
case is written once.

It was not built because nothing in a manifest says a service runs a backup unit of its
own. Viglet Cloud names `viglet-fesprojetos-backup` and `viglet-trabalharei-backup`, but
Turing's data is copied by the stack-wide `viglet-postgres-backup`, and Japode has only
stack-wide timers. Deriving one timer per manifest with a volume would report timers
that were never meant to exist.

Build it as `host.backup_timer: "<prefix>{name}-backup"`, applied only to the manifests
that opt in. Which manifest field opts in is the choice still open: a new `backup: own`,
or reading it off what Viglet's manifests say once C190 has written them. Decide against
those manifests, not before.

Once this lands, Japode's `survey-server.sh` can shrink to `ssh … jcloud observe`, with
its timers, mode and firewall moved into its `jcloud.yml`. That switch is filed in the
cloud repo, not here.

### §JCT29 Viglet Cloud, watched without a collector of its own

The proof that the watch is transparent is a platform adopting it without writing a
collector. Viglet Cloud is that platform: nginx rather than Caddy, client silos
instanced per key, and its own timers for backups, the crawl and `configure-realm`.

Adoption is the files C190 already names (`jcloud.yml`, manifests for Turing, Shio,
Dumont and the silos, `env_example: docker/.env.example` in `jcloud.yml`, no root copy),
plus a `host:` key for its timers, disk and certificates, plus the JCT28 timer installed
on the server. Nothing Viglet-specific is written in bash.

Anything that adoption has to work around is filed here as its own line, the way JCT21
was.

### §JCT52 Apt packages a host declares

Found 2026-12-04 on Japode Cloud's server, which also runs Jogarei's self-hosted GitHub
Actions runners (user `jogarei-runner`, label `jogarei`). The Site workflow's deploy job
runs `actions/setup-node@v4` on the host; the Node 26 it downloads is linked against
`libatomic.so.1`, which Ubuntu 24.04 minimal does not ship, so every step died with
"node: error while loading shared libraries: libatomic.so.1" (run 47336346109). The fix
was `apt-get install -y libatomic1`, done by hand over SSH as root: nothing declares it,
so the next server built from jcloud.yml (`host apply`) lacks it again and `survey`
never says so.

`host.requires` cannot carry it: it names commands checked on PATH (docker, compose,
rsync, git), and a shared library is no command.

Do: a `host.packages` list in jcloud.yml, each an apt package with an optional `why` (`-
{name: libatomic1, why: Node from actions/setup-node needs it}`). `host apply` installs
the missing ones with `apt-get install -y --no-install-recommends`, after one `apt-get
update`; `observe` reads `dpkg-query -W -f '${Status}'` for each, and `survey` reports a
missing one with a stable code (`host.package-missing`). Then Japode/cloud declares
libatomic1 there with that why.

## Block F — Moving a service: one archive carries it to an empty server
