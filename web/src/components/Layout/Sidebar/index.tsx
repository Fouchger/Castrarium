import Badge from '@app/components/Common/Badge';
import useClickOutside from '@app/hooks/useClickOutside';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { Transition, TransitionChild } from '@headlessui/react';
import {
  ChevronDownIcon,
  ChevronRightIcon,
  ClockIcon,
  CogIcon,
  EyeSlashIcon,
  FilmIcon,
  SparklesIcon,
  TvIcon,
  UsersIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline';
import Image from 'next/image';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { Fragment, useRef, useState } from 'react';
import { useIntl } from 'react-intl';

export const menuMessages = defineMessages('components.Layout.Sidebar', {
  dashboard: 'Discover',
  browsemovies: 'Movies',
  browsetv: 'Series',
  requests: 'Requests',
  blocklist: 'Blocklist',
  users: 'Users',
  settings: 'Settings',
  discoverandrequest: 'Discover & Request',
});

interface SidebarProps {
  open?: boolean;
  setClosed: () => void;
  pendingRequestsCount: number;
}

interface SidebarLinkProps {
  href: string;
  svgIcon: React.ReactNode;
  messagesKey: keyof typeof menuMessages;
  activeRegExp: RegExp;
  requiredPermission?: Permission | Permission[];
  permissionType?: 'and' | 'or';
}

// Discover/Movies/Series/Requests/Blocklist are nested under a single
// collapsible "Discover & Request" group (not an upstream Seerr pattern —
// a deliberate local sidebar restructure), so the top level reads just
// Discover & Request / Users / Settings when the group is collapsed.
const discoverGroupLinks: SidebarLinkProps[] = [
  {
    href: '/',
    messagesKey: 'dashboard',
    svgIcon: <SparklesIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/(discover\/?)?$/,
  },
  {
    href: '/discover/movies',
    messagesKey: 'browsemovies',
    svgIcon: <FilmIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/discover\/movies$/,
  },
  {
    href: '/discover/tv',
    messagesKey: 'browsetv',
    svgIcon: <TvIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/discover\/tv$/,
  },
  {
    href: '/requests',
    messagesKey: 'requests',
    svgIcon: <ClockIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/requests/,
  },
  {
    href: '/blocklist',
    messagesKey: 'blocklist',
    svgIcon: <EyeSlashIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/blocklist/,
    requiredPermission: [Permission.MANAGE_BLOCKLIST, Permission.VIEW_BLOCKLIST],
    permissionType: 'or',
  },
];

const topLevelLinks: SidebarLinkProps[] = [
  {
    href: '/users',
    messagesKey: 'users',
    svgIcon: <UsersIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/users/,
    requiredPermission: Permission.MANAGE_USERS,
  },
  {
    href: '/settings',
    messagesKey: 'settings',
    svgIcon: <CogIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings/,
    requiredPermission: Permission.ADMIN,
  },
];

const filterLinks = (
  links: SidebarLinkProps[],
  hasPermission: ReturnType<typeof useUser>['hasPermission']
) =>
  links.filter((link) =>
    link.requiredPermission
      ? hasPermission(link.requiredPermission, {
          type: link.permissionType ?? 'and',
        })
      : true
  );

const Sidebar = ({ open, setClosed, pendingRequestsCount }: SidebarProps) => {
  const navRef = useRef<HTMLDivElement>(null);
  const router = useRouter();
  const intl = useIntl();
  const { hasPermission } = useUser();
  useClickOutside(navRef, () => setClosed());

  const groupLinks = filterLinks(discoverGroupLinks, hasPermission);
  const otherLinks = filterLinks(topLevelLinks, hasPermission);
  const groupActive = groupLinks.some((link) => router.pathname.match(link.activeRegExp));

  // null means "no manual override yet": the group then just follows
  // whether one of its own pages is the active route, so landing directly
  // on e.g. /discover/movies shows it expanded without a click.
  const [manualExpanded, setManualExpanded] = useState<boolean | null>(null);
  const expanded = manualExpanded ?? groupActive;

  const renderBadge = (link: SidebarLinkProps, isActive: boolean) =>
    link.messagesKey === 'requests' &&
    pendingRequestsCount > 0 &&
    hasPermission(Permission.MANAGE_REQUESTS) && (
      <div className="ml-auto flex">
        <Badge
          className={`rounded-md bg-gradient-to-br ${
            isActive
              ? 'border-indigo-600 from-indigo-700 to-purple-700'
              : 'border-indigo-500 from-indigo-600 to-purple-600'
          }`}
        >
          {pendingRequestsCount}
        </Badge>
      </div>
    );

  const linkClassName = (isActive: boolean, indented: boolean) =>
    `group flex items-center rounded-md py-2 text-lg font-medium leading-6 text-white transition duration-150 ease-in-out focus:outline-none ${
      indented ? 'pl-8 pr-2' : 'px-2'
    } ${
      isActive
        ? 'bg-gradient-to-br from-indigo-600 to-purple-600 hover:from-indigo-500 hover:to-purple-500'
        : 'hover:bg-gray-700 focus:bg-gray-700'
    } `;

  const mobileLinkClassName = (isActive: boolean, indented: boolean) =>
    `flex items-center rounded-md py-2 text-base font-medium leading-6 text-white transition duration-150 ease-in-out focus:outline-none ${
      indented ? 'pl-8 pr-2' : 'px-2'
    } ${
      isActive
        ? 'bg-gradient-to-br from-indigo-600 to-purple-600 hover:from-indigo-500 hover:to-purple-500'
        : 'hover:bg-gray-700 focus:bg-gray-700'
    } `;

  return (
    <>
      <div className="lg:hidden">
        <Transition as={Fragment} show={open}>
          <div className="fixed inset-0 z-40 flex">
            <TransitionChild
              as="div"
              enter="transition-opacity ease-linear duration-300"
              enterFrom="opacity-0"
              enterTo="opacity-100"
              leave="transition-opacity ease-linear duration-300"
              leaveFrom="opacity-100"
              leaveTo="opacity-0"
            >
              <div className="fixed inset-0">
                <div className="absolute inset-0 bg-gray-900 opacity-90" />
              </div>
            </TransitionChild>
            <TransitionChild
              as="div"
              enter="transition-transform ease-in-out duration-300"
              enterFrom="-translate-x-full"
              enterTo="translate-x-0"
              leave="transition-transform ease-in-out duration-300"
              leaveFrom="translate-x-0"
              leaveTo="-translate-x-full"
            >
              <>
                <div className="sidebar relative flex h-full w-full max-w-xs flex-1 flex-col bg-gray-800">
                  <div className="sidebar-close-button absolute right-0 -mr-14 p-1">
                    <button
                      className="flex h-12 w-12 items-center justify-center rounded-full focus:bg-gray-600 focus:outline-none"
                      aria-label="Close sidebar"
                      onClick={() => setClosed()}
                    >
                      <XMarkIcon className="h-6 w-6 text-white" />
                    </button>
                  </div>
                  <div
                    ref={navRef}
                    className="flex flex-1 flex-col overflow-y-auto pb-8 pt-4 sm:pb-4"
                  >
                    <div className="flex flex-shrink-0 items-center px-2">
                      <span className="w-full px-4 text-xl text-gray-50">
                        <Link href="/" className="relative block h-24 w-64">
                          <Image src="/logo_full.svg" alt="Logo" fill />
                        </Link>
                      </span>
                    </div>
                    <nav className="mt-10 flex-1 space-y-1 px-4">
                      <button
                        type="button"
                        onClick={() => setManualExpanded(!expanded)}
                        className={mobileLinkClassName(false, false) + 'w-full justify-between'}
                      >
                        <span className="flex items-center">
                          <SparklesIcon className="mr-3 h-6 w-6" />
                          {intl.formatMessage(menuMessages.discoverandrequest)}
                        </span>
                        {expanded ? (
                          <ChevronDownIcon className="h-5 w-5" />
                        ) : (
                          <ChevronRightIcon className="h-5 w-5" />
                        )}
                      </button>
                      {expanded && (
                        <div className="space-y-1">
                          {groupLinks.map((sidebarLink) => {
                            const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                            return (
                              <Link
                                key={`mobile-${sidebarLink.messagesKey}`}
                                href={sidebarLink.href}
                                onClick={() => setClosed()}
                                className={mobileLinkClassName(isActive, true)}
                              >
                                {sidebarLink.svgIcon}
                                {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                                {renderBadge(sidebarLink, isActive)}
                              </Link>
                            );
                          })}
                        </div>
                      )}
                      <div className="pt-3">
                        {otherLinks.map((sidebarLink) => {
                          const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                          return (
                            <Link
                              key={`mobile-${sidebarLink.messagesKey}`}
                              href={sidebarLink.href}
                              onClick={() => setClosed()}
                              className={mobileLinkClassName(isActive, false)}
                            >
                              {sidebarLink.svgIcon}
                              {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                            </Link>
                          );
                        })}
                      </div>
                    </nav>
                  </div>
                </div>
                <div className="w-14 flex-shrink-0" />
              </>
            </TransitionChild>
          </div>
        </Transition>
      </div>

      <div className="fixed bottom-0 left-0 top-0 z-30 hidden lg:flex lg:flex-shrink-0">
        <div className="sidebar flex w-64 flex-col">
          <div className="flex h-0 flex-1 flex-col">
            <div className="flex flex-1 flex-col overflow-y-auto pb-4">
              <div className="flex flex-shrink-0 items-center">
                <span className="w-full px-4 py-2 text-2xl text-gray-50">
                  <Link href="/" className="relative block h-24">
                    <Image src="/logo_full.svg" alt="Logo" fill loading="eager" />
                  </Link>
                </span>
              </div>
              <nav className="mt-8 flex-1 space-y-1 px-4">
                <button
                  type="button"
                  onClick={() => setManualExpanded(!expanded)}
                  className={linkClassName(false, false) + 'w-full justify-between'}
                >
                  <span className="flex items-center">
                    <SparklesIcon className="mr-3 h-6 w-6" />
                    {intl.formatMessage(menuMessages.discoverandrequest)}
                  </span>
                  {expanded ? (
                    <ChevronDownIcon className="h-5 w-5" />
                  ) : (
                    <ChevronRightIcon className="h-5 w-5" />
                  )}
                </button>
                {expanded && (
                  <div className="space-y-1">
                    {groupLinks.map((sidebarLink) => {
                      const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                      return (
                        <Link
                          key={`desktop-${sidebarLink.messagesKey}`}
                          href={sidebarLink.href}
                          className={linkClassName(isActive, true)}
                        >
                          {sidebarLink.svgIcon}
                          {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                          {renderBadge(sidebarLink, isActive)}
                        </Link>
                      );
                    })}
                  </div>
                )}
                <div className="pt-3">
                  {otherLinks.map((sidebarLink) => {
                    const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                    return (
                      <Link
                        key={`desktop-${sidebarLink.messagesKey}`}
                        href={sidebarLink.href}
                        className={linkClassName(isActive, false)}
                      >
                        {sidebarLink.svgIcon}
                        {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                      </Link>
                    );
                  })}
                </div>
              </nav>
            </div>
          </div>
        </div>
      </div>
    </>
  );
};

export default Sidebar;
