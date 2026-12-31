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

This applies to accounts that have a Castrarium password.

- **Email:** the sign-in page has a *Forgot Password?* link and a *Send Reset Link* button, but Castrarium cannot send email yet, so they do not work. Use the command line:
- **Command line:** an administrator resets it from the command line:

  ```powershell
  'a-new-long-password' | docker exec -i castrarium /castrarium user set-password you@example.com
  ```

Resetting a password signs that person out everywhere.

Media-server accounts sign in with their media-server password, which Castrarium never stores.
