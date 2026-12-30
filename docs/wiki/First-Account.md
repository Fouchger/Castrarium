# Create the first account

Signing in with Jellyfin, Emby or Plex is not available yet. Until it is, create the first administrator (the
*owner*) from the command line. This only works while there are no users.

```powershell
'a-long-password' | docker exec -i castrarium /castrarium user create-owner you@example.com
```

The password is read from standard input so that it does not appear in your command history.

Then [sign in](Signing-In.md).

## Why this step exists

Castrarium is designed to trust your media server to say who people are, so the first person to sign in through it
will become the owner. That sign-in is built in later phases; the reasoning is in the
[auth and first-run design](../design/features/auth-and-first-run.md). This page is replaced by a setup screen when
it arrives.
