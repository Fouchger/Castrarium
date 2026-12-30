# Libraries and scanning

After you connect a media server, you choose which of its libraries Castrarium uses, in the last steps of the setup
screen. There is no Settings page for this yet. After setup, library choices can only be changed through the API (see
the [API reference](../design/reference/api.md)), and you need the **Manage Settings** permission.

- **Enable or disable a library.** Libraries are read from the server when you connect, and can be read again.
- **Scan:** starts a background read of the titles in the enabled libraries. In the setup screen you can watch the
  progress and cancel it. Only one scan runs at a time.

Scanning is **manual only**: it does not run on a schedule (ignore the setup screen's text about every 24 hours),
and nothing uses the scanned titles yet. Titles you remove from your media server stay in Castrarium's list.

## If your media server's address changes

- **Jellyfin and Emby:** the address can be changed, but only to the same server (Castrarium checks its server id).
- **Plex:** choose the server again. It must be one your Plex account owns.

Both changes are made through the API for now.
