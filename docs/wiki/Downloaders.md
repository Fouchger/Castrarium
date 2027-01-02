# Downloaders: qBittorrent behind a VPN

Castrarium can send a torrent to **qBittorrent**, which runs in its own container **behind a VPN container (gluetun)**. If the VPN
is down, qBittorrent has no route to the internet at all, so nothing leaks. You set it up on **Settings > Downloaders**. The page is for people with
the **Manage Downloads** permission, which only an administrator can give; **Manage Settings** does not include it.

**What works today, and what does not.** You can set up and start the VPN and qBittorrent, search from a title page, and send
a result (**Grab**) to qBittorrent. **Nothing imports a finished download into your library yet**, so a finished download
stays in the downloads folder until that is built. The **Queue**, **History** and **Blocklist** pages of Activity are not built
either (only the list behind them is). Torrents only: there is no usenet download client. **This has been tested with stand-ins, not with
a real VPN, a real qBittorrent or a real tracker**, so please report anything odd.

## Before you start

- You need your **own VPN subscription** (for example Mullvad or any provider gluetun supports). Castrarium does not supply one.
- The app must be able to start containers: it needs the socket proxy and `CASTRARIUM_HOST_DIR`, as for External Folders. If it
  cannot, the page says so at the top and you start the two containers yourself.
- The VPN container needs extra rights on the host (`NET_ADMIN` and `/dev/net/tun`). That is normal for a VPN container.
- Downloads go to `./data/downloads` in your Castrarium folder.

## Set it up

1. Open **Settings > Downloaders**.
2. Under **VPN (gluetun)**: choose the **Provider**, the **VPN Type** (**OpenVPN** or **WireGuard**), and enter the user name and
   password (OpenVPN) or the private key, addresses and, if your provider gives them, the preshared key and the server's
   public key (WireGuard). **Server Countries** is comma separated; leave it empty to let gluetun choose. Leave **Firewall**
   on, as recommended: gluetun then blocks everything outside the tunnel.
3. Under **qBittorrent**: a **User Name** and a **Web UI Password**, and the **Default Save Path**, **Incomplete Downloads** and
   **Torrent Port** (defaults are filled in).
4. Press **Save Changes**. **Secrets are never shown again.** The page says "Saved" and leaves the box empty; leave it empty to
   keep what is stored.
5. Press **Start**. Castrarium creates the VPN and qBittorrent containers. The first start downloads the images. **Pull Images**
   fetches newer ones, and **Stop** and **Restart** do what they say. Only one action runs at a time. **Restart** after you
   change a setting, so qBittorrent picks it up.
6. Press **Test**. It says which part is down if something is: gluetun not created, stopped or not healthy (the VPN is not up),
   qBittorrent stopped or not answering, or a wrong user name or password. Testing changes nothing.

Start is refused until you have chosen a provider, entered the VPN credentials for the type you chose, and set a qBittorrent password.

## Categories

qBittorrent sorts downloads into **categories**, each with a save folder. Castrarium starts with six: `radarr-download`,
`radarr-complete`, `sonarr-download`, `sonarr-complete`, `lidarr-download` and `lidarr-complete`. **These are only names inside
qBittorrent; Castrarium does not connect to Radarr, Sonarr or Lidarr.** A movie goes into `radarr-download`, a series into
`sonarr-download`, an album into `lidarr-download`. You can add, change and remove categories. **Apply to qBittorrent** creates the
missing ones and corrects their folders; it changes nothing else in qBittorrent.

**TorrentLeech.** When you add (and enable) a **TorrentLeech** indexer, Castrarium adds `torrentleech_movies`, `torrentleech_tv`
and `torrentleech_music` to the list and creates them in qBittorrent, so what comes from that private tracker can be kept apart. They
are created only when the indexer exists, and **removing the indexer does not delete them or any download**. A grab does **not** use
these categories yet.

## Grab a release

Open a movie, series (or one of its seasons) or album you have in your library and press **Search** (on the Movies list it is a
magnifying-glass icon). Castrarium asks all your indexers at once and lists the releases: title, indexer, size, age, seeders and
peers, which you can sort, with a **category** drop-down. If you have **Manage Downloads**, each torrent has a **Grab** button. It shows
**Sending...** and then **Sent**, and the release goes to qBittorrent. The same torrent cannot be grabbed twice while it is still downloading.

- A result stays grabbable for about **two hours** after the search; after that you are asked to search again.
- The same search asked again within **10 minutes** comes from a cache and says how old it is; press **Search again** for a fresh one.
- Each indexer has a **Query Limit** (searches per hour; 0 means none) on its form. An indexer over its limit is left out of the
  search, with a line saying so. Cached answers do not count.

Castrarium only ever touches the torrents it added itself (they carry the tag `castrarium`). Your own torrents in the same qBittorrent
are left alone.

## What is not built yet

- **Import:** copying a finished download into your library, renamed by your Naming settings. The decision is to **copy**, not
  hardlink or move, so the original keeps seeding. Not built ([#138](https://github.com/Fouchger/Castrarium/issues/138)).
- **Activity > Queue, History and Blocklist** pages ([#506](https://github.com/Fouchger/Castrarium/issues/506)).
- **Processing** on a request will follow the downloader ([#431](https://github.com/Fouchger/Castrarium/issues/431)).
- **Usenet** download clients.
- Other gaps are listed on [#514](https://github.com/Fouchger/Castrarium/issues/514).

For developers: [The download pipeline](../design/features/downloads.md) and
[ADR 0005](../design/adr/0005-downloads-qbittorrent-behind-gluetun.md).
