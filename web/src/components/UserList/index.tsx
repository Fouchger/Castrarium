// Trimmed from upstream's UserList: no bulk-edit modal and no Plex/Jellyfin
// user-import (those rely on media-server library-sharing APIs this rewrite
// hasn't built; tracked as follow-up). Password is always required when
// creating a local user here, since there's no notification system to
// deliver an auto-generated one.
import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PageTitle from '@app/components/Common/PageTitle';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import Table from '@app/components/Common/Table';
import Badge from '@app/components/Common/Badge';
import CachedImage from '@app/components/Common/CachedImage';
import useDebouncedState from '@app/hooks/useDebouncedState';
import useToasts from '@app/hooks/useToasts';
import { useUpdateQueryParams } from '@app/hooks/useUpdateQueryParams';
import type { User } from '@app/hooks/useUser';
import { Permission, UserType, useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Transition } from '@headlessui/react';
import {
  BarsArrowDownIcon,
  BarsArrowUpIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  MagnifyingGlassIcon,
  UserPlusIcon,
} from '@heroicons/react/24/solid';
import { hasPermission } from '@server/lib/permissions';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.UserList', {
  users: 'Users',
  userlist: 'User List',
  user: 'User',
  totalrequests: 'Requests',
  accounttype: 'Type',
  role: 'Role',
  created: 'Joined',
  owner: 'Owner',
  admin: 'Admin',
  plexuser: 'Plex User',
  deleteuser: 'Delete User',
  userdeleted: 'User deleted successfully!',
  userdeleteerror: 'Something went wrong while deleting the user.',
  deleteconfirm:
    'Are you sure you want to delete this user? All of their request data will be permanently removed.',
  localuser: 'Local User',
  createlocaluser: 'Create Local User',
  creating: 'Creating…',
  create: 'Create',
  validationpasswordminchars:
    'Password is too short; should be a minimum of 8 characters',
  usercreatedfailed: 'Something went wrong while creating the user.',
  usercreatedfailedexisting:
    'The provided email address is already in use by another user.',
  usercreatedsuccess: 'User created successfully!',
  username: 'Username',
  email: 'Email Address',
  password: 'Password',
  validationUsername: 'You must provide an username',
  validationEmail: 'Email required',
  validationPassword: 'You must provide a password',
  sortBy: 'Sort by {field}',
  sortByUser: 'Sort by username',
  sortByRequests: 'Sort by number of requests',
  sortByType: 'Sort by account type',
  sortByRole: 'Sort by user role',
  sortByJoined: 'Sort by join date',
  toggleSortDirection: 'Click again to sort {direction}',
  toggleSortDirectionAria: 'Toggle sort direction',
  ascending: 'ascending',
  descending: 'descending',
  searchUsers: 'Search…',
});

type Sort = 'created' | 'requests' | 'displayname' | 'usertype' | 'role';
type SortDirection = 'asc' | 'desc';

interface UserResultsResponse {
  pageInfo: { pages: number; page: number; results: number };
  results: User[];
}

