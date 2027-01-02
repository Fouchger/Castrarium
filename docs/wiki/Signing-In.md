# Sign in and reset a password

## Sign in

The sign-in page shows the methods your administrator allows.

- **Media server:** the **Plex** button opens a Plex window to approve the sign-in. For **Jellyfin** and **Emby** enter
  your server username and password. Jellyfin also offers **Quick Connect**: Castrarium shows a code, and you enter it in your Jellyfin app on a device that is
  already signed in.
- **Email and password:** for people without a media-server account, and as a fallback.

A new person who signs in with the media server gets an account only if your administrator allows it (the setting
*new media-server users*). They start with the default permissions.

Open the avatar menu in the header and choose **Sign Out** when you are done. Sessions last 30 days and are extended each time you use Castrarium.

Too many failed attempts block further attempts for 15 minutes. Wait, then try again.

## Forgot your password?

This applies to accounts that have a Castrarium password. People who sign in with **Jellyfin or Emby** see a **Forgot Password?** link on the sign-in page that goes to their media server's own password page, when an address for it is known (the **Forgot Password URL** in Settings > Media Server).

The sign-in page shows a *Forgot Password?* link only once an administrator has set up and switched on e-mail in [Settings > Notifications > Email](Settings.md#notifications--email) (and saved the Application URL). It then sends a reset link, good for 24 hours. E-mail has not been tried with a real mail server yet. Without e-mail, an administrator resets the password from the command line:

  ```powershell
  'a-new-long-password' | docker exec -i castrarium /castrarium user set-password you@example.com
  ```

Resetting a password signs that person out everywhere.

Media-server accounts sign in with their media-server password, which Castrarium never stores.
