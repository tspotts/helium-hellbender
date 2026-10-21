# Host Finder

A single-user CLI that aggregates host and server metadata from several sources into a local cache, so a Linux sysadmin can search for a host and ssh to it without knowing its FQDN.

## Language

**Host**:
A server the admin can ssh to: the merge of every Observation that refers to the same machine, with a display name, aliases, addresses and metadata.
_Avoid_: Server, node, machine, system

**FQDN**:
A Host's fully qualified domain name, used as its display name when any Source knows one. A name from Chef or an inventory outranks one a Source derives itself, such as GCP's internal DNS name. Connect prefers it over the Host's IP addresses.
_Avoid_: Hostname, display name

**Source**:
An external place that knows about hosts (GCP, Ansible inventory, Chef, a text file).
_Avoid_: Provider, backend, inventory

**Sync**:
The explicit act of pulling hosts from every Source into the Cache.
_Avoid_: Refresh, import, update

**Cache**:
The local store of Hosts that search reads. Search never queries a Source directly.
_Avoid_: Database, index, inventory

**Search**:
Finding Hosts in the Cache by free-text query over names, addresses and metadata.
_Avoid_: Lookup, query, find

**Connect**:
Starting an ssh session to a chosen Host.
_Avoid_: Login, jump

**Stale**:
A Scope whose data in the Cache is older than its staleness threshold, whose last Sync failed or was partial, or whose Source's Exclusion has changed since it was synced.
_Avoid_: Expired, outdated

**Due**:
A Scope a background Sync should fetch now: it is Stale and not within its retry backoff after a recent failure, or it has never been cached. A Scope that was never cached is Due but not Stale.
_Avoid_: Pending, expired

**Observation**:
One Source's record of a Host, tagged with its Source and Scope. Observations are the Cache's source of truth; Hosts are derived from them.
_Avoid_: Record, entry, row

**Exclusion**:
A Source's list of name patterns. An Observation whose name matches one is dropped during Sync and never reaches the Cache. It applies to that Source only, so the Host can still appear through another Source's Observation.
_Avoid_: Filter, blacklist, ignore list

**Scope**:
The unit a Sync replaces or retains as a whole: one GCP project, one inventory file, or one Chef server. Each Scope has its own status.
_Avoid_: Partition, namespace, shard

**Sync duration**:
How long a Scope's most recent fetch took, whether it succeeded, partly succeeded or failed. It covers the Source fetch only, not writing to the Cache. A Scope that a Sync did not fetch keeps its previous Sync duration.
_Avoid_: Latency, elapsed time
