# Keycloak username-casing patch (26.0.8)

Keycloak lowercases usernames on the way in at several layers. These patched
sources keep the casing the user typed while every lookup and the uniqueness
checks stay case-insensitive (`lower(username)` comparisons), i.e. GitHub
semantics: one account per name, any casing logs in, display keeps the casing.

| module | class | fix |
|---|---|---|
| keycloak-model-jpa | `UserAdapter` | `setUsername` keeps case (NFC only) |
| keycloak-model-jpa | `JpaUserProvider` | `addUser` keeps case; `getUserByUsername` and the username filter compare `lower(...)`, and fall back to a unique `employeeId` match so people can sign in with their student/staff id |
| keycloak-model-infinispan | `UserAdapter` (cache) | `setUsername` / `setSingleAttribute` / `setAttribute` no longer lowercase the username |
| keycloak-model-storage-private | `UserStorageManager` | `addUser` delegates the username unchanged |
| keycloak-server-spi-private | `DefaultAttributes` | user-profile normalisation only lowercases email |

A unique index `user_entity(realm_id, lower(username))` enforces uniqueness.

Apply with `deployment/prod/patch-keycloak-username-case.sh`; re-apply after any
Keycloak upgrade.
