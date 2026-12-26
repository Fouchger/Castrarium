import ConfirmResetPassword from '@app/components/ResetPassword/ConfirmResetPassword';
import type { NextPage } from 'next';
import { useRouter } from 'next/router';

const ConfirmResetPasswordPage: NextPage = () => {
  const router = useRouter();
  const guid = typeof router.query.guid === 'string' ? router.query.guid : '';

  if (!guid) {
    return null;
  }

  return <ConfirmResetPassword guid={guid} />;
};

export default ConfirmResetPasswordPage;
