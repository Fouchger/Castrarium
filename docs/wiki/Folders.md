# Folders and External Folders

Castrarium keeps its movies in **root folders**. You set them up in **Settings > Folders**. You need the **Manage
Settings** permission.

## Root folders

A root folder is a folder the app can see, under `/data`, that holds one kind of media: Movies, Series, Music or Other.
Only **Movies** folders are used today; the other kinds are saved but nothing reads them yet.

- Pick the folder in the picker, or type its path, choose what it holds, and add an optional label (for example "NAS 2").
- It must be inside `/data` (not `/data` itself) and must already exist.
- Root folders cannot sit inside one another.
- The table shows free space. A red **Not found** means the app cannot see the folder.
- You cannot delete a root folder, or change what it holds, while movies in your library use it.

## External Folders

A folder on your computer or NAS is not visible to Castrarium until you map it in. **External Folders** does that: give
it a name (for example `movies2`) and the folder's path on the **host** (the machine that runs Docker). It then appears
in the app as `/data/<name>`, and Castrarium makes a root folder there for you.

- **The app restarts** for a few seconds each time you add, change or remove an External Folder. The page reconnects
  by itself.
- Nothing on the host is changed, copied or deleted.
- On Linux, the picker can browse the host's `/mnt` and `/srv` if you set `CASTRARIUM_HOSTFS_MNT` and
  `CASTRARIUM_HOSTFS_SRV` (see [Configuration](Configuration.md)). Anywhere else, type the path: `D:/media/movies` on
  Windows (forward slashes, no `\`), and the folder's path on your Mac.
- If the page says External Folders is unavailable, it tells you what is missing. It needs the setup described below.

### Before you turn this on: it gives Castrarium access to Docker

External Folders works by letting Castrarium recreate its own container. For that, every Castrarium install now includes
a small helper service (a "socket proxy") that is the only thing connected to Docker, and Castrarium's folder is mounted
into the app. This is built in whether or not you use External Folders.

What that means:

- Someone with **Manage Settings** can map almost any folder on the host into Castrarium, with write access. Only `/`
  itself is refused. Give Manage Settings to as few people as you can.
- If Castrarium itself were ever broken into, this helper would let the attacker start containers on your host, which is
  as bad as full control of it. The helper is not reachable from outside Docker.
- The app can read and write its own project folder, including `.env` (your database password).

If that is more than you want, do not run Castrarium on a machine you cannot afford to expose this way. The
[developer notes](../design/adr/0003-docker-access-for-external-folders.md) explain exactly what is exposed and what limits it.

### Mounting a NAS (Linux)

`scripts/setup-shared-drive.sh` is an optional helper. Run it with `sudo` **on the host**: it installs `cifs-utils`,
asks for your NAS address, the shares, and an SMB user name and password, stores the login in
`/etc/samba/credentials-<host>` (only root can read it), adds the shares to `/etc/fstab` and mounts them. Then map the
mounted folder with External Folders. It supports SMB only, has not been tested against a real NAS, and there is no
Windows version yet. On Windows with Docker Desktop, a network share must first be visible to Docker as a host folder.
