import Button from '@app/components/Common/Button';
import ImageFader from '@app/components/Common/ImageFader';
import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { XCircleIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import Link from 'next/link';
import Image from 'next/image';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.ResetPassword', {
  title: 'Reset Password',
  email: 'Email Address',
  emailrequired: 'You must provide a valid email address',
  requestresetlink: 'Email Reset Link',
  backtologin: 'Back to Sign In',
  emailsent:
    "If that address matches an account, we've sent an email with a link to reset your password.",
  error: 'Something went wrong while requesting a password reset.',
});

const ResetPassword = () => {
  const intl = useIntl();
  const [submitted, setSubmitted] = useState(false);
  const [error, setError] = useState('');

  const { data: backdrops } = useSWR<string[]>('/api/v1/backdrops', {
    refreshInterval: 0,
    refreshWhenHidden: false,
    revalidateOnFocus: false,
  });

  const Schema = Yup.object().shape({
    email: Yup.string()
      .email(intl.formatMessage(messages.emailrequired))
      .required(intl.formatMessage(messages.emailrequired)),
  });

  return (
    <div className="relative flex min-h-screen flex-col bg-gray-900 py-14">
      <PageTitle title={intl.formatMessage(messages.title)} />
      <ImageFader
        backgroundImages={
          backdrops?.map(
            (backdrop) => `https://image.tmdb.org/t/p/original${backdrop}`
          ) ?? []
        }
      />
      <div className="relative z-40 mt-10 flex flex-col items-center px-4 sm:mx-auto sm:w-full sm:max-w-md">
        <div className="relative h-48 w-full max-w-full">
          <Image src="/logo_stacked.svg" alt="Logo" fill />
        </div>
      </div>
      <div className="relative z-50 mt-8 sm:mx-auto sm:w-full sm:max-w-md">
        <div
          className="bg-gray-800/50 shadow sm:rounded-lg"
          style={{ backdropFilter: 'blur(5px)' }}
        >
          {error && (
            <div className="mb-4 rounded-md bg-red-600 p-4">
              <div className="flex">
                <div className="flex-shrink-0">
                  <XCircleIcon className="h-5 w-5 text-red-300" />
                </div>
                <div className="ml-3">
                  <h3 className="text-sm font-medium text-red-300">{error}</h3>
                </div>
              </div>
            </div>
          )}
          <div className="px-10 py-8">
            <h2 className="mb-6 text-center text-lg font-bold text-neutral-200">
              {intl.formatMessage(messages.title)}
            </h2>
            {submitted ? (
              <p className="text-center text-sm text-gray-300">
                {intl.formatMessage(messages.emailsent)}
              </p>
            ) : (
              <Formik
                initialValues={{ email: '' }}
                validationSchema={Schema}
                onSubmit={async (values) => {
                  setError('');
                  try {
                    await axios.post('/api/v1/auth/reset-password', {
                      email: values.email,
                    });
                  } catch {
                    // Deliberately fall through: the backend always
                    // responds 204 for this endpoint regardless of
                    // whether the address matches an account, so only a
                    // genuine network/server failure reaches here.
                    setError(intl.formatMessage(messages.error));
                    return;
                  }
                  setSubmitted(true);
                }}
              >
                {({ errors, touched, isSubmitting, isValid }) => (
                  <Form>
                    <div className="form-row">
                      <label htmlFor="email" className="text-label">
                        {intl.formatMessage(messages.email)}
                      </label>
                      <div className="form-input-area">
                        <div className="form-input-field">
                          <Field id="email" name="email" type="text" />
                        </div>
                        {errors.email && touched.email && (
                          <div className="error">{errors.email}</div>
                        )}
                      </div>
                    </div>
                    <Button
                      buttonType="primary"
                      type="submit"
                      className="mt-4 w-full"
                      disabled={isSubmitting || !isValid}
                    >
                      {intl.formatMessage(messages.requestresetlink)}
                    </Button>
                  </Form>
                )}
              </Formik>
            )}
            <div className="mt-6 text-center text-sm">
              <Link
                href="/login"
                className="text-indigo-500 hover:text-indigo-400"
              >
                {intl.formatMessage(messages.backtologin)}
              </Link>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

export default ResetPassword;
