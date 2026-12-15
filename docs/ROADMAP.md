# Roadmap (active backlog)

## Block A

## Block B — A second platform: jcloud checks a tree that is not the Japode one

- 📋 **JCT53** (deps: —) **agree derives every volume as <name>-<volume>, so a platform whose volumes are named turing_store cannot agree** — Renaming a live volume is a data migration, and leaving volumes: out switches the check off, so Viglet Cloud cannot state what it mounts. → §JCT53
- 📋 **JCT54** (deps: —) **Under one env_prefix shared by every product, each manifest reads the other products' and the platform's keys as orphans** — Viglet Cloud sets TURING_URL from VIGLET_TURING_URL, so VIGLET_ is its only workable prefix and agree refuses all three manifests. → §JCT54
- 📋 **JCT55** (deps: —) **One gate: covers a route and its client copies alike, so gated silos beside an ungated shared instance cannot agree** — Viglet Cloud gates each client copy through /_client_gate and leaves the shared Turing open to every signed-in user, which no manifest can state. → §JCT55

## Block C — The product page: jcloud on japode.com/jcloud/

## Block D — What jcloud prints: a report a reader can act on

## Block E — Watching the server: jcloud reads the running machine on its own

- ⏳ **JCT23** (deps: cloud C190) **survey holds a server only to its services; the timers, modes and firewall it needs are asserted in hand-written bash** — a manifest's declared backup implying its own timer, once a manifest can say it runs one. → §JCT23
- 📋 **JCT29** (deps: JCT21 ✅, JCT24 ✅, JCT25 ✅, JCT28 ✅, cloud C190) **Viglet Cloud's server is watched by nothing that reads it against what its own tree declares** — Adopting it with only jcloud.yml and manifests, no Viglet bash, is the proof the watch is transparent to a platform. → §JCT29
- 📋 **JCT52** (deps: —) **A host needs an apt library the deploy's tools load, and jcloud.yml can declare only commands on PATH** — libatomic1 was installed by hand for the Actions runners; the next server lacks it and survey never says so. → §JCT52

## Block F — Moving a service: one archive carries it to an empty server

## Done when — Block B

- **jcloud agree passes on Viglet Cloud** Viglet Cloud carries a jcloud.yml and
  manifests for Turing, Shio and Dumont, and the check runs green there in jcloud CI
  while the Japode platform stays green unchanged.

## Done when — Block C

- **japode.com/jcloud/ is live in both languages** The Pages deploy from site.yml serves
  /jcloud/ and /jcloud/pt/, every transcript on it was captured from a released jcloud,
  and the README links to it.

## Done when — JCT10

- **jcloud CI runs the contract tests against both platform trees** ci.yml checks out
  Japode/cloud and openviglet/cloud with a read token and hands both to ci/check.sh.

## Done when — Block E

- **Both platforms are watched by jcloud alone** Japode and Viglet Cloud each run the
  shipped timer on the server, every finding reaches an issue, and neither carries bash
  that collects or asserts host facts.

## Done when — JCT23

- **A manifest that opts in implies its backup timer under host.backup_timer** A test
  reads a jcloud.yml with backup_timer and an opted-in manifest and survey reports that
  timer when inactive.

## Non-goals

- **A repair the watch runs on its own** A repair that writes to the server has to argue
  why it is not a deploy (JC96); a timer firing it unattended would skip that argument.
- **An alert channel beyond the one webhook the platform configures** The owner decided
  jcloud healthwatch posts its DOWN and UP lines to ALERT_WEBHOOK_URL (JCT46), so a
  platform with no bash still gets told. Routing, escalation, other channels and a
  second sender stay out; the survey watch templates still alert with the platform's own
  token (JCT28).
