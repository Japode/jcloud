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

### §JCT57 A volume's own name with - as _

Found adopting jcloud v0.13.0 in Viglet Cloud (cloud C190). `turing-demo` mounts
`turing_demo_model_cache` and `turing_demo_djl_cache` beside `turing_demo_store`. Under
`volume_name: "{name_}_{volume}"` the manifest volume would have to be named
`model_cache`, and a manifest volume name is a short name, so `_` is refused; named
`model-cache`, the template spells `turing_demo_model-cache`, which is not the volume.
Renaming a live volume is a data migration, so the two caches go undeclared.

Build it as a `{volume_}` word in `volume_name`, the volume's short name with `-` as
`_`, the same rule `{name_}` applies to the service. Viglet then writes
`{name_}_{volume_}`, and `model-cache` asks for `turing_demo_model_cache`.

Tests: `{name_}_{volume_}` spells `turing_demo_model_cache` for `turing-demo`'s
`model-cache`; `{volume}` and `{volume_}` together, or neither, is refused; the default
is unchanged.

### §JCT58 One variable's key spelled out

Found adopting jcloud v0.13.0 in Viglet Cloud (cloud C190). `turing-demo` runs the
Turing image, so its variable is `TURING_URL`, and Viglet sets it from
`VIGLET_TURING_DEMO_URL`. `env_key: "VIGLET_{var}"` spells `VIGLET_TURING_URL`, which is
the shared Turing's key, so agree reports the compose file as not reading it and the key
as outside the demo's prefix. No platform-wide template spells both: the demo reads a
product's variable under a prefix that is not the product's.

Build it as `key:` on one `env:` entry, the configuration key spelled out, used in place
of the `env_key` template for that variable. It is still held to the manifest's
`env_prefix` (JCT54's check), so the orphan scan still sees it. `key:` with `shared:` is
refused, since a shared key is its own name.

Tests: `key: VIGLET_TURING_DEMO_URL` on `TURING_URL` asks compose for
`${VIGLET_TURING_DEMO_URL` and `.env.example` for `VIGLET_TURING_DEMO_URL=`; a `key:`
outside the prefix is refused; `key:` beside `shared: true` is refused.

### §JCT59 The image variable is a known key

Found adopting jcloud v0.13.0 in Viglet Cloud (cloud C190). Viglet's
`docker/.env.example` carries `VIGLET_TURING_DEMO_IMAGE=`, so the demo can be pinned
apart from the shared Turing. It is the demo's `image_var` (`VIGLET_{NAME}_IMAGE`), and
agree's orphan scan reports it as "not declared by the manifest", because the keys it
counts as known are the variables and the hosts keys, never the image variable the
deploy pins.

Count `prof.ImageVarOf(m)` as a known key in `orphanEnvKeys` when the manifest has an
image and no `build:`. A template that carries it is stating where the image is pinned;
it is not an invitation to set a key nobody reads.

Tests: `PASTE_IMAGE=` in `.env.example` is not an orphan for the fixture; under `build:`
it still is.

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
