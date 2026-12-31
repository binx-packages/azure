# azure

Microsoft's cloud from [BinX](https://binx-lang.org), written in BinX: finding credentials where Microsoft's own libraries do, keeping their tokens fresh, and using blob storage, queues, the secrets of Key Vault, and any other service.

```
import azure

fn main() -> ! {
  let session = azure.session()                         // the credentials of this computer or server
  let menus = session.storage("montrealshop")?.blobs().container("menus")

  menus.blob("carte.pdf")?.upload().content_type("application/pdf").send_file("carte.pdf")
  print(menus.blob("bonjour.txt")?.text())

  let password = session.vault("montreal-shop")?.get("database")?.value.reveal()
}
```

**It hasn't been tried against the real Azure yet.** It was written from Microsoft's public documentation, and its signatures are compared with those of Microsoft's library for Go. Blobs, queues, tables and signed addresses work with [Azurite](#tests), Microsoft's own emulator; the rest of its tests talk to pretend servers. If something behaves differently with a real account, please open an issue.

## Contents

- [Compared with Go and Rust](#compared-with-go-and-rust)
- [Installing](#installing)
- [Sessions](#sessions)
- [Where credentials come from](#where-credentials-come-from)
- [Applications](#applications) and [people](#people)
- [Tokens](#tokens)
- [Storage accounts](#storage-accounts)
- [Blobs](#blobs): [uploads](#uploads), [downloads](#downloads), [conditions](#conditions), [lists](#lists), [copies](#copies), [leases](#leases)
- [Signed addresses](#signed-addresses)
- [Queues](#queues)
- [Key Vault](#key-vault)
- [Any other service](#any-other-service) and [long work](#long-work)
- [Failures](#failures) and [trying again](#trying-again)
- [What strangers can't do](#what-strangers-cant-do)
- [Tracing](#tracing)
- [Settings](#settings)
- [Limits](#limits)
- [Speed](#speed)
- [Tests](#tests)

## Compared with Go and Rust

Go's column is `azidentity` 1.15, `azcore` 1.23, `azblob` 1.8, `azqueue` 1.0 and `azsecrets`; Rust's is `azure_identity` 1.0, `azure_core` 1.1, `azure_storage_blob` 1.1 and `azure_storage_queue` 1.1. As of December 2026.

| | azure | Go | Rust |
|---|---|---|---|
| **Credentials** | | | |
| Secret, certificate, signed proof | yes | yes | yes |
| Workload identity (Kubernetes), Azure Pipelines | yes | yes | yes |
| GitHub Actions | yes | with a function of yours | with a type of yours |
| Managed identity: virtual machines, App Service, Container Apps | yes | yes | yes |
| ... Azure Arc, Machine Learning, Cloud Shell | yes | yes | not in its documentation |
| ... Service Fabric | [no](#limits) | yes | not in its documentation |
| `az`, `azd` | yes | yes | yes |
| Azure PowerShell | yes | yes | no |
| A chain that looks in all these places, and can be restricted | yes | yes | only the developer's tools |
| A person with a code on another device | yes | yes | no |
| In the name of a person who called you | yes | yes | no |
| A person in a browser window | package `oauth` | yes | no |
| Tokens kept on the disk | [no](#limits) | yes | no |
| Public, US government, China and your own clouds | yes | yes | yes |
| **Storage** | | | |
| Shared Key (the account's key), connection strings | yes | yes | no |
| Upload and download in parts, several at once | yes | yes | yes |
| ... checked with MD5 by itself | yes | no | no |
| Append blobs, page blobs, blocks | yes | yes | yes |
| Conditions, metadata, tags, tiers, snapshots, versions, leases | yes | yes | yes |
| Copy, inside and between accounts | yes | yes | yes |
| Many blobs in one call (delete, tier) | yes | yes | no |
| Signed addresses with the key | yes | yes | no |
| ... with a user delegation key | yes | yes | gives the key, doesn't sign |
| Queues | yes | yes | yes |
| Questions in SQL to one blob | [no](#limits) | no | no |
| **Secrets** | | | |
| Get, set, list, versions, delete, recover, backup | yes | yes | in `azure_security_keyvault_secrets` |
| A value that can't be printed by mistake | yes | no | not looked at |
| **Calls** | | | |
| Backoff with chance, `Retry-After` | yes | yes | yes |
| Budgets and breakers | yes | no | no |
| Long-running operations | yes | yes | yes |
| Any other service | yes | yes | yes |

## Installing

```sh
binx add github.com/binx-packages/azure
```

It reaches the network, files (certificates, tokens, uploads and downloads), the environment, and three programs (`az`, `azd` and PowerShell, only when the chain gets to them). `binx.json` has to allow it:

```json
"permissions": {
  "azure": ["network", "files", "environment", "programs"],
  "xml": ["files"]
}
```

## Sessions

A session is credentials with their fresh tokens. Make one when the program starts: every process can use it, copies are cheap, and they share the tokens.

| Function | Gives |
|---|---|
| `azure.session()` | The credentials of this computer or server (see below). `Unauthorized` when there are none: a program without them fails when it starts. |
| `azure.session_with(settings)` | The same with [settings](#settings). |
| `azure.session_as(app, settings)` | As an [application](#applications). |
| `azure.session_on_azure(azure.SystemAssigned, settings)` | As the Azure machine that this runs on, and only that. Or `azure.ByClientId(id)`, `azure.ByObjectId(id)`, `azure.ByResourceId(id)`. |
| `azure.session_with_tool(azure.AzureCli, settings)` | As whoever signed in with `az`, `azd` (`azure.AzureDeveloperCli`) or PowerShell (`azure.AzurePowerShell`). |
| `azure.session_for_user(app, token, settings)` | In the name of a [person](#people) who called you. |
| `azure.session_on_device(app, show, settings)` | A [person](#people) with a browser somewhere else. |
| `azure.session_with_refresh_token(app, token, settings)` | That person again, another day. |
| `azure.session_with_token(text, settings)` | A token that you have. It goes to every service you call. |
| `azure.session_from_function(make, settings)` | Tokens from a function of yours, called when a new one is needed. |
| `azure.session_from_source(own, settings)` | A type of yours that implements `azure.Source`. |
| `azure.session_from_first(sessions, settings)` | The first of these that gets a token: an order of your own. |
| `azure.session_without_credentials(settings)` | Nobody, for what everybody may read. |

| On a session | |
|---|---|
| `s.storage("montrealshop")` | A [storage account](#storage-accounts). |
| `s.vault("montreal-shop")`, `azure.vault_at(s, address)` | A [vault](#key-vault). |
| `s.service(api)`, `s.service_at(api, address)` | [Any other service](#any-other-service). |
| `s.token(api)`, `s.token_for(scope)`, `s.token_in(scope, tenant)` | A [token](#tokens) that's good now. |
| `s.headers(api)` | The headers for a client of another kind. Ask before each request. |
| `s.kind()` | Which credentials they are: `azure.ManagedIdentity`... |
| `s.with_retries(policy)`, `s.traced(start, end)` | The same session with something else. |
| `s.close()` | Ends the process that keeps the tokens. Only for a program that makes many sessions. |

## Where credentials come from

`azure.session()` looks in Microsoft's order, and stays with the first that gives a token:

1. **Variables**: `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, and `AZURE_CLIENT_SECRET` or `AZURE_CLIENT_CERTIFICATE_PATH`.
2. **Kubernetes** with workload identity: `AZURE_FEDERATED_TOKEN_FILE`, with the first two.
3. **The machine's identity**: virtual machines, Container Instances and Batch (`169.254.169.254`), App Service, Functions, Container Apps, Azure Arc, Machine Learning and Cloud Shell.
4. **`az login`**, 5. **`azd auth login`**, 6. **`Connect-AzAccount`** in PowerShell.

An application whose secret is wrong is a failure, not a silent step to the next: a server never becomes somebody else because of a typing mistake.

**Say where to look on a server.** `AZURE_TOKEN_CREDENTIALS=prod` looks only in the first three, `dev` only in the last three, and one name, like `ManagedIdentityCredential`, only there. In the program:

```
let session = azure.session_with(azure.Settings(credentials: [azure.ManagedIdentity, azure.AzureCli]))
```

`AZURE_AUTHORITY_HOST` says where to sign in, as in Microsoft's libraries. It has to be https.

## Applications

An application is registered in Entra ID, and proves who it is in one of these ways:

```
let app = azure.app_with_secret(tenant, client, env.get("SHOP_SECRET") ?? "")
let session = azure.session_as(app, azure.Settings())
```

| Function | Proof |
|---|---|
| `azure.app_with_secret(tenant, client, secret)` | A secret |
| `azure.app_with_certificate(tenant, client, pem)` | A certificate and its RSA key, as PEM. Safer: the key never travels |
| `azure.app_with_certificate_file(tenant, client, file)` | The same from a file |
| `azure.app_with_proof(tenant, client, make)` | What somebody else signs, from a function of yours |
| `azure.app_on_kubernetes(tenant, client, file)` | The file that Kubernetes writes. It's read again each time |
| `azure.app_in_pipelines(tenant, client, connection, settings)` | A job of Azure Pipelines |
| `azure.app_on_github(tenant, client, settings)` | A job of GitHub Actions with `id-token: write` |
| `azure.app_for_people(tenant, client)` | None: a program on people's own computers |

## People

A service that calls the next one in the name of the person who called it:

```
let hers = azure.session_for_user(app, token, azure.Settings())
let r = hers.service(azure.MicrosoftGraph)?.request(azure.Get, "/v1.0/me").send()
```

Check that token before (package [jwt](https://github.com/binx-packages/jwt)), and make one session for each person.

A program without a browser:

```
let app = azure.app_for_people("organizations", client)
let session = azure.session_on_device(app, fn(code) { print(code.message) }, azure.Settings())
```

`Settings(on_refresh_token: save)` gives each new refresh token to a function of yours. Keep it like a password. `azure.needs_login(e)` is true when the person has to sign in again.

## Tokens

You rarely see them: each call gets a good one. They're renewed 5 minutes before their end, or at half of their life when they live more than two hours, while everybody goes on with the old one. **However many processes ask, Azure is asked once.** One that Azure doesn't take any more (401) is replaced at once.

For a database, the token is the password:

```
let password = session.token(azure.OpenSourceDatabase)?.text
```

Printing a token or putting it in JSON doesn't compile, and `dump` hides it. Only its `text` gives it, and `expires_at` says until when.

## Storage accounts

```
let storage = session.storage("montrealshop")                                    // the best: no key to keep
let storage = azure.connect(env.get("SHOP_STORAGE") ?? "", azure.Settings())     // a connection string
let storage = azure.storage_with_key("montrealshop", key, azure.Settings())
```

| | |
|---|---|
| `storage.blobs()`, `storage.queues()` | Its blobs and its queues |
| `storage.service(azure.InTables)`, `azure.InFiles` | Calls to its tables and its files, signed |
| `storage.at(azure.InBlobs, address)` | Another address: a private one, or an emulator |
| `storage.signature(grant, kept, levels)` | A signature for the whole account (needs its key) |

`azure.blob_at(address, settings)`, `azure.container_at(address, settings)` and `azure.queue_at(address, settings)` take a whole address with its signature, and need no session.

`UseDevelopmentStorage=true` as the connection string is Azurite, the emulator, on this computer.

Tables have no functions of their own. Their calls are signed, and take and give JSON:

```
let tables = storage.service(azure.InTables)
let _ = tables.request(azure.Post, "/orders").json(order).send()
let back: Order = tables.get("/orders(PartitionKey='laval',RowKey='1042')")
```

## Blobs

```
let menus = storage.blobs().container("menus")
let brunch = menus.blob("hiver/brunch.txt")

let _ = menus.ensure()                              // creates it when it isn't there
let _ = brunch.put_text("Crêpes 12.50 $")
print(brunch.text())
brunch.delete()
```

| On a blob | |
|---|---|
| `put(bytes)`, `put_text(text)`, `upload()` | [Sends it](#uploads) |
| `bytes()`, `text()`, `save(path)`, `download()` | [Gets it](#downloads) |
| `properties()`, `exists()` | Size, type, times, tier, etag, metadata, lease, copy... |
| `set_content(content)`, `set_metadata(map)`, `tags()`, `set_tags(map)` | What's said about it. `azure.Content(type: "text/html", cache: "max-age=60")` |
| `set_tier(azure.Cool)`, `set_tier_with(azure.Hot, azure.High)` | What it costs, and how soon it comes back from the archive |
| `take_snapshot()`, `take_snapshot_with(metadata)`, `at_snapshot(moment)`, `at_version(id)` | It as it was |
| `delete()`, `delete_with_snapshots()`, `delete_snapshots()`, `undelete()`, `delete_forever()` | |
| `expire_in(seconds)` | Only for accounts with folders |
| `keep_until(moment, locked)`, `stop_keeping()`, `set_legal_hold(on)` | Nobody can change or delete it. **Locked can't be undone** |
| `with_own_key(key)`, `with_scope(name)` | Encrypted with a key of yours (32 bytes), which Azure doesn't keep, or with an encryption scope |
| `address()`, `signed_address(grant)` | Its address, and one that [opens it](#signed-addresses) |

| On a container | |
|---|---|
| `create()`, `create_with(metadata, access)`, `ensure()`, `delete()`, `undelete(version)` | Private unless you say `azure.PublicBlobs` or `azure.PublicContainer` |
| `properties()`, `exists()`, `set_metadata(map)` | |
| `list()` | Its [blobs](#lists) |
| `policies()`, `set_policies(all, access)` | Up to 5 named rules for [signed addresses](#signed-addresses) |

| On `storage.blobs()` | |
|---|---|
| `container(name)`, `containers()` | One, or [all](#lists) |
| `find_by_tags("\"city\" = 'Laval'")` | Blobs of the whole account by their tags |
| `delete_all(blobs)`, `set_tier_of_all(blobs, tier)` | Up to 256 in one call, with an `Outcome` for each |
| `settings()`, `set_settings(s)` | Which web pages may ask (`Cors`), days that deleted blobs are kept, the web site, logs. Only what you give is changed |
| `secondary()`, `statistics()` | The copy in the other region, only to read |
| `info()` | The kind of account |

**Append blobs**, which only grow: `let log = blob.appending()`, then `create()`, `append(data)`, `append_at(position, data)`, `append_address(...)`, `at_most(bytes)`, `seal()`. **Page blobs**, written anywhere, 512 bytes at a time: `let disk = blob.paging()`, then `create(size)`, `write(first, data)`, `write_address(...)`, `clear(first, count)`, `ranges()`, `changes_since(snapshot)`, `resize(size)`, `set_sequence(n)`, `next_sequence()`, `copy_changes_from(address)`, with `if_sequence_is(n)`, `if_sequence_below(n)` or `if_sequence_at_most(n)` before a write.

### Uploads

```
let sent = (
  menus
  .blob("hiver/carte.pdf")?
  .upload()
  .content_type("application/pdf")
  .metadata({"city": "montreal"})
  .send_file("carte.pdf")
)
```

A large one goes in blocks of 8 MB, four at once: that much is in memory, whatever the size of the file. Nobody sees the blob before the last block is there. Each part travels with its MD5, and Azure refuses one that arrived differently. A file that changes while it's read is a failure, not a mixture.

| | |
|---|---|
| `send(bytes)`, `send_text(text)`, `send_file(path)` | From memory, or a file |
| `send_pieces(next)` | From a function that gives the next piece, `none` at the end |
| `send_address(address)` | Azure gets it from another address by itself |
| `content_type(text)`, `content(about)`, `metadata(map)`, `tags(map)`, `tier(tier)`, `keep_until(moment, locked)` | What goes with it |
| `if_new()` | `Conflict` when it's there already |
| `block_size(bytes)`, `at_once(n)` | 8 MB and 4 |
| `without_checksum()` | No MD5: [quicker](#speed), and TLS still notices changes on the way |
| `progress(tell)` | How much arrived, and of how much |

To send blocks yourself, maybe from several programs: `blob.blocks()` has `stage(id, data)`, `stage_address(...)` and `list()`, and `upload().commit(ids)` puts them together.

### Downloads

```
let about = blob.save("carte.pdf")                         // through a second file: a whole one or none
let small = blob.bytes()                                   // in memory
let _ = blob.download().each_part(send_on)                 // `fn send_on(part: Bytes) -> !` gets each
let first = blob.download().range(0, 1_000).bytes()
```

It comes in pieces of 4 MB, four at once, given in their order. Azure sends the MD5 of each, and one that's wrong is asked for again. **All pieces are of the same version**: when somebody changes the blob meanwhile, it's a `Conflict`.

`range(first, count)`, `piece_size(bytes)` (above 4 MB there's no checksum), `at_once(n)` and `progress(tell)` change how. `bytes()` and `text()` have the whole blob in memory; for a large one, use `save` or `each_part`.

### Conditions

```
let seen = blob.properties()
let _ = blob.if_match(seen.etag).put_text(changed) catch Conflict {
  print("somebody else changed it first")
  return
}
```

`if_match(etag)`, `if_none_match(etag)`, `if_new()`, `if_exists()`, `if_modified_since(moment)`, `if_unmodified_since(moment)`, `if_tags(question)` and `with_lease(id)` give the same blob with a condition for every call. `azure.is_unchanged(e)` recognizes "it's still the same" after `if_none_match`.

### Lists

```
var pages = menus.list().prefix("hiver/").include([azure.WithMetadata, azure.WithTags])
while true {
  let page = pages.next()
  match page {
    some(p) -> {
      for b in p.blobs {
        print("{b.name}: {b.properties.size} bytes")
      }
    }
    none -> break
  }
}
```

| | |
|---|---|
| `first(n)` | The first blobs as a list, for a small container |
| `prefix(text)`, `from_name(name)` | Names that begin so, and from this one on |
| `by_folder()` | Only one level: `p.folders` has the names of the folders |
| `include(extras)` | `WithMetadata`, `WithTags`, `WithSnapshots`, `WithVersions`, `WithDeleted`, `WithDeletedVersions`, `WithCopies`, `WithUnfinished`, `WithRetention`, `WithLegalHolds` |
| `page_size(n)` | Up to 5,000 |
| `mark()`, `starting_at(mark)` | Where the next page begins, to go on later or in another program |
| `at_most(pages)` | Ends a list that never does (100,000) |

`blobs().containers()`, `find_by_tags`, `queues().list()` and the lists of a vault work the same way. Containers and queues have `with_metadata()`, and containers `include_deleted()` and `include_system()` (`$web`, `$logs`).

For a list of [any other service](#any-other-service), `service.pages(path)` gives each page as a type of yours with `next()`, or its things with `next_items("value")`.

### Copies

```
let _ = there.copy_of(here)?.start()      // Azure copies meanwhile
let done = there.wait_for_copy(600_000)
```

`copy_of(blob)` signs the source's address for a day when Azure needs that. `copy_from(address)` takes any address. `now()` instead of `start()` waits for the answer, up to 256 MB. `metadata`, `tags`, `tier`, `hurry` and `if_source_match`, `if_source_modified_since`, `if_source_unmodified_since` change it; `copy_state()` and `stop_copy(id)` follow it.

### Leases

```
let lease = blob.take_lease(30)           // 15 to 60 seconds, -1 without an end
let _ = blob.with_lease(lease.id).put_text("only me")
lease.renew()
lease.release()
```

Until its end, others get a `Conflict`. `lease.change()` gives it another id, `break_lease(seconds)` ends somebody else's, and `lease(id)` goes on with one that you know. Containers have them too.

## Signed addresses

An address that opens something for a while, without an account ("shared access signature"):

```
let grant = azure.grant([azure.CanRead], 3_600)
let address = menus.blob("carte.pdf")?.signed_address(grant)
```

With a session, it's signed with a key that Azure gives for a few hours and that is kept meanwhile (user delegation). With the account's key, it's made here. [examples/share.bx](examples/share.bx) has more.

- **Whoever has the address has the right**, and it can't be taken back alone. So it's for https only, and for at most 7 days (`longest_grant_seconds`).
- `from(moment)`, `only_from("203.0.113.5")`, `shown_as(type, disposition)`, `shown_with(cache, encoding, language)`, `with_scope(name)`, `with_correlation_id(id)` and `over_http_too()` say more.
- **To take addresses back**, make them with a policy: `container.set_policies([azure.Policy("visitors", [azure.CanRead], ends: evening)], azure.Private)`, then `azure.grant_by_policy("visitors")`. Without the policy, they're closed. That needs the account's key.
- Rights: `CanRead`, `CanAdd`, `CanCreate`, `CanWrite`, `CanDelete`, `CanDeleteVersions`, `CanDeleteForever`, `CanList`, `CanTag`, `CanFindByTags`, `CanMove`, `CanExecute`, `CanSetPolicy`; for queues `CanRead`, `CanAdd`, `CanUpdate`, `CanProcess`. One that doesn't exist there is `Invalid`.

## Queues

```
let orders = storage.queues().queue("commandes")
let _ = orders.send("1042")

for m in orders.receive(16, 30) {          // up to 16, hidden from the others for 30 seconds
  work(m.text)
  m.delete()
}
```

What isn't deleted in time comes back, and `m.tries` says how often it did: put aside one that nobody can handle. `m.extend(seconds)` takes more time, and gives the message to go on with; `m.update(text, seconds)` changes it too.

| | |
|---|---|
| `send(text)`, `send_with(text, azure.Sending(delay_seconds: 60, life_seconds: -1))` | At most 64 KB. **Sent once**: after no answer it may have arrived. `Sending(repeat: true)` tries again |
| `receive(most, hidden_seconds)`, `peek(most)`, `clear()` | Up to 32. `peek` hides nothing |
| `message(id, receipt)` | One that another program received |
| `in_base64()` | Messages travel in base64, as Azure Functions expects |
| `create()`, `create_with(metadata)`, `delete()`, `exists()`, `properties()`, `set_metadata(map)`, `policies()`, `set_policies(all)`, `signed_address(grant)` | The queue itself |
| `queues().list()`, `settings()`, `set_settings(s)`, `statistics()` | All of them |

## Key Vault

```
let vault = session.vault("montreal-shop")
let password = vault.get("database")?.value
connect(password.reveal())
```

**A value never shows by mistake**: printing a secret, or putting it in JSON, doesn't compile. `reveal()` gives the text, `same(text)` compares in a time that tells nothing.

| | |
|---|---|
| `get(name)`, `get_version(name, version)` | With its value |
| `set(name, value)`, `set_with(name, value, about)` | A new version. `azure.About(kind: "password", ends: autumn, tags: {"city": "laval"})` |
| `update(name, version, about)` | What's said about it. The tags are replaced |
| `list()`, `versions(name)`, `list_deleted()` | A page at a time, without values |
| `delete(name)`, `deleted(name)`, `recover(name)`, `purge(name)` | A deleted one can come back, until it's purged |
| `backup(name)`, `restore(backup)` | Encrypted by Azure |

## Any other service

```
let arm = session.service(azure.ResourceManager)?.with_version("2021-04-01")

let group: Group = arm.get(azure.path('/subscriptions/{id}/resourceGroups/{name}', {"id": id, "name": "montreal"})?)

let r = (                                           // or with everything
  arm
  .request(azure.Get, '/subscriptions')
  .query("$top", "10")
  .timeout(5_000)
  .send()
)
```

`azure.ResourceManager` and `azure.MicrosoftGraph` have an address of their own. For the others, `session.service_at(azure.AppConfiguration, "https://montreal-shop.azconfig.io")` says where: `ManagedHsm`, `ServiceBus`, `SqlDatabase`, `OpenSourceDatabase`, `CognitiveServices`, `SearchService`, `LogAnalytics`, `MonitorIngestion`, and `azure.OwnApi("api://orders")` for one that isn't here, or yours.

**Put names in a path with `azure.path`**: it escapes them, and refuses an empty one or `..`, so a name that a visitor chose can't lead to something else.

| On a service | |
|---|---|
| `get(path)`, `post(path, value)`, `put`, `patch`, `delete(path)` | The answer's JSON as a type of yours |
| `request(method, path)`, `pages(path)`, `operation(ticket)` | With everything; a list; [long work](#long-work) |
| `with_version(version)`, `with_header(name, value)`, `without_credentials()` | For each call |

| On a request | |
|---|---|
| `query(name, value)`, `header(name, value)` | One more |
| `json(value)`, `text(body, type)`, `bytes(body, type)` | What is sent |
| `if_match(etag)`, `if_none_match(etag)` | Only when it's (not) this version |
| `hide(secret)` | A text that no failure may show |
| `safe_to_repeat()` | A POST or PATCH that may be tried again |
| `timeout(ms)`, `tries(n)` | Other limits for this call |
| `send()`, `read()`, `start()`, `pages()`, `attempt()` | The answer; as a type; as long work; as a list; after one try |

## Long work

```
let work = arm.request(azure.Put, path).json(vault).start()
let made: MadeVault = work.within(600_000).wait()
```

`wait()` asks after as long as Azure says, or less and less often (`every(first, longest)`), for at most an hour (`within(ms)`). `finish()` gives a `Progress` instead of a type, `progress()` asks once, `notice(f)` hears of each answer. `ticket()` is a text with which another program goes on: `service.operation(ticket)`. An address to ask that isn't the service's own is refused.

## Failures

What Azure says becomes one of BinX's kinds, the same for every service:

| Kind | Azure's answer |
|---|---|
| `NotFound` | 404, 410 |
| `Conflict` | 409, 412: it exists already, a condition isn't met, a lease |
| `Unauthorized` | 401, `AuthenticationFailed`, and what Entra says of a wrong secret or an ended sign-in |
| `Forbidden` | 403 |
| `Invalid` | Other 4xx, and what this package refuses before sending |
| `Unavailable` | 408, 429, 5xx, no answer |
| `Failed` | Answers that make no sense |

```
let text = blob.text() catch NotFound {
  "closed in summer"
} catch Forbidden(e) {
  print("ask for the role: {e.message}")
  return
}
```

`azure.code(e)` gives Azure's own word as an enum (`azure.LeaseIdMissing`, `azure.SecretDisabled`...), when it's one that this package knows. `e.fields["code"]` has it in any case, and there are `status`, `inner`, `target`, `aadsts` (the number of a failed sign-in), `request_id` and `client_request_id` (for Microsoft's support) and `retry_ms`.

## Trying again

What can work later is tried 5 times in all: after half a second, then twice as long each time, with chance in it, for at most three minutes. When Azure says how long to wait (`Retry-After`, `x-ms-retry-after-ms`), it's that long, up to a minute. **POST and PATCH are sent once**, unless you say that twice is fine: `.safe_to_repeat()`.

An upload with `if_new()` whose answer was lost is tried again, and then finds its own blob: that's a `Conflict` too.

The numbers are [settings](#settings). `session.with_retries(policy)` takes any policy of the package [retry](https://github.com/binx-packages/retry), with a budget or a breaker.

## What strangers can't do

All of this is on without asking:

| | |
|---|---|
| **https** | `http://` only to this computer. A connection string that says http elsewhere is refused |
| **Tokens and keys stay** | Each goes to one server, over a path that's checked. Redirects are never followed, so no other server gets them |
| **A vault can't ask for another's token** | Key Vault says in its answer what token it wants. It's believed only when it asks for its own domain, and for a tenant that's yours (`tenant`, `other_tenants`) |
| **Pages and long work** | The next address has to be a server of the same service, over https. A list that goes round, or never ends, is a failure |
| **Large answers** | 64 MB in memory (`max_answer`), 1 MB for a token. A download of any size goes to a file |
| **Silence** | A minute for a try, three for all (`timeout_ms`, `all_tries_ms`) |
| **XML** | At most 20 levels deep, and no texts that multiply |
| **Names** | `..`, line breaks and what Azure doesn't take are refused before anything is sent |
| **Secrets in messages** | Keys, tokens, signatures and secret values never get into a failure or a trace |
| **Programs** | `az`, `azd` and PowerShell are only looked for in folders of `PATH` with a whole path, and get no text that a stranger chose |

## Tracing

```
let session = azure.session()?.traced(start, end)
```

`start` gets names and values as OpenTelemetry calls them (never the query of an address) and gives back a text of yours. `end` gets that text, and how it went. That's the shape that the package `observe` has.

## Settings

`azure.Settings(...)`; everything can be left out.

| | Default | |
|---|---|---|
| `cloud` | `azure.PublicCloud` | Or `azure.UsGovernment`, `azure.ChinaCloud` |
| `own_cloud` | | `azure.Endpoints(...)` of another one, Azure Stack for example |
| `credentials` | all, in order | [Where to look](#where-credentials-come-from) |
| `tenant`, `other_tenants` | | The tenant for credentials that don't say it, and others that a vault may be in (`["*"]`: any) |
| `identity` | `azure.SystemAssigned` | Which identity of the machine |
| `subscription` | the chosen one | For `az` |
| `send_certificate` | `false` | Sends the whole certificate, for applications that trust a name and an issuer |
| `continuous_access` | `false` | Tokens that live about a day, and can be taken back before |
| `on_refresh_token` | | Gets each new refresh token of a [person](#people) |
| `timeout_ms`, `connect_timeout_ms` | 60,000, 10,000 | For one try |
| `tries` | 5 | In all |
| `first_pause_ms`, `longest_pause_ms` | 500, 30,000 | Between tries |
| `all_tries_ms` | 180,000 | For all tries together, 0 for no limit |
| `patience_ms` | 60,000 | The longest wait that Azure may ask for |
| `agent` | | Your program's name, for Azure's logs |
| `max_answer` | 64 MB | The largest answer in memory |
| `refresh_before_seconds` | 300 | When a token is renewed, at most a quarter of its life before the end |
| `token_timeout_ms`, `token_limit_ms` | 15,000, 100,000 | For one request for a token, and for all it takes |
| `token_rest_ms` | 1,000 | The rest after a token that couldn't be had |
| `max_token_answer` | 1 MB | The largest certificate, token file and token answer |
| `max_tokens` | 1,000 | How many different tokens are kept |
| `machine_timeout_ms`, `machine_tries` | 1,000, 8 | Looking for a virtual machine's identity, and asking it |
| `tool_timeout_ms` | 20,000 | For `az`, `azd` and PowerShell |
| `device_limit_ms` | 900,000 | How long a person has to sign in |
| `storage_version`, `vault_version` | `2025-11-05`, `7.6` | Of Azure's interfaces |
| `longest_grant_seconds` | 604,800 | The longest life of a [signed address](#signed-addresses), 0 for no limit |
| `ca_file` | the system's | Your own certificate authority |
| `certificate`, `certificate_key` | | A client certificate, for a proxy that asks for one |

## Limits

- **Not tried against the real Azure**, as said above.
- **No sign-in in a browser window**: the package [oauth](https://github.com/binx-packages/oauth) does that. No name and password either: Microsoft has given it up.
- **Certificates as PEM, with an RSA key**, not as PFX: BinX has nothing for its encryption yet. `openssl pkcs12 -in shop.pfx -out shop.pem -nodes` changes one.
- **No Service Fabric identity**: its server is recognized by the print of its certificate, which BinX's HTTP client can't check. The machine is told apart, and says so.
- **Tokens aren't kept on the disk.** A program that starts asks for a new one.
- **No identity bindings of AKS** (a proxy inside of the cluster), a preview.
- **Checksums are MD5**, not CRC64, and only of each part, not of a whole large blob.
- **Metadata's names become small letters**, as HTTP's do. Azure takes them in any.
- **No questions in SQL to a blob, no renaming of containers, no folders with rights of their own** (Data Lake).
- **Not Service Bus or Event Hubs by their own protocol** (AMQP): only their REST interface.
- **With `HTTP_PROXY` set, add `169.254.169.254` to `NO_PROXY`** for a virtual machine's identity. Without it, the package refuses to ask: a proxy would get the token.

## Speed

`bench/run.sh` does the same work with this package and with Microsoft's own libraries: `azblob` 1.8.4 for Go and `azure_storage_blob` 1.1.0 for Rust. They call one pretend server on the same computer (a Go program), and take turns, five runs each. Microseconds, the best and (the middle) one; "tuned" is built with `--unchecked`. On a MacBook M1 with 16 GB, macOS, December 2026, while the computer was busy with other work too (a load of 6.6 to 7.3):

| microseconds each | azure | azure (tuned) | Go | Rust |
|---|---|---|---|---|
| An address signed with the key | 3.6 (3.6) | 3.6 (3.6) | **3.5 (3.6)** | - |
| A small blob | **56.4 (58.3)** | 57.0 (58.2) | 68.7 (71.2) | 80.8 (85.5) |
| A small blob, signed with the key | 61.5 (62.3) | **61.3 (63.7)** | 69.9 (72.8) | - |
| A call that fails (404) | 60.7 (64.7) | **60.1 (62.6)** | 65.5 (67.0) | 73.7 (76.6) |
| A small blob, 32 at a time | **14.4 (15.4)** | 14.4 (15.5) | 19.1 (20.1) | 16.9 (18.5) |
| A list of 1,000 blobs | 9,415 (9,602) | 8,946 (9,083) | 19,945 (20,257) | **5,969 (6,091)** |
| 64 MB up, without checksums | 15,411 (17,930) | 16,170 (18,668) | 14,486 (16,779) | **10,371 (11,213)** |
| 64 MB up, with MD5 | **40,644 (43,357)** | 44,572 (46,671) | 42,066 (43,739) | - |
| 64 MB down, into memory | 27,250 (29,057) | 26,842 (29,821) | 12,390 (13,090) | **12,238 (12,794)** |

A line means that library doesn't do it.

- **Small calls are quicker than with both.** Most of one is the network and the pretend server, the same for all.
- **The list is between them**: about half of Go's time, and one and a half of Rust's. Reading the XML takes most of it.
- **Large downloads into memory lose clearly**, at twice the time: the pieces are put together at the end, where the others write into one place from the beginning. `each_part` doesn't do that, and took 15,300 to 17,500 in a measurement apart. On a real network, the line is slower than all of these.
- **Large uploads lose to Rust.** With MD5, which this package does unless you say `without_checksum()`, most of the time is the MD5.
- `--unchecked` changes little: the time is in the runtime, not in loops.

## Tests

`./test.sh` runs them, at 100% coverage. They talk to pretend servers with keys made on the spot, and never to Microsoft. No account is needed.

[tests/data/signatures.json](tests/data/signatures.json) has requests and signed addresses as Microsoft's library for Go signs them; [interop/go](interop/go) makes it.

With [Azurite](https://github.com/Azure/Azurite), Microsoft's emulator, in an empty folder:

```sh
azurite --silent
AZURITE="UseDevelopmentStorage=true" binx test interop/azurite_test.bx
```

It makes containers, queues and tables with names of its own, and removes them. It refuses an address that isn't this computer's. Tried with Azurite 3.38. Azure itself, with a real account, wasn't tried.

## License

[Apache License 2.0](LICENSE)
