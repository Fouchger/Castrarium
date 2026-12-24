# Castrarium
<!-- test: PR-flow verification, see issue #5 -->

## Optional: mounting a NAS for the Movies module's Root Folders

The Movies module's Library Import and Add Movie can point at one or
more Root Folders (Settings > Root Folders), but the app container only
ever sees what's actually mounted into it. If your movies live on a
network share rather than local disk, `scripts/setup-shared-drive.sh`
mounts SMB/CIFS shares on the host (creates the mount points, an SMB
credentials file, and idempotent `/etc/fstab` entries) so you can then
point `docker-compose.yml`'s `/data` volume at the right host path and
register it under Settings > Root Folders:

```bash
sudo ./scripts/setup-shared-drive.sh
```

Entirely optional — not run by `install.sh`, and not needed if your
movies already live under the install directory's `data/` folder.
