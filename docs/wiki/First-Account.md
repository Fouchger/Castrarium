# Create the first account

The first person to sign in becomes the **owner** of Castrarium. Castrarium does not have its own sign-up: it trusts
your media server (Plex, Jellyfin or Emby) to say who you are.

## With the setup screen (normal way)

1. Open Castrarium. While it is new, you are taken to the setup screen.
2. Choose your media server: **Plex**, **Jellyfin** or **Emby**.
3. Sign in:
   - **Jellyfin or Emby:** enter the server's address, port, URL base (if you set one), an email address, and your username and password. The account must be an
     **administrator** on that server.
   - **Plex:** a Plex window opens. Approve the sign-in there. The account must own the Plex server you choose next.
4. **Plex only:** choose which of your servers to use.
5. Choose the libraries Castrarium should use. You can start a scan of them here (see [Libraries](Libraries.md)).
6. Press **Finish Setup** under the libraries (it stays greyed out until you switch at least one library on). Castrarium also refuses it, with "Save a media server and enable at least one library before finishing setup.", if no server and library are saved. There is no step for connecting Radarr, Sonarr or Seerr: Castrarium does that work itself and never connects to them.

The address boxes are checked as you type. The **port** must be a number from 1 to 65535 ("You must provide a valid port number"). The **hostname** must be just a host name or IP address: "Enter the host name or IP address only, without http:// or a path" if you add one, "The hostname must not contain spaces", or "You must provide a valid hostname or IP address". **Save** stays off while there is an error. If Plex cannot be saved, the message says why: the address is not valid, no Plex server answered at that address (check the hostname, port and SSL setting), or the server is not owned by the Plex account you signed in with.

The setup screen works with a keyboard and a screen reader: each library switch is named after its library and can be toggled with Space or Enter, the small "i" beside URL Base and Email Address is a real button (Escape closes its hint), and the headings are real headings. If you use the SSL switch for a Jellyfin or Emby server, it changes the port between the two defaults (8096 and 443) only when the port box is empty or still holds the default it is leaving; a port you typed, such as 9443, stays.

Do this before you make Castrarium reachable from the internet. On a brand-new system, whoever signs in first becomes
the owner.

If two people try at once, the second sees "setup in progress": wait a moment and try again. If setup stops half-way,
repeat the sign-in with the **same** account to finish it.

## From the command line (emergency way)

If you cannot use the setup screen, create the owner from the command line. This only works while there are no users,
and it marks Castrarium as set up, so the setup screen is closed afterwards.

```powershell
'a-long-password' | docker exec -i castrarium /castrarium user create-owner you@example.com
```

The password is read from standard input so that it does not appear in your command history.

Next: [sign in](Signing-In.md).
