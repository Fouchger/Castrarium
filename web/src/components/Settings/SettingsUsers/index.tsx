// Ported from upstream's SettingsUsers: login methods, new Plex sign-in and
// default permissions. Request quotas are left out, as this rewrite has none.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import PermissionEdit from '@app/components/PermissionEdit';
import useSettings from '@app/hooks/useSettings';
import useToasts from '@app/hooks/useToasts';
import { useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import type { Main as MainSettings } from '@server/lib/settings';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.Settings.SettingsUsers', {
  users: 'Users',
  userSettings: 'User Settings',
  userSettingsDescription: 'Configure global and default user settings.',
  toastSettingsSuccess: 'User settings saved successfully!',
  toastSettingsFailure: 'Something went wrong while saving settings.',
  loginMethods: 'Login Methods',
  loginMethodsTip: 'Configure login methods for users.',
  atLeastOneAuth: 'At least one authentication method must be selected.',
  localLogin: 'Enable Local Sign-In',
  localLoginTip:
    'Allow users to sign in using their email address and password',
  mediaServerLogin: 'Enable {mediaServerName} Sign-In',
  mediaServerLoginTip:
    'Allow users to sign in using their {mediaServerName} account',
  newPlexLogin: 'Enable New {mediaServerName} Sign-In',
  newPlexLoginTip:
    'Allow {mediaServerName} users to sign in without first being imported',
  defaultPermissions: 'Default Permissions',
  defaultPermissionsTip: 'Initial permissions assigned to new users',
});

const SettingsUsers = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { user: currentUser } = useUser();
  const { currentSettings } = useSettings();
  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR<MainSettings>('/api/v1/settings/main');

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  // Plex is the only media server this rewrite signs in with.
  const names = { mediaServerName: 'Plex' };
  const loginToggles = [
    ['localLogin', messages.localLogin, messages.localLoginTip],
    ['mediaServerLogin', messages.mediaServerLogin, messages.mediaServerLoginTip],
    ['newPlexLogin', messages.newPlexLogin, messages.newPlexLoginTip],
  ] as const;

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.users),
          intl.formatMessage(globalMessages.settings),
        ]}
      />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.userSettings)}</h3>
        <p className="description">
          {intl.formatMessage(messages.userSettingsDescription)}
        </p>
      </div>
      <div className="section">
        <Formik
          initialValues={{
            localLogin: data?.localLogin ?? currentSettings.localLogin,
            mediaServerLogin:
              data?.mediaServerLogin ?? currentSettings.mediaServerLogin,
            newPlexLogin: data?.newPlexLogin ?? currentSettings.newPlexLogin,
            defaultPermissions: data?.defaultPermissions ?? 0,
          }}
          enableReinitialize
          onSubmit={async (values) => {
            try {
              await axios.post('/api/v1/settings/users', values);
              mutate('/api/v1/settings/public');

              addToast(intl.formatMessage(messages.toastSettingsSuccess), {
                autoDismiss: true,
                appearance: 'success',
              });
            } catch (e) {
              addToast(
                (axios.isAxiosError(e) && e.response?.data?.message) ||
                  intl.formatMessage(messages.toastSettingsFailure),
                { autoDismiss: true, appearance: 'error' }
              );
            } finally {
              revalidate();
            }
          }}
        >
          {({ isSubmitting, values, setFieldValue }) => {
            const noMethod = !values.localLogin && !values.mediaServerLogin;

            return (
              <Form className="section">
                <div role="group" aria-labelledby="login-methods">
                  <div className="form-row">
                    <span id="login-methods" className="group-label">
                      {intl.formatMessage(messages.loginMethods)}
                      <span className="label-tip">
                        {intl.formatMessage(messages.loginMethodsTip)}
                      </span>
                      {noMethod && (
                        <span className="label-tip error">
                          {intl.formatMessage(messages.atLeastOneAuth)}
                        </span>
                      )}
                    </span>
                  </div>
                  {loginToggles.map(([name, label, tip]) => (
                    <div className="form-row" key={name}>
                      <label htmlFor={name} className="checkbox-label">
                        {intl.formatMessage(label, names)}
                        <span className="label-tip">
                          {intl.formatMessage(tip, names)}
                        </span>
                      </label>
                      <div className="form-input-area">
                        <Field type="checkbox" id={name} name={name} />
                      </div>
                    </div>
                  ))}
                </div>
                <div role="group" aria-labelledby="default-permissions">
                  <div className="form-row">
                    <span id="default-permissions" className="group-label">
                      {intl.formatMessage(messages.defaultPermissions)}
                      <span className="label-tip">
                        {intl.formatMessage(messages.defaultPermissionsTip)}
                      </span>
                    </span>
                    <div className="form-input-area">
                      <div className="max-w-lg">
                        <PermissionEdit
                          actingUser={currentUser}
                          currentPermission={values.defaultPermissions}
                          onUpdate={(permissions) =>
                            setFieldValue('defaultPermissions', permissions)
                          }
                        />
                      </div>
                    </div>
                  </div>
                </div>
                <div className="actions">
                  <div className="flex justify-end">
                    <span className="ml-3 inline-flex rounded-md shadow-sm">
                      <Button
                        buttonType="primary"
                        type="submit"
                        disabled={isSubmitting || noMethod}
                      >
                        <ArrowDownOnSquareIcon />
                        <span>
                          {isSubmitting
                            ? intl.formatMessage(globalMessages.saving)
                            : intl.formatMessage(globalMessages.save)}
                        </span>
                      </Button>
                    </span>
                  </div>
                </div>
              </Form>
            );
          }}
        </Formik>
      </div>
    </>
  );
};

export default SettingsUsers;
