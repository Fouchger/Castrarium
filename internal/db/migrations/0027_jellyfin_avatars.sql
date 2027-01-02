-- Media-server users show the picture their server holds: the avatar is the proxy address (/avatarproxy/<id>),
-- as in Seerr. Users who already signed in get it now; a user without a picture keeps the initials (404).
UPDATE users SET avatar = '/avatarproxy/' || jellyfin_user_id
 WHERE jellyfin_user_id IS NOT NULL AND COALESCE(avatar, '') = '';