const UserList = () => {
  const intl = useIntl();
  const router = useRouter();
  const { addToast } = useToasts();
  const { user: currentUser, hasPermission: currentHasPermission } = useUser();
  const [currentSort, setCurrentSort] = useState<Sort>('created');
  const [currentPageSize, setCurrentPageSize] = useState<number>(10);
  const [searchInput, searchQuery, setSearchInput] = useDebouncedState<string>(
    '',
    300
  );

  const page = router.query.page ? Number(router.query.page) : 1;
  const pageIndex = page - 1;
  const updateQueryParams = useUpdateQueryParams({ page: page.toString() });
  const searchInputRef = useRef<HTMLInputElement>(null);
  const isSearchFocusedRef = useRef(false);

  const defaultSortDirection = (sortKey: Sort): SortDirection =>
    sortKey === 'requests' ? 'desc' : 'asc';

  const [sortDirection, setSortDirection] = useState<SortDirection>(() =>
    defaultSortDirection('created')
  );

  const {
    data,
    error,
    mutate: revalidate,
  } = useSWR<UserResultsResponse>(
    `/api/v1/user?take=${currentPageSize}&skip=${
      pageIndex * currentPageSize
    }&sort=${currentSort}&sortDirection=${sortDirection}${
      searchQuery ? `&q=${encodeURIComponent(searchQuery)}` : ''
    }`,
    { keepPreviousData: true }
  );

  const handleSortChange = (sortKey: Sort) => {
    if (currentSort === sortKey) {
      setSortDirection(sortDirection === 'asc' ? 'desc' : 'asc');
    } else {
      setCurrentSort(sortKey);
      setSortDirection(defaultSortDirection(sortKey));
    }
    updateQueryParams('page', '1');
  };

  const [isDeleting, setDeleting] = useState(false);
  const [deleteModal, setDeleteModal] = useState<{
    isOpen: boolean;
    user?: User;
  }>({ isOpen: false });
  const [createModal, setCreateModal] = useState<{ isOpen: boolean }>({
    isOpen: false,
  });

  useEffect(() => {
    if (isSearchFocusedRef.current) {
      searchInputRef.current?.focus();
    }
  }, [data]);

  const deleteUser = async () => {
    setDeleting(true);
    try {
      await axios.delete(`/api/v1/user/${deleteModal.user?.id}`);
      addToast(intl.formatMessage(messages.userdeleted), {
        autoDismiss: true,
        appearance: 'success',
      });
      setDeleteModal({ isOpen: false, user: deleteModal.user });
    } catch {
      addToast(intl.formatMessage(messages.userdeleteerror), {
        autoDismiss: true,
        appearance: 'error',
      });
    } finally {
      setDeleting(false);
      revalidate();
    }
  };

  const CreateUserSchema = Yup.object().shape({
    username: Yup.string(),
    email: Yup.string()
      .email(intl.formatMessage(messages.validationEmail))
      .required(intl.formatMessage(messages.validationEmail)),
    password: Yup.string()
      .required(intl.formatMessage(messages.validationPassword))
      .min(8, intl.formatMessage(messages.validationpasswordminchars)),
  });

  if (!data && !error) {
    return <LoadingSpinner />;
  }
  if (!data) {
    return <LoadingSpinner />;
  }

  const hasNextPage = data.pageInfo.pages > pageIndex + 1;
  const hasPrevPage = pageIndex > 0;

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.users)} />
      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={deleteModal.isOpen}
      >
        <Modal
          onOk={() => deleteUser()}
          okText={
            isDeleting
              ? intl.formatMessage(globalMessages.deleting)
              : intl.formatMessage(globalMessages.delete)
          }
          okDisabled={isDeleting}
          okButtonType="danger"
          onCancel={() =>
            setDeleteModal({ isOpen: false, user: deleteModal.user })
          }
          title={intl.formatMessage(messages.deleteuser)}
          subTitle={deleteModal.user?.username}
        >
          {intl.formatMessage(messages.deleteconfirm)}
        </Modal>
      </Transition>

      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={createModal.isOpen}
      >
        <Formik
          initialValues={{ username: '', email: '', password: '' }}
          validationSchema={CreateUserSchema}
          onSubmit={async (values) => {
            try {
              await axios.post('/api/v1/user', values);
              addToast(intl.formatMessage(messages.usercreatedsuccess), {
                appearance: 'success',
                autoDismiss: true,
              });
              setCreateModal({ isOpen: false });
            } catch (e) {
              addToast(
                intl.formatMessage(
                  e?.response?.data?.errors?.includes('USER_EXISTS')
                    ? messages.usercreatedfailedexisting
                    : messages.usercreatedfailed
                ),
                { appearance: 'error', autoDismiss: true }
              );
            } finally {
              revalidate();
            }
          }}
        >
          {({ errors, touched, isSubmitting, isValid, handleSubmit }) => (
            <Modal
              title={intl.formatMessage(messages.createlocaluser)}
              onOk={() => handleSubmit()}
              okText={
                isSubmitting
                  ? intl.formatMessage(messages.creating)
                  : intl.formatMessage(messages.create)
              }
              okDisabled={isSubmitting || !isValid}
              okButtonType="primary"
              onCancel={() => setCreateModal({ isOpen: false })}
            >
              <Form className="section">
                <div className="form-row">
                  <label htmlFor="username" className="text-label">
                    {intl.formatMessage(messages.username)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field id="username" name="username" type="text" />
                    </div>
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="email" className="text-label">
                    {intl.formatMessage(messages.email)}
                    <span className="label-required">*</span>
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field
                        id="email"
                        name="email"
                        type="text"
                        inputMode="email"
                        autoComplete="off"
                      />
                    </div>
                    {errors.email && touched.email && (
                      <div className="error">{errors.email}</div>
                    )}
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="password" className="text-label">
                    {intl.formatMessage(messages.password)}
                    <span className="label-required">*</span>
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <SensitiveInput
                        as="field"
                        id="password"
                        name="password"
                        type="password"
                        autoComplete="new-password"
                      />
                    </div>
                    {errors.password && touched.password && (
                      <div className="error">{errors.password}</div>
                    )}
                  </div>
                </div>
              </Form>
            </Modal>
          )}
        </Formik>
      </Transition>

      <div className="flex flex-col justify-between lg:flex-row lg:items-end">
        <Header>{intl.formatMessage(messages.userlist)}</Header>
        <div className="mt-2 flex flex-grow flex-col lg:flex-grow-0 lg:flex-row">
          <div className="mb-2 flex flex-grow flex-col justify-between sm:flex-row lg:mb-0 lg:flex-grow-0">
            <Button
              className="mb-2 flex-grow sm:mb-0 sm:mr-2"
              buttonType="primary"
              onClick={() => setCreateModal({ isOpen: true })}
            >
              <UserPlusIcon />
              <span>{intl.formatMessage(messages.createlocaluser)}</span>
            </Button>
          </div>
          <div className="mb-2 flex flex-grow flex-col gap-2 sm:flex-row lg:mb-0 lg:flex-grow-0">
            <div className="flex flex-grow lg:flex-grow-0">
              <span className="inline-flex cursor-default items-center rounded-l-md border border-r-0 border-gray-300 bg-gray-200 px-3 text-sm text-gray-700 dark:border-gray-500 dark:bg-gray-800 dark:text-gray-100">
                <MagnifyingGlassIcon className="h-6 w-6" />
              </span>
              <input
                ref={searchInputRef}
                type="text"
                className="rounded-r-only min-w-48"
                placeholder={intl.formatMessage(messages.searchUsers)}
                value={searchInput}
                onChange={(e) => setSearchInput(e.target.value)}
                onFocus={() => {
                  isSearchFocusedRef.current = true;
                }}
                onBlur={() => {
                  isSearchFocusedRef.current = false;
                }}
                aria-label={intl.formatMessage(messages.searchUsers)}
              />
            </div>
            <div className="flex flex-grow lg:flex-grow-0">
              <button
                type="button"
                className="inline-flex cursor-pointer items-center rounded-l-md border border-r-0 border-gray-300 bg-gray-200 px-3 text-sm text-gray-700 dark:border-gray-500 dark:bg-gray-800 dark:text-gray-100"
                onClick={() => {
                  setSortDirection(sortDirection === 'asc' ? 'desc' : 'asc');
                  updateQueryParams('page', '1');
                }}
                aria-label={intl.formatMessage(
                  messages.toggleSortDirectionAria
                )}
              >
                {sortDirection === 'asc' ? (
                  <BarsArrowUpIcon className="h-6 w-6" />
                ) : (
                  <BarsArrowDownIcon className="h-6 w-6" />
                )}
              </button>
              <select
                id="sort"
                name="sort"
                onChange={(e) => handleSortChange(e.target.value as Sort)}
                value={currentSort}
                className="rounded-r-only"
              >
                <option value="displayname">
                  {intl.formatMessage(messages.username)}
                </option>
                <option value="requests">
                  {intl.formatMessage(messages.totalrequests)}
                </option>
                <option value="usertype">
                  {intl.formatMessage(messages.accounttype)}
                </option>
                <option value="role">{intl.formatMessage(messages.role)}</option>
                <option value="created">
                  {intl.formatMessage(messages.created)}
                </option>
              </select>
            </div>
          </div>
        </div>
      </div>
      <Table>
        <thead>
          <tr>
            <Table.TH>{intl.formatMessage(messages.user)}</Table.TH>
            <Table.TH>{intl.formatMessage(messages.totalrequests)}</Table.TH>
            <Table.TH>{intl.formatMessage(messages.accounttype)}</Table.TH>
            <Table.TH>{intl.formatMessage(messages.role)}</Table.TH>
            <Table.TH>{intl.formatMessage(messages.created)}</Table.TH>
            <Table.TH className="w-1/12 min-w-[12rem] whitespace-nowrap text-right" />
          </tr>
        </thead>
        <Table.TBody>
          {data?.results.map((user) => (
            <tr key={`user-list-${user.id}`}>
              <Table.TD>
                <div className="flex items-center">
                  <Link href={`/users/${user.id}`} className="h-10 w-10 flex-shrink-0">
                    <CachedImage
                      type="avatar"
                      className="h-10 w-10 rounded-full object-cover"
                      src={user.avatar}
                      alt=""
                      width={40}
                      height={40}
                    />
                  </Link>
                  <div className="ml-4">
                    <Link
                      href={`/users/${user.id}`}
                      className="text-base font-bold leading-5 transition duration-300 hover:underline"
                    >
                      {user.username || user.plexUsername || user.email}
                    </Link>
                    {(user.username || user.plexUsername)?.toLowerCase() !==
                      user.email && (
                      <div className="text-sm leading-5 text-gray-600 dark:text-gray-300">
                        {user.email}
                      </div>
                    )}
                  </div>
                </div>
              </Table.TD>
              <Table.TD>
                {user.id === currentUser?.id ||
                currentHasPermission(
                  [Permission.MANAGE_REQUESTS, Permission.REQUEST_VIEW],
                  { type: 'or' }
                ) ? (
                  <Link
                    href={`/users/${user.id}/requests`}
                    className="text-sm leading-5 transition duration-300 hover:underline"
                  >
                    {user.requestCount}
                  </Link>
                ) : (
                  user.requestCount
                )}
              </Table.TD>
              <Table.TD>
                {user.userType === UserType.PLEX ? (
                  <Badge badgeType="warning">
                    {intl.formatMessage(messages.plexuser)}
                  </Badge>
                ) : (
                  <Badge badgeType="default">
                    {intl.formatMessage(messages.localuser)}
                  </Badge>
                )}
              </Table.TD>
              <Table.TD>
                {user.id === 1
                  ? intl.formatMessage(messages.owner)
                  : hasPermission(Permission.ADMIN, user.permissions)
                    ? intl.formatMessage(messages.admin)
                    : intl.formatMessage(messages.user)}
              </Table.TD>
              <Table.TD>
                {intl.formatDate(user.createdAt, {
                  year: 'numeric',
                  month: 'long',
                  day: 'numeric',
                })}
              </Table.TD>
              <Table.TD alignText="right">
                <div className="grid grid-cols-1 gap-1 sm:grid-cols-2 sm:gap-2">
                  <Button
                    buttonType="warning"
                    disabled={user.id === 1 && currentUser?.id !== 1}
                    onClick={() => router.push(`/users/${user.id}/settings`)}
                  >
                    {intl.formatMessage(globalMessages.edit)}
                  </Button>
                  <Button
                    buttonType="danger"
                    disabled={
                      user.id === 1 ||
                      (currentUser?.id !== 1 &&
                        hasPermission(Permission.ADMIN, user.permissions))
                    }
                    onClick={() => setDeleteModal({ isOpen: true, user })}
                  >
                    {intl.formatMessage(globalMessages.delete)}
                  </Button>
                </div>
              </Table.TD>
            </tr>
          ))}
          <tr className="bg-gray-200 dark:bg-gray-700">
            <Table.TD colSpan={6} noPadding>
              <nav
                className="flex w-screen flex-col items-center space-x-4 space-y-3 px-6 py-3 sm:flex-row sm:space-y-0 lg:w-full"
                aria-label="Pagination"
              >
                <div className="hidden lg:flex lg:flex-1">
                  <p className="text-sm">
                    {data.results.length > 0 &&
                      intl.formatMessage(globalMessages.showingresults, {
                        from: pageIndex * currentPageSize + 1,
                        to:
                          data.results.length < currentPageSize
                            ? pageIndex * currentPageSize + data.results.length
                            : (pageIndex + 1) * currentPageSize,
                        total: data.pageInfo.results,
                        strong: (msg: React.ReactNode) => (
                          <span className="font-medium">{msg}</span>
                        ),
                      })}
                  </p>
                </div>
                <div className="flex justify-center sm:flex-1 sm:justify-start lg:justify-center">
                  <span className="-mt-3 items-center text-sm sm:-ml-4 sm:mt-0 lg:ml-0">
                    {intl.formatMessage(globalMessages.resultsperpage, {
                      pageSize: (
                        <select
                          id="pageSize"
                          name="pageSize"
                          onChange={(e) => {
                            setCurrentPageSize(Number(e.target.value));
                            router.push(router.pathname).then(() => window.scrollTo(0, 0));
                          }}
                          value={currentPageSize}
                          className="short inline"
                        >
                          <option value="5">5</option>
                          <option value="10">10</option>
                          <option value="25">25</option>
                          <option value="50">50</option>
                          <option value="100">100</option>
                        </select>
                      ),
                    })}
                  </span>
                </div>
                <div className="flex flex-auto justify-center space-x-2 sm:flex-1 sm:justify-end">
                  <Button
                    disabled={!hasPrevPage}
                    onClick={() => updateQueryParams('page', (page - 1).toString())}
                  >
                    <ChevronLeftIcon />
                    <span>{intl.formatMessage(globalMessages.previous)}</span>
                  </Button>
                  <Button
                    disabled={!hasNextPage}
                    onClick={() => updateQueryParams('page', (page + 1).toString())}
                  >
                    <span>{intl.formatMessage(globalMessages.next)}</span>
                    <ChevronRightIcon />
                  </Button>
                </div>
              </nav>
            </Table.TD>
          </tr>
        </Table.TBody>
      </Table>
    </>
  );
};

export default UserList;
