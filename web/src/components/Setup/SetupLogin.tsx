import Button from '@app/components/Common/Button';
import PlexLoginButton from '@app/components/Login/PlexLoginButton';
import { useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { FormattedMessage } from 'react-intl';

// Jellyfin/Emby setup is out of this rewrite's scope (Plex-only); the
// branches Seerr has for them (JellyfinSetup) are trimmed here.
const messages = defineMessages('components.Setup', {
  signin: 'Sign in to your account',
  signinWithPlex: 'Enter your Plex details',
  back: 'Go back',
});

interface SetupLoginProps {
  onCancel: () => void;
  onComplete: () => void;
}

const SetupLogin = ({ onCancel, onComplete }: SetupLoginProps) => {
  const [authToken, setAuthToken] = useState<string | undefined>(undefined);
  const { user, revalidate } = useUser();

  useEffect(() => {
    const login = async () => {
      try {
        const response = await axios.post('/api/v1/auth/plex', {
          authToken,
        });
        if (response.data?.id) {
          revalidate();
        }
      } catch {
        // auth failed silently and user can attempt again
      }
    };
    if (authToken) {
      login();
    }
  }, [authToken, revalidate]);

  useEffect(() => {
    if (user) {
      onComplete();
    }
  }, [user, onComplete]);

  return (
    <div className="p-4">
      <div className="mb-2 flex justify-center text-xl font-bold">
        <FormattedMessage {...messages.signin} />
      </div>
      <div className="mb-2 flex justify-center pb-6 text-sm">
        <FormattedMessage {...messages.signinWithPlex} />
      </div>
      <div className="flex justify-center bg-black/30 px-10 py-8">
        <PlexLoginButton large onAuthToken={(authToken) => setAuthToken(authToken)} />
      </div>
      <div className="mt-4">
        <Button buttonType="default" onClick={() => onCancel()}>
          <FormattedMessage {...messages.back} />
        </Button>
      </div>
    </div>
  );
};

export default SetupLogin;
