# Folders and External Folders

Castrarium keeps its movies in **root folders**. You set them up in **Settings > Folders**. You need the **Manage
Settings** permission.

## The Folders page

One page, with an **Add Folder** form on top and one table below it that lists every folder the library can use. Each row
shows the path in the app, the host path (or *Built-in* for a folder that already sits under `/data`), what it holds
(change it with the drop-down in the row), free space and a status:

| Status | Meaning |
|---|---|
| Accessible | The app can read the folder |
| Accessible, but empty | The app can open the folder but nothing is in it. This is a warning, not an error: see below |
| Not Accessible | The app cannot read it. Free space shows a dash |
| Applying… | You just added or removed a folder and the app is restarting to apply it |

A dash in Free Space also means the size could not be read (for example on Windows).

## Root folders

A root folder is a folder the app can see, under `/data`, that holds one kind of media: Movies, TV Series, Music or Other.
**Movies**, **TV Series** and **Music** folders are used today (by [Movies](Movies.md), [Series](Series.md) and [Music](Music.md)); Other is saved but nothing reads it yet.

- A folder already under `/data` is added with **Register a folder already under /data**: pick it in the picker, choose
  what it holds, and add an optional label (for example "NAS 2"). It shows as *Built-in*.
- It must be inside `/data` (not `/data` itself) and must already exist.
- Root folders cannot sit inside one another.
- You cannot delete a root folder, or change what it holds, while movies, series or artists in your library use it.

## External Folders

A folder on your computer or NAS is not visible to Castrarium until you map it in. Fill in the **Add Folder** form: a name
(for example `movies2`), the folder's path on the **host** (the machine that runs Docker) and what it holds. It then
appears in the app as `/data/<name>`, and Castrarium makes a root folder there for you.

- **The app restarts** for a few seconds each time you add or remove an External Folder (changing only what it holds does
  not restart it). The page shows a notice, checks every couple of seconds until the app has really restarted and the folder is
  readable (it waits for the restart even when you reuse a name, because an old mount point may still be there), then says the folder is live and refreshes. If the change was saved but the app did not restart, it tells you at once instead of waiting. It gives up after 90 seconds and tells you the folder did not
  come up. While it waits, **Add Folder** is switched off.
- **Accessible** means Docker mounted the path and the app can read it. A host path that Docker cannot see, for example
  a mapped network drive on Windows, can end up as an empty folder. Such a folder now reads **Accessible, but empty** in a warning colour. A new folder that really is empty shows the same warning, so treat it as a hint.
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
